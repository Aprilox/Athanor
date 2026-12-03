package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// isolerDonnees: the configuration and the vault of this test in a folder of its own (never the user's)
func isolerDonnees(t *testing.T) {
	t.Helper()
	d := t.TempDir()
	for _, v := range []string{"LocalAppData", "APPDATA", "HOME", "USERPROFILE", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(v, d)
	}
}

// athanorTest: an Athanor with its real interface, its remote access served over https by a test server (its
// tunnel's address)
func athanorTest(t *testing.T, nom string) (*Serveur, *httptest.Server) {
	t.Helper()
	s := nouveauServeur(Config{Kit: t.TempDir(), NomApp: nom, Langue: "en"})
	s.csrf, s.cleAcces = aleatoire(16), "cle-"+aleatoire(4)
	s.coffre = nil // the keys in memory: never the runner's system keystore (macOS's keychain is slow on CI)
	mux := http.NewServeMux()
	s.routes(mux)
	s.routesInterface(mux)
	s.mux = mux
	s.config.Distance.Actif = true
	srv := httptest.NewTLSServer(s.gestionDistance(mux))
	t.Cleanup(srv.Close)
	t.Cleanup(s.mesA().fond.Wait) // before srv.Close and the folder's removal: a card asked in the background writes there
	d := s.dist()
	d.mu.Lock()
	d.tunnel = etatTunnel{etat: "pret", adresse: srv.URL}
	d.mu.Unlock()
	return s, srv
}

// fenetreTest: a request of this Athanor's own window (its access cookie, its secret header)
func fenetreTest(s *Serveur, methode, chemin, corps string, entetes ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(methode, chemin, strings.NewReader(corps))
	r.Header.Set("X-Athanor", s.csrf)
	r.AddCookie(&http.Cookie{Name: cookieAcces, Value: s.cleAcces})
	for i := 0; i+1 < len(entetes); i += 2 {
		if entetes[i+1] == "" {
			r.Header.Del(entetes[i])
		} else {
			r.Header.Set(entetes[i], entetes[i+1])
		}
	}
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, r)
	return w
}

