package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func projetNotes(t *testing.T, demande, plan string) Projet {
	t.Helper()
	p := Projet{Nom: "a", Dossier: t.TempDir()}
	ecrireEssai(t, p.Demande(), demande)
	if plan != "" {
		ecrireEssai(t, p.Plan(), plan)
	}
	return p
}

func ajouterNote(t *testing.T, p Projet, texte string) {
	t.Helper()
	if err := p.AjouterRemarque(texte, "## Notes along the way", "(help)"); err != nil {
		t.Fatal(err)
	}
}

func notesDe(p Projet) []Remarque { return p.remarquesDe(lireTexte(p.Demande())) }

// A note Claude never saw leaves no trace: REQUEST.md is what it was, to the byte, its heading included.
func TestRemarqueSansTrace(t *testing.T) {
	for nom, avant := range map[string]string{
		"without a section": "# Request\n\nA site.",
		"with its section":  "# Request\n\nA site.\n\n## Remarques en cours de route\n\n(aide)\n\n## Fichiers joints\n\n- `.athanor/attachments/request/x.pdf`\n",
		"with older notes":  "# Request\r\n\r\n## Remarques en cours de route\r\n(aide)\r\n\r\n- 2026-01-01 10h00 : old\r\n",
	} {
		p := projetNotes(t, avant, "# Plan\n\n- [ ] M1 : Core\n")
		piece := filepath.Join(p.Atelier(), "attachments", "request", "y.png")
		ecrireEssai(t, piece, "png")
		ajouterNote(t, p, "Add a mute button\nplease (Files: `.athanor/attachments/request/y.png`)")
		l := notesDe(p)
		if len(l) == 0 || l[0].Etat != "attente" || !strings.HasPrefix(l[0].Texte, "Add a mute button please") || l[0].Date == "" {
			t.Fatalf("%s: %+v", nom, l)
		}
		if len(l) == 2 && l[1].Etat != "lue" {
			t.Fatalf("%s: a note of before the record was read long ago: %+v", nom, l[1])
		}
		if connue, err := p.changerRemarque(l[0].ID, "", false); err != nil || connue {
			t.Fatalf("%s: %v %v", nom, connue, err)
		}
		if apres := lireTexte(p.Demande()); apres != avant {
			t.Errorf("%s:\n%q\nbecame\n%q", nom, avant, apres)
		}
		if existe(piece) {
			t.Errorf("%s: the note's file stays", nom)
		}
	}
}

func TestRemarqueModifieeEtDoublon(t *testing.T) {
	p := projetNotes(t, "# Request\n", "# Plan\n\n- [ ] M1 : Core\n")
	ajouterNote(t, p, "Blue")
	ajouterNote(t, p, "Blue") // a double tap
	l := notesDe(p)
	if len(l) != 1 {
		t.Fatalf("twice: %+v", l)
	}
	if _, err := p.changerRemarque(l[0].ID, "Green\n## not a heading", false); err != nil {
		t.Fatal(err)
	}
	m := notesDe(p)
	if len(m) != 1 || m[0].Texte != "Green ## not a heading" || m[0].Date != l[0].Date || m[0].Etat != "attente" {
		t.Fatalf("changed: %+v", m)
	}
	if _, err := p.changerRemarque(l[0].ID, "", false); err != errNoteInconnue {
		t.Fatalf("the old one: %v", err)
	}
}

