package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// piloteReglagesTest: a pilot of the project in this folder, started with the kit's models (MODEL=sonnet, no
// fallback, sub-agents like the lead, haiku for the simple tasks), as lancerPilote builds it from the .env.
func piloteReglagesTest(t *testing.T, s *Serveur, nom string) *pilote {
	t.Helper()
	p, ok := s.projetNomme(nom)
	if !ok {
		t.Fatal("unknown project " + nom)
	}
	if err := os.MkdirAll(p.Atelier(), 0o755); err != nil {
		t.Fatal(err)
	}
	return &pilote{kit: s.config.Kit, projet: p.Dossier, etat: p.Atelier(), model: "sonnet", cheapModel: "haiku"}
}

// modelesPropres: the project's own models as its Working mode writes them (POST /api/mode, modeles_projet.go);
// "" puts one back to Settings.
func modelesPropres(t *testing.T, s *Serveur, nom string, m map[string]string) {
	t.Helper()
	p, _ := s.projetNomme(nom)
	if err := p.ecrireMode(ModeVue{Modeles: m}); err != nil {
		t.Fatal(err)
	}
}

// modelesCycle: what a cycle that starts now launches: the lead's --model and --fallback-model, the sub-agents'
// and the simple tasks' models (the variables preparerEquipe gives the team).
func modelesCycle(p *pilote) string {
	p.prendreReglagesProjet()
	return strings.Join([]string{p.model, p.fallbackModel, p.subagentModel, p.cheapModel}, ",")
}

