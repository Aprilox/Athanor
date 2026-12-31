package main

// What makes a group of linked projects go forward, every few seconds and with no session of Claude open for it: the
// projects created, the leads started (a few at a time), those that wait for another one let go again, what waits
// for the principal lead given to it, the projects tried together once they are all delivered. And the owner's
// moves: a project unlinked, linked (again), the whole group stopped or started.

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	reessaiChef  = 10 * time.Minute // a lead that stopped by itself is not started again before
	maxEssaisKO  = 5                // whole tests failed in a row: the owner decides
	graceDemarre = 2 * time.Minute  // a pilot just started has not said yet that it runs
)

// enFondGroupe: a long step out of the way (the tests run it at once).
var enFondGroupe = func(f func()) { go f() }

var groupesVol struct {
	sync.Mutex
	cles     map[string]bool
	demarres map[string]time.Time // project → when its lead was last started here
}

// enVol: f in the background, unless the same step (cle) already runs.
func enVol(cle string, f func()) {
	groupesVol.Lock()
	if groupesVol.cles[cle] {
		groupesVol.Unlock()
		return
	}
	if groupesVol.cles == nil {
		groupesVol.cles = map[string]bool{}
	}
	groupesVol.cles[cle] = true
	groupesVol.Unlock()
	enFondGroupe(func() {
		defer func() {
			groupesVol.Lock()
			delete(groupesVol.cles, cle)
			groupesVol.Unlock()
		}()
		f()
	})
}

func volEnCours(cle string) bool {
	groupesVol.Lock()
	defer groupesVol.Unlock()
	return groupesVol.cles[cle]
}

func dernierDemarrage(projet string) time.Time {
	groupesVol.Lock()
	defer groupesVol.Unlock()
	return groupesVol.demarres[projet]
}

func noterDemarrage(projet string, t time.Time) {
	groupesVol.Lock()
	defer groupesVol.Unlock()
	if groupesVol.demarres == nil {
		groupesVol.demarres = map[string]time.Time{}
	}
	groupesVol.demarres[projet] = t
}

// groupesFond (main.go).
func (s *Serveur) groupesFond() {
	restes, _ := filepath.Glob(filepath.Join(s.kitCourant().Journaux(), ".group-*.txt"))
	dossiers, _ := filepath.Glob(filepath.Join(os.TempDir(), "athanor-group-*"))
	for _, f := range append(restes, dossiers...) { // what the sessions stopped or left behind had written
		if i, err := os.Stat(f); err == nil && time.Since(i.ModTime()) > 2*dureePrincipal {
			_ = os.RemoveAll(f)
		}
	}
	s.relancerPrincipaux()
	for range time.Tick(10 * time.Second) {
		s.avancerGroupes()
	}
}

// relancerPrincipaux: Athanor just opened (an update, the computer restarted), or the owner changed the keys: the principal
// leads that waited after a failure try at once.
func (s *Serveur) relancerPrincipaux() {
	for _, m := range lireMissions() {
		if m.Groupe != nil && m.Groupe.Prochain != "" {
			_, _ = modifierGroupe(m.ID, func(m *Mission) error {
				m.Groupe.Prochain, m.Groupe.Echecs = "", 0
				return nil
			})
		}
	}
}

func (s *Serveur) avancerGroupes() {
	for _, m := range lireMissions() {
		if m.Groupe != nil {
			s.avancerGroupe(m.ID)
		}
	}
}

// suiviProjet: a linked project as it is now.
type suiviProjet struct {
	ProjetGroupe
	pr     Projet
	actif  bool   // its lead is at work (or was just started)
	occupe bool   // and takes one of the group's places: not while it only waits for the owner
	reste  bool   // it has work left
	livre  bool   // delivered
	tenu   string // why its lead is not started: arret (stopped by the owner) | limite (by a limit of theirs) | fini (it ended by itself, undelivered)
}

