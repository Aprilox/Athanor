package main

// How Athanor connects to Claude (Settings › AI › AI connections): the subscription (its token,
// CLAUDE_CODE_OAUTH_TOKEN) or an API key (ANTHROPIC_API_KEY, paid per use), chosen by CLAUDE_AUTH. Only the
// chosen one reaches Claude Code: with both set, Claude Code would take the API key and bill it. A third kind,
// another AI service (mode "ia", ia_connexion.go), points Claude Code at that service; it is never copied
// into .env, which keeps the first Claude connection on.
//
// The pilot reads the connection again at each cycle and every few seconds of its waits: a new token or a
// new key put in Settings (another account, a key with credit left) is used at once, the wait cut short.
//
// API mode: what each Claude Code run cost (its total_cost_usd) is written into the tool's
// logs/depenses.tsv. Each key of Settings' list has its own budget, counted on its own runs (connexions.go). A key
// that is only in .env (the terminal, no list) has .env's: API_BUDGET_USD, counted from API_BUDGET_SINCE;
// reporterBudgetAPI hands it to the list's keys.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	modeConnexionAbonnement = "subscription"
	modeConnexionAPI        = "api"
	modeConnexionIA         = "ia" // another AI service, described by its fiche (ia_fiches.go)
)

// the settings of the connection, in .env
var clesConnexionClaude = []string{"CLAUDE_AUTH", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "API_BUDGET_USD", "API_BUDGET_SINCE", "API_SPENT_USD", "API_STOP_USD"}

type connexionClaude struct {
	ID  string // its entry of Settings › AI › AI connections ("": .env's alone, connexions.go)
	Nom string // the name given to it there
	// saved in that list, not only read in .env
	Liste bool
	// its own limit there: a subscription's percent of any window, an API key's dollars counted from DepuisPropre
	SeuilPropre  int
	BudgetPropre float64
	DepuisPropre int64
	Mode         string            // subscription, api, ia
	Jeton        string            // the subscription's token
	Cle          string            // the API key (an AI service's key too)
	Fiche        string            // ia: the id of the service's fiche
	Roles        map[string]string // ia: the levels this project gives its roles on that service (cles_projet.go)
	IA           *FicheIA          // ia: that fiche as read when the connection was chosen (its Probleme set when it cannot be used)
	Budget       float64           // API mode: the most to spend, in dollars (0: no limit)
	Depuis       int64             // API mode: the spend counted from (Unix seconds; 0: from the first one written)
	Deja         float64           // API mode: what was spent already when the count started (Settings: Already spent)
	Arret        float64           // API mode: the automatic stop, in dollars spent (0: none; Overview › API spend)
	Chef         string            // ia: the model the session leads with, as the pilot gives it (its context: niveauSession)
}

func (c connexionClaude) api() bool { return c.Mode == modeConnexionAPI }

// duFichier: .env's own connection, not one of Settings' list: .env's budget is its budget.
func (c connexionClaude) duFichier() bool { return !c.Liste }

func (c connexionClaude) ia() bool { return c.Mode == modeConnexionIA }

// presente: something to connect with (the subscription can also be the sign-in of Claude Code itself,
// its .credentials.json: see the pilot's connexionPresente).
func (c connexionClaude) presente() bool {
	if c.ia() {
		return c.Cle != "" && c.IA != nil && c.IA.utilisable()
	}
	if c.api() {
		return c.Cle != ""
	}
	return c.Jeton != ""
}

