package main

// Several connections to Claude (Settings › AI › AI connections): subscriptions and API keys, each with a name, on
// or off, in an order of priority. They live in the tool folder's .env.connexions (0600; a ".env.*" name, so the
// guards keep it from Claude like .env). The first one on is copied into .env (CLAUDE_AUTH and its token or key):
// everything that reads .env (the chat, health, the terminal, configurer) goes on with it.
//
// A quota rule whose action is "bascule" (quota.go) makes the pilots skip a connection at its limit: at the threshold
// at the end of the cycle, at Claude's own refusal at once, until that window starts again (logs/connexions-etat.json,
// shared by every pilot: the quota is the account's). All of them at their limit: the pilot pauses until the first
// one is back. Without such a rule, Claude's refusal alone switches (a quota full; a threshold marked by another
// project's rule counts only where this project's own limit is as low); a single connection: always that one.

import (
	"cmp"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type ConnexionClaude struct {
	ID     string `json:"id"`
	Nom    string `json:"nom"`
	Type   string `json:"type"` // subscription, api, ia
	Secret string `json:"secret"`
	Fiche  string `json:"fiche,omitempty"` // ia: the AI service's fiche (ia_fiches.go)
	// ia: this key's own models (opus, sonnet, haiku), over its fiche's; only those that differ (ficheConnexion)
	Modeles map[string]string `json:"modeles,omitempty"`
	// ia: the most context, in tokens, of its model for each level, over its fiche's window (contextesDeLaCle)
	Contextes map[string]int `json:"contextes,omitempty"`
	Actif     bool           `json:"actif"`
	// its own limit (0: none): a subscription's percent of any window, an API key's dollars spent on it since
	// BudgetDepuis (set when the budget is first given, and by Count again from now)
	Seuil        int     `json:"seuil,omitempty"`
	Budget       float64 `json:"budget,omitempty"`
	BudgetDepuis int64   `json:"budget_depuis,omitempty"`
}

// limitePropre: a connection with a limit of its own: it switches to the next one at it, whatever the rules say.
func (c ConnexionClaude) limitePropre() bool { return c.Seuil > 0 || c.Budget > 0 }

// limitesPropres: a connection of the list has its own limit (the pilots switch connections then).
func limitesPropres(kit string) bool {
	return slices.ContainsFunc(lireListeConnexions(kit), ConnexionClaude.limitePropre)
}

// depenseConnexion: the dollars spent on the connection id since depuis (Unix seconds), from logs/depenses.tsv.
func depenseConnexion(kit, id string, depuis int64) float64 {
	if id == "" {
		return 0
	}
	d, _ := depenseSur(kit, id, depuis)
	return d
}

// budgetPropreAtteint: an API key's own budget spent.
func budgetPropreAtteint(kit string, c connexionClaude) bool {
	return (c.api() || c.ia()) && c.BudgetPropre > 0 && depenseConnexion(kit, c.ID, c.DepuisPropre) >= c.BudgetPropre
}

// EtatConnexion: a connection at its limit until Jusqua (Unix seconds), and why. Seuil and Fenetre: the percent of the
// window (five_hour, seven_day, modele) that marked it: a project whose own limit there is higher, or none, goes on with
// it; 0, Claude's refusal (Fenetre: the window as Claude Code names it, when known) or a spent budget: for every project.
type EtatConnexion struct {
	Jusqua  int64  `json:"jusqua"`
	Raison  string `json:"raison"`
	Seuil   int    `json:"seuil,omitempty"`
	Fenetre string `json:"fenetre,omitempty"`
}

var reIDConnexion = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

func fichierConnexions(kit string) string { return filepath.Join(kit, ".env.connexions") }
func fichierEtatsConnexions(kit string) string {
	return filepath.Join(kit, "logs", "connexions-etat.json")
}

// lireListeConnexions: the list saved in Settings (nil when there is none yet).
func lireListeConnexions(kit string) []ConnexionClaude {
	var d struct {
		Liste []ConnexionClaude `json:"liste"`
	}
	lireJSONFichier(fichierConnexions(kit), &d)
	var l []ConnexionClaude
	for _, c := range d.Liste {
		if reIDConnexion.MatchString(c.ID) && (c.Type == modeConnexionAbonnement || c.Type == modeConnexionAPI || c.Type == modeConnexionIA && reIDFiche.MatchString(c.Fiche)) && c.Secret != "" {
			l = append(l, c)
		}
	}
	return l
}

// secretChoisi: the token or the key the connection uses (the other one of .env stays unused).
func (c connexionClaude) secretChoisi() string {
	if c.api() || c.ia() {
		return c.Cle
	}
	return c.Jeton
}

// connexionsEffectives: the list, with .env's own connection on top when .env holds one that is not the list's first
// on (put by the terminal, configurer or an older Athanor): it is never lost, and it is what the user chose last. No
// list: .env's connection alone (nil when .env has none either: Claude Code's own sign-in).
func connexionsEffectivesLignes(lignes []LigneEnv, kit string, origine map[string]string) []ConnexionClaude {
	l, env := lireListeConnexions(kit), connexionDesLignes(lignes, origine)
	if !env.presente() {
		return l
	}
	for _, x := range l {
		if x.Actif && x.Type != modeConnexionIA { // .env holds the first Claude connection on (ecrireConnexions)
			if x.Type == env.Mode && x.Secret == env.secretChoisi() {
				return l
			}
			break
		}
	}
	return append([]ConnexionClaude{{ID: "env-" + env.empreinte(), Type: env.Mode, Secret: env.secretChoisi(), Actif: true}}, l...)
}

func connexionsEffectives(kit string, origine map[string]string) []ConnexionClaude {
	return connexionsEffectivesLignes(LireEnv(filepath.Join(kit, ".env")), kit, origine)
}

func lireEtatsConnexions(kit string) map[string]EtatConnexion {
	m := map[string]EtatConnexion{}
	lireJSONFichier(fichierEtatsConnexions(kit), &m)
	return m
}

// marquerConnexion: the connection id at its limit until jusqua (0: free again).
// shortcut: two pilots writing at the same instant keep one of the two marks; the other one is marked again at its
// next check (within a cycle). A lock file if it is ever seen.
func marquerConnexion(kit, id string, jusqua int64, seuil int, fenetre, raison string) {
	m := lireEtatsConnexions(kit)
	for k, e := range m {
		if e.Jusqua <= time.Now().Unix() {
			delete(m, k) // past: forgotten
		}
	}
	if jusqua > time.Now().Unix() {
		m[id] = EtatConnexion{Jusqua: jusqua, Raison: raison, Seuil: seuil, Fenetre: fenetre}
	} else {
		delete(m, id)
	}
	_ = ecrireJSONFichier(fichierEtatsConnexions(kit), m, 0o644)
}

// ChoixConnexion: the connection a run of Claude uses. ALimite: every connection allowed is at its limit (the
// current one is kept), Reprise: the earliest of their resets (0: unknown, an API budget spent).
type ChoixConnexion struct {
	Connexion connexionClaude
	ALimite   bool
	Reprise   int64
}

// connexionsPermises: the connections a project uses: the ones it ticked, in its own order, none when they are all gone
// (never one it did not choose, cles_projet.go); permises nil, outside the projects: the ones on, in Settings' order.
func connexionsPermises(l []ConnexionClaude, permises []string) []ConnexionClaude {
	var out []ConnexionClaude
	for _, id := range permises {
		if i := slices.IndexFunc(l, func(c ConnexionClaude) bool { return c.ID == id }); i >= 0 && !slices.ContainsFunc(out, func(c ConnexionClaude) bool { return c.ID == id }) {
			out = append(out, l[i])
		}
	}
	if permises != nil {
		return out
	}
	for _, c := range l {
		if c.Actif {
			out = append(out, c)
		}
	}
	return out
}

// choisirConnexion: the first connection of connexionsPermises (permises: the project's choice, nil: none), in the smart
// quota's order when the project uses it (quota_intelligent.go); with bascule
// (the rules switch, or a connection has its own limit), the first not at its limit (an API key: its own budget
// spent). dossier: the project whose own limits apply ("": Settings').
// actuel: the id the pilot runs on, kept when all of them are at their limit.
func choisirConnexion(lignes []LigneEnv, kit string, origine map[string]string, permises []string, dossier string, bascule bool, actuel string) ChoixConnexion {
	base := connexionDesLignes(lignes, origine)
	sauvees := lireListeConnexions(kit)
	if len(sauvees) == 0 {
		return ChoixConnexion{Connexion: base} // no list yet: .env's connection, as with a single one
	}
	tous := connexionsEffectivesLignes(lignes, kit, origine)
	l := connexionsPermises(tous, permises)
	// telephone.go: the API key given from the phone until the subscriptions are back, after the project's own
	if id := cleApiTemporaire(kit, dossier, time.Now().Unix()); id != "" && !slices.ContainsFunc(l, func(c ConnexionClaude) bool { return c.ID == id }) {
		if i := slices.IndexFunc(tous, func(c ConnexionClaude) bool { return c.ID == id && c.Type == modeConnexionAPI }); i >= 0 {
			l = append(l, tous[i])
		}
	}
	if len(l) == 0 { // no key chosen: none, as asked
		base.Jeton, base.Cle = "", ""
		return ChoixConnexion{Connexion: base}
	}
	if cles := clesIntelligentes(kit, dossier, l); len(cles) > 0 { // quota_intelligent.go
		l = ordreIntelligent(l, cles, quotasParConnexion(kit, projetsQuotas(dossier)), time.Now().Unix())
	}
	avec := func(c ConnexionClaude) connexionClaude {
		x := base
		x.Liste = slices.ContainsFunc(sauvees, func(s ConnexionClaude) bool { return s.ID == c.ID })
		x.ID, x.Nom, x.Mode, x.Jeton, x.Cle = c.ID, c.Nom, c.Type, "", ""
		x.SeuilPropre, x.BudgetPropre, x.DepuisPropre = c.Seuil, c.Budget, c.BudgetDepuis
		if c.Type == modeConnexionIA {
			x.Cle, x.Fiche, x.IA, x.Roles = c.Secret, c.Fiche, ficheConnexion(kit, c), modelesRoles(dossier, c.Fiche)
		} else if c.Type == modeConnexionAPI {
			x.Cle = c.Secret
		} else {
			x.Jeton = c.Secret
		}
		return x
	}
	if !bascule && !slices.ContainsFunc(l, ConnexionClaude.limitePropre) {
		return ChoixConnexion{Connexion: avec(l[0])}
	}
	etats, maintenant := lireEtatsConnexions(kit), time.Now().Unix()
	garde, reprise := l[0], int64(0)
	for _, c := range l {
		x := avec(c)
		// a mark at a lower percent than this project's own limit there (or where it has none) is not its limit
		if e := etats[c.ID]; e.Jusqua > maintenant && marqueApplique(e, reglesConnexion(filepath.Join(kit, "logs", "quota-arret.json"), dossier, c.ID, c.Seuil)) {
			if reprise == 0 || e.Jusqua < reprise {
				reprise = e.Jusqua
			}
		} else if a, _ := budgetAtteint(kit, x); !a && !budgetPropreAtteint(kit, x) && (!x.ia() || x.presente()) {
			return ChoixConnexion{Connexion: x} // (an AI service whose fiche cannot be used waits like one at its limit)
		}
		if c.ID == actuel {
			garde = c
		}
	}
	return ChoixConnexion{Connexion: avec(garde), ALimite: true, Reprise: reprise}
}

// basculeDesRegles: rules that switch connections at a limit (one window's is enough).
func basculeDesRegles(r map[string]regleSeuil) bool {
	for _, x := range r {
		if x.action == "bascule" {
			return true
		}
	}
	return false
}

// marqueApplique: a connection's mark at its limit stops a run on it under these limits: Claude's refusal or a spent
// budget (no percent) always; a percent reached, when these limits have one there at or below it.
func marqueApplique(e EtatConnexion, regles map[string]regleSeuil) bool {
	if e.Seuil == 0 || e.Fenetre == "" {
		return true
	}
	r, ok := regles[e.Fenetre]
	return ok && r.seuil <= float64(e.Seuil)
}

// ----------------------------------------------------------------------------- each connection's own quota

// fichierConnexionsCycles: in a project's logs/, which connection ran each cycle (the cycle's log name without
// .jsonl → its id): the quota a log reports is that connection's.
func fichierConnexionsCycles(dossierLogs string) string {
	return filepath.Join(dossierLogs, "connexions.json")
}

// cleCycle: a cycle log's key there: its name without .jsonl, a parallel worker's under its lead's.
func cleCycle(journal string) string {
	n := strings.TrimSuffix(filepath.Base(journal), ".jsonl")
	if o := OuvrierDe(journal); o != "" {
		n = strings.TrimSuffix(n, "-"+o)
	}
	return n
}

// connexionDuJournal: the connection a log ran on, from its folder's connexions.json: a worker's own when it was not its
// lead's.
func connexionDuJournal(cycles map[string]string, journal string) string {
	return cmp.Or(cycles[strings.TrimSuffix(filepath.Base(journal), ".jsonl")], cycles[cleCycle(journal)])
}

// noterConnexionCycle: the pilot starts a cycle on the connection id (nothing without a list: a single connection).
func noterConnexionCycle(journal, id string) { noterConnexionJournal(journal, cleCycle(journal), id) }

func noterConnexionJournal(journal, cle, id string) {
	if id == "" {
		return
	}
	f := fichierConnexionsCycles(filepath.Dir(journal))
	m := map[string]string{}
	lireJSONFichier(f, &m)
	m[cle] = id
	if len(m) > 2*maxJournauxCycle { // the logs purged long ago: forgotten (their names sort by date)
		cles := slices.Sorted(maps.Keys(m))
		for _, k := range cles[:len(m)-2*maxJournauxCycle] {
			delete(m, k)
		}
	}
	_ = ecrireJSONFichier(f, m, 0o644)
}

var (
	quotasConnMu    sync.Mutex
	quotasConnCache = map[string]quotasLus{} // by the projects read (3.5.10: the app reads a single project's too)
)

type quotasLus struct {
	quand  time.Time
	quotas map[string]*EtatQuota
}

// fichierSondeQuota: a subscription's quota asked by Settings › AI › Refresh (athanor quota sonde): Claude Code's
// rate_limit_event of a tiny session on it.
func fichierSondeQuota(kit, id string) string {
	return filepath.Join(kit, "logs", "quota-sondes", id+".jsonl")
}

// oublierQuotasConnexions: the next read looks at the logs again (a Refresh just wrote its reports).
func oublierQuotasConnexions() {
	quotasConnMu.Lock()
	clear(quotasConnCache)
	quotasConnMu.Unlock()
}

// quotasParConnexion: each connection's latest quota report (connection id → quota), from the newest cycle logs of
// these projects and the Refresh of Settings › AI, the newest of the two; cached a few seconds like quotaActuel.
func quotasParConnexion(kit string, projets []Projet) map[string]*EtatQuota {
	quotasConnMu.Lock()
	defer quotasConnMu.Unlock()
	cle := kit
	for _, p := range projets {
		cle += "\n" + p.Dossier
	}
	if c, ok := quotasConnCache[cle]; ok && time.Since(c.quand) < 8*time.Second {
		return c.quotas
	}
	out, cycles := map[string]*EtatQuota{}, map[string]map[string]string{}
	for i, j := range journauxCycleRecents(projets) {
		if i >= 60 { // a connection with no cycle among the last 60 has no recent report
			break
		}
		d := filepath.Dir(j.chemin)
		if cycles[d] == nil {
			m := map[string]string{}
			lireJSONFichier(fichierConnexionsCycles(d), &m)
			cycles[d] = m
		}
		if id := connexionDuJournal(cycles[d], j.chemin); id != "" && out[id] == nil {
			if q := quotaDuJournal(j.chemin); q != nil {
				q.Lu = j.date.Unix()
				out[id] = q
			}
		}
	}
	sondes, _ := filepath.Glob(fichierSondeQuota(kit, "*"))
	for _, f := range sondes {
		id := strings.TrimSuffix(filepath.Base(f), ".jsonl")
		if st, err := os.Stat(f); err == nil && (out[id] == nil || st.ModTime().Unix() > out[id].Lu) {
			if q := quotaDuJournal(f); q != nil {
				q.Lu = st.ModTime().Unix()
				out[id] = q
			}
		}
	}
	quotasConnCache[cle] = quotasLus{time.Now(), out}
	return out
}

// QuotaConnexion: Overview › Subscription quota, one per connection of the project when there are several (5.2.0: its API
// keys and AI services too, with what was spent on each and when this project last ran on it).
type QuotaConnexion struct {
	ID       string     `json:"id"`
	Nom      string     `json:"nom"`
	Utilisee bool       `json:"utilisee,omitempty"`
	Jusqua   int64      `json:"jusqua,omitempty"`
	Quota    *EtatQuota `json:"quota,omitempty"`
	// Settings' limits of this connection (the Overview's Auto stop of its block changes them)
	Regles  map[string]RegleQuota `json:"regles"`
	Ordre   int                   `json:"ordre,omitempty"`   // the smart quota on in Settings: its turn among the keys that play it (1: first)
	Type    string                `json:"type,omitempty"`    // "" a subscription, else an API key or an AI service: what follows
	Depense float64               `json:"depense,omitempty"` // dollars, by every project, since its count started
	Budget  float64               `json:"budget,omitempty"`
	Dernier int64                 `json:"dernier,omitempty"` // when this project last started a cycle on it (0: never, in the cycles kept)
}

// derniereFois: when the project last started a cycle on that connection (Unix seconds, 0: none among the cycles kept).
func derniereFois(cycles map[string]string, id string) int64 {
	dernier := ""
	for k, x := range cycles { // "cycle-20261227-111138-0057": the names sort by date
		if x == id && k > dernier {
			dernier = k
		}
	}
	if len(dernier) < 21 {
		return 0
	}
	t, err := time.ParseInLocation("20060102-150405", dernier[6:21], time.Local)
	if err != nil {
		return 0
	}
	return t.Unix()
}

// quotasConnexions: dossier, the project shown ("": none), whose own connections give the list and the order (3.5.11: a
// key it left out is not shown, unless its cycle still runs on it); enService, the connection it runs on (3.5.10: never
// Settings' choice, which may be one the project left out).
func (s *Serveur) quotasConnexions(projets []Projet, dossier, enService string) []QuotaConnexion {
	kit := s.kitCourant().Racine
	permises := connexionsPermises(connexionsEffectives(kit, nil), clesProjet(dossier))
	cycles := map[string]string{}
	if dossier != "" {
		lireJSONFichier(fichierConnexionsCycles(Projet{Dossier: dossier}.LogsDir()), &cycles)
	}
	var l []QuotaConnexion
	for _, c := range s.vueConnexions(false) {
		if c.ID != enService && !slices.ContainsFunc(permises, func(x ConnexionClaude) bool { return x.ID == c.ID }) {
			continue
		}
		q := QuotaConnexion{ID: c.ID, Nom: c.Nom, Utilisee: c.ID == enService, Jusqua: c.Jusqua}
		if c.Type == modeConnexionAbonnement {
			q.Regles = versRegles(reglesConnexion(fichierReglesQuota(s.kitCourant()), dossier, c.ID, c.Seuil))
		} else {
			q.Type, q.Depense, q.Budget, q.Dernier = c.Type, c.Depense, c.Budget, derniereFois(cycles, c.ID)
		}
		l = append(l, q)
	}
	if len(l) < 2 {
		return nil // a single connection: the Overview's quota is its own
	}
	q := quotasParConnexion(kit, projets)
	ordre := map[string]int{}
	if cles := clesIntelligentes(kit, dossier, permises); len(cles) > 0 {
		for _, c := range ordreIntelligent(permises, cles, q, time.Now().Unix()) {
			if cles[c.ID] {
				ordre[c.ID] = len(ordre) + 1
			}
		}
	}
	for i := range l {
		l[i].Quota, l[i].Ordre = q[l[i].ID], ordre[l[i].ID]
	}
	return l
}

// apiConnexionsQuotas: POST /api/connexions/quotas, Settings › AI › Refresh: every subscription's quota asked now
// (a tiny Haiku session on each, at the same time), then the list with them.
func (s *Serveur) apiConnexionsQuotas(w http.ResponseWriter, r *http.Request) {
	k := s.kitCourant()
	var wg sync.WaitGroup
	var mu sync.Mutex
	echecs := []string{}
	for _, c := range s.vueConnexions(false) {
		if c.Type == modeConnexionAbonnement {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := executerKitArgs(k, 2*time.Minute, "quota", "probe", c.ID); err != nil {
					mu.Lock()
					echecs = append(echecs, cmp.Or(c.Nom, c.ID)+": "+court(err.Error(), 200))
					mu.Unlock()
				}
			}()
		}
	}
	wg.Wait()
	oublierQuotasConnexions()
	cle := "Quotas refreshed."
	if len(echecs) > 0 { // the others are shown; this one says why it could not be read (not signed in, no network…)
		cle = "Some quotas could not be read: {0}"
	}
	s.ecrireJSON(w, map[string]any{"message_key": cle, "args": []string{strings.Join(echecs, " · ")}, "liste": s.vueConnexions(false)})
}

