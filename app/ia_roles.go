package main

// Who works on a project: its lead runs on the first of its connections (the next ones take over), its parallel workers
// may run on another AI (Manage › Who works?, the project's setting "ouvriers"). The person chooses an AI, not a key:
// Claude (its subscriptions and API keys) is one, each AI service is one, and the smart quota only chooses among
// Claude's keys, never another AI.

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const iaClaude = "claude"

// iaDe: the AI of a connection: "claude", or its service's fiche.
func iaDe(c ConnexionClaude) string {
	if c.Type == modeConnexionIA {
		return c.Fiche
	}
	return iaClaude
}

// idsOuvriers: the connections of a project's workers on the AI ia, in order: that AI's (the project's own ones, else
// those on in Settings, else any), then the project's other AIs, the lead's last. nil: as the lead (no AI chosen, the
// lead's own, or one with no key any more).
func idsOuvriers(tous, projet []ConnexionClaude, ia string) []string {
	if ia == "" || len(projet) == 0 || ia == iaDe(projet[0]) {
		return nil
	}
	de := func(l []ConnexionClaude, garde func(ConnexionClaude) bool) (ids []string) {
		for _, c := range l {
			if garde(c) {
				ids = append(ids, c.ID)
			}
		}
		return ids
	}
	sien := func(c ConnexionClaude) bool { return iaDe(c) == ia }
	ids := de(projet, sien)
	if len(ids) == 0 {
		ids = de(tous, func(c ConnexionClaude) bool { return c.Actif && sien(c) })
	}
	if len(ids) == 0 {
		ids = de(tous, sien)
	}
	if len(ids) == 0 {
		return nil
	}
	chef := iaDe(projet[0])
	ids = append(ids, de(projet, func(c ConnexionClaude) bool { return !sien(c) && iaDe(c) != chef })...)
	return append(ids, de(projet, func(c ConnexionClaude) bool { return iaDe(c) == chef })...)
}

// iaSession: the AI asked for this process's one run (athanor chat session: the one chosen in Chat), "" the project's.
var iaSession string

// connexionsSession: the connections this process's one run may take, in this order (the principal lead's), nil the
// project's.
var connexionsSession []string

// connexionsPrincipal: Settings' connections, then the ones of the projects it leads: as long as one of them can work,
// their principal lead can too.
func connexionsPrincipal(kit string, dossiers []string) []string {
	var ids []string
	tous := connexionsEffectives(kit, nil)
	for _, d := range append([]string{""}, dossiers...) {
		for _, c := range connexionsPermises(tous, connexionsDuProjet(dossierDeProjet(d))) {
			if !slices.Contains(ids, c.ID) {
				ids = append(ids, c.ID)
			}
		}
	}
	return ids
}

// connexionsPourIA: the connections of a run asked on the AI ia ("": the project's), that AI's first; the others take
// over at its limit, as everywhere.
func connexionsPourIA(kit, dossier, ia string) []string {
	projet := connexionsDuProjet(dossier)
	if connexionsSession != nil {
		projet = connexionsSession
	}
	if ia != "" {
		tous := connexionsEffectives(kit, nil)
		if ids := idsOuvriers(tous, connexionsPermises(tous, projet), ia); ids != nil {
			return ids
		}
	}
	return projet
}

// iaConnectee: the AI has a connection, on or off.
func iaConnectee(kit, ia string) bool {
	return slices.ContainsFunc(connexionsEffectives(kit, nil), func(c ConnexionClaude) bool { return iaDe(c) == ia })
}

// idIA: iaDe, for the connection a run takes.
func (c connexionClaude) idIA() string {
	if c.ia() {
		return c.Fiche
	}
	return iaClaude
}

