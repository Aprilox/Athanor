package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// kitCles: a tool folder with these keys, and these projects (their folders created) with their own settings.
func kitCles(t *testing.T, l []ConnexionClaude, reglages map[string]map[string]string, projets ...string) (string, map[string]Projet) {
	t.Helper()
	reglagesTest(t) // its own configuration, no project setting
	t.Cleanup(func() {
		_ = os.Remove(filepath.Join(filepath.Dir(fichierReglagesProjets()), "reglages_projets-avant-5.3.0.json"))
	})
	kit, m := t.TempDir(), map[string]Projet{}
	ecrireFichier(t, filepath.Join(kit, ".env"), "MODEL=opus\n", 0o600)
	if err := os.MkdirAll(filepath.Join(kit, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	cf := lireConfig()
	cf.Kit, cf.Projets = kit, nil
	for _, nom := range projets {
		p := Projet{Nom: nom, Dossier: t.TempDir()}
		m[nom] = p
		cf.Projets = append(cf.Projets, p)
	}
	if err := ecrireConfig(cf); err != nil {
		t.Fatal(err)
	}
	if err := ecrireConnexions(kit, l); err != nil {
		t.Fatal(err)
	}
	if len(reglages) > 0 {
		if err := ecrireReglagesProjets(reglages); err != nil {
			t.Fatal(err)
		}
	}
	return kit, m
}

var clesEssai = []ConnexionClaude{
	{ID: "aa", Nom: "Max", Type: modeConnexionAbonnement, Secret: "temoin-a", Actif: true},
	{ID: "bb", Nom: "Pro", Type: modeConnexionAbonnement, Secret: "temoin-b", Actif: true, Seuil: 80},
	{ID: "cc", Nom: "API", Type: modeConnexionAPI, Secret: "temoin-c", Actif: false},
	{ID: "dd", Nom: "Router", Type: modeConnexionIA, Fiche: "openrouter", Secret: "temoin-d", Actif: false},
}

// 5.3.0: what every project did before stays: its keys, its smart quota, Always go on's limits; once.
func TestMigrerClesProjets(t *testing.T) {
	kit, p := kitCles(t, clesEssai, map[string]map[string]string{
		"siennes": {"connexions": "cc,aa", "intelligent": "0", "quota_five_hour@aa": "50:pause"},
		"parties": {"connexions": "zz"},
		"propres": {"intelligent_cles": "aa", "leger": "5", "continu": "0", "quota_five_hour@aa": "50:pause"},
		"suite":   {"continu": "1", "quota_five_hour@aa": "50:pause", "permission": "auto"},
	}, "defaut", "siennes", "parties", "propres", "suite")
	regles := filepath.Join(kit, "logs", "quota-arret.json")
	ecrireFichier(t, regles, `{"five_hour":{"seuil":70,"action":"apres"},"seven_day":{"seuil":95,"action":"bascule"}}`, 0o644)
	ecrireFichier(t, fichierQuotaIntelligent(kit), `{"actif":true,"leger":10,"prevision":true,"sonde_min":60}`, 0o644)
	if err := migrerClesProjets(kit); err != nil {
		t.Fatal(err)
	}
	veut := map[string]map[string]string{
		"defaut":  {"connexions": "aa,bb", "intelligent": "1", "leger": "10"},
		"siennes": {"connexions": "cc,aa", "quota_five_hour@aa": "50:pause"},
		"parties": {"connexions": "aa,bb", "intelligent": "1", "leger": "10"},
		"propres": {"connexions": "aa,bb", "intelligent": "1", "intelligent_cles": "aa", "leger": "5", "quota_five_hour@aa": "50:pause"},
		// Settings' limits alone played there, each one taking the next key (bb's own 80 % did already)
		"suite": {"connexions": "aa,bb", "intelligent": "1", "leger": "10", "permission": "auto", "quota_five_hour@aa": "70:bascule"},
	}
	if g := lireReglagesProjets(); !reflect.DeepEqual(g, veut) {
		t.Fatalf("settings:\n%v\nwant\n%v", g, veut)
	}
	q := lireQuotaIntelligent(kit)
	if q.Actif || q.Continu || q.Leger != 0 || !q.ParProjet || !q.Prevision || q.SondeMin != 60 {
		t.Fatalf("smart quota: %+v", q)
	}
	if !existeP(filepath.Join(filepath.Dir(fichierReglagesProjets()), "reglages_projets-avant-5.3.0.json")) {
		t.Fatal("the file of before is not kept")
	}
	if ids := connexionsDuProjet(p["parties"].Dossier); !reflect.DeepEqual(ids, []string{"aa", "bb"}) {
		t.Fatalf("keys of parties: %v", ids)
	}
	// a second start changes nothing, even with a project whose keys are to be chosen
	if _, err := definirReglageProjet("defaut", "connexions", aucuneCle); err != nil {
		t.Fatal(err)
	}
	if err := migrerClesProjets(kit); err != nil || lireReglagesProjets()["defaut"]["connexions"] != aucuneCle {
		t.Fatalf("again: %v, %v", err, lireReglagesProjets()["defaut"])
	}
}

// A project runs on the keys it ticked and never on another; removed, its key leaves it.
func TestClesDuProjet(t *testing.T) {
	kit, p := kitCles(t, clesEssai, map[string]map[string]string{"a": {"connexions": "aa", "quota_five_hour@aa": "50:bascule"}, "b": {"connexions": "bb,aa"}, "vide": {"connexions": aucuneCle}}, "a", "b", "vide", "ancien")
	if sansCle(kit, p["a"].Dossier) || !sansCle(kit, p["vide"].Dossier) || sansCle(kit, p["ancien"].Dossier) {
		t.Fatal("which projects have no key")
	}
	if v := clesDepart(kit); v != aucuneCle {
		t.Fatalf("a new project with several keys: %q", v)
	}
	touches, vides, err := oublierCle("aa")
	if err != nil || !reflect.DeepEqual(touches, []string{"a", "b"}) || !reflect.DeepEqual(vides, []string{"a"}) {
		t.Fatalf("removed: %v %v %v", touches, vides, err)
	}
	if g := lireReglagesProjets(); !reflect.DeepEqual(g["a"], map[string]string{"connexions": aucuneCle}) || g["b"]["connexions"] != "bb" {
		t.Fatalf("after: %v", g)
	}
	if err := ecrireConnexions(kit, clesEssai[1:2]); err != nil {
		t.Fatal(err)
	}
	if !sansCle(kit, p["a"].Dossier) {
		t.Fatal("a must wait for a key, never take bb by itself")
	}
	if v := clesDepart(kit); v != "bb" {
		t.Fatalf("a new project with one key: %q", v)
	}
	if err := donnerCle("bb", []string{"a", "b", "vide"}); err != nil {
		t.Fatal(err)
	}
	if g := lireReglagesProjets(); g["a"]["connexions"] != "bb" || g["b"]["connexions"] != "bb" || g["vide"]["connexions"] != "bb" {
		t.Fatalf("given: %v", g)
	}
	// a list changed: the project that never chose keeps what it runs on
	if err := figerCles(clesEssai); err != nil || lireReglagesProjets()["ancien"]["connexions"] != "aa,bb" {
		t.Fatalf("kept: %v %v", err, lireReglagesProjets()["ancien"])
	}
}

// The lead's keys with "releve"; the models of each role on an AI service.
func TestReleveEtModelesIA(t *testing.T) {
	_, p := kitCles(t, clesEssai, map[string]map[string]string{"a": {"connexions": "dd,aa,cc"}}, "a")
	definir := func(cle, v string) {
		t.Helper()
		if _, err := definirReglageProjet("a", cle, v); err != nil {
			t.Fatalf("%s=%s: %v", cle, v, err)
		}
	}
	for _, c := range []struct {
		releve string
		veut   []string
	}{{"", []string{"dd", "aa", "cc"}}, {releveAttendre, []string{"dd"}}, {iaClaude, []string{"dd", "aa", "cc"}}} {
		definir("releve", c.releve)
		if g := connexionsDuProjet(p["a"].Dossier); !reflect.DeepEqual(g, c.veut) {
			t.Errorf("releve %q: %v, want %v", c.releve, g, c.veut)
		}
	}
	definir("modele:MODEL@openrouter", "haiku")
	definir("modele:SUBAGENT_MODEL@openrouter", "sonnet")
	for _, x := range [][2]string{{"modele:MODEL@openrouter", "gpt"}, {"modele:FRAMING_MODEL@openrouter", "opus"}, {"modele:MODEL@../x", "opus"}} {
		if _, err := definirReglageProjet("a", x[0], x[1]); err == nil {
			t.Errorf("%s=%s accepted", x[0], x[1])
		}
	}
	c := connexionClaude{ID: "dd", Mode: modeConnexionIA, Fiche: "openrouter", Roles: modelesRoles(p["a"].Dossier, "openrouter")}
	pi := &pilote{model: "opus", modeleCycle: "opus"}
	if m := pi.modeleChef(c); m != "haiku" {
		t.Errorf("lead on the service: %q", m)
	}
	if m := pi.modeleChef(connexionClaude{ID: "aa", Mode: modeConnexionAbonnement}); m != "opus" {
		t.Errorf("lead on Claude: %q", m)
	}
	if pi.modeleCycle = "sonnet"; pi.modeleChef(c) != "sonnet" { // framing, fallback, lighter: as asked
		t.Errorf("another model of the cycle: %q", pi.modeleChef(c))
	}
	if m := c.duRole("WORKER_MODEL", "opus"); m != "opus" {
		t.Errorf("workers without their own: %q", m)
	}
}
