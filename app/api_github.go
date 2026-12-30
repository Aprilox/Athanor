package main

// GitHub link of a project. The work is done on the pilot's side by the kit's executable (athanor github,
// outil_github_cmd.go), outside Claude's reach: linking signs in to GitHub once, in a visible window,
// gives the repository its own key (valid for that repository alone) and signs out; the pilot then pushes
// after each milestone with that key.

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var (
	reDepotGitHub   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	reNomGitHub     = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	reBrancheGitHub = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,99}$`)
	reShaGitHub     = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	reEmailAuteur   = regexp.MustCompile(`^[^\s<>@"]{1,64}@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$`)
)

// GitHubVue: what athanor github status prints.
type GitHubVue struct {
	Gh          bool            `json:"gh"`
	Ssh         bool            `json:"ssh"`
	Lie         bool            `json:"lie"`
	Depot       string          `json:"depot,omitempty"`
	URL         string          `json:"url,omitempty"`
	Branche     string          `json:"branche,omitempty"`
	Auto        bool            `json:"auto"`
	Compte      string          `json:"compte,omitempty"`
	LieLe       string          `json:"lie_le,omitempty"`
	Dernier     json.RawMessage `json:"dernier,omitempty"`
	AvisAlertes string          `json:"avis_alertes,omitempty"` // a held push: "attente" (Claude checks it next), "fausse" (it found no real secret)
	Atelier     bool            `json:"atelier"`                // the workshop shared on GitHub
	Equipe      bool            `json:"equipe"`                 // several computers (pcs.go)
	Versions    string          `json:"versions"`               // its releases: "" none, ask, auto
	Version     *versionGH      `json:"version,omitempty"`      // the one under way, or the last one
	CleCompte   bool            `json:"cle_compte,omitempty"`   // the key is on the user's account (a collaborator, 2.37)
	Connexion   bool            `json:"connexion,omitempty"`    // the project uses this computer's connection to GitHub
	ConnexionPC ConnexionGH     `json:"connexion_pc"`           // this computer's connection, whatever the project
	// author of the commits: chosen name and email, Claude co-author or not, and what to propose
	Identite json.RawMessage `json:"identite,omitempty"`
}

// lireJSONFinal: the JSON object a command printed on its last line (a "{" inside its texts, such as the
// {0} of a message, is never mistaken for its start).
func lireJSONFinal(out string, v any) error {
	return json.Unmarshal([]byte(derniereLigneJSON(out)), v)
}

