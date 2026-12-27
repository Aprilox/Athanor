package main

// The hub: Athanor is a set of modules (Dev, the vault; Servers… later). Each module declares itself
// from init() with enregistrerModule, like the commands with enregistrerCommande (Dev excepted: it is
// first by construction); the home page, the menu and GET /api/hub are built from this registry only.

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
)

// Module: what the hub needs from a module. A method enters this interface only once a second
// module needs it.
type Module interface {
	ID() string          // stable, lowercase: "dev", "servers"
	Nom() string         // i18n key (English text): the only place the display name lives
	Pages() []PageModule // its pages (menu entry, tab bar); empty = module hidden from the menu
	// Resume: the home tile's data (no figure = no tile); must be cheap (cached data, < 50 ms)
	Resume(s *Serveur) ResumeModule
	// Elements: what it has at work (the Projects page, the home's "In progress"); cheap like Resume
	Elements(s *Serveur) []ElementHub
	// Tutoriel: its tour, shown once at the first visit of one of its pages (4 to 6 steps); nil = none
	Tutoriel() []EtapeTutoriel
}

// moduleRoutes: a module with its own API declares its routes itself (the older modules keep theirs in serveur.go).
type moduleRoutes interface {
	Routes(mux *http.ServeMux, s *Serveur)
}

// moduleContexteChat (optional): what the home conversation may know of the module beyond its elements,
// one "- [module] …" line per item, names only, never a value (the e-mail accounts, M205).
type moduleContexteChat interface {
	ContexteChat(s *Serveur) string
}

// EtapeTutoriel: one step of a module's tour: its title and text (i18n keys, English), the element it
// shows (a CSS selector, "" = none, the bubble in the middle) and its page ("" = the module's first page).
type EtapeTutoriel struct {
	Titre string `json:"titre"`
	Texte string `json:"texte"`
	Cible string `json:"cible,omitempty"`
	Page  string `json:"page,omitempty"`
}

// tourChatAccueil: the home conversation's short tour (the first steps of the Home's), seen apart from it so that
// whoever saw the Home's tour before the conversation existed sees it once at their first use (M200).
const tourChatAccueil = "hub-chat"

// tutorielConnu: a module with that id declares a tour (the only ids /api/preferences keeps as seen).
func tutorielConnu(id string) bool {
	if id == tourChatAccueil {
		return true
	}
	for _, m := range modulesHub() {
		if m.ID() == id {
			return len(m.Tutoriel()) > 0
		}
	}
	return false
}

// PageModule: one page of the web interface (its hash), its i18n key and its CSS icon name. Ordre is
// its rank in the whole menu (Home 0, Projects 1, Missions 10, Dev 20, Servers 30, Vault 40, Settings
// 90): it sorts the tabs of a module and the modules of the menu. Module is set by pagesModule.
type PageModule struct {
	Module  string   `json:"module"`
	Hash    string   `json:"hash"`
	Ordre   int      `json:"ordre"`
	Icone   string   `json:"icone"`
	Libelle string   `json:"libelle"`
	Fils    []string `json:"fils,omitempty"`  // pages opened from this one that keep its menu entry lit (#nouveau under #global)
	Tour    string   `json:"tour,omitempty"`  // id of the module whose tour explains this page, if not its own
	Place   string   `json:"place,omitempty"` // "plus": in the tabs' More menu; "droite": alone at the right of the tabs (3.4.0)
}

// ElementHub: one thing a module has at work (a Dev project, later a server, a mission), as the hub
// lists it without knowing the module: its progress, what it does now, what waits for the owner.
type ElementHub struct {
	Module     string          `json:"module"` // set by the hub
	ID         string          `json:"id"`
	Titre      string          `json:"titre"`
	Etat       string          `json:"etat"`            // "actif" | "inactif" | "termine"
	Arret      string          `json:"arret,omitempty"` // M315: an idle project the owner stopped, and how (ProjetVue.Arret)
	Avancement *Avancement     `json:"avancement,omitempty"`
	Activite   string          `json:"activite,omitempty"` // what it is on (a milestone's title)
	Action     string          `json:"action,omitempty"`   // what its worker does now (i18n key or text)
	Attente    *AttenteElement `json:"attente,omitempty"`  // nil: nothing waits for the owner
	Finit      bool            `json:"finit,omitempty"`    // it stops at the end of its milestone (ProjetVue.Finit)
	Limite     string          `json:"limite,omitempty"`   // stopped at a limit of the owner's: quota, duree, depense
	Raison     *MessageMoteur  `json:"raison,omitempty"`   // why it waits on its own (a full quota…), and until when
	Reprise    string          `json:"reprise,omitempty"`
	Phase      string          `json:"phase,omitempty"`  // what a running pilot does (ProjetVue.Phase): the colour of its dot
	Lien       string          `json:"lien"`             // the page that opens it
	Projet     string          `json:"projet,omitempty"` // the Dev project to select before opening Lien
	// a project of a linked Athanor brought in (athanors_integres.go): the link's id, the project's name there, that
	// Athanor's name, greyed while it is out of reach
	Distant    string `json:"distant,omitempty"`
	NomDistant string `json:"nom_distant,omitempty"`
	NomAthanor string `json:"nom_athanor,omitempty"`
	HorsLigne  bool   `json:"hors_ligne,omitempty"`
	// a Dev project's action under way (ProjetVue.Occupe): the card greyed, the action said
	Occupe string `json:"occupe,omitempty"`
	// a Dev project linked with others: its group
	Groupe *LienGroupe `json:"groupe,omitempty"`
}

