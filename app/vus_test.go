package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Mark as seen: a task read and left there stops ringing everywhere but still waits; changed by Claude or joined by
// another, it rings again. The last delivery too, until the next one.
func TestMarquerVu(t *testing.T) {
	p := projetLivreEssai(t)
	s := nouveauServeur(Config{Kit: t.TempDir(), Projets: []Projet{p}, ProjetActif: p.Nom, Langue: "en"})
	s.csrf = "jeton"
	mux := http.NewServeMux()
	s.routes(mux)
	appel := func(methode, chemin string, corps any) (int, map[string]any) {
		t.Helper()
		b, _ := json.Marshal(corps)
		r := httptest.NewRequest(methode, chemin, bytes.NewReader(b))
		r.Header.Set("X-Athanor", "jeton")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var v map[string]any
		json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	taches := func(l string) {
		t.Helper()
		ecrireEssai(t, cheminPourVous(p, "tasks.json"), `{"suivant":9,"taches":[`+l+`]}`)
	}
	// what rings: the project's unseen tasks, why it needs the owner, its bell alert's buttons
	sonne := func() (int, string, []ActionAlerte) {
		t.Helper()
		pv := s.vuesProjets("")[0]
		for _, a := range alertesDe(moduleDev{}.Elements(s)) {
			return pv.PourVous - pv.PourVousVus, pv.Besoin, a.Actions
		}
		return pv.PourVous - pv.PourVousVus, pv.Besoin, nil
	}
	t1, t2 := `{"id":"T1","titre":"Buy the domain","statut":"ouverte","maj":"2026-12-25 10:00"}`, `{"id":"T2","titre":"Create the shop","statut":"ouverte"}`
	taches(t1)
	n, besoin, actions := sonne()
	if n != 1 || besoin != "pour_vous" || len(actions) != 2 || actions[0].ID != "vu" || !actions[0].Distance || actions[1].ID != "voir" {
		t.Fatalf("a new task: %d %q %+v", n, besoin, actions)
	}
	// the bell's button, sent as is
	if c, v := appel("POST", "/api/"+actions[0].Route, actions[0].Corps); c != 200 {
		t.Fatalf("seen: %d %v", c, v)
	}
	if n, besoin, actions = sonne(); n != 0 || besoin != "" || actions != nil {
		t.Fatalf("seen, it still rings: %d %q %+v", n, besoin, actions)
	}
	if v := p.TachesVues(); p.PourVous() != 1 || v[0].Etat != "pour_vous" || !v[0].Vu {
		t.Fatalf("seen, it must still wait for an answer: %+v", v)
	}
	// saved again unchanged: still seen; another task: that one alone rings
	taches(strings.Replace(t1, "10:00", "11:00", 1) + "," + t2)
	if n, _, _ := sonne(); n != 1 {
		t.Fatalf("a second task: %d", n)
	}
	// changed by Claude between the page and the click: the old fingerprint does not hide the new text
	vieille := p.TachesVues()[1].Empreinte
	taches(t1 + "," + strings.Replace(t2, "the shop", "the shop in EUR", 1))
	if c, _ := appel("POST", "/api/projets/livre/vu", map[string]any{"taches": map[string]string{"T2": vieille}}); c != 200 {
		t.Fatal(c)
	}
	if n, _, _ := sonne(); n != 1 {
		t.Fatalf("changed meanwhile: %d", n)
	}
	// T1 changed: it rings again
	taches(strings.Replace(t1, "Buy the domain", "Buy the .com domain", 1))
	if n, besoin, _ := sonne(); n != 1 || besoin != "pour_vous" {
		t.Fatalf("changed: %d %q", n, besoin)
	}

	// a note, neither done nor skipped: nothing rings any more, Claude reads it, the task can still be done
	if c, _ := appel("POST", "/api/pourvous?p=livre", map[string]any{"id": "T1", "action": "remarque", "texte": " "}); c != 400 {
		t.Fatalf("an empty note: %d", c)
	}
	if c, v := appel("POST", "/api/pourvous?p=livre", map[string]any{"id": "T1", "action": "remarque", "texte": "Not on this PC, later on another one."}); c != 200 {
		t.Fatalf("a note: %d %v", c, v)
	}
	if n, besoin, _ := sonne(); n != 0 || besoin != "" || p.TachesVues()[0].Etat != "a_lire" {
		t.Fatalf("a note left: %d %q %+v", n, besoin, p.TachesVues()[0])
	}
	if _, at := etatTachesCompte(p.Dossier); at != 1 {
		t.Fatalf("the pilot must hand the note to Claude: %d", at)
	}
	if _, err := todoAttendre(p.Dossier); err == nil {
		t.Fatal("Claude waits without reading the note")
	}
	if l := todoLister(p.Dossier, nil); !strings.Contains(l, "THE USER LEFT A NOTE") || !strings.Contains(l, "a note: not done, not skipped") || !strings.Contains(l, "Not on this PC") {
		t.Fatalf("Claude's list:\n%s", l)
	}
	if _, err := todoJuger(p.Dossier, []string{"T1", "Noted, I go on with the rest."}, "notee"); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := sonne(); n != 0 || p.PourVous() != 1 || !p.TachesVues()[0].Vu || p.TachesVues()[0].Note != "Noted, I go on with the rest." {
		t.Fatalf("Claude's answer to the note must not ring: %d %+v", n, p.TachesVues()[0])
	}
	// a second note, then done before Claude read it: Claude sees both
	for _, x := range [][2]string{{"remarque", "Almost there."}, {"fait", "Bought it."}} {
		if c, v := appel("POST", "/api/pourvous?p=livre", map[string]any{"id": "T1", "action": x[0], "texte": x[1]}); c != 200 {
			t.Fatalf("%s: %d %v", x[0], c, v)
		}
	}
	if l := todoLister(p.Dossier, nil); !strings.Contains(l, "Almost there.") || !strings.Contains(l, "Bought it.") || !strings.Contains(l, "CHECK") && !strings.Contains(l, "check it now") {
		t.Fatalf("a note then done:\n%s", l)
	}
	// Claude still misses something: it rings again
	if _, err := todoJuger(p.Dossier, []string{"T1", "The DNS is missing."}, "manque"); err != nil {
		t.Fatal(err)
	}
	if n, besoin, _ := sonne(); n != 1 || besoin != "pour_vous" {
		t.Fatalf("missing: %d %q", n, besoin)
	}

	// the deliveries
	livraisons := func(n, alertes int, neuve bool) {
		t.Helper()
		if a, b, c := livraisonsAVoir(p); a != n || b != alertes || c != neuve {
			t.Fatalf("deliveries: %d %d %v, want %d %d %v", a, b, c, n, alertes, neuve)
		}
	}
	rapport := func(texte string) {
		ecrireEssai(t, filepath.Join(p.Atelier(), "FINAL_REPORT.md"), "# Final report\nSTATUS: DONE\n\n"+texte+"\n")
	}
	le := time.Now().Add(-time.Hour)
	rapport("> [!WARNING]\n> The demo key is still there.")
	archiverLivraison(p.Dossier, 0, le, true) // delivered before: it rings for its alert only
	livraisons(1, 1, false)
	_, v := appel("GET", "/api/projets/livre/livraisons", nil)
	if c, _ := appel("POST", "/api/projets/livre/vu", map[string]any{"livraison": v["detail"].(map[string]any)["le"]}); c != 200 {
		t.Fatal(c)
	}
	livraisons(1, 0, false)
	if n, _, _ := sonne(); n != 1 {
		t.Fatalf("a delivery seen says nothing of the tasks: %d", n)
	}
	rapport("Nothing to report.")
	archiverLivraison(p.Dossier, 0, le.Add(time.Minute), false)
	livraisons(2, 0, true) // the next one rings, alert or not
	if _, v := appel("GET", "/api/etat?p=livre", nil); v["livraison_neuve"] != true || v["pour_vous"] != 1.0 {
		t.Fatalf("etat: %v %v", v["livraison_neuve"], v["pour_vous"])
	}

	if c, _ := appel("POST", "/api/projets/livre/vu", map[string]any{}); c != 400 {
		t.Errorf("nothing to mark: %d", c)
	}
	if c, _ := appel("POST", "/api/projets/none/vu", map[string]any{"livraison": "x"}); c != 404 {
		t.Errorf("unknown project: %d", c)
	}
}
