package main

// The Dev module: Athanor's projects and their pilots (the code that existed before the hub). It
// wraps that code, it does not rewrite it.

import (
	"math"
	"net/url"
	"strings"
	"time"
)

type moduleDev struct{}

func (moduleDev) ID() string          { return "dev" }
func (moduleDev) Nom() string         { return "Studio" }
func (moduleDev) ProjetCourant() bool { return true }

// Pages: the pages of the selected project (Projects, every project at once, is the hub's).
func (moduleDev) Pages() []PageModule {
	return []PageModule{
		// 3.4.0: five tabs on one line, the others in More, Manage alone at the right
		{Hash: "#suivi", Ordre: 20, Icone: "suivi", Libelle: "Overview"}, {Hash: "#chat", Ordre: 21, Icone: "chat", Libelle: "Chat"},
		{Hash: "#demandes", Ordre: 22, Icone: "demandes", Libelle: "Requests"}, {Hash: "#equipe", Ordre: 23, Icone: "equipe", Libelle: "Team"},
		{Hash: "#deploiement", Ordre: 24, Icone: "deploiement", Libelle: "Deployment"},
		{Hash: "#livraison", Ordre: 25, Icone: "livraison", Libelle: "Delivery", Place: "plus"}, {Hash: "#pourvous", Ordre: 26, Icone: "pourvous", Libelle: "For you", Place: "plus"},
		{Hash: "#acces", Ordre: 27, Icone: "acces", Libelle: "Access", Tour: "coffre", Place: "plus"}, {Hash: "#journal", Ordre: 28, Icone: "journal", Libelle: "Log", Place: "plus"},
		{Hash: "#projet", Ordre: 29, Icone: "projet", Libelle: "Manage", Place: "droite"},
	}
}

// Elements: one per project not archived, its progress, its milestone in progress, what its pilot
// does now (activiteChef) and why it needs the owner.
func (moduleDev) Elements(s *Serveur) []ElementHub {
	var out []ElementHub
	for _, pv := range s.vuesProjets("") {
		if pv.Archive {
			continue
		}
		e := ElementHub{ID: pv.Nom, Titre: pv.Nom, Etat: "inactif", Lien: "#suivi", Projet: pv.Nom, Arret: pv.Arret, Occupe: pv.Occupe, Groupe: pv.Groupe}
		e.Avancement = &Avancement{Texte: "No plan yet"}
		if pv.Jalons > 0 {
			e.Avancement = &Avancement{Fait: pv.EtapeFaits, Total: pv.EtapeJalons, Texte: "{0} / {1} milestones done", Etape: "Milestone {0}/{1}", EtapePlan: pv.Etape, EtapesPlan: pv.Etapes}
		}
		switch {
		case pv.Actif:
			e.Etat, e.Phase, e.Activite, e.Raison, e.Reprise = "actif", pv.Phase, firstNonEmpty(pv.JalonTitre, pv.Jalon), pv.Raison, pv.Reprise
			if p, ok := s.projetParNom(pv.Nom); ok {
				e.Action = s.activiteChef(p)
			}
		case pv.Phase == "termine" || pv.Jalons > 0 && pv.Faits == pv.Jalons:
			e.Etat = "termine"
		case pv.Imprevu: // gone without a stop (a crash): red, as in the projects' menu
			e.Phase = "erreur"
		}
		e.Limite, e.Finit = pv.Limite, pv.Finit
		e.Attente = attenteDev(pv)
		if pv.Besoin == "pour_vous" { // read and left there: it rings no more, in the bell and everywhere (vus.go)
			e.Attente.Actions = []ActionAlerte{{ID: "vu", Libelle: "Mark as seen", Route: "projets/" + url.PathEscape(pv.Nom) + "/vu", Corps: map[string]any{"taches": pv.aVoir}, Distance: true}}
		}
		if !pv.Existe { // its folder is gone (moved, deleted, a drive unplugged): find it again or remove it
			e.Avancement = &Avancement{Texte: "Folder not found"}
			e.Attente = &AttenteElement{Raison: "The folder {0} is no longer there: on Manage, point the project to where it is now (Use another folder) or remove it from the list.", Args: []any{pv.Dossier}, Page: "#projet", Cle: pv.Dossier}
		}
		if g, ok := s.signalProjet(pv.Nom); ok && e.Attente == nil {
			e.Attente = &AttenteElement{Raison: "The pilot reports a blocker: {0}", Args: []any{g.Texte}, Page: "#suivi", Cle: g.ID}
		}
		if r := s.etatRelais(pv.Nom); r != nil && r.Etat == "echec" && e.Attente == nil {
			e.Attente = &AttenteElement{Raison: "Deployment failed ({0}): {1}", Args: []any{r.Jalon, messageOuTexte(r.Message, r.Erreur)}, Page: "#deploiement", Cle: "relais:" + r.Commit}
		}
		if e.Attente == nil {
			e.Attente = attenteVersion(pv.version)
		}
		out = append(out, e)
	}
	return append(out, s.elementsAthanorsIntegres()...)
}

