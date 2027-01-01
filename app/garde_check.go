package main

// The full check run again on a project that has not changed since it passed: about a third of Claude's full
// checks (measured on 120 cycles of three projects with 3.1.6), each one minutes of waiting for the same result.
// The Bash hook refuses that run; any change of the project (its commit, a file changed or added, check.sh) lets
// the next one through, and a check that failed can always be run again.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// reCheckComplet: a command that runs .athanor/check.sh (group 1: its quick mode), also inside the quotes of a
// detached run (nohup bash -c 'bash .athanor/check.sh > f 2>&1; echo "EXIT $?" >> f' &): a check longer than a
// command's limit is always run that way.
var reCheckComplet = regexp.MustCompile(`(?:^|[\s;&|('"])(?:bash|sh)\s+(?:\./)?\.athanor/check\.sh(\s+quick\b)?`)

// reSortieCheck: the file the check's output goes to (> file, >> file, &> file, | tee file).
var reSortieCheck = regexp.MustCompile(`\.athanor/check\.sh[^;&|>]*(?:&?>{1,2}|\|\s*tee(?:\s+-a)?)\s*["']?([^\s"';&|]+)`)

// reSortieGroupe: the same when the check runs in a group whose whole output is redirected:
// (bash .athanor/check.sh; echo "EXIT $?") > file, bash -c 'bash .athanor/check.sh; echo "EXIT $?"' > file.
var reSortieGroupe = regexp.MustCompile(`\.athanor/check\.sh[^\n>]*?[)'"]\s*&?>{1,2}\s*["']?([^\s"';&|]+)`)

// reDistant: a command that runs on the project's compute server only (serveur_travail.go).
var reDistant = regexp.MustCompile(`^\s*(?:timeout\s[^;&|'"]*?)?["']?[^\s"';&|]*\bathanor(?:\.exe)?["']?\s+remote\s`)

// checkComplet: the command runs the full check (not check.sh quick).
func checkComplet(commande string) bool {
	return slices.ContainsFunc(reCheckComplet.FindAllStringSubmatch(commande, -1), func(m []string) bool { return m[1] == "" })
}

// checkDistant: the full check is sent to a compute server (athanor remote 'npm ci; bash .athanor/check.sh'), none runs here.
func checkDistant(commande string) bool {
	return checkComplet(commande) && !checkComplet(reVersServeur.ReplaceAllString(commande, "athanor"))
}

// passageCheck: the last full check started on the project, and on which state of it.
type passageCheck struct {
	Empreinte string `json:"empreinte"`
	Journal   string `json:"journal"`
	Debut     int64  `json:"debut"`
	// the last full check that ran to its end before this one: when it ended and how long it took, in seconds
	// (check_cadence.go)
	Fini  int64 `json:"fini,omitempty"`
	Duree int64 `json:"duree,omitempty"`
	// its output file was then written by another command (figerCheck): what it had said, Journal emptied
	Passe bool `json:"passe,omitempty"`
}

// reEcritDans: the files a command writes to (> file, >> file, | tee file).
var reEcritDans = regexp.MustCompile(`(?:>{1,2}|\btee(?:\s+-a)?)\s*["']?([^\s"';&|()<>]+)`)

// figerCheck: a command about to write in the noted full check's output file (a quick check sent to the same one):
// what the full check said and how long it took are kept now, its file no longer read. It did not end: it is forgotten.
func figerCheck(commande, projet, f string) {
	var p passageCheck
	if b, err := lireBorne(f, 64<<10); err != nil || json.Unmarshal(b, &p) != nil || p.Journal == "" {
		return
	}
	for _, m := range reEcritDans.FindAllStringSubmatch(commande, -1) {
		if cheminSortie(m[1], projet) != filepath.Clean(p.Journal) {
			continue
		}
		fini, duree := p.dernierFini()
		b, _ := json.Marshal(passageCheck{Empreinte: p.Empreinte, Debut: p.Debut, Fini: fini, Duree: duree, Passe: checkPasse(p)})
		if !estLien(filepath.Dir(filepath.Dir(f))) && !estLien(filepath.Dir(f)) {
			_ = publierFichier(f, b)
		}
		return
	}
}

// cheminSortie: an output file as a command names it, from the project's folder.
func cheminSortie(f, projet string) string {
	if f = os.ExpandEnv(f); !filepath.IsAbs(f) {
		f = filepath.Join(projet, f)
	}
	return filepath.Clean(f)
}

// dernierFini: the end and the length (seconds) of the last full check that ran to its end: this one when it
// passed, or failed after about its usual length or with steps run after the failure (a run cut at its first failure
// checked nothing else); else the one kept from before.
func (p passageCheck) dernierFini() (fini, duree int64) {
	if p.Journal == "" {
		return p.Fini, p.Duree
	}
	st, err := os.Lstat(p.Journal)
	if err != nil || !st.Mode().IsRegular() || st.ModTime().Unix() < p.Debut {
		return p.Fini, p.Duree
	}
	d := st.ModTime().Unix() - p.Debut
	if checkPasse(p) {
		return st.ModTime().Unix(), d
	}
	if b, err := lireBorne(p.Journal, 20<<20); err == nil && bytes.Contains(b, []byte("CHECK: FAILED")) && p.Duree > 0 && (d >= p.Duree*3/4 || d >= p.Duree/4 && alleAuBout(b)) {
		return st.ModTime().Unix(), p.Duree
	}
	return p.Fini, p.Duree
}

var (
	reEtapeRatee = regexp.MustCompile(`(?im)^ {0,4}(?:FAIL|FAILED|KO|[EÉ]CHEC)\b`)
	reEtapeOK    = regexp.MustCompile(`(?im)^ {0,4}ok\s.*\(\d+(?:[.,]\d+)? ?(?:s|min)\)`)
)

