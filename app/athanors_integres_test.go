package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAthanorsIntegres: My Athanors › its Settings › "Its projects among mine": the linked Athanor's projects come
// among this one's, marked with its name, their link opening them there; a device that may not open it never sees
// them; an order for their pilot goes there through the link (its answer comes back as it is), audited here.
func TestAthanorsIntegres(t *testing.T) {
	isolerDonnees(t)
	b, srvB := athanorTest(t, "Atelier")
	a, _ := athanorTest(t, "PC")
	clientsTest(t, srvB)
	jeu := filepath.Join(t.TempDir(), "jeu")
	ecrireFichier(t, filepath.Join(jeu, ".athanor", "PLAN.md"), "# Plan\n\n- [x] M1 : Level one\n- [ ] M2 : Level two\n- [ ] S2: Stage 2/3 — More levels\n- [ ] S3: Stage 3/3 — The shop\n", 0o644)
	b.mu.Lock()
	b.config.Projets = []Projet{{Nom: "jeu", Dossier: jeu}}
	b.mu.Unlock()
	lb := lierTest(t, a, b, `{"accepter":true}`)

	if l := a.elementsAthanorsIntegres(); len(l) != 0 {
		t.Fatalf("brought in before it is asked: %+v", l)
	}
	if w := fenetreTest(a, "POST", "/api/athanors/"+lb.ID, `{"integre":true}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"integre":true`) {
		t.Fatalf("its projects among mine: %d %s", w.Code, w.Body.String())
	}
	var el []ElementHub
	for i := 0; i < 500 && len(el) == 0; i++ {
		el = a.elementsAthanorsIntegres()
		time.Sleep(10 * time.Millisecond)
	}
	if len(el) != 1 {
		t.Fatalf("brought in: %+v", el)
	}
	e := el[0]
	if e.Titre != "jeu" || e.NomAthanor != "Atelier" || e.Distant != lb.ID || e.NomDistant != "jeu" || e.HorsLigne ||
		e.Lien != "athanors/"+lb.ID+"/?projet=jeu#suivi" || e.Avancement == nil || e.Avancement.Fait != 1 || e.Avancement.Total != 2 ||
		e.Avancement.EtapePlan != 1 || e.Avancement.EtapesPlan != 3 {
		t.Fatalf("the element: %+v %+v", e, e.Avancement)
	}
	// the Studio counts it, the hub shows it to the window, never to a device that may not open that Athanor
	if r := (moduleDev{}).Resume(a); !strings.Contains(enJSON(r), "Remote projects") {
		t.Errorf("the Studio tile: %+v", r)
	}
	a.mu.Lock()
	a.config.Distance.Appareils = append(a.config.Distance.Appareils, Appareil{ID: "tel", Nom: "Téléphone"})
	a.mu.Unlock()
	r := httptest.NewRequest("GET", "/api/hub", nil)
	if l := a.sansIntegresInterdits(r, el); len(l) != 1 {
		t.Error("the window lost a brought-in project")
	}
	r = r.WithContext(context.WithValue(r.Context(), cleContexte(nomCleAppareil), "tel"))
	if l := a.sansIntegresInterdits(r, el); len(l) != 0 {
		t.Error("a device that may not open that Athanor sees its projects")
	}
	w := httptest.NewRecorder()
	rp := httptest.NewRequest("POST", "/api/athanors/"+lb.ID+"/pilote", strings.NewReader(`{"projet":"jeu","ordre":"arreter"}`))
	rp.SetPathValue("id", lb.ID)
	a.apiAthanorPilote(w, rp.WithContext(context.WithValue(rp.Context(), cleContexte(nomCleAppareil), "tel")))
	if w.Code != http.StatusForbidden {
		t.Errorf("a device that may not open it ordered its pilot: %d", w.Code)
	}

	// an order goes there as this Athanor's device: a project it does not have is refused there, and that comes back
	if w := fenetreTest(a, "POST", "/api/athanors/"+lb.ID+"/pilote", `{"projet":"inconnu","ordre":"arreter"}`); w.Code < 400 || !strings.Contains(w.Body.String(), "No project selected") {
		t.Fatalf("an order for a project it does not have: %d %s", w.Code, w.Body.String())
	}
	if w := fenetreTest(a, "POST", "/api/athanors/"+lb.ID+"/pilote", `{"projet":"jeu","ordre":"supprimer"}`); w.Code != http.StatusBadRequest {
		t.Errorf("an unknown order: %d", w.Code)
	}
	if j := lireJournalAuditTest(); !strings.Contains(j, "mes athanor: pilote arreter") {
		t.Error("the order is not in the audit log")
	}

	// taken back: none any more
	if w := fenetreTest(a, "POST", "/api/athanors/"+lb.ID, `{"integre":false}`); w.Code != http.StatusOK {
		t.Fatal(w.Code)
	}
	if l := a.elementsAthanorsIntegres(); len(l) != 0 {
		t.Fatalf("still brought in: %+v", l)
	}
}
