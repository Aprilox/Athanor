package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func ficheTest(format, url string) *FicheIA {
	f := &FicheIA{ID: "essai", Nom: "Essai", Format: format, URL: url,
		Modeles: map[string]string{"opus": "gros[1m]", "sonnet": "moyen"}, Liste: []string{"autre"},
		Env:  map[string]string{"API_TIMEOUT_MS": "5", "CLAUDE_CODE_AUTO_COMPACT_WINDOW": "1000"},
		Prix: map[string]PrixModele{"gros": {Entree: 1, Sortie: 2, Cache: 0.1}}}
	if e := f.verifier(); e != "" {
		panic(e)
	}
	return f
}

// An AI service's connection gives Claude Code its address, its key and its models, never Claude's own secrets,
// and the person's own settings win over the fiche's.
func TestEnvironnementIA(t *testing.T) {
	c := connexionClaude{Mode: modeConnexionIA, Cle: "cle-ia", Fiche: "essai", IA: ficheTest("anthropic", "https://ia.example/anthropic/")}
	env := c.environnement([]string{"PATH=/bin", "ANTHROPIC_API_KEY=vieille", "CLAUDE_CODE_OAUTH_TOKEN=jeton",
		"ANTHROPIC_BASE_URL=https://ailleurs", "ANTHROPIC_DEFAULT_OPUS_MODEL=x", "API_TIMEOUT_MS=9"})
	m := map[string][]string{}
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		m[k] = append(m[k], v)
	}
	attendu := map[string]string{"ANTHROPIC_BASE_URL": "https://ia.example/anthropic", "ANTHROPIC_AUTH_TOKEN": "cle-ia",
		"ANTHROPIC_DEFAULT_OPUS_MODEL": "gros[1m]", "ANTHROPIC_DEFAULT_SONNET_MODEL": "moyen", "ANTHROPIC_MODEL": "moyen",
		"API_TIMEOUT_MS": "9", "CLAUDE_CODE_AUTO_COMPACT_WINDOW": "1000", "PATH": "/bin"}
	for k, v := range attendu {
		if len(m[k]) != 1 || m[k][0] != v {
			t.Errorf("%s = %v, want %q", k, m[k], v)
		}
	}
	if m["ANTHROPIC_DEFAULT_HAIKU_MODEL"] == nil || m["ANTHROPIC_DEFAULT_HAIKU_MODEL"][0] == "" {
		t.Errorf("no haiku model: %v", env)
	}
	for _, k := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN"} {
		if m[k] != nil {
			t.Errorf("%s still given: %v", k, m[k])
		}
	}
	// a subscription is unchanged: no service variable
	s := connexionClaude{Mode: "subscription", Jeton: "jeton"}.environnement([]string{"PATH=/bin"})
	if !slices.Equal(s, []string{"PATH=/bin", "CLAUDE_CODE_OAUTH_TOKEN=jeton"}) {
		t.Errorf("subscription: %v", s)
	}
	// an unusable fiche: not present, so the next connection is taken
	if (connexionClaude{Mode: modeConnexionIA, Cle: "k", IA: &FicheIA{Probleme: "x"}}).presente() || !c.presente() {
		t.Error("presente")
	}
}

func TestModelesIA(t *testing.T) {
	kit := t.TempDir()
	_ = os.MkdirAll(filepath.Join(kit, "apis"), 0o755)
	_ = os.WriteFile(filepath.Join(kit, "apis", "essai.json"), []byte(`{"name":"Essai","format":"anthropic","url":"https://ia.example/anthropic","models":{"opus":"gros","sonnet":"moyen"},"model_list":["autre"]}`), 0o644)
	ia := connexionClaude{Mode: modeConnexionIA, Cle: "k", IA: ficheTest("anthropic", "https://ia.example")}
	claude := connexionClaude{Mode: "api", Cle: "k"}
	for _, x := range []struct {
		c       connexionClaude
		m, veut string
	}{
		{ia, "", ""}, {ia, "default", "default"}, {ia, "claude-opus-5-5", "opus"}, {ia, "claude-haiku-5-5", "haiku"},
		{ia, "fable", "opus"}, {ia, "sonnet", "sonnet"}, {ia, "moyen", "moyen"}, {ia, "autre", "autre"}, {ia, "tape-a-la-main", "tape-a-la-main"},
		{claude, "claude-sonnet-5-5", "claude-sonnet-5-5"}, {claude, "gros", "opus"}, {claude, "autre", "sonnet"}, {claude, "inconnu", "inconnu"},
	} {
		if g := modelePourConnexion(kit, x.c, x.m); g != x.veut {
			t.Errorf("%s on %s: %q, want %q", x.m, x.c.Mode, g, x.veut)
		}
	}
	// what the page shows: the service's model that works, never Claude's name of the setting
	for _, x := range []struct {
		c       connexionClaude
		m, veut string
	}{
		{ia, "claude-opus-5-6", "gros"}, {ia, "", "moyen"}, {ia, "default", "moyen"}, {ia, "autre", "autre"}, {ia, "tape-a-la-main", "tape-a-la-main"},
		{claude, "claude-opus-5-6", "claude-opus-5-6"}, {claude, "", ""},
	} {
		if g := x.c.modeleReel(kit, x.m); g != x.veut {
			t.Errorf("%q shown on %s: %q, want %q", x.m, x.c.Mode, g, x.veut)
		}
	}
	a := agentsPourConnexion(kit, ia, `{"scout":{"description":"d","prompt":"p","model":"claude-haiku-5-5"}}`, "")
	if !strings.Contains(a, `"model":"haiku"`) {
		t.Errorf("agents: %s", a)
	}
}