func (s *Serveur) suivreGroupe(g *Groupe) []suiviProjet {
	var l []suiviProjet
	relais := lireRelais()
	for _, p := range g.Projets {
		pr, ok := s.projetLocalChat(p.Nom)
		if p.Etat != "lie" || !ok {
			continue
		}
		e, _ := pr.LireEtat()
		x := suiviProjet{ProjetGroupe: p, pr: pr, livre: projetLivre(pr)}
		x.actif = pr.PiloteActif() || time.Since(dernierDemarrage(p.Nom)) < graceDemarre
		x.occupe = x.actif && !(pr.PiloteActif() && e.Phase == "attente_vous")
		x.reste = !x.livre || len(pr.LireFileAttente()) > 0 || len(demandesConfiees(pr)) > 0 || !nouveauDepuisLivraison(pr.Dossier).Vide()
		switch {
		case x.actif:
		case relais[p.Nom].Arret != "":
			x.tenu = "arret"
		case e.Phase == "arrete" && e.Limite != "": // started again, it would stop at once, again and again
			x.tenu = "limite"
		case !x.livre && e.Phase == "termine":
			x.tenu = "fini" // its work time limit, for instance: Start goes on
		}
		l = append(l, x)
	}
	return l
}

// etatProjetGroupe: where project p stands, in the words given to the leads.
func (s *Serveur) etatProjetGroupe(p ProjetGroupe) string {
	pr, ok := s.projetLocalChat(p.Nom)
	if !ok {
		return "not created yet"
	}
	p.Etat = "lie" // one of the owner's, read before the cut is accepted
	plan, avance := pr.LirePlan(), "no plan yet"
	if len(plan) > 0 {
		faits := 0
		for _, j := range plan {
			if j.Fait {
				faits++
			}
		}
		avance = fmt.Sprintf("%d of %d milestones done", faits, len(plan))
	}
	x := s.suivreGroupe(&Groupe{Projets: []ProjetGroupe{p}})[0]
	switch {
	case x.livre && !x.reste:
		return "FINISHED and delivered (" + avance + ")"
	case x.livre:
		return "delivered once, new work under way (" + avance + ")"
	case x.tenu != "":
		return "STOPPED for now, unfinished (" + avance + ")"
	case p.Attend != "":
		return "waits for " + p.Attend + " (" + avance + ")"
	}
	for _, c := range p.Cotes {
		avance += ", " + c.Jalon + " set aside until " + c.Attend + " is ready"
	}
	return "in progress (" + avance + ")"
}

// avancerGroupe: one step of group mission id.
func (s *Serveur) avancerGroupe(id string) {
	m, err := lireMission(id)
	if err != nil || m.Groupe == nil {
		return
	}
	m = s.suivreOrdinateur(m)
	enVol(id+"/fichiers", func() {
		if x, err := lireMission(id); err == nil { // not deleted meanwhile
			s.ecrireFichiersGroupe(x)
		}
	})
	if m.Groupe.Arret != "" || s.coffre != nil && s.coffre.Urgence() != "" {
		return
	}
	if m, err = s.aiguillerGroupe(id); err != nil {
		return
	}
	g := m.Groupe
	quand, _ := time.Parse(time.RFC3339, g.Prochain)
	if (g.Etat == "decoupage" || g.Etat != "accord" && len(g.pourPrincipal()) > 0) && time.Now().After(quand) {
		enVol(id+"/principal", func() { s.appelerPrincipal(id) })
	}
	if g.Etat == "decoupage" || g.Etat == "accord" {
		return
	}
	if slices.ContainsFunc(g.Projets, func(p ProjetGroupe) bool { return p.Etat == "a_creer" && p.Erreur == "" }) {
		enVol(id+"/creation", func() { s.creerProjetsGroupe(id) })
	}
	enVol(id+"/chefs", func() { s.lancerChefs(id) })
}