// The pilot's side: read, cut short, taken into account, withdrawn.
func TestRemarqueLuePuisRetiree(t *testing.T) {
	p := projetNotes(t, "# Request\n", "# Plan\n\n- [x] M1 : Core\n- [ ] M2 : Shop\n")
	fChange := filepath.Join(p.Atelier(), "REQUEST_CHANGED")
	pl := &pilote{projet: p.Dossier, etat: p.Atelier(), prive: t.TempDir(), cycle: 4}
	pl.synchroniserDemande()
	ajouterNote(t, p, "Add a mute button")
	ecrireEssai(t, filepath.Join(p.Atelier(), "pilot.pid"), "1")
	travail := func(cycle string) {
		ecrireEssai(t, p.EtatJSON(), `{"phase":"travail","cycle":`+cycle+`}`)
	}
	travail("4")
	if l := notesDe(p); l[0].Etat != "attente" {
		t.Fatalf("added during a cycle: %+v", l)
	}
	pl.synchroniserDemande()
	pl.commencerNotes(false)
	if l := notesDe(p); l[0].Etat != "lecture" || l[0].Cycle != 4 {
		t.Fatalf("being read: %+v", l)
	}
	if _, err := p.changerRemarque(notesDe(p)[0].ID, "Other", false); err != errNoteDejaLue {
		t.Fatalf("changed under Claude's eyes: %v", err)
	}
	// the cycle is cut before the plan is adapted: it waits again, for the next one
	pl.conclureNotes(false)
	pl.conclureNotes(true)
	if l := notesDe(p); l[0].Etat != "attente" {
		t.Fatalf("cut: %+v", l)
	}
	pl.cycle = 5
	travail("5")
	pl.synchroniserDemande()
	pl.commencerNotes(false)
	ecrireEssai(t, p.Plan(), "# Plan\n\n- [x] M1 : Core\n- [ ] M2 : Shop\n- [ ] M3 : Mute button\n")
	_ = os.Remove(fChange)
	pl.conclureNotes(false)
	// what the cycle does to the plan afterwards is not the note's
	ecrireEssai(t, p.Plan(), "# Plan\n\n- [x] M1 : Core\n- [x] M2 : Shop\n- [ ] M3 : Mute button\n- [ ] M4 : Fix\n")
	pl.conclureNotes(true)
	l := notesDe(p)
	if l[0].Etat != "lue" || l[0].Effet != "ajout" || !slices.Equal(l[0].Jalons, []string{"M3"}) || l[0].Cycle != 5 {
		t.Fatalf("read: %+v", l)
	}
	if v := remarquesDuPlan(l, p.LirePlan()); len(v) != 1 {
		t.Fatalf("the plan shows it while M3 is to do: %+v", v)
	}
	if _, err := p.changerRemarque(l[0].ID, "", false); err != errNoteDejaLue {
		t.Fatalf("withdrawn without the owner's word: %v", err)
	}
	if connue, err := p.changerRemarque(l[0].ID, "", true); err != nil || !connue {
		t.Fatalf("withdrawn: %v %v", connue, err)
	}
	pl.synchroniserDemande()
	pl.synchroniserDemande()
	if b := lireTexte(fChange); strings.Count(b, "- Add a mute button") != 1 {
		t.Fatalf("Claude is told once: %q", b)
	}
}

// Read by a pilot that did not say so (older, or stopped right after): never "waiting" for good.
func TestRemarqueLueSansTemoin(t *testing.T) {
	p := projetNotes(t, "# Request\n", "# Plan\n\n- [ ] M2 : Shop\n")
	pl := &pilote{projet: p.Dossier, etat: p.Atelier(), prive: t.TempDir()}
	ajouterNote(t, p, "Blue")
	pl.synchroniserDemande() // the first time on this computer: the plan is there, the note still has to be read
	fChange := filepath.Join(p.Atelier(), "REQUEST_CHANGED")
	if !existe(fChange) || notesDe(p)[0].Etat != "attente" {
		t.Fatalf("flag %v, %+v", existe(fChange), notesDe(p))
	}
	_ = os.Remove(fChange)
	pl.synchroniserDemande()
	if l := notesDe(p); l[0].Etat != "lue" || l[0].Effet != "" {
		t.Fatalf("%+v", l)
	}
}

