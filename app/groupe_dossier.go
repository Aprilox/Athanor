package main

// The group's own .athanor, in its folder: .athanor/missions/ID/ holds the whole mission (mission.json) and what a person
// reads of it (MISSION.md, CONTRACT.md), kept up to date. The folder copied to another computer, Import takes the
// mission up there: the group, its projects and where they stood. Athanor itself works from its own file
// (hub/missions), so a folder moved, unplugged or damaged loses nothing.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	missionsGroupe   = ".athanor/missions"
	maxMissionImport = 8 << 20
)

// ecrireDossierGroupe: the mission in its group's folder, made when creer; one the owner moved away is not made again.
func (s *Serveur) ecrireDossierGroupe(m Mission, creer bool) error {
	g := m.Groupe
	if g.Dossier == "" || dossierInterdit(g.Dossier, s.kitCourant().Racine) != "" || !creer && !existeP(g.Dossier) {
		return nil
	}
	if err := os.MkdirAll(g.Dossier, 0o755); err != nil {
		return err
	}
	r, err := os.OpenRoot(g.Dossier)
	if err != nil {
		return err
	}
	defer r.Close()
	base := missionsGroupe + "/" + m.ID
	if err := r.MkdirAll(base, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.missionPortable(m), "", "  ")
	if err != nil {
		return err
	}
	err = errors.Join(ecrireSiChange(r, base+"/mission.json", string(b)+"\n"), ecrireSiChange(r, base+"/MISSION.md", s.texteMissionGroupe(m)))
	if g.Contrat != "" {
		err = errors.Join(err, ecrireSiChange(r, base+"/CONTRACT.md", fmt.Sprintf("# Common contract of \"%s\" (version %d)\n\n%s\n", g.Nom, g.Version, g.Contrat)))
	}
	return err
}

// retirerDossierGroupe: mission id's copy taken out of dossier, and what is left empty with it.
func retirerDossierGroupe(dossier, id string) {
	if dossier == "" || !idMissionValide.MatchString(id) {
		return
	}
	r, err := os.OpenRoot(dossier)
	if err != nil {
		return
	}
	_ = r.RemoveAll(missionsGroupe + "/" + id)
	_ = r.Remove(missionsGroupe) // only when empty, like the next two
	_ = r.Remove(".athanor")
	r.Close()
	_ = os.Remove(dossier)
}

// missionPortable: m as another computer can read it: its folders relative to the group's, nothing of the moment.
func (s *Serveur) missionPortable(m Mission) Mission {
	g := *m.Groupe
	relatif := func(d string) string {
		if rel, err := filepath.Rel(g.Dossier, d); d != "" && err == nil && filepath.IsLocal(rel) {
			return filepath.ToSlash(rel)
		}
		return ""
	}
	g.Projets, g.Delies = slices.Clone(g.Projets), slices.Clone(g.Delies)
	for _, l := range [][]ProjetGroupe{g.Projets, g.Delies} {
		for i := range l {
			p := &l[i]
			p.Dossier, p.ParGroupe, p.Erreur = relatif(p.Dossier), false, ""
			if pr, ok := s.projetLocalChat(p.Nom); ok && p.Etat == "lie" {
				p.Dossier, p.Depot = relatif(pr.Dossier), s.depotGroupe(*p)
			}
		}
	}
	g.Dossier, g.Arret, g.Erreur, g.Rejet, g.Echecs, g.Prochain, g.Tour = "", "", "", "", 0, "", 0
	m.Groupe = &g
	return m
}

func (s *Serveur) texteMissionGroupe(m Mission) string {
	g := m.Groupe
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\nWritten by Athanor, which keeps it up to date: a change made here is lost. To take this mission up on another computer, copy this whole folder there, then Missions › Import in its Athanor.\n\n## The goal\n\n%s\n\n## The projects\n", g.Nom, m.Phrase)
	for _, p := range g.Projets {
		fmt.Fprintf(&b, "\n### %s\n", p.Nom)
		if depot := s.depotGroupe(p); depot != "" {
			b.WriteString("\nGitHub: " + depot + "\n")
		}
		if p.Voulu != "" {
			b.WriteString("\n" + p.Voulu + "\n")
		} else if p.Role != "" {
			b.WriteString("\n" + p.Role + "\n")
		}
	}
	return b.String()
}