// aiguillerGroupe: the waits that are over, and the questions nobody would answer: their project is finished or
// stopped, the principal lead takes them.
func (s *Serveur) aiguillerGroupe(id string) (Mission, error) {
	m, err := lireMission(id)
	if err != nil || m.Groupe == nil {
		return m, err
	}
	g := m.Groupe
	l := map[string]suiviProjet{}
	for _, x := range s.suivreGroupe(g) {
		if x.livre && len(demandesConfiees(x.pr)) > 0 { // delivered without them: they reopen it
			if err := s.remettreDemandes(x.pr); err != nil {
				fmt.Fprintln(os.Stderr, "multi-project request:", err)
			}
		}
		l[strings.ToLower(x.Nom)] = x
	}
	pret := func(attend, t string) bool {
		x, la := l[strings.ToLower(attend)]
		return !la || x.livre && !x.reste || x.FicheT > t
	}
	finiAttente := func(p ProjetGroupe) bool { return p.Attend != "" && pret(p.Attend, p.AttendT) }
	type cotes struct {
		reste  []JalonCote
		bloque bool
	}
	revus := map[string]cotes{} // the projects whose milestones set aside change (groupe_cote.go)
	for _, p := range g.Projets {
		x, la := l[strings.ToLower(p.Nom)]
		if len(p.Cotes) == 0 || !la {
			continue
		}
		plan, err := lireBorne(x.pr.Plan(), 4<<20)
		if err != nil {
			continue
		}
		reste, bloque := revoirCotes(p, plan, pret)
		if bloque = bloque && p.Attend == ""; bloque || len(reste) != len(p.Cotes) {
			revus[p.Nom] = cotes{reste, bloque}
		}
	}
	aRediriger := func(x MessageGroupe) bool {
		if x.Genre != "question" || x.Reponse != "" || x.A == "chef" || x.A == "vous" {
			return false
		}
		y, la := l[strings.ToLower(x.A)]
		return !la || !y.actif && (!y.reste || y.tenu != "")
	}
	if !slices.ContainsFunc(g.Projets, finiAttente) && !slices.ContainsFunc(g.Messages, aRediriger) && len(revus) == 0 {
		return m, nil
	}
	m, err = modifierGroupe(id, func(m *Mission) error {
		for i := range m.Groupe.Projets {
			p := &m.Groupe.Projets[i]
			if finiAttente(*p) {
				p.Attend, p.AttendT, p.Raison = "", "", ""
			}
			r, la := revus[p.Nom]
			if !la {
				continue
			}
			p.Cotes = slices.DeleteFunc(p.Cotes, func(c JalonCote) bool { // one set aside meanwhile stays
				return pret(c.Attend, c.T) || !slices.Contains(r.reste, c) && slices.Contains(g.projet(p.Nom).Cotes, c)
			})
			if r.bloque && len(p.Cotes) > 0 {
				p.Attend, p.AttendT, p.Raison = p.Cotes[0].Attend, p.Cotes[0].T, p.Cotes[0].Jalon+": "+p.Cotes[0].Raison
			}
		}
		for i := range m.Groupe.Messages {
			if x := &m.Groupe.Messages[i]; aRediriger(*x) {
				x.Texte, x.A = "(to "+x.A+", who is not at work) "+x.Texte, "chef"
			}
		}
		return nil
	})
	for nom, r := range revus {
		x := l[strings.ToLower(nom)]
		if p := m.Groupe; err != nil || p == nil || p.projet(nom) == nil {
			continue
		} else if e := s.ecrireCotes(x.pr, p.projet(nom).Cotes); e != nil {
			fmt.Fprintln(os.Stderr, "multi-project milestones:", nom+":", e)
		}
		if r.bloque && x.actif {
			s.arreterEnAttente(x.pr)
		}
	}
	return m, err
}

// arreterEnAttente: pr has nothing left to do without another project: its pilot stops at the end of its cycle, and is
// started again when that one is ready.
func (s *Serveur) arreterEnAttente(pr Projet) {
	enVol(pr.Nom+"/attente", func() {
		if _, err := s.demanderArretApresCycle(pr); err != nil {
			s.ecrireAudit(LigneAudit{Type: "evenement", De: "hub", Vers: "pilote", Projet: pr.Nom, Action: "groupe: attente", Resultat: "erreur : " + err.Error()})
		}
	})
}

