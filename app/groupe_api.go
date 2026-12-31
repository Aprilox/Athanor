package main

// The owner's side of a multi-project mission: the form's launch and its changes, the cut to accept, the group's
// projects (link, unlink, a proposed one accepted), a word to the principal lead, what the Missions page shows, the
// bell. Pausing, stopping and starting the whole group: apiAgirMission, as every mission.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// GroupeDemande: the Multi-project part of the New mission form; its goal is the mission's text.
type GroupeDemande struct {
	Nom      string            `json:"nom"`
	Dossier  string            `json:"dossier,omitempty"` // "": a folder named after the group, next to the other projects
	Projets  []ProjetGroupe    `json:"projets"`           // may be empty: the principal lead chooses them
	Arret    string            `json:"arret"`             // not empty: saved, its cut not started
	Chefs    int               `json:"chefs,omitempty"`
	Autonome bool              `json:"autonome,omitempty"`
	Modes    *ModesCarte       `json:"modes,omitempty"`
	Reglages map[string]string `json:"reglages,omitempty"`
	// Manage › GitHub's two boxes, for its new projects
	SansPousse bool   `json:"sans_pousse,omitempty"`
	Atelier    bool   `json:"atelier,omitempty"`
	Versions   string `json:"versions,omitempty"`
}

const maxVouluProjet = 10000 // what the owner writes of one project

func bornerChefs(n int) int {
	if n == 0 {
		return chefsGroupeDefaut
	}
	return min(max(n, 1), maxProjetsGroupe)
}

// lignesGroupe: the form's projects cleaned and checked, each as its own card would be: only what the owner sets is kept.
func (s *Serveur) lignesGroupe(g *Groupe, l []ProjetGroupe, id string) ([]ProjetGroupe, error) {
	if len(l) > maxProjetsGroupe {
		return nil, erreurEntree("A group holds 8 projects at most.")
	}
	r := []ProjetGroupe{}
	for _, x := range l {
		p := ProjetGroupe{Nom: strings.TrimSpace(x.Nom), Voulu: s.masquerSecrets(strings.TrimSpace(x.Voulu)), Etat: "a_creer", Dossier: strings.TrimSpace(x.Dossier),
			GitHub: x.GitHub, Depot: x.Depot, SansPousse: x.SansPousse, Atelier: x.Atelier, Versions: x.Versions, Modes: x.Modes, Reglages: x.Reglages}
		if slices.ContainsFunc(r, func(y ProjetGroupe) bool { return strings.EqualFold(y.Nom, p.Nom) }) {
			return nil, erreurEntreeArgs{"“{0}” is there twice.", []string{p.Nom}}
		}
		if utf8.RuneCountInString(p.Voulu) > maxVouluProjet {
			return nil, erreurEntreeArgs{"“{0}”: {1}", []string{p.Nom, "This text is too long (10,000 characters at most)."}}
		}
		p.Role = couper(p.Voulu, 500)               // shown until the principal lead writes its own
		if pr, ok := s.projetLocalChat(p.Nom); ok { // one of the owner's: it keeps its folder, repository and settings
			if ailleurs(pr.Nom, id) {
				return nil, erreurEntreeArgs{"“{0}” is already in a group: unlink it there first.", []string{pr.Nom}}
			}
			r = append(r, ProjetGroupe{Nom: pr.Nom, Voulu: p.Voulu, Role: p.Role, Etat: "a_creer"})
			continue
		}
		a := ActionChat{Type: "projet", Projet: p.Nom, Dossier: cmpOr(p.Dossier, filepath.Join(g.Dossier, p.Nom)), Texte: "-", Modes: p.Modes, GitHub: p.GitHub, Depot: p.Depot, SansPousse: p.SansPousse, Atelier: p.Atelier, Versions: p.Versions, Reglages: p.Reglages}
		c := s.carteActionChat(a)
		if c.Erreur != "" {
			return nil, erreurEntreeArgs{"“{0}”: {1}", []string{p.Nom, c.Erreur}}
		}
		p.Depot, p.SansPousse, p.Atelier, p.Versions, p.Reglages = c.Depot, c.SansPousse, c.Atelier, c.Versions, c.Reglages
		r = append(r, p)
	}
	return r, nil
}