// idsOuvriersProjet: idsOuvriers for this pilot's project, and every connection.
func (p *pilote) idsOuvriersProjet() ([]string, []ConnexionClaude) {
	tous, cf := connexionsEffectives(p.kit, p.origineConn), lireConfig()
	nom := nomProjetDossier(cf, p.projet)
	if nom == "" {
		return nil, tous
	}
	return idsOuvriers(tous, connexionsPermises(tous, connexionsDuProjet(p.projet)), reglagePropre(cf, nom, "ouvriers")), tous
}

// connexionsSuivies: the connections this pilot may use, whose quota it follows: the project's, and its workers' in the
// parallel mode.
func (p *pilote) connexionsSuivies() []ConnexionClaude {
	ids, tous := p.idsOuvriersProjet()
	l := connexionsPermises(tous, connexionsDuProjet(p.projet))
	if p.parallel {
		for _, c := range tous {
			if slices.Contains(ids, c.ID) && !slices.ContainsFunc(l, func(x ConnexionClaude) bool { return x.ID == c.ID }) {
				l = append(l, c)
			}
		}
	}
	return l
}

// connexionOuvriers: the connection the next worker runs on: the first of the workers' own that has room (its limits
// and its budget as for the lead), else the lead's.
func (p *pilote) connexionOuvriers() connexionClaude {
	chef := p.connexionActuelle()
	ids, _ := p.idsOuvriersProjet()
	lignes := LireEnv(filepath.Join(p.kit, ".env"))
	for lignes != nil && len(ids) > 0 {
		choix := choisirConnexion(lignes, p.kit, p.origineConn, ids, p.projet, true, "")
		c := choix.Connexion
		i := slices.Index(ids, c.ID)
		if choix.ALimite || i < 0 || c.ID == chef.ID {
			break
		}
		arret, _ := arretDepenseAtteint(p.kit, c)
		if c.presente() && !arret && (c.api() || c.ia() || p.depassementQuotaDe(c, time.Time{}) == nil) {
			return c
		}
		ids = slices.Delete(ids, i, i+1) // at a limit of this project: not marked for the other projects
	}
	return chef
}

// panneOuvrier: the worker's AI stopped it (quota, key refused, no credit, too many requests): its connection is marked
// for a while, as a cycle's, and the next worker takes another one. False: the AI is not what stopped it.
func (p *pilote) panneOuvrier(ident string, c connexionClaude, journal string) bool {
	texte, enErreur, reprise, typeLimite, finLog, _ := analyserJournalCycle(journal)
	maintenant := time.Now()
	attente, raison := int64(p.loginWaitMin*60), ""
	if c.ia() {
		if !enErreur {
			return false
		}
		switch classerErreurIA(c.IA, texteErreurIA(texte, finLog)) {
		case "refusee":
			raison = "key refused"
			noterPanne(p.kit, c.ID, "refused", texteErreurIA(texte, ""), c.Cle)
		case "vide":
			raison = "no credit left"
			noterPanne(p.kit, c.ID, "empty", texteErreurIA(texte, ""), c.Cle)
		case "attente":
			raison, attente = "too many requests or overloaded", 300
		}
	} else {
		tout := texte + "\n" + finLog
		switch {
		case journalQuotaPilote(journal):
			raison = strings.TrimSpace("quota full " + typeLimite)
			if attente = entier64Pilote(reprise, 0) - maintenant.Unix(); attente <= 0 {
				attente = int64(attenteQuotaCalcul(tout, maintenant, p.quotaWaitMin))
			}
		case enErreur && reCreditTextePilote.MatchString(tout):
			raison = "no API credit left"
		case enErreur && reConnTextePilote.MatchString(tout):
			raison = "connection refused"
		}
	}
	if raison == "" {
		return false
	}
	fenetre := ""
	if !c.ia() {
		fenetre = typeLimite
	}
	marquerConnexion(p.kit, c.ID, maintenant.Unix()+max(attente, 60), 0, fenetre, raison)
	p.log(fmt.Sprintf("Worker %s stopped by its AI (%s: %s).", ident, c.nom(), raison))
	return true
}