// empreinte: what tells a change of connection (never shown, never written).
func (c connexionClaude) empreinte() string {
	s := c.Mode + "\x00" + c.Jeton + "\x00" + c.Cle
	if c.ia() && c.IA != nil { // the same key on a fiche changed (its address, its models) is another connection
		b, _ := json.Marshal(c.IA)
		s += "\x00" + c.Fiche + "\x00" + string(b)
	}
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

// nom: the connection, for the log and the screens.
func (c connexionClaude) nom() string {
	n := "subscription token"
	if c.api() {
		n = "API key"
	}
	if c.ia() {
		n = "key of " + c.nomService()
	}
	if c.Nom != "" {
		n += " «" + c.Nom + "»"
	}
	return n
}

// origineConnexion: the connection's variables as the process got them (before .env is read): what stands
// when .env says nothing (a token given in the environment).
func origineConnexion() map[string]string {
	o := map[string]string{}
	for _, k := range clesConnexionClaude {
		if v, ok := os.LookupEnv(k); ok {
			o[k] = v
		}
	}
	return o
}

// lireConnexionClaude: the connection of the tool's .env (else of origine).
func lireConnexionClaude(kit string, origine map[string]string) connexionClaude {
	return connexionDesLignes(LireEnv(filepath.Join(kit, ".env")), origine)
}

// connexionDesLignes: the connection of lines of .env already read (else of origine).
func connexionDesLignes(lignes []LigneEnv, origine map[string]string) connexionClaude {
	v := map[string]string{}
	for k, x := range origine {
		v[k] = x
	}
	for _, l := range lignes {
		for _, k := range clesConnexionClaude {
			if l.Cle == k && strings.TrimSpace(l.Valeur) != "" {
				v[k] = strings.TrimSpace(l.Valeur)
			}
		}
	}
	c := connexionClaude{Mode: modeConnexionAbonnement, Jeton: v["CLAUDE_CODE_OAUTH_TOKEN"], Cle: v["ANTHROPIC_API_KEY"]}
	if strings.EqualFold(v["CLAUDE_AUTH"], modeConnexionAPI) {
		c.Mode = modeConnexionAPI
	}
	c.Budget = lireMontant(v["API_BUDGET_USD"])
	c.Depuis, _ = strconv.ParseInt(v["API_BUDGET_SINCE"], 10, 64)
	c.Deja, c.Arret = lireMontant(v["API_SPENT_USD"]), lireMontant(v["API_STOP_USD"])
	return c
}

// lireMontant: "100", "100.50", "100,50 $", "$100": the amount; 0 when it is none.
func lireMontant(s string) float64 {
	s = strings.TrimSpace(strings.NewReplacer("$", "", "USD", "", "usd", "", " ", "", ",", ".").Replace(s))
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0
	}
	return f
}

// environnement: env with only the chosen connection (the other one taken out); an AI service's: its
// address, key and models instead (and Claude's own variables taken out with them).
func (c connexionClaude) environnement(env []string) []string {
	out := make([]string, 0, len(env)+1)
	ia := c.variablesIA()
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		if strings.EqualFold(k, "CLAUDE_CODE_OAUTH_TOKEN") || strings.EqualFold(k, "ANTHROPIC_API_KEY") {
			continue
		}
		if c.ia() && (variableIA(k) || ia[k] != "" && !envFicheAutorisee[k]) {
			continue
		}
		if c.ia() && envFicheAutorisee[k] {
			delete(ia, k) // the person's own setting wins over the fiche's
		}
		out = append(out, e)
	}
	if c.ia() {
		for _, k := range triCles(ia) {
			out = append(out, k+"="+ia[k])
		}
	} else if c.api() {
		if c.Cle != "" {
			out = append(out, "ANTHROPIC_API_KEY="+c.Cle)
		}
	} else if c.Jeton != "" {
		out = append(out, "CLAUDE_CODE_OAUTH_TOKEN="+c.Jeton)
	}
	return out
}

// appliquerConnexionProcessus: this process's environment with only the chosen connection (the short
// runs: chat, health, Fix with Claude; they read .env when they start): the first one on of Settings › AI ›
// Connections, the first not at its limit when the quota rules switch (connexions.go).
func appliquerConnexionProcessus(kit, dossier string, origine map[string]string) {
	bascule := basculeConnexions(filepath.Join(kit, "logs", "quota-arret.json"), kit, dossier)
	c := choisirConnexion(LireEnv(filepath.Join(kit, ".env")), kit, origine, connexionsPourIA(kit, dossier, iaSession), dossier, bascule, "").Connexion
	_ = os.Unsetenv("CLAUDE_CODE_OAUTH_TOKEN")
	_ = os.Unsetenv("ANTHROPIC_API_KEY")
	if c.ia() {
		for _, k := range variablesClaudeIA {
			_ = os.Unsetenv(k)
		}
		for k, v := range c.variablesIA() {
			if _, deja := os.LookupEnv(k); !deja || !envFicheAutorisee[k] {
				_ = os.Setenv(k, v)
			}
		}
	} else if c.api() {
		if c.Cle != "" {
			_ = os.Setenv("ANTHROPIC_API_KEY", c.Cle)
		}
	} else if c.Jeton != "" {
		_ = os.Setenv("CLAUDE_CODE_OAUTH_TOKEN", c.Jeton)
	}
}

// ----------------------------------------------------------------------------- the spend (API mode)

func fichierDepenses(kit string) string { return filepath.Join(kit, "logs", "depenses.tsv") }

var depensesMu sync.Mutex