// ailleurs: project nom has its place in a group other than mission id's, its cut accepted or not.
func ailleurs(nom, id string) bool {
	return slices.ContainsFunc(lireMissions(), func(m Mission) bool { return m.Groupe != nil && m.ID != id && m.Groupe.projet(nom) != nil })
}

// demandeGroupeErr: the goal, the name and the common settings of the form, cleaned and checked.
func (s *Serveur) demandeGroupeErr(d *MissionDemande) error {
	d.Texte, d.Groupe.Nom, d.Groupe.Dossier = strings.TrimSpace(d.Texte), strings.TrimSpace(d.Groupe.Nom), strings.TrimSpace(d.Groupe.Dossier)
	a := ActionChat{Modes: d.Groupe.Modes, Reglages: d.Groupe.Reglages}
	switch err := reglagesCarteErr(s.kitCourant(), &a); {
	case d.Texte == "":
		return erreurEntree("Write what it must do.")
	case utf8.RuneCountInString(d.Texte) > maxTexteAction:
		return erreurEntree("This text is too long (20,000 characters at most).")
	case !reNomProjet.MatchString(d.Groupe.Nom):
		return erreurEntree("Give the group a name (letters, digits, spaces, dashes, 60 characters at most).")
	case s.coffre != nil && s.coffre.Urgence() != "":
		return erreurEntree("The emergency stop is on: resume Athanor first.")
	case err != nil:
		return err
	}
	d.Groupe.Reglages = a.Reglages
	return nil
}

// lancerGroupe: the group written, its principal lead at once on the cut; no project is created before the owner accepts it.
func (s *Serveur) lancerGroupe(d MissionDemande, qui string) (Mission, string, []string, error) {
	if err := s.demandeGroupeErr(&d); err != nil {
		return Mission{}, "", nil, err
	}
	g := &Groupe{Nom: d.Groupe.Nom, Dossier: d.Groupe.Dossier, Etat: "decoupage", Chefs: bornerChefs(d.Groupe.Chefs), Autonome: d.Groupe.Autonome, Modes: d.Groupe.Modes, Reglages: d.Groupe.Reglages,
		SansPousse: d.Groupe.SansPousse, Atelier: d.Groupe.Atelier, Versions: d.Groupe.Versions}
	if d.Groupe.Arret != "" { // saved only: Launch starts it
		g.Arret = "pause"
	}
	if g.Dossier == "" {
		s.mu.Lock()
		g.Dossier = dossierProjetNeuf(g.Nom, s.config.Projets)
		s.mu.Unlock()
	} else if !filepath.IsAbs(g.Dossier) {
		return Mission{}, "", nil, erreurEntree("Give the full path of the development folder (e.g. D:\\Dev\\my-site)")
	}
	m := Mission{ID: aleatoire(8), Phrase: s.masquerSecrets(d.Texte), Etat: "lancee", Cree: time.Now().UTC().Format(time.RFC3339), Mentions: Mentions{}, Questions: []QuestionMission{}, Groupe: g}
	var err error
	if g.Projets, err = s.lignesGroupe(g, d.Groupe.Projets, m.ID); err != nil {
		return Mission{}, "", nil, err
	}
	evenement(&m, "lancee", "group: "+g.Nom)
	missionMu.Lock()
	err = ecrireMission(m)
	missionMu.Unlock()
	if err != nil {
		return Mission{}, "", nil, err
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: qui, Vers: "missions", Mission: m.ID, Action: "mission lancée", Resultat: "multi-projet : " + g.Nom})
	if err := s.ecrireDossierGroupe(m, true); err != nil { // the projects' creation will say so
		fmt.Fprintln(os.Stderr, "multi-project folder:", err)
	}
	s.avancerGroupe(m.ID)
	if g.Arret != "" {
		return m, "The mission is saved: launch it when you want.", []string{}, nil
	}
	return m, "The principal lead reads your goal and prepares the cut: you accept it before anything is created.", []string{}, nil
}