// TestReglagesDeuxProjets (M290, note 01h48 §4; 2.53.0's Models): two projects, two lead models: each pilot launches
// its own, a project that chose nothing keeps the kit's; the automatic stop on quota is the project's rule in the
// place of the kit's, window by window; the chat and the team page follow the project's model.
func TestReglagesDeuxProjets(t *testing.T) {
	s, appel := reglagesTest(t)
	demo, autre := piloteReglagesTest(t, s, "demo"), piloteReglagesTest(t, s, "autre")
	definir := func(projet, cle, valeur string) {
		t.Helper()
		if code, v := appel("POST", projet, "", map[string]any{"cle": cle, "valeur": valeur}); code != 200 {
			t.Fatalf("%s %s=%s: %d %v", projet, cle, valeur, code, v)
		}
	}
	if a, b := modelesCycle(demo), modelesCycle(autre); a != "sonnet,,,haiku" || b != a {
		t.Fatalf("no setting of their own: demo %q, autre %q", a, b)
	}
	modelesPropres(t, s, "demo", map[string]string{"MODEL": "opus", "FALLBACK_MODEL": "sonnet", "SUBAGENT_MODEL": "auto"})
	modelesPropres(t, s, "autre", map[string]string{"CHEAP_MODEL": "sonnet"})
	if code, _ := appel("POST", "demo", "", map[string]any{"cle": "modele", "valeur": "opus"}); code == 200 {
		t.Error("a model is still a setting of This project's settings: its one place is the Working mode")
	}
	if a, b := modelesCycle(demo), modelesCycle(autre); a != "opus,sonnet,auto,haiku" || b != "sonnet,,,sonnet" {
		t.Errorf("two projects, two commands: demo %q, autre %q", a, b)
	}
	if v := variablesReglagesProjet(demo.projet)["MODEL"]; v != "opus" { // sessionChat and apiAgents read this
		t.Errorf("the chat of demo: model %q", v)
	}
	if v := variablesReglagesProjet(autre.projet); len(v) != 1 || v["CHEAP_MODEL"] != "sonnet" {
		t.Errorf("the variables of autre: %v", v)
	}
	if v := variablesReglagesProjet(t.TempDir()); len(v) != 0 { // a folder that is no project of the application
		t.Errorf("unknown folder: %v", v)
	}
	modelesPropres(t, s, "demo", map[string]string{"MODEL": ""})
	if a := modelesCycle(demo); a != "sonnet,sonnet,auto,haiku" {
		t.Errorf("back to the default: %q", a)
	}

	// quota: the kit stops everything at 90 % of the 5 hours and pauses at 80 % of the week
	regles := filepath.Join(s.config.Kit, "logs", "quota-arret.json")
	_ = os.MkdirAll(filepath.Dir(regles), 0o755)
	if err := os.WriteFile(regles, []byte(`{"five_hour":{"seuil":90,"action":"maintenant"},"seven_day":{"seuil":80,"action":"pause"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	definir("demo", "quota_five_hour", "0")         // the urgent project goes on
	definir("demo", "quota_modele", "50:apres")     // a rule the kit does not have
	definir("autre", "quota_seven_day", "95:apres") // another threshold
	rd, ra := reglesQuotaProjet(demo.projet, regles), reglesQuotaProjet(autre.projet, regles)
	if _, ok := rd["five_hour"]; ok || rd["seven_day"] != (regleSeuil{80, "pause"}) || rd["modele"] != (regleSeuil{50, "apres"}) || len(rd) != 2 {
		t.Errorf("rules of demo: %v", rd)
	}
	if ra["five_hour"] != (regleSeuil{90, "maintenant"}) || ra["seven_day"] != (regleSeuil{95, "apres"}) || len(ra) != 2 {
		t.Errorf("rules of autre: %v", ra)
	}
	_ = os.Remove(regles) // no rule in the kit: only the project's own
	if r := reglesQuotaProjet(demo.projet, regles); len(r) != 1 || r["modele"] != (regleSeuil{50, "apres"}) {
		t.Errorf("rules of demo without the kit's file: %v", r)
	}
	if demo.seuilQuota() != "" { // a rule and no log of a session: nothing to stop
		t.Error("seuilQuota without a log")
	}
}

// TestReglageTacheEnCours (M290): a setting changed while a cycle runs: this cycle keeps the model it started
// with, the next one takes the new value; the other project's pilot never sees it.
func TestReglageTacheEnCours(t *testing.T) {
	s, _ := reglagesTest(t)
	demo, autre := piloteReglagesTest(t, s, "demo"), piloteReglagesTest(t, s, "autre")
	if a := modelesCycle(demo); a != "sonnet,,,haiku" { // the cycle starts
		t.Fatalf("first cycle: %q", a)
	}
	demo.modeleCycle = demo.model
	modelesPropres(t, s, "demo", map[string]string{"MODEL": "opus"}) // changed during the cycle
	if demo.model != "sonnet" || demo.modeleCycle != "sonnet" {
		t.Errorf("the cycle under way changed its model: %q, %q", demo.model, demo.modeleCycle)
	}
	if a := modelesCycle(autre); a != "sonnet,,,haiku" {
		t.Errorf("the other project took the change: %q", a)
	}
	if a := modelesCycle(demo); a != "opus,,,haiku" { // the next cycle
		t.Errorf("next cycle: %q", a)
	}
	modelesPropres(t, s, "demo", map[string]string{"MODEL": ""})
	if a := modelesCycle(demo); a != "sonnet,,,haiku" { // what the pilot started with stays the default
		t.Errorf("back to the default: %q", a)
	}
}

// Quota limits connection by connection (3.2.3): Settings' own for each subscription over the limits of every
// connection (a connection's own percent of before still counts, "no limit" leaves the whole quota); a project's own
// for one connection over them, a project's limit of before for every connection becoming each one's when one is
// changed; a connection marked at its limit by a percent only stops the projects whose limit there is not higher.
func TestLimitesParConnexion(t *testing.T) {
	s, appel := reglagesTest(t)
	kit := s.config.Kit
	definir := func(projet, cle, valeur string) {
		t.Helper()
		if code, v := appel("POST", projet, "", map[string]any{"cle": cle, "valeur": valeur}); code != 200 {
			t.Fatalf("%s %s=%s: %d %v", projet, cle, valeur, code, v)
		}
	}
	reglage := func(corps string) {
		t.Helper()
		w := httptest.NewRecorder()
		s.apiReglesQuota(w, httptest.NewRequest("POST", "/api/quota/arret", strings.NewReader(corps)))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", corps, w.Code, w.Body.String())
		}
	}
	env, regles := filepath.Join(kit, ".env"), filepath.Join(kit, "logs", "quota-arret.json")
	ecrireFichier(t, env, "MODEL=sonnet\n", 0o600)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"un","type":"subscription","secret":"jeton-un-0001","actif":true},{"id":"deux","type":"subscription","secret":"jeton-deux-0002","actif":true,"seuil":30}]}`, 0o600)
	ecrireFichier(t, regles, `{"five_hour":{"seuil":90,"action":"maintenant"}}`, 0o600)
	demo, _ := s.projetNomme("demo")
	autre, _ := s.projetNomme("autre")
	for _, p := range []Projet{demo, autre} { // a project's folder is recognised once it exists (memeFichier)
		if err := os.MkdirAll(p.Atelier(), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Settings: "un" switches at 20 % of the 5 hours and has no limit on the week; "deux" keeps its own 30 % of before
	reglage(`{"fenetre":"five_hour","seuil":20,"action":"bascule","connexion":"un"}`)
	reglage(`{"fenetre":"seven_day","seuil":0,"connexion":"un"}`)
	if r := reglesConnexion(regles, "", "un", 0); len(r) != 1 || r["five_hour"] != (regleSeuil{20, "bascule"}) {
		t.Fatalf("un in Settings: %v", r)
	}
	if r := reglesConnexion(regles, "", "deux", 30); len(r) != 3 || r["five_hour"] != (regleSeuil{30, "bascule"}) {
		t.Fatalf("deux, its own percent of before: %v", r)
	}

	// a project: its limit of before for every connection, then one connection's own
	definir("demo", "quota_five_hour", "50:apres")
	if r := reglesConnexion(regles, demo.Dossier, "un", 0); r["five_hour"] != (regleSeuil{50, "apres"}) {
		t.Fatalf("demo's limit for every connection: %v", r)
	}
	definir("demo", "quota_five_hour@un", "60:bascule")
	if p := lireReglagesProjets()["demo"]; p["quota_five_hour"] != "" || p["quota_five_hour@deux"] != "50:apres" || p["quota_five_hour@un"] != "60:bascule" {
		t.Fatalf("demo's limit of before, each connection's now: %v", p)
	}
	definir("demo", "quota_five_hour@deux", "defaut")
	if r := reglesConnexion(regles, demo.Dossier, "deux", 30); r["five_hour"] != (regleSeuil{30, "bascule"}) {
		t.Fatalf("deux back to Settings for demo: %v", r)
	}
	definir("autre", "quota_five_hour@un", "0")
	if r := reglesConnexion(regles, autre.Dossier, "un", 0); len(r) != 0 {
		t.Fatalf("autre: no limit on un: %v", r)
	}

	// "un" marked at 20 % of the 5 hours by a pilot under Settings' limits
	choisir := func(dossier string) string {
		return choisirConnexion(LireEnv(env), kit, nil, nil, dossier, true, "").Connexion.ID
	}
	marquerConnexion(kit, "un", time.Now().Unix()+3600, 20, "five_hour", "5-hour session at 21% (threshold 20%)")
	if a, b, c := choisir(""), choisir(demo.Dossier), choisir(autre.Dossier); a != "deux" || b != "un" || c != "un" {
		t.Fatalf("marked at 20 %%: Settings %s, demo (60 %%) %s, autre (no limit) %s", a, b, c)
	}
	marquerConnexion(kit, "un", time.Now().Unix()+3600, 0, "", "Claude refused, quota full")
	if a, b := choisir(demo.Dossier), choisir(autre.Dossier); a != "deux" || b != "deux" {
		t.Fatalf("Claude's refusal: demo %s, autre %s", a, b)
	}

	// the cards of demo
	cartes := s.limitesConnexions("demo")
	if len(cartes) != 2 || cartes[0].ID != "un" || cartes[0].Regles["five_hour"] != (RegleQuota{60, "bascule"}) ||
		cartes[0].Defaut["five_hour"] != (RegleQuota{20, "bascule"}) || cartes[0].Propre["five_hour"] != "60:bascule" || cartes[1].Propre["five_hour"] != "" {
		t.Fatalf("demo's cards: %+v", cartes)
	}
	if g := s.limitesConnexions(""); len(g) != 2 || g[1].Regles["seven_day"] != (RegleQuota{30, "bascule"}) || g[0].Propre != nil {
		t.Fatalf("Settings' cards: %+v", g)
	}

	// Claude's refusal, the window full: that window's action ("no limit" with one is 100 %), none: automatic ("")
	definir("autre", "quota_seven_day@un", "100:pause")
	definir("autre", "quota_modele@un", "100:maintenant")
	p := &pilote{kit: kit, projet: autre.Dossier}
	p.connexion.ID = "un"
	if a, b, c := p.actionQuotaPlein("seven_day"), p.actionQuotaPlein("seven_day_opus"), p.actionQuotaPlein("five_hour"); a != "pause" || b != "maintenant" || c != "" {
		t.Fatalf("at Claude's refusal: week %q, a model's week %q, 5 hours (no limit) %q", a, b, c)
	}
}

// TestLimitesConnexionsCocheesOff: a project's cards follow the pilot's choice (connexionsPermises): the connections ticked
// in Manage, in the project's order, even off in Settings; never chosen: the ones on; only ids gone: none.
func TestLimitesConnexionsCocheesOff(t *testing.T) {
	s, appel := reglagesTest(t)
	kit := s.config.Kit
	ecrireFichier(t, filepath.Join(kit, ".env"), "MODEL=sonnet\n", 0o600)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"un","type":"subscription","secret":"jeton-un-0001","actif":true},{"id":"deux","type":"subscription","secret":"jeton-deux-0002"},{"id":"trois","type":"subscription","secret":"jeton-trois-0003"}]}`, 0o600)
	demo, _ := s.projetNomme("demo")
	if err := os.MkdirAll(demo.Atelier(), 0o755); err != nil {
		t.Fatal(err)
	}
	for v, attendu := range map[string]string{"": "un", "partie": "", "none": "", "deux": "deux", "trois,deux": "trois,deux", "deux,un,deux,trois": "deux,un,trois"} {
		if code, r := appel("POST", "demo", "", map[string]any{"cle": "connexions", "valeur": v}); code != 200 {
			t.Fatalf("%q: %d %v", v, code, r)
		}
		var ids []string
		for _, c := range s.limitesConnexions("demo") {
			ids = append(ids, c.ID)
		}
		if strings.Join(ids, ",") != attendu {
			t.Fatalf("ticked %q: cards %v, want %s", v, ids, attendu)
		}
		if c := choisirConnexion(LireEnv(filepath.Join(kit, ".env")), kit, nil, connexionsDuProjet(demo.Dossier), demo.Dossier, false, ""); len(ids) == 0 && c.Connexion.presente() || len(ids) > 0 && c.Connexion.ID != ids[0] {
			t.Fatalf("ticked %q: the pilot on %q, the cards on %v", v, c.Connexion.ID, ids)
		}
	}
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"un","type":"api","secret":"cle-un-0001","actif":true}]}`, 0o600)
	appel("POST", "demo", "", map[string]any{"cle": "connexions", "valeur": ""})
	if b, _ := json.Marshal(s.limitesConnexions("demo")); string(b) != "[]" {
		t.Fatalf("no subscription on: %s, want [] (null keeps the page's cards of before)", b)
	}
}