// ----------------------------------------------------------------------------- Settings › AI › AI connections

// ConnexionVue: a connection as the page shows it: never its secret, its last 4 characters.
type ConnexionVue struct {
	ID       string  `json:"id"`
	Nom      string  `json:"nom"`
	Type     string  `json:"type"`
	Apercu   string  `json:"apercu"`
	Actif    bool    `json:"actif"`
	Fichier  bool    `json:"fichier,omitempty"` // .env's own (changed outside this list)
	Jusqua   int64   `json:"jusqua,omitempty"`
	Raison   string  `json:"raison,omitempty"`
	Utilisee bool    `json:"utilisee,omitempty"` // the one a run of Claude would take now
	Seuil    int     `json:"seuil,omitempty"`
	Budget   float64 `json:"budget,omitempty"`
	Depense  float64 `json:"depense,omitempty"` // an API key: spent on it since its budget's count started
	// a subscription: its latest quota (a cycle that ran on it, or Refresh)
	Quota *EtatQuota `json:"quota,omitempty"`
	// an AI service: its fiche, and what went wrong on it last (cleared once it answers again)
	Service   *VueService       `json:"service,omitempty"`
	Panne     *PanneConnexion   `json:"panne,omitempty"`
	Modeles   map[string]string `json:"modeles,omitempty"`   // its own models, over its service's (Service.Modeles)
	Contextes map[string]int    `json:"contextes,omitempty"` // its models' own context, over its service's (Service.Contextes)
	SansCle   bool              `json:"sans_cle,omitempty"`  // a server of yours, added with no key
	Projets   []string          `json:"projets,omitempty"`   // the projects that use it
	Prix      *float64          `json:"prix,omitempty"`      // an AI service: dollars per million tokens of its main model (prixMoyen)
}

