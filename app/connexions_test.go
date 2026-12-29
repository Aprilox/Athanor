package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Settings › AI › AI connections: .env's connection taken into the list (its unused key kept, off), the order, the
// project's choice, the switch at a limit, .env's own connection changed elsewhere, and never a secret in an answer.
func TestConnexionsListeEtBascule(t *testing.T) {
	kit := t.TempDir()
	env := filepath.Join(kit, ".env")
	ecrireFichier(t, env, "CLAUDE_AUTH=subscription\nCLAUDE_CODE_OAUTH_TOKEN=jeton-abonnement-1\nANTHROPIC_API_KEY=sk-cle-api-0001\nMODEL=sonnet\n", 0o600)
	s := nouveauServeur(Config{Kit: kit})
	poster := func(corps map[string]any) map[string]any {
		t.Helper()
		b, _ := json.Marshal(corps)
		w := httptest.NewRecorder()
		s.apiConnexionsModifier(w, httptest.NewRequest("POST", "/api/connexions", strings.NewReader(string(b))))
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "jeton-abonnement") || strings.Contains(w.Body.String(), "sk-cle-api") {
			t.Fatalf("%v: %d %s", corps, w.Code, w.Body.String())
		}
		var r map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &r)
		return r
	}
	choisir := func(permises []string, bascule bool, actuel string) ChoixConnexion {
		return choisirConnexion(LireEnv(env), kit, nil, permises, "", bascule, actuel)
	}
	if c := choisir(nil, true, ""); c.Connexion.ID != "" || c.Connexion.api() || c.Connexion.secretChoisi() != "jeton-abonnement-1" {
		t.Fatalf("no list: .env's connection as before, %+v", c)
	}

	poster(map[string]any{"action": "ajouter", "nom": "Max 2", "type": "subscription", "secret": "jeton-abonnement-2"})
	l := lireListeConnexions(kit)
	if len(l) != 3 || l[0].Secret != "jeton-abonnement-1" || !l[0].Actif || l[1].Secret != "sk-cle-api-0001" || l[1].Actif || l[2].Nom != "Max 2" || l[2].Actif {
		t.Fatalf(".env's connection first, its unused key off, the new one last, for the projects that tick it: %+v", l)
	}
	poster(map[string]any{"action": "modifier", "id": l[2].ID, "actif": true})
	if st, err := os.Stat(fichierConnexions(kit)); err != nil || (st.Mode().Perm()&0o077 != 0 && !estWindows) {
		t.Fatalf("the list's file: %v %v", st, err)
	}

	// no rule switches: the first one, whatever its limit
	marquerConnexion(kit, l[0].ID, time.Now().Unix()+3600, 0, "", "test")
	if c := choisir(nil, false, ""); c.Connexion.Jeton != "jeton-abonnement-1" || c.ALimite {
		t.Fatalf("without switching: %+v", c)
	}
	// the rules switch: the first at its limit, the next one on (the API key is off)
	if c := choisir(nil, true, l[0].ID); c.Connexion.Jeton != "jeton-abonnement-2" || c.Connexion.ID != l[2].ID || c.ALimite {
		t.Fatalf("switch: %+v", c)
	}
	// every one at its limit: the current one kept, the earliest reset
	tot := time.Now().Unix() + 600
	marquerConnexion(kit, l[2].ID, tot, 0, "", "test")
	if c := choisir(nil, true, l[2].ID); !c.ALimite || c.Connexion.ID != l[2].ID || c.Reprise != tot {
		t.Fatalf("all at their limit: %+v", c)
	}
	// the project's own choice; ids gone are none
	marquerConnexion(kit, l[0].ID, 0, 0, "", "")
	marquerConnexion(kit, l[2].ID, 0, 0, "", "")
	if c := choisir([]string{l[2].ID}, true, ""); c.Connexion.ID != l[2].ID {
		t.Fatalf("the project's choice: %+v", c)
	}
	if c := choisir([]string{"partie"}, true, ""); c.Connexion.presente() {
		t.Fatalf("a choice gone: %+v", c)
	}

	// the order: the new one moved up twice, first, so copied into .env
	poster(map[string]any{"action": "monter", "id": l[2].ID})
	poster(map[string]any{"action": "monter", "id": l[2].ID})
	if e := connexionDesLignes(LireEnv(env), nil); e.Jeton != "jeton-abonnement-2" || e.Cle != "" || e.api() {
		t.Fatalf(".env after the order changed: %+v", e)
	}
	if b, _ := os.ReadFile(env); !strings.Contains(string(b), "MODEL=sonnet") {
		t.Fatalf("the other settings of .env kept: %s", b)
	}

	// .env's connection changed elsewhere (configurer, the terminal): shown first, never lost
	if err := EcrireEnv(env, map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "jeton-terminal-3"}); err != nil {
		t.Fatal(err)
	}
	v := s.vueConnexions(false)
	if len(v) != 4 || !v[0].Fichier || !v[0].Utilisee || v[0].Apercu != "…al-3" {
		t.Fatalf("the list with .env's own: %+v", v)
	}
	// Show secrets (Settings › AI): never in a GET; POST /api/secrets, with Athanor's password once there is one
	w := httptest.NewRecorder()
	s.apiConnexions(w, httptest.NewRequest("GET", "/api/connexions?secrets=1", nil))
	if strings.Contains(w.Body.String(), "jeton-terminal-3") {
		t.Fatalf("a secret in GET /api/connexions: %s", w.Body.String())
	}
	secrets := func(corps string) (int, map[string]map[string]string) {
		w := httptest.NewRecorder()
		s.apiSecrets(w, httptest.NewRequest("POST", "/api/secrets", strings.NewReader(corps)))
		var r map[string]map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &r)
		return w.Code, r
	}
	if code, r := secrets(`{}`); code != http.StatusOK || r["connexions"][v[0].ID] != "jeton-terminal-3" || r["env"]["CLAUDE_CODE_OAUTH_TOKEN"] != "jeton-terminal-3" || r["env"]["MODEL"] != "" {
		t.Fatalf("no password yet: %d %v", code, r)
	}
	avecMdpPreuve(s)
	if code, r := secrets(`{"mot_de_passe":"faux"}`); code != http.StatusUnauthorized || r["connexions"] != nil {
		t.Fatalf("wrong password: %d %v", code, r)
	}
	if code, r := secrets(`{"mot_de_passe":"` + mdpPreuveTest + `"}`); code != http.StatusOK || r["connexions"][v[0].ID] != "jeton-terminal-3" {
		t.Fatalf("Athanor's password: %d %v", code, r)
	}

	// every one off: no connection at all, as asked
	for _, x := range listeAEcrire(kit) {
		poster(map[string]any{"action": "modifier", "id": x.ID, "actif": false})
	}
	if c := choisir(nil, true, ""); c.Connexion.presente() {
		t.Fatalf("all off: %+v", c.Connexion)
	}
	// off in Settings is "not for every project": a project that ticks it uses it
	if c := choisir([]string{"partie", l[2].ID}, true, ""); c.Connexion.ID != l[2].ID || c.Connexion.Jeton != "jeton-abonnement-2" {
		t.Fatalf("ticked, off in Settings: %+v", c.Connexion)
	}
	if r := poster(map[string]any{"action": "supprimer", "id": l[0].ID}); len(r["liste"].([]any)) != 3 {
		t.Fatalf("removed: %v", r["liste"])
	}
}

