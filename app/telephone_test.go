package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestJetonAction (3.3.6): a notification's token: for the buttons that ask Athanor, its own device only, once.
func TestJetonAction(t *testing.T) {
	now := time.Now()
	m := MessagePush{Actions: []ActionPush{{Action: "fait"}, {Action: "voir", URL: "/#pourvous"}, {Action: "attendre", Fermer: true}}}
	if j := retenirJetonAction("tel", m, now); j != "" {
		t.Fatal("a token with nothing to act on")
	}
	m.cible = cibleAction{"pv", "demo", "T1"}
	j := retenirJetonAction("tel", m, now)
	if _, ok := prendreJetonAction(j, "autre", "fait", now); ok || j == "" {
		t.Fatal("another device used the token")
	}
	if c, ok := prendreJetonAction(j, "tel", "fait", now); !ok || c != m.cible {
		t.Fatalf("its own device: %v %+v", ok, c)
	}
	if _, ok := prendreJetonAction(j, "tel", "fait", now); ok {
		t.Fatal("pressed twice")
	}
	// a page's button, a closing one, a day later: refused, and the token gone all the same
	for _, essai := range []struct {
		action string
		quand  time.Time
	}{{"voir", now}, {"attendre", now}, {"fait", now.Add(dureeJetonAction + time.Minute)}} {
		j := retenirJetonAction("tel", m, now)
		if _, ok := prendreJetonAction(j, "tel", essai.action, essai.quand); ok {
			t.Fatalf("%s accepted", essai.action)
		}
		if _, ok := prendreJetonAction(j, "tel", "fait", now); ok {
			t.Fatalf("%s left its token", essai.action)
		}
	}
}

// TestBoutonsTelephone (3.3.6): Accept only for an ordinary approval, Done only for a task with nothing to give.
func TestBoutonsTelephone(t *testing.T) {
	isolerDonnees(t)
	s := nouveauServeur(Config{Kit: t.TempDir()})
	noms := func(m MessagePush) string {
		var l []string
		for _, a := range m.Actions {
			l = append(l, a.Action)
		}
		return strings.Join(l, ",")
	}
	simple := Approbation{ID: "a1", Projet: "demo", Env: "dev", Action: actionDeploiement, Etat: "attente"}
	if m := s.boutonsApprobation(simple, MessagePush{URL: "/#pourvous"}); noms(m) != "accepter,refuser" || m.cible != (cibleAction{"appr", "demo", "a1"}) {
		t.Fatalf("an ordinary deployment: %+v", m)
	}
	prod, acces, cle, decidee := simple, simple, simple, simple
	prod.Production, acces.Action, cle.Details, decidee.Etat = true, "acces", map[string]string{"seule_cle": "oui"}, "acceptee"
	for _, x := range []Approbation{prod, acces, cle, decidee} {
		if m := s.boutonsApprobation(x, MessagePush{URL: "/#pourvous"}); s.accordSimple(x) || noms(m) != "refuser,voir" || m.Actions[1].URL != "/#pourvous" {
			t.Fatalf("decided in the app: %+v %+v", x, m)
		}
	}
	for _, c := range []struct {
		t       TacheUtilisateur
		boutons string
	}{
		{TacheUtilisateur{ID: "T1", Titre: "Buy the domain", Attendu: "  "}, "fait,passer"},
		{TacheUtilisateur{ID: "T2", Titre: "Create the shop", Attendu: "its address"}, "repondre,passer"},
		{TacheUtilisateur{ID: "T3", Titre: "Create the token", Secrets: []string{"SHOPIFY_TOKEN"}}, "repondre,passer"},
	} {
		if m := s.boutonsTache(Projet{Nom: "demo"}, c.t, MessagePush{URL: "/#pourvous"}); noms(m) != c.boutons {
			t.Fatalf("%s: %s", c.t.ID, noms(m))
		}
	}
}