func TestClasserErreurIA(t *testing.T) {
	kimi := &FicheIA{Erreurs: ErreursFiche{Vide: []string{"exceeded_current_quota_error"}}}
	for _, x := range []struct {
		f         *FicheIA
		txt, veut string
	}{
		{nil, `API Error: 401 {"error":{"message":"Authentication Fails"}}`, "refusee"},
		{nil, `API Error: 402 {"error":{"message":"Insufficient Balance"}}`, "vide"},
		{nil, `API Error: 429 {"error":{"message":"Rate Limit Reached"}}`, "attente"},
		{nil, `API Error: 529 overloaded_error`, "attente"},
		{kimi, `API Error: 429 {"error":{"type":"exceeded_current_quota_error"}}`, "vide"},
		{nil, `Build failed: 3 tests`, ""},
		{nil, "", ""},
	} {
		if g := classerErreurIA(x.f, x.txt); g != x.veut {
			t.Errorf("%q: %q, want %q", x.txt, g, x.veut)
		}
	}
	// a 401 printed by the project's own tests is not the service refusing the key
	if g := classerErreurIA(nil, texteErreurIA("", "GET /login 401 Unauthorized\nok")); g != "" {
		t.Errorf("project output classed %q", g)
	}
	if g := classerErreurIA(nil, texteErreurIA("", `{"type":"result","is_error":true,"result":"API Error: 401 invalid api key"}`)); g != "refusee" {
		t.Errorf("result line classed %q", g)
	}
	// the result's cost or tokens reading 402, a failed command of the project: not the service's words
	for _, l := range []string{`{"type":"result","is_error":true,"result":"Reached max turns","total_cost_usd":1.402,"usage":{"output_tokens":401}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","is_error":true,"content":"curl: 403 Permission denied, billing API Error"}]}}`} {
		if g := classerErreurIA(nil, texteErreurIA("", l)); g != "" {
			t.Errorf("%s classed %q", l, g)
		}
	}
}

func TestPannesIA(t *testing.T) {
	kit := t.TempDir()
	noterPanne(kit, "c1", "refused", "HTTP 401: bad key sk-secret123", "sk-secret123")
	p := lirePannes(kit)["c1"]
	if p.Raison != "refused" || strings.Contains(p.Message, "sk-secret123") {
		t.Fatalf("panne: %+v", p)
	}
	effacerPanne(kit, "c1")
	if len(lirePannes(kit)) != 0 {
		t.Fatal("not cleared")
	}
}

