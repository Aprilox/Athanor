package main

// This computer's connection to the user's GitHub account: one sign-in, kept. A key "Athanor (this
// computer)" goes on the account (its Settings > SSH and GPG keys) and stays in Athanor's data
// (donneesGitHub/connexion, out of Claude's reach in a sandbox); every project of this computer can then
// be linked to a repository the account can push to — its own, one it is a collaborator of, a team's —
// without a window: athanor github link-account checks the access at once and says why when it fails.
// The sign-in is kept too (3.5.2, outil_github_acces.go): GitHub's API, out of the key's reach, then creates
// repositories and reads their checks without a window.
//
// Several accounts (5.0.0): signing in with another one adds it. The first stays the one used when nothing else is
// said; a project keeps the account it was linked with (its settings' compte).
//
//   athanor github connect            the sign-in window: the key on the account, the sign-in kept
//   athanor github connection            {connecte, login, nom, lie_le, comptes} (JSON)
//   athanor github accounts            each account and the organisations it opens (JSON, asked to GitHub)
//   athanor github disconnect [LOGIN]          the key and the sign-in out of this computer (the key off the account too)
//   athanor github link-account PROJECT OWNER/REPO [AUTO] [BRANCH] [SHARED] [TEAM] [WORKFLOWS-OK]
//   athanor github keep-access / forget-access   the connection completed (made before 3.5.2), or its sign-in forgotten (outil_github_acces.go)

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// dossierConnexionGH: where a connected account is kept: the first one's, or another one's by its login. Without a
// login, or with one that is not connected here any more: the first one's.
func dossierConnexionGH(compte ...string) string {
	if len(compte) > 0 && reCompteGH.MatchString(compte[0]) {
		if d := dossierAutreCompteGH(compte[0]); existeGH(d + "/cle") {
			return d
		}
	}
	return donneesGitHub() + "/connexion"
}

func dossierAutreCompteGH(login string) string {
	return donneesGitHub() + "/comptes/" + strings.ToLower(login)
}

// comptesGH: the accounts connected here, the first one first.
func comptesGH() []ConnexionGH {
	l := []ConnexionGH{}
	if c := lireConnexionGH(); c.Connecte {
		l = append(l, c)
	}
	es, _ := os.ReadDir(donneesGitHub() + "/comptes")
	for _, e := range es {
		if c := lireConnexionGH(e.Name()); c.Connecte && strings.EqualFold(c.Login, e.Name()) {
			l = append(l, c)
		}
	}
	return l
}

// comptesPourGH: the same, the owner's own account first (what is proprio's is likelier reached with it).
func comptesPourGH(proprio string) []ConnexionGH {
	l := comptesGH()
	if i := slices.IndexFunc(l, func(c ConnexionGH) bool { return strings.EqualFold(c.Login, proprio) }); i > 0 {
		l[0], l[i] = l[i], l[0]
	}
	return l
}

// fichiersCleGH: the key and GitHub's SSH identity the project pushes with.
func fichiersCleGH(d string, r reglagesGH) (cle, knownHosts string) {
	if r.Connexion {
		c := dossierConnexionGH(r.Compte)
		return c + "/cle", c + "/known_hosts"
	}
	return d + "/cle", d + "/known_hosts"
}

// ConnexionGH: what is known of this computer's connection.
type ConnexionGH struct {
	Connecte bool   `json:"connecte"`
	Login    string `json:"login,omitempty"`
	Nom      string `json:"nom,omitempty"`
	LieLe    string `json:"lie_le,omitempty"`
	CleID    string `json:"-"`
	// creating a repository without a window (outil_github_acces.go)
	AccesGarde bool `json:"acces_garde,omitempty"`
	// the projects' commits signed (outil_github_signature.go)
	Signe bool `json:"signe,omitempty"`
	// every account connected here, this one included (etatConnexionGH)
	Comptes []ConnexionGH `json:"comptes,omitempty"`
}

// etatConnexionGH: the first account, and them all: what the app shows.
func etatConnexionGH() ConnexionGH {
	c := lireConnexionGH()
	c.Comptes = comptesGH()
	return c
}