// enLien: the principal lead has not said yet how this project just linked fits the others: it waits for that.
func (g *Groupe) enLien(nom string) bool {
	return slices.ContainsFunc(g.Messages, func(x MessageGroupe) bool {
		return x.Genre == "lien" && x.Reponse == "" && strings.EqualFold(x.Texte, nom)
	})
}

// lancerChefs: the leads that have work started, as many as the group allows at once, those the others need first;
// then what follows when none is left at work (finGroupe).
func (s *Serveur) lancerChefs(id string) {
	m, err := lireMission(id)
	if err != nil || m.Groupe == nil || m.Groupe.Arret != "" {
		return
	}
	g := m.Groupe
	l := s.suivreGroupe(g)
	places, actifs := g.Chefs, 0
	var prets []suiviProjet
	for _, x := range l {
		if x.occupe {
			places--
		}
		if x.actif {
			actifs++
		} else if x.reste && x.tenu == "" && x.Attend == "" && !g.enLien(x.Nom) {
			prets = append(prets, x)
		}
	}
	slices.SortStableFunc(prets, func(a, b suiviProjet) int { return len(g.dependants(b.Nom)) - len(g.dependants(a.Nom)) })
	for _, x := range prets {
		if places <= 0 {
			break
		}
		if time.Since(dernierDemarrage(x.Nom)) < reessaiChef {
			continue
		}
		noterDemarrage(x.Nom, time.Now())
		_, err := demarrerPiloteProjet(s, x.pr)
		if err != nil && err.Error() == texteLivreRienDeNeuf {
			err = nil
		} else if err == nil {
			places--
		} else {
			noterDemarrage(x.Nom, time.Now().Add(-graceDemarre)) // not at work, and not tried again at once
		}
		if t := errTexte(err); t != x.Erreur {
			_, _ = modifierGroupe(id, func(m *Mission) error {
				if p := m.Groupe.projet(x.Nom); p != nil {
					p.Erreur = s.masquerSecrets(couper(t, 300))
				}
				return nil
			})
		}
	}
	switch {
	case actifs == 0 && len(prets) == 0:
		s.finGroupe(id, l)
	case g.Etat == "termine": // new work: done again once it is delivered and tried
		_, _ = modifierGroupe(id, func(m *Mission) error { m.Groupe.Etat, m.Groupe.Resultat = "travail", ""; return nil })
	}
}

// empreintesLivraison: what each project's last delivery was, to know what a whole test was made on.
func empreintesLivraison(l []suiviProjet) map[string]string {
	e := map[string]string{}
	for _, x := range l {
		e[x.Nom] = hacherTexte(lireTexteLivraison(fichierLivraison(x.pr.Atelier())))
	}
	return e
}