// TestTelephoneDepuisAppareil (3.3.6): through the tunnel, the paired phone's My projects and a notification's
// buttons: Done answers the task as For you does, written in the audit log; never from elsewhere, never twice.
func TestTelephoneDepuisAppareil(t *testing.T) {
	isolerDonnees(t)
	s, h, _ := serveurDistance(t)
	cle := appairerTest(t, s, h)
	p := Projet{Nom: "demo", Dossier: t.TempDir()}
	s.mu.Lock()
	s.config.Projets = []Projet{p}
	appareil := s.config.Distance.Appareils[0].ID
	s.mu.Unlock()
	_ = os.MkdirAll(filepath.Join(p.Dossier, ".athanor", "for-you"), 0o755)
	ecrireFichier(t, cheminPourVous(p, "tasks.json"), `{"suivant":3,"taches":[{"id":"T1","titre":"Buy the domain","secrets":[],"statut":"ouverte","tour":0},
	 {"id":"T2","titre":"Create the shop","attendu":"its address","secrets":["SHOPIFY_TOKEN"],"statut":"ouverte","tour":0}]}`, 0o644)
	api := []string{"X-Athanor", "jeton"}
	origine := []string{"Origin", "https://abc-def.trycloudflare.com"}

	// My projects: the phone's page, the window has the whole app
	w := appelDistance(h, "GET", "/api/telephone", cle, "", api...)
	var tel struct {
		Projets map[string]struct {
			Tache struct {
				ID     string
				Simple bool
			}
			Taches int
		}
	}
	_ = json.Unmarshal(w.Body.Bytes(), &tel)
	if x := tel.Projets["demo"]; w.Code != 200 || x.Taches != 2 || x.Tache.ID != "T1" || !x.Tache.Simple {
		t.Fatalf("My projects: %d %s", w.Code, w.Body)
	}
	if w := appelDistance(h, "GET", "/api/hub", cle, "", api...); !strings.Contains(w.Body.String(), `"#telephone"`) {
		t.Fatalf("the phone's hub: %s", w.Body)
	}
	r := httptest.NewRequest("GET", "/api/hub", nil)
	r.Header.Set("X-Athanor", "jeton")
	r.AddCookie(&http.Cookie{Name: cookieAcces, Value: "cle"})
	w = httptest.NewRecorder()
	s.mux.ServeHTTP(w, r)
	if w.Code != 200 || strings.Contains(w.Body.String(), "#telephone") {
		t.Fatalf("the window's hub: %d", w.Code)
	}

	taches := lireTaches(p)
	jeton := func(i int) string {
		return retenirJetonAction(appareil, s.boutonsTache(p, taches[i], MessagePush{URL: urlProjet(p.Nom, "pourvous")}), time.Now())
	}
	corps := func(j, action string) string { return `{"jeton":"` + j + `","action":"` + action + `"}` }
	j := jeton(0)
	// the window (no device) and another site's page: refused, the token kept
	r = httptest.NewRequest("POST", "/api/push/action", bytes.NewReader([]byte(corps(j, "fait"))))
	r.Header.Set("X-Athanor", "jeton")
	w = httptest.NewRecorder()
	s.mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("from the window: %d", w.Code)
	}
	if w := appelDistance(h, "POST", "/api/push/action", cle, corps(j, "fait"), "Origin", "https://ailleurs.example"); w.Code != http.StatusForbidden {
		t.Fatalf("from another site: %d", w.Code)
	}
	// the device's Done: answered as the For you page does, in the audit log as the device's
	if w := appelDistance(h, "POST", "/api/push/action", cle, corps(j, "fait"), origine...); w.Code != 200 || !strings.Contains(w.Body.String(), `"texte"`) {
		t.Fatalf("Done: %d %s", w.Code, w.Body)
	}
	if rep := lireReponses(p)["T1"]; len(rep) != 1 || rep[0].Action != "fait" || rep[0].Texte != "" {
		t.Fatalf("the answer: %+v", rep)
	}
	if a := auditTexte(t); !strings.Contains(a, "notification du téléphone: fait pv T1, ok") {
		t.Fatalf("audit: %s", a)
	}
	if w := appelDistance(h, "POST", "/api/push/action", cle, corps(j, "fait"), origine...); w.Code != http.StatusGone {
		t.Fatalf("pressed twice: %d", w.Code)
	}
	// a task that asks for something: no Done (its notification opens the card), Skip works
	if w := appelDistance(h, "POST", "/api/push/action", cle, corps(jeton(1), "fait"), origine...); w.Code != http.StatusGone {
		t.Fatalf("Done on a task to answer: %d", w.Code)
	}
	if err := repondreTacheSimple(p, "T2", "fait"); err != errTacheARemplir {
		t.Fatalf("Done on a task to answer: %v", err)
	}
	if w := appelDistance(h, "POST", "/api/push/action", cle, corps(jeton(1), "passer"), origine...); w.Code != 200 || lireReponses(p)["T2"][0].Action != "passer" {
		t.Fatalf("Skip: %d %s", w.Code, w.Body)
	}
	if err := repondreTacheSimple(p, "T2", "passer"); err != errTachePlusAttente {
		t.Fatalf("a task answered: %v", err)
	}
}

