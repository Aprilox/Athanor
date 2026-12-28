package main

// ia_traducteur.go: the translator between Claude Code (Anthropic's Messages format) and a service speaking OpenAI's
// Chat Completions format (GPT, Gemini, Mistral, Groq, xAI, a local Ollama or LM Studio…), in the very process that
// runs Claude Code (the pilot, a chat turn): it listens on 127.0.0.1 only, its path starts with a secret of this
// process (no other program of the computer can use it as a relay), then the fiche's id. The key comes with each
// request (ANTHROPIC_AUTH_TOKEN) and goes to that fiche's address only. The translation itself is CLASP's
// (third_party/clasp, MIT): requests, streamed answers, tool calls, images, each service's quirks.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"athanor/third_party/clasp/models"
	"athanor/third_party/clasp/translator"
)

var traducteur struct {
	mu     sync.Mutex
	base   string             // http://127.0.0.1:PORT/<secret> ("" until the first service needs it)
	fiches map[string]FicheIA // the fiches the runs of this process use, by id (the latest read)
}

// adresseTraducteur: the address Claude Code takes as ANTHROPIC_BASE_URL for the fiche f (the listener started the
// first time). A listener that cannot start gives an address that answers nothing: the run fails, said in its log.
func adresseTraducteur(f FicheIA) string {
	traducteur.mu.Lock()
	defer traducteur.mu.Unlock()
	if traducteur.fiches == nil {
		traducteur.fiches = map[string]FicheIA{}
	}
	traducteur.fiches[f.ID] = f
	if traducteur.base == "" {
		ln, err := ecouterLocal(0) // 127.0.0.1 only, like every listener of Athanor (TestI7Listeners)
		if err != nil {
			return "http://127.0.0.1:9/athanor-translator-unavailable"
		}
		secret := aleatoire(16)
		traducteur.base = "http://" + ln.Addr().String() + "/" + secret
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { servirTraducteur(w, r, secret) }),
			ReadHeaderTimeout: 30 * time.Second}
		go func() { _ = srv.Serve(ln) }()
	}
	return traducteur.base + "/" + f.ID
}

// clientTraducteur: no overall timeout (an answer streams for many minutes), but the service has 15 minutes to start it.
var clientTraducteur = &http.Client{Transport: func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 15 * time.Minute
	return t
}()}

var reSuffixeModele = regexp.MustCompile(`\[[0-9a-z]+\]$`)

// servirTraducteur: POST /<secret>/<fiche>/v1/messages (and its count_tokens), what Claude Code calls.
func servirTraducteur(w http.ResponseWriter, r *http.Request, secret string) {
	parties := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
	if len(parties) != 3 || !egal(parties[0], secret) || r.Method != http.MethodPost {
		erreurAnthropic(w, http.StatusNotFound, "not_found_error", "Not found")
		return
	}
	traducteur.mu.Lock()
	f, ok := traducteur.fiches[parties[1]]
	traducteur.mu.Unlock()
	if !ok || f.Format != "openai" {
		erreurAnthropic(w, http.StatusNotFound, "not_found_error", "Unknown AI service")
		return
	}
	corps, err := io.ReadAll(io.LimitReader(r.Body, 128<<20))
	if err != nil {
		erreurAnthropic(w, http.StatusBadRequest, "invalid_request_error", "Unreadable request")
		return
	}
	switch "/" + parties[2] {
	case "/v1/messages/count_tokens": // an estimate: Claude Code only sizes its context with it
		ecrireJSONTraducteur(w, http.StatusOK, map[string]int{"input_tokens": estimerJetons(corps)})
		return
	case "/v1/messages":
	default:
		erreurAnthropic(w, http.StatusNotFound, "not_found_error", "Not found")
		return
	}
	cle := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if cle == "" {
		cle = strings.TrimSpace(r.Header.Get("X-Api-Key"))
	}
	var req models.AnthropicRequest
	if err := json.Unmarshal(corps, &req); err != nil {
		erreurAnthropic(w, http.StatusBadRequest, "invalid_request_error", "Invalid request: "+err.Error())
		return
	}
	modele := reSuffixeModele.ReplaceAllString(req.Model, "")
	quirks := translator.ProviderType(f.Caprices)
	if quirks == "" {
		quirks = translator.DetectProviderFromModel(modele)
	}
	oreq, err := translator.TransformRequestWithProvider(&req, modele, quirks)
	if err != nil {
		erreurAnthropic(w, http.StatusBadRequest, "invalid_request_error", "Translation: "+err.Error())
		return
	}
	if quirks == translator.ProviderOpenAI && oreq.MaxTokens > 0 {
		// OpenAI's newer models refuse max_tokens on Chat Completions; every one of its models takes this
		oreq.MaxCompletionTokens, oreq.MaxTokens = oreq.MaxTokens, 0
	}
	b, err := json.Marshal(oreq)
	if err != nil {
		erreurAnthropic(w, http.StatusInternalServerError, "api_error", "Translation: "+err.Error())
		return
	}
	amont, err := http.NewRequestWithContext(r.Context(), http.MethodPost, f.URL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		erreurAnthropic(w, http.StatusInternalServerError, "api_error", err.Error())
		return
	}
	amont.Header.Set("Content-Type", "application/json")
	if cle != "" {
		amont.Header.Set("Authorization", "Bearer "+cle)
	}
	enTetesOpenCode(amont, r.Header.Get("X-Claude-Code-Session-Id"))
	if req.Stream {
		amont.Header.Set("Accept", "text/event-stream")
	}
	resp, err := clientTraducteur.Do(amont)
	if err != nil {
		erreurAnthropic(w, http.StatusBadGateway, "api_error", f.Nom+" cannot be reached: "+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		brut, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		erreurAnthropic(w, resp.StatusCode, typeErreurAnthropic(resp.StatusCode), fmt.Sprintf("%s (HTTP %d): %s", f.Nom, resp.StatusCode, messageErreurAmont(brut)))
		return
	}
	if !req.Stream {
		brut, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		if err != nil {
			erreurAnthropic(w, http.StatusBadGateway, "api_error", f.Nom+": "+err.Error())
			return
		}
		rep, err := translator.TransformResponse(brut, req.Model)
		if err != nil {
			erreurAnthropic(w, http.StatusBadGateway, "api_error", f.Nom+" answered in an unknown form: "+err.Error())
			return
		}
		ecrireJSONTraducteur(w, http.StatusOK, rep)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	fw := &ecrivainVidant{w: w}
	if fl, ok := w.(http.Flusher); ok {
		fw.f = fl
		fl.Flush()
	}
	sp := translator.NewStreamProcessor(fw, "msg_"+aleatoire(12), req.Model)
	sp.SetInputEstimate(estimerJetons(corps)) // the pilot's fresh session and its stats read it as the answer comes
	if err := sp.ProcessStream(resp.Body); err != nil {
		d, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]string{"type": "api_error", "message": f.Nom + ": the answer was cut (" + err.Error() + ")"}})
		_, _ = fmt.Fprintf(fw, "event: error\ndata: %s\n\n", d)
	}
}

