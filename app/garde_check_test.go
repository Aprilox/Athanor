package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGardeCheckComplet(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	projet := t.TempDir()
	git := func(a ...string) {
		c := exec.Command("git", append([]string{"-C", projet, "-c", "user.name=essai", "-c", "user.email=essai@example.invalid"}, a...)...)
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", a, err, b)
		}
	}
	git("init", "-q")
	_ = os.WriteFile(filepath.Join(projet, "a.txt"), []byte("1"), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "M1")
	_ = os.MkdirAll(filepath.Join(projet, ".athanor", ".verif"), 0o755)
	_ = os.WriteFile(filepath.Join(projet, ".athanor", "check.sh"), []byte("#!/bin/bash\n"), 0o755)
	t.Setenv("PROJECT", projet)
	journal := filepath.Join(projet, ".athanor", ".verif", "full.log")
	sortie := func(s string) { // dated by the clock the guard reads: a file system's own may be some ms late, in the second before
		t.Helper()
		ecrireFichier(t, journal, s, 0o644)
		_ = os.Chtimes(journal, time.Now(), time.Now())
	}
	essai := func(commande string) string {
		b, _ := json.Marshal(map[string]any{"tool_input": map[string]any{"command": commande}})
		return gardeBash(b)
	}
	complet := "cd \"$PROJECT\"; timeout 900 bash .athanor/check.sh > .athanor/.verif/full.log 2>&1; echo \"code $?\"; tail -n 5 .athanor/.verif/full.log"
	refuse := func(attendu bool, quoi string) {
		t.Helper()
		if r := essai(complet); strings.Contains(r, "already passed") != attendu {
			t.Errorf("%s: refused %v, want %v (%q)", quoi, r != "", attendu, r)
		}
	}
	refuse(false, "first run")
	sortie("...\nCHECK: PASSED\n")
	refuse(true, "again with nothing changed")
	if r := essai("bash .athanor/check.sh quick n3 > .athanor/.verif/q.log 2>&1"); r != "" {
		t.Errorf("the quick mode refused: %q", r)
	}
	// a change of the project: the full check goes through again (the earlier output is older than this run)
	_ = os.WriteFile(filepath.Join(projet, "a.txt"), []byte("2"), 0o644)
	vieux := time.Now().Add(-time.Hour)
	_ = os.Chtimes(journal, vieux, vieux)
	refuse(false, "after a change")
	refuse(false, "its output not written yet")
	// a failed run can always be run again
	sortie("CHECK: FAILED\n")
	refuse(false, "after a failure")
	// a change of check.sh itself, after a pass
	sortie("CHECK: PASSED\n")
	refuse(true, "passed")
	_ = os.WriteFile(filepath.Join(projet, ".athanor", "check.sh"), []byte("#!/bin/bash\necho\n"), 0o755)
	refuse(false, "check.sh changed")
	// a detached run (a check longer than a command's limit) is seen too, with the file its output goes to
	for _, cmd := range []string{
		`nohup bash -c 'bash .athanor/check.sh > .athanor/.verif/full.log 2>&1; echo "EXIT $?" >> .athanor/.verif/full.log' > /dev/null 2>&1 &`,
		`(bash .athanor/check.sh; echo "EXIT $?") > .athanor/.verif/full.log 2>&1 &`,
		`nohup bash -c 'bash .athanor/check.sh; echo "EXIT $?"' > .athanor/.verif/full.log 2>&1 < /dev/null &`,
	} {
		_ = os.Remove(filepath.Join(projet, ".athanor", ".verif", "athanor-full-check.json"))
		var vu passageCheck
		if r := essai(cmd); r != "" {
			t.Errorf("detached run refused: %q", r)
		}
		if b, _ := os.ReadFile(filepath.Join(projet, ".athanor", ".verif", "athanor-full-check.json")); json.Unmarshal(b, &vu) != nil || vu.Journal != journal {
			t.Errorf("detached run %q: output file %q, want %q", cmd, vu.Journal, journal)
		}
	}
	sortie("CHECK: PASSED\n")
	refuse(true, "passed, seen from a detached run")
	_ = os.WriteFile(filepath.Join(projet, ".athanor", "check.sh"), []byte("#!/bin/bash\necho 2\n"), 0o755)
	refuse(false, "check.sh changed again")
	// the run noted then keeps when the one before ended (check_cadence.go asks for a long check less often)
	var note passageCheck
	if b, _ := os.ReadFile(filepath.Join(projet, ".athanor", ".verif", "athanor-full-check.json")); json.Unmarshal(b, &note) != nil || note.Fini == 0 {
		t.Errorf("the end of the passed run is not kept: %+v", note)
	}
	// a commit on another branch (a port to mc/1.20 that check.sh checks), the current branch unchanged
	sortie("CHECK: PASSED\n")
	refuse(true, "passed again")
	branches := tetesBranches(projet)
	git("branch", "mc/1.20")
	git("commit", "-q", "--allow-empty", "-m", "M2 on main") // the current branch moves, then back: only mc/1.20 keeps it
	git("branch", "-f", "mc/1.20", "HEAD")
	git("reset", "-q", "--hard", "HEAD~1")
	if tetesBranches(projet) == branches {
		t.Fatal("a commit on another branch not seen")
	}
	refuse(false, "a commit on another branch")
	// a parallel worker's branch (Athanor's own): not a commit of the project
	branches = tetesBranches(projet)
	git("branch", "auto/M3")
	if tetesBranches(projet) != branches {
		t.Error("a worker's branch counted")
	}
	for _, c := range []string{"bash -n .athanor/check.sh", "grep -n CHECK .athanor/check.sh", "cat .athanor/.verif/full.log"} {
		if r := essai(c); r != "" {
			t.Errorf("%s refused: %q", c, r)
		}
	}
}

