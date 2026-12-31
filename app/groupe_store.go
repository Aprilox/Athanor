package main

// Multi-project (5.0.0): a mission that holds a group of linked Studio projects, each with its own folder,
// repository, plan and lead, under one principal lead who cuts the goal, keeps the common contract and decides.
// A project stays an ordinary project: the group only says who works with whom. Kept in the mission's file.

import (
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	maxProjetsGroupe  = 8 // linked at once
	chefsGroupeDefaut = 2 // leads at work at the same time
	maxMessagesGroupe = 200
)

type Groupe struct {
	Nom     string `json:"nom"`
	Dossier string `json:"dossier,omitempty"` // holds one folder per new project
	// decoupage (the principal lead cuts the goal) | accord (the owner checks the cut) | travail | essai (the
	// projects tried together) | termine
	Etat     string            `json:"etat"`
	Arret    string            `json:"arret,omitempty"` // the whole group held by the owner: pause | arreter
	Resume   string            `json:"resume,omitempty"`
	Contrat  string            `json:"contrat,omitempty"` // how the projects talk to each other
	Version  int               `json:"version,omitempty"` // the contract's
	Chefs    int               `json:"chefs"`
	Autonome bool              `json:"autonome,omitempty"` // a new project is created without asking the owner
	Modes    *ModesCarte       `json:"modes,omitempty"`    // what a new project starts with, its own afterwards
	Reglages map[string]string `json:"reglages,omitempty"`
	// the two boxes of Manage › GitHub, for the new projects that have a repository
	SansPousse bool            `json:"sans_pousse,omitempty"`
	Atelier    bool            `json:"atelier,omitempty"`
	Versions   string          `json:"versions,omitempty"`
	Projets    []ProjetGroupe  `json:"projets"`
	Delies     []ProjetGroupe  `json:"delies,omitempty"` // unlinked, as they were: what a later link starts from
	Messages   []MessageGroupe `json:"messages,omitempty"`
	// the principal lead's last call that failed: why, how many times in a row, when the next one is due
	Erreur   string `json:"erreur,omitempty"`
	Rejet    string `json:"rejet,omitempty"` // told to it only: what was wrong in its last answer
	Echecs   int    `json:"echecs,omitempty"`
	Prochain string `json:"prochain,omitempty"`
	Remarque string `json:"remarque,omitempty"` // the owner's, on a cut they want made again
	Tour     int    `json:"tour,omitempty"`     // one more each time what is asked of the principal lead is stopped or replaced: a late answer is dropped
	// the whole test: the project that runs it, its result ("" while it runs | ok | echec), how many failed or
	// ended without a result in a row, and the deliveries the last good one was made on (project → fingerprint)
	Testeur  string            `json:"testeur,omitempty"`
	Resultat string            `json:"resultat,omitempty"`
	Rates    int               `json:"rates,omitempty"`
	Muets    int               `json:"muets,omitempty"`
	Essaye   map[string]string `json:"essaye,omitempty"`
	Reserve  *ReserveGroupe    `json:"reserve,omitempty"`
}

// ReserveGroupe: the computer kept by one project for a while (a measure that needs it quiet, a shared service it
// restarts); it ends by itself (groupe_ordinateur.go).
type ReserveGroupe struct {
	Projet string    `json:"projet"`
	Pour   string    `json:"pour"`
	Debut  time.Time `json:"debut,omitzero"`
	Fin    time.Time `json:"fin"`
}

// reservePar: who keeps the computer now, nil when nobody does.
func (g *Groupe) reservePar() *ReserveGroupe {
	if g.Reserve == nil || time.Now().After(g.Reserve.Fin) {
		return nil
	}
	return g.Reserve
}

