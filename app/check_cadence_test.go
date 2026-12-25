package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCadenceCheck: a long full check is asked once in a while, a short one at every milestone; a run that
// failed after its usual length counts as done (what failed is run again alone), one cut short does not.
func TestCadenceCheck(t *testing.T) {
	etat := t.TempDir()
	verif := filepath.Join(etat, ".verif")
	_ = os.MkdirAll(verif, 0o755)
	journal := filepath.Join(verif, "full.log")
	maintenant := time.Now().Truncate(time.Second)
	// noter: a full check started `debut` ago, its output written `fin` ago, with what was kept from before
	noter := func(texte string, debut, fin time.Duration, avant passageCheck) passageCheck {
		t.Helper()
		_ = os.WriteFile(journal, []byte(texte), 0o644)
		quand := maintenant.Add(-fin)
		if err := os.Chtimes(journal, quand, quand); err != nil {
			t.Fatal(err)
		}
		avant.Journal, avant.Debut = journal, maintenant.Add(-debut).Unix()
		b, _ := json.Marshal(avant)
		_ = os.WriteFile(filepath.Join(verif, "athanor-full-check.json"), b, 0o644)
		return avant
	}
	if c := cadenceCheckComplet(etat, maintenant); c.espace || c.consigne() != "" || c.phraseBut() != "" {
		t.Fatalf("no check noted: want the full check at every milestone, got %+v", c)
	}
	noter("ok\nCHECK: PASSED\n", 10*time.Minute, 10*time.Minute-50*time.Second, passageCheck{})
	if c := cadenceCheckComplet(etat, maintenant); c.espace {
		t.Fatalf("a check of 50 s stays at every milestone: %+v", c)
	}
	// 2 min 45 s, ended 5 min ago: next one 11 min after its end
	noter("ok\nCHECK: PASSED\n", 7*time.Minute+45*time.Second, 5*time.Minute, passageCheck{})
	if c := cadenceCheckComplet(etat, maintenant); !c.espace || c.du || !cadenceCheckComplet(etat, maintenant.Add(6*time.Minute)).du {
		t.Fatalf("a check of 2 min 45 s: want it spaced out, asked again after 11 min, got %+v", c)
	}
	// 16 min, ended 20 min ago: next one 64 min after its end
	r := noter("ok\nCHECK: PASSED\n", 36*time.Minute, 20*time.Minute, passageCheck{})
	c := cadenceCheckComplet(etat, maintenant)
	if !c.espace || c.du || c.minutes() != 16 || !strings.Contains(c.consigne(), "not asked in this cycle") || !strings.Contains(c.phraseBut(), "check.sh quick") {
		t.Fatalf("16 min check ended 20 min ago: want not asked, got %+v", c)
	}
	if c := cadenceCheckComplet(etat, maintenant.Add(45*time.Minute)); !c.du || !strings.Contains(c.consigne(), "asked in this cycle") || !strings.Contains(c.phraseBut(), "the full bash .athanor/check.sh") {
		t.Fatalf("65 min after its end: want asked, got %+v", c)
	}
	// the plan: its last milestone and a stage's end ask for it, the delivery keeps the instructions as they are
	if x := c.pourPlan([]byte("- [x] M1 : a\n- [ ] M2 : b\n- [ ] M3 : c\n")); x.du {
		t.Error("two milestones left: not asked")
	}
	if x := c.pourPlan([]byte("- [ ] M3 : c\n")); !x.du {
		t.Error("last milestone: asked")
	}
	if x := c.pourPlan([]byte("- [ ] S2: Stage 2/3 — name\n- [ ] S3: Stage 3/3 — name\n")); !x.du {
		t.Error("end of a stage: asked")
	}
	if x := c.pourPlan([]byte("- [x] M3 : c\n")); x.espace {
		t.Error("delivery: the instructions as they are")
	}
	// a milestone ticked with no check seen
	_ = os.WriteFile(filepath.Join(etat, "RECHECK"), []byte("x\n"), 0o644)
	if c := cadenceCheckComplet(etat, maintenant); !c.du {
		t.Error("RECHECK: asked")
	}
	_ = os.Remove(filepath.Join(etat, "RECHECK"))
	// what the next run keeps of this one (gardeCheckComplet)
	fini, duree := r.dernierFini()
	if duree != 16*60 || fini != maintenant.Add(-20*time.Minute).Unix() {
		t.Fatalf("dernierFini of a passed run: %d %d", fini, duree)
	}
	avant := passageCheck{Fini: fini, Duree: duree}
	// a new run that failed at its end, 2 min ago: it counts, with the usual length
	noter("ÉCHEC e2e-3\nCHECK: FAILED\n", 17*time.Minute, 2*time.Minute, avant)
	if c := cadenceCheckComplet(etat, maintenant); !c.espace || c.du || c.minutes() != 16 || c.fini.Unix() != maintenant.Add(-2*time.Minute).Unix() {
		t.Fatalf("failed after its usual length: want it counted, got %+v", c)
	}
	// one cut at its first failure, or still running: the one before stays
	noter("lint\nCHECK: FAILED\n", 3*time.Minute, 2*time.Minute, avant)
	if c := cadenceCheckComplet(etat, maintenant); c.fini.Unix() != fini {
		t.Fatalf("cut short: want the run before, got %+v", c)
	}
	noter("e2e-1…\n", 5*time.Minute, 0, avant)
	if c := cadenceCheckComplet(etat, maintenant); c.fini.Unix() != fini || c.minutes() != 16 {
		t.Fatalf("still running: want the run before, got %+v", c)
	}
	// the computer asleep in the middle: never more than 2 h between two full checks
	noter("ok\nCHECK: PASSED\n", 13*time.Hour, 2*time.Hour+time.Minute, passageCheck{})
	if c := cadenceCheckComplet(etat, maintenant); !c.du {
		t.Fatalf("an 11 h measure: asked again after 2 h, got %+v", c)
	}
	// the goal says it
	b := butJalonSerie([]byte("- [ ] M4 : x\n- [ ] M5 : y\n"), false, c.phraseBut(), 80, "")
	if !strings.Contains(b, "Milestone M4 of") || !strings.Contains(b, c.phraseBut()) {
		t.Fatalf("goal: %q", b)
	}
}