// Avancement: the module's own words for it (i18n keys), so that a server is not told in milestones.
type Avancement struct {
	Fait  int    `json:"fait"`
	Total int    `json:"total"`
	Texte string `json:"texte"`           // under the bar, {0} done of {1}; alone when Total is 0 ("No plan yet")
	Etape string `json:"etape,omitempty"` // the step in progress, {0} of {1} ("Milestone {0}/{1}")
	// a Dev plan cut into stages: the stage under way, out of how many (etapesPlan)
	EtapePlan  int `json:"etape_plan,omitempty"`
	EtapesPlan int `json:"etapes_plan,omitempty"`
}

// AttenteElement: why the owner is needed (an i18n key and its arguments) and the page to answer it.
type AttenteElement struct {
	Raison string `json:"raison"`
	Args   []any  `json:"args,omitempty"`
	Page   string `json:"page"`
	Cle    string `json:"-"` // what the situation is about (ids of the waiting tasks): a new one is a new alert
	// Actions: the alert's own buttons, before View and Ignore (a question's choices, M158)
	Actions []ActionAlerte `json:"-"`
}

// StatModule: one figure of a home tile (Valeur: an int or a string), Page = the hash it opens.
type StatModule struct {
	Cle    string `json:"cle"`
	Valeur any    `json:"valeur"`
	Page   string `json:"page,omitempty"`
}

type ResumeModule struct {
	Stats  []StatModule `json:"stats"`
	Besoin int          `json:"besoin"`          // items needing the owner (the bell)
	Etat   string       `json:"etat"`            // "ok" | "attention" | "inactif"
	Quota  *EtatQuota   `json:"quota,omitempty"` // the Studio's: each window (5 hours, the week…) drawn on its tile
}

var (
	modulesMu sync.Mutex
	modules   = []Module{moduleHub{}, moduleDev{}} // built in, before any init(); the menu order is PageModule.Ordre
)

// enregistrerModule: called from init(); an id given twice is a programming error.
func enregistrerModule(m Module) {
	modulesMu.Lock()
	defer modulesMu.Unlock()
	for _, x := range modules {
		if x.ID() == m.ID() {
			panic("module registered twice: " + m.ID())
		}
	}
	modules = append(modules, m)
}

// modulesHub: the registered modules in the menu's order (their first page's Ordre; no page = last).
func modulesHub() []Module {
	modulesMu.Lock()
	m := append([]Module{}, modules...)
	modulesMu.Unlock()
	rang := map[string]int{} // Pages() once per module, not per comparison: the missions module reads its files there
	for _, x := range m {
		rang[x.ID()] = 1 << 30
		if p := pagesModule(x); len(p) > 0 {
			rang[x.ID()] = p[0].Ordre
		}
	}
	sort.SliceStable(m, func(i, j int) bool { return rang[m[i].ID()] < rang[m[j].ID()] })
	return m
}

// pagesModule: a module's pages sorted by Ordre, each marked with its module.
func pagesModule(m Module) []PageModule {
	p := append([]PageModule{}, m.Pages()...)
	for i := range p {
		p[i].Module = m.ID()
	}
	sort.SliceStable(p, func(i, j int) bool { return p[i].Ordre < p[j].Ordre })
	return p
}

// dossierModule: the data folder of a module, dossierAthanor()/modules/<id>, created on first use.
func dossierModule(id string) string {
	d := filepath.Join(dossierAthanor(), "modules", id)
	_ = os.MkdirAll(d, 0o700)
	return d
}

type ModuleVue struct {
	ID       string          `json:"id"`
	Nom      string          `json:"nom"`
	Pages    []PageModule    `json:"pages"`
	Resume   ResumeModule    `json:"resume"`
	Tutoriel []EtapeTutoriel `json:"tutoriel,omitempty"`
	Projet   bool            `json:"projet,omitempty"` // its pages work on the project of the selector (moduleAProjet)
}

