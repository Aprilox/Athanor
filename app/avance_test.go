package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func bancAvance(t *testing.T) (projet string, git func(...string) string) {
	t.Helper()
	projet = t.TempDir()
	git = func(args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "core.autocrlf=false", "-c", "commit.gpgsign=false"}, args...)...)
		c.Dir = projet
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("config", "core.autocrlf", "false")
	ecrireFichier(t, filepath.Join(projet, ".git", "info", "exclude"), ".athanor/\n", 0o644)
	ecrireFichier(t, filepath.Join(projet, ".athanor", "PLAN.md"), "- [x] M1: a\n- [ ] M2: b\n- [ ] M3: c\n- [ ] M4: d\n", 0o644)
	ecrireFichier(t, filepath.Join(projet, "a.txt"), "1\n2\n3\n4\n5\n6\n7\n8\n9\n", 0o644)
	ecrireFichier(t, filepath.Join(projet, "big.png"), strings.Repeat("x", maxFichierCopie+1), 0o644)
	git("add", "-A")
	git("commit", "-qm", "start")
	return projet, git
}

// TestAvance: M3 is written in a copy while M2 is tested; M2 is committed with a fix, then M3 comes on top of it.
func TestAvance(t *testing.T) {
	projet, git := bancAvance(t)
	a := filepath.Join(projet, "a.txt")
	ecrireFichier(t, a, "ONE\n2\n3\n4\n5\n6\n7\n8\n9\n", 0o644) // M2 under way: a change, a new file
	ecrireFichier(t, filepath.Join(projet, "m2.txt"), "m2\n", 0o644)
	avant := git("status", "--short")
	if _, err := commencerAvance(projet, "M4"); err == nil || !strings.Contains(err.Error(), "M3") {
		t.Fatal("a milestone that is not the next one was begun:", err)
	}
	s, err := commencerAvance(projet, "M3")
	if err != nil {
		t.Fatal(err)
	}
	d := dossierAvance(projet, "M3")
	if !strings.Contains(s, filepath.ToSlash(d)) || lire(t, filepath.Join(d, "a.txt"))[:3] != "ONE" || lire(t, filepath.Join(d, "m2.txt")) != "m2\n" {
		t.Fatal("the copy does not hold the work under way:", s)
	}
	if _, err := os.Stat(filepath.Join(d, "big.png")); err != nil {
		t.Fatal("a small project is copied whole:", err)
	}
	if git("status", "--short") != avant {
		t.Fatal("the project was touched:", git("status", "--short"))
	}
	if _, err := commencerAvance(projet, "M3"); err == nil {
		t.Fatal("begun twice")
	}
	ecrireFichier(t, filepath.Join(d, "a.txt"), "ONE\n2\n3\n4\n5\n6\n7\n8\nNINE\n", 0o644)
	ecrireFichier(t, filepath.Join(d, "m3.txt"), "m3\n", 0o644)
	ecrireFichier(t, notesAvance(projet, "M3"), "left: the docs\n", 0o644)

	ecrireFichier(t, a, "ONE fixed\n2\n3\n4\n5\n6\n7\n8\n9\n", 0o644) // the test found a mistake in M2
	git("add", "-A")
	git("commit", "-qm", "M2")
	p := &pilote{projet: projet, etat: filepath.Join(projet, ".athanor"), prive: t.TempDir()}
	p.nettoyerWorktrees() // the session ended, the sub-agent cut or not: its work is kept
	if dossierExistePilote(d) || baseAvance(projet, "M3") == "" || len(p.branchesPartielles()) != 0 {
		t.Fatal("the copy must go and its work stay")
	}
	ecrireFichier(t, filepath.Join(projet, ".athanor", "PLAN.md"), "- [x] M2: b\n- [ ] M3: c\n- [ ] M4: d\n- [ ] M5: e\n", 0o644)
	if s := p.avanceDuCycle(true); !strings.Contains(s, "athanor ahead take M3") || !strings.Contains(s, "`athanor ahead M4`") || p.optionsCycle != "ahead" {
		t.Fatal(s)
	}
	s, err = prendreAvance(projet, "M3")
	if err != nil || !strings.Contains(s, "left: the docs") || strings.Contains(s, "<<<<") {
		t.Fatal(s, err)
	}
	if lire(t, a) != "ONE fixed\n2\n3\n4\n5\n6\n7\n8\nNINE\n" || lire(t, filepath.Join(projet, "m3.txt")) != "m3\n" || git("log", "--format=%s") != "M2\nstart" {
		t.Fatalf("M3 on top of M2: %q\n%s", lire(t, a), git("log", "--format=%s"))
	}
	if len(avances(projet)) != 0 || strings.Contains(git("branch"), "auto/") {
		t.Fatal("something is left behind")
	}
}