// finGroupe: no lead at work and none to start: everything is delivered (the whole test, then the end), or every
// project left waits for another.
func (s *Serveur) finGroupe(id string, l []suiviProjet) {
	var demande func() error
	m, err := modifierGroupe(id, func(m *Mission) error {
		g := m.Groupe
		if len(l) == 0 || len(g.pourPrincipal()) > 0 || slices.ContainsFunc(g.Projets, func(p ProjetGroupe) bool { return p.Etat != "lie" }) {
			return errRienAFaire
		}
		bloque := false
		for _, x := range l {
			switch {
			case x.tenu != "":
				return errRienAFaire // the owner's: nothing goes on without it
			case x.reste && x.Attend != "":
				bloque = true
			case x.reste:
				return errRienAFaire
			}
		}
		if bloque {
			g.noterMessage(MessageGroupe{De: "athanor", A: "chef", Genre: "blocage"})
			return nil
		}
		if g.Etat == "termine" {
			return errRienAFaire
		}
		e := empreintesLivraison(l)
		if g.Etat == "essai" && g.Resultat == "ok" {
			// what was delivered while the test ran was not in it; the test's own project delivered it afterwards
			sans := func(e map[string]string) map[string]string { c := maps.Clone(e); delete(c, g.Testeur); return c }
			if maps.Equal(sans(g.Essaye), sans(e)) {
				g.Etat, g.Essaye, g.Rates, g.Muets = "termine", e, 0, 0
				evenement(m, "terminee", "")
				return nil
			}
			g.Etat = "travail"
		}
		if g.Etat == "essai" { // delivered without saying how the test went
			if g.Muets++; g.Muets >= 2 {
				g.Etat, g.Resultat = "termine", "muet"
				return nil
			}
		}
		if len(l) < 2 || maps.Equal(g.Essaye, e) {
			g.Etat = "termine"
			evenement(m, "terminee", "")
			return nil
		}
		// the project that uses the most of the others runs the test
		t := slices.MaxFunc(l, func(a, b suiviProjet) int { return len(a.Depend) - len(b.Depend) })
		g.Etat, g.Testeur, g.Resultat = "essai", t.Nom, ""
		evenement(m, "groupe_essai", t.Nom)
		demande = func() error {
			_, _, err := s.ajouterDemande(t.pr, "Whole test of the group", texteEssaiGroupe(g, t.Nom))
			return err
		}
		return nil
	})
	if err != nil {
		return
	}
	if demande != nil {
		if err := demande(); err != nil {
			fmt.Fprintln(os.Stderr, "multi-project test:", err)
			_, _ = modifierGroupe(id, func(m *Mission) error { m.Groupe.Etat = "travail"; return nil })
		}
		noterDemarrage(m.Groupe.Testeur, time.Time{}) // started at once
	}
	if m.Groupe.Etat == "termine" {
		cle := "groupe_t"
		if m.Groupe.Resultat == "muet" {
			cle = "groupe_muet_t"
		}
		s.notifierAppareils(MessagePush{Titre: s.textePush("groupe") + " · " + m.Groupe.Nom, Texte: s.textePush(cle), URL: "/#missions/" + id, Tag: "groupe-" + id})
	}
}

var errRienAFaire = erreurEntree("nothing to do") // a change of a group that turned out not to be one: nothing is written

// texteEssaiGroupe: the request of the project that tries them all together.
func texteEssaiGroupe(g *Groupe, testeur string) string {
	var l []string
	for _, p := range g.Projets {
		if p.Etat == "lie" && p.Nom != testeur {
			l = append(l, "- "+p.Nom+": "+p.Role+" Its last commit is in `"+cheminCopie(p.Nom)+"`.")
		}
	}
	return `Every project of the group "` + g.Nom + `" is delivered. Now try them TOGETHER, for real: this project and the others running at the same time, talking to each other as the common contract says (` + "`.athanor/group/CONTRACT.md`" + `).

The other projects:
` + strings.Join(l, "\n") + `

1. Work on copies: copy each project's folder into a new temporary folder outside the project (` + "`mktemp -d`" + `), install and build it there as its README says, and start it with test settings (other ports, a throwaway database, invented accounts). Never against a real server, a real account or real money.
2. Play the main journeys of the goal from one end to the other, across the projects: the normal cases, a refused access, a project that stops and comes back. Look at what each side really receives, not only at the answer codes.
3. What is wrong in THIS project: correct it here, with its test. What is wrong in another project, or in the contract: do not touch the copies, note precisely what was sent, what came back and what the contract says.
4. Keep the script that starts and checks it all in this project when it is worth running again (it finds the other projects by a variable or an argument, never by a path of ` + "`.athanor`" + `).
5. Stop everything you started, delete the temporary copies.
6. LAST STEP, before delivering: call the ` + "`groupe_essai`" + ` tool of athanor-hub once with the result. "ok" only if you saw the projects work together; a part that could not be tried here (a machine, a service, a licence that is missing) is said in the details.
`
}

// creerProjetsGroupe: the group's projects not there yet, created one by one (or the mission added to an existing
// one as its next request); a failure is said on its line, the others go on.
func (s *Serveur) creerProjetsGroupe(id string) {
	m, err := lireMission(id)
	if err != nil || m.Groupe == nil {
		return
	}
	for _, p := range m.Groupe.Projets {
		if p.Etat != "a_creer" || p.Erreur != "" {
			continue
		}
		erreur, cree := s.creerProjetGroupe(m, p)
		_, _ = modifierGroupe(id, func(m *Mission) error {
			x := m.Groupe.projet(p.Nom)
			if x == nil {
				return errRienAFaire // unlinked meanwhile
			}
			x.Erreur = s.masquerSecrets(couper(erreur, 400))
			if cree {
				x.Etat = "lie"
				evenement(m, "groupe_projet", p.Nom)
			}
			return nil
		})
	}
}