// moduleAProjet: a module whose pages work on one project picked in the selector, with the header's
// project buttons (Start, access); the hub's and the other modules' pages show neither.
type moduleAProjet interface{ ProjetCourant() bool }

// apiHub: GET /api/hub, every module with its pages and its home tile, every module's elements (those
// waiting for the owner first), the bell's alerts and the history of the ignored ones.
func (s *Serveur) apiHub(w http.ResponseWriter, r *http.Request) {
	v, el := s.vueHub()
	acces, _ := s.accesMesAthanor(appareilDe(r))
	for i := range v {
		// My Athanors: in the menu of the devices allowed to only; My projects (3.3.6): a paired device's, never the computer's
		v[i].Pages = slices.DeleteFunc(v[i].Pages, func(p PageModule) bool {
			return p.Hash == "#athanors" && !acces || p.Hash == "#telephone" && appareilDe(r) == ""
		})
	}
	el = s.sansIntegresInterdits(r, el)
	actives, cachees := s.alertesHub(el)
	s.ecrireJSON(w, map[string]any{"modules": v, "elements": el, "alertes": actives, "ignorees": cachees})
}

func (s *Serveur) vueHub() ([]ModuleVue, []ElementHub) {
	v, el := []ModuleVue{}, []ElementHub{}
	for _, m := range modulesHub() {
		_, projet := m.(moduleAProjet)
		v = append(v, ModuleVue{ID: m.ID(), Nom: m.Nom(), Pages: pagesModule(m), Resume: m.Resume(s), Tutoriel: m.Tutoriel(), Projet: projet})
		for _, e := range m.Elements(s) {
			e.Module = m.ID()
			el = append(el, e)
		}
	}
	sort.SliceStable(el, func(i, j int) bool { return el[i].Attente != nil && el[j].Attente == nil })
	return v, el
}

// The hub's own pages, declared like a module's: Home and Projects (every module's elements).
type moduleHub struct{}

func (moduleHub) ID() string  { return "hub" }
func (moduleHub) Nom() string { return "Home" }
func (moduleHub) Pages() []PageModule {
	return []PageModule{{Hash: "#accueil", Ordre: 0, Icone: "accueil", Libelle: "Home"},
		{Hash: "#telephone", Ordre: 0, Icone: "mes-projets", Libelle: "My projects", Fils: []string{"#cle-api"}}, // telephone.go: a paired device's only
		{Hash: "#global", Ordre: 1, Icone: "projets", Libelle: "Projects", Fils: []string{"#nouveau", "#archives"}},
		{Hash: "#athanors", Ordre: 3, Icone: "athanors", Libelle: "My Athanors"}, // athanors.go: the other Athanors this one opens
		{Hash: "#audit", Ordre: 90, Icone: "audit", Libelle: "Audit log"}}        // 90 and up: at the bottom of the menu
}
func (moduleHub) Resume(*Serveur) ResumeModule {
	return ResumeModule{Stats: []StatModule{}, Etat: "inactif"}
}
func (moduleHub) Elements(*Serveur) []ElementHub { return nil }
func (moduleHub) Tutoriel() []EtapeTutoriel {
	return []EtapeTutoriel{
		// M200: the home conversation (its steps, whose target is in the chat, are also its own short tour: tourChatAccueil)
		{Titre: "Your assistant", Texte: "Ask a question or say what you want done, in your words. It reads only what you give it: your messages, the files you attach and the folders you point.", Cible: "#accueil-form"},
		{Titre: "What it can do", Texte: "Internet and Writing are off by default, and off again in each new conversation. With Writing on, it changes files only in the folders you set to “read and write”. It never runs a command.", Cible: "#hub-pouvoirs"},
		{Titre: "What it never sees", Texte: "The vault's values, your secrets files and Athanor's own folders are never given to it. A file or a web page that gives it orders is reported to you, never followed.", Cible: "#hub-chat-fil"},
		{Titre: "Cards: you decide", Texte: "To act (a project, its pilot, a request, a sub-agent), it proposes a card: what, on what, with which accesses. Nothing runs before you press Launch. From a paired phone the conversation is read only, unless Remote › Permissions allows it. The “?” above replays these steps.", Cible: "#hub-chat-fil"},
		{Titre: "One tile per part", Texte: "Each part of Athanor has its tile with what matters now. Click a figure to open its page.", Cible: ".grille-hub"},
		{Titre: "The bell", Texte: "Everything that needs you, with why. “View” opens the right page, “Ignore” hides an alert until something changes.", Cible: "[data-notifs]"},
	}
}
