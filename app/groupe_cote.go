package main

// A milestone set aside: it needs something another linked project does not offer yet (groupe_message, genre bloque).
// Its lead goes on at once with the next one that does not need it, and the principal lead settles it: it stays
// aside, it is built with a stand-in, or the project stops until the other one is ready. It comes back first, by itself,
// when the other project says what it offers now (its sheet) or is finished.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const fichierCotes = dossierGroupe + "/aside.json" // in .athanor: the identifiers, for the pilot

// JalonCote: a milestone of a linked project set aside until Attend offers what it needs.
type JalonCote struct {
	Jalon  string `json:"jalon"`
	Attend string `json:"attend"`
	Raison string `json:"raison"`
	T      string `json:"t"`
}

var reBesoinJalon = regexp.MustCompile(`(?i)Depends on:\s*((?:[^.;\n]|\.\w)*)`)

// dependances: what the line of a milestone says it needs, wherever it is written ("M4.1" keeps its dot); dit: it says
// so, be it "none".
func dependances(ligne string) (ids []string, dit bool) {
	m := reBesoinJalon.FindStringSubmatch(ligne)
	if m == nil {
		return nil, false
	}
	for _, d := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || r == ' ' }) {
		if d = identJalon(d); d != "" {
			ids = append(ids, d)
		}
	}
	return ids, true
}

// sansCotes: the plan without the open milestones of ids and those that depend on them. As it is when nothing is left
// to build before the stage's end or the last milestone, which need them all.
func sansCotes(plan []byte, ids []string) ([]byte, bool) {
	if len(ids) == 0 {
		return plan, true
	}
	aCote := map[string]bool{}
	for _, id := range ids {
		aCote[identJalon(id)] = true
	}
	ouverts := reJalonOuvertPilote.FindAllSubmatchIndex(plan, -1)
	type ligne struct {
		id, texte string
		besoins   []string
	}
	jalons := make([]ligne, len(ouverts))
	for i, m := range ouverts {
		texte := string(plan[m[2]:m[3]])
		besoins, _ := dependances(texte)
		jalons[i] = ligne{identJalon(texte), texte, besoins}
	}
	for change := true; change; { // a milestone may be written before the one it needs
		change = false
		for _, j := range jalons {
			if j.id != "" && !aCote[j.id] && slices.ContainsFunc(j.besoins, func(d string) bool { return aCote[d] }) {
				aCote[j.id], change = true, true
			}
		}
	}
	libre := false
	for i, j := range jalons {
		if reEtapePlan.MatchString(j.texte) || i == len(jalons)-1 {
			break
		}
		if libre = libre || !aCote[j.id]; libre {
			break
		}
	}
	if !libre {
		return plan, false
	}
	var b []byte
	pos := 0
	for i, m := range ouverts {
		if !aCote[jalons[i].id] || i == len(ouverts)-1 {
			continue
		}
		b = append(b, plan[pos:m[0]]...)
		if pos = m[1]; pos < len(plan) && plan[pos] == '\n' {
			pos++
		}
	}
	return append(b, plan[pos:]...), true
}

// planLibre: the plan as the pilot takes its next milestone from it: without those set aside.
func planLibre(etat string, plan []byte) []byte {
	var l []string
	b, err := lireBorne(filepath.Join(etat, filepath.FromSlash(fichierCotes)), 16<<10)
	if err != nil || json.Unmarshal(b, &l) != nil {
		return plan
	}
	p, _ := sansCotes(plan, l)
	return p
}

func idsCotes(l []JalonCote) []string {
	ids := []string{}
	for _, c := range l {
		ids = append(ids, c.Jalon)
	}
	return ids
}