// importerGroupes: the missions found in dossier and not here yet, paused, their projects back in Studio. What the
// files say is checked like a form: they may come from anywhere.
func (s *Serveur) importerGroupes(dossier, qui string) ([]Mission, error) {
	dossier = strings.TrimSpace(dossier)
	if !filepath.IsAbs(dossier) {
		return nil, erreurEntree("Give the full path of the development folder (e.g. D:\\Dev\\my-site)")
	}
	dossier = cheminWindowsPropre(filepath.Clean(dossier))
	if cle := dossierInterdit(dossier, s.kitCourant().Racine); cle != "" {
		return nil, erreurEntree(cle)
	}
	aucune := erreurEntree("No mission in this folder: choose the group's folder, the one that holds its .athanor.")
	r, err := os.OpenRoot(dossier)
	if err != nil {
		return nil, aucune
	}
	defer r.Close()
	d, err := r.Open(missionsGroupe)
	if err != nil {
		return nil, aucune
	}
	ids, _ := d.Readdirnames(50)
	d.Close()
	var l []Mission
	ici := false
	for _, id := range ids {
		if _, err := lireMission(id); err == nil {
			ici = true
			continue
		}
		f := missionsGroupe + "/" + id + "/mission.json"
		if i, err := r.Stat(f); err != nil || i.Size() > maxMissionImport || !idMissionValide.MatchString(id) {
			continue
		}
		b, err := r.ReadFile(f)
		if err != nil {
			return nil, err
		}
		m, err := s.importerGroupe(b, id, dossier)
		if err != nil {
			return nil, err
		}
		s.ecrireAudit(LigneAudit{Type: "evenement", De: qui, Vers: "missions", Mission: id, Action: "mission importée", Resultat: m.Groupe.Nom + " ← " + dossier})
		l = append(l, m)
	}
	switch {
	case len(l) > 0:
		return l, nil
	case ici:
		return nil, erreurEntree("This mission is already here.")
	}
	return nil, aucune
}

