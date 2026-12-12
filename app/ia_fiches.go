package main

// ia_fiches.go: the AI services other than Claude, one JSON fiche each. apis/<id>.json comes with the kit
// (rewritten by each update, improved through issues and pull requests); local/apis/<id>.json is the
// person's own: the same name replaces the kit's, a new name adds a service, and an update never writes
// there. A fiche holds no secret: the key stays in its connection (Settings, protected field). Claude stays
// built in (subscriptions, quota windows): it has no fiche. Read straight from the kit folder (like
// catalogueKit), since the pilot never sets racineTextes.

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// FicheIA: how Claude Code talks to one AI service.
type FicheIA struct {
	ID           string                `json:"id"`                    // the file name without .json
	Nom          string                `json:"name"`                  // shown in Settings
	Format       string                `json:"format"`                // "anthropic" (Claude Code talks to it directly) or "openai" (through the translator)
	URL          string                `json:"url"`                   // the base: Claude Code adds /v1/messages, the translator /chat/completions
	Modeles      map[string]string     `json:"models"`                // opus, sonnet, haiku: the service's model for each level
	Liste        []string              `json:"model_list,omitempty"`  // more models offered in the lists
	Caprices     string                `json:"quirks,omitempty"`      // openai format: the service's own handling in the translator
	Prix         map[string]PrixModele `json:"prices,omitempty"`      // dollars per million tokens, by model ("*": any other)
	Erreurs      ErreursFiche          `json:"errors,omitempty"`      // the service's words for a refused key, no credit, wait
	RechercheWeb bool                  `json:"web_search,omitempty"`  // the service runs Claude Code's WebSearch itself (else a web MCP is given)
	Env          map[string]string     `json:"env,omitempty"`         // Claude Code variables the service recommends (envFicheAutorisee only)
	PageCle      string                `json:"key_page,omitempty"`    // where to get a key
	Doc          string                `json:"docs,omitempty"`        // the service's page about Claude Code or its API
	Note         string                `json:"note,omitempty"`        // a line shown with the service (which key, a limit)
	Heberge      bool                  `json:"self_hosted,omitempty"` // on a server of yours (Ollama, LM Studio): its address and models chosen when added, the key optional
	Locale       bool                  `json:"locale,omitempty"`      // from local/apis/
	Contextes    map[string]int        `json:"-"`                     // a key's own most context for each level (ficheConnexion)
	Probleme     string                `json:"probleme,omitempty"`    // why the fiche cannot be used ("" when it can)
}

// PrixModele: dollars per million tokens.
type PrixModele struct {
	Entree float64 `json:"input"`
	Sortie float64 `json:"output"`
	Cache  float64 `json:"cache_read,omitempty"`
}

// ErreursFiche: words (any case) found in the service's error messages, besides the usual ones (ia_erreurs.go).
type ErreursFiche struct {
	Refusee []string `json:"refused,omitempty"` // the key is wrong, deleted or expired
	Vide    []string `json:"empty,omitempty"`   // no credit left
	Attente []string `json:"wait,omitempty"`    // too many requests or overloaded: wait, then go on
}

var (
	reIDFiche     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	reModeleFiche = regexp.MustCompile(`^~?[A-Za-z0-9][A-Za-z0-9._:@/\[\]-]{0,119}$`) // ~: OpenRouter's "latest" names
	reValeurEnv   = regexp.MustCompile(`^[A-Za-z0-9._-]{0,40}$`)
	niveauxIA     = []string{"opus", "sonnet", "haiku"}
	// the translator's handling of each service (third_party/clasp/translator, ProviderType)
	capricesConnus = map[string]bool{"openai": true, "azure": true, "openrouter": true, "gemini": true, "deepseek": true,
		"ollama": true, "qwen": true, "minimax": true, "grok": true, "custom": true}
	// envFicheAutorisee: what a fiche may set; a fiche from someone else must not run anything (no shell,
	// hook or token variable). The person's own settings still win (they are set first).
	envFicheAutorisee = map[string]bool{"API_TIMEOUT_MS": true, "MAX_THINKING_TOKENS": true, "DISABLE_PROMPT_CACHING": true,
		"DISABLE_TELEMETRY": true, "CLAUDE_CODE_AUTO_COMPACT_WINDOW": true, "CLAUDE_CODE_MAX_CONTEXT_TOKENS": true,
		"CLAUDE_CODE_MAX_OUTPUT_TOKENS": true, "CLAUDE_CODE_EFFORT_LEVEL": true, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": true,
		"CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS": true, "CLAUDE_CODE_ATTRIBUTION_HEADER": true}
)