func TestCoutEtArgsIA(t *testing.T) {
	f := ficheTest("anthropic", "https://ia.example")
	var res map[string]any // as Claude Code's result line is read (numbers kept as json.Number)
	d := json.NewDecoder(strings.NewReader(`{"total_cost_usd":9,"modelUsage":{"gros[1m]":{"inputTokens":1000000,"outputTokens":1000000,"cacheReadInputTokens":1000000}}}`))
	d.UseNumber()
	if err := d.Decode(&res); err != nil {
		t.Fatal(err)
	}
	if c := coutIA(f, res); c < 3.09 || c > 3.11 {
		t.Errorf("cost %v, want 3.1", c)
	}
	if c := coutIA(&FicheIA{}, res); c != 9 {
		t.Errorf("no prices: %v, want Claude Code's 9", c)
	}
	// a model Claude Code does not know, priced by it as Claude Opus: not counted; one it knows (Claude on OpenRouter) is
	d = json.NewDecoder(strings.NewReader(`{"total_cost_usd":0.35,"modelUsage":{"qwen":{"costUSD":0.25,"costBasis":"unknown"},"anthropic/claude-sonnet":{"costUSD":0.1,"costBasis":"list"}}}`))
	d.UseNumber()
	if err := d.Decode(&res); err != nil {
		t.Fatal(err)
	}
	if c := coutIA(&FicheIA{}, res); c < 0.0999 || c > 0.1001 {
		t.Errorf("a model it knows and one it does not: %v, want 0.1", c)
	}
	inconnu := `{"type":"result","num_turns":3,"duration_ms":60000,"result":"ok","total_cost_usd":0.25,"modelUsage":{"qwen":{"costUSD":0.25,"costBasis":"unknown"}}}`
	if c, connu := coutClaudeConnu(map[string]any{"total_cost_usd": 0.25, "modelUsage": map[string]any{"qwen": map[string]any{"costUSD": 0.25, "costBasis": "unknown"}}}); c != 0 || connu {
		t.Errorf("only a model it does not know: %v %v", c, connu)
	}
	if e := Traduire(inconnu); len(e) != 1 || strings.Contains(e[0].Titre, "$") || !strings.HasPrefix(e[0].Titre, "End of cycle: 3 turns, 1 min — ") {
		t.Errorf("its end of cycle shows Claude Code's price: %+v", e)
	}
	if e := Traduire(`{"type":"result","num_turns":3,"duration_ms":60000,"result":"ok","total_cost_usd":0.5}`); len(e) != 1 || !strings.Contains(e[0].Titre, ", 0.50 $ — ") {
		t.Errorf("Claude's end of cycle: %+v", e)
	}
	c := connexionClaude{Mode: modeConnexionIA, Cle: "k", IA: f}
	a := argsIA(c, []string{"-p", "x", "--disallowedTools", "Bash", "--model", "opus"}, "")
	if !slices.Equal(a, []string{"-p", "x", "--disallowedTools", "Bash", "WebSearch", "--model", "opus", "--mcp-config", configRechercheWeb}) {
		t.Errorf("args: %q", a)
	}
	// the project's MCP file stays right after its option (native Windows turns that value into a Windows path)
	if a := argsIA(c, []string{"-p", "x", "--mcp-config", "p/mcp.json"}, ""); !slices.Equal(a[2:5], []string{"--mcp-config", "p/mcp.json", configRechercheWeb}) {
		t.Errorf("args with the project's MCP file: %q", a)
	}
	mcp := filepath.Join(t.TempDir(), "mcp.json")
	_ = os.WriteFile(mcp, []byte(`{"mcpServers":{"exa":{"type":"http","url":"https://mcp.exa.ai/mcp"}}}`), 0o644)
	if a := argsIA(c, []string{"-p", "x"}, mcp); slices.Contains(a, configRechercheWeb) || !slices.Contains(a, "WebSearch") {
		t.Errorf("own web MCP: %q", a)
	}
	f.RechercheWeb = true
	if a := argsIA(c, []string{"-p", "x"}, ""); len(a) != 2 {
		t.Errorf("service with its own web search: %q", a)
	}
	if a := argsIA(connexionClaude{Mode: "api"}, []string{"-p"}, ""); len(a) != 1 {
		t.Errorf("Claude: %q", a)
	}
}

