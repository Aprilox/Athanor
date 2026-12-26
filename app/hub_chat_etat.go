package main

import (
	"cmp"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// What the home assistant knows of Athanor, read again at each message (its system prompt): what runs and what does
// not, why a project waits or stopped, the groups, the quota, the library. Names and figures, never a vault value.

var statutsMissionChat = map[string]string{"en_cours": "in progress", "arret_jalon": "stops at the end of the milestones under way", "pause": "paused by the owner",
	"arretee": "stopped", "terminee": "finished", "attente": "waits for the owner's decision", "echec": "failed", "perdue": "its project no longer exists",
	"decoupage": "the principal lead cuts the goal into projects", "accord": "the cut waits for the owner's accord", "essai": "the projects are tried together",
	"vous": "waits for the owner", "attend": "waits for another project", "a_creer": "to create", "propose": "proposed by the principal lead"}

func texteMessageChat(cle string, args []any) string {
	return (&MessageMoteur{Cle: cle, Args: args}).Error()
}

// texteEtatHub: the state of everything, one line each, for the assistant.
func (s *Serveur) texteEtatHub() string {
	_, el := s.vueHub()
	var b, lignes strings.Builder
	marche := []string{}
	for _, e := range el {
		if e.Module == "dev" && e.Etat == "actif" {
			marche = append(marche, cmp.Or(e.NomDistant, e.Titre))
		}
		lignes.WriteString(s.ligneElementChat(e))
	}
	fmt.Fprintf(&b, "Read on %s.\n", time.Now().Format("2006-01-02 15:04"))
	if lignes.Len() == 0 {
		b.WriteString("(nothing yet: no project, no server)\n")
	} else {
		fmt.Fprintf(&b, "Projects running now: %d%s\n", len(marche), siNonVide(": ", strings.Join(marche, ", ")))
		b.WriteString(lignes.String())
	}
	b.WriteString(s.missionsChat())
	b.WriteString(s.quotasChat())
	for _, m := range modulesHub() {
		if c, ok := m.(moduleContexteChat); ok {
			b.WriteString(c.ContexteChat(s))
		}
	}
	b.WriteString(s.bibliothequeChat())
	return s.masquerSecrets(b.String())
}

func siNonVide(avant, x string) string {
	if x == "" {
		return ""
	}
	return avant + x
}

// ligneElementChat: one project (or another module's element): its state in plain words, why, and what is next.
func (s *Serveur) ligneElementChat(e ElementHub) string {
	etat := map[string]string{"actif": "running", "inactif": "not running", "termine": "finished, not running"}[e.Etat]
	switch {
	case e.HorsLigne:
		etat = "unreachable now, last state known: " + etat
	case e.Finit:
		etat = "running, stops at the end of its milestone"
	case e.Etat == "inactif" && e.Limite != "":
		etat = "stopped by the owner's limit (" + map[string]string{"quota": "quota", "duree": "work time", "depense": "API spend"}[e.Limite] + ")"
	case e.Etat == "inactif" && e.Arret != "":
		etat = map[string]string{"pause": "paused by the owner", "arret": "stopped by the owner", "jalon": "stopped by the owner at the end of a milestone"}[e.Arret]
	}
	l := []string{cmp.Or(etat, e.Etat)}
	if a := e.Avancement; a != nil && a.Total > 0 {
		x := fmt.Sprintf("%d/%d milestones done", a.Fait, a.Total)
		if e.Module != "dev" {
			x = fmt.Sprintf("%d/%d", a.Fait, a.Total)
		}
		if a.EtapesPlan > 1 {
			x = fmt.Sprintf("stage %d/%d, ", a.EtapePlan, a.EtapesPlan) + x
		}
		l = append(l, x)
	}
	if x := strings.Join(nonVides(e.Activite, e.Action), ", "); x != "" {
		l = append(l, "now: "+couper(x, 200))
	}
	if e.Raison != nil {
		l = append(l, "it waits: "+couper(e.Raison.Error(), 300)+siNonVide(" until ", e.Reprise))
	}
	p, local := Projet{}, false
	if e.Projet != "" && e.Distant == "" {
		p, local = s.projetLocalChat(e.Projet)
	}
	if local {
		if x, _ := p.LireEtat(); e.Limite != "" && x.Raison != nil {
			l = append(l, couper(x.Raison.Error(), 300))
		}
		dernier, suivant := "", ""
		for _, j := range p.LirePlan() {
			if j.Fait {
				dernier = j.Titre
			} else if suivant == "" && j.Titre != e.Activite {
				suivant = j.Titre
			}
		}
		l = append(l, nonVides(siNonVide("last milestone done: ", couper(dernier, 120)), siNonVide("next: ", couper(suivant, 120)))...)
	}
	if e.Attente != nil {
		x := "NEEDS THE OWNER: " + couper(texteMessageChat(e.Attente.Raison, e.Attente.Args), 300)
		if local {
			taches, _ := p.tachesAttendues()
			for i, t := range taches {
				if i == 5 {
					break
				}
				x += "; task: " + couper(t.Titre, 120)
			}
		}
		l = append(l, x)
	}
	if e.Groupe != nil {
		l = append(l, "in the group “"+e.Groupe.Nom+"”")
	}
	if e.Distant != "" {
		l = append(l, "on another Athanor, “"+e.NomAthanor+"”: read only from here, its buttons are on Projects")
	}
	return "- [" + e.Module + "] " + e.Titre + ": " + strings.Join(l, "; ") + "\n"
}

func nonVides(l ...string) []string {
	var out []string
	for _, x := range l {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

// missionsChat: the missions followed, a group with its projects' states and what its leads ask the owner.
func (s *Serveur) missionsChat() string {
	var b strings.Builder
	for _, m := range lireMissions() {
		v := s.vueMission(m)
		if !v.Suivie {
			continue
		}
		statut := cmp.Or(statutsMissionChat[v.Statut], v.Statut)
		if v.Groupe == nil {
			fmt.Fprintf(&b, "- [mission] %s: %s%s\n", couper(strings.Join(strings.Fields(m.Phrase), " "), 100), statut, siNonVide("; project ", m.Projet))
			continue
		}
		var l []string
		for _, x := range v.Membres {
			l = append(l, x.Nom+" ("+cmp.Or(statutsMissionChat[x.Statut], x.Statut)+siNonVide(" ", x.Attend)+")")
		}
		fmt.Fprintf(&b, "- [group] %s: %s; projects: %s", v.Groupe.Nom, statut, strings.Join(l, ", "))
		if v.ChefActif {
			b.WriteString("; its principal lead works now")
		}
		if v.Groupe.Erreur != "" {
			b.WriteString("; its principal lead could not answer: " + couper(v.Groupe.Erreur, 200))
		}
		for _, x := range v.Groupe.Messages {
			if x.A == "vous" && x.Reponse == "" {
				b.WriteString("; NEEDS THE OWNER, question: " + couper(x.Texte, 300))
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// quotasChat: each connection on: a subscription's quota used and when it starts again, an API key's spend.
func (s *Serveur) quotasChat() string {
	var b strings.Builder
	for _, c := range s.vueConnexions(false) {
		if !c.Actif {
			continue
		}
		var l []string
		if c.Quota != nil {
			for _, f := range c.Quota.Fenetres {
				if f.Utilisation == nil {
					continue
				}
				nom := cmp.Or(map[string]string{"five_hour": "5-hour session", "seven_day": "week"}[f.Nom], f.Nom)
				x := fmt.Sprintf("%s %d %% used", nom, int(math.Round(*f.Utilisation*100)))
				if f.Reinit > 0 {
					x += ", starts again " + time.Unix(f.Reinit, 0).Format("2006-01-02 15:04")
				}
				l = append(l, x)
			}
			if len(l) > 0 && c.Quota.Lu > 0 {
				l = append(l, "read on "+time.Unix(c.Quota.Lu, 0).Format("2006-01-02 15:04"))
			}
		}
		if c.Budget > 0 {
			l = append(l, fmt.Sprintf("%.2f $ spent of a budget of %.2f $", c.Depense, c.Budget))
		}
		if len(l) == 0 {
			l = []string{"nothing known of its quota yet"}
		}
		fmt.Fprintf(&b, "- [AI connection] %s: %s\n", c.Nom, strings.Join(l, "; "))
	}
	return b.String()
}

// bibliothequeChat: the library (M198), names and the projects they are on, never a configuration nor a key.
func (s *Serveur) bibliothequeChat() string {
	var b strings.Builder
	k := s.kitCourant()
	sur := func(dossiers []string) string {
		var l []string
		for _, d := range dossiers {
			if p, ok := s.projetDuDossierChat(d); ok {
				l = append(l, p.Nom)
			}
		}
		if len(l) == 0 {
			return "on no project"
		}
		return "on " + strings.Join(l, ", ")
	}
	for _, a := range lireAgents(k).Agents {
		fmt.Fprintf(&b, "- [library] sub-agent %s: %s\n", a.Nom, sur(a.Projets))
	}
	choix, biblio := lireChoix(k), lireBiblio(k)
	ids := make([]string, 0, len(biblio.MCP))
	for id := range biblio.MCP {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		var dossiers []string
		for cle, ch := range choix {
			if contient(ch.MCP, id) {
				dossiers = append(dossiers, cle)
			}
		}
		fmt.Fprintf(&b, "- [library] MCP server %s (%s): %s\n", id, biblio.MCP[id].Nom, sur(dossiers))
	}
	return b.String()
}