// alleAuBout: a timed step passed after one that failed: the check went on to its end. Seen on a real project: 25
// steps out of 26 passed in 11 min on a free computer, against the 31 min noted on a busy one, so the check never
// counted and was asked again at every milestone, the computer kept each time.
func alleAuBout(sortie []byte) bool {
	i := reEtapeRatee.FindIndex(sortie)
	return i != nil && reEtapeOK.Match(sortie[i[1]:])
}

// gardeCheckComplet: the refusal of a full check that already passed on this exact state of the project; otherwise
// the run is noted (.athanor/.verif/athanor-full-check.json) and goes through.
func gardeCheckComplet(commande string, e map[string]any) string {
	complet := checkComplet(commande)
	projet := os.Getenv("PROJECT")
	if projet == "" {
		projet, _ = e["cwd"].(string)
	}
	f := filepath.Join(projet, ".athanor", ".verif", "athanor-full-check.json")
	if !complet {
		figerCheck(commande, projet, f)
		return ""
	}
	empreinte := empreinteProjet(projet)
	if empreinte == "" {
		return ""
	}
	var avant passageCheck
	if b, err := lireBorne(f, 64<<10); err == nil && json.Unmarshal(b, &avant) == nil && avant.Empreinte == empreinte && checkPasse(avant) {
		return fmt.Sprintf("Refused by the pilot: the full check already passed on this exact state of the project "+
			"(%s, started at %s) and nothing changed since: running it again would give the same result. Go on "+
			"(tick, log, commit). After any change of the project or of check.sh, run it again.",
			cmpOr(avant.Journal, "its output file was used again since"), time.Unix(avant.Debut, 0).Format("15:04"))
	}
	// on a compute server, it disturbs nobody here
	if r := refusOrdinateur(filepath.Join(projet, ".athanor")); r != "" && !checkDistant(commande) { // groupe_ordinateur.go
		return r
	}
	fond, _ := dict(e["tool_input"])["run_in_background"].(bool)
	if _, duree := avant.dernierFini(); !fond && e["agent_id"] == nil && fondOuvert() && duree >= int64(longueCommande/time.Second) {
		lance := "bash .athanor/check.sh"
		if checkDistant(commande) {
			lance = "athanor remote " + optionServeur(filepath.Join(projet, ".athanor")) + "'" + lance + "'"
		}
		return fmt.Sprintf("Refused by the pilot: the full check takes about %d min, never wait for it. Launch it with "+
			"run_in_background: true and a limit that lets it end (timeout %d "+lance+" > .athanor/.verif/full.log 2>&1): "+
			"you are told when it ends. Meanwhile, do something else that is useful (\"Never wait for a test\").",
			max(1, (duree+30)/60), max(900, duree*2))
	}
	journal := ""
	m := reSortieCheck.FindStringSubmatch(commande)
	if m == nil {
		m = reSortieGroupe.FindStringSubmatch(commande)
	}
	if m != nil {
		journal = cheminSortie(m[1], projet)
	}
	if estLien(filepath.Join(projet, ".athanor")) || estLien(filepath.Dir(f)) {
		return "" // never written through a link placed there
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	fini, duree := avant.dernierFini()
	b, _ := json.Marshal(passageCheck{Empreinte: empreinte, Journal: journal, Debut: time.Now().Unix(), Fini: fini, Duree: duree})
	_ = publierFichier(f, b)
	return ""
}

// checkPasse: the noted run wrote its CHECK: PASSED (and no CHECK: FAILED) into its output file, after it started.
func checkPasse(p passageCheck) bool {
	if p.Journal == "" {
		return p.Passe
	}
	st, err := os.Lstat(p.Journal)
	if err != nil || !st.Mode().IsRegular() || st.ModTime().Unix() < p.Debut {
		return false
	}
	b, err := lireBorne(p.Journal, 20<<20)
	return err == nil && bytes.Contains(b, []byte("CHECK: PASSED")) && !bytes.Contains(b, []byte("CHECK: FAILED"))
}

// empreinteProjet: the state of the project a check sees: its commit, every file changed or added since (size and
// time), and check.sh. "" when git cannot tell.
func empreinteProjet(projet string) string {
	if projet == "" {
		return ""
	}
	tete, err := gitSortie(projet, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	// the workshop apart (its outputs change at each run), even where .git/info/exclude does not say it; check.sh below
	etat, err := gitP(projet, nil, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--", ".", ":(exclude).athanor").Output()
	if err != nil {
		return ""
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n%s", tete, tetesBranches(projet), etat) // the project's other branches too (a port to mc/1.20 checked by check.sh)
	for _, l := range strings.Split(string(etat), "\x00") {
		if len(l) > 3 {
			ajouterEmpreinte(h, filepath.Join(projet, l[3:]))
		}
	}
	ajouterEmpreinte(h, filepath.Join(projet, ".athanor", "check.sh"))
	return hex.EncodeToString(h.Sum(nil))
}

// tetesBranches: the project's branches and their commits, but the parallel workers' (auto/, Athanor's own),
// to tell a commit made on any branch: some projects work on several (a port to each game version).
func tetesBranches(projet string) string {
	out, _ := gitSortie(projet, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads")
	var b strings.Builder
	for _, l := range strings.Split(out, "\n") {
		if !strings.Contains(l, " refs/heads/auto/") {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

func ajouterEmpreinte(h hash.Hash, f string) {
	if st, err := os.Lstat(f); err == nil {
		fmt.Fprintf(h, "\n%s %d %d", f, st.Size(), st.ModTime().UnixNano())
	}
}