// clientsTest: this test's requests between Athanors trust the test servers' certificate
func clientsTest(t *testing.T, srv *httptest.Server) {
	t.Helper()
	avantT, avantC, avantP := transportMesAthanor, clientMesAthanor, pasAttenteLie
	transportMesAthanor = srv.Client().Transport
	clientMesAthanor = &http.Client{Transport: transportMesAthanor, Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	pasAttenteLie = 20 * time.Millisecond
	t.Cleanup(func() { transportMesAthanor, clientMesAthanor, pasAttenteLie = avantT, avantC, avantP })
}

// lierTest: de pairs with vers (its link, the digits of its screen, then its owner allows it with this answer):
// the link de keeps
func lierTest(t *testing.T, de, vers *Serveur, reponse string) AthanorLie {
	t.Helper()
	n := len(de.config.MesAthanor)
	v := vers.vueDistance()
	a, err := de.lierAthanor(v.Lien, chiffresLisiblesTest(v.Chiffres), "")
	if err != nil || a.Etat != "attente" {
		t.Fatalf("pairing: %+v %v", a, err)
	}
	l := vers.demandesEnAttente()
	if len(l) != 1 || !l[0].Athanor || l[0].Nom != de.nomAthanor() {
		t.Fatalf("the other one's window: %+v", l)
	}
	if w := fenetreTest(vers, "POST", "/api/distance/demandes/"+l[0].ID, reponse); w.Code != http.StatusOK {
		t.Fatalf("answer: %d %s", w.Code, w.Body.String())
	}
	for i := 0; i < 3000; i++ { // up to 30 s: macOS's keychain (the vault) is slow on CI runners
		de.mu.Lock()
		fait := len(de.config.MesAthanor) > n
		de.mu.Unlock()
		if fait {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	de.mu.Lock()
	defer de.mu.Unlock()
	if len(de.config.MesAthanor) != n+1 {
		t.Fatalf("not linked: %+v", de.config.MesAthanor)
	}
	return de.config.MesAthanor[n]
}

func corpsJSON(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("JSON: %v %s", err, w.Body.String())
	}
}

// My Athanors, end to end: A opens B, B opens C, and A opens C through B once B allows it.
func TestMesAthanorBoutEnBout(t *testing.T) {
	isolerDonnees(t)
	a, srvA := athanorTest(t, "PC fixe")
	b, srvB := athanorTest(t, "Serveur B")
	c, _ := athanorTest(t, "Serveur C")
	clientsTest(t, srvB)

	// a wrong code of B's screen: refused, attempts left said
	v := b.vueDistance()
	faux := "000000"
	if v.Chiffres == faux {
		faux = "111111"
	}
	if _, err := a.lierAthanor(v.Lien, faux, ""); err == nil || !strings.Contains(err.Error(), "Wrong code: 2 attempt(s) left") {
		t.Fatalf("wrong digits: %v", err)
	}
	if _, err := a.lierAthanor(v.Lien, v.Chiffres, ""); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("a link used once: %v", err)
	}
	if _, err := a.lierAthanor("https://exemple.org/autre", "123456", ""); err == nil || !strings.Contains(err.Error(), "pairing link") {
		t.Fatalf("not a pairing link: %v", err)
	}

	// A pairs with B: B's owner allows it under a name, without My Athanors
	lb := lierTest(t, a, b, `{"accepter":true,"nom":"Le PC fixe"}`)
	if lb.URL != srvB.URL {
		t.Fatalf("link: %+v", lb)
	}
	var appA Appareil
	for _, x := range b.config.Distance.Appareils {
		if x.Athanor {
			appA = x
		}
	}
	if appA.Nom != "Le PC fixe" || appA.MesAthanor || len(appA.Athanors) != 0 {
		t.Fatalf("A on B: %+v", appA)
	}
	cle, err := a.cleLien(lb)
	if err != nil || !strings.HasPrefix(cle, appA.ID+".") {
		t.Fatalf("A's key on B: %q %v", cle, err)
	}
	if conf, _ := json.Marshal(a.config); strings.Contains(string(conf), strings.Split(cle, ".")[1]) {
		t.Fatal("the key is in the configuration")
	}
	if _, err := a.lierAthanor(b.vueDistance().Lien, b.vueDistance().Chiffres, ""); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("linked twice: %v", err)
	}

	// its card: online, its name, version and projects
	var vue VueMesAthanor
	corpsJSON(t, fenetreTest(a, "GET", "/api/athanors", ""), &vue)
	if !vue.Acces || !vue.Gerer || len(vue.Liste) != 1 || !vue.Liste[0].EnLigne || vue.Liste[0].Nom != "Serveur B" || vue.Liste[0].Version != versionAthanor ||
		!vue.Liste[0].Relayable || vue.Liste[0].URL != srvB.URL || len(vue.Liste[0].Enfants) != 0 {
		t.Fatalf("A's cards: %+v", vue)
	}

	// its interface relayed: B's page (its own secret header), never B's cookies, and its API with that header
	w := fenetreTest(a, "GET", "/athanors/"+lb.ID+"/", "", "X-Athanor", "", "Sec-Fetch-Mode", "navigate")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `content="`+b.csrf+`"`) || !strings.Contains(w.Body.String(), `src="app.js`) || w.Header().Get("Set-Cookie") != "" {
		t.Fatalf("B's page through A: %d %q", w.Code, w.Body.String()[:min(200, len(w.Body.String()))])
	}
	var e EtatVue
	w = fenetreTest(a, "GET", "/athanors/"+lb.ID+"/api/etat", "", "X-Athanor", b.csrf)
	corpsJSON(t, w, &e)
	if w.Code != http.StatusOK || !e.Distant || e.NomApp != "Serveur B" || e.MesAthanor {
		t.Fatalf("B's API through A: %d %+v", w.Code, e)
	}
	if w := fenetreTest(a, "GET", "/athanors/"+lb.ID, "", "Sec-Fetch-Mode", "navigate"); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/athanors/"+lb.ID+"/" {
		t.Fatalf("without its slash: %d %q", w.Code, w.Header().Get("Location"))
	}

	// without A's window cookie: a page goes back to A's own interface, a request is refused as a stale page's
	r := httptest.NewRequest("GET", "/athanors/"+lb.ID+"/", nil)
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	w = httptest.NewRecorder()
	a.mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatalf("no cookie, page: %d", w.Code)
	}
	r = httptest.NewRequest("GET", "/athanors/"+lb.ID+"/api/etat", nil)
	r.Header.Set("X-Athanor", b.csrf)
	w = httptest.NewRecorder()
	a.mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "Request refused (origin)") {
		t.Fatalf("no cookie, request: %d", w.Code)
	}

	// a device of A: none of My Athanors by default, then B once A's window ticks it
	cleTel := strings.Repeat("ab", longueurCleDist)
	a.mu.Lock()
	a.config.Distance.Appareils = append(a.config.Distance.Appareils, Appareil{ID: "tel", Nom: "Phone", Hash: hacherCle(cleTel)})
	a.mu.Unlock()
	hoteA := strings.TrimPrefix(srvA.URL, "https://")
	parTel := func(chemin string, entetes ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://"+hoteA+chemin, nil)
		r.AddCookie(&http.Cookie{Name: cookieAppareil, Value: "tel." + cleTel})
		for i := 0; i+1 < len(entetes); i += 2 {
			r.Header.Set(entetes[i], entetes[i+1])
		}
		w := httptest.NewRecorder()
		a.gestionDistance(a.mux).ServeHTTP(w, r)
		return w
	}
	if w := parTel("/api/athanors", "X-Athanor", a.csrf); w.Code != http.StatusOK || strings.Contains(w.Body.String(), lb.ID) || !strings.Contains(w.Body.String(), `"acces":false`) {
		t.Fatalf("the phone without My Athanors: %d %s", w.Code, w.Body.String())
	}
	if w := parTel("/athanors/"+lb.ID+"/api/etat", "X-Athanor", b.csrf); w.Code != http.StatusForbidden {
		t.Fatalf("the phone opens B unasked: %d", w.Code)
	}
	if w := parTel("/api/hub", "X-Athanor", a.csrf); strings.Contains(w.Body.String(), "#athanors") {
		t.Fatal("My Athanors in the phone's menu")
	}
	if w := fenetreTest(a, "POST", "/api/athanors/"+lb.ID, `{"appareils":["tel"]}`); w.Code != http.StatusOK {
		t.Fatalf("A's window ticks the phone: %d %s", w.Code, w.Body.String())
	}
	if w := parTel("/athanors/"+lb.ID+"/api/etat", "X-Athanor", b.csrf); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"nom_app":"Serveur B"`) {
		t.Fatalf("the phone opens B: %d %s", w.Code, w.Body.String())
	}
	if w := parTel("/api/hub", "X-Athanor", a.csrf); !strings.Contains(w.Body.String(), "#athanors") {
		t.Fatal("My Athanors not in the phone's menu once allowed")
	}
	if w := parTel("/api/athanors/"+lb.ID, "X-Athanor", a.csrf); w.Code != http.StatusForbidden {
		t.Fatalf("the phone manages My Athanors: %d", w.Code)
	}

	// B links C; A does not open C through B until B's window allows A there
	lc := lierTest(t, b, c, `{"accepter":true}`)
	cheminC := "/athanors/" + lb.ID + "/athanors/" + lc.ID + "/api/etat"
	if w := fenetreTest(a, "GET", cheminC, "", "X-Athanor", c.csrf); w.Code != http.StatusForbidden {
		t.Fatalf("A opens C unasked: %d %s", w.Code, w.Body.String())
	}
	if w := fenetreTest(b, "POST", "/api/athanors/"+lc.ID, `{"appareils":["`+appA.ID+`"]}`); w.Code != http.StatusOK {
		t.Fatalf("B's window allows A to C: %d %s", w.Code, w.Body.String())
	}
	w = fenetreTest(a, "GET", cheminC, "", "X-Athanor", c.csrf)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"nom_app":"Serveur C"`) {
		t.Fatalf("A opens C through B: %d %s", w.Code, w.Body.String())
	}
	if w := fenetreTest(a, "GET", "/athanors/"+lb.ID+"/athanors/"+lc.ID, "", "Sec-Fetch-Mode", "navigate"); w.Code != http.StatusSeeOther ||
		w.Header().Get("Location") != "/athanors/"+lb.ID+"/athanors/"+lc.ID+"/" {
		t.Fatalf("B's redirect through A keeps both prefixes: %d %q", w.Code, w.Header().Get("Location"))
	}
	// B's card on A now names C (asked again: cartes=0 on B, its own cards only), and lists B's project, never its folder
	b.mu.Lock()
	b.config.Projets = append(b.config.Projets, Projet{Nom: "Site", Dossier: t.TempDir()})
	b.mu.Unlock()
	b.rafraichirCarte(lc)
	a.rafraichirCarte(lb)
	w = fenetreTest(a, "GET", "/api/athanors", "")
	corpsJSON(t, w, &vue)
	if len(vue.Liste) != 1 || len(vue.Liste[0].Enfants) != 1 || vue.Liste[0].Enfants[0].Nom != "Serveur C" || !vue.Liste[0].Enfants[0].EnLigne {
		t.Fatalf("B's card names C: %+v", vue.Liste)
	}
	if d := vue.Liste[0].Detail; vue.Liste[0].Projets != 1 || len(d) != 1 || d[0].Nom != "Site" || d[0].Actif || strings.Contains(w.Body.String(), `"dossier"`) {
		t.Fatalf("B's projects on its card: %+v %s", vue.Liste[0], w.Body.String())
	}

	// B's new address (a quick tunnel after a restart of its computer): the key stays good
	if w := fenetreTest(a, "POST", "/api/athanors/"+lb.ID, `{"url":"`+srvB.URL+`/appairer?c=nouveau"}`); w.Code != http.StatusOK {
		t.Fatalf("new address: %d %s", w.Code, w.Body.String())
	}
	if w := fenetreTest(a, "POST", "/api/athanors/"+lb.ID, `{"url":"http://ailleurs"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("an address without https: %d", w.Code)
	}

	// B out of reach: a page says so, with a way back
	srvB.Close()
	a.mesA().mu.Lock()
	delete(a.mesA().csrf, lb.ID)
	a.mesA().mu.Unlock()
	w = fenetreTest(a, "GET", "/athanors/"+lb.ID+"/", "", "X-Athanor", "", "Sec-Fetch-Mode", "navigate")
	if w.Code != http.StatusFailedDependency || !strings.Contains(w.Body.String(), "does not answer") || !strings.Contains(w.Body.String(), `href="../../#athanors"`) {
		t.Fatalf("B out of reach: %d %s", w.Code, w.Body.String())
	}

	// removed from A: its key and its link gone, the phone's access to it too
	if w := fenetreTest(a, "DELETE", "/api/athanors/"+lb.ID, ""); w.Code != http.StatusOK {
		t.Fatalf("remove: %d %s", w.Code, w.Body.String())
	}
	if len(a.config.MesAthanor) != 0 || slices.Contains(a.config.Distance.Appareils[0].Athanors, lb.ID) {
		t.Fatalf("after removal: %+v %+v", a.config.MesAthanor, a.config.Distance.Appareils)
	}
	if _, err := a.cleLien(lb); err == nil && lb.Coffre == "" {
		t.Fatal("its key kept in memory")
	}
}

// The owner's answer: refused, a name and an access chosen, and what a device can never do.
func TestAppairageValidation(t *testing.T) {
	isolerDonnees(t) // its configuration written aside: a later test (TestBarriereI4) expects none in the shared folder
	s, h, _ := serveurDistance(t)
	api := []string{"X-Athanor", "jeton"}

	// refused: the device learns it, no device is made
	dem := ouvrirDemandeTest(t, s, h)
	appelDistance(h, "POST", routeAppairer, dem, "chiffres="+s.vueDistance().Chiffres, "Origin", "https://abc-def.trycloudflare.com")
	repondreDemandeTest(t, s, `{"accepter":false}`)
	if w := appelDistance(h, "GET", routeAppairer, dem, ""); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "refused") || valeurCookie(w, cookieAppareil) != "" {
		t.Fatalf("refused: %d %s", w.Code, w.Body.String())
	}
	if len(s.config.Distance.Appareils) != 0 {
		t.Fatal("a refused device was made")
	}

	// another Athanor pairs in JSON: its proposed name; the owner renames it and opens My Athanors to it
	s.config.MesAthanor = []AthanorLie{{ID: "lie1", Nom: "Autre", URL: "https://autre.example"}}
	dem = ouvrirDemandeTest(t, s, h)
	w := appelDistance(h, "POST", routeAppairer, dem, "chiffres="+s.vueDistance().Chiffres+"&nom=Athanor+Atelier&sorte=athanor", "Origin", "https://abc-def.trycloudflare.com", "Accept", "application/json")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"etat":"attente"}` {
		t.Fatalf("JSON digits: %d %s", w.Code, w.Body.String())
	}
	if l := s.demandesEnAttente(); len(l) != 1 || l[0].Nom != "Athanor Atelier" || !l[0].Athanor {
		t.Fatalf("request: %+v", l)
	}
	repondreDemandeTest(t, s, `{"accepter":true,"nom":"  Atelier\u0007 ","mes_athanor":true,"athanors":["lie1","inconnu"]}`)
	w = appelDistance(h, "GET", routeAppairer, dem, "", "Accept", "application/json")
	var rep struct{ Etat, Cle string }
	corpsJSON(t, w, &rep)
	if rep.Etat != "accepte" || rep.Cle == "" || valeurCookie(w, cookieAppareil) != "" {
		t.Fatalf("JSON key: %s", w.Body.String())
	}
	a := s.config.Distance.Appareils[0]
	if a.Nom != "Atelier" || !a.Athanor || !a.MesAthanor || !slices.Equal(a.Athanors, []string{"lie1"}) {
		t.Fatalf("device: %+v", a)
	}

	// the window takes My Athanors back; without it a device never answers a pairing nor gives an access; it renames
	if w := fenetreTest(s, "POST", "/api/distance/appareils/"+a.ID, `{"mes_athanor":false}`); w.Code != http.StatusOK || s.config.Distance.Appareils[0].MesAthanor {
		t.Fatalf("the window sets the access: %d", w.Code)
	}
	if w := appelDistance(h, "POST", "/api/distance/demandes/x", rep.Cle, `{"accepter":true}`, api...); w.Code != http.StatusForbidden {
		t.Fatalf("a device without My Athanors answers: %d", w.Code)
	}
	if w := appelDistance(h, "POST", "/api/distance/appareils/"+a.ID, rep.Cle, `{"mes_athanor":true}`, api...); w.Code != http.StatusForbidden {
		t.Fatalf("a device gives itself My Athanors: %d", w.Code)
	}
	if w := appelDistance(h, "POST", "/api/distance/appareils/"+a.ID, rep.Cle, `{"nom":"Atelier 2"}`, api...); w.Code != http.StatusOK || s.config.Distance.Appareils[0].Nom != "Atelier 2" {
		t.Fatalf("a device renames: %d", w.Code)
	}
	if w := fenetreTest(s, "POST", "/api/distance/demandes/fini", `{"accepter":true}`); w.Code != http.StatusNotFound {
		t.Fatalf("an answer to nothing: %d", w.Code)
	}
}

