package main

// athanor quota verifier RULES LOG…: the automatic stops on the subscription's quota (Overview ->
// Subscription quota -> Auto stop; replaces system/quota.py, same output). Prints "action<TAB>reset<TAB>
// message" for the first rule that the latest rate_limit_event of these logs (the newest log first) meets
// while its window is still open; nothing otherwise. RULES is the kit's logs/quota-arret.json (the app
// writes it: lireReglesQuota); "modele" stands for every model's own week (seven_day_fable…).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
)

type regleSeuil struct {
	seuil  float64
	action string
}

func reglesSeuils(chemin string) map[string]regleSeuil {
	out := map[string]regleSeuil{}
	f := cheminOutil(chemin)
	st, err := os.Stat(f)
	if err != nil || st.Size() > 64<<10 {
		return out
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return out
	}
	var d map[string]any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if dec.Decode(&d) != nil {
		return out
	}
	for _, cle := range []string{"five_hour", "seven_day", "modele"} {
		r := dict(d[cle])
		if r == nil {
			continue
		}
		seuil, ok := nombreJSON(r["seuil"])
		action, _ := texte(r["action"])
		if ok && seuil >= 1 && seuil <= 100 && actionsRegles[action] {
			out[cle] = regleSeuil{seuil, action}
		}
	}
	return out
}

// dernierEvenementQuota: the rate_limit_info of the latest rate_limit_event, in the newest log that has
// one (its last 2 MB); nil when none.
func dernierEvenementQuota(journaux []string) (map[string]any, bool) {
	type j struct {
		chemin string
		date   time.Time
	}
	var js []j
	for _, c := range journaux {
		var d time.Time
		if st, err := os.Stat(cheminOutil(c)); err == nil {
			d = st.ModTime()
		}
		js = append(js, j{c, d})
	}
	sort.SliceStable(js, func(a, b int) bool { return js[a].date.After(js[b].date) })
	for _, x := range js {
		f, err := os.Open(cheminOutil(x.chemin))
		if err != nil {
			continue
		}
		if st, err := f.Stat(); err == nil && st.Size() > 2<<20 {
			_, _ = f.Seek(st.Size()-(2<<20), io.SeekStart)
		}
		var lignes []string
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64<<10), 64<<20)
		for sc.Scan() {
			lignes = append(lignes, sc.Text())
		}
		f.Close()
		for i := len(lignes) - 1; i >= 0; i-- {
			if !strings.Contains(lignes[i], `"rate_limit_event"`) {
				continue
			}
			var o map[string]any
			dec := json.NewDecoder(strings.NewReader(lignes[i]))
			dec.UseNumber()
			if dec.Decode(&o) != nil || o == nil || o["type"] != "rate_limit_event" {
				continue
			}
			info := dict(o["rate_limit_info"])
			if info == nil {
				info = map[string]any{}
			}
			return info, true
		}
	}
	return nil, false
}

// titrePython: str.title() (each word's first letter upper case, the others lower case).
func titrePython(s string) string {
	var b strings.Builder
	debut := true
	for _, r := range s {
		if unicode.IsLetter(r) {
			if debut {
				b.WriteRune(unicode.ToUpper(r))
			} else {
				b.WriteRune(unicode.ToLower(r))
			}
			debut = false
		} else {
			b.WriteRune(r)
			debut = true
		}
	}
	return b.String()
}

func quotaVerifier(fichierRegles string, journaux []string) string {
	return quotaVerifierRegles(reglesSeuils(fichierRegles), journaux)
}

// depassementQuota: a limit met: its action, when its window starts again, what to say, its rule's window (five_hour,
// seven_day, modele) and its percent.
type depassementQuota struct {
	action, message, fenetre string
	reinit                   int64
	seuil                    int
	nom                      string // the window as Claude Code names it (seven_day_opus…), and how full it is
	pct                      int
}

// quotaVerifierRegles: quotaVerifier on rules already read, as the pilot.sh of before printed it.
func quotaVerifierRegles(r map[string]regleSeuil, journaux []string) string {
	if d := verifierReglesQuota(r, journaux); d != nil {
		return fmt.Sprintf("%s\t%d\t%s\n", d.action, d.reinit, d.message)
	}
	return ""
}