// modifierDemandeGroupe: the form of a group already launched: its goal (told to the principal lead), its name and
// what the next projects start with.
func (s *Serveur) modifierDemandeGroupe(id string, d MissionDemande, qui string) (Mission, error) {
	if err := s.demandeGroupeErr(&d); err != nil {
		return Mission{}, err
	}
	ancien := ""
	m, err := modifierGroupe(id, func(m *Mission) error {
		g, texte := m.Groupe, s.masquerSecrets(d.Texte)
		ancien = g.Dossier
		autre := texte != m.Phrase
		m.Phrase = texte
		if g.Etat == "decoupage" || g.Etat == "accord" { // nothing is created yet: its projects change too
			if g.Dossier = cmpOr(d.Groupe.Dossier, g.Dossier); g.Arret != "" {
				g.Etat = "decoupage" // saved is started again
			}
			if !filepath.IsAbs(g.Dossier) {
				return erreurEntree("Give the full path of the development folder (e.g. D:\\Dev\\my-site)")
			}
			l, err := s.lignesGroupe(g, d.Groupe.Projets, id)
			if err != nil {
				return err
			}
			for i, x := range l { // what the last cut said of a project whose text did not change is still there to start from
				if p := g.projet(x.Nom); p != nil && p.Voulu == x.Voulu {
					l[i].Role, l[i].Demande, l[i].Depend = p.Role, p.Demande, p.Depend
				}
			}
			if g.Etat == "decoupage" || autre || !slices.EqualFunc(l, g.Projets, func(a, b ProjetGroupe) bool { return strings.EqualFold(a.Nom, b.Nom) && a.Voulu == b.Voulu }) {
				g.Projets, g.Etat, g.Arret, g.Prochain, g.Erreur, g.Rejet, g.Echecs = l, "decoupage", "", "", "", "", 0
				if g.Tour++; d.Groupe.Arret != "" {
					g.Arret = "pause"
				}
			} else {
				g.regler(l)
			}
		} else if autre {
			g.noterMessage(MessageGroupe{De: "vous", A: "chef", Genre: "demande", Texte: "The owner changed the goal (above): send each project what it must add or change, and nothing to the others."})
		}
		g.Nom, g.Chefs, g.Autonome, g.Modes, g.Reglages = d.Groupe.Nom, bornerChefs(d.Groupe.Chefs), d.Groupe.Autonome, d.Groupe.Modes, d.Groupe.Reglages
		g.SansPousse, g.Atelier, g.Versions = d.Groupe.SansPousse, d.Groupe.Atelier, d.Groupe.Versions
		evenement(m, "modifiee", "group")
		return nil
	})
	if err == nil {
		if m.Groupe.Etat == "decoupage" {
			arreterPrincipal(id) // on what was asked before
		}
		s.ecrireAudit(LigneAudit{Type: "evenement", De: qui, Vers: "missions", Mission: id, Action: "mission modifiée", Resultat: "multi-projet"})
		if !strings.EqualFold(filepath.Clean(ancien), filepath.Clean(m.Groupe.Dossier)) {
			retirerDossierGroupe(ancien, id)
		}
		if err := s.ecrireDossierGroupe(m, true); err != nil {
			fmt.Fprintln(os.Stderr, "multi-project folder:", err)
		}
		s.avancerGroupe(id)
	}
	return m, err
}

// regler: what the owner sets of each new project (folder, repository, settings), without its request.
func (g *Groupe) regler(l []ProjetGroupe) {
	for _, v := range l {
		if p := g.projet(v.Nom); p != nil {
			p.Dossier, p.GitHub, p.Depot, p.SansPousse, p.Atelier, p.Versions, p.Modes, p.Reglages = v.Dossier, v.GitHub, v.Depot, v.SansPousse, v.Atelier, v.Versions, v.Modes, v.Reglages
		}
	}
}

