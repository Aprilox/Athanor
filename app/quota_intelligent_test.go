package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func quotaSemaine(util float64, reinit int64) *EtatQuota {
	return &EtatQuota{Fenetres: []FenetreQuota{{Nom: "seven_day", Utilisation: &util, Reinit: reinit}}}
}

func idsConnexions(l []ConnexionClaude) string {
	var ids []string
	for _, c := range l {
		ids = append(ids, c.ID)
	}
	return strings.Join(ids, ",")
}

// TestOrdreIntelligent: the keys that play first, the week that starts again the earliest first; a week full or not known
// after them; the others last; the list's order between equals.
func TestOrdreIntelligent(t *testing.T) {
	m := int64(1_000_000)
	l := []ConnexionClaude{{ID: "a", Type: modeConnexionAbonnement}, {ID: "api", Type: modeConnexionAPI}, {ID: "b"}, {ID: "plein"}, {ID: "inconnu"}, {ID: "c"}}
	cles := map[string]bool{"a": true, "b": true, "plein": true, "inconnu": true, "c": true}
	quotas := map[string]*EtatQuota{"a": quotaSemaine(0.2, m+6*86400), "b": quotaSemaine(0.6, m+86400), "plein": quotaSemaine(1, m+3600), "c": quotaSemaine(0.1, m+6*86400)}
	if o := idsConnexions(ordreIntelligent(l, cles, quotas, m)); o != "b,a,c,plein,inconnu,api" {
		t.Fatalf("order %s", o)
	}
	quotas["b"] = quotaSemaine(0.6, m-10) // its week started again since its report: not known
	if o := idsConnexions(ordreIntelligent(l, cles, quotas, m)); o != "a,c,b,plein,inconnu,api" {
		t.Fatalf("a past reset: %s", o)
	}
	if o := idsConnexions(ordreIntelligent(l, map[string]bool{"c": true}, quotas, m)); o != "c,a,api,b,plein,inconnu" {
		t.Fatalf("one key that plays: %s", o)
	}
}

// TestOrdreIntelligentIA: the smart quota sorts Claude's keys among themselves, never the AIs the person put in order.
func TestOrdreIntelligentIA(t *testing.T) {
	m := int64(1_000_000)
	l := []ConnexionClaude{{ID: "ds", Type: modeConnexionIA, Fiche: "deepseek"}, {ID: "a", Type: modeConnexionAbonnement}, {ID: "gpt", Type: modeConnexionIA, Fiche: "openai"}, {ID: "b", Type: modeConnexionAbonnement}}
	quotas := map[string]*EtatQuota{"a": quotaSemaine(0.2, m+6*86400), "b": quotaSemaine(0.6, m+86400)}
	if o := idsConnexions(ordreIntelligent(l, map[string]bool{"a": true, "b": true}, quotas, m)); o != "ds,b,a,gpt" {
		t.Fatalf("order %s", o)
	}
	if (QuotaIntelligent{Cles: map[string]bool{"ds": true}}).joue(l[0]) {
		t.Fatal("another AI plays the smart quota")
	}
}

// TestModeleLeger: a lighter model only when every key that plays has less than the percent left in a window still open.
func TestModeleLeger(t *testing.T) {
	m := int64(1_000_000)
	cinq := func(util float64) *EtatQuota {
		return &EtatQuota{Fenetres: []FenetreQuota{{Nom: "five_hour", Utilisation: &util, Reinit: m + 3600}}}
	}
	q, cles := QuotaIntelligent{Leger: 15}, map[string]bool{"a": true, "b": true}
	quotas := map[string]*EtatQuota{"a": cinq(0.9), "b": quotaSemaine(0.95, m+86400)}
	for _, c := range []struct{ main, secours, veut string }{{"opus", "", "sonnet"}, {"", "", "sonnet"}, {"opus", "sonnet-x", "sonnet-x"}, {"claude-sonnet-4-5", "", ""}, {"haiku", "", ""}} {
		if got := modeleLeger(q, cles, quotas, m, c.main, c.secours); got != c.veut {
			t.Errorf("main %q, fallback %q: %q, want %q", c.main, c.secours, got, c.veut)
		}
	}
	quotas["a"] = cinq(0.5)
	if got := modeleLeger(q, cles, quotas, m, "opus", ""); got != "" {
		t.Errorf("a key with room: %q", got)
	}
	quotas["a"] = &EtatQuota{Fenetres: []FenetreQuota{{Nom: "five_hour", Utilisation: new(float64), Reinit: m - 1}}} // started again
	if got := modeleLeger(q, cles, quotas, m, "opus", ""); got != "" {
		t.Errorf("a key not known: %q", got)
	}
	if got := modeleLeger(QuotaIntelligent{}, cles, map[string]*EtatQuota{"a": cinq(1), "b": cinq(1)}, m, "opus", ""); got != "" {
		t.Errorf("off: %q", got)
	}
	// 3.3.6: the model chosen in Settings, never a heavier one than the project's
	plein := map[string]*EtatQuota{"a": cinq(0.95), "b": cinq(0.95)}
	for _, c := range []struct{ choix, main, secours, veut string }{{"haiku", "opus", "sonnet-x", "haiku"}, {"haiku", "claude-haiku-4-5", "", ""},
		{"haiku", "sonnet", "", "haiku"}, {"sonnet", "opus", "sonnet-x", "sonnet"}, {"sonnet", "sonnet", "", ""}, {"sonnet", "haiku", "", ""}} {
		if got := modeleLeger(QuotaIntelligent{Leger: 15, LegerModele: c.choix}, cles, plein, m, c.main, c.secours); got != c.veut {
			t.Errorf("%s, main %q: %q, want %q", c.choix, c.main, got, c.veut)
		}
	}
}