// vueConnexions: the list, each secret's end only (montrer: whole, for apiSecrets).
func (s *Serveur) vueConnexions(montrer bool) []ConnexionVue {
	kit := s.kitCourant().Racine
	lignes := LireEnv(filepath.Join(kit, ".env"))
	choix := choisirConnexion(lignes, kit, nil, nil, "", basculeConnexions(fichierReglesQuota(s.kitCourant()), kit, ""), "")
	etats, maintenant, sauvee := lireEtatsConnexions(kit), time.Now().Unix(), lireListeConnexions(kit)
	s.mu.Lock()
	projets := append([]Projet{}, s.config.Projets...)
	s.mu.Unlock()
	quotas, pannes := quotasParConnexion(kit, projets), lirePannes(kit)
	l, reglages := []ConnexionVue{}, lireReglagesProjets()
	for _, c := range connexionsEffectivesLignes(lignes, kit, nil) {
		v := ConnexionVue{ID: c.ID, Nom: c.Nom, Type: c.Type, Actif: c.Actif,
			Fichier:  len(sauvee) > 0 && !slices.ContainsFunc(sauvee, func(x ConnexionClaude) bool { return x.ID == c.ID }),
			Utilisee: c.Actif && c.Type == choix.Connexion.Mode && c.Secret == choix.Connexion.secretChoisi()}
		if n := utf8.RuneCountInString(c.Secret); montrer {
			v.Apercu = c.Secret
		} else if n > 8 {
			v.Apercu = "…" + string([]rune(c.Secret)[n-4:])
		}
		v.Seuil, v.Budget = c.Seuil, c.Budget
		for _, p := range projets {
			if ids := reglages[p.Nom]["connexions"]; !p.Archive && (ids == "" && c.Actif || slices.Contains(strings.Split(ids, ","), c.ID)) {
				v.Projets = append(v.Projets, p.Nom)
			}
		}
		if c.Type == modeConnexionIA {
			v.Depense = depenseConnexion(kit, c.ID, c.BudgetDepuis)
			v.Prix = ficheConnexion(kit, c).prixMoyen()
			v.Service, v.Modeles, v.Contextes = vueService(kit, c.Fiche), c.Modeles, c.Contextes
			// a server of yours added with no key: its stand-in is its fiche's id (its base's before this view)
			if c.Secret == c.Fiche || v.Service.Heberge && c.Secret == strings.TrimRight(c.Fiche, "-0123456789") {
				v.Apercu, v.SansCle = "", true
			}
			if p, ok := pannes[c.ID]; ok {
				v.Panne = &p
			}
		} else if c.Type == modeConnexionAPI {
			v.Depense = depenseConnexion(kit, c.ID, c.BudgetDepuis)
		} else {
			v.Quota = quotas[c.ID]
		}
		if e := etats[c.ID]; e.Jusqua > maintenant {
			v.Jusqua, v.Raison = e.Jusqua, e.Raison
		}
		l = append(l, v)
	}
	return l
}