// apiGroupe: POST /api/missions/{id}/groupe {faire, …}: one move of the owner in a group.
func (s *Serveur) apiGroupe(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Faire   string         `json:"faire"`
		Projet  string         `json:"projet"`
		Texte   string         `json:"texte"`
		ID      string         `json:"id"`
		Projets []ProjetGroupe `json:"projets"` // valider: the lines as the owner set them (repository, settings)
	}
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	id := r.PathValue("id")
	cle, args, err := s.agirGroupe(id, c.Faire, strings.TrimSpace(c.Projet), s.masquerSecrets(strings.TrimSpace(c.Texte)), c.ID, c.Projets)
	if err != nil {
		s.erreurMissionHTTP(w, err)
		return
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "missions", Projet: c.Projet, Mission: id, Action: "groupe: " + c.Faire, Resultat: cle})
	s.avancerGroupe(id)
	m, err := lireMission(id)
	if err != nil {
		s.erreurMissionHTTP(w, err)
		return
	}
	s.ecrireJSON(w, map[string]any{"mission": s.vueMission(m), "message_key": cle, "args": args})
}

func (s *Serveur) agirGroupe(id, faire, projet, texte, idMessage string, lignes []ProjetGroupe) (string, []string, error) {
	args := []string{projet}
	pasLa := erreurMission{http.StatusConflict, "This was already decided: refresh the page."}
	etape := func(etat string, f func(g *Groupe) error) error {
		_, err := modifierGroupe(id, func(m *Mission) error {
			if etat != "" && m.Groupe.Etat != etat {
				return pasLa
			}
			return f(m.Groupe)
		})
		return err
	}
	enAccord := func(g *Groupe) error {
		if g.Etat == "decoupage" || g.Etat == "accord" {
			return erreurEntree("Accept the cut of this group first.")
		}
		return nil
	}
	longueur := func() error {
		if texte == "" || utf8.RuneCountInString(texte) > maxTexteMessage {
			return erreurEntree("Write a text of 2,000 characters at most.")
		}
		return nil
	}
	switch faire {
	case "valider":
		m, err := lireMission(id)
		if err != nil || m.Groupe == nil {
			return "", nil, errMissionInconnue
		}
		// the lines as the owner leaves them: their repository and settings, never their name nor their request
		voulu, err := s.lignesGroupe(m.Groupe, lignes, id)
		if err != nil {
			return "", nil, err
		}
		return "The group starts: its projects are created, then their leads start.", nil, etape("accord", func(g *Groupe) error {
			g.regler(voulu)
			g.Etat = "travail"
			return nil
		})
	case "refaire":
		if err := longueur(); err != nil {
			return "", nil, err
		}
		return "The principal lead prepares the cut again.", nil, etape("accord", func(g *Groupe) error {
			g.Etat, g.Prochain = "decoupage", ""
			g.Remarque = strings.TrimSpace(g.Remarque + "\n" + texte)
			return nil
		})
	case "delier":
		return "“{0}” is unlinked: it goes on alone.", args, s.delierProjet(id, projet, true)
	case "relier":
		return "“{0}” is linked: the principal lead reads its code first.", args, s.relierProjet(id, projet)
	case "creer", "refuser": // a project the principal lead proposes
		cle := map[string]string{"creer": "“{0}” is created.", "refuser": "“{0}” is refused: the principal lead does without it."}[faire]
		return cle, args, etape("", func(g *Groupe) error {
			p := g.projet(projet)
			if p == nil || p.Etat != "propose" {
				return pasLa
			}
			if faire == "creer" {
				p.Etat = "a_creer"
				return nil
			}
			nom := p.Nom
			g.Projets = slices.DeleteFunc(g.Projets, func(p ProjetGroupe) bool { return p.Nom == nom })
			g.noterMessage(MessageGroupe{De: "vous", A: "chef", Genre: "demande", Texte: strings.TrimSpace("The owner refuses the new project " + nom + ": do without it. " + texte)})
			return nil
		})
	case "reessayer":
		return "Trying again.", nil, etape("", func(g *Groupe) error {
			g.Prochain, g.Echecs = "", 0
			for i := range g.Projets {
				if projet == "" || g.Projets[i].Nom == projet {
					g.Projets[i].Erreur = ""
					noterDemarrage(g.Projets[i].Nom, time.Time{})
				}
			}
			return nil
		})
	case "repondre":
		if err := longueur(); err != nil {
			return "", nil, err
		}
		return "Sent to the principal lead.", nil, etape("", func(g *Groupe) error {
			i := slices.IndexFunc(g.Messages, func(x MessageGroupe) bool { return x.ID == idMessage && x.A == "vous" })
			if i < 0 || g.Messages[i].Reponse != "" {
				return pasLa
			}
			g.Prochain = ""
			g.Messages[i].Reponse, g.Messages[i].Repondu = texte, time.Now().UTC().Format(time.RFC3339)
			return nil
		})
	case "essayer":
		return "The projects are tried together now.", nil, etape("", func(g *Groupe) error {
			if err := enAccord(g); err != nil {
				return err
			}
			l := s.suivreGroupe(g)
			if len(l) < 2 || slices.ContainsFunc(l, func(x suiviProjet) bool { return !x.livre || x.reste }) {
				return erreurEntree("Every project of the group must be delivered first.")
			}
			g.Etat, g.Testeur, g.Resultat, g.Essaye, g.Rates, g.Muets = "travail", "", "", nil, 0, 0
			return nil
		})
	}
	return "", nil, erreurMission{http.StatusNotFound, "Unknown action"}
}

