package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// atelierOccupe: a linked project whose full check takes 30 min and ended long ago, while Daemon keeps the computer.
func atelierOccupe(t *testing.T, plan string) (projet, etat string) {
	t.Helper()
	projet, _ = bancAvance(t)
	etat = filepath.Join(projet, ".athanor")
	ecrireFichier(t, filepath.Join(etat, "PLAN.md"), plan, 0o644)
	ecrireFichier(t, filepath.Join(etat, "group", "GROUP.md"), "x\n", 0o644)
	c, _ := json.Marshal(passageCheck{Fini: time.Now().Add(-5 * time.Hour).Unix(), Duree: 1800})
	ecrireFichier(t, filepath.Join(etat, ".verif", "athanor-full-check.json"), string(c), 0o644)
	r, _ := json.Marshal(ReserveGroupe{Projet: "Daemon", Fin: time.Now().Add(30 * time.Minute)})
	ecrireFichier(t, filepath.Join(etat, filepath.FromSlash(fichierOrdinateur)), string(r), 0o644)
	permettreReport(etat, true)
	t.Setenv("PROJECT", projet)
	t.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", "0")
	return projet, etat
}

// TestCheckRemis: the full check is put off while another project keeps the computer, four milestones at most, never a
// stage's end nor the last milestone, and never in a mode with checks of its own.
func TestCheckRemis(t *testing.T) {
	_, etat := atelierOccupe(t, "- [ ] M2: b\n- [ ] M3: c\n- [ ] M4: d\n")
	fond := map[string]any{"tool_input": map[string]any{"run_in_background": true}}
	check := "timeout 3600 bash .athanor/check.sh > .athanor/.verif/full.log 2>&1"
	if s := gardeCheckComplet(check, fond); !strings.Contains(s, "Daemon keeps the computer") || !strings.Contains(s, "Do not wait for it") {
		t.Fatal("not put off:", s)
	}
	if d := lireCheckDu(etat, 0); !slices.Equal(d.Jalons, []string{"M2"}) {
		t.Fatalf("not noted: %+v", d)
	}
	if s := gardeCheckComplet("bash .athanor/check.sh quick m2", fond); s != "" {
		t.Error("the quick check is refused:", s)
	}
	attend := map[string]any{"background_tasks": []any{map[string]any{"type": "bash", "command": "until …"}}}
	if s := gardeFinTour(attend); !strings.Contains(s, "Do not wait for the computer that Daemon keeps") {
		t.Error("the end of a turn:", s)
	}
	if s := gardeFinTour(attend); s != "" {
		t.Error("told twice:", s)
	}
	noterCheckDu(etat, 0, "M5", "M6", "M7", "M7")
	plan := []byte("- [ ] M8: b\n- [ ] M9: c\n")
	c := cadenceCheckComplet(etat, time.Now())
	if n := placesCheckDu(etat, plan, c); n != 0 {
		t.Errorf("four are owed: %d more", n)
	}
	if n := placesCheckDu(etat, []byte("- [ ] M7: b\n- [ ] M9: c\n"), c); n != 1 {
		t.Errorf("the one under way is counted already: %d", n)
	}
	c.fini = time.Now().Add(time.Minute) // a full check ended since
	if n := placesCheckDu(etat, plan, c); n != maxChecksDus {
		t.Errorf("covered by a full check: %d", n)
	}
	for nom, p := range map[string]string{"the last milestone": "- [ ] M8: b\n", "a stage's end": "- [ ] S2: Stage 2/3 — x\n- [ ] M9: c\n"} {
		if n := placesCheckDu(etat, []byte(p), c); n != 0 {
			t.Errorf("%s: %d", nom, n)
		}
	}
	_ = os.Remove(filepath.Join(etat, ".verif", fichierCheckDu))
	permettreReport(etat, false) // the fast mode's final verification, for instance
	if s := gardeCheckComplet(check, fond); !strings.Contains(s, "cannot be put off") || !strings.Contains(s, attendreOrdinateur) {
		t.Error("it must be waited for:", s)
	}
	_ = os.Remove(filepath.Join(etat, filepath.FromSlash(fichierOrdinateur)))
	if s := gardeCheckComplet(check, fond); s != "" {
		t.Error("free, and refused:", s)
	}
	if s := gardeBash([]byte(`{"tool_input":{"command":` + string(must(json.Marshal(attendreOrdinateur))) + `,"run_in_background":true}}`)); s != "" {
		t.Error("the wait it asks for is refused:", s)
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

// TestSansCotes: a milestone set aside takes with it those that need it, never the last one.
func TestSansCotes(t *testing.T) {
	plan := "# Plan\n- [x] M1: a\n- [ ] M2: b — Files: x. Depends on: M1.\n- [ ] M3: c. Depends on: M2.\n  - note\n- [ ] M4: d. Depends on: M1.\n- [ ] M5: the delivery\n"
	p, libre := sansCotes([]byte(plan), []string{"M2"})
	if !libre || strings.Contains(string(p), "M2: b") || strings.Contains(string(p), "M3: c") || !strings.Contains(string(p), "- [ ] M4: d") || !strings.Contains(string(p), "- [x] M1: a\n") || !strings.Contains(string(p), "M5") {
		t.Errorf("M2 aside:\n%s", p)
	}
	if p, libre := sansCotes([]byte(plan), []string{"M2", "M4"}); libre || string(p) != plan {
		t.Errorf("only the delivery left:\n%s", p)
	}
	if _, libre := sansCotes([]byte("- [ ] M2: b\n- [ ] S1: Stage 1/2 — x\n- [ ] S2: Stage 2/2 — y\n"), []string{"M2"}); libre {
		t.Error("the stage's end needs them all")
	}
	if p, libre := sansCotes([]byte(plan), nil); !libre || string(p) != plan {
		t.Error("nothing aside")
	}
	etat := t.TempDir()
	ecrireFichier(t, filepath.Join(etat, filepath.FromSlash(fichierCotes)), `["M2"]`, 0o644)
	if p := planLibre(etat, []byte(plan)); strings.Contains(string(p), "M2: b") {
		t.Error("the pilot takes it all the same")
	}
}

// TestGroupeCotes: a milestone that needs another project is set aside at once, the principal lead settles it, it comes
// back when the other project says what it offers, and a project with nothing else to build waits.
func TestGroupeCotes(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	b.s.arretTest = func(p Projet) (string, error) { b.arrets = append(b.arrets, p.Nom); return "", nil }
	panel := b.projet("Panel")
	aside := filepath.Join(panel.Atelier(), filepath.FromSlash(fichierCotes))
	bloquer := func(j string) (string, error) {
		return b.outil("Panel", "groupe_message", `{"genre":"bloque","jalon":"`+j+`","a":"Daemon","texte":"no /start route"}`)
	}
	ecrireEssai(t, panel.Plan(), "- [ ] M1: a\n- [ ] M2: b\n- [ ] M3: c\n- [ ] M4: the delivery\n")
	if _, err := bloquer("M9"); err == nil {
		t.Error("a milestone that is not in the plan")
	}
	s, err := bloquer("M1")
	if err != nil || !strings.Contains(s, "go on now with M2") || lire(t, aside) != `["M1"]` {
		t.Fatal(s, err)
	}
	decision := `{"resume":"Later.","jalons":[{"projet":"Panel","jalon":"M1","faire":"attendre"}]}`
	b.chef = func(string) string { return "<decision>" + decision + "</decision>" }
	b.s.avancerGroupe(id)
	if d := b.demandes[len(b.demandes)-1]; !strings.Contains(d, "M1 needs Daemon: no /start route") || len(b.groupe(id).projet("Panel").Cotes) != 1 || len(b.groupe(id).pourPrincipal()) != 0 {
		t.Fatalf("not settled once: %+v", b.groupe(id).projet("Panel"))
	}
	if s, _ := b.outil("Panel", "groupe", `{}`); !strings.Contains(s, "**M1** waits for Daemon") {
		t.Error("its lead is not told")
	}
	// built with a stand-in
	if _, err := bloquer("M2"); err != nil {
		t.Fatal(err)
	}
	decision = `{"resume":"Use a stand-in.","jalons":[{"projet":"Panel","jalon":"M2","faire":"remplacer"}]}`
	b.s.avancerGroupe(id)
	if c := b.groupe(id).projet("Panel").Cotes; len(c) != 1 || c[0].Jalon != "M1" || lire(t, aside) != `["M1"]` {
		t.Errorf("a stand-in: %+v", c)
	}
	// nothing else left: it waits, and its pilot stops after its cycle
	if _, err := bloquer("M2"); err != nil {
		t.Fatal(err)
	}
	if _, err := bloquer("M3"); err == nil || !strings.Contains(err.Error(), "attente") {
		t.Error("nothing else could be built, and accepted:", err)
	}
	decision = `{"resume":"x"}`
	ecrireEssai(t, panel.Plan(), "- [ ] M1: a\n- [ ] M2: b\n- [x] M3: c\n- [ ] M4: the delivery\n")
	b.s.avancerGroupe(id)
	if p := b.groupe(id).projet("Panel"); p.Attend != "Daemon" || !slices.Contains(b.arrets, "Panel") {
		t.Errorf("it goes on with nothing to build: %+v %v", p, b.arrets)
	}
	// the daemon says what it offers now: everything comes back
	time.Sleep(1100 * time.Millisecond)
	if _, err := b.outil("Daemon", "groupe_message", `{"genre":"fiche","texte":"POST /start"}`); err != nil {
		t.Fatal(err)
	}
	b.s.avancerGroupe(id)
	if p := b.groupe(id).projet("Panel"); p.Attend != "" || len(p.Cotes) != 0 || fichierRegulierPilote(aside) {
		t.Errorf("not back: %+v", p)
	}
	// stopped by the principal lead; a wrong word is sent back
	ecrireEssai(t, panel.Plan(), "- [ ] M1: a\n- [ ] M2: b\n- [ ] M4: the delivery\n")
	time.Sleep(1100 * time.Millisecond)
	if _, err := bloquer("M1"); err != nil {
		t.Fatal(err)
	}
	if err := b.s.verifierDecision(b.groupe(id), DecisionPrincipal{Jalons: []DecisionJalon{{Projet: "Panel", Jalon: "M1", Faire: "wait"}}}); err == nil {
		t.Error("a wrong decision is applied")
	}
	b.arrets, decision = nil, `{"resume":"Stop.","jalons":[{"projet":"Panel","jalon":"M1","faire":"arreter"}]}`
	b.s.avancerGroupe(id)
	if p := b.groupe(id).projet("Panel"); p.Attend != "Daemon" || !slices.Contains(b.arrets, "Panel") {
		t.Errorf("not stopped: %+v %v", p, b.arrets)
	}
}

// TestOrdinateurRendu: the others know at once who keeps the computer, and it is given back once the check has passed.
func TestOrdinateurRendu(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	b.chef = func(string) string { return `<decision>{"resume":"x"}</decision>` }
	panel, daemon := b.projet("Panel"), b.projet("Daemon")
	verif := filepath.Join(panel.Atelier(), ".verif")
	passe := func(debut time.Time, texte string) {
		ecrireEssai(t, filepath.Join(verif, "full.log"), texte)
		c, _ := json.Marshal(passageCheck{Journal: filepath.Join(verif, "full.log"), Debut: debut.Unix()})
		ecrireEssai(t, filepath.Join(verif, "athanor-full-check.json"), string(c))
	}
	passe(time.Now().Add(-time.Hour), "CHECK: PASSED\n") // before it was kept
	if _, err := b.outil("Panel", "groupe_message", `{"genre":"reserve","texte":"full check"}`); err != nil {
		t.Fatal(err)
	}
	if r := ordinateurPris(daemon.Atelier()); r == nil || r.Projet != "Panel" || ordinateurPris(panel.Atelier()) != nil {
		t.Fatalf("not told at once: %+v", r)
	}
	b.s.avancerGroupe(id)
	if b.groupe(id).reservePar() == nil {
		t.Fatal("given back for an old check")
	}
	passe(time.Now(), "CHECK: FAILED\n")
	b.s.avancerGroupe(id)
	if b.groupe(id).reservePar() == nil {
		t.Fatal("given back while what failed is run again")
	}
	passe(time.Now(), "CHECK: PASSED\n")
	b.s.avancerGroupe(id)
	if b.groupe(id).reservePar() != nil || ordinateurPris(daemon.Atelier()) != nil {
		t.Error("still kept after the check passed")
	}
	if s, err := b.outil("Panel", "groupe_message", `{"genre":"libre","texte":"done"}`); err != nil || !strings.Contains(s, "free already") {
		t.Error(s, err)
	}
	// its pilot is gone
	if _, err := b.outil("Panel", "groupe_message", `{"genre":"reserve","texte":"full check"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := modifierGroupe(id, func(m *Mission) error {
		m.Groupe.Reserve.Debut = time.Now().Add(-10 * time.Minute)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(verif, "athanor-full-check.json"))
	b.finir("Panel")
	if !b.s.reserveFinie(b.groupe(id)) {
		t.Error("kept by a project that is not at work")
	}
}

// bancProjetsLies: a real pilot, its full check due, while Daemon keeps the computer and M1 needs another project: M3 is
// built first, four milestones close with the quick check, then the full one is asked; M1 comes before the last one.
func bancProjetsLies(t *testing.T, bin string) {
	kit := preparerKitEssaiPilote(t, bin)
	faux := filepath.Join(kit, "fake-claude.sh")
	ecrireFichier(t, faux, strings.ReplaceAll(scriptFauxClaudeChaine, "\r\n", "\n"), 0o755)
	projet := filepath.Join(dossierEssaiPilote(t), "projet")
	at := filepath.Join(projet, ".athanor")
	ecrireFichier(t, filepath.Join(at, "REQUEST.md"), "# My Request\n\nBuild an app.\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "check.sh"), "#!/bin/bash\necho 'CHECK: PASSED'\n", 0o755)
	ecrireFichier(t, filepath.Join(at, "PLAN.md"), "# Plan\n- [ ] M1 : a\n- [ ] M2 : b — Depends on: M1.\n- [ ] M3 : c\n- [ ] M4 : d\n- [ ] M5 : e\n- [ ] M6 : f\n- [ ] M7 : g\n- [ ] M8 : h\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "group", "GROUP.md"), "x\n", 0o644)
	ecrireFichier(t, filepath.Join(at, filepath.FromSlash(fichierCotes)), `["M1"]`, 0o644)
	ecrireFichier(t, filepath.Join(at, filepath.FromSlash(fichierOrdinateur)), string(must(json.Marshal(ReserveGroupe{Projet: "Daemon", Fin: time.Now().Add(50 * time.Minute)}))), 0o644)
	ecrireFichier(t, filepath.Join(at, ".verif", "athanor-full-check.json"), string(must(json.Marshal(passageCheck{Fini: time.Now().Add(-5 * time.Hour).Unix(), Duree: 1800}))), 0o644)
	sortie := executerPilote(t, bin, kit, projet, faux, []string{"CLOSE_AFTER_MILESTONE=1", "SECONDS_PER_MINUTE=60"})
	b, _ := os.ReadFile(filepath.Join(at, "cycles_vus"))
	v := strings.TrimSpace(string(b))
	i, j := strings.Index(v, "M7"), strings.Index(v, "M1")
	if !strings.HasPrefix(v, "[M3 M4 M5 M6] ") || i < 0 || j < i || strings.Index(v, "M8") < j {
		t.Errorf("cycles: %s", v)
	}
	if n := strings.Count(sortie, "owed, the linked project Daemon keeps the computer"); n != 1 || !strings.Contains(sortie, "min): asked in this cycle") {
		t.Errorf("the full check put off %d time(s), wanted once, then asked", n)
	}
	if d := lireCheckDu(at, 0); !slices.Contains(d.Jalons, "M7") {
		t.Errorf("M7 closed with the full check asked and never run: not counted, %+v", d)
	}
	if t.Failed() {
		sautSiQuarantaine(t, bin)
		t.Logf("pilot output:\n%s", sortie)
	}
}
