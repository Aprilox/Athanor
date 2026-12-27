package main

// A linked Athanor's projects among this one's (3.6.0): My Athanors › its Settings › "Its projects among mine". They
// show in Projects, on the home page and in the Studio tile with this Athanor's own, marked with its name (greyed,
// last state known, while it is out of reach). Opening one opens that project in its interface, relayed (athanors.go);
// Start, Stop after the cycle and Stop now go to it through the same link, as this Athanor's device: its own rules for
// devices decide there. They come from its card (rafraichirCarte), asked again in the background while a page asks.

import (
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// fraicheurIntegre: a brought-in Athanor's projects are asked again after this long (a page asks every few seconds).
const fraicheurIntegre = 15 * time.Second

// projetIntegre: one project of a linked Athanor brought into this one.
type projetIntegre struct {
	l       AthanorLie
	nom     string // the linked Athanor's name
	enLigne bool
	p       ProjetAthanor
}

// projetsIntegres: the projects of the linked Athanors brought in, from their last card; a card too old is asked again
// in the background (never waited for here).
func (s *Serveur) projetsIntegres() []projetIntegre {
	s.mu.Lock()
	liens := slices.DeleteFunc(slices.Clone(s.config.MesAthanor), func(l AthanorLie) bool { return !l.Integre })
	s.mu.Unlock()
	m := s.mesA()
	var out []projetIntegre
	for _, l := range liens {
		m.mu.Lock()
		c := m.cartes[l.ID]
		var copie CarteAthanor
		if c != nil {
			copie = *c
		}
		m.mu.Unlock()
		if c == nil || time.Since(time.Unix(copie.Lu, 0)) > fraicheurIntegre {
			s.rafraichirCarteFond(l)
		}
		if c == nil {
			continue
		}
		enLigne := copie.EnLigne && time.Since(time.Unix(copie.Lu, 0)) < enLigneCarte
		for _, p := range copie.Detail {
			out = append(out, projetIntegre{l: l, nom: firstNonEmpty(copie.Nom, l.Nom), enLigne: enLigne, p: p})
		}
	}
	return out
}

// elementsAthanorsIntegres: those projects as elements of the Studio: their link opens the project there, relayed.
func (s *Serveur) elementsAthanorsIntegres() []ElementHub {
	var out []ElementHub
	for _, x := range s.projetsIntegres() {
		p := x.p
		lien := prefixeRelais[1:] + url.PathEscape(x.l.ID) + "/?projet=" + url.QueryEscape(p.Nom) + "#suivi"
		e := ElementHub{ID: "athanor:" + x.l.ID + "/" + p.Nom, Titre: p.Nom, Etat: "inactif", Lien: lien,
			Distant: x.l.ID, NomDistant: p.Nom, NomAthanor: x.nom, HorsLigne: !x.enLigne, Avancement: &Avancement{Texte: "No plan yet"}}
		if p.Jalons > 0 && p.Faits >= 0 && p.Faits <= p.Jalons {
			e.Avancement = &Avancement{Fait: p.Faits, Total: p.Jalons, Texte: "{0} / {1} milestones done", Etape: "Milestone {0}/{1}"}
			if p.EtapeJalons > 0 && p.EtapeFaits >= 0 && p.EtapeFaits <= p.EtapeJalons {
				e.Avancement.Fait, e.Avancement.Total, e.Avancement.EtapePlan, e.Avancement.EtapesPlan = p.EtapeFaits, p.EtapeJalons, p.Etape, p.Etapes
			}
		}
		switch {
		case e.HorsLigne:
		case p.Actif:
			e.Etat, e.Phase, e.Activite = "actif", p.Phase, firstNonEmpty(p.JalonTitre, p.Jalon)
		case p.Phase == "termine" || p.Jalons > 0 && p.Faits == p.Jalons:
			e.Etat = "termine"
		}
		if p.Besoin != "" && !e.HorsLigne {
			e.Attente = &AttenteElement{Raison: "Waits for you on {0}", Args: []any{x.nom}, Page: "#athanors", Cle: "athanor:" + e.ID[len("athanor:"):] + ":" + p.Besoin}
		}
		out = append(out, e)
	}
	return out
}

// ordresIntegres: what this Athanor asks a brought-in project's pilot (its /api/pilote/{action}).
var ordresIntegres = []string{"demarrer", "arreter-apres-cycle", "arreter"}

// apiAthanorPilote: POST /api/athanors/{id}/pilote {projet, ordre}: a brought-in project's pilot started, stopped after
// its cycle or now, there, as this Athanor's device. The window, or a device that may open that Athanor.
func (s *Serveur) apiAthanorPilote(w http.ResponseWriter, r *http.Request) {
	l, ok := s.athanorLie(r.PathValue("id"))
	if !ok {
		s.erreur(w, http.StatusNotFound, "Unknown")
		return
	}
	if _, permis := s.accesMesAthanor(appareilDe(r)); !permis(l.ID) {
		s.erreur(w, http.StatusForbidden, "Not available from a remote device")
		return
	}
	var c struct {
		Projet string `json:"projet"`
		Ordre  string `json:"ordre"`
	}
	if err := lireCorps(r, &c); err != nil || !slices.Contains(ordresIntegres, c.Ordre) || strings.TrimSpace(c.Projet) == "" {
		s.erreur(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	rep, err := s.appelLien(l, "POST", "/api/pilote/"+c.Ordre+"?p="+url.QueryEscape(c.Projet))
	if err != nil {
		s.erreur(w, http.StatusBadGateway, err.Error())
		return
	}
	b, _ := io.ReadAll(io.LimitReader(rep.Body, 64<<10))
	rep.Body.Close()
	s.ecrireAudit(LigneAudit{Type: "evenement", De: "hub", Vers: "athanor:" + l.Nom, Projet: c.Projet, Action: "mes athanor: pilote " + c.Ordre, Resultat: http.StatusText(rep.StatusCode)})
	s.rafraichirCarteFond(l) // its new state at the next page refresh

	// its refusal of this device, never this window's own lock
	if rep.StatusCode == http.StatusUnauthorized {
		if strings.Contains(string(b), "Locked") {
			s.erreur(w, http.StatusConflict, "Locked: open it and type its password.")
		} else {
			s.erreur(w, http.StatusConflict, errLienRetire.Error())
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(rep.StatusCode) // its own answer, as its window would get it (its message or its refusal)
	_, _ = w.Write(b)
}

// sansIntegresInterdits: the brought-in projects of the linked Athanors a device may not open taken out of what it sees.
func (s *Serveur) sansIntegresInterdits(r *http.Request, el []ElementHub) []ElementHub {
	_, permis := s.accesMesAthanor(appareilDe(r))
	return slices.DeleteFunc(el, func(e ElementHub) bool { return e.Distant != "" && !permis(e.Distant) })
}