func citerShell(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// argsGitHub: athanor github COMMAND PROJECT ARGS… (the project as Windows names it: the pilot's side
// converts it).
func argsGitHub(p Projet, commande string, args ...string) []string {
	return append([]string{"github", commande, p.Dossier}, args...)
}

// executerGitHub: athanor github COMMAND on the pilot's side, its output.
func (s *Serveur) executerGitHub(p Projet, delai time.Duration, commande string, args ...string) (string, error) {
	return executerKitArgs(s.kitCourant(), delai, argsGitHub(p, commande, args...)...)
}

func nomDepotPropose(nom string) string {
	b := strings.Builder{}
	for _, r := range nom {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	s := strings.Trim(b.String(), ".-")
	if len(s) > 100 {
		s = s[:100]
	}
	if s == "" {
		s = "athanor-project"
	}
	return s
}

func (s *Serveur) etatGitHub(p Projet) (GitHubVue, error) {
	var v GitHubVue
	out, err := s.executerGitHub(p, 45*time.Second, "status")
	if err != nil {
		if strings.Contains(err.Error(), "no answer after") {
			return v, errors.New("GitHub: no answer from WSL after 45 s (still starting?). Try Refresh in a moment.")
		}
		return v, err
	}
	if i := strings.Index(out, "{"); i > 0 { // a login shell may print something first
		out = out[i:]
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return v, errors.New("GitHub: unreadable answer from WSL")
	}
	return v, nil
}

// apiGitHubComptes: GET /api/github/comptes: the accounts connected here and the organisations each one opens, asked to
// GitHub each time (the page keeps them).
func (s *Serveur) apiGitHubComptes(w http.ResponseWriter, r *http.Request) {
	out, err := executerKitArgs(s.kitCourant(), time.Minute, "github", "accounts")
	var l ComptesGH
	if err != nil || lireJSONFinal(out, &l) != nil {
		s.erreur(w, http.StatusBadGateway, "GitHub: unreadable answer from WSL")
		return
	}
	s.ecrireJSON(w, l)
}

// apiGitHubConnexion: this computer's connection to GitHub (GET: its state; POST connecter: the sign-in
// window; POST deconnecter). compte: which account, the first one by default.
func (s *Serveur) apiGitHubConnexion(w http.ResponseWriter, r *http.Request) {
	k := s.kitCourant()
	if r.Method == http.MethodPost {
		var c struct {
			Action string `json:"action"`
			Compte string `json:"compte"`
		}
		if err := lireCorps(r, &c); err != nil || c.Compte != "" && !reCompteGH.MatchString(c.Compte) {
			s.erreur(w, http.StatusBadRequest, "Invalid request")
			return
		}
		switch c.Action {
		case "connecter":
			if s.fenetreAilleurs(w, r, false, "github", "connect") {
				return
			}
			if err := fenetreKit(k, "GitHub", "github", "connect"); err != nil {
				s.erreur(w, http.StatusInternalServerError, err.Error())
				return
			}
			s.msg(w, "A window opens: sign in to GitHub there, once. This computer then pushes, creates your repositories and reads their checks without signing in.")
			return
		case "deconnecter":
			if _, err := executerKitArgs(k, 2*time.Minute, "github", "disconnect", c.Compte); err != nil {
				s.erreur(w, http.StatusInternalServerError, err.Error())
				return
			}
		case "garder-acces": // the connection completed (made before 3.5.2): one sign-in, kept
			if s.fenetreAilleurs(w, r, false, "github", "keep-access") {
				return
			}
			if err := fenetreKit(k, "GitHub", "github", "keep-access"); err != nil {
				s.erreur(w, http.StatusInternalServerError, err.Error())
				return
			}
			s.msg(w, "A window opens: sign in to GitHub there, once, to complete this computer's connection.")
			return
		case "oublier-acces":
			if _, err := executerKitArgs(k, time.Minute, "github", "forget-access"); err != nil {
				s.erreur(w, http.StatusInternalServerError, err.Error())
				return
			}
		case "signer": // the commits signed (3.5.9): with the kept sign-in when it may, else a window asks GitHub for that right
			out, err := executerKitArgs(k, 2*time.Minute, "github", "sign", "--try", c.Compte)
			if err == nil {
				s.msg(w, "The commits of the projects linked with this connection are now signed: GitHub marks them Verified.")
				return
			}
			if !strings.Contains(out, besoinFenetreSignatureGH) {
				s.erreur(w, http.StatusBadGateway, derniereLigneSortie(out))
				return
			}
			signer := []string{"github", "sign"}
			if c.Compte != "" {
				signer = append(signer, c.Compte)
			}
			if s.fenetreAilleurs(w, r, false, signer...) {
				return
			}
			if err := fenetreKit(k, "GitHub", signer...); err != nil {
				s.erreur(w, http.StatusInternalServerError, err.Error())
				return
			}
			s.msg(w, "A window opens: sign in to GitHub there, once, to put the signing key on your account.")
			return
		case "ne-plus-signer":
			out, err := executerKitArgs(k, time.Minute, "github", "stop-signing", c.Compte)
			switch {
			case err != nil:
				s.erreur(w, http.StatusInternalServerError, err.Error())
			case strings.Contains(out, "removed from your GitHub account"):
				s.msg(w, "Signing is off: the signing key was removed from your GitHub account.")
			case strings.Contains(out, "SSH and GPG keys"):
				s.msg(w, "Signing is off on this computer: remove the key “Athanor signing” from your GitHub account (Settings › SSH and GPG keys).")
			default:
				s.msg(w, "Signing is off.")
			}
			return
		default:
			s.erreur(w, http.StatusBadRequest, "Unknown")
			return
		}
	}
	out, err := executerKitArgs(k, 45*time.Second, "github", "connection")
	var c ConnexionGH
	if err != nil || lireJSONFinal(out, &c) != nil {
		s.erreur(w, http.StatusBadGateway, "GitHub: unreadable answer from WSL")
		return
	}
	s.ecrireJSON(w, struct {
		ConnexionGH
		JalonsCommits bool `json:"jalons_commits"`
	}{c, jalonsDansCommits(k.Racine)})
}

func (s *Serveur) apiGitHubVoir(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	v, err := s.etatGitHub(p)
	if err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireJSON(w, map[string]any{"github": v, "nom_propose": nomDepotPropose(p.Nom)})
}

// argsLierGitHub: the checked command of the window where the user signs in to GitHub once and the repository
// gets its key.
func argsLierGitHub(p Projet, mode, cible string, auto bool, branche string, atelier, equipe bool) ([]string, error) {
	switch mode {
	case "creer":
		var err error
		if cible, err = depotACreer(cible, p.Nom); err != nil {
			return nil, err
		}
	case "existant":
		cible = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(cible), "https://github.com/"), ".git")
		if !reDepotGitHub.MatchString(cible) {
			return nil, errors.New("Invalid repository: write it as OWNER/NAME (e.g. octocat/my-site).")
		}
	default:
		return nil, errors.New("Unknown")
	}
	if branche != "" && (!reBrancheGitHub.MatchString(branche) || strings.Contains(branche, "..")) {
		return nil, errors.New("Invalid branch name.")
	}
	a := "1"
	if !auto {
		a = "0"
	}
	partage := "0"
	if atelier {
		partage = "1"
	}
	args := []string{map[string]string{"creer": "create", "existant": "existing"}[mode], cible, a, branche, partage}
	if equipe && mode == "existant" {
		args = append(args, "1") // joining the computers of a project (pcs.go): linked, then the team's work comes in
	}
	return argsGitHub(p, "link", args...), nil
}