// noterDepense: what a run of Claude Code cost (its total_cost_usd), with the connection it ran on (its mode,
// and its id in Settings › AI › AI connections: an API key's own budget counts its own runs).
func noterDepense(kit, mode, id string, cout float64, projet, origine string) {
	if cout <= 0 || math.IsNaN(cout) || math.IsInf(cout, 0) || kit == "" {
		return
	}
	propre := func(s string) string { return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(s) }
	depensesMu.Lock()
	defer depensesMu.Unlock()
	_ = os.MkdirAll(filepath.Join(kit, "logs"), 0o755)
	f, err := os.OpenFile(fichierDepenses(kit), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	if id != "" { // the connection's id after the five columns of before: a single connection writes the same line
		id = "\t" + propre(id)
	}
	_, _ = fmt.Fprintf(f, "%d\t%s\t%s\t%s\t%s%s\n", time.Now().Unix(), propre(mode), strconv.FormatFloat(cout, 'f', 4, 64), propre(projet), propre(origine), id)
}

// depenseAPI: the dollars spent in API mode since depuis (Unix seconds), and how many runs.
func depenseAPI(kit string, depuis int64) (float64, int) { return depenseSur(kit, "", depuis) }

// depenseSur: the same on the connection id alone ("": every Claude API key).
func depenseSur(kit, id string, depuis int64) (float64, int) {
	f, err := os.Open(fichierDepenses(kit))
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	total, n := 0.0, 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 4096), 1<<20)
	for sc.Scan() {
		ch := strings.Split(sc.Text(), "\t")
		if len(ch) < 3 || id == "" && ch[1] != modeConnexionAPI || id != "" && (len(ch) < 6 || ch[5] != id) {
			continue
		}
		t, err1 := strconv.ParseInt(ch[0], 10, 64)
		c, err2 := strconv.ParseFloat(ch[2], 64)
		if err1 != nil || err2 != nil || t < depuis || c <= 0 {
			continue
		}
		total += c
		n++
	}
	return math.Round(total*100) / 100, n
}

// EtatDepense: Overview › API spend (in place of the subscription's quota in API mode).
type EtatDepense struct {
	Depense      float64 `json:"depense"`          // dollars: what was spent already, and what was counted since Depuis
	Deja         float64 `json:"deja,omitempty"`   // of which spent before the count (Settings: Already spent)
	Budget       float64 `json:"budget,omitempty"` // the account's credit, the most to spend (0: no limit)
	Arret        float64 `json:"arret,omitempty"`  // the automatic stop after the cycle, in dollars spent (0: none)
	Depuis       int64   `json:"depuis,omitempty"`
	Runs         int     `json:"runs"`
	Atteint      bool    `json:"atteint,omitempty"`
	ArretAtteint bool    `json:"arret_atteint,omitempty"`
	Cle          bool    `json:"cle"`          // an API key is set
	ID           string  `json:"id,omitempty"` // that key in Settings' list, and its name there
	Nom          string  `json:"nom,omitempty"`
}

// depenseTotale: what was spent on this key since its count started (.env's: and what was spent already).
func depenseTotale(kit string, c connexionClaude) (float64, int) {
	if !c.duFichier() {
		return depenseSur(kit, c.ID, c.DepuisPropre)
	}
	d, n := depenseAPI(kit, c.Depuis)
	return math.Round((c.Deja+d)*100) / 100, n
}

func etatDepense(kit string, c connexionClaude) *EtatDepense {
	if !c.api() {
		return nil
	}
	d, n := depenseTotale(kit, c)
	if !c.duFichier() {
		return &EtatDepense{Depense: d, Budget: c.BudgetPropre, Arret: c.Arret, Depuis: c.DepuisPropre, Runs: n, ID: c.ID, Nom: c.Nom,
			Atteint: budgetPropreAtteint(kit, c), ArretAtteint: c.Arret > 0 && d >= c.Arret, Cle: c.Cle != ""}
	}
	return &EtatDepense{Depense: d, Deja: c.Deja, Budget: c.Budget, Arret: c.Arret, Depuis: c.Depuis, Runs: n,
		Atteint: c.Budget > 0 && d >= c.Budget, ArretAtteint: c.Arret > 0 && d >= c.Arret, Cle: c.Cle != ""}
}

// budgetAtteint: .env's own API key with .env's budget, and it is spent (the dollars spent).
func budgetAtteint(kit string, c connexionClaude) (bool, float64) {
	if !c.api() || c.Budget <= 0 || !c.duFichier() {
		return false, 0
	}
	d, _ := depenseTotale(kit, c)
	return d >= c.Budget, d
}

