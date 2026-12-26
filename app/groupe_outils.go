package main

// The tools a linked project's lead has besides the others (hub_outils_dev.go), only while its project is in a group:
// the group is the session's project's, never named in an argument.

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

var outilsGroupe = []string{"groupe", "groupe_message", "groupe_essai"}

// maxOuverts: the questions and requests of one project waiting for an answer at the same time.
const maxOuverts = 6

// dureeReserve: how long a project keeps the computer at most (reserve).
const dureeReserve = time.Hour

func init() {
	outilsHub["groupe"] = OutilHub{Description: "Your group of linked projects now: each project's role, state and sheet, the contract's version, the questions waiting for you, the answers you got.",
		Schema: schemaObjet(map[string]any{}), Faire: outilGroupe}
	outilsHub["groupe_message"] = OutilHub{Description: "Write to your group. genre: question (to another project's lead or to chef, the principal lead), demande (a change of the contract or of another project, decided by the principal lead), reponse (to a question, with its id), fiche (what your project really offers now and how to start it), attente (you can do nothing without the project named in a: you are started again when it is ready), reserve (you need the computer for you alone, 60 minutes at most: a measure that needs it quiet, a shared service such as Docker to restart), libre (you no longer do).",
		Schema: schemaObjet(map[string]any{
			"genre": map[string]any{"type": "string", "enum": []string{"question", "demande", "reponse", "fiche", "attente", "reserve", "libre"}, "description": "What it is"},
			"a":     schemaTexte("question: a project's exact name, or chef. attente: the project you wait for. Else leave it empty"),
			"id":    schemaTexte("reponse: the question's id"),
			"texte": schemaTexte("The message, short, precise and complete on its own; never a password, a key or a token")}, "genre", "texte"), Faire: outilGroupeMessage}
	outilsHub["groupe_essai"] = OutilHub{Description: "The result of the whole test of the group, only when your request asks you to run it: call it once, last.",
		Schema: schemaObjet(map[string]any{
			"ok":      map[string]any{"type": "boolean", "description": "true only if you saw the projects work together"},
			"details": schemaTexte("What was tried and what was seen; for a failure: the project concerned, what was sent, what came back, what the contract says")}, "ok", "details"), Faire: outilGroupeEssai}
}

// outilsSession: the tools of token x, those of the group with them while its project is linked (a project linked or
// unlinked meanwhile: at its next session, without a new token).
func outilsSession(x SessionHub) []string {
	if x.Agent != "pilote" {
		return x.Outils
	}
	if _, ok := groupeDe(x.Projet); !ok {
		return x.Outils
	}
	return slices.Concat(x.Outils, outilsGroupe)
}

var errSansGroupe = errors.New("your project is no longer in a group of linked projects: go on alone")

// changerMonGroupe: f on the group of the session's project.
func changerMonGroupe(x SessionHub, f func(m *Mission, moi *ProjetGroupe) error) error {
	l, ok := groupeDe(x.Projet)
	if !ok {
		return errSansGroupe
	}
	_, err := modifierGroupe(l.Mission, func(m *Mission) error {
		moi := m.Groupe.projet(x.Projet)
		if moi == nil || moi.Etat != "lie" {
			return errSansGroupe
		}
		return f(m, moi)
	})
	return err
}

func outilGroupe(s *Serveur, x SessionHub, args json.RawMessage) (string, error) {
	if err := lireArguments(args, &struct{}{}); err != nil {
		return "", err
	}
	l, ok := groupeDe(x.Projet)
	if !ok {
		return "", errSansGroupe
	}
	m, err := lireMission(l.Mission)
	if err != nil || m.Groupe == nil {
		return "", errSansGroupe
	}
	return s.texteGroupe(m, x.Projet), nil
}