// dossiersFiches: the kit's fiches, then the person's (which win).
func dossiersFiches(kit string) []string {
	return []string{filepath.Join(kit, "apis"), filepath.Join(kit, "local", "apis")}
}

// fichesIA: every fiche of the kit, by name, the unusable ones included with their Probleme.
func fichesIA(kit string) []FicheIA {
	parID := map[string]FicheIA{}
	for i, d := range dossiersFiches(kit) {
		entrees, _ := os.ReadDir(d)
		for _, e := range entrees {
			n := e.Name()
			if !e.Type().IsRegular() || !strings.HasSuffix(n, ".json") || strings.HasPrefix(n, "_") || strings.HasPrefix(n, ".") {
				continue // _example.json and the like are models to copy, not services
			}
			f := lireFicheIA(filepath.Join(d, n))
			f.Locale = i == 1
			parID[f.ID] = f
		}
	}
	out := make([]FicheIA, 0, len(parID))
	for _, f := range parID {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := strings.ToLower(out[i].Nom), strings.ToLower(out[j].Nom); a != b {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// ficheIA: the fiche id (local/apis/ first); ok false when there is none.
func ficheIA(kit, id string) (FicheIA, bool) {
	if !reIDFiche.MatchString(id) {
		return FicheIA{}, false
	}
	for i, d := range []string{filepath.Join(kit, "local", "apis"), filepath.Join(kit, "apis")} {
		p := filepath.Join(d, id+".json")
		if estFichier(p) {
			f := lireFicheIA(p)
			f.Locale = i == 0
			return f, true
		}
	}
	return FicheIA{}, false
}

// lireFicheIA: the fiche of the file p, its Probleme set when it cannot be used (never an error: a bad
// fiche is shown with its reason and its connections wait, the rest of Athanor goes on).
func lireFicheIA(p string) FicheIA {
	id := strings.TrimSuffix(filepath.Base(p), ".json")
	f := FicheIA{ID: id, Nom: id}
	st, err := os.Stat(p)
	if err != nil || st.Size() > 64<<10 {
		f.Probleme = "the file cannot be read (or is over 64 KB)"
		return f
	}
	b, err := os.ReadFile(p)
	if err != nil {
		f.Probleme = "the file cannot be read"
		return f
	}
	if err := json.Unmarshal(b, &f); err != nil {
		f.Probleme = "invalid JSON: " + err.Error()
		return f
	}
	f.ID = id
	f.Probleme = ""
	f.Locale = false
	if e := f.verifier(); e != "" {
		f.Probleme = e
	}
	return f
}

// verifier: what makes the fiche unusable ("" when nothing does); fills the missing levels from the others.
func (f *FicheIA) verifier() string {
	if !reIDFiche.MatchString(f.ID) {
		return "the file name must be lowercase letters, digits and dashes (deepseek.json)"
	}
	f.Nom = strings.TrimSpace(f.Nom)
	if f.Nom == "" || len(f.Nom) > 60 {
		f.Nom = f.ID
	}
	if f.Format != "anthropic" && f.Format != "openai" {
		return `"format" must be "anthropic" or "openai"`
	}
	base, e := urlFiche(f.URL, f.Format)
	if e != "" {
		return e
	}
	f.URL = base
	for k, m := range f.Modeles {
		if !contient(niveauxIA, k) {
			return fmt.Sprintf(`"models": %q is not a level (opus, sonnet, haiku)`, k)
		}
		if m = strings.TrimSpace(m); !reModeleFiche.MatchString(m) {
			return fmt.Sprintf(`"models": %q is not a model name`, m)
		}
		f.Modeles[k] = strings.TrimSpace(m)
	}
	if f.modele("sonnet") == "" {
		return `"models" needs at least one of opus, sonnet, haiku`
	}
	for _, m := range f.Liste {
		if !reModeleFiche.MatchString(m) {
			return fmt.Sprintf(`"model_list": %q is not a model name`, m)
		}
	}
	if f.Caprices != "" && !capricesConnus[f.Caprices] {
		return fmt.Sprintf(`"quirks": %q is unknown (openai, gemini, deepseek, openrouter, qwen, minimax, grok, ollama, azure, custom)`, f.Caprices)
	}
	for m, p := range f.Prix {
		if p.Entree < 0 || p.Sortie < 0 || p.Cache < 0 || (m != "*" && !reModeleFiche.MatchString(m)) {
			return fmt.Sprintf(`"prices": %q is not valid`, m)
		}
	}
	for _, l := range [][]string{f.Erreurs.Refusee, f.Erreurs.Vide, f.Erreurs.Attente} {
		if len(l) > 30 {
			return `"errors": at most 30 words per kind`
		}
		for _, m := range l {
			if strings.TrimSpace(m) == "" || len(m) > 200 {
				return `"errors": a word is empty or too long`
			}
		}
	}
	for k, v := range f.Env {
		if !envFicheAutorisee[k] {
			return fmt.Sprintf(`"env": %s is not allowed in a fiche`, k)
		}
		if !reValeurEnv.MatchString(v) {
			return fmt.Sprintf(`"env": the value of %s is not allowed`, k)
		}
	}
	if len(f.Note) > 300 {
		return `"note": at most 300 characters`
	}
	for _, l := range []string{f.PageCle, f.Doc} {
		if u, err := url.Parse(l); l != "" && (err != nil || u.Scheme != "https") {
			return `"key_page" and "docs" must be https links`
		}
	}
	return ""
}

// urlFiche: the base address of a service, or why it is refused. https only, except for a model running on
// this computer (localhost: Ollama, LM Studio, a proxy); never a name and password in it.
func urlFiche(s, format string) (string, string) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", `"url" must be an address like https://api.example.com/v1`
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && hoteLocal(u.Hostname())) {
		return "", `"url" must start with https:// (http:// only on this computer or the local network)`
	}
	base := strings.TrimRight(u.String(), "/")
	fin := map[string]string{"anthropic": "/messages", "openai": "/chat/completions"}[format]
	if strings.HasSuffix(base, fin) {
		return "", fmt.Sprintf(`"url" is the base, without %s at the end`, fin)
	}
	return base, ""
}

// hoteLocal: this computer or the local network (a private address, Tailscale's, a name without a domain or of a
// home network), where http:// is allowed: an Ollama on another computer of the house speaks it.
func hoteLocal(h string) bool {
	if ip := net.ParseIP(h); ip != nil {
		_, tailscale, _ := net.ParseCIDR("100.64.0.0/10")
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || tailscale.Contains(ip)
	}
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	return h == "localhost" || !strings.Contains(h, ".") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") ||
		strings.HasSuffix(h, ".home.arpa") || strings.HasSuffix(h, ".internal")
}

// fenetre: the most context, in tokens, of the service's model for a level: the key's own (Contextes), else the
// window its fiche gives Claude Code; 0 when neither says.
func (f FicheIA) fenetre(niveau string) int {
	if n := f.Contextes[niveau]; n > 0 {
		return n
	}
	for _, k := range []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW", "CLAUDE_CODE_MAX_CONTEXT_TOKENS"} {
		if n, err := strconv.Atoi(strings.TrimSpace(f.Env[k])); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

// modele: the service's model for a level, or the nearest level it has ("" when it has none).
func (f FicheIA) modele(niveau string) string {
	ordre := map[string][]string{"opus": {"opus", "sonnet", "haiku"}, "sonnet": {"sonnet", "opus", "haiku"}, "haiku": {"haiku", "sonnet", "opus"}}[niveau]
	if ordre == nil {
		ordre = []string{"sonnet", "opus", "haiku"}
	}
	for _, n := range ordre {
		if m := f.Modeles[n]; m != "" {
			return m
		}
	}
	return ""
}

// modelesProposes: the models of the fiche for the lists (its levels first, then model_list), without repeats.
func (f FicheIA) modelesProposes() []string {
	var out []string
	for _, m := range append([]string{f.Modeles["opus"], f.Modeles["sonnet"], f.Modeles["haiku"]}, f.Liste...) {
		if m != "" && !contient(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// utilisable: the fiche can carry a connection.
func (f FicheIA) utilisable() bool { return f.Probleme == "" && f.Format != "" }
