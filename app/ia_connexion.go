package main

// ia_connexion.go: a connection to an AI service other than Claude (mode "ia"). Claude Code stays the engine (its
// tools, MCP servers, skills, hooks, sub-agents, the cage): only the model answering changes. Claude Code is pointed
// at the service through ANTHROPIC_BASE_URL and ANTHROPIC_AUTH_TOKEN, its opus, sonnet and haiku aliases mapped to the
// service's models; a service speaking OpenAI's format goes through the translator of this process (ia_traducteur.go).
// What went wrong on a service (a refused key, no credit) is kept per connection until it answers again: the next
// connection of the project takes over meanwhile, and Settings shows it in red.

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// variablesClaudeIA: what points Claude Code at a service, taken out of an AI service's run before its own are set
// (a value left in .env or the shell would send the key elsewhere).
var variablesClaudeIA = []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_MODEL", "ANTHROPIC_SMALL_FAST_MODEL",
	"ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_DEFAULT_FABLE_MODEL", "ANTHROPIC_CUSTOM_HEADERS",
	"CLAUDE_CODE_SUBAGENT_MODEL", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY"}

func variableIA(k string) bool {
	for _, x := range variablesClaudeIA {
		if strings.EqualFold(k, x) {
			return true
		}
	}
	return false
}