// apiConnexions: GET /api/connexions, the list without its secrets (Show secrets: apiSecrets), and each
// subscription's limits.
func (s *Serveur) apiConnexions(w http.ResponseWriter, r *http.Request) {
	s.ecrireJSON(w, map[string]any{"liste": s.vueConnexions(false), "limites": s.limitesConnexions(""), "intelligent": vueQuotaIntelligent(s.kitCourant().Racine)})
}

// LimitesConnexionVue: a card of Settings › AI › Quota limits (or of a project's settings): a subscription on, and
// its limit for each window. ID "": no list of connections, the limits of every connection (as before 3.2.3).
type LimitesConnexionVue struct {
	ID     string                `json:"id"`
	Nom    string                `json:"nom"`
	Regles map[string]RegleQuota `json:"regles"`           // what applies (a window absent: no limit, the whole quota)
	Defaut map[string]RegleQuota `json:"defaut,omitempty"` // a project's card: Settings' for this connection
	Propre map[string]string     `json:"propre,omitempty"` // a project's card: its own ("N:action", "0" for no limit)
}

func versRegles(r map[string]regleSeuil) map[string]RegleQuota {
	out := map[string]RegleQuota{}
	for f, x := range r {
		out[f] = RegleQuota{Seuil: int(x.seuil), Action: x.action}
	}
	return out
}