func (s *Serveur) importerGroupe(b []byte, id, dossier string) (Mission, error) {
	abime := erreurEntree("This mission cannot be read: its file is damaged.")
	var x Mission
	if json.Unmarshal(b, &x) != nil || x.ID != id || x.Groupe == nil {
		return x, abime
	}
	g := x.Groupe
	if !reNomProjet.MatchString(g.Nom) || !slices.Contains([]string{"decoupage", "accord", "travail", "essai", "termine"}, g.Etat) || len(g.Projets) > maxProjetsGroupe {
		return x, abime
	}
	texte := func(t string, n int) string { return s.masquerSecrets(couper(t, n)) }
	g.Dossier, g.Arret, g.Chefs = dossier, "pause", bornerChefs(g.Chefs)
	g.Resume, g.Contrat, g.Remarque = texte(g.Resume, 3000), texte(g.Contrat, maxContratGroupe), texte(g.Remarque, maxTexteAction)
	g.Erreur, g.Rejet, g.Echecs, g.Prochain, g.Rates, g.Muets, g.Testeur, g.Resultat = "", "", 0, "", 0, 0, "", ""
	if g.Etat == "essai" { // its test starts again
		g.Etat = "travail"
	}
	if g.Modes, g.Reglages = s.reglagesImportes(g.Modes, g.Reglages); len(g.Messages) > maxMessagesGroupe {
		g.Messages = g.Messages[len(g.Messages)-maxMessagesGroupe:]
	}
	for i := range g.Messages {
		y := &g.Messages[i]
		y.Texte, y.Reponse = texte(y.Texte, maxTexteAction), texte(y.Reponse, maxTexteAction)
	}
	type ajout struct{ nom, dossier string }
	var ajouts []ajout
	noms := map[string]bool{}
	for i := range g.Projets {
		p := &g.Projets[i]
		n := strings.ToLower(p.Nom)
		if !reNomProjet.MatchString(p.Nom) || noms[n] || !slices.Contains([]string{"a_creer", "propose", "lie"}, p.Etat) {
			return x, abime
		}
		noms[n] = true
		p.Voulu, p.Role, p.Demande, p.Fiche = texte(p.Voulu, maxVouluProjet), texte(p.Role, 600), texte(p.Demande, maxTexteAction), texte(p.Fiche, maxFicheGroupe)
		p.Modes, p.Reglages = s.reglagesImportes(p.Modes, p.Reglages)
		p.Erreur, p.ParGroupe = "", false
		ou := ""
		if rel := filepath.FromSlash(p.Dossier); rel != "" && filepath.IsLocal(rel) {
			ou = filepath.Join(dossier, rel)
		}
		p.Dossier = ou
		if p.Etat != "lie" {
			if _, err := depotProjet(p.GitHub, p.Depot, p.Nom); err != nil {
				p.GitHub, p.Depot = "", ""
			}
			continue
		}
		if ailleurs(p.Nom, id) {
			return x, erreurEntreeArgs{"“{0}” is already in a group: unlink it there first.", []string{p.Nom}}
		}
		pr, la := s.projetLocalChat(p.Nom)
		switch {
		case la && ou != "" && !strings.EqualFold(filepath.Clean(pr.Dossier), ou):
			return x, erreurEntreeArgs{"“{0}” is also the name of another of your projects: rename it, then import again.", []string{p.Nom}}
		case la || ou == "": // here already, or one that lived out of the group's folder: linked again by hand
		case existeP(filepath.Join(ou, ".athanor")):
			if _, err := s.controlerProjetNeuf(p.Nom, ou); err != nil {
				return x, erreurEntreeArgs{"“{0}”: {1}", []string{p.Nom, err.Error()}}
			}
			ajouts = append(ajouts, ajout{p.Nom, ou})
		default: // its folder was not copied: made again from its repository, when it has one
			if depot, err := depotProjet("lier", p.Depot, p.Nom); err == nil && depot != "" {
				p.Etat, p.GitHub, p.Depot = "a_creer", "lier", depot
			}
		}
	}
	for i := range g.Delies {
		g.Delies[i].Dossier = ""
	}
	s.mu.Lock()
	choisi := s.config.ProjetActif
	s.mu.Unlock()
	for _, a := range ajouts {
		if _, _, err := s.ajouterProjet(a.nom, a.dossier, "", false); err != nil {
			return x, erreurEntreeArgs{"“{0}”: {1}", []string{a.nom, err.Error()}}
		}
	}
	if len(ajouts) > 0 && choisi != "" {
		s.mu.Lock()
		s.config.ProjetActif = choisi
		_ = ecrireConfig(s.config)
		s.mu.Unlock()
	}
	if _, err := time.Parse(time.RFC3339, x.Cree); err != nil {
		x.Cree = time.Now().UTC().Format(time.RFC3339)
	}
	m := Mission{ID: id, Phrase: texte(x.Phrase, maxTexteAction), Etat: "lancee", Cree: x.Cree, Mentions: Mentions{}, Questions: []QuestionMission{}, Historique: x.Historique, Groupe: g}
	evenement(&m, "importee", g.Nom)
	missionMu.Lock()
	defer missionMu.Unlock()
	return m, ecrireMission(m)
}

// reglagesImportes: the working mode and the settings that mean the same here: never a permission, nor a connection
// that this Athanor does not have.
func (s *Serveur) reglagesImportes(m *ModesCarte, r map[string]string) (*ModesCarte, map[string]string) {
	if validerModesCarte(m) != nil {
		m = nil
	}
	k := s.kitCourant()
	connue := func(id string) bool {
		return slices.ContainsFunc(lireListeConnexions(k.Racine), func(c ConnexionClaude) bool { return c.ID == id })
	}
	garde := map[string]string{}
	for cle, v := range r {
		_, id, quota := cleQuotaProjet(cle)
		switch {
		case !quota && !slices.Contains(clesReglagesProjet, cle), cle == "permission", !reglageValide(k, cle, v), id != "" && !connue(id):
		case (cle == "connexions" || cle == "intelligent_cles") && slices.ContainsFunc(strings.Split(v, ","), func(id string) bool { return !connue(id) }):
		default:
			garde[cle] = v
		}
	}
	return m, garde
}

// apiImporterMissions: POST /api/missions/importer {dossier}.
func (s *Serveur) apiImporterMissions(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Dossier string `json:"dossier"`
	}
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	verrouActionsChat.Lock() // a double click: one import
	defer verrouActionsChat.Unlock()
	l, err := s.importerGroupes(c.Dossier, deQui(r))
	if err != nil {
		s.erreurMissionHTTP(w, err)
		return
	}
	s.ecrireJSON(w, map[string]any{"mission": s.vueMission(l[0]), "message_key": "“{0}” is imported, paused: start it when you want.", "args": []string{l[0].Groupe.Nom}})
}