// TestCheckMemeSortie: a quick check that writes in the full one's output file changes neither its result nor its length.
func TestCheckMemeSortie(t *testing.T) {
	projet := t.TempDir()
	verif := filepath.Join(projet, ".athanor", ".verif")
	_ = os.MkdirAll(verif, 0o755)
	journal, note := filepath.Join(verif, "output.log"), filepath.Join(verif, "athanor-full-check.json")
	t.Setenv("PROJECT", projet)
	debut := time.Now().Add(-time.Hour)
	lire := func() (p passageCheck) {
		b, _ := os.ReadFile(note)
		_ = json.Unmarshal(b, &p)
		return p
	}
	essai := func(sortie, commande string) passageCheck {
		t.Helper()
		_ = os.WriteFile(journal, []byte(sortie), 0o644)
		_ = os.Chtimes(journal, debut.Add(5*time.Minute), debut.Add(5*time.Minute))
		b, _ := json.Marshal(passageCheck{Empreinte: "e", Journal: journal, Debut: debut.Unix(), Fini: 7, Duree: 100})
		_ = os.WriteFile(note, b, 0o644)
		e, _ := json.Marshal(map[string]any{"tool_input": map[string]any{"command": commande}})
		if r := gardeBash(e); r != "" {
			t.Fatalf("refused: %s", r)
		}
		_ = os.WriteFile(journal, []byte("CHECK: PASSED\n"), 0o644) // the quick check's own, now
		return lire()
	}
	rapide := "cd \"$PROJECT\"; bash .athanor/check.sh quick m2 > .athanor/.verif/output.log 2>&1"
	p := essai("CHECK: PASSED\n", rapide)
	if fini, duree := p.dernierFini(); !checkPasse(p) || duree != 300 || fini != debut.Add(5*time.Minute).Unix() {
		t.Errorf("passed: %+v", p)
	}
	if p = essai("CHECK: FAILED\n", rapide); checkPasse(p) {
		t.Errorf("a failed full check passes thanks to the quick one: %+v", p)
	}
	if p = essai("e2e-1\n", rapide); checkPasse(p) || p.Duree != 100 || p.Fini != 7 {
		t.Errorf("not over: %+v", p)
	}
	// 1200 s noted on a busy computer, 300 s this time
	for sortie, veut := range map[string]bool{
		"ok    lint (3 s)\nFAIL  browser tests (208 s)\n      npm error\nok    journey (161 s)\nok    cleaning\nCHECK: FAILED\n": true,  // on to its end
		"ok    api (531 s)\n  ÉCHEC e2e-3 (438 s) → x.log\n  ok    docker (255 s)\nCHECK: FAILED\n":                              true,  // another project's words
		"ok    lint (3 s)\nFAIL  build (208 s)\nok    cleaning\nCHECK: FAILED\n":                                                 false, // cut at its first failure
		"some checks failed\nCHECK: FAILED\n": false,
	} {
		_ = os.WriteFile(journal, []byte(sortie), 0o644)
		_ = os.Chtimes(journal, debut.Add(5*time.Minute), debut.Add(5*time.Minute))
		fini, _ := passageCheck{Journal: journal, Debut: debut.Unix(), Fini: 7, Duree: 1200}.dernierFini()
		if (fini != 7) != veut {
			t.Errorf("%q: counted %v, want %v", sortie, fini != 7, veut)
		}
	}
	for _, c := range []string{"tail -5 .athanor/.verif/output.log 2>&1", "bash .athanor/check.sh quick > .athanor/.verif/quick.log 2>&1"} {
		if p = essai("CHECK: PASSED\n", c); p.Journal != journal {
			t.Errorf("%q: the full check's file forgotten", c)
		}
	}
}