// limitesConnexions: the cards of the subscriptions on (for a project: those it uses), Settings' limits, or the
// project's (projet) over them.
func (s *Serveur) limitesConnexions(projet string) []LimitesConnexionVue {
	k := s.kitCourant()
	f := fichierReglesQuota(k)
	dossier := ""
	if p, ok := s.projetNomme(projet); ok {
		dossier = p.Dossier
	}
	cartes := []LimitesConnexionVue{} // never null: the page keeps its cards of before on a null
	effectives := connexionsEffectives(k.Racine, nil)
	if len(lireListeConnexions(k.Racine)) == 0 {
		cartes = append(cartes, LimitesConnexionVue{})
	} else {
		l := effectives // Settings: every key's
		if dossier != "" {
			l = connexionsPermises(effectives, clesProjet(dossier))
		}
		for _, c := range l {
			if c.Type == modeConnexionAbonnement {
				cartes = append(cartes, LimitesConnexionVue{ID: c.ID, Nom: c.Nom, Defaut: map[string]RegleQuota{}, Propre: map[string]string{}})
			}
		}
	}
	seuils := map[string]int{}
	for _, c := range effectives {
		seuils[c.ID] = c.Seuil
	}
	cf := lireConfig()
	for i, c := range cartes {
		cartes[i].Regles = versRegles(reglesConnexion(f, dossier, c.ID, seuils[c.ID]))
		if dossier == "" {
			cartes[i].Defaut, cartes[i].Propre = nil, nil
			continue
		}
		cartes[i].Defaut = versRegles(reglesConnexion(f, "", c.ID, seuils[c.ID]))
		cartes[i].Propre = map[string]string{}
		for fenetre := range fenetresRegles {
			v := reglagePropre(cf, projet, "quota_"+fenetre)
			if c.ID != "" {
				v = cmp.Or(reglagePropre(cf, projet, "quota_"+fenetre+"@"+c.ID), v)
			}
			if v != "" {
				cartes[i].Propre[fenetre] = v
			}
		}
	}
	return cartes
}