// The translator: Claude Code's Messages request to an OpenAI service and back, plain, with a tool, streamed, refused.
func TestTraducteurIA(t *testing.T) {
	var recu map[string]any
	var chemin, auth string
	amont := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chemin, auth = r.URL.Path, r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		recu = nil
		_ = json.Unmarshal(b, &recu)
		switch {
		case auth == "Bearer mauvaise":
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"message":"Incorrect API key provided","type":"invalid_request_error"}}`))
		case recu["stream"] == true:
			w.Header().Set("Content-Type", "text/event-stream")
			for _, d := range []string{`{"id":"a","object":"chat.completion.chunk","model":"moyen","choices":[{"index":0,"delta":{"role":"assistant","content":"Bon"}}]}`,
				`{"id":"a","object":"chat.completion.chunk","model":"moyen","choices":[{"index":0,"delta":{"content":"jour"}}]}`,
				`{"id":"a","object":"chat.completion.chunk","model":"moyen","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":5000,"completion_tokens":2,"total_tokens":5002,"prompt_tokens_details":{"cached_tokens":4000}}}`} {
				_, _ = w.Write([]byte("data: " + d + "\n\n"))
			}
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
		case recu["tools"] != nil:
			_, _ = w.Write([]byte(`{"id":"b","object":"chat.completion","model":"moyen","choices":[{"index":0,"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"Read","arguments":"{\"file_path\":\"a.go\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`))
		default:
			_, _ = w.Write([]byte(`{"id":"c","object":"chat.completion","model":"moyen","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":1,"total_tokens":11}}`))
		}
	}))
	defer amont.Close()
	f := ficheTest("openai", amont.URL+"/v1")
	f.Caprices = "openai"
	base := (connexionClaude{Mode: modeConnexionIA, Cle: "bonne", IA: f}).variablesIA()["ANTHROPIC_BASE_URL"]
	if !strings.HasPrefix(base, "http://127.0.0.1:") {
		t.Fatalf("base %q", base)
	}
	envoyer := func(cle, corps string) (int, string) {
		req, _ := http.NewRequest("POST", base+"/v1/messages", bytes.NewReader([]byte(corps)))
		req.Header.Set("Authorization", "Bearer "+cle)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	code, rep := envoyer("bonne", `{"model":"moyen[1m]","max_tokens":100,"messages":[{"role":"user","content":"Dis OK"}]}`)
	if code != 200 || !strings.Contains(rep, `"text":"OK"`) || chemin != "/v1/chat/completions" || auth != "Bearer bonne" {
		t.Fatalf("plain: %d %s (%s, %s)", code, rep, chemin, auth)
	}
	if recu["model"] != "moyen" || recu["max_tokens"] != nil || recu["max_completion_tokens"] == nil {
		t.Errorf("sent upstream: %v", recu)
	}
	code, rep = envoyer("bonne", `{"model":"moyen","max_tokens":100,"tools":[{"name":"Read","description":"read","input_schema":{"type":"object","properties":{"file_path":{"type":"string"}}}}],"messages":[{"role":"user","content":"Lis a.go"}]}`)
	if code != 200 || !strings.Contains(rep, `"type":"tool_use"`) || !strings.Contains(rep, `"file_path":"a.go"`) || !strings.Contains(rep, `"stop_reason":"tool_use"`) {
		t.Fatalf("tool: %d %s", code, rep)
	}
	code, rep = envoyer("bonne", `{"model":"moyen","max_tokens":100,"stream":true,"messages":[{"role":"user","content":"Salut"}]}`)
	if code != 200 || !strings.Contains(rep, "message_start") || !strings.Contains(rep, "Bon") || !strings.Contains(rep, "jour") || !strings.Contains(rep, "message_stop") {
		t.Fatalf("stream: %d %s", code, rep)
	}
	// the real input reaches Claude Code at the end, the cache read apart; message_start has the request's estimate,
	// which the pilot's fresh session reads while the answer comes
	if !strings.Contains(rep, `"input_tokens":1000`) || !strings.Contains(rep, `"cache_read_input_tokens":4000`) {
		t.Fatalf("stream usage: %s", rep)
	}
	corps := `{"model":"moyen","max_tokens":100,"stream":true,"messages":[{"role":"user","content":"` + strings.Repeat("mot ", 2000) + `"}]}`
	if _, rep = envoyer("bonne", corps); !strings.Contains(rep, fmt.Sprintf(`"input_tokens":%d,`, estimerJetons([]byte(corps)))) || estimerJetons([]byte(corps)) < 2000 {
		t.Fatalf("message_start's estimate (%d): %s", estimerJetons([]byte(corps)), rep)
	}
	// an image counts as one, not as its base64's characters
	image := `{"messages":[{"role":"user","content":[{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + strings.Repeat("iVBORw0KGgo", 30000) + `"}}]}]}`
	if n := estimerJetons([]byte(image)); n < 1600 || n > 1700 {
		t.Errorf("an image's estimate: %d", n)
	}
	code, rep = envoyer("mauvaise", `{"model":"moyen","max_tokens":10,"messages":[{"role":"user","content":"x"}]}`)
	if code != 401 || !strings.Contains(rep, "authentication_error") || !strings.Contains(rep, "Incorrect API key provided") ||
		classerErreurIA(f, "API Error: 401 "+rep) != "refusee" {
		t.Fatalf("refused: %d %s", code, rep)
	}
	// another path, or no secret: nothing
	if resp, err := http.Post(strings.TrimSuffix(base, "/essai")+"x/essai/v1/messages", "application/json", nil); err == nil {
		if resp.StatusCode != 404 {
			t.Errorf("bad secret: %d", resp.StatusCode)
		}
		resp.Body.Close()
	}
}