// TestReglagesProjetNeuf: New project's settings before the project exists: Settings' values, never another project's,
// and a card for every subscription, off ones included (the page keeps those the project will use), with Settings' limits.
func TestReglagesProjetNeuf(t *testing.T) {
	s, appel := reglagesTest(t)
	kit := s.config.Kit
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"un","type":"subscription","secret":"jeton-un-0001","actif":true},{"id":"cle","type":"api","secret":"cle-0002","actif":true},{"id":"deux","type":"subscription","secret":"jeton-deux-0003","seuil":30}]}`, 0o600)
	if code, r := appel("POST", "demo", "", map[string]any{"cle": "connexions", "valeur": "deux"}); code != 200 {
		t.Fatalf("demo: %d %v", code, r)
	}
	w := httptest.NewRecorder()
	s.apiReglagesProjetNeuf(w, httptest.NewRequest("GET", "/api/projets/reglages", nil))
	var v struct {
		Reglages []ReglageVue          `json:"reglages"`
		Limites  []LimitesConnexionVue `json:"limites"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
		t.Fatalf("%d %v %s", w.Code, err, w.Body)
	}
	for _, r := range v.Reglages {
		if r.Propre != "" || r.Valeur != r.Defaut {
			t.Fatalf("a new project follows Settings: %+v", r)
		}
	}
	if len(v.Limites) != 2 || v.Limites[0].ID != "un" || v.Limites[1].ID != "deux" || v.Limites[1].Defaut["five_hour"] != (RegleQuota{30, "bascule"}) {
		t.Fatalf("every subscription's card with Settings' limits: %+v", v.Limites)
	}
}