// apiConnexionsModifier: POST /api/connexions {action: ajouter (nom, type, secret) | modifier (id, nom?, actif?, secret?) |
// supprimer | monter | descendre | liberer | hors_projet (id: the key Athanor uses outside the projects) | projets (id,
// projets: given to them, after their own)}. The first write takes .env's connection (and its unused token or
// key, switched off) into the list: nothing is lost. Then the first one on is copied into .env.
func (s *Serveur) apiConnexionsModifier(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Action string   `json:"action"`
		ID     string   `json:"id"`
		Nom    *string  `json:"nom"`
		Type   string   `json:"type"`
		Secret string   `json:"secret"`
		Fiche  string   `json:"fiche"` // ia: the AI service's fiche
		Actif  *bool    `json:"actif"`
		Seuil  *int     `json:"seuil"`  // 0: as the rules
		Budget *float64 `json:"budget"` // 0: none
		// ia: the key's models (opus, sonnet, haiku); one empty or the fiche's own is the fiche's
		Modeles *map[string]string `json:"modeles"`
		// ia: the most context of each level's model, in tokens; 0 or the fiche's own is the fiche's
		Contextes *map[string]int `json:"contextes"`
		Projets   []string        `json:"projets"`
	}
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	c.Secret = strings.TrimSpace(c.Secret)
	if c.Nom != nil {
		*c.Nom = strings.TrimSpace(*c.Nom)
	}
	if (c.Nom != nil && (utf8.RuneCountInString(*c.Nom) > 60 || strings.ContainsAny(*c.Nom, "\r\n"))) || strings.ContainsAny(c.Secret, "\r\n\t ") || len(c.Secret) > 600 ||
		c.Seuil != nil && (*c.Seuil < 0 || *c.Seuil > 100) || c.Budget != nil && !(*c.Budget >= 0 && *c.Budget <= 1e6) || c.Modeles != nil && !modelesValides(*c.Modeles) ||
		c.Contextes != nil && !contextesValides(*c.Contextes) {
		s.erreur(w, http.StatusBadRequest, "Invalid setting")
		return
	}
	kit := s.kitCourant().Racine
	connexionsMu.Lock()
	defer connexionsMu.Unlock()
	l := listeAEcrire(kit)
	i := slices.IndexFunc(l, func(x ConnexionClaude) bool { return x.ID == c.ID })
	if c.Action != "ajouter" && i < 0 {
		s.erreur(w, http.StatusNotFound, "Unknown connection")
		return
	}
	if err := figerCles(l); err != nil { // the projects that never chose keep the keys they run on
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	var touches, vides []string
	switch c.Action {
	case "ajouter":
		if c.Type != modeConnexionAbonnement && c.Type != modeConnexionAPI && c.Type != modeConnexionIA {
			s.erreur(w, http.StatusBadRequest, "Invalid setting")
			return
		}
		var f FicheIA
		if c.Type == modeConnexionIA {
			var ok bool
			if f, ok = ficheIA(kit, c.Fiche); !ok || !f.utilisable() {
				s.erreur(w, http.StatusBadRequest, "Unknown AI service")
				return
			}
			if c.Secret == "" && (f.Heberge || f.Locale) { // a server of yours with no key: Claude Code needs one, any
				c.Secret = f.ID
			}
		}
		if c.Secret == "" {
			s.erreur(w, http.StatusBadRequest, "Invalid setting")
			return
		}
		// the first one serves Athanor outside the projects; the others serve the projects that tick them
		x := ConnexionClaude{ID: aleatoire(4), Type: c.Type, Secret: c.Secret, Actif: !slices.ContainsFunc(l, func(y ConnexionClaude) bool { return y.Actif })}
		if c.Type == modeConnexionIA {
			x.Fiche = c.Fiche
			if c.Modeles != nil {
				x.Modeles = modelesDeLaCle(f, *c.Modeles)
			}
			if c.Contextes != nil {
				x.Contextes = contextesDeLaCle(f, *c.Contextes)
			}
		}
		if c.Nom != nil {
			x.Nom = *c.Nom
		}
		l, c.ID = append(l, x), x.ID
	case "modifier":
		if c.Nom != nil {
			l[i].Nom = *c.Nom
		}
		if c.Actif != nil {
			l[i].Actif = *c.Actif
		}
		if c.Seuil != nil {
			l[i].Seuil = *c.Seuil
		}
		if c.Modeles != nil {
			if l[i].Type != modeConnexionIA {
				s.erreur(w, http.StatusBadRequest, "Invalid setting")
				return
			}
			f, _ := ficheIA(kit, l[i].Fiche)
			l[i].Modeles = modelesDeLaCle(f, *c.Modeles)
		}
		if c.Contextes != nil {
			if l[i].Type != modeConnexionIA {
				s.erreur(w, http.StatusBadRequest, "Invalid setting")
				return
			}
			f, _ := ficheIA(kit, l[i].Fiche)
			l[i].Contextes = contextesDeLaCle(f, *c.Contextes)
		}
		if c.Budget != nil { // a first budget counts from now; a budget changed later keeps its count
			if l[i].Budget == 0 && *c.Budget > 0 {
				l[i].BudgetDepuis = time.Now().Unix()
			}
			l[i].Budget = math.Round(*c.Budget*100) / 100
		}
		if c.Secret != "" { // a new token or key (renewed, another account): its old limit is not its own
			l[i].Secret = c.Secret
			marquerConnexion(kit, l[i].ID, 0, 0, "", "")
			effacerPanne(kit, l[i].ID)                     // nor what went wrong with the old key
			_ = os.Remove(fichierSondeQuota(kit, l[i].ID)) // nor its quota
		}
	case "supprimer":
		effacerPanne(kit, l[i].ID)
		if l = slices.Delete(l, i, i+1); len(l) > 0 && !slices.ContainsFunc(l, func(y ConnexionClaude) bool { return y.Actif }) {
			// Athanor keeps a key of its own outside the projects: a subscription before a paid one
			l[max(0, slices.IndexFunc(l, func(y ConnexionClaude) bool { return y.Type == modeConnexionAbonnement }))].Actif = true
		}
		var err error
		if touches, vides, err = oublierCle(c.ID); err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
	case "hors_projet":
		for j := range l {
			l[j].Actif = j == i
		}
	case "projets":
		if slices.ContainsFunc(c.Projets, func(n string) bool { _, ok := s.projetNomme(n); return !ok }) {
			s.erreur(w, http.StatusNotFound, "Unknown project")
			return
		}
		if err := donnerCle(c.ID, c.Projets); err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
	case "monter", "descendre":
		j := i - 1
		if c.Action == "descendre" {
			j = i + 1
		}
		if j >= 0 && j < len(l) {
			l[i], l[j] = l[j], l[i]
		}
	case "liberer":
		marquerConnexion(kit, c.ID, 0, 0, "", "")
		effacerPanne(kit, c.ID)
	case "zero": // credit added to that key: its spend counted again from now
		l[i].BudgetDepuis = time.Now().Unix()
		marquerConnexion(kit, c.ID, 0, 0, "", "")
	default:
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	if err := ecrireConnexions(kit, l); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "hub", Action: "connexion Claude: " + c.Action, Resultat: c.ID})
	s.relancerPrincipaux()
	s.notifierCleRetiree(touches, vides)
	s.ecrireJSON(w, map[string]any{"message_key": "Connections saved: the running pilots take them at once.", "args": []string{}, "liste": s.vueConnexions(false), "id": c.ID, "touches": touches, "sans_cle": vides})
}