// A self-hosted service (Ollama, LM Studio): http:// on this computer or the local network only, and one copy of its
// fiche per server, at the address and with the models chosen, its prices (free) and settings kept.
func TestServiceHeberge(t *testing.T) {
	for adr, ok := range map[string]bool{"http://localhost:11434": true, "http://192.168.1.20:11434": true, "http://pc-salon:11434": true,
		"http://100.101.2.3:11434": true, "http://nas.local:1234": true, "https://ollama.example.com": true,
		"http://ollama.example.com": false, "http://8.8.8.8:11434": false} {
		if _, e := urlFiche(adr, "anthropic"); (e == "") != ok {
			t.Errorf("%s: %q", adr, e)
		}
	}
	d := t.TempDir()
	for _, v := range []string{"LOCALAPPDATA", "LocalAppData", "HOME", "USERPROFILE", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(v, filepath.Join(d, "athanor"))
	}
	kit := filepath.Join(d, "kit")
	_ = os.MkdirAll(filepath.Join(kit, "apis"), 0o755)
	for _, n := range []string{"ollama.json", "deepseek.json"} {
		b, err := os.ReadFile(filepath.Join("..", "apis", n))
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(kit, "apis", n), b, 0o644)
	}
	s := nouveauServeur(Config{Kit: kit})
	envoyer := func(corps string) (int, map[string]any) {
		w := httptest.NewRecorder()
		s.apiFicheIA(w, httptest.NewRequest(http.MethodPost, "/api/ia/fiche", strings.NewReader(corps)))
		var r map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &r)
		return w.Code, r
	}
	code, r := envoyer(`{"nom":"Ollama (192.168.1.20)","format":"anthropic","url":"http://192.168.1.20:11434","modeles":{"sonnet":"ornith:9b"},"base":"ollama"}`)
	id, _ := r["fiche"].(string)
	f, ok := ficheIA(kit, id)
	if code != 200 || !ok || !f.utilisable() || !f.Locale || !f.Heberge || f.URL != "http://192.168.1.20:11434" || f.modele("opus") != "ornith:9b" || f.Note == "" {
		t.Fatalf("self-hosted copy: %d %v %+v", code, r, f)
	}
	if p, ok := f.prix("ornith:9b"); !ok || p.Entree != 0 || p.Sortie != 0 {
		t.Errorf("its prices (free) lost: %+v %v", p, ok)
	}
	if o, _ := ficheIA(kit, "ollama"); o.URL != "http://localhost:11434" || o.Locale {
		t.Errorf("the kit's own fiche changed: %+v", o)
	}
	if code, _ := envoyer(`{"nom":"x","format":"anthropic","url":"https://api.deepseek.com/anthropic","modeles":{"sonnet":"m"},"base":"deepseek"}`); code != http.StatusBadRequest {
		t.Errorf("an online service's fiche copied: %d", code)
	}
	// two custom services of the same name (the page's default one): each its fiche, the first one's address kept;
	// the same address again: its fiche replaced
	var ids []string
	for _, u := range []string{"https://a.example/v1", "https://b.example/v1", "https://a.example/v1"} {
		_, r := envoyer(`{"nom":"Custom service","format":"openai","url":"` + u + `","modeles":{"sonnet":"m"}}`)
		id, _ := r["fiche"].(string)
		ids = append(ids, id)
	}
	a, _ := ficheIA(kit, ids[0])
	if b, _ := ficheIA(kit, ids[1]); ids[0] == "" || ids[1] == ids[0] || ids[2] != ids[0] || a.URL != "https://a.example/v1" || b.URL != "https://b.example/v1" {
		t.Errorf("same name, two addresses: %v %q %q", ids, a.URL, b.URL)
	}
}