func TestRemarqueAuCadrage(t *testing.T) {
	p := projetNotes(t, "# Request\n", "")
	pl := &pilote{projet: p.Dossier, etat: p.Atelier(), prive: t.TempDir(), cycle: 1}
	ajouterNote(t, p, "Blue")
	pl.synchroniserDemande()
	pl.commencerNotes(true)
	pl.conclureNotes(false)
	pl.conclureNotes(true) // no plan written: not read
	if l := notesDe(p); l[0].Etat != "attente" {
		t.Fatalf("%+v", l)
	}
	pl.commencerNotes(true)
	ecrireEssai(t, p.Plan(), "# Plan\n\n- [ ] M1 : Core\n")
	pl.conclureNotes(true)
	if l := notesDe(p); l[0].Etat != "lue" || l[0].Effet != "cadrage" {
		t.Fatalf("%+v", l)
	}
}

func TestEffetNotes(t *testing.T) {
	avant := "- [x] M1 : A\n- [ ] M8 : B\n- [ ] M9 : C\n- [ ] S2: Stage 2/2 — D\n"
	for _, c := range []struct{ apres, effet, jalons string }{
		{avant, "inchange", ""},
		{"- [x] M1 : A\n- [x] M8 : B\n- [ ] M9 : C\n- [ ] S2: Stage 2/2 — D\n", "inchange", ""},
		{"- [x] M1 : A\n- [ ] M9 : C\n- [ ] M8 : B\n- [ ] S2: Stage 2/2 — D\n", "adapte", ""},
		{"- [x] M1 : A\n- [ ] M8 : B, in blue\n- [ ] M9 : C\n- [ ] S2: Stage 2/2 — D\n", "adapte", ""},
		{avant + "- [ ] M23 : E\n- [ ] M24 : F\n", "ajout", "M23,M24"},
		{"- [x] M1 : A\n- [ ] M8a : B1\n- [ ] M8b : B2\n- [ ] M9 : C\n- [ ] S2: Stage 2/2 — D\n", "adapte", ""},
		{"- [x] M1 : A\n- [ ] M80 : new\n- [ ] M9 : C\n- [ ] S2: Stage 2/2 — D\n", "ajout", "M80"},
		{"- [x] M1 : A\n- [ ] M8 : B\n- [ ] M9 : C\n- [ ] M10 : D1\n- [ ] M11 : D2\n", "adapte", ""},
	} {
		if e, j := effetNotes(avant, c.apres); e != c.effet || strings.Join(j, ",") != c.jalons {
			t.Errorf("%q: %s %v, want %s %s", c.apres, e, j, c.effet, c.jalons)
		}
	}
}

// Withdrawing an old note of a delivered project does not reopen it; a new note next to it still does.
func TestRemarqueRetireeApresLivraison(t *testing.T) {
	p := projetLivreEssai(t)
	ajouterNote(t, p, "Old note")
	noterLivraison(p.Dossier)
	id := notesDe(p)[0].ID
	time.Sleep(10 * time.Millisecond)
	ajouterNote(t, p, "New note")
	if _, err := p.changerRemarque(id, "", true); err != nil {
		t.Fatal(err)
	}
	if n := nouveauDepuisLivraison(p.Dossier); !n.Demande || len(n.Ajouts) != 1 || !strings.Contains(n.Ajouts[0], "New note") {
		t.Fatalf("%+v", n)
	}
	if _, err := p.changerRemarque(notesDe(p)[0].ID, "", true); err != nil {
		t.Fatal(err)
	}
	if n := nouveauDepuisLivraison(p.Dossier); !n.Vide() {
		t.Fatalf("reopened by a withdrawal: %+v", n)
	}
}