// TestConnexionEnServiceDuProjet (3.5.10): a key left out of a project is neither the one its chat runs on nor the
// one its page says is in use; the page says the key its cycle runs on; a project's quota reports never stand for
// every project's.
func TestConnexionEnServiceDuProjet(t *testing.T) {
	s, appel := reglagesTest(t)
	kit := s.config.Kit
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"un","type":"subscription","secret":"jeton-un-0001","actif":true},{"id":"deux","type":"subscription","secret":"jeton-deux-0002","actif":true}]}`, 0o600)
	demo, _ := s.projetNomme("demo")
	autre, _ := s.projetNomme("autre")
	for _, p := range []Projet{demo, autre} {
		if err := os.MkdirAll(p.LogsDir(), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if code, r := appel("POST", "demo", "", map[string]any{"cle": "connexions", "valeur": "deux"}); code != 200 {
		t.Fatalf("%d %v", code, r)
	}
	accueil := t.TempDir() // the home conversation's folder: no project
	for dossier, veut := range map[string]string{"": "un", demo.Dossier: "deux", autre.Dossier: "un", accueil: "un"} {
		if c := connexionCourante(kit, dossier); c.ID != veut {
			t.Fatalf("%q: %q, want %q", dossier, c.ID, veut)
		}
	}
	enService := func(l []QuotaConnexion) (ids []string) {
		for _, c := range l {
			if c.Utilisee {
				ids = append(ids, c.ID)
			}
		}
		return ids
	}
	// 3.5.11: demo's page shows its one key's quota alone (no block per key), the key left out only while its cycle
	// still runs on it; a project with no choice shows them all
	if l := s.quotasConnexions(s.config.Projets, demo.Dossier, "deux"); l != nil {
		t.Fatalf("demo's page: a block per key %v", l)
	}
	if l := enService(s.quotasConnexions(s.config.Projets, demo.Dossier, "un")); strings.Join(l, ",") != "un" {
		t.Fatalf("demo's page, its cycle still on un: in use %v", l)
	}
	if l := s.quotasConnexions(s.config.Projets, autre.Dossier, "un"); len(l) != 2 || strings.Join(enService(l), ",") != "un" {
		t.Fatalf("autre's page: %v", l)
	}

	// the chat's session: the project's key in its environment, Settings' for no project
	for _, k := range append(clesConnexionClaude, "MODEL", "PATH") {
		t.Setenv(k, os.Getenv(k))
		if k != "PATH" {
			_ = os.Unsetenv(k)
		}
	}
	ancienK, ancienP := kitConnexion, projetConnexion
	t.Cleanup(func() { kitConnexion, projetConnexion = ancienK, ancienP })
	for dossier, veut := range map[string]string{demo.Dossier: "jeton-deux-0002", accueil: "jeton-un-0001"} {
		_ = os.Unsetenv("CLAUDE_CODE_OAUTH_TOKEN")
		chargerEnvKit(kit, dossier)
		if j := os.Getenv("CLAUDE_CODE_OAUTH_TOKEN"); j != veut {
			t.Fatalf("%q: the chat's token %q, want %q", dossier, j, veut)
		}
	}

	// the cycle's own key while it runs; each list of projects its own reports
	evt := `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"five_hour":{"utilization":0.5,"resetsAt":` + fmt.Sprint(time.Now().Unix()+3600) + `}}}}` + "\n"
	f := filepath.Join(autre.LogsDir(), "cycle-20261207-100000-0001.jsonl")
	ecrireFichier(t, f, evt, 0o644)
	noterConnexionCycle(f, "deux")
	if id := connexionDuCycle(autre); id != "deux" {
		t.Fatalf("autre's cycle on %q", id)
	}
	oublierQuotasConnexions()
	if q := quotasParConnexion(kit, []Projet{demo}); q["deux"] != nil {
		t.Fatalf("demo's reports: %v", q)
	}
	if q := quotasParConnexion(kit, s.config.Projets); q["deux"] == nil {
		t.Fatal("every project's reports: demo's only, read just before")
	}
}

// TestCleApiSurLaCarte (5.2.0): a project's API key is on its page beside its subscriptions, with its spend, its budget
// and when the project last ran on it (never: 0), even with a single subscription.
func TestCleApiSurLaCarte(t *testing.T) {
	s, _ := reglagesTest(t)
	kit := s.config.Kit
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"un","type":"subscription","secret":"jeton-un-0001","actif":true},{"id":"api1","nom":"Free","type":"api","secret":"temoin-api-0002","actif":true,"budget":5}]}`, 0o600)
	demo, _ := s.projetNomme("demo")
	if err := os.MkdirAll(demo.LogsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	carte := func() QuotaConnexion {
		t.Helper()
		l := s.quotasConnexions(s.config.Projets, demo.Dossier, "un")
		if len(l) != 2 || l[0].Type != "" || !l[0].Utilisee || l[1].ID != "api1" || l[1].Type != modeConnexionAPI || l[1].Utilisee {
			t.Fatalf("the subscription in use, then the API key: %+v", l)
		}
		return l[1]
	}
	if c := carte(); c.Dernier != 0 || c.Depense != 0 || c.Budget != 5 {
		t.Fatalf("never used: %+v", c)
	}
	noterDepense(kit, modeConnexionAPI, "api1", 1.5, "autre", "cycle 1")
	for _, n := range []string{"cycle-20261226-100000-0001", "cycle-20261227-111138-0002"} {
		noterConnexionCycle(filepath.Join(demo.LogsDir(), n+".jsonl"), "api1")
	}
	noterConnexionCycle(filepath.Join(demo.LogsDir(), "cycle-20261227-120000-0003.jsonl"), "un")
	if c := carte(); c.Dernier != time.Date(2026, 12, 27, 11, 11, 38, 0, time.Local).Unix() || c.Depense != 1.5 {
		t.Fatalf("used at 11:11:38, 1.50 $ spent: %+v", c)
	}
}
