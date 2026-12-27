package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLireConnexionClaude(t *testing.T) {
	kit := t.TempDir()
	ecrireFichier(t, filepath.Join(kit, ".env"), "CLAUDE_AUTH=api\nCLAUDE_CODE_OAUTH_TOKEN=jeton-abonnement-1234567890\nANTHROPIC_API_KEY=sk-ant-api-cle\nAPI_BUDGET_USD=100,50 $\nAPI_BUDGET_SINCE=1700000000\n", 0o600)
	c := lireConnexionClaude(kit, nil)
	if !c.api() || c.Cle != "sk-ant-api-cle" || c.Budget != 100.5 || c.Depuis != 1700000000 || !c.presente() {
		t.Fatalf("%+v", c)
	}
	// only the chosen connection reaches Claude Code
	env := c.environnement([]string{"PATH=/bin", "CLAUDE_CODE_OAUTH_TOKEN=x", "anthropic_api_key=y", "AUTRE=1"})
	if strings.Join(env, " ") != "PATH=/bin AUTRE=1 ANTHROPIC_API_KEY=sk-ant-api-cle" {
		t.Fatalf("api: %v", env)
	}
	ecrireFichier(t, filepath.Join(kit, ".env"), "CLAUDE_AUTH=subscription\nCLAUDE_CODE_OAUTH_TOKEN=jeton-abonnement-1234567890\nANTHROPIC_API_KEY=sk-ant-api-cle\n", 0o600)
	c2 := lireConnexionClaude(kit, nil)
	if env := c2.environnement([]string{"ANTHROPIC_API_KEY=z", "A=1"}); strings.Join(env, " ") != "A=1 CLAUDE_CODE_OAUTH_TOKEN=jeton-abonnement-1234567890" {
		t.Fatalf("subscription: %v", env)
	}
	if c2.empreinte() == c.empreinte() {
		t.Fatal("the mode is part of the connection")
	}
	// nothing in .env: the environment the process got; the default mode is the subscription
	ecrireFichier(t, filepath.Join(kit, ".env"), "MODEL=\n", 0o600)
	c3 := lireConnexionClaude(kit, map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "du-processus"})
	if c3.api() || c3.Jeton != "du-processus" || c3.Budget != 0 {
		t.Fatalf("%+v", c3)
	}
	for s, v := range map[string]float64{"": 0, "abc": 0, "-5": 0, "$20": 20, "12.5 USD": 12.5} {
		if lireMontant(s) != v {
			t.Errorf("%q: %v", s, lireMontant(s))
		}
	}
}

func TestDepenseAPI(t *testing.T) {
	kit := t.TempDir()
	noterDepense(kit, modeConnexionAbonnement, "", 3, "p", "cycle 1") // the subscription's: not the API's spend
	noterDepense(kit, modeConnexionAPI, "", 1.25, "p\tx", "cycle 2")
	noterDepense(kit, modeConnexionAPI, "", 0, "p", "nothing")
	ancien := time.Now().Add(-time.Hour).Unix()
	b, _ := os.ReadFile(fichierDepenses(kit))
	b = append(b, []byte(strconv.FormatInt(ancien, 10)+"\tapi\t50\tp\tbefore the count\n")...)
	_ = os.WriteFile(fichierDepenses(kit), b, 0o644)
	if d, n := depenseAPI(kit, ancien+1); d != 1.25 || n != 1 {
		t.Fatalf("%v %d", d, n)
	}
	if d, n := depenseAPI(kit, 0); d != 51.25 || n != 2 {
		t.Fatalf("all: %v %d", d, n)
	}
	ecrireFichier(t, filepath.Join(kit, ".env"), "CLAUDE_AUTH=api\nANTHROPIC_API_KEY=sk-ant-x\nAPI_BUDGET_USD=1\nAPI_BUDGET_SINCE="+strconv.FormatInt(ancien+1, 10)+"\n", 0o600)
	e := etatDepense(kit, connexionCourante(kit, ""))
	if e == nil || e.Depense != 1.25 || e.Budget != 1 || !e.Atteint || !e.Cle {
		t.Fatalf("%+v", e)
	}
	ecrireFichier(t, filepath.Join(kit, ".env"), "CLAUDE_AUTH=subscription\n", 0o600)
	if etatDepense(kit, connexionCourante(kit, "")) != nil {
		t.Fatal("subscription: the quota, not the spend")
	}
}

