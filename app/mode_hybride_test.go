package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestZonesPlan(t *testing.T) {
	const m = "- [x] M1 : a\n  - [x] Test zone: M1.\n- [ ] M2 : b\n- [ ] M3 : c\n  - [ ] Test zone (sensitive): M2, M3. Why: accounts.\n- [ ] M4 : d\n"
	for nom, c := range map[string]struct{ plan, due, groupe string }{
		"a group ahead":       {m, "", "M2 M3"},
		"due, and the next":   {strings.NewReplacer("[ ] M2", "[x] M2", "[ ] M3", "[x] M3").Replace(m) + "- [ ] M5 : e\n  - [ ] Test zone: M4, M5.\n- [ ] M6 : f\n", "M2, M3. Why: accounts.", "M4 M5"},
		"half a group":        {strings.Replace(m, "[ ] M2", "[x] M2", 1), "", "M3"},
		"no zone":             {"- [ ] M1 : a\n- [ ] M2 : b\n", "", ""},
		"past a stage":        {"- [ ] M1 : a\n- [ ] S2: Stage 2/2 — b\n- [ ] M3 : c\n  - [ ] Test zone: M3.\n- [ ] M4 : d\n", "", "M1"},
		"never the delivery":  {"- [ ] M1 : a\n- [ ] M2 : b\n  - [ ] Test zone: all.\n", "", "M1"},
		"everything ticked":   {"- [x] M1 : a\n  - [ ] Test zone: M1.\n", "M1.", ""},
		"not a zone":          {"- [x] M1 : a\n- [ ] Test zone: at the margin\n- [ ] M2 : b\n", "", ""},
		"Windows line ending": {"- [x] M1 : a\r\n  - [ ] Test zone: M1.\r\n- [ ] M2 : b\r\n", "M1.", ""},
	} {
		z, ids := zonesPlan([]byte(c.plan))
		due := ""
		if z != nil {
			due = z.Texte
		}
		if due != c.due || strings.Join(ids, " ") != c.groupe {
			t.Errorf("%s: due %q, group %v; want %q, %q", nom, due, ids, c.due, c.groupe)
		}
	}
	// the page's plan: a zone is no milestone and no note; the team is out of the title and the details
	v := analyserPlan("- [ ] M2 : b — Files: x.go. Read: DESIGN.md. Team: developer (x), creator (texts).\n  - a note\n  - [ ] Test zone (sensitive): M2.\n")
	if len(v) != 1 || len(v[0].Notes) != 1 || len(v[0].Zones) != 1 || !v[0].Zones[0].Sensible || v[0].Equipe != "developer (x), creator (texts)" || strings.Contains(v[0].Detail+v[0].Fichiers, "Team") {
		t.Errorf("page's plan: %+v", v)
	}
}

func TestHybrideActif(t *testing.T) {
	plan := []byte("- [x] M1 : a\n  - [ ] Test zone: M1.\n- [ ] M2 : b\n- [ ] M3 : c\n  - [ ] Test zone: M2, M3.\n- [ ] M4 : d\n")
	p := &pilote{hybride: true}
	if p.zoneDue(plan) == nil || len(p.enGroupe(plan, 10)) != 2 || len(p.enGroupe(plan, 1)) != 1 {
		t.Error("hybrid: a zone due and a group")
	}
	if maxi, _, _ := p.limitesChaine(); maxi != chaineMaxLibre {
		t.Error("hybrid: the long chain")
	}
	if p.hybride = false; p.zoneDue(plan) == nil || p.enGroupe(plan, 10) != nil {
		t.Error("switched off: the zone due is still closed, no quick checks any more")
	}
	for nom, q := range map[string]*pilote{"fast": {hybride: true, rapide: true}, "parallel": {hybride: true, parallel: true}, "automation": {hybride: true, automatisation: true}} {
		if q.zoneDue(plan) != nil || q.enGroupe(plan, 10) != nil {
			t.Errorf("%s: its own rules", nom)
		}
	}
	if b := butAvecZone("/goal Milestone M2 of x", ZoneTest{Texte: "M1.", Sensible: true}, false); !strings.HasPrefix(b, "/goal First, the test zone \"M1.\"") || !strings.Contains(b, "Then: Milestone M2 of x") || !strings.Contains(b, "critic has reviewed") {
		t.Errorf("goal: %s", b)
	}
	if s := consignesHybride(true, true, false); strings.Contains(s, "launch `critic`") || strings.Contains(s, "no test zone ahead") {
		t.Error("eco: no review at a zone")
	}
	if s := consignesHybride(false, false, false); !strings.Contains(s, "launch `critic`") || !strings.Contains(s, "no test zone ahead") {
		t.Error("a plan with no zone: they are asked for")
	}
}

