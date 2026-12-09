package main

// GET/POST /api/acces: a project's grants. Answers carry the entries' metadata (name, type, family,
// scope), never a value.

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
)

// chargerAcces loads hub/acces.json at start-up (an unreadable file is reported and left untouched).
func (s *Serveur) chargerAcces() {
	s.acces, s.accesErr = ouvrirAcces(cheminAcces())
	if s.accesErr != nil {
		fmt.Fprintln(os.Stderr, "access:", s.accesErr)
	}
}

func (s *Serveur) nomsProjets() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := make([]string, 0, len(s.config.Projets)+1)
	for _, p := range s.projetsHub() {
		n = append(n, p.Nom)
	}
	return n
}

// synchroniserAcces: grants follow the vault and the projects (see Acces.Synchroniser).
func (s *Serveur) synchroniserAcces() error {
	if s.acces == nil || s.coffre == nil {
		return nil
	}
	// Test the vault's temporary projects keep their grants while it runs (outil_sante_coffre.go)
	return s.acces.Synchroniser(s.coffre.Liste(), append(s.nomsProjets(), projetTestCoffre, voisinTestCoffre))
}

// accesPret: the grants and the vault are loaded and the project exists, or false once refused.
func (s *Serveur) accesPret(w http.ResponseWriter, projet string) bool {
	if code, err := s.accesPretErr(projet); err != nil {
		s.erreur(w, code, err.Error())
		return false
	}
	return true
}

func (s *Serveur) accesPretErr(projet string) (int, error) {
	switch {
	case s.coffreErr != nil || s.coffre == nil:
		return http.StatusInternalServerError, errors.New("The vault file cannot be read")
	case s.acces == nil || s.accesErr != nil:
		return http.StatusInternalServerError, errors.New("The access file cannot be read")
	case !slices.Contains(s.nomsProjets(), projet):
		return http.StatusNotFound, errors.New("Unknown project")
	}
	if err := s.synchroniserAcces(); err != nil {
		return http.StatusInternalServerError, err
	}
	return 0, nil
}

// AccesVu: a grant as the page sees it, with its entry's metadata.
type AccesVu struct {
	AccesProjet
	Nom     string `json:"nom"`
	Famille string `json:"famille"`
	Type    string `json:"type"`
	Portee  string `json:"portee"`
}

func (s *Serveur) etatAcces(projet string) map[string]any {
	p := s.acces.Projet(projet)
	entrees := map[string]EntreeCoffre{}
	for _, e := range s.coffre.Liste() {
		entrees[e.ID] = e
	}
	vus := []AccesVu{}
	for _, a := range p.Acces {
		if e, ok := entrees[a.Entree]; ok {
			vus = append(vus, AccesVu{AccesProjet: a, Nom: e.Nom, Famille: e.Famille, Type: e.Type, Portee: e.Portee})
		}
	}
	pr, _ := s.projetNomme(projet)
	inj := s.etatInjection(pr)
	r := resumerAcces(p, s.coffre.Liste())
	r.Etat = inj.Etat
	return map[string]any{"projet": projet, "env": p.Env, "envs": s.acces.EnvsDe(projet), "forcer_infra_natif": p.ForcerInfraNatif, "natif": modeNatif.Load(), "acces": vus,
		"injection": inj, "resume": r}
}

// resumeAccesProjet: the badge of GET /api/etat, nil without a readable vault and access file.
func (s *Serveur) resumeAccesProjet(p Projet) *ResumeAcces {
	if s.coffre == nil || s.coffreErr != nil || s.acces == nil || s.accesErr != nil {
		return nil
	}
	r := resumerAcces(s.acces.Projet(p.Nom), s.coffre.Liste())
	r.Etat = s.etatInjection(p).Etat
	return &r
}

// apiAcces: GET /api/acces?projet=NAME.
func (s *Serveur) apiAcces(w http.ResponseWriter, r *http.Request) {
	projet := r.URL.Query().Get("projet")
	if !s.accesPret(w, projet) {
		return
	}
	s.ecrireJSON(w, s.etatAcces(projet))
}

// donnerAccesProjet: the vault entry e given to the project in env (tousEnvs: every environment), as the Access page
// and a card of the home do it, each grant in the audit log; errAccesDeja when it already had it there. The caller
// asked the password first (preuvePresence).
func (s *Serveur) donnerAccesProjet(projet string, e EntreeCoffre, env, variable, qui string) error {
	if e.Portee == "infra" && modeNatif.Load() && !s.acces.Projet(projet).ForcerInfraNatif {
		return errAccesInfraNatif
	}
	donne := false
	if env == tousEnvs && variable == "" { // M224: the same variable in every environment
		for _, x := range s.acces.Projet(projet).Acces {
			if x.Entree == e.ID {
				variable = x.Variable
			}
		}
	}
	for _, x := range envsVises(env) {
		a, err := s.acces.Ajouter(projet, e, x, variable, "")
		if errors.Is(err, errAccesDeja) && env == tousEnvs {
			continue
		} else if err != nil {
			return err
		}
		variable, donne = a.Variable, true
		action := "acces_accorde"
		if e.Portee == "infra" && modeNatif.Load() {
			action = "acces_accorde_force" // an infra entry linked in native mode, the project forced
		}
		s.auditAcces(qui, projet, action, e, a.Variable, a.Env)
	}
	if !donne {
		return errAccesDeja
	}
	return nil
}