// A device with My Athanors is a master: it sees the pairing (link, digits, requests), allows new devices, and gives
// every device at most the linked Athanors it has itself, never touching the others.
func TestAppareilMaitre(t *testing.T) {
	isolerDonnees(t)
	s, h, _ := serveurDistance(t)
	api := []string{"X-Athanor", "jeton"}
	s.config.MesAthanor = []AthanorLie{{ID: "l1", Nom: "Un", URL: "https://un.example"}, {ID: "l2", Nom: "Deux", URL: "https://deux.example"}}
	cle := func(c string) string { return strings.Repeat(c, 2*longueurCleDist) }
	s.config.Distance.Appareils = []Appareil{
		{ID: "maitre", Nom: "Maître", Hash: hacherCle(cle("a")), MesAthanor: true, Athanors: []string{"l1"}},
		{ID: "simple", Nom: "Simple", Hash: hacherCle(cle("b"))},
		{ID: "autre", Nom: "Autre", Hash: hacherCle(cle("c")), MesAthanor: true, Athanors: []string{"l2"}},
	}
	maitre, simple := "maitre."+cle("a"), "simple."+cle("b")
	appareil := func(id string) Appareil {
		for _, a := range s.config.Distance.Appareils {
			if a.ID == id {
				return a
			}
		}
		t.Fatalf("no device %s", id)
		return Appareil{}
	}

	// the pairing: the master sees it, the plain device never
	var vm, vs DistanceVue
	corpsJSON(t, appelDistance(h, "GET", "/api/distance", maitre, "", api...), &vm)
	corpsJSON(t, appelDistance(h, "GET", "/api/distance", simple, "", api...), &vs)
	if vm.Lien == "" || vm.Chiffres == "" || vs.Lien != "" || vs.Chiffres != "" {
		t.Fatalf("pairing shown: master %q %q, plain %q %q", vm.Lien, vm.Chiffres, vs.Lien, vs.Chiffres)
	}
	dem := ouvrirDemandeTest(t, s, h)
	appelDistance(h, "POST", routeAppairer, dem, "chiffres="+s.vueDistance().Chiffres, "Origin", "https://abc-def.trycloudflare.com")
	var em, es EtatVue
	corpsJSON(t, appelDistance(h, "GET", "/api/etat", maitre, "", api...), &em)
	corpsJSON(t, appelDistance(h, "GET", "/api/etat", simple, "", api...), &es)
	if len(em.Appairages) != 1 || len(es.Appairages) != 0 {
		t.Fatalf("requests: master %+v, plain %+v", em.Appairages, es.Appairages)
	}
	id := em.Appairages[0].ID
	if w := appelDistance(h, "POST", "/api/distance/demandes/"+id, simple, `{"accepter":true}`, api...); w.Code != http.StatusForbidden {
		t.Fatalf("the plain device answers: %d", w.Code)
	}
	// the master allows it, giving l1 and l2: it gets l1 only (the master does not have l2)
	if w := appelDistance(h, "POST", "/api/distance/demandes/"+id, maitre, `{"accepter":true,"nom":"Nouveau","mes_athanor":true,"athanors":["l1","l2"]}`, api...); w.Code != http.StatusOK {
		t.Fatalf("the master allows: %d %s", w.Code, w.Body.String())
	}
	if n := s.config.Distance.Appareils[3]; n.Nom != "Nouveau" || !n.MesAthanor || !slices.Equal(n.Athanors, []string{"l1"}) {
		t.Fatalf("the new device: %+v", n)
	}

	// the master changes another device's access within l1 only: its l2 stays, My Athanors is not taken back
	if w := appelDistance(h, "POST", "/api/distance/appareils/autre", maitre, `{"athanors":["l1"]}`, api...); w.Code != http.StatusOK || !slices.Equal(appareil("autre").Athanors, []string{"l1", "l2"}) {
		t.Fatalf("given l1: %d %+v", w.Code, appareil("autre").Athanors)
	}
	if w := appelDistance(h, "POST", "/api/distance/appareils/autre", maitre, `{"athanors":[]}`, api...); w.Code != http.StatusOK || !slices.Equal(appareil("autre").Athanors, []string{"l2"}) {
		t.Fatalf("l1 taken back, l2 kept: %d %+v", w.Code, appareil("autre").Athanors)
	}
	if w := appelDistance(h, "POST", "/api/distance/appareils/autre", maitre, `{"mes_athanor":false}`, api...); w.Code != http.StatusForbidden || !appareil("autre").MesAthanor {
		t.Fatalf("My Athanors taken back from one with l2: %d", w.Code)
	}

	// who may open l1: the master that has it; never l2, the address, nor a removal
	if w := appelDistance(h, "POST", "/api/athanors/l1", maitre, `{"appareils":["simple"]}`, api...); w.Code != http.StatusOK || !appareil("simple").MesAthanor || !slices.Equal(appareil("simple").Athanors, []string{"l1"}) {
		t.Fatalf("the master gives l1: %d %+v", w.Code, appareil("simple"))
	}
	for _, c := range []struct{ m, p, corps string }{{"POST", "/api/athanors/l2", `{"appareils":["simple"]}`}, {"POST", "/api/athanors/l1", `{"url":"https://ailleurs.example"}`}, {"DELETE", "/api/athanors/l1", ""}} {
		if w := appelDistance(h, c.m, c.p, maitre, c.corps, api...); w.Code != http.StatusForbidden {
			t.Fatalf("%s %s %s from the master: %d", c.m, c.p, c.corps, w.Code)
		}
	}
}