// mettreDeCote: genre bloque: jalon of moi waits for attend; what its lead is told.
func (s *Serveur) mettreDeCote(g *Groupe, moi *ProjetGroupe, jalon, attend, raison, t string) (string, error) {
	pr, ok := s.projetLocalChat(moi.Nom)
	if !ok {
		return "", errSansGroupe
	}
	plan, err := lireBorne(pr.Plan(), 4<<20)
	if err != nil {
		return "", errors.New("your project has no plan yet")
	}
	jalon = strings.TrimSpace(jalon)
	cle := identJalon(jalon)
	i := slices.IndexFunc(reJalonOuvertPilote.FindAllSubmatch(plan, -1), func(m [][]byte) bool {
		return cle != "" && identJalon(string(m[1])) == cle && !reEtapePlan.Match(m[1])
	})
	if i < 0 {
		return "", errors.New("jalon must be the identifier of an open milestone of .athanor/PLAN.md (M12), never a stage line")
	}
	cotes := append(slices.DeleteFunc(slices.Clone(moi.Cotes), func(c JalonCote) bool { return identJalon(c.Jalon) == cle }),
		JalonCote{Jalon: jalon, Attend: attend, Raison: couper(raison, 300), T: t})
	reste, libre := sansCotes(plan, idsCotes(cotes))
	if !libre {
		return "", fmt.Errorf("nothing else of your plan can be built without %s: build against the contract with a stand-in when it is enough, else genre attente", jalon)
	}
	moi.Cotes = cotes
	g.Messages = slices.DeleteFunc(g.Messages, func(x MessageGroupe) bool { // asked again: the newest only
		return x.Genre == "bloque" && x.Reponse == "" && x.De == moi.Nom && strings.HasPrefix(x.Texte, jalon+" ")
	})
	g.noterMessage(MessageGroupe{De: moi.Nom, A: "chef", Genre: "bloque", Texte: jalon + " needs " + attend + ": " + raison})
	suivant := idAvance(reJalonOuvertPilote.FindSubmatch(reste)[1])
	return fmt.Sprintf("noted: %s is set aside until %s offers it, and the principal lead settles it. Leave nothing half-built of it in the project (commit what stands on its own, undo the rest, say in .athanor/LOG.md where you were), then go on now with %s", jalon, attend, cmpOr(suivant, "the next open milestone")), nil
}

// revoirCotes: the milestones of p still aside: not the ones ticked or gone from the plan, nor those whose project fini
// says is ready. bloque: every one left of the plan needs them: the project waits.
func revoirCotes(p ProjetGroupe, plan []byte, fini func(attend, t string) bool) (reste []JalonCote, bloque bool) {
	ouverts := map[string]bool{}
	for _, m := range reJalonOuvertPilote.FindAllSubmatch(plan, -1) {
		ouverts[identJalon(string(m[1]))] = true
	}
	for _, c := range p.Cotes {
		if ouverts[identJalon(c.Jalon)] && !fini(c.Attend, c.T) {
			reste = append(reste, c)
		}
	}
	_, libre := sansCotes(plan, idsCotes(reste))
	return reste, len(reste) > 0 && !libre
}

// ecrireCotes: the pilot of pr knows which milestones are aside.
func (s *Serveur) ecrireCotes(pr Projet, l []JalonCote) error {
	r, err := ouvrirAtelier(pr)
	if err != nil {
		return err
	}
	defer r.Close()
	if len(l) == 0 {
		if err := r.Remove(fichierCotes); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := r.MkdirAll(dossierGroupe, 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(idsCotes(l))
	return ecrireSiChange(r, fichierCotes, string(b))
}

// DecisionJalon: what the principal lead settles for a milestone set aside.
type DecisionJalon struct {
	Projet string `json:"projet"`
	Jalon  string `json:"jalon"`
	Faire  string `json:"faire"` // attendre | remplacer | arreter
}

// deciderCotes: those decisions applied; the projects to stop at the end of their cycle.
func (g *Groupe) deciderCotes(l []DecisionJalon) (arrets []string) {
	for _, d := range l {
		p := g.projet(strings.TrimSpace(d.Projet))
		if p == nil {
			continue
		}
		i := slices.IndexFunc(p.Cotes, func(c JalonCote) bool { return identJalon(c.Jalon) == identJalon(strings.TrimSpace(d.Jalon)) })
		if i < 0 {
			continue // back already
		}
		switch d.Faire {
		case "remplacer":
			p.Cotes = slices.Delete(p.Cotes, i, i+1)
		case "arreter":
			p.Attend, p.AttendT, p.Raison = p.Cotes[i].Attend, p.Cotes[i].T, p.Cotes[i].Raison
			arrets = append(arrets, p.Nom)
		}
	}
	return arrets
}

// texteCotes: the lines of GROUP.md.
func texteCotes(l []JalonCote) string {
	if len(l) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n### Your milestones set aside\n\nDo not build them now, nor what depends on them: take the next open milestone. Each comes back by itself when the other project offers what it needs.\n\n")
	for _, c := range l {
		fmt.Fprintf(&b, "- **%s** waits for %s (since %s):\n%s\n", c.Jalon, c.Attend, c.T, donnees(c.Raison))
	}
	return b.String()
}
