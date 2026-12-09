package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestJalonsDansCommits: the milestone stays out of commit messages unless COMMIT_MILESTONE=1, read from this
// process's environment (the pilot) or else from the kit's .env (the app).
func TestJalonsDansCommits(t *testing.T) {
	avant, existait := os.LookupEnv("COMMIT_MILESTONE")
	_ = os.Unsetenv("COMMIT_MILESTONE")
	t.Cleanup(func() {
		if existait {
			_ = os.Setenv("COMMIT_MILESTONE", avant)
		}
	})
	kit := t.TempDir()
	if jalonsDansCommits(kit) || jalonsDansCommits("") {
		t.Fatal("no setting: off")
	}
	if err := os.WriteFile(filepath.Join(kit, ".env"), []byte("MODEL=opus\nCOMMIT_MILESTONE=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !jalonsDansCommits(kit) || jalonsDansCommits("") {
		t.Fatal("the kit's .env: on for the app, the pilot reads its own environment")
	}
	projet := t.TempDir()
	_ = os.MkdirAll(filepath.Join(projet, ".athanor"), 0o755)
	_ = os.WriteFile(filepath.Join(projet, ".athanor", "PLAN.md"), []byte("# Plan\n\n- [x] M2 Reading the forecast\n- [ ] M3 Watering calendar — a calendar of the days to water\n"), 0o644)
	for _, c := range []struct {
		env, encours, ouvrier, fusion string
		consigne                      bool
	}{
		{"0", "Watering calendar (in progress)", "", "Merge a parallel worker's work", false},
		{"1", "M3 Watering calendar (in progress)", "M4: ", "Merge auto/M4 (worker M4)", true},
	} {
		t.Setenv("COMMIT_MILESTONE", c.env)
		if m := messageEnCours(projet); m != c.encours {
			t.Errorf("%s: in progress %q", c.env, m)
		}
		if p, f := prefixeCommitJalon("M4"), messageFusionOuvrier("M4"); p != c.ouvrier || f != c.fusion {
			t.Errorf("%s: worker %q, merge %q", c.env, p, f)
		}
		b := consignesOuvrierParallele("M4", "M4 Reminders — a reminder a day", false, false)
		if strings.Contains(b, "git commit -m \"M4: ") != c.consigne || !strings.Contains(b, `-m "Milestone: Reminders"`) {
			t.Errorf("%s: worker's brief", c.env)
		}
	}
	// 3.6.1: the Milestone: line, the milestone's title without its number
	for avant, apres := range map[string]string{"M3: Watering calendar": "Watering calendar", "M3 Watering calendar": "Watering calendar",
		"M12b1 : Lag analysis": "Lag analysis", "Watering calendar": "Watering calendar", "M3": "M3"} {
		if x := titreSansNumero(avant); x != apres {
			t.Errorf("titreSansNumero(%q) = %q, want %q", avant, x, apres)
		}
	}
	b, err := os.ReadFile(filepath.Join("..", "template", "CLAUDE.md"))
	if err != nil || strings.Contains(string(b), "`M3:") || strings.Contains(string(b), "`Mn:") || !strings.Contains(string(b), "never a milestone's number") &&
		!strings.Contains(string(b), "Never a milestone's number") {
		t.Fatal("the template keeps the milestones out of commit messages")
	}
	// the subject says what changes in the files, never a mere step; the last line names the milestone
	for _, x := range []string{"what changes in the files", "Never a mere step of the work", "`Record …`", "`Milestone: ` then its title **without its number**"} {
		if !strings.Contains(string(b), x) {
			t.Errorf("the template's commit rule misses %q", x)
		}
	}
}