// tousEnvs: env of ajouter|retirer|renommer meaning every environment of the project (M224: one list, no
// environment shown); acces.json keeps one line per environment, as older versions read it.
const tousEnvs = "*"

func envsVises(env string) []string {
	if env == tousEnvs {
		return envsProjet
	}
	return []string{env}
}

// apiAccesModifier: POST /api/acces {projet, action: ajouter|retirer|renommer|forcer, entree, env (or "*"),
// variable, forcer, confirme}. M294: no action changes the project's environment any more (ProjetAcces.Env is only read).
func (s *Serveur) apiAccesModifier(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Projet, Action, Entree, Env, Variable string
		Forcer, Confirme                      bool
		MotDePasse                            string `json:"mot_de_passe"`
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, string(errCoffreRequete))
		return
	}
	if !s.accesPret(w, c.Projet) {
		return
	}
	if c.Action == "ajouter" && modeNatif.Load() && !s.acces.Projet(c.Projet).ForcerInfraNatif {
		for _, x := range s.coffre.Liste() {
			if x.ID == c.Entree && x.Portee == "infra" { // refused before asking for the password
				s.erreur(w, http.StatusConflict, errAccesInfraNatif.Error())
				return
			}
		}
	}
	if c.Action == "ajouter" || c.Action == "forcer" && c.Forcer { // C25: giving a key, not taking one back
		if code, err := s.preuvePresence(r, c.MotDePasse); err != nil {
			s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "hub", Projet: c.Projet, Action: "accès refusé: " + c.Action, Resultat: err.Error()})
			s.erreur(w, code, err.Error())
			return
		}
	}
	var err error
	switch c.Action {
	case "ajouter":
		var e EntreeCoffre
		for _, x := range s.coffre.Liste() {
			if x.ID == c.Entree {
				e = x
			}
		}
		if e.ID == "" {
			err = errCoffreInconnu
		} else {
			err = s.donnerAccesProjet(c.Projet, e, c.Env, c.Variable, deQui(r))
		}
	case "forcer":
		if c.Forcer && !c.Confirme {
			err = errAccesConfirmer
			break
		}
		if err = s.acces.ForcerInfra(c.Projet, c.Forcer); err == nil {
			s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "hub", Projet: c.Projet, Action: "forcer_infra_natif",
				Resultat: fmt.Sprint(c.Forcer)})
		}
	case "retirer", "renommer":
		fait := false
		for _, env := range envsVises(c.Env) {
			if c.Action == "retirer" {
				err = s.acces.Retirer(c.Projet, c.Entree, env)
			} else {
				err = s.acces.RenommerVariable(c.Projet, c.Entree, env, c.Variable)
			}
			if errors.Is(err, errAccesInconnu) && c.Env == tousEnvs {
				err = nil
				continue
			} else if err != nil {
				break
			}
			fait = true
			if c.Action == "retirer" {
				s.auditAcces(deQui(r), c.Projet, "acces_retire", s.entreeCoffre(c.Entree), "", env)
			}
		}
		if err == nil && !fait {
			err = errAccesInconnu
		}
	default:
		err = errCoffreRequete
	}
	switch {
	case errors.Is(err, errAccesDoublon), errors.Is(err, errAccesDeja), errors.Is(err, errAccesInfraNatif):
		s.erreur(w, http.StatusConflict, err.Error())
	case errors.Is(err, errAccesConfirmer):
		s.erreur(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, errAccesInconnu):
		s.erreur(w, http.StatusNotFound, err.Error())
	case err != nil:
		s.erreurCoffre(w, err)
	default:
		var inj EtatInjection
		var errInj error
		if p, ok := s.projetNomme(c.Projet); ok {
			if inj, errInj = s.injecterAcces(p, nil); errInj != nil {
				fmt.Fprintln(os.Stderr, "access injection:", p.Nom+":", errInj)
			}
		}
		etat := s.etatAcces(c.Projet)
		if errInj != nil { // the plan says ok, the file was not written: a revoked value may still be in it (M43 A5)
			r := etat["resume"].(ResumeAcces)
			r.Etat = inj.Etat
			etat["injection"], etat["resume"] = inj, r
		}
		s.ecrireJSON(w, etat)
	}
}