// Saving Settings: a new API key or a first budget start the count again; a budget raised keeps it.
func TestReglagesConnexionEnregistres(t *testing.T) {
	kit := t.TempDir()
	ecrireFichier(t, filepath.Join(kit, ".env"), "CLAUDE_AUTH=api\nANTHROPIC_API_KEY=sk-ant-a\n", 0o600)
	v := map[string]string{"API_BUDGET_USD": "100"}
	reglagesConnexionEnregistres(kit, v)
	if v["API_BUDGET_SINCE"] == "" {
		t.Fatal("a first budget: counted from now")
	}
	ecrireFichier(t, filepath.Join(kit, ".env"), "CLAUDE_AUTH=api\nANTHROPIC_API_KEY=sk-ant-a\nAPI_BUDGET_USD=100\nAPI_BUDGET_SINCE=5\n", 0o600)
	v = map[string]string{"API_BUDGET_USD": "150", "ANTHROPIC_API_KEY": "sk-ant-a"}
	reglagesConnexionEnregistres(kit, v)
	if _, ok := v["API_BUDGET_SINCE"]; ok {
		t.Fatal("a budget raised, the same key: the count goes on")
	}
	v = map[string]string{"ANTHROPIC_API_KEY": "sk-ant-b"}
	reglagesConnexionEnregistres(kit, v)
	if v["API_BUDGET_SINCE"] == "" {
		t.Fatal("a new key: counted from now")
	}
}

// essaiPiloteConnexion: a pilot of nothing, enough for its waits and its connection.
func essaiPiloteConnexion(t *testing.T, env string) *pilote {
	t.Helper()
	d := t.TempDir()
	kit := filepath.Join(d, "kit")
	ecrireFichier(t, filepath.Join(kit, ".env"), env, 0o600)
	p := &pilote{kit: kit, projet: filepath.Join(d, "projet"), etat: filepath.Join(d, "projet", ".athanor"), prive: filepath.Join(d, "prive"), secondsPerMinute: 60}
	_ = os.MkdirAll(p.etat, 0o755)
	_ = os.MkdirAll(p.prive, 0o755)
	p.connexion = lireConnexionClaude(kit, nil)
	ancien := pasConnexion
	pasConnexion = 20 * time.Millisecond
	t.Cleanup(func() { pasConnexion = ancien })
	return p
}

// A wait is cut short by a new connection saved in Settings; what waited on the old account is let go.
func TestDormirNouvelleConnexion(t *testing.T) {
	p := essaiPiloteConnexion(t, "CLAUDE_CODE_OAUTH_TOKEN=ancien-jeton-0123456789\n")
	ecrireFichier(t, filepath.Join(p.prive, "secours_jusqua"), "9999999999\n", 0o644)
	go func() {
		time.Sleep(150 * time.Millisecond)
		_ = EcrireEnv(filepath.Join(p.kit, ".env"), map[string]string{"CLAUDE_AUTH": "api", "ANTHROPIC_API_KEY": "sk-ant-nouvelle"}) // as Settings does
	}()
	debut := time.Now()
	if !p.dormir(3600) || time.Since(debut) > 30*time.Second {
		t.Fatalf("not woken: %v", time.Since(debut))
	}
	if c := p.connexionActuelle(); !c.api() || c.Cle != "sk-ant-nouvelle" || existeP(filepath.Join(p.prive, "secours_jusqua")) {
		t.Fatalf("%+v", c)
	}
	if env := strings.Join(p.envClaude(), "\n"); !strings.Contains(env, "ANTHROPIC_API_KEY=sk-ant-nouvelle") || strings.Contains(env, "CLAUDE_CODE_OAUTH_TOKEN=") {
		t.Fatal("the next run of Claude: the new key only")
	}
	if p.dormir(0) || p.relireConnexion() {
		t.Fatal("nothing changed since")
	}
	// a .env caught empty (another program writing it at that instant): the connection as it was
	_ = os.WriteFile(filepath.Join(p.kit, ".env"), nil, 0o600)
	if p.relireConnexion() || p.connexionActuelle().Cle != "sk-ant-nouvelle" {
		t.Fatal("an empty .env taken for a new connection")
	}
}