func (s *Serveur) creerProjetGroupe(m Mission, p ProjetGroupe) (erreur string, cree bool) {
	g := m.Groupe
	if pr, ok := s.projetLocalChat(p.Nom); ok {
		if l, ailleurs := groupeDe(pr.Nom); ailleurs && l.Mission != m.ID {
			return "This project is already in another group: unlink it there first.", false
		}
		_, _, err := s.ajouterDemande(pr, couper(cmpOr(strings.SplitN(m.Phrase, "\n", 2)[0], g.Nom), 60), p.Demande)
		return errTexte(err), err == nil
	}
	a := ActionChat{Type: "projet", Projet: p.Nom, Dossier: cmpOr(p.Dossier, filepath.Join(g.Dossier, p.Nom)), Texte: p.Demande,
		Modes: g.Modes, GitHub: p.GitHub, Depot: p.Depot, SansPousse: g.SansPousse, Atelier: g.Atelier, Versions: g.Versions, Reglages: g.Reglages}
	if p.Modes != nil { // its own settings, instead of the group's
		a.Modes, a.Reglages, a.SansPousse, a.Atelier, a.Versions = p.Modes, p.Reglages, p.SansPousse, p.Atelier, p.Versions
	}
	c := s.carteActionChat(a)
	if c.Erreur != "" {
		return c.Erreur, false
	}
	s.mu.Lock()
	choisi := s.config.ProjetActif
	s.mu.Unlock()
	pr, cree, err := s.creerProjetCarte(c.ActionChat, "missions")
	s.mu.Lock() // created in the background: the project the owner has in front of them stays
	if choisi != "" && s.config.ProjetActif == p.Nom {
		s.config.ProjetActif = choisi
		_ = ecrireConfig(s.config)
	}
	s.mu.Unlock()
	if err != nil && cree { // never a pilot that would run without what the form said: Start once it is settled
		noterArret(pr.Nom, "pause")
	}
	return errTexte(err), cree
}

// delierProjet: nom leaves its group with what it needs to go on alone (its contract stays in its workshop), and
// what a later link starts from is kept; garde false: the project itself goes, nothing is kept.
func (s *Serveur) delierProjet(id, nom string, garde bool) error {
	commit := ""
	pr, la := s.projetLocalChat(nom)
	if la {
		commit, _ = gitSortie(pr.Dossier, "rev-parse", "--verify", "--quiet", "HEAD")
	}
	_, err := modifierGroupe(id, func(m *Mission) error {
		g := m.Groupe
		g.Delies = slices.DeleteFunc(g.Delies, func(p ProjetGroupe) bool { return strings.EqualFold(p.Nom, nom) })
		p := g.projet(nom)
		if p == nil {
			if !garde {
				return nil
			}
			return erreurEntree("This project is not in this group.")
		}
		x := *p
		if garde && x.Etat == "lie" {
			x.Delie, x.Commit, x.Contrat = time.Now().Format("2006-01-02"), commit, g.Contrat
			x.Attend, x.AttendT, x.Raison, x.Cotes, x.ParGroupe, x.Demande = "", "", "", nil, false, ""
			g.Delies = append(g.Delies, x)
		}
		g.Projets = slices.DeleteFunc(g.Projets, func(p ProjetGroupe) bool { return strings.EqualFold(p.Nom, nom) })
		for i := range g.Messages { // what it asked is no longer waited for
			if y := &g.Messages[i]; y.Reponse == "" && (strings.EqualFold(y.De, nom) || y.Genre == "lien" && strings.EqualFold(y.Texte, nom)) {
				y.Reponse = "—"
			}
		}
		if x.Etat == "lie" {
			g.noterMessage(MessageGroupe{De: "athanor", A: "tous", Genre: "delie", Texte: x.Nom})
		}
		if strings.EqualFold(g.Testeur, nom) && g.Etat == "essai" {
			g.Etat, g.Testeur = "travail", ""
		}
		delete(g.Essaye, x.Nom)
		evenement(m, "groupe_delie", x.Nom)
		return nil
	})
	if err == nil && la {
		s.retirerFichiersGroupe(pr)
	}
	return err
}