func lireConnexionGH(compte ...string) ConnexionGH {
	var c ConnexionGH
	d := dossierConnexionGH(compte...)
	for _, kv := range lignesCleValeur(d + "/info") {
		switch kv[0] {
		case "login":
			if reCompteGH.MatchString(kv[1]) {
				c.Login = kv[1]
			}
		case "nom":
			if nomAuteurValideGH(kv[1]) {
				c.Nom = kv[1]
			}
		case "lie_le":
			if reLieLeGH.MatchString(kv[1]) {
				c.LieLe = kv[1]
			}
		case "cle_id":
			if reCleIDGH.MatchString(kv[1]) {
				c.CleID = kv[1]
			}
		}
	}
	cle, err1 := os.Stat(d + "/cle")
	kh, err2 := os.Stat(d + "/known_hosts")
	c.Connecte = c.Login != "" && err1 == nil && cle.Mode().IsRegular() && err2 == nil && kh.Size() > 0
	if a, ok := lireAccesGH(compte...); ok && c.Connecte && strings.EqualFold(a.Login, c.Login) {
		c.AccesGarde = true
	}
	c.Signe = c.Connecte && signatureActiveGH(compte...)
	return c
}

func connexionPresenteGH() bool { return lireConnexionGH().Connecte }

// installerConnexionGH: a new key on the signed-in account (the session needs admin:public_key), kept as
// this computer's connection; the previous one, if any, removed from the account. Another account than the first one
// gets a place of its own, beside it.
func installerConnexionGH(ses *sessionGH, w io.Writer) error {
	d, ancien := dossierConnexionGH(ses.login), lireConnexionGH(ses.login)
	if !strings.EqualFold(ancien.Login, ses.login) {
		if ancien.Connecte {
			d = dossierAutreCompteGH(ses.login)
		}
		ancien = ConnexionGH{}
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(d, 0o700)
	os.Remove(d + "/cle.neuve")
	os.Remove(d + "/cle.neuve.pub")
	pc := coupeValide(firstNonEmpty(lireMachinePC().Nom, "PC"), 50)
	commentaire := "athanor-" + coupeOctets(reNonNomCle.ReplaceAllStringFunc(ses.login+"-"+pc, func(s string) string { return strings.Repeat("-", len(s)) }), 60)
	if commande(programmeGH("ssh-keygen"), "-q", "-t", "ed25519", "-N", "", "-C", commentaire, "-f", filepath.ToSlash(d+"/cle.neuve")).Run() != nil {
		return fmt.Errorf("cannot create the key")
	}
	pub, _ := os.ReadFile(d + "/cle.neuve.pub")
	out, erreur, _ := ses.gh.api("-X", "POST", "user/keys", "-f", "title=Athanor ("+pc+")", "-f", "key="+strings.TrimRight(string(pub), "\r\n"))
	var k struct {
		ID json.Number `json:"id"`
	}
	_ = json.Unmarshal(out, &k)
	if !reCleIDGH.MatchString(k.ID.String()) {
		os.Remove(d + "/cle.neuve")
		os.Remove(d + "/cle.neuve.pub")
		return fmt.Errorf("GitHub refused the key: %s", coupeOctets(erreur, 300))
	}
	kh, err := knownHostsGH(ses.gh)
	if err != nil {
		return fmt.Errorf("cannot read GitHub's SSH keys")
	}
	if ancien.CleID != "" && ancien.CleID != k.ID.String() {
		if _, _, err := ses.gh.api("-X", "DELETE", "user/keys/"+ancien.CleID); err == nil {
			fmt.Fprintln(w, "The previous key of this computer was removed from the account.")
		}
	}
	_ = os.WriteFile(d+"/known_hosts.neuf", []byte(kh), 0o644)
	if os.Rename(d+"/cle.neuve", d+"/cle") != nil || os.Rename(d+"/cle.neuve.pub", d+"/cle.pub") != nil || os.Rename(d+"/known_hosts.neuf", d+"/known_hosts") != nil {
		return fmt.Errorf("cannot save the key")
	}
	_ = os.Chmod(d+"/cle", 0o600)
	info := fmt.Sprintf("login=%s\nnom=%s\ncle_id=%s\nlie_le=%s\n", ses.login, ses.nom, k.ID.String(), time.Now().Format("2006-01-02T15:04:05"))
	if err := ecrireFichierPrive(d+"/info", info); err != nil {
		return err
	}
	_ = ecrireFichierPrive(d+"/compte", ses.fiche) // the commit author proposed to each project
	return nil
}

// retirerAncienneCleGH: the key a project had before (its repository's, or one of 2.37's on the account),
// removed from GitHub while signed in.
func retirerAncienneCleGH(gh ghLier, depot, id string, surCompte bool, w io.Writer) {
	switch {
	case id == "":
	case surCompte:
		if _, _, err := gh.api("-X", "DELETE", "user/keys/"+id); err == nil {
			fmt.Fprintln(w, "Previous key removed from your account.")
		}
	case depotValideGH(depot):
		if _, _, err := gh.api("-X", "DELETE", "repos/"+depot+"/keys/"+id); err == nil {
			fmt.Fprintf(w, "Previous key removed from %s.\n", depot)
		}
	}
}

// connecterGH: athanor github connect (the window).
func connecterGH(args []string, w io.Writer) int {
	errw := w
	if w == os.Stdout {
		errw = os.Stderr
	}
	verrou := verrouFichierGH(donneesGitHub()+"/connexion.verrou", 0)
	if verrou == nil {
		_ = os.MkdirAll(donneesGitHub(), 0o700)
		if verrou = verrouFichierGH(donneesGitHub()+"/connexion.verrou", 0); verrou == nil {
			fmt.Fprintln(w, "Another GitHub window is already open: finish it first.")
			return 1
		}
	}
	defer verrou.Close()
	ses, code := ouvrirSessionGH(w, errw, scopesConnexionGH(), "=== Connect this computer to GitHub ===\n\n"+
		"1. Below, GitHub shows a one-time code. Press Enter: your browser opens on GitHub.\n"+
		"2. Paste the code there. For a repository in an organisation, press Grant next to it, then authorize.\n"+
		"To add another account, choose it on GitHub's page: the ones already connected stay.\n\n"+
		"Athanor puts a key \"Athanor (this computer)\" on your GitHub account and keeps it with this sign-in,\n"+
		"out of Claude's reach: the projects of this computer then push to your repositories (or one you are a\n"+
		"collaborator of), create new ones and read their checks (GitHub Actions) without signing in again.\n"+
		"Disconnect removes both from this computer; you can revoke the sign-in on GitHub (Settings > Applications).\n\n")
	if ses == nil {
		return code
	}
	defer ses.fermer()
	if err := installerConnexionGH(ses, w); err != nil {
		fmt.Fprintf(w, "\nNot connected: %v\n", err)
		return 1
	}
	reprendreProjetsGH(w, ses.login)
	// 3.5.2: one connection for everything, its sign-in kept too (outil_github_acces.go)
	if err := garderJetonSessionGH(ses); err != nil {
		fmt.Fprintf(w, "\nConnected as %s. The projects of this computer push without signing in, but its sign-in could not be kept (%v): Settings > Integrations > GitHub > Complete the connection. You can close this window.\n", ses.login, err)
		return 0
	}
	fmt.Fprintf(w, "\nConnected as %s. You can close this window: the projects of this computer now push, create repositories and read their checks without signing in.\n", ses.login)
	return 0
}

// reprendreProjetsGH: after connecting login again, the projects linked with it whose last push was
// refused for want of it (disconnected, or the key no longer accepted) say they push again: their next
// milestone does (Push now at once). Nothing to link again.
func reprendreProjetsGH(w io.Writer, login string) {
	es, _ := os.ReadDir(donneesGitHub())
	var repris []string
	for _, e := range es {
		d := filepath.Join(donneesGitHub(), e.Name())
		r, lie := lireReglagesGH(d)
		if !e.IsDir() || !lie || !r.Connexion || !strings.EqualFold(lireConnexionGH(r.Compte).Login, login) {
			continue
		}
		var n struct {
			Resultat string `json:"resultat"`
			Modele   string `json:"modele"`
		}
		b, err := os.ReadFile(d + "/dernier.json")
		if err != nil || json.Unmarshal(b, &n) != nil || (n.Resultat != "rejete" && n.Resultat != "erreur") {
			continue
		}
		if n.Modele != modeleDeconnecteGH && !strings.HasPrefix(n.Modele, "GitHub does not accept this computer's key") && !strings.HasPrefix(n.Modele, "GitHub refused Athanor's key for") {
			continue
		}
		noterGH(d, "attente", "Connected to GitHub again: the project pushes at its next milestone (or Push now).", "", noteGitHub{})
		if p, err := os.ReadFile(d + "/projet"); err == nil {
			publierSuiviGH(cheminNatifPilote(strings.TrimSpace(string(p)))) // native Windows: Git Bash's /c/… form
		}
		repris = append(repris, r.Depot)
	}
	if len(repris) > 0 {
		fmt.Fprintf(w, "Linked projects that push again with this connection: %s.\n", strings.Join(repris, ", "))
	}
}

// deconnecterGH: athanor github disconnect [LOGIN]: the key leaves this computer (the projects that used it stay
// linked and say why they no longer push); GitHub keeps an entry that opens nothing any more, removable from its settings.
func deconnecterGH(args []string, w io.Writer) int {
	compte := argGH(args, 0)
	c := lireConnexionGH(compte)
	if compte != "" && !strings.EqualFold(c.Login, compte) {
		fmt.Fprintf(w, "%s is not connected here.\n", compte)
		return 1
	}
	// the sign-in kept: the keys go off the account too (a sign-in kept before 3.5.2 may not be allowed to)
	if ses := sessionGardeeGH(compte); ses != nil {
		if c.CleID != "" {
			if _, _, err := ses.gh.api("-X", "DELETE", "user/keys/"+c.CleID); err == nil {
				fmt.Fprintln(w, "This computer's key was removed from your GitHub account.")
			}
		}
		if id := idSignatureGH(compte); id != "" {
			if _, _, err := ses.gh.api("-X", "DELETE", "user/ssh_signing_keys/"+id); err == nil {
				fmt.Fprintln(w, "This computer's signing key was removed from your GitHub account.")
			}
		}
		ses.fermer()
	}
	_ = os.RemoveAll(dossierConnexionGH(compte))
	if l := comptesGH(); len(l) > 0 && !existeGH(dossierConnexionGH()) { // the first one gone: the next takes its place
		_ = os.Rename(dossierAutreCompteGH(l[0].Login), dossierConnexionGH())
	}
	appliquerSignatureProjetsGH() // the projects stop signing with a key gone
	if c.Login != "" {
		fmt.Fprintf(w, "Disconnected from %s.\n", c.Login)
	}
	return 0
}

// connexionGHCommande: athanor github connection: the state, for the app.
func connexionGHCommande(args []string, w io.Writer) int {
	b, _ := json.Marshal(etatConnexionGH())
	fmt.Fprintln(w, string(b))
	return 0
}

// ResultatLierCompte: what lier-compte says (its last line).
type ResultatLierCompte struct {
	Resultat  string `json:"resultat"` // lie, workflows, refuse, introuvable, reseau, erreur, deconnecte
	Detail    string `json:"detail,omitempty"`
	Depot     string `json:"depot,omitempty"`
	Branche   string `json:"branche,omitempty"`
	Workflows int    `json:"workflows,omitempty"` // workflows: how many, the user confirms
	Login     string `json:"login,omitempty"`
}

var reWorkflowGH = regexp.MustCompile(`\.ya?ml$`)

// accesDepotGH: whether the account the project's settings name reaches its repository (read), and may push to it
// (GitHub checks it before any change): resultat "" when it does, and what GitHub answered.
func accesDepotGH(d, miroir string, r reglagesGH) (sortie, resultat, detail string) {
	out, err := gitDistantGH(d, miroir, r, "ls-remote", "--symref", "{url}", "HEAD")
	switch {
	case err == nil:
	case reReseauGH.MatchString(out):
		return out, "reseau", ""
	case contientGH(out, `not found|does not exist|permission denied|denied|access rights`):
		return out, "introuvable", ""
	default:
		return out, "erreur", coupeOctets(derniereLigneSortie(out), 300)
	}
	if p, err := gitDistantGH(d, miroir, r, "push", "--dry-run", "--porcelain", "--no-verify", "{url}", ":refs/heads/athanor-verification-acces"); err != nil &&
		contientGH(p, `permission to .* denied|denied to|read only|not authorized|write access`) {
		return out, "refuse", ""
	}
	return out, "", ""
}

// lierCompteGH: the project linked to OWNER/REPO with this computer's connection, no window.
func lierCompteGH(args []string, w io.Writer) int {
	fin := func(r ResultatLierCompte, code int) int {
		b, _ := json.Marshal(r)
		fmt.Fprintln(w, string(b))
		return code
	}
	projet, ok := cheminProjetGH(argGH(args, 0))
	depot, auto, branche, partage, equipe, workflowsOK := argGH(args, 1), argGH(args, 2) != "0", argGH(args, 3), argGH(args, 4) == "1", argGH(args, 5) == "1", argGH(args, 6) == "1"
	if !ok || !depotValideGH(depot) || (branche != "" && !brancheValideGH(branche)) {
		return fin(ResultatLierCompte{Resultat: "erreur", Detail: "invalid request"}, 2)
	}
	proprio, _, _ := strings.Cut(depot, "/")
	comptes := comptesPourGH(proprio)
	if len(comptes) == 0 {
		return fin(ResultatLierCompte{Resultat: "deconnecte"}, 1)
	}
	res := ResultatLierCompte{Depot: depot}
	d := dossierGH(projet)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return fin(ResultatLierCompte{Resultat: "erreur", Detail: err.Error()}, 1)
	}
	_ = os.Chmod(d, 0o700)
	liaison := verrouFichierGH(d+"/liaison", 0)
	if liaison == nil {
		return fin(ResultatLierCompte{Resultat: "erreur", Detail: "Another GitHub window is already open for this project: finish it first."}, 1)
	}
	defer liaison.Close()
	// the settings written first (the remote's commands read them), put back as they were if anything fails
	ancien, ancienLie := lireReglagesGH(d)
	ancienTexte, errAncien := os.ReadFile(d + "/reglages")
	remettre := func() {
		if errAncien == nil {
			_ = ecrireFichierPrive(d+"/reglages", string(ancienTexte))
		} else {
			os.Remove(d + "/reglages")
		}
	}
	r := reglagesGH{Depot: depot, Branche: branche, Auto: auto, Compte: comptes[0].Login, LieLe: time.Now().Format("2006-01-02T15:04:05"),
		Atelier: partage || equipe, Connexion: true}
	if ancienLie && ancien.Depot == depot {
		r.Equipe = ancien.Equipe
		r.Versions = ancien.Versions
	}
	if ancien.Depot != depot {
		// another repository: what the private folder fetched or pushed before means nothing for this one
		_ = os.RemoveAll(d + "/miroir.git")
		os.Remove(d + "/dernier.json")
	}
	if err := ecrireReglagesGH(d, r); err != nil {
		return fin(ResultatLierCompte{Resultat: "erreur", Detail: err.Error()}, 1)
	}
	_, miroir, _, err := contexteGH(projet)
	if err != nil {
		remettre()
		return fin(ResultatLierCompte{Resultat: "erreur", Detail: err.Error()}, 1)
	}
	// the first account that may push to it; none: the best answer (one that reads it says more than one that sees nothing)
	out, vus := "", []string{}
	for _, c := range comptes {
		r.Compte = c.Login
		if err := ecrireReglagesGH(d, r); err != nil {
			remettre()
			return fin(ResultatLierCompte{Resultat: "erreur", Detail: err.Error()}, 1)
		}
		sortie, resultat, detail := accesDepotGH(d, miroir, r)
		if vus = append(vus, c.Login); len(vus) == 1 || resultat == "" || resultat == "refuse" {
			out, res.Login, res.Resultat, res.Detail = sortie, c.Login, resultat, detail
		}
		if resultat == "" || resultat == "reseau" {
			break
		}
	}
	if res.Resultat != "" {
		if remettre(); res.Resultat == "introuvable" {
			res.Login = strings.Join(vus, ", ")
		}
		return fin(res, 1)
	}
	if branche == "" {
		branche = "main"
		for _, l := range strings.Split(out, "\n") {
			if f := strings.Fields(l); len(f) == 3 && f[0] == "ref:" && f[2] == "HEAD" && strings.HasPrefix(f[1], "refs/heads/") && brancheValideGH(strings.TrimPrefix(f[1], "refs/heads/")) {
				branche = strings.TrimPrefix(f[1], "refs/heads/")
			}
		}
		r.Branche = branche
	}
	res.Branche = branche
	// GitHub Actions run the pushed code with the repository's secrets: the user decides (without the API,
	// only the workflows can be seen, not the secrets)
	if !workflowsOK {
		if _, err := gitDistantGH(d, miroir, r, "fetch", "--no-tags", "--no-write-fetch-head", "{url}", "+refs/heads/"+branche+":"+refsDistantPC+branche); err == nil {
			l, _ := sortieGH(gmGH(miroir, nil, "ls-tree", "--name-only", refsDistantPC+branche+":.github/workflows"))
			n := 0
			for _, f := range strings.Fields(l) {
				if reWorkflowGH.MatchString(f) {
					n++
				}
			}
			if n > 0 {
				remettre()
				res.Resultat, res.Workflows = "workflows", n
				return fin(res, 0)
			}
		}
	}
	if err := ecrireReglagesGH(d, r); err != nil {
		remettre()
		return fin(ResultatLierCompte{Resultat: "erreur", Detail: err.Error()}, 1)
	}
	var sortie strings.Builder
	res.Resultat = "lie"
	if lierAvecConnexionFinGH(projet, d, res.Login, depot, branche, auto, r.Atelier, equipe, "", "", false, ghLier{}, &sortie) != 0 {
		res.Resultat, res.Detail = "lie-sans-equipe", coupeOctets(derniereLigneSortie(strings.TrimSpace(sortie.String())), 300)
		return fin(res, 0)
	}
	if ancienLie && ancien.CleID != "" && !ancien.Connexion {
		res.Detail = "ancienne-cle" // the previous key stays on GitHub (no sign-in to remove it): the app says where
	}
	return fin(res, 0)
}