// A connection's key changed in place (its limit forgotten, .env following), and each subscription's own quota for
// the Overview, from the logs of the cycles it ran (a parallel worker's log under its lead's cycle).
func TestConnexionsCleEtQuotas(t *testing.T) {
	kit := t.TempDir()
	ecrireFichier(t, filepath.Join(kit, ".env"), "MODEL=sonnet\n", 0o600)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"un","nom":"Max 1","type":"subscription","secret":"jeton-un-0001","actif":true},{"id":"deux","nom":"Max 2","type":"subscription","secret":"jeton-deux-0002","actif":true}]}`, 0o600)
	s := nouveauServeur(Config{Kit: kit})
	marquerConnexion(kit, "un", time.Now().Unix()+3600, 0, "", "test")
	w := httptest.NewRecorder()
	s.apiConnexionsModifier(w, httptest.NewRequest("POST", "/api/connexions", strings.NewReader(`{"action":"modifier","id":"un","secret":"jeton-renouvele-0003"}`)))
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "jeton-renouvele") || lireListeConnexions(kit)[0].Secret != "jeton-renouvele-0003" || lireEtatsConnexions(kit)["un"].Jusqua != 0 {
		t.Fatalf("new key: %d %s %+v", w.Code, w.Body.String(), lireEtatsConnexions(kit))
	}
	if e := connexionDesLignes(LireEnv(filepath.Join(kit, ".env")), nil); e.Jeton != "jeton-renouvele-0003" {
		t.Fatalf(".env after the new key: %+v", e)
	}

	d := t.TempDir()
	a, b := fauxProjet(t, d, "a", 2, 0), fauxProjet(t, d, "b", 2, 0)
	evt := func(u float64) string {
		return fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"five_hour":{"utilization":%g,"resetsAt":%d}}}}`+"\n", u, time.Now().Unix()+3600)
	}
	ecrire := func(p Projet, nom, contenu string, age time.Duration, id string) {
		f := filepath.Join(p.LogsDir(), nom)
		ecrireFichier(t, f, contenu, 0o644)
		_ = os.Chtimes(f, time.Now().Add(-age), time.Now().Add(-age))
		noterConnexionCycle(f, id)
	}
	ecrire(a, "cycle-20261125-100000-0001.jsonl", evt(0.10), 3*time.Hour, "un")
	ecrire(a, "cycle-20261125-120000-0002.jsonl", "", 2*time.Hour, "deux")
	ecrire(a, "cycle-20261125-120000-0002-M3.jsonl", evt(0.42), 2*time.Hour, "")
	ecrire(b, "cycle-20261125-130000-0001.jsonl", evt(0.77), time.Hour, "un")
	oublierQuotasConnexions() // not another test's cache
	q := quotasParConnexion(kit, []Projet{a, b})
	u := func(id string) float64 {
		if q[id] == nil || len(q[id].Fenetres) == 0 || q[id].Fenetres[0].Utilisation == nil {
			return -1
		}
		return *q[id].Fenetres[0].Utilisation
	}
	if u("un") != 0.77 || u("deux") != 0.42 {
		t.Fatalf("each connection's newest report: un %v, deux %v", u("un"), u("deux"))
	}
	// Settings › AI › Refresh: its report, newer than the cycles', in their place; an older one does not count
	ecrireFichier(t, fichierSondeQuota(kit, "deux"), evt(0.05), 0o644)
	ecrireFichier(t, fichierSondeQuota(kit, "un"), evt(0.01), 0o644)
	_ = os.Chtimes(fichierSondeQuota(kit, "un"), time.Now().Add(-5*time.Hour), time.Now().Add(-5*time.Hour))
	oublierQuotasConnexions()
	if q = quotasParConnexion(kit, []Projet{a, b}); u("deux") != 0.05 || u("un") != 0.77 {
		t.Fatalf("the Refresh's reports: un %v, deux %v", u("un"), u("deux"))
	}
}