// relierProjet: an existing project linked to group id, with what the group kept of it when it was in it before.
// The principal lead then reads the real code of each and says what must change (texteAttente).
func (s *Serveur) relierProjet(id, nom string) error {
	pr, ok := s.projetLocalChat(nom)
	if !ok {
		return erreurEntree("Unknown project: choose one of yours.")
	}
	if _, pris := groupeDe(pr.Nom); pris {
		return erreurEntree("This project is already in a group: unlink it there first.")
	}
	_, err := modifierGroupe(id, func(m *Mission) error {
		g := m.Groupe
		switch {
		case g.Etat == "decoupage" || g.Etat == "accord":
			return erreurEntree("Accept the cut of this group first.")
		case g.projet(pr.Nom) != nil:
			return erreurEntree("This project is already in a group: unlink it there first.")
		case len(g.Projets) >= maxProjetsGroupe:
			return erreurEntree("A group holds 8 projects at most.")
		}
		p := ProjetGroupe{Nom: pr.Nom}
		if i := slices.IndexFunc(g.Delies, func(x ProjetGroupe) bool { return strings.EqualFold(x.Nom, pr.Nom) }); i >= 0 {
			p = g.Delies[i]
			g.Delies = slices.Delete(g.Delies, i, i+1)
		}
		p.Nom, p.Etat, p.Erreur = pr.Nom, "lie", ""
		g.Projets = append(g.Projets, p)
		g.noterMessage(MessageGroupe{De: "vous", A: "chef", Genre: "lien", Texte: pr.Nom})
		g.Etat, g.Testeur, g.Resultat, g.Essaye, g.Rates, g.Muets = "travail", "", "", nil, 0, 0 // tried together before it is said to be done
		g.Prochain = ""
		evenement(m, "groupe_lie", pr.Nom)
		return nil
	})
	return err
}

// renommerDansGroupes: a renamed project keeps its place (linked or not).
func renommerDansGroupes(ancien, nouveau string) {
	change := func(x *string) {
		if strings.EqualFold(*x, ancien) {
			*x = nouveau
		}
	}
	for _, m := range lireMissions() {
		if m.Groupe == nil || m.Groupe.projet(ancien) == nil && !slices.ContainsFunc(m.Groupe.Delies, func(p ProjetGroupe) bool { return strings.EqualFold(p.Nom, ancien) }) {
			continue
		}
		_, _ = modifierGroupe(m.ID, func(m *Mission) error {
			g := m.Groupe
			for _, l := range [][]ProjetGroupe{g.Projets, g.Delies} {
				for i := range l {
					change(&l[i].Nom)
					change(&l[i].Attend)
					for k := range l[i].Cotes {
						change(&l[i].Cotes[k].Attend)
					}
					for k := range l[i].Depend {
						change(&l[i].Depend[k])
					}
				}
			}
			for i := range g.Messages {
				change(&g.Messages[i].De)
				change(&g.Messages[i].A)
				if x := &g.Messages[i]; x.Genre == "lien" || x.Genre == "delie" {
					change(&x.Texte)
				}
			}
			change(&g.Testeur)
			if g.Reserve != nil {
				change(&g.Reserve.Projet)
			}
			if e, ok := g.Essaye[ancien]; ok {
				delete(g.Essaye, ancien)
				g.Essaye[nouveau] = e
			}
			return nil
		})
	}
}