// TestModelesParCle (4.0.0): each key chooses its models for the levels, over its fiche's (only those that differ are
// kept); a server of yours needs no key; Read the models works on a saved connection; Setup & health names the AI.
func TestModelesParCle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = w.Write([]byte(`{"data":[{"id":"srv-a"},{"id":"ornith:9b"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"OK"}]}`))
	}))
	defer srv.Close()
	d := t.TempDir()
	for _, v := range []string{"LOCALAPPDATA", "LocalAppData", "HOME", "USERPROFILE", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(v, filepath.Join(d, "athanor"))
	}
	kit := filepath.Join(d, "kit")
	_ = os.MkdirAll(filepath.Join(kit, "apis"), 0o755)
	for _, n := range []string{"ollama.json", "deepseek.json"} {
		b, err := os.ReadFile(filepath.Join("..", "apis", n))
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(kit, "apis", n), b, 0o644)
	}
	s := nouveauServeur(Config{Kit: kit})
	appel := func(h http.HandlerFunc, corps string) (int, map[string]any) {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(corps)))
		var r map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &r)
		return w.Code, r
	}
	liste := func() []ConnexionClaude { return lireListeConnexions(kit) }

	// DeepSeek with its main level changed; its fast one given as the fiche's is not kept
	if c, r := appel(s.apiConnexionsModifier, `{"action":"ajouter","type":"ia","fiche":"deepseek","secret":"sk-deepseek-1234","modeles":{"opus":"","sonnet":"deepseek-v4-pro","haiku":"deepseek-flash"}}`); c != 200 {
		t.Fatalf("add: %d %v", c, r)
	}
	l := liste()
	if len(l) != 1 || len(l[0].Modeles) != 1 || l[0].Modeles["sonnet"] != "deepseek-v4-pro" {
		t.Fatalf("its own models: %+v", l)
	}
	cx := connexionCourante(kit, "")
	env := cx.variablesIA()
	if env["ANTHROPIC_DEFAULT_SONNET_MODEL"] != "deepseek-v4-pro" || env["ANTHROPIC_DEFAULT_OPUS_MODEL"] != "deepseek-v4-pro[1m]" || env["ANTHROPIC_DEFAULT_HAIKU_MODEL"] != "deepseek-flash" {
		t.Errorf("the run's models: %v", env)
	}
	if f, _ := ficheIA(kit, "deepseek"); f.Modeles["sonnet"] != "deepseek-flash[1m]" {
		t.Errorf("the fiche itself changed: %v", f.Modeles)
	}
	id := l[0].ID
	for _, mauvais := range []string{`{"sonnet":"two words"}`, `{"fable":"x"}`, `{"sonnet":"$(rm -rf)"}`} {
		if c, _ := appel(s.apiConnexionsModifier, `{"action":"modifier","id":"`+id+`","modeles":`+mauvais+`}`); c != http.StatusBadRequest {
			t.Errorf("%s accepted: %d", mauvais, c)
		}
	}
	if c, _ := appel(s.apiConnexionsModifier, `{"action":"modifier","id":"`+id+`","modeles":{"sonnet":""}}`); c != 200 || liste()[0].Modeles != nil {
		t.Errorf("back to the fiche's: %d %+v", c, liste())
	}
	// each level's most context: the key's own over the fiche's window (786K for DeepSeek), the one equal to it not kept
	for _, mauvais := range []string{`{"sonnet":100}`, `{"fable":64000}`, `{"sonnet":-1}`, `{"sonnet":"64K"}`} {
		if c, _ := appel(s.apiConnexionsModifier, `{"action":"modifier","id":"`+id+`","contextes":`+mauvais+`}`); c != http.StatusBadRequest {
			t.Errorf("context %s accepted: %d", mauvais, c)
		}
	}
	if c, _ := appel(s.apiConnexionsModifier, `{"action":"modifier","id":"`+id+`","contextes":{"opus":0,"sonnet":128000,"haiku":786432}}`); c != 200 || len(liste()[0].Contextes) != 1 || liste()[0].Contextes["sonnet"] != 128000 {
		t.Errorf("its own contexts: %d %+v", c, liste())
	}
	cx = connexionCourante(kit, "")
	if env := cx.variablesIA(); env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] != "128000" {
		t.Errorf("the main model's context not given to Claude Code: %v", env["CLAUDE_CODE_AUTO_COMPACT_WINDOW"])
	}
	if cx.Chef = "opus"; cx.variablesIA()["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] != "786432" || seuilRelaisConnexion(200, cx) != 200 {
		t.Errorf("the most capable keeps the fiche's: %v, %d", cx.variablesIA()["CLAUDE_CODE_AUTO_COMPACT_WINDOW"], seuilRelaisConnexion(200, cx))
	}
	if cx.Chef = "deepseek-flash"; seuilRelaisConnexion(200, cx) != 96 { // the service's own name of the main model ([1m] apart)
		t.Errorf("200K on a 128K model: %d, want 96", seuilRelaisConnexion(200, cx))
	}
	if v := s.vueConnexions(false); len(v) != 1 || v[0].Contextes["sonnet"] != 128000 || v[0].Service.Contextes["haiku"] != 786432 {
		t.Errorf("the view: %+v %+v", v, v[0].Service)
	}
	if c, _ := appel(s.apiConnexionsModifier, `{"action":"modifier","id":"`+id+`","contextes":{"sonnet":0}}`); c != 200 || liste()[0].Contextes != nil {
		t.Errorf("back to the fiche's context: %d %+v", c, liste())
	}
	if c, _ := appel(s.apiConnexionsModifier, `{"action":"ajouter","type":"ia","fiche":"deepseek","secret":""}`); c != http.StatusBadRequest {
		t.Errorf("an online service with no key: %d", c)
	}

	// a server of yours: no key, its models read through its connection (the fiche's first)
	_, r := appel(s.apiFicheIA, `{"nom":"Ollama","format":"anthropic","url":"`+srv.URL+`","modeles":{"sonnet":"ornith:9b"},"base":"ollama"}`)
	fiche, _ := r["fiche"].(string)
	if c, r := appel(s.apiConnexionsModifier, `{"action":"ajouter","type":"ia","fiche":"`+fiche+`","secret":""}`); c != 200 {
		t.Fatalf("a server of yours with no key: %d %v", c, r)
	}
	l = liste()
	if l[1].Secret != fiche {
		t.Errorf("its stand-in key: %q", l[1].Secret)
	}
	for _, v := range s.vueConnexions(false) {
		if v.ID == l[1].ID && (!v.SansCle || v.Apercu != "" || v.Service == nil || v.Service.Modeles["sonnet"] != "ornith:9b") {
			t.Errorf("its view: %+v", v)
		}
	}
	if c, r := appel(s.apiModelesIA, `{"id":"`+l[1].ID+`"}`); c != 200 || fmt.Sprint(r["modeles"]) != "[ornith:9b srv-a]" {
		t.Errorf("read its models: %d %v", c, r)
	}
	if c, r := appel(s.apiTesterIA, `{"url":"`+srv.URL+`","format":"anthropic","modele":"ornith:9b"}`); c != 200 || r["ok"] != true {
		t.Errorf("a server of yours tested with no key: %d %v", c, r)
	}

	// Setup & health: the line of the connection in use (DeepSeek, first)
	w := httptest.NewRecorder()
	s.apiSante(w, httptest.NewRequest(http.MethodGet, "/api/sante", nil))
	if !strings.Contains(w.Body.String(), `"titre":"AI service key and model access"`) {
		t.Errorf("health line: %s", couper(w.Body.String(), 600))
	}
}