// Settings › AI › Refresh: athanor quota sonde runs a tiny session on that subscription's token alone (never the
// first one's, never an API key) and keeps Claude Code's rate_limit_event, which then is that connection's quota.
func TestQuotaSonde(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script as the fake claude")
	}
	kit, maison := t.TempDir(), t.TempDir()
	bin := filepath.Join(maison, ".local", "bin")
	_ = os.MkdirAll(bin, 0o755)
	trace := filepath.Join(kit, "trace")
	ecrireFichier(t, filepath.Join(bin, "claude"), "#!/bin/sh\necho \"$CLAUDE_CODE_OAUTH_TOKEN|$ANTHROPIC_API_KEY|$*\" > "+trace+
		"\necho '{\"type\":\"system\",\"subtype\":\"init\"}'\necho '{\"type\":\"rate_limit_event\",\"rate_limit_info\":{\"status\":\"allowed\",\"unifiedWindows\":{\"five_hour\":{\"utilization\":0.33,\"resetsAt\":4102444800}}}}'\n", 0o755)
	t.Setenv("HOME", maison)
	ecrireFichier(t, filepath.Join(kit, ".env"), "CLAUDE_AUTH=subscription\nCLAUDE_CODE_OAUTH_TOKEN=jeton-un-0001\nANTHROPIC_API_KEY=sk-ant-cle-0003\n", 0o600)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"un","type":"subscription","secret":"jeton-un-0001","actif":true},{"id":"deux","type":"subscription","secret":"jeton-deux-0002","actif":false},{"id":"cle","type":"api","secret":"sk-ant-cle-0003","actif":true}]}`, 0o600)
	marquerConnexion(kit, "deux", 4102444800, 0, "five_hour", "refused") // full until its date: Claude gave it back since
	marquerConnexion(kit, "un", 4102444800, 0, "five_hour", "refused")
	if c := quotaSonde(kit, "deux"); c != 0 {
		t.Fatalf("code %d", c)
	}
	if m := lireEtatsConnexions(kit); m["deux"].Jusqua != 0 || m["un"].Jusqua == 0 {
		t.Fatalf("the mark of the one asked lifted, only that one: %+v", m)
	}
	marquerConnexion(kit, "deux", 4102444800, 30, "five_hour", "threshold")
	if c := quotaSonde(kit, "deux"); c != 0 || lireEtatsConnexions(kit)["deux"].Jusqua == 0 {
		t.Fatal("33 %, over its limit of 30 %: still marked")
	}
	if b, _ := os.ReadFile(trace); !strings.HasPrefix(string(b), "jeton-deux-0002||-p ") || !strings.Contains(string(b), "--model haiku") {
		t.Fatalf("the session: %q", b)
	}
	if q := quotaDuJournal(fichierSondeQuota(kit, "deux")); q == nil || *q.Fenetres[0].Utilisation != 0.33 {
		t.Fatalf("its quota: %+v", q)
	}
	if c := quotaSonde(kit, "cle"); c != 2 {
		t.Fatalf("an API key has no subscription quota: %d", c)
	}
}

// A connection's own limit, with no quota rule at all: an API key's own budget (its own runs only, counted from when
// it was given, and again from Count again from now) hands over to the next one; a subscription's own percent.
func TestConnexionsLimitesPropres(t *testing.T) {
	kit := t.TempDir()
	env := filepath.Join(kit, ".env")
	ecrireFichier(t, env, "MODEL=sonnet\n", 0o600)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"cle1","nom":"API 1","type":"api","secret":"sk-ant-api-0001","actif":true},{"id":"abo","nom":"Max","type":"subscription","secret":"jeton-abo-0002","actif":true}]}`, 0o600)
	s := nouveauServeur(Config{Kit: kit})
	poster := func(corps string) int {
		t.Helper()
		w := httptest.NewRecorder()
		s.apiConnexionsModifier(w, httptest.NewRequest("POST", "/api/connexions", strings.NewReader(corps)))
		return w.Code
	}
	choisir := func() connexionClaude { return choisirConnexion(LireEnv(env), kit, nil, nil, "", false, "").Connexion }
	if c := choisir(); c.ID != "cle1" || limitesPropres(kit) {
		t.Fatalf("no limit: the first one, %+v", c)
	}
	for _, mauvais := range []string{`{"action":"modifier","id":"cle1","budget":-1}`, `{"action":"modifier","id":"abo","seuil":101}`} {
		if code := poster(mauvais); code != http.StatusBadRequest {
			t.Errorf("%s: %d", mauvais, code)
		}
	}
	if code := poster(`{"action":"modifier","id":"cle1","budget":5}`); code != http.StatusOK || lireListeConnexions(kit)[0].BudgetDepuis == 0 || !limitesPropres(kit) {
		t.Fatalf("a budget for the key: %d %+v", code, lireListeConnexions(kit))
	}
	noterDepense(kit, modeConnexionAPI, "cle1", 3, "p", "cycle 1")
	noterDepense(kit, modeConnexionAPI, "autre", 9, "p", "cycle 2") // another key's: not this one's budget
	if c := choisir(); c.ID != "cle1" || c.BudgetPropre != 5 {
		t.Fatalf("3 $ of 5: still the key, %+v", c)
	}
	noterDepense(kit, modeConnexionAPI, "cle1", 2.5, "p", "cycle 3")
	if c := choisir(); c.ID != "abo" {
		t.Fatalf("its budget spent: the subscription takes over, %+v", c)
	}
	if v := s.vueConnexions(false); v[0].Depense != 5.5 || v[0].Budget != 5 {
		t.Fatalf("the page: %+v", v[0])
	}
	time.Sleep(time.Until(time.Unix(time.Now().Unix()+1, 0))) // the runs above in an earlier second than the new count
	if code := poster(`{"action":"zero","id":"cle1"}`); code != http.StatusOK || choisir().ID != "cle1" || s.vueConnexions(false)[0].Depense != 0 {
		t.Fatalf("counted again from now: the key first again (%d)", code)
	}
	if code := poster(`{"action":"modifier","id":"abo","seuil":60}`); code != http.StatusOK {
		t.Fatalf("a subscription's own percent: %d", code)
	}
	if c := choisirConnexion(LireEnv(env), kit, nil, []string{"abo"}, "", false, ""); c.Connexion.SeuilPropre != 60 {
		t.Fatalf("its percent reaches the pilot: %+v", c.Connexion)
	}
}