// Every path the interface asks is relative: the same page works at / and relayed under /athanors/<id>/.
func TestInterfaceCheminsRelatifs(t *testing.T) {
	b, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, motif := range []string{`fetch\(\s*["'\x60]/`, `["'\x60]/api/`, `\.open\("POST", "/`, `register\("/`, `getRegistration\("/`} {
		if l := regexp.MustCompile(motif).FindAllIndex(b, -1); len(l) > 0 {
			ligne := strings.Count(string(b[:l[0][0]]), "\n") + 1
			t.Errorf("app.js:%d asks an absolute path (%s): it breaks My Athanors' relay", ligne, motif)
		}
	}
	page, _ := os.ReadFile("static/index.html")
	if regexp.MustCompile(`(src|href)="/`).Match(page) {
		t.Error("index.html links an absolute path")
	}
}

// A linked Athanor locked by its password: its card says so and opens all the same; through the relay its own
// screen asks for the password, which unlocks it for this Athanor only.
func TestMesAthanorVerrouille(t *testing.T) {
	isolerDonnees(t)
	a, _ := athanorTest(t, "PC fixe")
	b, srvB := athanorTest(t, "Serveur B")
	clientsTest(t, srvB)
	lb := lierTest(t, a, b, `{"accepter":true,"nom":"Le PC fixe"}`)
	b.mu.Lock()
	b.config.Sel, b.config.MotDePasseHash = "sel", hacherMotDePasse("secret")
	b.mu.Unlock()
	// its card asked again until it says what is expected (a refresh may be under way in the background)
	carte := func(attendu func(CarteAthanor) bool) CarteAthanor {
		m := a.mesA()
		var c CarteAthanor
		for fin := time.Now().Add(5 * time.Second); time.Now().Before(fin); time.Sleep(20 * time.Millisecond) {
			a.rafraichirCarte(lb)
			m.mu.Lock()
			if x := m.cartes[lb.ID]; x != nil {
				c = *x
			}
			m.mu.Unlock()
			if attendu(c) {
				break
			}
		}
		return c
	}
	if c := carte(func(c CarteAthanor) bool { return c.Erreur != "" }); !c.EnLigne || c.Erreur != "Locked: open it and type its password." || !c.Relayable {
		t.Fatalf("locked: %+v", c)
	}
	const api = "/athanors/"
	if w := fenetreTest(a, "GET", api+lb.ID+"/api/journal", "", "X-Athanor", b.csrf); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "Locked") {
		t.Fatalf("B through A before its password: %d %s", w.Code, w.Body.String())
	}
	if w := fenetreTest(a, "POST", api+lb.ID+"/api/deverrouiller", `{"mot_de_passe":"secret"}`, "X-Athanor", b.csrf); w.Code != http.StatusOK {
		t.Fatalf("its password through A: %d %s", w.Code, w.Body.String())
	}
	if w := fenetreTest(a, "GET", api+lb.ID+"/api/journal", "", "X-Athanor", b.csrf); w.Code != http.StatusOK {
		t.Fatalf("B through A after its password: %d %s", w.Code, w.Body.String())
	}
	if c := carte(func(c CarteAthanor) bool { return c.Version != "" }); c.Erreur != "" || !c.Relayable || c.Version != versionAthanor {
		t.Fatalf("unlocked: %+v", c)
	}
	if !b.verrouillePour(httptest.NewRequest("GET", "/api/journal", nil)) {
		t.Fatal("B's own window unlocked by A")
	}
}