// The budget spent: the pilot waits until it is raised (or counted again, or another key).
func TestAttendreBudget(t *testing.T) {
	p := essaiPiloteConnexion(t, "CLAUDE_AUTH=api\nANTHROPIC_API_KEY=sk-ant-a\nAPI_BUDGET_USD=1\n")
	if p.attendreBudget() {
		t.Fatal("nothing spent yet")
	}
	noterDepense(p.kit, modeConnexionAPI, "", 1.5, "projet", "cycle 1")
	go func() {
		time.Sleep(150 * time.Millisecond)
		_ = EcrireEnv(filepath.Join(p.kit, ".env"), map[string]string{"API_BUDGET_USD": "5"})
	}()
	p.secondsPerMinute = 1 // dormir(60): one second at a time
	debut := time.Now()
	if !p.attendreBudget() || time.Since(debut) > 30*time.Second || p.etatPhase != "" {
		t.Fatalf("%v %q", time.Since(debut), p.etatPhase)
	}
	b, _ := os.ReadFile(filepath.Join(p.etat, "pilot.log"))
	if !strings.Contains(string(b), "API budget reached: 1.50 $ spent of 1.00 $") || !strings.Contains(string(b), "room again") {
		t.Fatalf("%s", b)
	}
}

// the fake Claude Code of the bench's api_credit: the API key it is given, each call; the old key has no
// credit left (and "the user" saves a new one in Settings meanwhile), the new one builds M1
const scriptFauxClaudeCredit = `#!/usr/bin/env bash
set -u
case "${1:-}" in
  --help) echo "--strict-mcp-config --setting-sources --append-system-prompt-file --agents --plugin-dir"; exit 0 ;;
  --version) echo "claude 2.1.285"; exit 0 ;;
esac
ETAT="$PWD/.athanor"
echo "${ANTHROPIC_API_KEY:-none}|${CLAUDE_CODE_OAUTH_TOKEN:-none}" >> "$ETAT/cles_vues"
if [ "${ANTHROPIC_API_KEY:-}" = "sk-ant-sans-credit" ]; then
  printf 'ANTHROPIC_API_KEY=sk-ant-nouvelle-cle\n' >> "$KIT/.env"
  printf '{"type":"result","subtype":"error","is_error":true,"num_turns":1,"duration_ms":500,"duration_api_ms":100,"usage":{"input_tokens":10,"output_tokens":0},"result":"Credit balance is too low"}\n'
  exit 1
fi
echo "built" > "$PWD/app.txt"
sed -i.bak 's/^- \[ \] M1 /- [x] M1 /' "$ETAT/PLAN.md" && rm -f "$ETAT/PLAN.md.bak"
printf '# Final Report\nSTATUS: DONE\n' > "$ETAT/FINAL_REPORT.md"
git add -A && git commit -qm "M1: built with the new key"
printf '{"type":"result","subtype":"success","is_error":false,"num_turns":2,"duration_ms":3000,"duration_api_ms":2000,"total_cost_usd":0.03,"usage":{"input_tokens":2000,"output_tokens":200},"result":"Done"}\n'
exit 0
`