func outilGroupeMessage(s *Serveur, x SessionHub, args json.RawMessage) (string, error) {
	var a struct{ Genre, A, ID, Texte string }
	if err := lireArguments(args, &a); err != nil {
		return "", err
	}
	max := maxTexteMessage
	if a.Genre == "fiche" {
		max = maxFicheGroupe
	}
	texte, err := texteRequis("texte", a.Texte, max)
	if err != nil {
		return "", err
	}
	texte, a.A = s.masquerSecrets(texte), strings.TrimSpace(a.A)
	maintenant, dit := time.Now().UTC().Format(time.RFC3339), ""
	err = changerMonGroupe(x, func(m *Mission, moi *ProjetGroupe) error {
		g := m.Groupe
		autre := func() (*ProjetGroupe, error) {
			p := g.projet(a.A)
			if p == nil || p.Etat != "lie" || p.Nom == moi.Nom {
				var noms []string
				for _, p := range g.Projets {
					if p.Etat == "lie" && p.Nom != moi.Nom {
						noms = append(noms, p.Nom)
					}
				}
				return nil, fmt.Errorf("a must be another project of the group: %s", strings.Join(noms, ", "))
			}
			return p, nil
		}
		switch a.Genre {
		case "question", "demande":
			vers := "chef"
			if a.Genre == "question" && !strings.EqualFold(a.A, "chef") {
				p, err := autre()
				if err != nil {
					return err
				}
				vers = p.Nom
			}
			ouverts := 0
			for _, y := range g.Messages {
				if y.De == moi.Nom && y.Reponse == "" && (y.Genre == "question" || y.Genre == "demande") {
					if ouverts++; y.Genre == a.Genre && y.A == vers && y.Texte == texte {
						dit = "already asked, waiting for the answer: go on with something else"
						return errRienAFaire
					}
				}
			}
			if ouverts >= maxOuverts {
				return fmt.Errorf("%d of your messages wait for an answer already: go on with something else", ouverts)
			}
			g.noterMessage(MessageGroupe{De: moi.Nom, A: vers, Genre: a.Genre, Texte: texte})
			dit = "sent: the answer comes in one of your next cycles (.athanor/group/GROUP.md); go on with something else meanwhile"
		case "reponse":
			i := slices.IndexFunc(g.Messages, func(y MessageGroupe) bool {
				return y.ID == strings.TrimSpace(a.ID) && y.A == moi.Nom && y.Genre == "question"
			})
			if i < 0 {
				return errors.New("no question for you has this id (groupe)")
			}
			if g.Messages[i].Reponse != "" {
				return errors.New("this question is answered already")
			}
			g.Messages[i].Reponse, g.Messages[i].Repondu = texte, maintenant
			if p := g.projet(g.Messages[i].De); p != nil && strings.EqualFold(p.Attend, moi.Nom) {
				p.Attend, p.AttendT, p.Raison = "", "", ""
			}
			dit = "answered"
		case "fiche":
			moi.Fiche, moi.FicheT = texte, maintenant
			dit = "noted: the other leads read it at their next cycle"
		case "attente":
			p, err := autre()
			if err != nil {
				return err
			}
			if pr, ok := s.projetLocalChat(p.Nom); ok && projetLivre(pr) && len(pr.LireFileAttente()) == 0 {
				return fmt.Errorf("%s is finished already: read its sheet and its copy (%s), adapt to it, or ask chef for what is really missing", p.Nom, cheminCopie(p.Nom))
			}
			moi.Attend, moi.AttendT, moi.Raison = p.Nom, maintenant, couper(texte, 300)
			dit = "noted: commit your work and end this cycle now; you are started again when " + p.Nom + " is ready"
		case "reserve":
			if r := g.reservePar(); r != nil && r.Projet != moi.Nom {
				return fmt.Errorf("%s keeps the computer until %s UTC (%s): do light work meanwhile, then ask again", r.Projet, r.Fin.UTC().Format("15:04"), r.Pour)
			}
			g.Reserve = &ReserveGroupe{Projet: moi.Nom, Pour: couper(texte, 300), Fin: time.Now().Add(dureeReserve).UTC().Truncate(time.Second)}
			dit = "the computer is yours until " + g.Reserve.Fin.Format("15:04") + " UTC: the others start nothing heavy, what they had started goes to its end. Say libre as soon as you are done"
		case "libre":
			if r := g.reservePar(); r == nil || r.Projet != moi.Nom {
				return errors.New("you do not keep the computer")
			}
			g.Reserve = nil
			dit = "noted: the others go on"
		default:
			return errors.New("genre is question, demande, reponse, fiche, attente, reserve or libre")
		}
		return nil
	})
	if errors.Is(err, errRienAFaire) {
		return dit, nil
	}
	if err != nil {
		return "", err
	}
	if a.Genre == "attente" {
		if pr, ok := s.projetLocalChat(x.Projet); ok {
			enVol(x.Projet+"/attente", func() {
				if _, err := s.demanderArretApresCycle(pr); err != nil {
					s.ecrireAudit(LigneAudit{Type: "evenement", De: "hub", Vers: "pilote", Projet: pr.Nom, Action: "groupe: attente", Resultat: "erreur : " + err.Error()})
				}
			})
		}
	}
	return dit, nil
}

func outilGroupeEssai(s *Serveur, x SessionHub, args json.RawMessage) (string, error) {
	var a struct {
		Ok      bool
		Details string
	}
	if err := lireArguments(args, &a); err != nil {
		return "", err
	}
	details, err := texteRequis("details", a.Details, 6000)
	if err != nil {
		return "", err
	}
	details = s.masquerSecrets(details)
	err = changerMonGroupe(x, func(m *Mission, moi *ProjetGroupe) error {
		g := m.Groupe
		if g.Etat != "essai" || g.Testeur != moi.Nom {
			return errors.New("no whole test is asked of your project now")
		}
		if a.Ok {
			g.Resultat, g.Essaye, g.Rates = "ok", empreintesLivraison(s.suivreGroupe(g)), 0
			g.noterMessage(MessageGroupe{De: moi.Nom, A: "tous", Genre: "essai_ok", Texte: couper(details, maxTexteMessage)})
			evenement(m, "groupe_essai_ok", "")
			return nil
		}
		g.Rates++
		evenement(m, "groupe_essai_ko", "")
		if g.Rates >= maxEssaisKO { // the same thing again and again: the owner decides
			g.Etat, g.Resultat = "termine", "echec"
			g.noterMessage(MessageGroupe{De: moi.Nom, A: "vous", Genre: "essai", Texte: details})
			return nil
		}
		g.Etat, g.Resultat = "travail", "echec"
		g.noterMessage(MessageGroupe{De: moi.Nom, A: "chef", Genre: "essai", Texte: details})
		return nil
	})
	if err != nil {
		return "", err
	}
	if a.Ok {
		return "recorded: the group works together. Finish your delivery", nil
	}
	return "recorded: the principal lead sends the corrections to the projects concerned. Finish your own part and deliver", nil
}