// Test on a key tries each model of its levels: a model's name typed wrong answers in red on its own and never marks
// the key; a key refused on every model is noted, as a cycle would.
func TestTesterModelesIA(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") == "cle-refusee" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
			return
		}
		var c struct{ Model string }
		_ = json.NewDecoder(r.Body).Decode(&c)
		if c.Model == "faux" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Model Not Exist"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"OK"}]}`))
	}))
	defer srv.Close()
	d := t.TempDir()
	for _, v := range []string{"LOCALAPPDATA", "LocalAppData", "HOME", "USERPROFILE", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(v, filepath.Join(d, "athanor"))
	}
	kit := filepath.Join(d, "kit")
	_ = os.MkdirAll(filepath.Join(kit, "apis"), 0o755)
	s := nouveauServeur(Config{Kit: kit})
	appel := func(h http.HandlerFunc, corps string) (int, ResultatTestIA, map[string]any) {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(corps)))
		var r ResultatTestIA
		var brut map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &r)
		_ = json.Unmarshal(w.Body.Bytes(), &brut)
		return w.Code, r, brut
	}
	// not saved yet: one request per model, the levels that share one together
	c, r, _ := appel(s.apiTesterIA, `{"url":"`+srv.URL+`","format":"anthropic","secret":"k","modeles":{"opus":"bon","sonnet":"faux","haiku":"bon"}}`)
	if c != 200 || r.OK || len(r.Essais) != 2 || fmt.Sprint(r.Essais[0].Niveaux) != "[opus haiku]" || !r.Essais[0].OK ||
		r.Essais[1].OK || r.Essais[1].Modele != "faux" || !strings.Contains(r.Essais[1].Message, "Model Not Exist") || r.Raison != "error" {
		t.Fatalf("the models typed: %d %+v", c, r)
	}
	if c, r, _ := appel(s.apiTesterIA, `{"url":"`+srv.URL+`","format":"anthropic","secret":"k","modeles":{"sonnet":"two words"}}`); c != http.StatusBadRequest {
		t.Errorf("a model's name that is none: %d %+v", c, r)
	}
	// saved: a model typed wrong in its Models is not the key's trouble; a key refused everywhere is
	_, _, b := appel(s.apiFicheIA, `{"nom":"Essai","format":"anthropic","url":"`+srv.URL+`","modeles":{"sonnet":"bon"}}`)
	fiche, _ := b["fiche"].(string)
	for _, cle := range []string{"cle-bonne", "cle-refusee"} {
		if c, _, b := appel(s.apiConnexionsModifier, `{"action":"ajouter","type":"ia","fiche":"`+fiche+`","secret":"`+cle+`","contextes":{"opus":0,"sonnet":1000000}}`); c != 200 {
			t.Fatalf("add: %d %v", c, b)
		}
	}
	l := lireListeConnexions(kit)
	if len(l[0].Contextes) != 1 || l[0].Contextes["sonnet"] != 1000000 {
		t.Errorf("the max context given when added: %v", l[0].Contextes)
	}
	if c, r, _ := appel(s.apiTesterIA, `{"id":"`+l[0].ID+`","modeles":{"opus":"faux"}}`); c != 200 || r.OK || len(r.Essais) != 2 || len(lirePannes(kit)) != 0 {
		t.Errorf("a model typed wrong: %d %+v %v", c, r, lirePannes(kit))
	}
	if c, r, _ := appel(s.apiTesterIA, `{"id":"`+l[0].ID+`"}`); c != 200 || !r.OK || len(r.Essais) != 1 || r.Essais[0].Modele != "bon" {
		t.Errorf("its saved models: %d %+v", c, r)
	}
	if c, r, _ := appel(s.apiTesterIA, `{"id":"`+l[1].ID+`"}`); c != 200 || r.OK || r.Raison != "refused" || lirePannes(kit)[l[1].ID].Raison != "refused" {
		t.Errorf("a key refused: %d %+v %v", c, r, lirePannes(kit))
	}
}