// oublierDansGroupes: project nom archived (garde: a later link finds it again) or removed.
func (s *Serveur) oublierDansGroupes(nom string, garde bool) {
	for _, m := range lireMissions() {
		if m.Groupe != nil && (m.Groupe.projet(nom) != nil || !garde && slices.ContainsFunc(m.Groupe.Delies, func(p ProjetGroupe) bool { return strings.EqualFold(p.Nom, nom) })) {
			if err := s.delierProjet(m.ID, nom, garde); err != nil {
				fmt.Fprintln(os.Stderr, "multi-project:", err)
			}
		}
	}
}

// tenirGroupe: the whole group paused or stopped now (sorte pause | arreter), stopped once each project under way has
// finished its milestone (jalon), or started again (""): a project the owner had stopped alone stays so.
func (s *Serveur) tenirGroupe(id, sorte string) error {
	if sorte == "" {
		m, err := modifierGroupe(id, func(m *Mission) error {
			g := m.Groupe
			g.Arret, g.Prochain, g.Echecs, g.Erreur = "", "", 0, ""
			// a project the owner stopped alone stays stopped, unless Start would then start nothing at all
			tous := !slices.ContainsFunc(s.suivreGroupe(g), func(x suiviProjet) bool { return x.actif || x.ParGroupe && x.reste })
			for i := range g.Projets {
				if g.Projets[i].ParGroupe || tous && g.Projets[i].Etat == "lie" {
					if pr, ok := s.projetLocalChat(g.Projets[i].Nom); ok && pr.PiloteActif() { // it was finishing its milestone
						if err := retirerStop(pr); err != nil {
							return err
						}
						marqueAuto(pr, true)
					}
					pauserProjet(g.Projets[i].Nom, false)
					noterArret(g.Projets[i].Nom, "")
					noterDemarrage(g.Projets[i].Nom, time.Time{})
					g.Projets[i].ParGroupe = false
				}
			}
			return nil
		})
		if err == nil {
			s.avancerGroupe(m.ID)
		}
		return err
	}
	var arreter []Projet
	if _, err := modifierGroupe(id, func(m *Mission) error {
		m.Groupe.Arret = sorte // first: nothing starts while the leads end
		if sorte != "jalon" {  // else the principal lead ends what it settles
			m.Groupe.Tour++
		}
		relais := lireRelais()
		for i := range m.Groupe.Projets {
			p := &m.Groupe.Projets[i]
			if pr, ok := s.projetLocalChat(p.Nom); ok && p.Etat == "lie" && (relais[p.Nom].Arret == "" || relais[p.Nom].Arret == "jalon" && pr.PiloteActif()) {
				p.ParGroupe = true
				arreter = append(arreter, pr)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if sorte != "jalon" {
		arreterPrincipal(id)
	}
	erreurs := make([]error, len(arreter))
	var attente sync.WaitGroup
	for i, pr := range arreter {
		attente.Go(func() {
			if sorte == "jalon" {
				erreurs[i] = s.finirJalon(pr)
			} else if pr.PiloteActif() || time.Since(dernierDemarrage(pr.Nom)) < graceDemarre {
				erreurs[i] = s.arreterProjet(pr, sorte)
			} else {
				pauserProjet(pr.Nom, true)
				noterArret(pr.Nom, map[string]string{"arreter": "arret", "pause": "pause"}[sorte])
			}
			noterDemarrage(pr.Nom, time.Time{})
		})
	}
	attente.Wait()
	return cmpErreur(erreurs)
}

// finirJalon: p's pilot stops at the end of its milestone; one that is not at work only stays stopped.
func (s *Serveur) finirJalon(p Projet) error {
	if !p.PiloteActif() {
		if time.Since(dernierDemarrage(p.Nom)) < graceDemarre { // it only starts: nothing to finish
			defer noterDemarrage(p.Nom, time.Time{})
			return s.arreterProjet(p, "pause")
		}
		noterArret(p.Nom, "pause")
		return nil
	}
	marqueAuto(p, false)
	_, err := s.demanderArretApresCycle(p)
	if err == nil {
		noterArret(p.Nom, "jalon")
	}
	return err
}

func cmpErreur(l []error) error {
	for _, e := range l {
		if e != nil {
			return e
		}
	}
	return nil
}