// ouvrirLien: the address in the default browser (a variable: the tests replace it, they never open one).
var ouvrirLien = Ouvrir

func (s *Serveur) apiGitHub(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	var c struct {
		Action      string `json:"action"`
		Mode        string `json:"mode"`
		Valeur      string `json:"valeur"`
		Auto        bool   `json:"auto"`
		Atelier     bool   `json:"atelier"`
		Branche     string `json:"branche"`
		Nom         string `json:"nom"`
		Email       string `json:"email"`
		SansCo      bool   `json:"sans_coauteur"`
		Equipe      bool   `json:"equipe"`
		Versions    string `json:"versions"`
		WorkflowsOK bool   `json:"workflows_ok"` // the user said yes to a repository with GitHub Actions workflows
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	switch c.Action {
	case "lier", "connexion":
		// this computer connected to GitHub: a repository of the account (its own, a collaborator's) is
		// linked at once, no window (only creating one signs in)
		v, _ := s.etatGitHub(p)
		if c.Action == "connexion" { // a linked project moves to the connection: same repository, same settings
			if !v.Lie || !reDepotGitHub.MatchString(v.Depot) {
				s.erreur(w, http.StatusBadRequest, "Not linked to GitHub.")
				return
			}
			c.Mode, c.Valeur, c.Branche, c.Auto, c.Atelier, c.WorkflowsOK = "existant", v.Depot, v.Branche, v.Auto, v.Atelier, true
		}
		if c.Mode == "existant" && v.ConnexionPC.Connecte {
			depot := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(c.Valeur), "https://github.com/"), ".git")
			b := strings.TrimSpace(c.Branche)
			if !reDepotGitHub.MatchString(depot) || (b != "" && (!reBrancheGitHub.MatchString(b) || strings.Contains(b, ".."))) {
				s.erreur(w, http.StatusBadRequest, "Invalid repository: write it as OWNER/NAME (e.g. octocat/my-site).")
				return
			}
			un := func(x bool) string {
				if x {
					return "1"
				}
				return "0"
			}
			out, _ := s.executerGitHub(p, 15*time.Minute, "link-account", depot, un(c.Auto), b, un(c.Atelier || c.Equipe), un(c.Equipe), un(c.WorkflowsOK))
			var res ResultatLierCompte
			if lireJSONFinal(out, &res) != nil {
				s.erreur(w, http.StatusBadGateway, raisonPoussee(out))
				return
			}
			if res.Resultat == "lie" || res.Resultat == "lie-sans-equipe" {
				_ = s.reglerVersions(p, c.Versions)
			}
			gh, _ := s.etatGitHub(p)
			s.ecrireJSON(w, map[string]any{"lie_compte": res, "github": gh})
			return
		}
		if !v.ConnexionPC.Connecte {
			// every project pushes with this computer's connection (no key for one repository any more)
			s.erreur(w, http.StatusBadRequest, "This computer is not connected to GitHub: Settings › Integrations › GitHub.")
			return
		}
		if c.Mode == "creer" && v.ConnexionPC.AccesGarde {
			// the access kept on this computer: the repository is created here, no window
			nom, err := depotACreer(c.Valeur, p.Nom)
			if err != nil {
				s.erreur(w, http.StatusBadRequest, err.Error())
				return
			}
			b := strings.TrimSpace(c.Branche)
			if b != "" && (!reBrancheGitHub.MatchString(b) || strings.Contains(b, "..")) {
				s.erreur(w, http.StatusBadRequest, "Invalid branch name.")
				return
			}
			un := map[bool]string{true: "1", false: "0"}
			out, err := s.executerGitHub(p, 15*time.Minute, "link", "create", nom, un[c.Auto], b, un[c.Atelier || c.Equipe])
			gh, _ := s.etatGitHub(p)
			if err != nil || !gh.Lie {
				s.erreur(w, http.StatusBadGateway, firstNonEmpty(derniereLigneTexte(out), "GitHub: unreadable answer from WSL"))
				return
			}
			_ = s.reglerVersions(p, c.Versions)
			s.ecrireJSON(w, map[string]any{"cree": gh.Depot, "github": gh})
			return
		}
		lier, err := argsLierGitHub(p, c.Mode, strings.TrimSpace(c.Valeur), c.Auto, strings.TrimSpace(c.Branche), c.Atelier || c.Equipe, c.Equipe)
		if err != nil {
			s.erreur(w, http.StatusBadRequest, err.Error())
			return
		}
		if s.fenetreAilleurs(w, r, false, lier...) {
			return
		}
		if err := fenetreKit(s.kitCourant(), "GitHub", lier...); err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.msg(w, "A window opens: sign in to GitHub there to create the repository (nothing of that sign-in is kept). The project then pushes with this computer's connection.")
	case "pousser", "malgre", "remplacer":
		args := []string{}
		if c.Action == "remplacer" {
			// GitHub's branch replaced by the project, as the user saw it (that commit: a newer one is never lost)
			if !reShaGitHub.MatchString(c.Valeur) {
				s.erreur(w, http.StatusBadRequest, "Invalid request")
				return
			}
			args = append(args, "--replace="+c.Valeur)
		}
		if c.Action == "malgre" {
			// exactly the commit the user reviewed (athanor github refuses any other)
			if !reShaGitHub.MatchString(c.Valeur) {
				s.erreur(w, http.StatusBadRequest, "Invalid request")
				return
			}
			args = append(args, "--anyway="+c.Valeur)
		}
		avant, _ := s.etatGitHub(p)
		out, _ := s.executerGitHub(p, 20*time.Minute, "push", args...)
		v, err := s.etatGitHub(p)
		if err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		if quandDernier(v) == quandDernier(avant) { // nothing new recorded: say why
			s.erreur(w, http.StatusConflict, raisonPoussee(out))
			return
		}
		s.ecrireJSON(w, map[string]any{"github": v})
	case "recuperer", "verifier", "integrer": // working in turns: GitHub's work brought in (or only counted, before a start)
		args := []string{}
		delai := 10 * time.Minute
		if c.Action == "verifier" {
			args, delai = append(args, "--check"), 40*time.Second
		}
		if c.Action == "integrer" { // a GitHub branch with a history of its own: its files brought in all the same
			args = append(args, "--merge")
		}
		out, _ := s.executerGitHub(p, delai, "pull", args...)
		var e EtatRecuperer
		if lireJSONFinal(out, &e) != nil {
			s.erreur(w, http.StatusBadGateway, raisonPoussee(out))
			return
		}
		s.ecrireJSON(w, e)
	case "voir": // the lines that held the push (athanor github view), read again from the commits
		if !reShaGitHub.MatchString(c.Valeur) {
			s.erreur(w, http.StatusBadRequest, "Invalid request")
			return
		}
		out, _ := s.executerGitHub(p, 2*time.Minute, "view", c.Valeur)
		var v struct {
			Alertes []trouvailleGH `json:"alertes"`
		}
		if lireJSONFinal(out, &v) != nil {
			s.erreur(w, http.StatusConflict, raisonPoussee(out))
			return
		}
		s.ecrireJSON(w, v)
	case "tester": // GitHub accepts the key, a push would go through (nothing is sent)
		out, _ := s.executerGitHub(p, 2*time.Minute, "test")
		var t struct {
			Ok     bool     `json:"ok"`
			Modele string   `json:"modele"`
			Args   []string `json:"args"`
			Detail string   `json:"detail"`
		}
		if lireJSONFinal(out, &t) != nil {
			s.erreur(w, http.StatusBadGateway, raisonPoussee(out))
			return
		}
		s.ecrireJSON(w, map[string]any{"ok": t.Ok, "message_key": t.Modele, "args": t.Args, "detail": t.Detail})
	case "wip": // the work as it stands committed by Athanor itself, then pushed: no Claude, no quota needed
		if e, ok := p.LireEtat(); ok && p.PiloteActif() && e.Phase == "travail" {
			s.erreur(w, http.StatusConflict, "Claude is working on the project right now: use “Stop after cycle”, or wait for the end of the cycle, then save the work in progress.")
			return
		}
		out, err := s.executerGitHub(p, 2*time.Minute, "save")
		if err != nil {
			s.erreur(w, http.StatusConflict, raisonPoussee(out))
			return
		}
		enregistre := ""
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "Saved: ") {
				enregistre = strings.TrimPrefix(l, "Saved: ")
			}
		}
		avant, _ := s.etatGitHub(p)
		sortie, _ := s.executerGitHub(p, 20*time.Minute, "push")
		v, err := s.etatGitHub(p)
		if err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		if quandDernier(v) == quandDernier(avant) {
			s.erreur(w, http.StatusConflict, raisonPoussee(sortie))
			return
		}
		s.ecrireJSON(w, map[string]any{"github": v, "enregistre": enregistre})
	case "auto":
		a := "0"
		if c.Auto {
			a = "1"
		}
		if _, err := s.executerGitHub(p, 2*time.Minute, "auto", a); err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.msg(w, "Saved.")
	case "versions": // its releases on GitHub (outil_github_version.go)
		if c.Versions != "ask" && c.Versions != "auto" {
			c.Versions = "never"
		}
		note, err := s.changerVersions(p, c.Versions)
		if err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		if note {
			s.msg(w, "Saved. Athanor left a note in this project's requests: Claude adapts the plan when it reads it.")
			return
		}
		s.msg(w, "Saved: the pilot follows it from its next cycle.")
	case "publier_version", "refuser_version":
		publier := c.Action == "publier_version"
		if out, err := s.deciderVersion(p, publier, c.Valeur); err != nil {
			s.erreur(w, http.StatusConflict, firstNonEmpty(derniereLigneTexte(out), err.Error()))
			return
		}
		if publier {
			go s.suivreVersionFond(p)
		}
		v, _ := s.etatGitHub(p)
		s.ecrireJSON(w, map[string]any{"github": v})
	case "atelier": // the workshop shared on GitHub, or not
		a := "0"
		if c.Atelier {
			a = "1"
			if s.lireDirect(p).AtelierLien {
				s.erreur(w, http.StatusConflict, "The team's workshop goes through its direct link (Overview › Team, live): it stays out of GitHub.")
				return
			}
		}
		if _, err := s.executerGitHub(p, 2*time.Minute, "share", a); err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.msg(w, "Saved.")
	case "branche":
		b := strings.TrimSpace(c.Valeur)
		if b != "" && (!reBrancheGitHub.MatchString(b) || strings.Contains(b, "..")) {
			s.erreur(w, http.StatusBadRequest, "Invalid branch name.")
			return
		}
		if _, err := s.executerGitHub(p, 2*time.Minute, "branch", b); err != nil {
			if strings.Contains(err.Error(), "Not linked") {
				s.erreur(w, http.StatusBadRequest, "Not linked to GitHub.")
			} else {
				s.erreur(w, http.StatusBadRequest, "Invalid branch name.")
			}
			return
		}
		s.msg(w, "Saved.")
	case "identite": // author of the commits (name, email) and Claude as co-author or not
		nom, email := strings.TrimSpace(c.Nom), strings.TrimSpace(c.Email)
		if nom == "" || email == "" { // the co-author switch alone: the author as it stands, else "Athanor"
			if v, err := s.etatGitHub(p); err == nil {
				var id struct {
					Nom    string `json:"nom"`
					Email  string `json:"email"`
					Noms   []string
					Emails []struct {
						Email string `json:"email"`
					} `json:"emails"`
				}
				_ = json.Unmarshal(v.Identite, &id)
				nom, email = firstNonEmpty(nom, id.Nom), firstNonEmpty(email, id.Email)
				if nom == "" && len(id.Noms) > 0 {
					nom = id.Noms[0]
				}
				if email == "" && len(id.Emails) > 0 {
					email = id.Emails[0].Email
				}
			}
			nom, email = firstNonEmpty(nom, "Athanor"), firstNonEmpty(email, "athanor@localhost.localdomain")
		}
		if nom == "" || len(nom) > 100 || strings.ContainsAny(nom, "<>\n\r\t") {
			s.erreur(w, http.StatusBadRequest, "Invalid name.")
			return
		}
		if !reEmailAuteur.MatchString(email) {
			s.erreur(w, http.StatusBadRequest, "Invalid email.")
			return
		}
		sans := "0"
		if c.SansCo {
			sans = "1"
		}
		if _, err := s.executerGitHub(p, 2*time.Minute, "set-identity", nom, email, sans); err != nil {
			s.erreur(w, http.StatusBadRequest, err.Error())
			return
		}
		s.msg(w, "Saved: the next commits are signed this way (from the next cycle).")
	case "delier":
		avant, _ := s.etatGitHub(p)
		if _, err := s.executerGitHub(p, 5*time.Minute, "unlink"); err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.oublierCleDeploiement(p.Nom) // off the repository: delierGH
		if avant.Connexion {
			s.msg(w, "Unlinked: this computer stays connected to GitHub, for its other projects.")
			return
		}
		if avant.CleCompte {
			s.msg(w, "Unlinked: the key is deleted from this PC. GitHub keeps an unusable entry under your account's Settings › SSH and GPG keys (“Athanor …”), which you can remove.")
			return
		}
		s.msg(w, "Unlinked: the key is deleted from this PC. GitHub keeps an unusable entry under the repository's Settings › Deploy keys, which you can remove.")
	case "ouvrir":
		v, err := s.etatGitHub(p)
		if err != nil || !v.Lie || !reDepotGitHub.MatchString(v.Depot) {
			s.erreur(w, http.StatusBadRequest, "Not linked to GitHub.")
			return
		}
		if err := ouvrirLien("https://github.com/" + v.Depot); err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.ecrireJSON(w, map[string]bool{"ok": true})
	default:
		s.erreur(w, http.StatusBadRequest, "Unknown")
	}
}