// TestZoneSeule: a zone of several milestones has a cycle of its own, with its review waited for.
func TestZoneSeule(t *testing.T) {
	for texte, veut := range map[string]bool{"M6 to M8. Why: the world.": true, "M2, M3.": true, "M4. Why: what M1 and M2 save.": false, "all.": false} {
		if grandeZone(ZoneTest{Texte: texte}) != veut {
			t.Errorf("%q: want %v", texte, veut)
		}
	}
	b := butZoneSeule(ZoneTest{Texte: "M6 to M8."}, 30, "French.")
	if !strings.HasPrefix(b, "/goal ") || strings.Contains(b, "Then:") || !strings.Contains(b, "critic has reviewed") || !strings.Contains(b, "after 30 turns. French.") {
		t.Errorf("goal: %s", b)
	}
	if s := consignesHybride(false, true, true); !strings.Contains(s, "Start no milestone") || strings.Contains(s, "tick it and go on") {
		t.Error("the review is not waited for")
	}
	if s := butPoserZones("/goal x"); strings.Contains(s, "committed") {
		t.Error("a commit of the plan is asked, that git may leave out")
	}
}

// TestModeHybrideExclusif: the hybrid mode replaces the fast and parallel modes; the last one chosen wins.
func TestModeHybrideExclusif(t *testing.T) {
	p := Projet{Nom: "t", Dossier: t.TempDir()}
	if err := p.ecrireMode(ModeVue{Hybride: true, Eco: true}); err != nil {
		t.Fatal(err)
	}
	if m := p.LireMode(); !m.Hybride || !m.Eco {
		t.Errorf("hybrid with eco: %+v", m)
	}
	if err := p.ecrireMode(ModeVue{Hybride: true, Rapide: true}); err != nil {
		t.Fatal(err)
	}
	if m := p.LireMode(); m.Hybride || !m.Rapide {
		t.Errorf("fast wins: %+v", m)
	}
}

