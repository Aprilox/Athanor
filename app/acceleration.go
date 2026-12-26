package main

// The command that costs a project the most time, made faster once. The pilot measures the long commands of each
// cycle; when one of them takes a large share of the project's time, it adds one milestone to the plan: make it
// faster without testing less. Asked once per command; what it takes afterwards is measured and logged.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	accelCycles = 20 // the last cycles looked at
	accelMin    = 10 // no opinion under this many
	accelPart   = 15 // % of their time
	accelRuns   = 5  // runs before the milestone, and after it to compare
)

// dureeFamille: one cycle's runs of one command. Famille "": the cycle's own line (Total: its length).
type dureeFamille struct {
	Cycle, N int
	Famille  string
	Total    int64 // seconds
}

// demandeAccel: a command whose milestone was asked (.athanor's private folder, acceleration.json).
type demandeAccel struct {
	Jalon   string `json:"jalon"`
	Moyenne int64  `json:"moyenne"`         // seconds a run took then
	Fait    int    `json:"fait,omitempty"`  // the cycle that ticked it
	Apres   int64  `json:"apres,omitempty"` // seconds a run takes since, once told
}

var (
	reHeredoc  = regexp.MustCompile(`<<-?\s*\\?['"]?(\w+)['"]?`)
	reFamilles = []*regexp.Regexp{
		regexp.MustCompile(`(\.athanor/check\.sh(?:\s+quick\b)?)`),
		regexp.MustCompile(`((?:[\w.-]+/)+[\w.-]+\.(?:sh|py|luau|lua|js|mjs|ts|rb|cmd|bat|ps1))`),
		regexp.MustCompile(`\b(?:python3?|py)\s+(?:-\S+\s+)*?-m\s+([\w.]+)`),
		regexp.MustCompile(`(?:^|[\s;&|(/])((?:gradlew?|cargo|npm run|npm|npx|pnpm|yarn|pytest|go|dotnet|mvn|make|ninja|msbuild|cmake --build)(?:\s+[a-z][\w:-]*)?)`),
	}
)