type ProjetGroupe struct {
	Nom        string            `json:"nom"`
	Voulu      string            `json:"voulu,omitempty"`   // what the owner wants of it, in their words: for the principal lead, kept when the cut is made again
	Role       string            `json:"role"`              // what it holds, in a sentence or two: the principal lead's, said to the other leads
	Demande    string            `json:"demande,omitempty"` // its whole request, written by the principal lead
	Depend     []string          `json:"depend,omitempty"`  // the projects of the group it needs
	Dossier    string            `json:"dossier,omitempty"`
	GitHub     string            `json:"github,omitempty"` // "" | lier | creer
	Depot      string            `json:"depot,omitempty"`  // creer: NAME, or OWNER/NAME for another account or an organisation
	Modes      *ModesCarte       `json:"modes,omitempty"`  // its own instead of the group's, with the three below
	Reglages   map[string]string `json:"reglages,omitempty"`
	SansPousse bool              `json:"sans_pousse,omitempty"`
	Atelier    bool              `json:"atelier,omitempty"`
	Versions   string            `json:"versions,omitempty"`
	Etat       string            `json:"etat"`              // a_creer | propose (waits for the owner) | lie
	Erreur     string            `json:"erreur,omitempty"`  // why it could not be created or set as asked
	Fiche      string            `json:"fiche,omitempty"`   // what it really offers now, written by its lead
	FicheT     string            `json:"fiche_t,omitempty"` // when
	Attend     string            `json:"attend,omitempty"`  // a project it can do nothing without for now
	AttendT    string            `json:"attend_t,omitempty"`
	Raison     string            `json:"raison,omitempty"`     // why it waits for Attend
	Cotes      []JalonCote       `json:"cotes,omitempty"`      // its milestones that need another project (groupe_cote.go)
	ParGroupe  bool              `json:"par_groupe,omitempty"` // stopped with the whole group: Resume starts it again
	// unlinked: when, on which commit and under which contract
	Delie   string `json:"delie,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Contrat string `json:"contrat,omitempty"`
}

// MessageGroupe: a question to a lead, a request the principal lead decides on, or a fact. An answer closes it: an
// answer is never answered, so two leads cannot talk in circles.
type MessageGroupe struct {
	ID string `json:"id"`
	T  string `json:"t"`
	De string `json:"de"` // a project, "chef" (the principal lead), "vous" (the owner) or "athanor"
	A  string `json:"a"`  // likewise, or "tous"
	// question | demande | bloque (a milestone set aside) | info; written by Athanor, Texte being the project: lien (linked) | delie (it left) |
	// essai (the whole test failed: Texte says how) | essai_ok | blocage (every project waits for another)
	Genre   string `json:"genre"`
	Texte   string `json:"texte"`
	Reponse string `json:"reponse,omitempty"`
	Repondu string `json:"repondu,omitempty"`
	Lu      bool   `json:"lu,omitempty"` // the owner's answer, read by the principal lead
}

// projet: the linked project nom of the group, nil when it is not one.
func (g *Groupe) projet(nom string) *ProjetGroupe {
	i := slices.IndexFunc(g.Projets, func(p ProjetGroupe) bool { return strings.EqualFold(p.Nom, nom) })
	if i < 0 {
		return nil
	}
	return &g.Projets[i]
}

// dependants: the linked projects that need nom.
func (g *Groupe) dependants(nom string) []string {
	l := []string{}
	for _, p := range g.Projets {
		if p.Etat == "lie" && slices.ContainsFunc(p.Depend, func(d string) bool { return strings.EqualFold(d, nom) }) {
			l = append(l, p.Nom)
		}
	}
	return l
}

// noterMessage: x added, the oldest closed ones dropped first (an open question is never lost).
func (g *Groupe) noterMessage(x MessageGroupe) {
	x.ID, x.T = aleatoire(6), time.Now().UTC().Format(time.RFC3339)
	g.Messages = append(g.Messages, x)
	for len(g.Messages) > maxMessagesGroupe {
		i := slices.IndexFunc(g.Messages, func(m MessageGroupe) bool { return m.A == "tous" || m.Reponse != "" })
		if i < 0 {
			return
		}
		g.Messages = slices.Delete(g.Messages, i, i+1)
	}
}

// LienGroupe: a project's group as its own pages show it.
type LienGroupe struct {
	Mission string   `json:"mission"`
	Nom     string   `json:"nom"`
	Autres  []string `json:"autres"`          // the projects linked with it
	Besoins []string `json:"besoins"`         // those that need it
	Arret   string   `json:"arret,omitempty"` // the whole group held: pause, arreter, jalon
}

var liensCache struct {
	sync.Mutex
	dossier string
	mtime   time.Time
	liens   map[string]LienGroupe
}

// liensGroupes: each linked project's group, by its name in lower case (read only). Kept until a mission file
// changes: the pages ask for every project every 1.5 s.
func liensGroupes() map[string]LienGroupe {
	d := dossierMissions()
	st, err := os.Stat(d)
	if err != nil {
		return nil
	}
	liensCache.Lock()
	defer liensCache.Unlock()
	if liensCache.liens != nil && liensCache.dossier == d && liensCache.mtime.Equal(st.ModTime()) {
		return liensCache.liens
	}
	liens := map[string]LienGroupe{}
	for _, m := range lireMissions() {
		if m.Groupe == nil {
			continue
		}
		var noms []string
		for _, p := range m.Groupe.Projets {
			if p.Etat == "lie" {
				noms = append(noms, p.Nom)
			}
		}
		for i, n := range noms {
			liens[strings.ToLower(n)] = LienGroupe{Mission: m.ID, Nom: m.Groupe.Nom,
				Autres: slices.Concat([]string{}, noms[:i], noms[i+1:]), Besoins: m.Groupe.dependants(n), Arret: m.Groupe.Arret}
		}
	}
	liensCache.liens = nil
	if time.Since(st.ModTime()) > 3*time.Second { // a change within the date's granularity would be missed (LirePlan)
		liensCache.dossier, liensCache.mtime, liensCache.liens = d, st.ModTime(), liens
	}
	return liens
}

// groupeDe: the group project nom is linked in; a project is in one group at most.
func groupeDe(nom string) (LienGroupe, bool) {
	l, ok := liensGroupes()[strings.ToLower(nom)]
	return l, ok
}

// modifierGroupe: f on group mission id as its file is now, then written (one change of a mission at a time).
func modifierGroupe(id string, f func(*Mission) error) (Mission, error) {
	missionMu.Lock()
	defer missionMu.Unlock()
	m, err := lireMission(id)
	if err != nil {
		return m, err
	}
	if m.Groupe == nil {
		return m, errMissionInconnue
	}
	if err := f(&m); err != nil {
		return m, err
	}
	return m, ecrireMission(m)
}