// bancHybride: the real pilot on a plan with two test zones: the first milestone alone, a group in one session, each
// zone closed at the start of the next cycle, the delivery last. The fake Claude's awk, not sed: 0,/x/ and \n are GNU's only.
func bancHybride(t *testing.T, bin string) {
	kit := preparerKitEssaiPilote(t, bin)
	faux := filepath.Join(kit, "fake-claude.sh")
	script := strings.Replace(scriptFauxClaudeChaine, "liste=$(", `zone=""
case "$but" in "/goal First, the test zone"*)
  zone="zone "; but="/goal ${but#*Then: }"
  awk '!f && /^  - \[ \] Test zone/ { sub(/\[ \]/, "[x]"); f = 1 } { print }' "$ETAT/PLAN.md" > "$ETAT/PLAN.new" && mv "$ETAT/PLAN.new" "$ETAT/PLAN.md" ;;
"/goal In .athanor/PLAN.md, the test zone"*)
  zone="zone only"; but=""
  awk '!f && /^  - \[ \] Test zone/ { sub(/\[ \]/, "[x]"); f = 1 } { print }' "$ETAT/PLAN.md" > "$ETAT/PLAN.new" && mv "$ETAT/PLAN.new" "$ETAT/PLAN.md" ;;
"/goal First, the milestones left"*)
  zone="places "; but="/goal ${but#*Then: }"
  awk '{ print } /^- \[ \] M4 / { print "  - [ ] Test zone: M2 to M4." }' "$ETAT/PLAN.md" > "$ETAT/PLAN.new" && mv "$ETAT/PLAN.new" "$ETAT/PLAN.md" ;;
esac
liste=$(`, 1)
	script = strings.Replace(script, `echo "[$liste] `, `echo "[$zone$liste] `, 1)
	if err := os.WriteFile(faux, []byte(strings.ReplaceAll(script, "\r\n", "\n")), 0o755); err != nil {
		t.Fatal(err)
	}
	projet := filepath.Join(dossierEssaiPilote(t), "projet")
	at := filepath.Join(projet, ".athanor")
	_ = os.MkdirAll(at, 0o755)
	ecrireFichier(t, filepath.Join(at, "REQUEST.md"), "# My Request\n\nBuild an app.\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "check.sh"), "#!/bin/bash\necho 'CHECK: PASSED'\n", 0o755)
	ecrireFichier(t, filepath.Join(at, ".env"), "HYBRID=1\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "PLAN.md"), "# Plan\n- [ ] M1 : a\n  - [ ] Test zone: M1.\n- [ ] M2 : b\n- [ ] M3 : c\n- [ ] M4 : d\n  - [ ] Test zone: M2 to M4.\n- [ ] M5 : e\n", 0o644)
	sortie := executerPilote(t, bin, kit, projet, faux, []string{"CLOSE_AFTER_MILESTONE=1", "SECONDS_PER_MINUTE=60"})
	b, _ := os.ReadFile(filepath.Join(at, "cycles_vus"))
	if v := strings.TrimSpace(string(b)); v != "[M1] fond=0\n[zone M2 M3 M4] fond=0\n[zone only] fond=0\n[M5] fond=0" {
		t.Errorf("cycles: %s", v)
	}
	for _, veut := range []string{"Hybrid mode on (beta)", "Test zone: M1. This cycle closes it first", "Milestones of this cycle: M2, M3, M4", "Test zone: M2 to M4. This cycle only closes it"} {
		if !strings.Contains(sortie, veut) {
			t.Errorf("log: %q missing", veut)
		}
	}
	if p := (Projet{Nom: "t", Dossier: projet}); !projetLivre(p) || !strings.Contains(p.LireStats()[0].Options, "hybrid") {
		t.Errorf("delivered: %v, stats: %+v", projetLivre(p), p.LireStats())
	}
	// switched on with the plan already written: the zones and one milestone first, then the groups
	projet = filepath.Join(dossierEssaiPilote(t), "projet")
	at = filepath.Join(projet, ".athanor")
	_ = os.MkdirAll(at, 0o755)
	ecrireFichier(t, filepath.Join(at, "REQUEST.md"), "# My Request\n\nBuild an app.\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "check.sh"), "#!/bin/bash\necho 'CHECK: PASSED'\n", 0o755)
	ecrireFichier(t, filepath.Join(at, ".env"), "HYBRID=1\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "PLAN.md"), "# Plan\n- [x] M1 : a\n- [ ] M2 : b\n- [ ] M3 : c\n- [ ] M4 : d\n- [ ] M5 : e\n", 0o644)
	suite := executerPilote(t, bin, kit, projet, faux, []string{"CLOSE_AFTER_MILESTONE=1", "SECONDS_PER_MINUTE=60"})
	b, _ = os.ReadFile(filepath.Join(at, "cycles_vus"))
	if v := strings.TrimSpace(string(b)); v != "[places M2] fond=0\n[M3 M4] fond=0\n[zone only] fond=0\n[M5] fond=0" {
		t.Errorf("plan already written, cycles: %s", v)
	}
	if !strings.Contains(suite, "This plan has no test zone ahead") {
		t.Error("log: the zones to place are missing")
	}
	if t.Failed() {
		sautSiQuarantaine(t, bin)
		t.Logf("pilot output:\n%s\n---\n%s", sortie, suite)
	}
}