// TestASonder: the quick check asks only the subscriptions that play, not reported nor checked within the interval;
// nothing at all when the project does not use the smart quota.
func TestASonder(t *testing.T) {
	m := time.Now()
	limite := m.Add(-30 * time.Minute)
	l := []ConnexionClaude{{ID: "vieux", Type: modeConnexionAbonnement}, {ID: "frais", Type: modeConnexionAbonnement}, {ID: "jamais", Type: modeConnexionAbonnement},
		{ID: "tente", Type: modeConnexionAbonnement}, {ID: "api", Type: modeConnexionAPI}, {ID: "horsjeu", Type: modeConnexionAbonnement}}
	cles := map[string]bool{"vieux": true, "frais": true, "jamais": true, "tente": true, "api": true}
	quotas := map[string]*EtatQuota{"vieux": {Lu: m.Add(-2 * time.Hour).Unix()}, "frais": {Lu: m.Add(-5 * time.Minute).Unix()}, "horsjeu": {Lu: m.Add(-9 * time.Hour).Unix()}}
	tentees := map[string]time.Time{"tente": m.Add(-time.Minute)}
	if got := idsConnexions(aSonder(l, cles, quotas, tentees, limite)); got != "vieux,jamais" {
		t.Fatalf("asked: %s", got)
	}
	if got := aSonder(l, map[string]bool{}, quotas, tentees, limite); len(got) != 0 {
		t.Fatalf("the smart quota not used: %v", got)
	}
}