// variablesIA: the variables of an AI service's run (nil for Claude's connections): its address (the translator's for
// OpenAI's format), its key, its models for Claude Code's aliases, the variables its fiche recommends.
func (c connexionClaude) variablesIA() map[string]string {
	if !c.ia() || c.IA == nil || !c.IA.utilisable() {
		return nil
	}
	f := c.IA
	base := f.URL
	if f.Format == "openai" {
		base = adresseTraducteur(*f)
	}
	v := map[string]string{
		"ANTHROPIC_BASE_URL":             base,
		"ANTHROPIC_AUTH_TOKEN":           c.Cle,
		"ANTHROPIC_MODEL":                f.modele("sonnet"), // "account default" on a service: its balanced model
		"ANTHROPIC_DEFAULT_OPUS_MODEL":   f.modele("opus"),
		"ANTHROPIC_DEFAULT_SONNET_MODEL": f.modele("sonnet"),
		"ANTHROPIC_DEFAULT_HAIKU_MODEL":  f.modele("haiku"),
		"ANTHROPIC_DEFAULT_FABLE_MODEL":  f.modele("opus"),  // Claude's most capable alias: the service's most capable
		"ANTHROPIC_SMALL_FAST_MODEL":     f.modele("haiku"), // older Claude Code versions
	}
	for k, x := range f.Env {
		v[k] = x
	}
	if n := f.Contextes[c.niveauSession()]; n > 0 { // the key's own for the model the session leads with
		v["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] = strconv.Itoa(n)
	}
	return v
}

// niveauSession: the level of the model a session on this AI connection leads with (Chef: a Claude name, the
// service's own model name, or none: the main model, ANTHROPIC_MODEL's); "" for a model none of its levels has.
func (c connexionClaude) niveauSession() string {
	x := strings.TrimSpace(reSuffixeModele.ReplaceAllString(strings.TrimSpace(c.Chef), ""))
	if x == "" || x == "default" || x == "auto" {
		return "sonnet"
	}
	if n := niveauNomClaude(x); n != "" {
		return n
	}
	if c.IA != nil {
		for _, n := range []string{"sonnet", "opus", "haiku"} {
			if reSuffixeModele.ReplaceAllString(c.IA.modele(n), "") == x {
				return n
			}
		}
	}
	return ""
}

// enTetesOpenCode: what OpenCode asks of a client, on a request to it alone: its own name and the conversation's id
// (OpenCode Go refuses a request without one; the others use it for their cache). Claude Code talking to it directly
// sends its own.
func enTetesOpenCode(req *http.Request, session string) {
	if session == "" || !strings.EqualFold(req.URL.Hostname(), "opencode.ai") {
		return
	}
	req.Header.Set("User-Agent", "Athanor/"+versionAthanor)
	req.Header.Set("X-Opencode-Session", session)
}

// nomService: the service of an AI connection, for the log ("DeepSeek").
func (c connexionClaude) nomService() string {
	if c.IA != nil && c.IA.Nom != "" {
		return c.IA.Nom
	}
	if c.Fiche != "" {
		return c.Fiche
	}
	return "an AI service"
}

// nomIA: the AI a connection works with, for the other computers of a team ("Claude", "DeepSeek"): the service's name,
// never a key, an address or the connection's own name.
func (c connexionClaude) nomIA() string {
	if c.ia() {
		return c.nomService()
	}
	return "Claude"
}

func triCles(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ficheDeConnexion: the fiche a connection names, read now; one that is gone comes back with its Probleme.
func ficheDeConnexion(kit, id string) *FicheIA {
	f, ok := ficheIA(kit, id)
	if !ok {
		f = FicheIA{ID: id, Nom: id, Probleme: "no fiche apis/" + id + ".json (nor local/apis/" + id + ".json)"}
	}
	return &f
}

// ficheConnexion: the fiche of an AI connection, with the key's own models over the fiche's (the fiche's map is
// never changed: it is shared with the cache).
func ficheConnexion(kit string, c ConnexionClaude) *FicheIA {
	f := ficheDeConnexion(kit, c.Fiche).avecModeles(c.Modeles)
	f.Contextes = c.Contextes
	return &f
}

// avecModeles: the fiche with a key's own models over its levels (an empty one keeps the fiche's).
func (f FicheIA) avecModeles(propres map[string]string) FicheIA {
	if len(propres) == 0 {
		return f
	}
	m := maps.Clone(f.Modeles)
	if m == nil {
		m = map[string]string{}
	}
	for n, v := range propres {
		if v = strings.TrimSpace(v); v != "" {
			m[n] = v
		}
	}
	f.Modeles = m
	return f
}

// contextesValides: the most context given for a key's models: only the three levels, each 0 (its fiche's) or
// between 4K and 100M tokens.
func contextesValides(m map[string]int) bool {
	for n, v := range m {
		if !contient(niveauxIA, n) || v != 0 && (v < 4000 || v > 100_000_000) {
			return false
		}
	}
	return true
}

// contextesDeLaCle: what a key keeps of them: those that differ from its fiche's window (nil when none), so a fiche
// updated later still gives the levels left to it.
func contextesDeLaCle(f FicheIA, m map[string]int) map[string]int {
	var out map[string]int
	for _, n := range niveauxIA {
		if v := m[n]; v > 0 && v != f.fenetre(n) {
			if out == nil {
				out = map[string]int{}
			}
			out[n] = v
		}
	}
	return out
}

// modelesValides: models given for a key: only the three levels, each a model's name or empty (the fiche's).
func modelesValides(m map[string]string) bool {
	for n, v := range m {
		if !contient(niveauxIA, n) || strings.TrimSpace(v) != "" && !reModeleFiche.MatchString(strings.TrimSpace(v)) {
			return false
		}
	}
	return true
}

// modelesDeLaCle: what a key keeps of the models given: those that differ from its fiche's (nil when none), so a
// fiche updated later still gives the levels left to it.
func modelesDeLaCle(f FicheIA, m map[string]string) map[string]string {
	var out map[string]string
	for _, n := range niveauxIA {
		if v := strings.TrimSpace(m[n]); v != "" && v != f.Modeles[n] {
			if out == nil {
				out = map[string]string{}
			}
			out[n] = v
		}
	}
	return out
}

// VueService: an AI connection's service, as Settings shows it.
type VueService struct {
	ID       string `json:"id"`
	Nom      string `json:"nom"`
	Hote     string `json:"hote,omitempty"` // where the key goes
	Format   string `json:"format,omitempty"`
	Locale   bool   `json:"locale,omitempty"` // the person's own fiche (local/apis/)
	Probleme string `json:"probleme,omitempty"`
	// its models for each level and the others it offers: a key's own models are chosen among them (or typed)
	Modeles map[string]string `json:"modeles,omitempty"`
	Liste   []string          `json:"liste,omitempty"`
	Heberge bool              `json:"self_hosted,omitempty"`
	// the most context its models take for each level, in tokens, when its fiche says (its window)
	Contextes map[string]int `json:"contextes,omitempty"`
}

func vueService(kit, id string) *VueService {
	f := ficheDeConnexion(kit, id)
	v := &VueService{ID: f.ID, Nom: f.Nom, Format: f.Format, Locale: f.Locale, Probleme: f.Probleme, Modeles: f.Modeles, Liste: f.modelesProposes(), Heberge: f.Heberge}
	if n := f.fenetre(""); n > 0 {
		v.Contextes = map[string]int{"opus": n, "sonnet": n, "haiku": n}
	}
	if u, err := url.Parse(f.URL); err == nil {
		v.Hote = u.Host
	}
	return v
}

// ----------------------------------------------------------------------------- what went wrong on a service

// PanneConnexion: an AI service refused a connection's key, or has no credit left on it.
type PanneConnexion struct {
	Quand   int64  `json:"quand"`
	Raison  string `json:"raison"`            // refused, empty
	Message string `json:"message,omitempty"` // the service's own words (its key never in them)
}

var pannesMu sync.Mutex

func fichierPannes(kit string) string { return filepath.Join(kit, "logs", "connexions-pannes.json") }

func lirePannes(kit string) map[string]PanneConnexion {
	m := map[string]PanneConnexion{}
	lireJSONFichier(fichierPannes(kit), &m)
	return m
}

// noterPanne: what went wrong on the connection id (cle: its key, never written).
func noterPanne(kit, id, raison, message, cle string) {
	if id == "" {
		return
	}
	if cle != "" {
		message = strings.ReplaceAll(message, cle, "…")
	}
	if r := []rune(strings.TrimSpace(message)); len(r) > 300 {
		message = string(r[:300]) + "…"
	}
	pannesMu.Lock()
	defer pannesMu.Unlock()
	m := lirePannes(kit)
	m[id] = PanneConnexion{Quand: time.Now().Unix(), Raison: raison, Message: strings.TrimSpace(message)}
	_ = ecrireJSONFichier(fichierPannes(kit), m, 0o644)
}

// effacerPanne: the connection id answers again (or its key changed, or it was removed).
func effacerPanne(kit, id string) {
	pannesMu.Lock()
	defer pannesMu.Unlock()
	m := lirePannes(kit)
	if _, ok := m[id]; !ok {
		return
	}
	delete(m, id)
	_ = ecrireJSONFichier(fichierPannes(kit), m, 0o644)
}

// The usual words of the services for each kind of trouble (a fiche adds its own). No credit first: OpenAI says
// insufficient_quota with a 429.
var (
	reIAVide    = regexp.MustCompile(`(?i)\b402\b|insufficient[ _-]?(balance|quota|credit|funds)|balance is insufficient|out of credits?|no credits? left|payment[ _-]?required|exceeded your current quota|credit[ _-]?balance|spend[ _-]?limit[ _-]?exceeded|budget exhausted|billing`)
	reIARefusee = regexp.MustCompile(`(?i)\b(401|403)\b|authentication[ _-]?(fails|failed|error)|unauthori[sz]ed|invalid[ _-]?(api[ _-]?)?key|incorrect api key|api key not valid|invalid x-api-key|permission[ _-]?denied`)
	reIAAttente = regexp.MustCompile(`(?i)\b(429|503|529)\b|rate[ _-]?limit|too many requests|overloaded|resource[ _-]?exhausted|server is busy|temporarily unavailable`)
)

// classerErreurIA: what an AI service's error says: "vide" (no credit), "refusee" (the key refused), "attente" (too
// many requests, overloaded: wait and go on), "" (none of them: an ordinary error).
func classerErreurIA(f *FicheIA, texte string) string {
	if strings.TrimSpace(texte) == "" {
		return ""
	}
	bas := strings.ToLower(texte)
	a := func(mots []string, re *regexp.Regexp) bool {
		for _, m := range mots {
			if strings.Contains(bas, strings.ToLower(strings.TrimSpace(m))) {
				return true
			}
		}
		return re.MatchString(texte)
	}
	var e ErreursFiche
	if f != nil {
		e = f.Erreurs
	}
	switch {
	case a(e.Vide, reIAVide):
		return "vide"
	case a(e.Refusee, reIARefusee):
		return "refusee"
	case a(e.Attente, reIAAttente):
		return "attente"
	}
	return ""
}

// texteErreurIA: what to classify in a failed run: its result, and the lines of the log's end that speak of an error
// (not the whole end: a test of the project printing 401 is not the service refusing the key). Of a line of Claude
// Code's JSON, the result's text alone (its cost or its tokens may read 402), and never a tool's result (a command
// of the project that failed).
func texteErreurIA(resultat, finLog string) string {
	var b strings.Builder
	b.WriteString(resultat)
	for _, l := range strings.Split(finLog, "\n") {
		var j struct {
			Type   string `json:"type"`
			Result string `json:"result"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(l)), &j) == nil && j.Type != "" {
			if j.Type == "result" {
				b.WriteString("\n" + j.Result)
			} else if j.Type == "error" {
				b.WriteString("\n" + l)
			}
			continue
		}
		if bas := strings.ToLower(l); strings.Contains(bas, "api error") || strings.Contains(bas, `"type":"error"`) {
			b.WriteString("\n" + l)
		}
	}
	return b.String()
}

// ----------------------------------------------------------------------------- the models

// niveauNomClaude: the level of one of Claude's model names or aliases ("" when it is none of them).
func niveauNomClaude(m string) string {
	switch m {
	case "opus", "sonnet", "haiku":
		return m
	case "fable":
		return "opus"
	}
	if strings.HasPrefix(m, "claude-") {
		for _, n := range []string{"haiku", "sonnet", "opus"} {
			if strings.Contains(m, n) {
				return n
			}
		}
		return "opus" // fable and the names to come: the most capable
	}
	return ""
}

// niveauDansFiches: the level of a service's model in the kit's fiches (a model of a list only: sonnet), "" unknown.
func niveauDansFiches(kit, m string) string {
	liste := ""
	for _, f := range fichesIA(kit) {
		for _, n := range niveauxIA {
			if f.Modeles[n] == m {
				return n
			}
		}
		if contient(f.Liste, m) {
			liste = "sonnet"
		}
	}
	return liste
}

// modelePourConnexion: the model to give Claude Code for m on the connection c. An alias stays (its variable maps it
// to the service's model); on a service, one of Claude's names or another service's model becomes its level's
// alias, and on Claude another service's model too; the service's own model, or a name typed by hand that no fiche
// knows, stays as it is.
func modelePourConnexion(kit string, c connexionClaude, m string) string {
	x := strings.TrimSpace(m)
	if x == "" || x == "default" || x == "auto" {
		return m
	}
	if c.ia() {
		if n := niveauNomClaude(x); n != "" {
			return n
		}
		if c.IA != nil && contient(c.IA.modelesProposes(), x) {
			return x
		}
	} else if niveauNomClaude(x) != "" {
		return x
	}
	if n := niveauDansFiches(kit, x); n != "" {
		return n
	}
	return x
}

// modeleReel: the name of the model that works on the connection c for m, a setting that may name one of Claude's: on an
// AI service, its own model of that level (what the page, the statistics and the log show); on Claude, m.
func (c connexionClaude) modeleReel(kit, m string) string {
	if !c.ia() || c.IA == nil {
		return m
	}
	c.Chef = modelePourConnexion(kit, c, m)
	if n := c.niveauSession(); n != "" && c.IA.modele(n) != "" {
		return reSuffixeModele.ReplaceAllString(c.IA.modele(n), "")
	}
	return c.Chef // a name typed by hand that none of its levels has
}

// agentsPourConnexion: the --agents JSON with each sub-agent's model given for the connection c; one that follows the
// project's sub-agent model (sous, or none written) takes the project's own on that AI (duRole).
func agentsPourConnexion(kit string, c connexionClaude, js, sous string) string {
	var agents map[string]map[string]any
	if json.Unmarshal([]byte(js), &agents) != nil || len(agents) == 0 {
		return js
	}
	change := false
	for _, a := range agents {
		m, ok := a["model"].(string)
		if n := c.duRole("SUBAGENT_MODEL", ""); n != "" && (!ok || m == sous) {
			a["model"], change = n, true
		} else if ok {
			if x := modelePourConnexion(kit, c, m); x != m {
				a["model"], change = x, true
			}
		}
	}
	if !change {
		return js
	}
	b, err := json.Marshal(agents)
	if err != nil {
		return js
	}
	return string(b)
}

// ----------------------------------------------------------------------------- web search, cost

// configRechercheWeb: Exa's web search MCP server, without a key (with its limits): Claude Code's WebSearch runs on
// Anthropic's servers, so a service that does not run it gets this one instead.
const configRechercheWeb = `{"mcpServers":{"athanor-web":{"type":"http","url":"https://mcp.exa.ai/mcp"}}}`

// argsIA: the arguments of a Claude Code run on the connection c, completed for an AI service without web search of
// its own: the web search MCP beside the project's (none added when the project already has Exa, Tavily or
// Firecrawl), Claude's WebSearch denied. Added inside an option already there: both take several values.
func argsIA(c connexionClaude, args []string, fichierMCP string) []string {
	if !c.ia() || c.IA == nil || c.IA.RechercheWeb {
		return args
	}
	b, _ := os.ReadFile(fichierMCP)
	if !regexp.MustCompile(`mcp\.exa\.ai|tavily\.com|firecrawl\.dev`).Match(b) {
		args = ajouterValeurOption(args, "--mcp-config", configRechercheWeb)
	}
	return ajouterValeurOption(args, "--disallowedTools", "WebSearch")
}

// ajouterValeurOption: v given to the option opt of args (after the value it has when it is there, else at the end).
// After, never before: the pilot in native Windows turns the value that follows --mcp-config into a Windows path
// (argsNatifs), which must stay the project's file, not this one.
func ajouterValeurOption(args []string, opt, v string) []string {
	for i, a := range args {
		if a == opt {
			i = min(i+1, len(args)-1)
			out := append([]string{}, args[:i+1]...)
			out = append(out, v)
			return append(out, args[i+1:]...)
		}
	}
	return append(append([]string{}, args...), opt, v)
}

// prix: the fiche's prices for a model (its name with a [1m] suffix or without, else "*"); ok false when it has none.
func (f FicheIA) prix(m string) (PrixModele, bool) {
	sans := reSuffixeModele.ReplaceAllString(m, "")
	for _, k := range []string{m, sans, "*"} {
		if p, ok := f.Prix[k]; ok {
			return p, true
		}
	}
	return PrixModele{}, false
}

// prixMoyen: dollars per million tokens of the main model, three read for one written, to compare the services; nil
// without a price.
func (f *FicheIA) prixMoyen() *float64 {
	if f == nil {
		return nil
	}
	p, ok := f.prix(f.modele("sonnet"))
	if !ok {
		return nil
	}
	m := (3*p.Entree + p.Sortie) / 4
	return &m
}

// coutIA: what a run on an AI service cost, from its tokens and the fiche's prices (Claude Code's total_cost_usd uses
// Claude's prices): each model of modelUsage, else the whole usage at the balanced model's price. A fiche without
// prices keeps Claude Code's figure (Claude's models through OpenRouter or OpenCode); "*": 0 makes it free.
func coutIA(f *FicheIA, res map[string]any) float64 {
	if res == nil {
		return 0
	}
	if f == nil || len(f.Prix) == 0 { // no prices of its own: Claude Code's, for the models it knows (Claude's, on OpenRouter)
		c, _ := coutClaudeConnu(res)
		return c
	}
	n := func(m map[string]any, k string) float64 { x, _ := nombreJSON(m[k]); return x }
	cout := func(p PrixModele, entree, cacheLu, cacheEcrit, sortie float64) float64 {
		lu := p.Cache
		if lu == 0 {
			lu = p.Entree
		}
		return ((entree+cacheEcrit)*p.Entree + cacheLu*lu + sortie*p.Sortie) / 1e6
	}
	total, vu := 0.0, false
	for m, u := range dict(res["modelUsage"]) {
		d := dict(u)
		if p, ok := f.prix(m); ok && d != nil {
			total += cout(p, n(d, "inputTokens"), n(d, "cacheReadInputTokens"), n(d, "cacheCreationInputTokens"), n(d, "outputTokens"))
			vu = true
		}
	}
	if vu {
		return total
	}
	u := dict(res["usage"])
	if p, ok := f.prix(f.modele("sonnet")); ok && u != nil {
		return cout(p, n(u, "input_tokens"), n(u, "cache_read_input_tokens"), n(u, "cache_creation_input_tokens"), n(u, "output_tokens"))
	}
	return 0
}

// retenterPannesIA: the connections in trouble on a service set aside no longer: the next cycle tries them again
// (they stay red until one answers). Called after a cycle that ran on something else, never right after their own
// failure (a single cycle would then fail on them again and again).
func retenterPannesIA(kit string) {
	etats := lireEtatsConnexions(kit)
	for id := range lirePannes(kit) {
		if etats[id].Jusqua > time.Now().Unix() {
			marquerConnexion(kit, id, 0, 0, "", "")
		}
	}
}

// nomConnexionMessage: the connection's name for a message (its service's when it has none).
func nomConnexionMessage(c connexionClaude) string {
	if c.Nom != "" {
		return c.Nom
	}
	return c.nomService()
}

// coutClaudeConnu: Claude Code's total_cost_usd without what it priced for a model it does not know (costBasis
// "unknown": a service's model priced as Claude Opus); false when it knows none of the run's models. Its numbers read as
// json.Number or float64.
func coutClaudeConnu(res map[string]any) (float64, bool) {
	n := func(x any) float64 {
		if f, ok := x.(float64); ok {
			return f
		}
		f, _ := nombreJSON(x)
		return f
	}
	c, inconnu := n(res["total_cost_usd"]), false
	for _, u := range dict(res["modelUsage"]) {
		if d := dict(u); d != nil && d["costBasis"] == "unknown" {
			c, inconnu = c-n(d["costUSD"]), true
		}
	}
	if c < 1e-9 {
		return 0, !inconnu
	}
	return c, true
}

// coutIAJournal: what the run of the journal (stream-json) cost on the service of the fiche f.
func coutIAJournal(f *FicheIA, journal string) float64 {
	var res map[string]any
	for _, o := range lignesJSON(journal, 0) {
		if o["type"] == "result" {
			res = o
		}
	}
	return coutIA(f, res)
}

// modeleSelonEnv: a short run's model (Fix with Claude, Improve, a repair) for the connection already in this process's
// environment (appliquerConnexionProcessus): on an AI service, one of Claude's names becomes its level's alias.
func modeleSelonEnv(m string) string {
	if os.Getenv("ANTHROPIC_DEFAULT_SONNET_MODEL") != "" && os.Getenv("ANTHROPIC_AUTH_TOKEN") != "" {
		if n := niveauNomClaude(strings.TrimSpace(m)); n != "" {
			return n
		}
	}
	return m
}

// compterPannesIA: the AI connections of the list in trouble (a key refused or without credit, a fiche that cannot
// be used), the red on Settings; none read when the list has no AI connection.
func compterPannesIA(kit string) int {
	n, pannes := 0, map[string]PanneConnexion(nil)
	for _, c := range lireListeConnexions(kit) {
		if c.Type != modeConnexionIA {
			continue
		}
		if pannes == nil {
			pannes = lirePannes(kit)
		}
		if _, ko := pannes[c.ID]; ko {
			n++
		} else if f, ok := ficheIA(kit, c.Fiche); !ok || !f.utilisable() {
			n++
		}
	}
	return n
}