// TestCleApiTemporaire (3.3.6): the API key until the subscriptions are back: only when every subscription of the
// project is full, a key left out of its list, once confirmed; the pilot then uses it, never past that time.
func TestCleApiTemporaire(t *testing.T) {
	isolerDonnees(t)
	kit, p := t.TempDir(), Projet{Nom: "demo", Dossier: t.TempDir()}
	env := filepath.Join(kit, ".env")
	ecrireFichier(t, env, "MODEL=sonnet\n", 0o600)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"abo1","nom":"Max","type":"subscription","secret":"jeton-abo-0001","actif":true},{"id":"abo2","nom":"Pro","type":"subscription","secret":"jeton-abo-0002","actif":true},{"id":"cle","nom":"API","type":"api","secret":"sk-ant-api-0001","actif":false,"budget":20}]}`, 0o600)
	s := nouveauServeur(Config{Kit: kit, Projets: []Projet{p}})
	s.csrf = "jeton"
	mux := http.NewServeMux()
	s.routes(mux)
	appel := func(methode, corps string) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(methode, "/api/projets/demo/cle-api", strings.NewReader(corps))
		r.Header.Set("X-Athanor", "jeton")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var v map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	choisir := func() ChoixConnexion { return choisirConnexion(LireEnv(env), kit, nil, nil, p.Dossier, true, "") }

	// one subscription full, the other with quota left: nothing to replace
	tot := time.Now().Unix() + 3600
	marquerConnexion(kit, "abo1", tot, 0, "", "test")
	if c, v := appel("GET", ""); c != 200 || v["jusqua"] != float64(0) || len(v["cles"].([]any)) != 1 || strings.Contains(fmt.Sprint(v), "sk-ant") {
		t.Fatalf("GET: %d %v", c, v)
	}
	if c, _ := appel("POST", `{"cle":"cle","confirme":true}`); c != http.StatusConflict {
		t.Fatalf("a subscription left: %d", c)
	}
	// both full: the key until the first is back (and the pilot's minute), once confirmed
	marquerConnexion(kit, "abo2", tot+600, 0, "", "test")
	for _, corps := range []string{`{"cle":"cle"}`, `{"cle":"abo1","confirme":true}`, `{"cle":"inconnue","confirme":true}`} {
		if c, _ := appel("POST", corps); c != http.StatusBadRequest {
			t.Fatalf("%s: %d", corps, c)
		}
	}
	if c := choisir(); !c.ALimite {
		t.Fatalf("all full: %+v", c)
	}
	if c, v := appel("POST", `{"cle":"cle","confirme":true}`); c != 200 || v["message_key"] == nil {
		t.Fatalf("POST: %d %v", c, v)
	}
	if c := choisir(); c.ALimite || c.Connexion.ID != "cle" || c.Connexion.Cle != "sk-ant-api-0001" {
		t.Fatalf("the pilot with the API key: %+v", c)
	}
	if _, v := appel("GET", ""); v["active"].(map[string]any)["id"] != "cle" || v["active"].(map[string]any)["jusqua"] != float64(tot+60) {
		t.Fatalf("GET: %v", v)
	}
	if a := auditTexte(t); !strings.Contains(a, "clé API jusqu'au retour des abonnements cle jusqu'à") {
		t.Fatalf("audit: %s", a)
	}
	if cleApiTemporaire(kit, p.Dossier, tot+61) != "" {
		t.Fatal("the API key kept past the subscriptions' return")
	}
	// taken back: the subscriptions alone again
	if c, _ := appel("POST", `{"retirer":true}`); c != 200 || !choisir().ALimite {
		t.Fatalf("taken back: %d %+v", c, choisir())
	}
}