// TestAvanceConflit: both changed the same line: the lead is told which file to settle; a refusal loses nothing.
func TestAvanceConflit(t *testing.T) {
	projet, git := bancAvance(t)
	if _, err := commencerAvance(projet, "M3"); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(projet, "a.txt")
	ecrireFichier(t, filepath.Join(dossierAvance(projet, "M3"), "a.txt"), "ahead\n", 0o644)
	ecrireFichier(t, a, "not committed\n", 0o644)
	if _, err := prendreAvance(projet, "M3"); err == nil || lire(t, a) != "not committed\n" || baseAvance(projet, "M3") == "" {
		t.Fatal("work not committed must be left alone, and M3 kept:", err)
	}
	git("commit", "-qam", "M2")
	if s, err := prendreAvance(projet, "M3"); err != nil || !strings.Contains(s, "Settle these files first") || !strings.Contains(lire(t, a), "<<<<<<<") {
		t.Fatal(s, err)
	}
}

// TestAvanceGrosProjet: past the limit, only the code is copied, and the files left out are not deleted by it.
func TestAvanceGrosProjet(t *testing.T) {
	ancien := maxCopieAvance
	maxCopieAvance = 1000
	defer func() { maxCopieAvance = ancien }()
	projet, git := bancAvance(t)
	ecrireFichier(t, filepath.Join(projet, "new.mp4"), strings.Repeat("y", maxFichierCopie+1), 0o644)
	if _, err := commencerAvance(projet, "M3"); err != nil {
		t.Fatal(err)
	}
	d := dossierAvance(projet, "M3")
	if _, err := os.Stat(filepath.Join(d, "big.png")); err == nil || lire(t, filepath.Join(d, "a.txt")) == "" {
		t.Fatal("a big file was copied")
	}
	if strings.Contains(git("ls-tree", "--name-only", "auto/M3"), "new.mp4") {
		t.Fatal("a big new file was stored in .git")
	}
	ecrireFichier(t, filepath.Join(d, "m3.txt"), "m3\n", 0o644)
	if s, err := prendreAvance(projet, "M3"); err != nil || strings.Contains(s, "big.png") || git("status", "--short") != "A  m3.txt\n?? new.mp4" {
		t.Fatal(s, err, git("status", "--short"))
	}
}

// TestFinDeTour: Claude is told once, only when a command runs and nobody is at work.
func TestFinDeTour(t *testing.T) {
	projet := t.TempDir()
	t.Setenv("PROJECT", projet)
	t.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", "0")
	f := filepath.Join(projet, ".athanor", ".verif", fichierProposee)
	ecrireFichier(t, f, "M3\n", 0o644)
	cmd, agent := map[string]any{"type": "bash", "command": "check.sh"}, map[string]any{"type": "agent", "agent_type": "critic"}
	for nom, taches := range map[string][]any{"nothing runs": nil, "a sub-agent works": {cmd, agent}} {
		if s := gardeFinTour(map[string]any{"background_tasks": taches}); s != "" {
			t.Errorf("%s: %s", nom, s)
		}
	}
	e := map[string]any{"background_tasks": []any{cmd}}
	if s := gardeFinTour(e); !strings.Contains(s, "athanor ahead M3") {
		t.Error("not told:", s)
	}
	if s := gardeFinTour(e); s != "" {
		t.Error("told twice:", s)
	}
}

// TestGardeAttente: a wait inside a command is answered once with the milestone offered, never a sub-agent's nor a short one.
func TestGardeAttente(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PROJECT", d)
	t.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", "0")
	f := filepath.Join(d, ".athanor", ".verif", fichierProposee)
	ecrireFichier(t, f, "M3\n", 0o644)
	long := "sleep 75; tail -n 4 .athanor/.verif/un.log"
	if s := gardeAttente("sleep 5; curl -s localhost", map[string]any{}); s != "" {
		t.Error("a short wait:", s)
	}
	if s := gardeAttente(long, map[string]any{"agent_id": "a1"}); s != "" {
		t.Error("a sub-agent:", s)
	}
	if s := gardeAttente(long, map[string]any{}); !strings.Contains(s, "athanor ahead M3") {
		t.Error("not told:", s)
	}
	if s := gardeAttente(long, map[string]any{}); s != "" {
		t.Error("told twice:", s)
	}
}