var connexionsMu sync.Mutex

// listeAEcrire: the list as it stands, .env's own connection included as a real one; the very first time, .env's
// unused token or key comes too, switched off.
func listeAEcrire(kit string) []ConnexionClaude {
	lignes := LireEnv(filepath.Join(kit, ".env"))
	l := connexionsEffectivesLignes(lignes, kit, nil)
	if len(lireListeConnexions(kit)) == 0 {
		env := connexionDesLignes(lignes, nil)
		autre := ConnexionClaude{Type: modeConnexionAPI, Secret: env.Cle}
		if env.api() {
			autre = ConnexionClaude{Type: modeConnexionAbonnement, Secret: env.Jeton}
		}
		if autre.Secret != "" {
			autre.ID = aleatoire(4)
			l = append(l, autre)
		}
	}
	return l
}

// budgetReporte: .env's budget of every API key (before 5.2.0), handed to the keys of the list that have none: what is
// left of it, shared between them, so that a limit once set is never lost nor raised. Then what .env keeps: nothing of
// it, and the automatic stop, now compared with one key's spend, brought down by what was spent.
func budgetReporte(kit string, l []ConnexionClaude) ([]ConnexionClaude, map[string]string) {
	c := connexionDesLignes(LireEnv(filepath.Join(kit, ".env")), nil)
	cle := func(x ConnexionClaude) bool { return x.Type == modeConnexionAPI }
	if c.Budget == 0 && c.Deja == 0 && c.Depuis == 0 || !slices.ContainsFunc(l, cle) {
		return l, nil
	}
	depense, _ := depenseAPI(kit, c.Depuis)
	depense += c.Deja
	reste := map[string]string{"API_BUDGET_USD": "", "API_SPENT_USD": "", "API_BUDGET_SINCE": ""}
	l = slices.Clone(l)
	var sans []*ConnexionClaude
	for i := range l {
		if cle(l[i]) && l[i].Budget == 0 {
			sans = append(sans, &l[i])
		}
	}
	for _, x := range sans {
		if x.BudgetDepuis = c.Depuis; c.Budget == 0 && c.Deja == 0 {
			continue // no budget: the same count goes on
		}
		if c.Budget > 0 {
			x.Budget = math.Max(0.01, math.Floor((c.Budget-depense)/float64(len(sans))*100)/100)
		}
		if c.Budget == 0 || depense < c.Budget { // else spent already: counted from the same start, it stays so
			x.BudgetDepuis = time.Now().Unix()
			if c.Arret > 0 {
				reste["API_STOP_USD"] = strconv.FormatFloat(math.Max(0.01, math.Round((c.Arret-depense)*100)/100), 'f', -1, 64)
			}
		}
	}
	return l, reste
}