// scriptFauxClaudePlein: Claude Code refusing the subscription jeton-plein (its 5-hour quota full, back in an hour),
// building M1 with any other token.
const scriptFauxClaudePlein = `#!/usr/bin/env bash
set -u
case "${1:-}" in
  --help) echo "--strict-mcp-config --setting-sources --append-system-prompt-file --agents --plugin-dir"; exit 0 ;;
  --version) echo "claude 2.1.285"; exit 0 ;;
esac
ETAT="$PWD/.athanor"
echo "${CLAUDE_CODE_OAUTH_TOKEN:-none}" >> "$ETAT/cles_vues"
if [ "${CLAUDE_CODE_OAUTH_TOKEN:-}" = "jeton-plein" ]; then
  printf '{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":%d,"rateLimitType":"five_hour","utilization":1}}\n' $(( $(date +%s) + 3600 ))
  printf '{"type":"result","subtype":"error","is_error":true,"num_turns":1,"duration_ms":500,"duration_api_ms":100,"usage":{"input_tokens":10,"output_tokens":0},"result":"Claude usage limit reached."}\n'
  exit 1
fi
echo "built" > "$PWD/app.txt"
sed -i.bak 's/^- \[ \] M1 /- [x] M1 /' "$ETAT/PLAN.md" && rm -f "$ETAT/PLAN.md.bak"
printf '# Final Report\nSTATUS: DONE\n' > "$ETAT/FINAL_REPORT.md"
git add -A && git commit -qm "M1: built on the second subscription"
printf '{"type":"result","subtype":"success","is_error":false,"num_turns":2,"duration_ms":3000,"duration_api_ms":2000,"usage":{"input_tokens":2000,"output_tokens":200},"result":"Done"}\n'
exit 0
`