// lierAvecConnexionFinGH: the project's settings with the account compte, then what follows a link (the
// first push, or joining the other computers). gh: a session to remove the previous key with (lierGH),
// none from lier-compte.
func lierAvecConnexionFinGH(projet, d, compte, depot, branche string, auto, partage, equipe bool, ancienDepot, ancienID string, ancienCompte bool, gh ghLier, w io.Writer) int {
	c := lireConnexionGH(compte)
	if gh.env != nil {
		retirerAncienneCleGH(gh, ancienDepot, ancienID, ancienCompte, w)
	}
	r, _ := lireReglagesGH(d)
	equipeAvant := r.Equipe && r.Depot == depot
	if ancienDepot != "" && ancienDepot != depot {
		_ = os.RemoveAll(d + "/miroir.git")
		os.Remove(d + "/dernier.json")
	}
	if err := ecrireReglagesGH(d, reglagesGH{Depot: depot, Branche: branche, Auto: auto, Compte: c.Login,
		LieLe: time.Now().Format("2006-01-02T15:04:05"), Atelier: partage || equipe, Connexion: true, Equipe: equipeAvant}); err != nil {
		fmt.Fprintln(w, "Cannot save the settings.")
		return 1
	}
	// the project's own key, if it had one, is of no use any more
	for _, f := range []string{"cle", "cle.pub", "known_hosts"} {
		os.Remove(d + "/" + f)
	}
	if b, err := os.ReadFile(dossierConnexionGH(compte) + "/compte"); err == nil {
		if avant, _ := os.ReadFile(d + "/compte"); !strings.HasPrefix(string(avant), "login="+c.Login+"\n") { // none, or another account's
			_ = os.WriteFile(d+"/compte", b, 0o644)
		}
	}
	_ = os.WriteFile(d+"/projet", []byte(cleProjetGH(projet)+"\n"), 0o644)
	_ = ecrireExclusionAtelier(projet, partage || equipe)
	fmt.Fprintf(w, "\nLinked: %s, with this computer's connection to GitHub (%s).\n", depot, c.Login)
	time.Sleep(pauseLierGH) // a key just put on the account: GitHub takes a moment to accept it
	if equipe {
		fmt.Fprintln(w, "Joining the other computers of the project...")
		if code := pcsActiverGH([]string{projet, "1"}, w); code != 0 {
			fmt.Fprintln(w, "\nNot joined: the project is linked, the switch is in its Overview (Other computers).")
			return code
		}
		fmt.Fprintln(w, "\nDone: start the pilot in Athanor's Overview. You can close this window.")
		return 0
	}
	fmt.Fprintln(w, "First push...")
	pousserGH([]string{projet}, w)
	return 0
}