// A note written while the last cycle delivers: the pilot reopens the project for it, at the first delivery too.
func TestRemarquePendantLaLivraison(t *testing.T) {
	p := projetLivreEssai(t)
	pl := &pilote{projet: p.Dossier, etat: p.Atelier(), prive: t.TempDir(), cycle: 3}
	ajouterNote(t, p, "Add a mute button")
	if n := nouveauDepuisLivraison(p.Dossier); !n.Demande || len(n.Ajouts) != 1 || n.Ajouts[0] != "Add a mute button" {
		t.Fatalf("first delivery: %+v", n)
	}
	noterLivraison(p.Dossier)
	if !pl.rouvrirApresLivraison() || !strings.Contains(lireTexte(p.Plan()), "New in REQUEST.md: Add a mute button") {
		t.Fatalf("not reopened:\n%s", lireTexte(p.Plan()))
	}
	// Claude delivers again but forgets the flag: read all the same, never reopened in a loop
	pl.synchroniserDemande()
	pl.commencerNotes(false)
	ecrireEssai(t, filepath.Join(p.Atelier(), "FINAL_REPORT.md"), "STATUS: DONE\n")
	pl.conclureNotes(true)
	noterLivraison(p.Dossier)
	if n := nouveauDepuisLivraison(p.Dossier); !n.Vide() || notesDe(p)[0].Etat != "lue" {
		t.Fatalf("again: %+v %+v", n, notesDe(p))
	}
}

func TestAPIRemarques(t *testing.T) {
	p := projetNotes(t, "# Request\n\nA site.\n", "# Plan\n\n- [ ] M1 : Core\n")
	s := nouveauServeur(Config{Kit: t.TempDir(), Projets: []Projet{p}, ProjetActif: "a", Langue: "en"})
	s.csrf = "jeton"
	mux := http.NewServeMux()
	s.routes(mux)
	appel := func(methode, chemin, corps string) (int, map[string]any) {
		r := httptest.NewRequest(methode, chemin, bytes.NewReader([]byte(corps)))
		r.Header.Set("X-Athanor", "jeton")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var v map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	for _, corps := range []string{`{"texte":" "}`, `{"texte":"x","pieces":["../../etc/passwd"]}`, "{\"texte\":\"x\",\"pieces\":[\".athanor/attachments/request/a`b\"]}"} {
		if c, _ := appel("POST", "/api/remarque?p=a", corps); c != 400 {
			t.Errorf("%s: %d", corps, c)
		}
	}
	if c, v := appel("POST", "/api/remarque?p=a", `{"texte":"","pieces":[".athanor/attachments/request/plan.png"]}`); c != 200 {
		t.Fatalf("a file alone: %d %v", c, v)
	}
	_, v := appel("GET", "/api/demandes?p=a", "")
	l, _ := v["remarques"].([]any)
	if len(l) != 1 || !strings.Contains(l[0].(map[string]any)["texte"].(string), "`.athanor/attachments/request/plan.png`") {
		t.Fatalf("%v", v["remarques"])
	}
	_, v = appel("GET", "/api/etat?p=a", "")
	if l, _ := v["remarques"].([]any); len(l) != 1 {
		t.Fatalf("state: %v", v["remarques"])
	}
	id := l[0].(map[string]any)["id"].(string)
	if c, v := appel("PUT", "/api/remarque/"+id+"?p=a", `{"texte":"Blue"}`); c != 200 {
		t.Fatalf("%d %v", c, v)
	}
	if c, _ := appel("DELETE", "/api/remarque/"+id+"?p=a", ""); c != 404 {
		t.Fatalf("the old id: %d", c)
	}
	id = notesDe(p)[0].ID
	_ = avecNotes(p, func(d string, _ []noteDemande, reg *registreNotes) (string, error) {
		reg.Notes[id] = noteSuivie{Etat: "lue"}
		return d, nil
	})
	if c, _ := appel("DELETE", "/api/remarque/"+id+"?p=a", ""); c != 409 {
		t.Fatalf("read meanwhile: %d", c)
	}
	if c, _ := appel("DELETE", "/api/remarque/"+id+"?p=a&confirme=1", ""); c != 200 || len(notesDe(p)) != 0 {
		t.Fatalf("withdrawn: %d", c)
	}
	// typed by hand in the request's editor: it waits like the others
	if c, _ := appel("PUT", "/api/demande?p=a", `{"texte":"# Request\n\n## Notes along the way\n\n- by hand\n"}`); c != 200 || notesDe(p)[0].Etat != "attente" {
		t.Fatalf("by hand: %d %+v", c, notesDe(p))
	}
}