// TestAttendreReseau: after a cycle the network failed, the pause ends as soon as the service, seen out of reach,
// answers again; an error with the service in reach keeps its whole pause.
func TestAttendreReseau(t *testing.T) {
	if !erreurReseau("API Error: Can't reach the API server — check your internet or DNS (ENOTFOUND)") || erreurReseau("API Error: 500 Internal server error") {
		t.Fatal("erreurReseau")
	}
	if h := hoteAPI(connexionClaude{}); h != "api.anthropic.com:443" {
		t.Fatalf("hoteAPI: %s", h)
	}
	if h := hoteAPI(connexionClaude{Mode: modeConnexionIA, IA: &FicheIA{URL: "http://localhost:11434"}}); h != "localhost:11434" {
		t.Fatalf("hoteAPI of a service: %s", h)
	}
	if h := hoteAPI(connexionClaude{Mode: modeConnexionIA, IA: &FicheIA{URL: "https://api.deepseek.com/anthropic"}}); h != "api.deepseek.com:443" {
		t.Fatalf("hoteAPI of a service: %s", h)
	}
	d := t.TempDir()
	p := &pilote{kit: d, projet: d, etat: d, prive: d} // secondsPerMinute 0: the waits return at once
	defer func(f func(string) bool) { sondeReseau = f }(sondeReseau)
	sondes := 0
	sondeReseau = func(string) bool { sondes++; return sondes > 2 } // out of reach twice, then back
	p.attendreReseau("api.anthropic.com:443", 60)
	if sondes != 3 {
		t.Fatalf("want the wait cut at the third probe, got %d", sondes)
	}
	sondes = 0
	sondeReseau = func(string) bool { sondes++; return true } // never seen out of reach: the whole pause
	p.attendreReseau("api.anthropic.com:443", 3)
	if sondes != 3 {
		t.Fatalf("want the whole pause (3 probes), got %d", sondes)
	}
}