// The short runs of Claude (health, Fix with Claude, Improve) read their answer from the JSON output and
// count what they cost; a plain answer (an older Claude Code) still reads.
func TestReponseJSONClaude(t *testing.T) {
	brut := "warning: something\n" + `{"type":"result","subtype":"success","is_error":false,"duration_api_ms":2083,"total_cost_usd":0.00268378,"result":"TOKEN_OK","session_id":"x"}` + "\n"
	if texte, cout, erreur := reponseJSONClaude(brut); texte != "TOKEN_OK" || cout != 0.00268378 || erreur {
		t.Fatalf("%q %v %v", texte, cout, erreur)
	}
	if texte, _, erreur := reponseJSONClaude(`{"type":"result","is_error":true,"result":"Credit balance is too low","total_cost_usd":0}`); texte != "Credit balance is too low" || !erreur {
		t.Fatalf("%q", texte)
	}
	if texte, cout, _ := reponseJSONClaude("TOKEN_OK\n"); texte != "TOKEN_OK\n" || cout != 0 {
		t.Fatalf("plain: %q", texte)
	}
	kit := t.TempDir()
	ecrireFichier(t, filepath.Join(kit, ".env"), "CLAUDE_AUTH=api\nANTHROPIC_API_KEY=sk-ant-x\n", 0o600)
	ancien := kitConnexion
	kitConnexion = kit
	t.Cleanup(func() { kitConnexion = ancien })
	noterDepenseCourte(brut, "health check")
	if d, n := depenseAPI(kit, 0); n != 1 || d != 0 { // 0.0027 $ rounds to 0.00 $, but it is counted
		t.Fatalf("%v %d", d, n)
	}
	b, _ := os.ReadFile(fichierDepenses(kit))
	if !strings.Contains(string(b), "\tapi\t0.0027\t\thealth check\n") {
		t.Fatalf("%q", b)
	}
	// 4.0.0: on another AI, its service's prices, never Claude's (Ollama: free, so nothing counted)
	c, err := os.ReadFile(filepath.Join("..", "apis", "ollama.json"))
	if err != nil {
		t.Fatal(err)
	}
	ecrireFichier(t, filepath.Join(kit, "apis", "ollama.json"), string(c), 0o644)
	if err := ecrireConnexions(kit, []ConnexionClaude{{ID: "o1", Type: modeConnexionIA, Fiche: "ollama", Secret: "ollama", Actif: true}}); err != nil {
		t.Fatal(err)
	}
	noterDepenseCourte(`{"type":"result","total_cost_usd":0.0973,"modelUsage":{"ornith:9b":{"inputTokens":24000,"outputTokens":40}}}`, "health check")
	if b2, _ := os.ReadFile(fichierDepenses(kit)); string(b2) != string(b) {
		t.Fatalf("Claude's price counted on Ollama: %q", b2)
	}
}

// What was spent already counts with the rest; the automatic stop and the budget compare the whole.
func TestDejaEtArretDepense(t *testing.T) {
	kit := t.TempDir()
	ecrireFichier(t, filepath.Join(kit, ".env"), "CLAUDE_AUTH=api\nANTHROPIC_API_KEY=sk-ant-x\nAPI_BUDGET_USD=100\nAPI_SPENT_USD=20\nAPI_STOP_USD=80\nAPI_BUDGET_SINCE=1\n", 0o600)
	noterDepense(kit, modeConnexionAPI, "", 59.5, "p", "cycle 1")
	e := etatDepense(kit, connexionCourante(kit, ""))
	if e.Depense != 79.5 || e.Deja != 20 || e.Arret != 80 || e.ArretAtteint || e.Atteint {
		t.Fatalf("%+v", e)
	}
	noterDepense(kit, modeConnexionAPI, "", 1, "p", "cycle 2")
	c := lireConnexionClaude(kit, nil)
	if a, d := arretDepenseAtteint(kit, c); !a || d != 80.5 {
		t.Fatalf("stop: %v %v", a, d)
	}
	if a, _ := budgetAtteint(kit, c); a {
		t.Fatal("80.50 $ of 100 $: the budget is not spent")
	}
	// "already spent" saved: the count starts from it, now
	v := map[string]string{"API_SPENT_USD": "25"}
	reglagesConnexionEnregistres(kit, v)
	if v["API_BUDGET_SINCE"] == "" {
		t.Fatal("a new amount spent already: counted from now")
	}
	v = map[string]string{"API_SPENT_USD": "20", "API_BUDGET_USD": "150"}
	reglagesConnexionEnregistres(kit, v)
	if _, ok := v["API_BUDGET_SINCE"]; ok {
		t.Fatal("the same amount, a budget raised: the count goes on")
	}
	if z := valeursCompterDepense(); z["API_SPENT_USD"] != "" || z["API_BUDGET_SINCE"] == "" {
		t.Fatalf("%v", z)
	}
}