// MembreGroupeVue: one project of a group as the Missions page shows it.
type MembreGroupeVue struct {
	Nom    string      `json:"nom"`
	Role   string      `json:"role"`
	Etat   string      `json:"etat"`   // a_creer | propose | lie
	Statut string      `json:"statut"` // a_creer | propose | en_cours | vous | attend | attente | pause | arretee | terminee | perdue
	Attend string      `json:"attend,omitempty"`
	Raison string      `json:"raison,omitempty"`
	Cotes  []JalonCote `json:"cotes,omitempty"`
	Erreur string      `json:"erreur,omitempty"`
	Depend []string    `json:"depend"`
	Besoin []string    `json:"besoin"` // the projects that need it
	Fiche  string      `json:"fiche,omitempty"`
	Avance VoieMission `json:"avance"`
	// the principal lead's requests its lead has not taken up yet
	APrendre int `json:"a_prendre,omitempty"`
	// stopped at a limit of the owner's (arreterSurLimite), its figures
	Limite   string         `json:"limite,omitempty"`
	Pourquoi *MessageMoteur `json:"pourquoi,omitempty"`
	Finit    bool           `json:"finit,omitempty"` // it stops at the end of its milestone
	Phase    string         `json:"phase,omitempty"` // en_cours: what its pilot does (a full quota…), and until when
	Reprise  string         `json:"reprise,omitempty"`
}