// arretDepenseAtteint: API mode with an automatic stop, and the spend reached it (the dollars spent).
func arretDepenseAtteint(kit string, c connexionClaude) (bool, float64) {
	if !c.api() || c.Arret <= 0 {
		return false, 0
	}
	d, _ := depenseTotale(kit, c)
	return d >= c.Arret, d
}

// kitConnexion: the tool folder whose .env this process read (chargerEnvKit, chargerEnvSante): where the
// short runs of Claude (health, Fix with Claude, Improve) write what they cost; projetConnexion, the project they ran
// for (its own connections, "" Settings')
var kitConnexion, projetConnexion string

// reponseJSONClaude: what "claude -p … --output-format json" printed: the answer, what it cost, whether
// Claude Code calls it an error; the raw output as the answer when it is not that JSON.
func reponseJSONClaude(sortie string) (texte string, cout float64, erreur bool) {
	lignes := strings.Split(strings.TrimSpace(sortie), "\n")
	for i := len(lignes) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lignes[i])
		if !strings.HasPrefix(l, "{") {
			continue
		}
		var v struct {
			Type   string  `json:"type"`
			Result *string `json:"result"`
			Cout   float64 `json:"total_cost_usd"`
			Erreur bool    `json:"is_error"`
		}
		if json.Unmarshal([]byte(l), &v) == nil && (v.Type == "result" || v.Result != nil) {
			if v.Result != nil {
				texte = *v.Result
			}
			return texte, v.Cout, v.Erreur
		}
	}
	return sortie, 0, false
}

// noterDepenseCourte: what a short run of Claude cost (the health check, Fix with Claude, Improve).
func noterDepenseCourte(sortie, origine string) {
	if kitConnexion == "" {
		return
	}
	res := resultatJSONClaude(sortie)
	c := connexionCourante(kitConnexion, projetConnexion)
	cout, _ := nombreJSON(res["total_cost_usd"])
	if c.ia() { // Claude Code counts with Claude's prices: the service's, from its fiche (as a cycle's)
		cout = coutIA(c.IA, res)
	}
	if cout > 0 {
		noterDepense(kitConnexion, c.Mode, c.ID, cout, "", origine)
	}
}

// resultatJSONClaude: the last result object of claude -p's JSON output (nil when none).
func resultatJSONClaude(sortie string) map[string]any {
	lignes := strings.Split(strings.TrimSpace(sortie), "\n")
	for i := len(lignes) - 1; i >= 0; i-- {
		var m map[string]any
		d := json.NewDecoder(strings.NewReader(strings.TrimSpace(lignes[i])))
		d.UseNumber() // nombreJSON, coutIA
		if d.Decode(&m) == nil && m["type"] == "result" {
			return m
		}
	}
	return nil
}

// coutJournalClaude: the total_cost_usd of the last result of a stream-json log (0 when none).
func coutJournalClaude(chemin string) float64 {
	cout := 0.0
	for _, o := range lignesJSON(chemin, 0) {
		if o["type"] == "result" {
			if c, ok := nombreJSON(o["total_cost_usd"]); ok {
				cout = c
			}
		}
	}
	return cout
}

// reglagesConnexionEnregistres: what saving Settings adds: a new API key, a first budget, or what is spent
// already, starts the count again (a new key is new credit; a first budget is the credit left from now on;
// "already spent" is the spend at this moment). A budget raised later keeps the count (credit added:
// Overview › API spend › Count again from now, when wanted).
func reglagesConnexionEnregistres(kit string, valeurs map[string]string) {
	avant := lireConnexionClaude(kit, nil)
	nouvelleCle := false
	if v, ok := valeurs["ANTHROPIC_API_KEY"]; ok && strings.TrimSpace(v) != "" && strings.TrimSpace(v) != avant.Cle {
		nouvelleCle = true
	}
	premierBudget := false
	if v, ok := valeurs["API_BUDGET_USD"]; ok && lireMontant(v) > 0 && avant.Depuis == 0 {
		premierBudget = true
	}
	nouveauDeja := false
	if v, ok := valeurs["API_SPENT_USD"]; ok && lireMontant(v) != avant.Deja {
		nouveauDeja = true
	}
	if nouvelleCle || premierBudget || nouveauDeja {
		valeurs["API_BUDGET_SINCE"] = strconv.FormatInt(time.Now().Unix(), 10)
	}
}

func init() {
	enregistrerCommande("spend", "spend [KIT] [zero | stop DOLLARS | stop off]: the connection to Claude (subscription or API key) and, in API mode, the spend against the budget; zero counts it again from now, stop sets the automatic stop after the cycle", lancerDepense)
}