// sansHeredoc: a command without the text of its heredocs (a file it writes, a script given to python).
func sansHeredoc(cmd string) string {
	if !strings.Contains(cmd, "<<") {
		return cmd
	}
	var out []string
	fin := ""
	for _, l := range strings.Split(cmd, "\n") {
		if fin != "" {
			if strings.TrimSpace(l) == fin {
				fin = ""
			}
			continue
		}
		if m := reHeredoc.FindStringSubmatch(l); m != nil {
			fin = m[1]
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// familleCommande: the program a command runs, whatever its arguments, its variables and its output ("" unknown).
func familleCommande(cmd string) string {
	c := sansHeredoc(cmd)
	for _, re := range reFamilles {
		if m := re.FindStringSubmatch(c); m != nil {
			if strings.Contains(m[1], ".athanor/tmp/") { // a passing script of Claude's
				return ""
			}
			return strings.TrimPrefix(reEspaces.ReplaceAllString(m[1], " "), "./")
		}
	}
	return ""
}

// dureesCycle: the runs of 10 s or more of a cycle's log, by command, after the cycle's own line.
func dureesCycle(cycle int, journal string, cmds []commandeCycle) []dureeFamille {
	var debut, fin time.Time
	for _, o := range lignesJSON(journal, 0) {
		quand, _ := o["timestamp"].(string)
		if t, err := time.Parse(time.RFC3339Nano, quand); err == nil {
			if debut.IsZero() {
				debut = t
			}
			fin = t
		}
	}
	par := map[string]*dureeFamille{}
	for _, c := range cmds {
		f := familleCommande(c.cmd)
		if f == "" || c.duree < 10*time.Second || c.duree > 2*time.Hour { // more: the computer slept in the middle
			continue
		}
		if par[f] == nil {
			par[f] = &dureeFamille{Cycle: cycle, Famille: f}
		}
		par[f].N++
		par[f].Total += int64(c.duree / time.Second)
	}
	out := []dureeFamille{{Cycle: cycle, Total: int64(fin.Sub(debut) / time.Second)}}
	for _, d := range par {
		out = append(out, *d)
	}
	sort.Slice(out[1:], func(i, j int) bool { return out[i+1].Famille < out[j+1].Famille })
	return out
}

func (p *pilote) fichierDurees() string { return filepath.Join(p.prive, "durees.tsv") }

func (p *pilote) noterDurees(d []dureeFamille) {
	f, err := os.OpenFile(p.fichierDurees(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	for _, x := range d {
		_, _ = fmt.Fprintf(f, "%d\t%s\t%d\t%d\n", x.Cycle, x.Famille, x.N, x.Total)
	}
}

// lireDurees: the measures so far; the first time, those of the last cycles' logs.
func (p *pilote) lireDurees() []dureeFamille {
	if !fichierRegulierPilote(p.fichierDurees()) {
		logs, _ := filepath.Glob(filepath.Join(filepath.Dir(p.fichierLog), "cycle-*.jsonl"))
		sort.Strings(logs)
		for _, l := range logs[max(0, len(logs)-accelCycles):] {
			if m := reCycleJournal.FindStringSubmatch(l); m != nil && l != p.fichierLog {
				n, _ := strconv.Atoi(m[1])
				p.noterDurees(dureesCycle(n, l, commandesDuCycle(l)))
			}
		}
	}
	b, err := lireBorne(p.fichierDurees(), 16<<20)
	if err != nil {
		return nil
	}
	var out []dureeFamille
	for _, l := range strings.Split(string(b), "\n") {
		if c := strings.Split(l, "\t"); len(c) == 4 {
			cycle, _ := strconv.Atoi(c[0])
			n, _ := strconv.Atoi(c[2])
			total, _ := strconv.ParseInt(c[3], 10, 64)
			out = append(out, dureeFamille{Cycle: cycle, Famille: c[1], N: n, Total: total})
		}
	}
	return out
}

var reCycleJournal = regexp.MustCompile(`cycle-\d+-\d+-(\d+)\.jsonl$`)

// aAccelerer: the command that took the largest share of the last cycles, accelPart % at least, a minute or more
// each time, and was never asked before; its share and what a run takes.
func aAccelerer(d []dureeFamille, demandes map[string]demandeAccel) (famille string, part, moyenne int64) {
	debut, cycles := len(d), 0
	for debut > 0 && cycles < accelCycles {
		if debut--; d[debut].Famille == "" {
			cycles++
		}
	}
	if cycles < accelMin {
		return "", 0, 0
	}
	var temps int64
	n, total := map[string]int{}, map[string]int64{}
	for _, x := range d[debut:] {
		if x.Famille == "" {
			temps += x.Total
			continue
		}
		n[x.Famille] += x.N
		total[x.Famille] += x.Total
	}
	for f, t := range total {
		if _, deja := demandes[f]; deja || temps == 0 || n[f] < accelRuns || t/int64(n[f]) < 60 || t*100 < temps*accelPart {
			continue
		}
		if famille == "" || t > total[famille] || t == total[famille] && f < famille {
			famille, part, moyenne = f, t*100/temps, t/int64(n[f])
		}
	}
	return famille, part, moyenne
}

var titresAccel = map[string]string{
	"en": "Make `%s` faster, without testing less",
	"fr": "Accélérer `%s`, sans tester moins",
	"es": "Acelerar `%s`, sin probar menos",
	"de": "`%s` beschleunigen, ohne weniger zu testen",
	"it": "Velocizzare `%s`, senza testare di meno",
	"pt": "Acelerar `%s`, sem testar menos",
}

// jalonAccel: the milestone's line. Its details stay in English, as the instructions Claude works from.
func jalonAccel(id, famille, langue string, part, moyenne int64) string {
	titre := titresAccel[langue]
	if titre == "" {
		titre = titresAccel["en"]
	}
	return fmt.Sprintf("- [ ] %s : "+titre+" — It took %d %% of the time of the last cycles, about %d s each time (measured by the pilot). Look first at what is left in the plan: when nothing there runs it again (a script of a part that is over), tick this milestone at once, with no measure and no change, and say why in the log. Otherwise, first time each of its steps, then work on the longest ones: skip a step whose inputs did not change (a hash of them), keep builds incremental, run together the steps that share nothing, start closer to what is tested (a saved state, a snapshot), wait for a condition instead of a fixed time. Never remove, shorten or loosen a test, and never skip one whose inputs changed. Acceptance: the same tests run as before (their number before and after in `.athanor/LOG.md`), a fault put in on purpose is still caught, then taken out, and the log entry gives the time before and after; if nothing can be gained, the entry says why.",
		id, famille, part, moyenne)
}

// accelerer: adds that milestone before the next one, when a command deserves it and the plan still has work for
// it to pay back; and tells, once enough runs followed, what it changed.
func (p *pilote) accelerer() {
	f := filepath.Join(p.prive, "acceleration.json")
	demandes := map[string]demandeAccel{}
	if b, err := lireBorne(f, 1<<20); err == nil {
		_ = json.Unmarshal(b, &demandes)
	}
	durees := p.lireDurees()
	change := false
	faits := faitsPlan(p.projet)
	for famille, d := range demandes {
		if d.Apres > 0 || !faits[d.Jalon] {
			continue
		}
		if d.Fait == 0 {
			d.Fait, change = max(1, p.cycle-1), true
		}
		n, total := 0, int64(0)
		for _, x := range durees {
			if x.Famille == famille && x.Cycle > d.Fait {
				n += x.N
				total += x.Total
			}
		}
		if n >= accelRuns {
			d.Apres, change = max(1, total/int64(n)), true
			p.log(fmt.Sprintf("%s: about %d s each time since milestone %s, %d s before.", famille, d.Apres, d.Jalon, d.Moyenne))
		}
		demandes[famille] = d
	}
	plan, err := lireBorne(filepath.Join(p.etat, "PLAN.md"), 4<<20)
	ouverts := reJalonOuvertPilote.FindAllSubmatchIndex(plan, -1)
	if famille, part, moyenne := aAccelerer(durees, demandes); err == nil && famille != "" && len(ouverts) >= 3 && !reEtapePlan.Match(plan[ouverts[0][2]:ouverts[0][3]]) {
		n := 1
		for regexp.MustCompile(`\bT`+strconv.Itoa(n)+`\b`).Match(plan) || faits["T"+strconv.Itoa(n)] {
			n++
		}
		id, ici := "T"+strconv.Itoa(n), ouverts[0][0]
		texte := string(plan[:ici]) + jalonAccel(id, famille, p.language, part, moyenne) + "\n" + string(plan[ici:])
		if ecrirePlan(Projet{Dossier: p.projet}, texte) == nil {
			demandes[famille], change = demandeAccel{Jalon: id, Moyenne: moyenne}, true
			p.log(fmt.Sprintf("%s took %d %% of the time of the last cycles (about %d s each time): milestone %s added to the plan, to make it faster with the same tests.", famille, part, moyenne, id))
		}
	}
	if change {
		if b, err := json.Marshal(demandes); err == nil {
			_ = os.WriteFile(f, b, 0o644)
		}
	}
}
