package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeuilRelaisAuto(t *testing.T) {
	d := t.TempDir()
	ecrire := func(lignes ...string) string {
		f := filepath.Join(d, "stats.tsv")
		_ = os.WriteFile(f, []byte("horodatage\tcycle\tmodele\tetat\tminutes\tminutes_api\ttours\tcout_usd\tentree\tlu\tecrit\tsortie\tcontexte_max\tcommit\testimation\toptions\n"+strings.Join(lignes, "\n")+"\n"), 0o644)
		return f
	}
	ligne := func(cycle, etat string, ctxK int, options string) string {
		return fmt.Sprintf("2026-11-22T10:00:00\t%s\topus\t%s\t10\t3\t30\t1.5\t10\t1\t1\t1\t%d\tabc\t0\t%s", cycle, etat, ctxK*1000, options)
	}
	if k := seuilRelaisAuto(filepath.Join(d, "absent.tsv")); k != seuilRelaisDefautK {
		t.Errorf("no stats: %d", k)
	}
	// small milestones only (60k): the floor
	var petits []string
	for i := 1; i <= 10; i++ {
		petits = append(petits, ligne(fmt.Sprint(i), "ok", 60, "ponytail"))
	}
	if k := seuilRelaisAuto(ecrire(petits...)); k != seuilRelaisMinK {
		t.Errorf("small milestones: %d, want %d", k, seuilRelaisMinK)
	}
	// too few milestones yet (the framing and the workers do not count): the default
	if k := seuilRelaisAuto(ecrire(ligne("1", "ok", 150, "cadrage"), ligne("2", "ok", 90, ""), ligne("2·M3", "ok", 90, ""))); k != seuilRelaisDefautK {
		t.Errorf("few milestones: %d", k)
	}
	// each milestone relayed once at 110k then finished at 100k: (110-30)+100 = 180k needed, +15 % = 207 → 210
	var gros []string
	for i := 1; i <= 10; i++ {
		gros = append(gros, ligne(fmt.Sprint(2*i), "relais", 110, "ponytail"), ligne(fmt.Sprint(2*i+1), "ok", 100, "ponytail"))
	}
	if k := seuilRelaisAuto(ecrire(gros...)); k != 210 {
		t.Errorf("relayed milestones: %d, want 210", k)
	}
	// huge milestones: the ceiling
	var enormes []string
	for i := 1; i <= 10; i++ {
		enormes = append(enormes, ligne(fmt.Sprint(3*i), "relais", 200, ""), ligne(fmt.Sprint(3*i+1), "relais", 200, ""), ligne(fmt.Sprint(3*i+2), "ok", 150, ""))
	}
	if k := seuilRelaisAuto(ecrire(enormes...)); k != seuilRelaisMaxK {
		t.Errorf("huge milestones: %d, want %d", k, seuilRelaisMaxK)
	}
}

// TestSeuilRelaisConnexion (4.0.0): a session on a small AI hands over before its window is full, never later.
func TestSeuilRelaisConnexion(t *testing.T) {
	ia := func(env map[string]string) connexionClaude {
		return connexionClaude{Mode: modeConnexionIA, IA: &FicheIA{Env: env}}
	}
	niveau := func(n int, chef string) connexionClaude { // the main model's own context, on a key
		return connexionClaude{Mode: modeConnexionIA, Chef: chef, IA: &FicheIA{Modeles: map[string]string{"sonnet": "moyen", "opus": "gros"}, Contextes: map[string]int{"sonnet": n}}}
	}
	for _, c := range []struct {
		seuil int
		cx    connexionClaude
		veut  int
	}{
		{200, ia(map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "64000"}), 48},   // Ollama
		{200, ia(map[string]string{"CLAUDE_CODE_MAX_CONTEXT_TOKENS": "131072"}), 98},   // a 128K service
		{200, ia(map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "786432"}), 200}, // DeepSeek: wider than the threshold
		{0, ia(map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "64000"}), 0},      // no relay asked: none
		{200, ia(nil), 200}, // a service that says nothing
		{200, connexionClaude{Mode: modeConnexionAbonnement}, 200},                   // Claude's own
		{40, ia(map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "64000"}), 40},  // already under it
		{200, ia(map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "32000"}), 0},  // too small: a fresh session starts past 24K
		{200, ia(map[string]string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW": "54000"}), 40}, // the smallest that still relays
		{200, niveau(1_000_000, ""), 200},                                            // a 1M model: the setting
		{200, niveau(64_000, ""), 48},                                                // a 64K one: three quarters of it
		{200, niveau(64_000, "claude-opus"), 200},                                    // another level's model: the fiche's (none here)
		{200, niveau(64_000, "moyen[1m]"), 48},                                       // the service's own name of it
	} {
		if g := seuilRelaisConnexion(c.seuil, c.cx); g != c.veut {
			t.Errorf("%d on %+v: %d, want %d", c.seuil, c.cx.IA, g, c.veut)
		}
	}
}