// lancerDepense: athanor spend [KIT] [zero | stop DOLLARS | stop off] (the terminal's Overview › API
// spend).
func lancerDepense(args []string) int {
	zero := false
	kit, arret := "", ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "zero" || a == "--zero":
			zero = true
		case a == "stop" || a == "--stop":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "usage: athanor spend [KIT] stop DOLLARS|off")
				return 2
			}
			i++
			arret = args[i]
		case len(a) > 1 && a[0] == '-' || kit != "":
			return argInconnu("spend", a)
		default:
			kit = a
		}
	}
	if kit == "" {
		if exe, err := os.Executable(); err == nil {
			kit = filepath.Dir(exe)
		}
	}
	kit = abspathOS(cheminNatifPilote(kit))
	if !existeP(filepath.Join(kit, ".env")) {
		fmt.Fprintln(os.Stderr, "No settings in "+kit+" (.env): athanor configure, or Settings in the app.")
		return 1
	}
	c := connexionCourante(kit, "")
	if zero {
		err := EcrireEnv(filepath.Join(kit, ".env"), valeursCompterDepense())
		if l := lireListeConnexions(kit); err == nil && !c.duFichier() {
			for i := range l {
				if l[i].ID == c.ID {
					l[i].BudgetDepuis = time.Now().Unix()
				}
			}
			if err = ecrireConnexions(kit, l); err == nil {
				marquerConnexion(kit, c.ID, 0, 0, "", "")
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("API spend counted again from now.")
	}
	if arret != "" {
		v := ""
		if arret != "off" && arret != "0" {
			if lireMontant(arret) <= 0 {
				fmt.Fprintln(os.Stderr, "athanor spend stop: an amount in dollars (80, 80.50), or off")
				return 2
			}
			v = strconv.FormatFloat(lireMontant(arret), 'f', -1, 64)
		}
		if err := EcrireEnv(filepath.Join(kit, ".env"), map[string]string{"API_STOP_USD": v}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if v == "" {
			fmt.Println("Automatic stop on the API spend: off.")
		} else {
			fmt.Printf("Automatic stop on the API spend: after the cycle that reaches %s $.\n", v)
		}
	}
	c = connexionCourante(kit, "")
	if !c.api() {
		etat := "token set"
		if c.Jeton == "" {
			etat = "no token in .env (Claude Code's own sign-in, if any)"
		}
		fmt.Printf("Connection: Claude subscription (%s). The quota is the plan's: Overview › Subscription quota.\n", etat)
		return 0
	}
	if c.Cle == "" {
		fmt.Println("Connection: API key (paid per use), but no key is set: ANTHROPIC_API_KEY in Settings.")
	} else {
		fmt.Println("Connection: " + c.nom() + " (paid per use).")
	}
	e := etatDepense(kit, c)
	d, n := e.Depense, e.Runs
	ou := "API_BUDGET_USD"
	if !c.duFichier() {
		ou = "Settings › AI › AI connections"
	}
	depuis := "since Athanor 2.49"
	if e.Depuis > 0 {
		depuis = "since " + time.Unix(e.Depuis, 0).Format("2006-01-02 15:04")
	}
	if e.Budget > 0 {
		fmt.Printf("Spent: %.2f $ of %.2f $ (%.0f %%), %.2f $ left, %s, %d runs of Claude.\n", d, e.Budget, math.Min(100, d/e.Budget*100), math.Max(0, e.Budget-d), depuis, n)
		if e.Atteint {
			fmt.Println("Budget spent: the pilot waits (raise it: " + ou + ", count again with: athanor spend zero, or put another key).")
		}
	} else {
		fmt.Printf("Spent: %.2f $, %s, %d runs of Claude (no budget: %s).\n", d, depuis, n, ou)
	}
	if e.Deja > 0 {
		fmt.Printf("Of which %.2f $ spent already when the count started (API_SPENT_USD).\n", e.Deja)
	}
	if c.Arret > 0 {
		fmt.Printf("Automatic stop: after the cycle that reaches %.2f $", c.Arret)
		if d >= c.Arret {
			fmt.Print(" (reached: the pilot does not start another cycle)")
		}
		fmt.Println(".")
	}
	return 0
}

// valeursCompterDepense: the spend counted again from 0, now (credit added).
func valeursCompterDepense() map[string]string {
	return map[string]string{"API_BUDGET_SINCE": strconv.FormatInt(time.Now().Unix(), 10), "API_SPENT_USD": ""}
}