// activiteChef: what the lead of p's running pilot does now. Its log is read forward first (only the new
// lines): only the selected project's log moved on with the pages, so another running project's line on
// Projects, Home and Missions stayed frozen until that project was opened.
func (s *Serveur) activiteChef(p Projet) string {
	j := s.journalDe(p)
	j.Lire(1 << 62)
	activite := ""
	for _, a := range j.Agents() {
		if a.Genre == "chef" && a.Statut != "termine" {
			activite = a.Activite
		}
	}
	return activite
}

// attenteVersion: a version the owner publishes, or that could not come out (outil_github_version.go).
func attenteVersion(v *versionGH) *AttenteElement {
	if v == nil {
		return nil
	}
	raison := ""
	switch v.Etat {
	case "attente":
		raison = "Version {0} is ready: read it, then publish it"
	case "arret":
		raison = "Version {0} could not be published"
	default:
		return nil
	}
	return &AttenteElement{Raison: raison, Args: []any{v.Version}, Page: "#livraison", Cle: "version:" + v.Sha + v.Etat}
}

// attenteDev: what a project waits for from the owner (besoinProjet), with the bell's texts.
func attenteDev(pv ProjetVue) *AttenteElement {
	switch pv.Besoin {
	case "pour_vous":
		n, raison := pv.PourVous-pv.PourVousVus, "{0} tasks on the For you page"
		if n == 1 {
			raison = "1 task on the For you page"
		}
		return &AttenteElement{Raison: raison, Args: []any{n}, Page: "#pourvous", Cle: strings.Join(pv.idsPourVous, ",")}
	case "attente_vous":
		return &AttenteElement{Raison: "Claude is waiting for you", Page: "#pourvous"}
	case "connexion":
		return &AttenteElement{Raison: "Connection problem", Page: "#suivi"}
	case "budget":
		return &AttenteElement{Raison: "API budget or credit used up, Claude is waiting", Page: "#suivi"}
	case "sans_cle":
		return &AttenteElement{Raison: "This project has no key left: choose one", Page: "#projet@gerer-cles"}
	case "imprevu": // a new stop is a new alert (its last line)
		return &AttenteElement{Raison: "The pilot stopped unexpectedly: Start picks it up where it stopped.", Page: "#suivi", Cle: "imprevu:" + pv.DerniereLigne}
	}
	return nil
}

func (moduleDev) Resume(s *Serveur) ResumeModule {
	enCours, besoins := 0, 0
	for _, p := range s.vuesProjets("") {
		if p.Archive {
			continue
		}
		if p.Actif {
			enCours++
		}
		if p.Besoin != "" {
			besoins++
		}
	}
	distants := 0
	for _, x := range s.projetsIntegres() { // a linked Athanor's projects brought in (athanors_integres.go)
		distants++
		enCours += boolInt(x.enLigne && x.p.Actif)
		besoins += boolInt(x.enLigne && x.p.Besoin != "")
	}
	r := ResumeModule{Stats: []StatModule{
		{Cle: "Projects running", Valeur: enCours, Page: "#global"},
		{Cle: "Milestones done today", Valeur: jalonsDuJour(fichierJalonsFaits(), time.Now()), Page: "#global"},
		{Cle: "Projects that need you", Valeur: besoins, Page: "#global"},
	}, Besoin: besoins, Etat: "inactif"}
	if distants > 0 {
		r.Stats = append(r.Stats, StatModule{Cle: "Remote projects", Valeur: distants, Page: "#global"})
	}
	s.mu.Lock()
	projets := append([]Projet{}, s.config.Projets...)
	s.mu.Unlock()
	q := quotaActuel(projets)
	if v := valeurQuota(q); v != nil {
		r.Stats = append(r.Stats, StatModule{Cle: "Quota used", Valeur: v, Page: "#suivi"}) // the terminal's figure
		r.Quota = q
	}
	switch {
	case besoins > 0, q != nil && q.Statut == "rejected":
		r.Etat = "attention"
	case enCours > 0:
		r.Etat = "ok"
	}
	return r
}