// The owner's case (3.2.0): a project stopped by its 70 % rule at 80 %; the 5-hour window started again since and
// another project already saw 2 %: this one's pilot judges on the account's newest report, not on its own last one.
// With a list of connections, only the other project's cycles noted on the same connection count.
func TestSeuilQuotaCompte(t *testing.T) {
	d := t.TempDir()
	kit := filepath.Join(d, "kit")
	ecrireFichier(t, filepath.Join(kit, "logs", "quota-arret.json"), `{"five_hour":{"seuil":70,"action":"apres"}}`, 0o644)
	a, b := fauxProjet(t, d, "a", 2, 0), fauxProjet(t, d, "b", 2, 0)
	evt := func(u float64) string {
		return fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"five_hour":{"utilization":%g,"resetsAt":%d}}}}`+"\n", u, time.Now().Unix()+3600)
	}
	ecrire := func(p Projet, nom, contenu string, age time.Duration) string {
		f := filepath.Join(p.LogsDir(), nom)
		ecrireFichier(t, f, contenu, 0o644)
		_ = os.Chtimes(f, time.Now().Add(-age), time.Now().Add(-age))
		return f
	}
	fa := ecrire(a, "cycle-20261125-100000-0001.jsonl", evt(0.80), 2*time.Hour)
	p := &pilote{kit: kit, projet: a.Dossier, etat: a.Atelier()}
	if s := p.seuilQuota(); !strings.HasPrefix(s, "apres\t") {
		t.Fatalf("its own report alone, 80 %% past 70 %%: %q", s)
	}
	fb := ecrire(b, "cycle-20261125-130000-0001.jsonl", evt(0.02), time.Minute)
	ecrireFichier(t, filepath.Join(kit, "logs", "projects.txt"), a.Dossier+"\n"+b.Dossier+"\n", 0o644)
	if s := p.seuilQuota(); s != "" {
		t.Fatalf("the account at 2 %% now (another project's report): still blocked, %q", s)
	}
	p.connexion = connexionClaude{ID: "un", Mode: modeConnexionAbonnement, Jeton: "x"}
	noterConnexionCycle(fa, "un")
	noterConnexionCycle(fb, "deux")
	if s := p.seuilQuota(); !strings.HasPrefix(s, "apres\t") {
		t.Fatalf("another connection's 2 %% is not this account's: %q", s)
	}
	noterConnexionCycle(fb, "un")
	if s := p.seuilQuota(); s != "" {
		t.Fatalf("the same connection's 2 %%: %q", s)
	}
	// the owner's case (3.2.9): its own last cycle ran on "un" at 80 %, then "deux" moved first and the pilot started
	// again (no switch time): "un"'s 80 %% is not "deux"'s, nothing switches it back
	p.connexion = connexionClaude{ID: "deux", Mode: modeConnexionAbonnement, Jeton: "y"}
	noterConnexionCycle(fb, "trois")
	if s := p.seuilQuota(); s != "" {
		t.Fatalf("its own cycle on another key: %q", s)
	}
}

// TestBudgetReporte: .env's budget of every API key goes to the list's keys that have none, what is left of it, once;
// each key then counts its own runs alone.
func TestBudgetReporte(t *testing.T) {
	kit := t.TempDir()
	env := filepath.Join(kit, ".env")
	valeur := func(cle string) string {
		for _, l := range LireEnv(env) {
			if l.Cle == cle {
				return l.Valeur
			}
		}
		return ""
	}
	liste := func(l ...ConnexionClaude) {
		t.Helper()
		if err := ecrireJSONFichier(fichierConnexions(kit), map[string]any{"liste": l}, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cle := func(id string, budget float64) ConnexionClaude {
		return ConnexionClaude{ID: id, Type: modeConnexionAPI, Secret: "temoin-" + id, Actif: true, Budget: budget}
	}
	const debut = "CLAUDE_AUTH=api\nANTHROPIC_API_KEY=temoin-a\n"
	ecrireFichier(t, env, debut+"API_BUDGET_USD=100\nAPI_SPENT_USD=10\nAPI_BUDGET_SINCE=5\nAPI_STOP_USD=80\n", 0o600)
	noterDepense(kit, modeConnexionAPI, "a", 20, "p", "cycle 1")
	liste(cle("a", 0), cle("b", 7), cle("c", 0))
	reporterBudgetAPI(kit)
	l := lireListeConnexions(kit)
	if l[0].Budget != 35 || l[1].Budget != 7 || l[2].Budget != 35 || l[0].BudgetDepuis < time.Now().Unix()-60 {
		t.Fatalf("70 $ left for the two keys without a budget: %+v", l)
	}
	if valeur("API_BUDGET_USD")+valeur("API_SPENT_USD")+valeur("API_BUDGET_SINCE") != "" || valeur("API_STOP_USD") != "50" || valeur("ANTHROPIC_API_KEY") != "temoin-a" {
		t.Fatalf("left in .env: %+v", LireEnv(env))
	}
	reporterBudgetAPI(kit)
	if lireListeConnexions(kit)[0].Budget != 35 {
		t.Fatal("done twice")
	}
	// another key's runs are not this one's
	noterDepense(kit, modeConnexionAPI, "b", 40, "p", "cycle 2")
	c := choisirConnexion(LireEnv(env), kit, nil, nil, "", false, "").Connexion
	if e := etatDepense(kit, c); c.ID != "a" || e.Budget != 35 || e.Atteint || e.ID != "a" {
		t.Fatalf("%+v %+v", c, e)
	}
	// spent already: it stays spent
	ecrireFichier(t, env, debut+"API_BUDGET_USD=15\nAPI_BUDGET_SINCE=5\n", 0o600)
	liste(cle("a", 0))
	reporterBudgetAPI(kit)
	if c := connexionCourante(kit, ""); !budgetPropreAtteint(kit, c) {
		t.Fatalf("a spent budget starts again: %+v", c)
	}
	// no API key in the list, or a key that is only in .env: the limit is not lost, nor is the key
	ecrireFichier(t, env, "CLAUDE_AUTH=subscription\nCLAUDE_CODE_OAUTH_TOKEN=temoin-abo\nAPI_BUDGET_USD=15\n", 0o600)
	liste(ConnexionClaude{ID: "abo", Type: modeConnexionAbonnement, Secret: "temoin-abo", Actif: true})
	reporterBudgetAPI(kit)
	if valeur("API_BUDGET_USD") != "15" {
		t.Fatal("the limit is lost before there is a key to take it")
	}
	ecrireFichier(t, env, debut+"API_BUDGET_USD=1000\n", 0o600)
	if c := connexionCourante(kit, ""); c.Liste || c.Cle != "temoin-a" || etatDepense(kit, c).Budget != 1000 {
		t.Fatalf("the terminal's key keeps its budget: %+v", c)
	}
	reporterBudgetAPI(kit)
	if l := lireListeConnexions(kit); len(l) != 2 || l[0].Secret != "temoin-a" || l[0].Budget < 900 || valeur("ANTHROPIC_API_KEY") != "temoin-a" {
		t.Fatalf("%+v", l)
	}
}