// verifierReglesQuota: the first limit of r the latest quota report of these logs meets (nil: none).
func verifierReglesQuota(r map[string]regleSeuil, journaux []string) *depassementQuota {
	if len(r) == 0 {
		return nil
	}
	info, ok := dernierEvenementQuota(journaux)
	if !ok || len(info) == 0 {
		return nil
	}
	fenetres := dict(info["unifiedWindows"])
	noms := make([]string, 0, len(fenetres))
	for n := range fenetres {
		noms = append(noms, n)
	}
	rang := func(n string) string { // five_hour, seven_day, then the others by name (quota.py's order)
		switch n {
		case "five_hour":
			return "0"
		case "seven_day":
			return "1"
		}
		return "2" + n
	}
	sort.Slice(noms, func(a, b int) bool { return rang(noms[a]) < rang(noms[b]) })
	maintenant := float64(time.Now().UnixNano()) / 1e9
	for _, nom := range noms {
		f := dict(fenetres[nom])
		if f == nil {
			continue
		}
		cle := nom
		regle, ok := r[nom]
		if !ok && strings.HasPrefix(nom, "seven_day_") {
			cle = "modele"
			regle, ok = r["modele"]
		}
		u, okU := nombreJSON(f["utilization"])
		reinit, okR := nombreJSON(f["resetsAt"])
		if !ok || !okU || !okR || reinit <= maintenant {
			continue
		}
		if u*100 >= regle.seuil {
			libelle := map[string]string{"five_hour": "5-hour session", "seven_day": "week, all models"}[nom]
			if libelle == "" {
				libelle = "week of " + titrePython(strings.ReplaceAll(strings.TrimPrefix(nom, "seven_day_"), "_", " "))
			}
			return &depassementQuota{action: regle.action, reinit: int64(reinit), fenetre: cle, seuil: int(regle.seuil), nom: nom, pct: int(u * 100),
				message: fmt.Sprintf("%s at %d%% (threshold %d%%)", libelle, int64(u*100), int64(regle.seuil))}
		}
	}
	return nil
}

func lancerQuota(args []string) int {
	if len(args) >= 2 && args[0] == "check" {
		fmt.Print(quotaVerifier(args[1], args[2:]))
		return 0
	}
	if len(args) == 2 && args[0] == "probe" {
		return quotaSonde(kitDuProgramme(), args[1])
	}
	fmt.Fprintln(os.Stderr, "usage: athanor quota check RULES LOG... | athanor quota probe CONNECTION_ID")
	return 2
}

// quotaSonde: Settings › AI › Refresh: a tiny Haiku session on the subscription id, whose rate_limit_event
// (Claude Code's report of the account's quota now) is kept in logs/quota-sondes/ID.jsonl.
func quotaSonde(kit, id string) int {
	chargerEnvSante(kit) // PATH and .env, as the health check
	l := connexionsEffectives(kit, nil)
	i := slices.IndexFunc(l, func(c ConnexionClaude) bool { return c.ID == id })
	if i < 0 || l[i].Type != modeConnexionAbonnement {
		fmt.Fprintln(os.Stderr, "Unknown subscription: "+id)
		return 2
	}
	_ = os.Unsetenv("ANTHROPIC_API_KEY")
	_ = os.Setenv("CLAUDE_CODE_OAUTH_TOKEN", l[i].Secret)
	_ = os.Setenv("ENABLE_CLAUDEAI_MCP_SERVERS", "false")
	brut, code := sortieDe(2*time.Minute, "claude", "-p", "Answer exactly: OK", "--model", "haiku", "--max-turns", "1",
		"--output-format", "stream-json", "--verbose", "--strict-mcp-config")
	ligne := ""
	for _, l := range strings.Split(brut, "\n") {
		if strings.Contains(l, `"rate_limit_event"`) {
			ligne = strings.TrimSpace(l)
		}
	}
	if ligne == "" {
		fmt.Fprintf(os.Stderr, "No quota in Claude's answer (code %d): %s\n", code, couperCaracteres(strings.TrimSpace(brut), 300))
		return 1
	}
	f := fichierSondeQuota(kit, id)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := ecrireAtomique(f, []byte(ligne+"\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if e, marquee := lireEtatsConnexions(kit)[id]; marquee && quotaRevenu(quotaDuJournal(f), e.Fenetre, e.Seuil, time.Now().Unix()) {
		marquerConnexion(kit, id, 0, 0, "", "") // back before the date it was marked until: every pilot may use it again
	}
	return 0
}