// TestQuotaIntelligentReglages: Settings' switch and keys (an API key left out by default), a project's own over them, the
// choice of the connection that follows, the Overview's order and forecast, and the API's checks.
func TestQuotaIntelligentReglages(t *testing.T) {
	s, appel := reglagesTest(t)
	kit := s.config.Kit
	env := filepath.Join(kit, ".env")
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"un","type":"subscription","secret":"jeton-un-0001","actif":true},{"id":"deux","type":"subscription","secret":"jeton-deux-0002","actif":true},{"id":"cle","type":"api","secret":"cle-api-0003","actif":true}]}`, 0o600)
	demo, _ := s.projetNomme("demo")
	autre, _ := s.projetNomme("autre")
	for _, p := range []Projet{demo, autre} {
		if err := os.MkdirAll(p.Atelier(), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// the quick checks: "un"'s week starts again in 6 days, "deux"'s tomorrow
	m := time.Now().Unix()
	for id, reinit := range map[string]int64{"un": m + 6*86400, "deux": m + 86400} {
		ecrireFichier(t, fichierSondeQuota(kit, id), fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"seven_day":{"utilization":0.4,"resetsAt":%d}}}}`+"\n", reinit), 0o644)
	}
	choisir := func(dossier string) string {
		t.Helper()
		oublierQuotasConnexions()
		return choisirConnexion(LireEnv(env), kit, nil, connexionsDuProjet(dossier), dossier, true, "").Connexion.ID
	}
	intelligent := func(corps string, code int) QuotaIntelligent {
		t.Helper()
		w := httptest.NewRecorder()
		s.apiQuotaIntelligent(w, httptest.NewRequest("POST", "/api/quota/intelligent", strings.NewReader(corps)))
		if w.Code != code {
			t.Fatalf("%s: %d %s", corps, w.Code, w.Body.String())
		}
		return vueQuotaIntelligent(kit)
	}
	definir := func(projet, cle, valeur string) {
		t.Helper()
		if code, v := appel("POST", projet, "", map[string]any{"cle": cle, "valeur": valeur}); code != 200 {
			t.Fatalf("%s %s=%s: %d %v", projet, cle, valeur, code, v)
		}
	}

	if a, b := choisir(""), choisir(demo.Dossier); a != "un" || b != "un" {
		t.Fatalf("off: the list's order, Settings %s, demo %s", a, b)
	}
	if q := lireQuotaIntelligent(kit); q.Actif || !q.Prevision || q.Leger != 0 || q.SondeMin != 30 || previsionQuota(kit) {
		t.Fatalf("defaults: %+v, forecast %v", q, previsionQuota(kit))
	}
	// 3.3.6: the lighter model is off unless chosen; 3.3.5's default (15, saved with any other option) is off too
	for fichier, veut := range map[string]int{`{"actif":false,"leger":15}`: 0, `{"actif":false,"leger":20}`: 20, `{"actif":false,"leger":15,"leger_choisi":true}`: 15} {
		ecrireFichier(t, fichierQuotaIntelligent(kit), fichier, 0o644)
		if q := lireQuotaIntelligent(kit); q.Leger != veut {
			t.Fatalf("%s: %d", fichier, q.Leger)
		}
	}
	_ = os.Remove(fichierQuotaIntelligent(kit))
	if q := intelligent(`{"actif":true}`, 200); !q.Cles["un"] || !q.Cles["deux"] || q.Cles["cle"] {
		t.Fatalf("the keys by default, the API key left out: %v", q.Cles)
	}
	if a, b := choisir(""), choisir(demo.Dossier); a != "deux" || b != "deux" {
		t.Fatalf("on: the week that starts again first, Settings %s, demo %s", a, b)
	}
	if !previsionQuota(kit) || reglageProjet("demo", "intelligent") != "1" {
		t.Fatalf("on: forecast %v, demo's default %q", previsionQuota(kit), reglageProjet("demo", "intelligent"))
	}
	// the pilot's side: a lighter model only once chosen, and every key it plays with nearly full
	p := &pilote{kit: kit, projet: demo.Dossier, model: "opus"}
	if q := intelligent(`{"leger":15}`, 200); q.Leger != 15 || !q.LegerChoisi {
		t.Fatalf("lighter model chosen: %+v", q)
	}
	if mod, _ := p.modeleLegerPilote(); mod != "" {
		t.Fatalf("room left: %q", mod)
	}
	for id, reinit := range map[string]int64{"un": m + 6*86400, "deux": m + 86400} {
		ecrireFichier(t, fichierSondeQuota(kit, id), fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"seven_day":{"utilization":0.95,"resetsAt":%d}}}}`+"\n", reinit), 0o644)
	}
	oublierQuotasConnexions()
	if mod, pct := p.modeleLegerPilote(); mod != "sonnet" || pct != 15 {
		t.Fatalf("every key nearly full: %q %d", mod, pct)
	}
	// the model chosen in Settings; the project's own threshold in Manage, over Settings' (off for it, or on for it alone)
	intelligent(`{"leger_modele":"haiku"}`, 200)
	if mod, _ := p.modeleLegerPilote(); mod != "haiku" {
		t.Fatalf("Haiku chosen: %q", mod)
	}
	for _, c := range []struct{ reglages, propre, veut string }{{"15", "0", ""}, {"0", "30", "haiku"}, {"0", "", ""}} {
		intelligent(`{"leger":`+c.reglages+`}`, 200)
		definir("demo", "leger", c.propre)
		if mod, _ := p.modeleLegerPilote(); mod != c.veut {
			t.Fatalf("Settings %s %%, demo's own %q: %q", c.reglages, c.propre, mod)
		}
	}
	intelligent(`{"leger_modele":""}`, 200)
	var ordres []string
	for _, c := range s.quotasConnexions(s.config.Projets, "", "") {
		ordres = append(ordres, fmt.Sprintf("%s:%d", c.ID, c.Ordre))
	}
	if strings.Join(ordres, " ") != "un:2 deux:1 cle:0" { // the API key is shown too, outside the smart quota's order
		t.Fatalf("the Overview's order: %v", ordres)
	}

	definir("demo", "intelligent", "0")
	if a, b := choisir(demo.Dossier), choisir(autre.Dossier); a != "un" || b != "deux" {
		t.Fatalf("off for demo only: demo %s, autre %s", a, b)
	}
	intelligent(`{"actif":false}`, 200)
	definir("autre", "intelligent", "1")
	if a, b := choisir(""), choisir(autre.Dossier); a != "un" || b != "deux" || !previsionQuota(kit) {
		t.Fatalf("on for autre only: Settings %s, autre %s, forecast %v", a, b, previsionQuota(kit))
	}
	definir("autre", "intelligent_cles", "un")
	if c := choisir(autre.Dossier); c != "un" {
		t.Fatalf("autre plays with un only: %s", c)
	}
	if q := intelligent(`{"cle":"un","joue":false,"leger":0,"sonde_min":60,"prevision":false}`, 200); q.Cles["un"] || q.Leger != 0 || q.SondeMin != 60 || previsionQuota(kit) {
		t.Fatalf("options: %+v", q)
	}
	for _, mauvais := range []string{`{"leger":60}`, `{"leger_modele":"opus"}`, `{"sonde_min":-1}`, `{"cle":"../x","joue":true}`, `nope`} {
		intelligent(mauvais, 400)
	}
	for _, c := range [][2]string{{"intelligent", "2"}, {"leger", "12"}, {"leger", "015"}} {
		if code, _ := appel("POST", "demo", "", map[string]any{"cle": c[0], "valeur": c[1]}); code != 400 {
			t.Fatalf("%s=%s: %d", c[0], c[1], code)
		}
	}

	// Always go on: for autre (its smart quota on) Settings' limits alone, its own of Manage left aside, every one
	// switching, Claude's refusal too; never for demo (its smart quota off) nor Settings' (off there)
	regles := filepath.Join(kit, "logs", "quota-arret.json")
	ecrireFichier(t, regles, `{"five_hour":{"seuil":70,"action":"apres"},"seven_day":{"seuil":100,"action":"maintenant"}}`, 0o644)
	definir("autre", "quota_five_hour", "50:pause")
	definir("demo", "quota_five_hour", "50:pause")
	if q := intelligent(`{"continu":true}`, 200); !q.Continu {
		t.Fatalf("Always go on saved: %+v", q)
	}
	ra, rd, rs := reglesConnexion(regles, autre.Dossier, "un", 0), reglesConnexion(regles, demo.Dossier, "un", 0), reglesConnexion(regles, "", "un", 0)
	if ra["five_hour"] != (regleSeuil{70, "bascule"}) || ra["seven_day"] != (regleSeuil{100, "bascule"}) {
		t.Fatalf("autre goes on: %v", ra)
	}
	if rd["five_hour"] != (regleSeuil{50, "pause"}) || rd["seven_day"].action != "maintenant" || rs["five_hour"].action != "apres" {
		t.Fatalf("demo and Settings as before: %v %v", rd, rs)
	}
	if a := (&pilote{kit: kit, projet: autre.Dossier}).actionQuotaPlein("seven_day"); a != "bascule" {
		t.Fatalf("autre at Claude's refusal: %q", a)
	}
	intelligent(`{"continu":false}`, 200)
	if r := reglesConnexion(regles, autre.Dossier, "un", 0); r["five_hour"] != (regleSeuil{50, "pause"}) {
		t.Fatalf("Always go on off: autre's own again: %v", r)
	}
	// 3.6.4: a project's own Always go on in Manage, over Settings'; never without its smart quota (demo)
	definir("autre", "continu", "1")
	definir("demo", "continu", "1")
	if r := reglesConnexion(regles, autre.Dossier, "un", 0); r["five_hour"] != (regleSeuil{70, "bascule"}) || continuIntelligent(kit, demo.Dossier) {
		t.Fatalf("on for autre alone: %v, demo %v", r, continuIntelligent(kit, demo.Dossier))
	}
	intelligent(`{"continu":true}`, 200)
	definir("autre", "continu", "0")
	if continuIntelligent(kit, autre.Dossier) || reglesConnexion(regles, autre.Dossier, "un", 0)["five_hour"] != (regleSeuil{50, "pause"}) {
		t.Fatal("off for autre, on in Settings: autre's own limits")
	}
	definir("autre", "continu", "")
	if !continuIntelligent(kit, autre.Dossier) || reglageProjet("autre", "continu") != "1" {
		t.Fatalf("autre as in Settings: %q", reglageProjet("autre", "continu"))
	}
	if code, _ := appel("POST", "autre", "", map[string]any{"cle": "continu", "valeur": "2"}); code != 400 {
		t.Fatalf("continu=2: %d", code)
	}
}

// A fresh report frees a connection only where it was full.
func TestQuotaRevenu(t *testing.T) {
	const m = 1000
	q := func(statut string, cinq, semaine, opus float64) *EtatQuota {
		return &EtatQuota{Statut: statut, Fenetres: []FenetreQuota{{"five_hour", &cinq, m + 1}, {"seven_day", &semaine, m + 1}, {"seven_day_opus", &opus, m + 1}}}
	}
	for i, c := range []struct {
		q       *EtatQuota
		fenetre string
		seuil   int
		veut    bool
	}{
		{nil, "five_hour", 0, false},
		{q("rejected", 0, 0, 0), "five_hour", 0, false},
		{q("allowed", 0.1, 0.1, 1), "seven_day", 0, true},
		{q("allowed", 0.1, 1, 0), "seven_day", 0, false},
		{q("allowed", 0.1, 0.1, 1), "seven_day_opus", 0, false},
		{q("allowed", 0.1, 0.1, 1), "", 0, false},
		{q("allowed", 0.1, 0.1, 0.2), "", 0, true},
		{q("allowed", 0.1, 0.8, 0), "seven_day", 80, false},
		{q("allowed", 0.1, 0.79, 0), "seven_day", 80, true},
		{q("allowed", 0.1, 0.1, 0.9), "modele", 80, false},
		{&EtatQuota{Statut: "allowed", Fenetres: []FenetreQuota{{"five_hour", nil, m + 1}}}, "seven_day_opus", 0, false},
		{&EtatQuota{Statut: "allowed", Fenetres: []FenetreQuota{{"five_hour", nil, m + 1}}}, "seven_day", 0, true},
	} {
		if got := quotaRevenu(c.q, c.fenetre, c.seuil, m); got != c.veut {
			t.Errorf("%d: %v, want %v", i, got, c.veut)
		}
	}
}

// Every subscription at its limit for days, the quota given back meanwhile: the pilot asks and goes on, and a key just
// asked is not asked again. Without a list, the wait after Claude's refusal ends the same way.
func TestQuotaRendu(t *testing.T) {
	p := essaiPiloteConnexion(t, "CLAUDE_CODE_OAUTH_TOKEN=jeton-un-0001\n")
	p.secondsPerMinute = 1
	ancien, demandes := sondeQuota, 0
	t.Cleanup(func() { sondeQuota = ancien })
	sondeQuota = func(id string) (string, int) { // as athanor quota probe does
		demandes++
		ecrireFichier(t, fichierSondeQuota(p.kit, id), `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"seven_day":{"utilization":0.02,"resetsAt":4102444800}}}}`, 0o644)
		marquerConnexion(p.kit, id, 0, 0, "", "")
		return "", 0
	}
	// no list
	debut := time.Now()
	id := p.connexionSondee()
	go func() { // the interval gone by, as after 15 minutes
		time.Sleep(200 * time.Millisecond)
		ecrireFichier(t, fichierSondeQuota(p.kit, id), `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"seven_day":{"utilization":0.02,"resetsAt":4102444800}}}}`, 0o644)
	}()
	if p.attendreReinit(21600, "seven_day"); time.Since(debut) > 30*time.Second {
		t.Fatal("waited for the announced date")
	}
	// a list, its only subscription marked for days
	ecrireFichier(t, fichierConnexions(p.kit), `{"liste":[{"id":"un","type":"subscription","secret":"jeton-un-0001","actif":true}]}`, 0o600)
	ecrireFichier(t, filepath.Join(p.kit, "logs", "quota-arret.json"), `{"seven_day":{"seuil":90,"action":"bascule"}}`, 0o644)
	marquerConnexion(p.kit, "un", time.Now().Unix()+4*86400, 0, "seven_day", "refused")
	p.relireConnexion()
	debut = time.Now()
	if !p.attendreConnexionLibre() || time.Since(debut) > 30*time.Second || demandes != 1 {
		t.Fatalf("not back: %v, asked %d times", time.Since(debut), demandes)
	}
	marquerConnexion(p.kit, "un", time.Now().Unix()+4*86400, 0, "seven_day", "refused")
	if p.sonderPleines(false); demandes != 1 {
		t.Fatal("asked again within the interval")
	}
}