func TestJalonAAvancer(t *testing.T) {
	for plan, veut := range map[string]string{
		"- [x] M1: a\n- [ ] M2: b\n- [ ] M3: c\n- [ ] M4: d\n":     "M3",
		"- [ ] M2: b\n- [ ] M3: the delivery\n":                    "",
		"- [ ] M2: b\n- [ ] S1: Stage 1/2 verified\n- [ ] M3: c\n": "",
		"- [ ] S1: Stage 1/2 verified\n- [ ] M3: c\n- [ ] M4: d\n": "",
		"- [ ] M2: b\n- [ ] no id\n- [ ] M4: d\n- [ ] M5: e\n":     "",
	} {
		if s := jalonAAvancer([]byte(plan), func(string) bool { return false }); s != veut {
			t.Errorf("%q: %q", plan, s)
		}
	}
	// one begun already, or that needs an open one, leaves its place to the next (seen: M85 begun, nothing else offered)
	loin := []byte("- [ ] M2: b\n- [ ] M3: c\n- [ ] M7: says nothing of what it needs\n- [ ] M4: d — Depends on: M3.\n- [ ] M5: e — Depends on: M1, M2.\n- [ ] M6: f\n")
	if s := jalonAAvancer(loin, func(id string) bool { return id == "M3" }); s != "M5" {
		t.Errorf("after M3: %q", s)
	}
	// the first one waits for the user: the lead builds M3 and may choose M4, never the last nor what follows a stage
	plan := []byte("- [ ] M2: b\n- [ ] M3: c\n- [ ] M4: d\n- [ ] M5: e\n")
	for id, veut := range map[string]bool{"M2": false, "M3": true, "M4": true, "M5": false, "M9": false} {
		if avancable(plan, id) != veut {
			t.Errorf("%s: want %v", id, veut)
		}
	}
	if avancable([]byte("- [ ] M2: b\n- [ ] S1: Stage 1/2 verified\n- [ ] M3: c\n- [ ] M4: d\n"), "M3") {
		t.Error("a milestone of the next stage")
	}
}

// TestAvanceUtile: a milestone is begun ahead only when there is something to wait for, and once the cycle's milestone is
// committed, its sub-agent has 5 minutes left, not 20.
func TestAvanceUtile(t *testing.T) {
	lente := func(total time.Duration, n int) *pilote {
		return &pilote{lentesDernierCycle: []commandeLente{{cmd: "x", n: n, total: total}}}
	}
	for nom, c := range map[string]struct {
		p       *pilote
		cadence cadenceCheck
		lie     bool
		veut    bool
	}{
		"nothing long":         {lente(6*time.Minute, 4), cadenceCheck{}, false, false},
		"a slow command":       {lente(6*time.Minute, 1), cadenceCheck{}, false, true},
		"a long check, asked":  {&pilote{}, cadenceCheck{espace: true, du: true, duree: 16 * time.Minute}, false, true},
		"a long check, spaced": {&pilote{}, cadenceCheck{espace: true, duree: 16 * time.Minute}, false, false},
		"a short check":        {&pilote{}, cadenceCheck{espace: true, du: true, duree: 2 * time.Minute}, false, false},
		"linked projects":      {&pilote{}, cadenceCheck{}, true, true},
	} {
		if c.p.longueAttente(c.cadence, c.lie) != c.veut {
			t.Errorf("%s: want %v", nom, c.veut)
		}
	}
	projet, _ := bancAvance(t)
	if _, err := commencerAvance(projet, "M3"); err != nil {
		t.Fatal(err)
	}
	p := &pilote{projet: projet, etat: filepath.Join(projet, ".athanor"), secondsPerMinute: 60}
	j := filepath.Join(t.TempDir(), "c.jsonl")
	ecrireFichier(t, j, strings.ReplaceAll(fondCritic, "critic", "developer"), 0o644)
	if !p.attendFond(j, 1000, 1000+finAvance*60-1, true) || p.attendFond(j, 1000, 1000+finAvance*60, true) || !p.attendFond(j, 1000, 1000+finAvance*60, false) {
		t.Error("5 minutes once the milestone is closed, else as ever")
	}
	ecrireFichier(t, j, fondCritic, 0o644)
	if !p.attendFond(j, 1000, 1000+finAvance*60, true) {
		t.Error("a review is waited for")
	}
}

// TestEveilPropre: a pilot started again at once does not keep the program of the one before alive.
func TestEveilPropre(t *testing.T) {
	p := &pilote{prive: t.TempDir(), kit: t.TempDir(), natif: true, keepAwake: "0"}
	for _, n := range []string{"eveil", "eveil-1"} {
		ecrireFichier(t, filepath.Join(p.prive, n), "system\n", 0o644)
	}
	p.demarrerEveil()
	if l, _ := filepath.Glob(filepath.Join(p.prive, "eveil*")); len(l) != 0 || !strings.HasSuffix(p.fichierEveil(), strconv.Itoa(os.Getpid())) {
		t.Fatal(l, p.fichierEveil())
	}
}