// reporterBudgetAPI: the same when Athanor or a pilot starts, for a list written before.
func reporterBudgetAPI(kit string) {
	connexionsMu.Lock()
	defer connexionsMu.Unlock()
	if len(lireListeConnexions(kit)) > 0 {
		l := listeAEcrire(kit) // with .env's own key, when it is another one
		if _, reste := budgetReporte(kit, l); reste != nil {
			_ = ecrireConnexions(kit, l)
		}
	}
}

// ecrireConnexions: the list saved, then its first Claude connection on copied into .env (none on: .env's token and
// key emptied, the pilots wait for one). An AI service never goes into .env: what reads .env alone (health, the
// configure command, an older Athanor) only knows Claude's two kinds.
func ecrireConnexions(kit string, l []ConnexionClaude) error {
	l, reste := budgetReporte(kit, l)
	if err := ecrireJSONFichier(fichierConnexions(kit), map[string]any{"liste": l}, 0o600); err != nil {
		return err
	}
	v := map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "", "ANTHROPIC_API_KEY": ""}
	for k, x := range reste {
		v[k] = x
	}
	if i := slices.IndexFunc(l, func(x ConnexionClaude) bool { return x.Actif && x.Type != modeConnexionIA }); i >= 0 {
		v["CLAUDE_AUTH"] = l[i].Type
		if l[i].Type == modeConnexionAPI {
			v["ANTHROPIC_API_KEY"] = l[i].Secret
		} else {
			v["CLAUDE_CODE_OAUTH_TOKEN"] = l[i].Secret
		}
	}
	k := Kit{Racine: kit}
	if !existeP(k.Env()) {
		if b, err := os.ReadFile(k.EnvExemple()); err == nil {
			_ = os.WriteFile(k.Env(), b, 0o600)
		}
	}
	return EcrireEnv(k.Env(), v)
}

// connexionCourante: the connection a short run of Claude takes now (the chat, health, Improve): the first one on,
// the first not at its limit when the connections switch. dossier: the project it runs for, whose own connections
// it takes as its pilot does ("": Settings').
func connexionCourante(kit, dossier string) connexionClaude {
	return connexionCouranteIA(kit, dossier, iaSession)
}

// connexionCouranteIA: connexionCourante on the AI ia first (ia_roles.go, connexionsPourIA).
func connexionCouranteIA(kit, dossier, ia string) connexionClaude {
	dossier = dossierDeProjet(dossier)
	f := filepath.Join(kit, "logs", "quota-arret.json")
	return choisirConnexion(LireEnv(filepath.Join(kit, ".env")), kit, nil, connexionsPourIA(kit, dossier, ia), dossier, basculeConnexions(f, kit, dossier), "").Connexion
}

// dossierDeProjet: the folder when it is a project's, else "" (the home conversation's: Settings' connections, every
// project's quota reports).
func dossierDeProjet(dossier string) string {
	if dossier == "" || nomProjetDossier(lireConfig(), dossier) == "" {
		return ""
	}
	return dossier
}

// connexionDuCycle: the connection the project's newest cycle ran on, as its pilot noted it ("" none).
func connexionDuCycle(p Projet) string {
	l := journauxCycleRecents([]Projet{p})
	if len(l) == 0 {
		return ""
	}
	m := map[string]string{}
	lireJSONFichier(fichierConnexionsCycles(filepath.Dir(l[0].chemin)), &m)
	return m[cleCycle(l[0].chemin)]
}