// vueGroupe: v completed with the group's state and its projects read now. The whole texts stay out of the list the
// page asks for again and again (entier: the mission's own page).
func (s *Serveur) vueGroupe(m Mission, v *VueMission, entier bool) {
	g := *m.Groupe
	v.Suivie, v.Groupe, v.Membres, v.ChefActif = true, &g, []MembreGroupeVue{}, volEnCours(m.ID+"/principal")
	suivis := map[string]suiviProjet{}
	for _, x := range s.suivreGroupe(&g) {
		suivis[x.Nom] = x
	}
	relais, actifs := lireRelais(), 0
	for _, p := range g.Projets {
		b := MembreGroupeVue{Nom: p.Nom, Role: p.Role, Etat: p.Etat, Statut: p.Etat, Attend: p.Attend, Raison: p.Raison, Cotes: p.Cotes, Erreur: p.Erreur, Fiche: p.Fiche, Depend: append([]string{}, p.Depend...), Besoin: g.dependants(p.Nom)}
		if x, ok := suivis[p.Nom]; ok {
			e, _ := x.pr.LireEtat()
			b.Avance, b.APrendre = VoieMission{Module: "dev", Ref: p.Nom}, len(demandesConfiees(x.pr))
			switch {
			case x.pr.PiloteActif() && e.Phase == "attente_vous":
				b.Statut = "vous"
			case x.actif:
				b.Statut, b.Avance.Actuel = "en_cours", "travaille"
				b.Phase, b.Reprise = e.Phase, e.ReprisePrevue
				b.Finit = relais[p.Nom].Arret == "jalon"
				actifs++
			case x.livre && !x.reste:
				b.Statut = "terminee"
			case x.tenu == "arret" && relais[p.Nom].Arret == "pause":
				b.Statut = "pause"
			case x.tenu != "":
				b.Statut = "arretee"
				if x.tenu == "limite" {
					b.Limite, b.Pourquoi = e.Limite, e.Raison
				}
			case p.Attend != "":
				b.Statut = "attend"
			default:
				b.Statut = "attente"
			}
			s.avancementVoie(&b.Avance, x.pr, e.JalonEnCours)
		} else if p.Etat == "lie" {
			b.Statut = "perdue"
		}
		v.Membres = append(v.Membres, b)
	}
	switch {
	case g.Arret == "jalon":
		v.Statut = "arretee"
		if actifs > 0 {
			v.Statut = "arret_jalon"
		}
	case g.Arret != "":
		v.Statut = map[string]string{"pause": "pause", "arreter": "arretee"}[g.Arret]
	case g.Etat == "decoupage" || g.Etat == "accord" || g.Etat == "essai":
		v.Statut = g.Etat
	case g.Etat == "termine":
		v.Statut = "terminee"
	case actifs == 0 && len(v.Membres) > 0 && !slices.ContainsFunc(v.Membres, func(b MembreGroupeVue) bool { return b.Statut != "pause" && b.Statut != "arretee" }):
		v.Statut = "arretee"
	default:
		v.Statut = "en_cours"
	}
	if entier {
		return
	}
	g.Contrat, g.Resume, g.Messages = "", "", slices.DeleteFunc(slices.Clone(g.Messages), func(x MessageGroupe) bool { return x.A != "vous" || x.Reponse != "" })
	g.Projets, g.Delies = slices.Clone(g.Projets), slices.Clone(g.Delies)
	for _, l := range [][]ProjetGroupe{g.Projets, g.Delies} {
		for i := range l {
			l[i].Voulu, l[i].Demande, l[i].Contrat = "", "", ""
		}
	}
	v.Phrase = couper(v.Phrase, 400)
}

// alertesGroupes: what a group waits for from the owner.
func (s *Serveur) alertesGroupes() []AlerteHub {
	out := []AlerteHub{}
	for _, m := range lireMissions() {
		g := m.Groupe
		if g == nil || g.Arret != "" {
			continue
		}
		dire := func(cle, raison string, args ...any) {
			h := sha256.Sum256([]byte("groupe\x00" + m.ID + "\x00" + cle))
			empreinte := hex.EncodeToString(h[:12])
			out = append(out, AlerteHub{Empreinte: empreinte, Module: "missions", Element: m.ID, Titre: g.Nom, Raison: raison, Args: args,
				Actions: []ActionAlerte{{ID: "voir", Libelle: "View", Page: "#missions/" + m.ID}, ignorerOuRouvrir(empreinte, true)}})
		}
		if g.Etat == "accord" {
			dire("accord"+hacherTexte(g.Resume), "The cut of the projects is ready: read it and accept it.")
		}
		if g.Echecs >= 3 {
			dire("chef", "The principal lead cannot answer: {0}", &MessageMoteur{Cle: g.Erreur})
		}
		for _, p := range g.Projets {
			if p.Etat == "propose" {
				dire("propose"+p.Nom, "The principal lead proposes a new project: {0}", p.Nom)
			}
			if p.Erreur != "" {
				dire("projet"+p.Nom+p.Erreur, "{0}: {1}", p.Nom, &MessageMoteur{Cle: p.Erreur})
			}
		}
		for _, x := range g.Messages {
			if x.A == "vous" && x.Reponse == "" {
				raison := "The principal lead asks you: {0}"
				if x.Genre == "essai" {
					raison = "The projects still fail together after several tries: {0}"
				}
				dire(x.ID, raison, couper(x.Texte, 200))
			}
		}
	}
	return out
}