// the bench's api_arret: one milestone per call, 0.03 $ each
const scriptFauxClaudeArret = `#!/usr/bin/env bash
set -u
case "${1:-}" in
  --help) echo "--strict-mcp-config --setting-sources --append-system-prompt-file --agents --plugin-dir"; exit 0 ;;
  --version) echo "claude 2.1.285"; exit 0 ;;
esac
ETAT="$PWD/.athanor"
n=$(grep -c '^- \[x\]' "$ETAT/PLAN.md")
awk 'BEGIN{d=0} !d && /^- \[ \] M/ {sub(/^- \[ \] /, "- [x] "); d=1} {print}' "$ETAT/PLAN.md" > "$ETAT/PLAN.tmp" && mv "$ETAT/PLAN.tmp" "$ETAT/PLAN.md"
echo "step $n" >> "$PWD/app.txt"
grep -q '^- \[ \]' "$ETAT/PLAN.md" || printf '# Final Report\nSTATUS: DONE\n' > "$ETAT/FINAL_REPORT.md"
git add -A && git commit -qm "M$((n+1)): done"
printf '{"type":"result","subtype":"success","is_error":false,"num_turns":2,"duration_ms":3000,"duration_api_ms":2000,"total_cost_usd":0.03,"usage":{"input_tokens":2000,"output_tokens":200},"result":"Done"}\n'
exit 0
`

// TestEcrireEnvStable: rewriting a .env keeps it as is (no empty line added at each language change).
func TestEcrireEnvStable(t *testing.T) {
	f := filepath.Join(t.TempDir(), ".env")
	avant := "# Language\nLANGUAGE=fr\r\n\nGITHUB_TOKEN=temoin\n"
	ecrireFichier(t, f, avant, 0o600)
	for i := 0; i < 3; i++ {
		if err := EcrireEnv(f, map[string]string{"LANGUAGE": "fr"}); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(f); string(b) != strings.ReplaceAll(avant, "\r", "") {
		t.Fatalf("rewritten .env: %q", b)
	}
}

// TestEnvPiloteSansSecretUtilisateur: a user's variable named like a secret never reaches the pilot's
// Claude (I1, A2); its harmless variables and the chosen Claude connection do.
func TestEnvPiloteSansSecretUtilisateur(t *testing.T) {
	p := essaiPiloteConnexion(t, "CLAUDE_CODE_OAUTH_TOKEN=jeton-hub-0123456789\n")
	temoin := "temoin-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	for _, k := range []string{"MY_SERVICE_TOKEN", "DB_PASSWORD", "stripe_secret", "OPENAI_API_KEY", "AWS_SHARED_CREDENTIALS", "SMTP_PASSWD"} {
		t.Setenv(k, temoin)
	}
	t.Setenv("ANTHROPIC_API_KEY", temoin) // the user's own key: replaced by the hub's connection
	t.Setenv("ATHANOR_ESSAI_ANODIN", "garde")
	env := strings.Join(p.envClaude(), "\n")
	if strings.Contains(env, temoin) {
		t.Fatal("a secret variable of the user reached the pilot")
	}
	if !strings.Contains(env, "ATHANOR_ESSAI_ANODIN=garde") || !strings.Contains(env, "CLAUDE_CODE_OAUTH_TOKEN=jeton-hub-0123456789") {
		t.Fatal("harmless variable or Claude's connection lost")
	}
}