// OpenCode gets a session's id from Test and from the translator (Claude Code's own); another service never does.
func TestSessionOpenCode(t *testing.T) {
	var recu http.Header
	faux := transportTest(func(r *http.Request) (*http.Response, error) {
		recu = r.Header
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(
			`{"id":"c","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}]}`))}, nil
	})
	avantTest, avantTrad := http.DefaultClient.Transport, clientTraducteur.Transport
	http.DefaultClient.Transport, clientTraducteur.Transport = faux, faux
	defer func() { http.DefaultClient.Transport, clientTraducteur.Transport = avantTest, avantTrad }()
	for url, opencode := range map[string]bool{"https://opencode.ai/inference/go/openai/v1": true, "https://opencode.ai.example.com/v1": false} {
		f := ficheTest("openai", url)
		if r := testerServiceIA(context.Background(), *f, "k", "moyen"); !r.OK || strings.HasPrefix(recu.Get("X-Opencode-Session"), "ses_") != opencode {
			t.Errorf("Test, %s: %+v %v", url, r, recu)
		}
		_ = adresseTraducteur(*f)
		req := httptest.NewRequest(http.MethodPost, "/s/essai/v1/messages", strings.NewReader(`{"model":"moyen","max_tokens":10,"messages":[{"role":"user","content":"x"}]}`))
		req.Header.Set("X-Claude-Code-Session-Id", "abc")
		w := httptest.NewRecorder()
		servirTraducteur(w, req, "s")
		if w.Code != 200 || (recu.Get("X-Opencode-Session") == "abc") != opencode || !opencode && recu.Get("X-Opencode-Session") != "" {
			t.Errorf("translator, %s: %d %v", url, w.Code, recu)
		}
	}
}

type transportTest func(*http.Request) (*http.Response, error)

func (f transportTest) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The pilot's state names the AI that works: the page says "Claude" only when it is Claude (DeepSeek shown as claude-opus).
func TestStatutNommeIA(t *testing.T) {
	d := t.TempDir()
	p := &pilote{kit: d, projet: d, etat: d, prive: d, modeleCycle: "claude-opus-5-6"}
	lire := func() (e Etat) {
		p.statut("Claude is working (cycle 1)")
		lireJSONFichier(filepath.Join(d, "STATE.json"), &e)
		return e
	}
	if e := lire(); e.IA != "" || e.Modele != "claude-opus-5-6" {
		t.Errorf("Claude: %q, %q", e.IA, e.Modele)
	}
	p.connexion = connexionClaude{Mode: modeConnexionIA, Cle: "k", IA: ficheTest("anthropic", "https://ia.example")}
	if e := lire(); e.IA != p.connexion.nomService() || e.Modele != "gros" {
		t.Errorf("AI service: %q, %q", e.IA, e.Modele)
	}
}