func quandDernier(v GitHubVue) string {
	var d struct {
		Quand string `json:"quand"`
	}
	_ = json.Unmarshal(v.Dernier, &d)
	return d.Quand
}

// raisonPoussee: why athanor github push recorded nothing (a key translated by the interface).
func raisonPoussee(out string) string {
	for _, c := range []string{"Another push is under way.", "Not linked to GitHub.", "This push is no longer the one that was blocked: refresh.", "Cannot prepare the push folder.", "The project's commits cannot be read."} {
		if strings.Contains(out, c) {
			return c
		}
	}
	if strings.Contains(out, "Automatic push is off.") {
		return "Not linked to GitHub."
	}
	if out = strings.TrimSpace(out); out != "" {
		return out
	}
	return "GitHub: unreadable answer from WSL"
}

// suivreGitHub: the project's folder changed, its GitHub link follows (best effort).
func (s *Serveur) suivreGitHub(ancien, nouveau string) {
	_, _ = executerKitArgs(s.kitCourant(), 2*time.Minute, "github", "move", ancien, nouveau)
}

// oublierGitHub: the project's folder went to the recycle bin, its key is deleted (best effort).
func (s *Serveur) oublierGitHub(p Projet) {
	_, _ = s.executerGitHub(p, 5*time.Minute, "unlink")
}