// valeurQuota: the quota figure of the tile, the most used window in percent, else its status
// (allowed, allowed_warning, rejected); nil when no log said anything about it.
func valeurQuota(q *EtatQuota) any {
	if q == nil {
		return nil
	}
	plus := -1.0
	for _, f := range q.Fenetres {
		if f.Utilisation != nil && *f.Utilisation > plus {
			plus = *f.Utilisation
		}
	}
	if plus < 0 {
		return q.Statut
	}
	return int(math.Round(plus * 100))
}

// besoinProjet: why a project needs the user ("" = it does not), the only place of this rule (the web
// interface reads the besoin field): tasks on the For you page not marked as seen, or a pilot waiting for them.
func besoinProjet(pv ProjetVue) string {
	if pv.Archive {
		return ""
	}
	if pv.PourVous > pv.PourVousVus {
		return "pour_vous"
	}
	if pv.Actif && (pv.Phase == "attente_vous" || pv.Phase == "connexion" || pv.Phase == "budget") {
		return pv.Phase
	}
	if pv.sansCle && pv.Phase != "termine" {
		return "sans_cle"
	}
	if pv.Imprevu {
		return "imprevu"
	}
	return ""
}
func (moduleDev) Tutoriel() []EtapeTutoriel {
	return []EtapeTutoriel{
		{Titre: "Your projects", Texte: "Each project has its folder, its plan and its pilot. Choose one here, or create a new one from this list.", Cible: "#sel-projet"},
		{Titre: "The plan", Texte: "Claude splits the work into milestones. Each one is built, checked, then ticked here: you see what is done and what is left.", Cible: ".bloc-plan", Page: "#suivi"},
		{Titre: "The pilot", Texte: "Start launches the pilot: Claude works cycle after cycle, one milestone each time. Stop halts it; Start carries on where it was.", Cible: `[data-act="demarrer"], [data-act="arreter"]`, Page: "#suivi"},
		{Titre: "Requests", Texte: "Ask for a change or a new feature at any time: it waits in the queue and joins the plan at the next cycle.", Cible: `#onglets-module a[data-page="demandes"]`},
		{Titre: "For you", Texte: "What only you can do (create an account, give a key, check something by hand) waits here, step by step. Claude goes on with the rest meanwhile.", Cible: `#onglets-module > a[data-page="pourvous"], .onglet-plus-bouton`}, // in More: the tour shows More
		{Titre: "Chat", Texte: "Talk with Claude about the project: ask a question, explain an idea. This tutorial stays at the top of the Guide.", Cible: `#onglets-module a[data-page="chat"]`},
	}
}

// The Dev module on the bus: etat_projet gives a project's progress (no path, no value).
func (moduleDev) Actions() []string { return []string{"etat_projet"} }

// Risque: etat_projet only reads (risqueBus).
func (moduleDev) Risque(string) string { return "lecture" }

func (moduleDev) Recevoir(s *Serveur, m MessageHub) (MessageHub, error) {
	for _, pv := range s.vuesProjets("") {
		if pv.Nom == m.Projet {
			return MessageHub{Donnees: map[string]any{"nom": pv.Nom, "actif": pv.Actif, "phase": pv.Phase,
				"jalon": firstNonEmpty(pv.JalonTitre, pv.Jalon), "faits": pv.Faits, "jalons": pv.Jalons, "besoin": pv.Besoin}}, nil
		}
	}
	return refusBus("unknown project"), nil
}