// estimerJetons: a request's tokens before the service counts them, about 4 characters each; an image or a document
// sent whole (its base64 "data") counted 1,600, as its characters would count hundreds of thousands.
var reDonneesBase64 = regexp.MustCompile(`"data"\s*:\s*"[A-Za-z0-9+/=]{1000,}"`)

func estimerJetons(corps []byte) int {
	return len(reDonneesBase64.ReplaceAllLiteral(corps, nil))/4 + 1600*len(reDonneesBase64.FindAllIndex(corps, -1)) + 1
}

// ecrivainVidant: each event sent at once (Claude Code shows the answer as it comes).
type ecrivainVidant struct {
	w io.Writer
	f http.Flusher
}

func (e *ecrivainVidant) Write(p []byte) (int, error) {
	n, err := e.w.Write(p)
	if e.f != nil {
		e.f.Flush()
	}
	return n, err
}

func ecrireJSONTraducteur(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// erreurAnthropic: an error as Anthropic's API gives it (Claude Code shows its message, the pilot reads its words).
func erreurAnthropic(w http.ResponseWriter, code int, typ, message string) {
	ecrireJSONTraducteur(w, code, map[string]any{"type": "error", "error": map[string]string{"type": typ, "message": message}})
}

func typeErreurAnthropic(code int) string {
	switch {
	case code == 401:
		return "authentication_error"
	case code == 402:
		return "billing_error"
	case code == 403:
		return "permission_error"
	case code == 404:
		return "not_found_error"
	case code == 413:
		return "request_too_large"
	case code == 429:
		return "rate_limit_error"
	case code == 503 || code == 529:
		return "overloaded_error"
	case code >= 500:
		return "api_error"
	}
	return "invalid_request_error"
}

// messageErreurAmont: the service's own message (OpenAI's {"error":{"message"}}, a list of them, or its text).
func messageErreurAmont(b []byte) string {
	var o struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(b, &o) == nil {
		switch e := o.Error.(type) {
		case map[string]any:
			if m, _ := e["message"].(string); m != "" {
				if c, _ := e["code"].(string); c != "" && !strings.Contains(m, c) {
					return m + " (" + c + ")"
				}
				return m
			}
		case string:
			return e
		}
	}
	var l []map[string]any // Gemini can answer a list
	if json.Unmarshal(b, &l) == nil && len(l) > 0 {
		if e := dict(l[0]["error"]); e != nil {
			if m, _ := e["message"].(string); m != "" {
				return m
			}
		}
	}
	s := strings.TrimSpace(string(b))
	if r := []rune(s); len(r) > 400 {
		s = string(r[:400]) + "…"
	}
	return s
}