// reexaminerBlocagesGH: a push held only for GitHub Actions workflows is checked again once, a while after Athanor
// starts, with this version's rule (an update may have narrowed it: before 3.5.2 any workflow change was held, before
// 3.5.8 the lines using the secrets, the token or an outside action): since 3.5.8 it goes. Only
// where automatic push is on; never for several computers (their pilot pushes after merging the others' work).
func (s *Serveur) reexaminerBlocagesGH() {
	time.Sleep(time.Minute) // after the start's own work
	s.mu.Lock()
	projets := append([]Projet{}, s.config.Projets...)
	s.mu.Unlock()
	if !s.kitCourant().Valide() {
		return
	}
	for _, p := range projets {
		if v, err := s.etatGitHub(p); err == nil && v.Lie && v.Auto && !v.Equipe && blocageWorkflowsSeul(v.Dernier) {
			_, _ = s.executerGitHub(p, 20*time.Minute, "push", "--auto")
		}
	}
}

// blocageWorkflowsSeul: the last push was held, for workflow lines only (no possible secret among them).
func blocageWorkflowsSeul(dernier json.RawMessage) bool {
	var d struct {
		Resultat string `json:"resultat"`
		Fichiers []struct {
			Genre string `json:"genre"`
		} `json:"fichiers"`
	}
	if json.Unmarshal(dernier, &d) != nil || d.Resultat != "bloque" || len(d.Fichiers) == 0 {
		return false
	}
	for _, f := range d.Fichiers {
		if f.Genre != "GitHub Actions workflow" {
			return false
		}
	}
	return true
}
