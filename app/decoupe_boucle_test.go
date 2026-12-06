package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfondeurDecoupe(t *testing.T) {
	for ligne, want := range map[string]struct {
		id, racine string
		n          int
	}{
		"M7 : Contact form":      {"M7", "M7", 0},
		"M16g3b1 : Locomotion":   {"M16g3b1", "M16", 4},
		"M48c2f3a : Liaison":     {"M48c2f3a", "M48", 5},
		"M132b2b2 (measure) : x": {"M132b2b2", "M132", 4},
		"M132b2b2b2b2b2b2b2b2b2b2b2d3b2b2b2b2b2b2 : envoi bloquant": {"M132b2b2b2b2b2b2b2b2b2b2b2d3b2b2b2b2b2b2", "M132", 36},
		"M4.1.2: Settings":       {"M4.1.2", "M4", 2},
		"M12. Title":             {"M12", "M12", 0},
		"S3: Stage 3/6 — Levels": {"S3", "S3", 0},
		"Do the thing":           {"", "", 0},
	} {
		if id, r, n := profondeurDecoupe(ligne); id != want.id || r != want.racine || n != want.n {
			t.Errorf("%q: %q %q %d, want %+v", ligne, id, r, n, want)
		}
	}
}

// TestDecoupeSeuils: the milestones that moved forward on four real projects (5 levels at most) are never stopped
// nor warned; the loops are warned at 7 and stopped at 10; once asked, not again before 6 levels more.
func TestDecoupeSeuils(t *testing.T) {
	sain := []byte("- [x] M48c2f3a : Liaison\n- [ ] M48c2f3b : Textures — Files: a.cpp\n- [ ] M70d2a1 : Hangar\n")
	if a := avertissementDecoupe(sain); a != "" {
		t.Errorf("5 levels warned: %q", a)
	}
	if id, _, _ := decoupeADecider(sain, nil); id != "" {
		t.Errorf("5 levels stopped: %s", id)
	}
	a := avertissementDecoupe([]byte("- [x] M132b2b2b2a : idea ruled out\n- [ ] M132b2b2b2b : one more measure\n- [ ] M133 : x\n"))
	if !strings.Contains(a, "`M132` keeps being split") || !strings.Contains(a, "`M132b2b2b2b`, comes from `M132` split again and again (7 levels)") || !strings.Contains(a, "At 10 levels") {
		t.Errorf("7 levels: %q", a)
	}
	if a := avertissementDecoupe([]byte("- [ ] M132b2b2b2 : y\n")); a != "" {
		t.Errorf("6 levels warned: %q", a)
	}
	// a deep milestone that is not the next one: the next cycle does not work on it, nothing said
	if a := avertissementDecoupe([]byte("- [ ] M2 : x\n- [ ] M132b2b2b2b2 : y\n")); a != "" {
		t.Errorf("warned about a later milestone: %q", a)
	}
	plan := []byte("- [ ] M2 : x\n- [ ] M132b2b2b2 : y\n- [ ] M140b2b2b2b2b2 : z\n")
	if id, r, n := decoupeADecider(plan, nil); id != "M140b2b2b2b2b2" || r != "M140" || n != 10 {
		t.Errorf("10 levels: %q %q %d", id, r, n)
	}
	if id, _, _ := decoupeADecider(plan, map[string]int{"M140": 10}); id != "" {
		t.Errorf("asked again at once: %s", id)
	}
	plus := []byte("- [ ] M140b2b2b2b2b2b2b2b2 : z\n")
	if id, _, n := decoupeADecider(plus, map[string]int{"M140": 10}); id != "M140b2b2b2b2b2b2b2b2" || n != 16 {
		t.Errorf("6 levels deeper: %q %d", id, n)
	}
	if id, _, _ := decoupeADecider([]byte("- [x] M140b2b2b2b2b2 : done\n"), nil); id != "" {
		t.Errorf("a ticked milestone stopped: %s", id)
	}
}

func TestDecoupeDemandesEtTaches(t *testing.T) {
	prive := t.TempDir()
	noterDemandeDecoupe(prive, "M132", 10)
	noterDemandeDecoupe(prive, "M98", 12)
	noterDemandeDecoupe(prive, "M132", 16)
	if d := lireDemandesDecoupe(prive); len(d) != 2 || d["M132"] != 16 || d["M98"] != 12 {
		t.Errorf("noted: %v", d)
	}

	projet := t.TempDir()
	ecrire := func(statut string) {
		_ = os.MkdirAll(filepath.Join(projet, ".athanor", "for-you"), 0o755)
		_ = os.WriteFile(filepath.Join(projet, ".athanor", "for-you", "tasks.json"), []byte(`{"suivant":2,"taches":[{"id":"T1","titre":"M132?","jalons":["M132","M132b2b2b2b2b2"],"statut":"`+statut+`"}]}`), 0o644)
	}
	if tacheDecoupeOuverte(projet, "M132") {
		t.Error("no task, yet blocked")
	}
	ecrire("ouverte")
	if !tacheDecoupeOuverte(projet, "M132") || tacheDecoupeOuverte(projet, "M13") || tacheDecoupeOuverte(projet, "M1322") {
		t.Error("open task: M132 only")
	}
	ecrire("resolue")
	if tacheDecoupeOuverte(projet, "M132") {
		t.Error("closed task still blocks")
	}

	b := butDecisionDecoupe("M132b2b2b2b2b2", "M132", 10, "Write in English.")
	if !strings.Contains(b, "--milestone M132,M132b2b2b2b2b2 with") || !strings.Contains(b, "No code") || !strings.HasSuffix(b, "Write in English.") {
		t.Errorf("goal: %q", b)
	}
	// an identifier too long for a task (20 characters): the root alone
	if b := butDecisionDecoupe("M132b2b2b2b2b2b2b2b2b2", "M132", 18, ""); !strings.Contains(b, "--milestone M132 with") {
		t.Errorf("long identifier: %q", b)
	}
}
