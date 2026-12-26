package main

// Signing the commits (3.5.9, Settings > Integrations > GitHub, off by default): a key of this computer's own,
// on the account as a signing key only (it opens no repository, unlike the connection's key), signs the commits
// of the projects linked with the connection, so that GitHub marks them Verified and a branch that requires
// signed commits takes them. Claude signs its own with a copy in the project's .git, the only place its sandbox
// reads: Claude can read that key, which is why it is not the one that pushes. The commits Athanor makes itself
// are signed with the key in Athanor's data and the system's ssh-keygen, never with what the project's settings
// name (Claude can write them).
//
//   athanor github sign [--try]   the key made, checked and put on the account (--try: with the kept
//                                     sign-in only, 3 when it may not and the window must ask GitHub)
//   athanor github stop-signing     the key off the account (when the kept sign-in may) and off this computer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

func fichierSignatureGH(compte ...string) string {
	return dossierConnexionGH(compte...) + "/signature"
}

// signatureActiveGH: this computer signs the commits of the projects linked with that account.
func signatureActiveGH(compte ...string) bool {
	st, err := os.Stat(fichierSignatureGH(compte...))
	return err == nil && st.Mode().IsRegular()
}

func idSignatureGH(compte ...string) string {
	b, _ := os.ReadFile(fichierSignatureGH(compte...) + ".id")
	if id := strings.TrimSpace(string(b)); reCleIDGH.MatchString(id) {
		return id
	}
	return ""
}

// scopesConnexionGH: what a sign-in of the connection asks; with the signing on for an account, the right to take its key off
// too (Connect again and Complete the connection replace the kept sign-in).
func scopesConnexionGH() string {
	if signatureActiveGH() || slices.ContainsFunc(comptesGH(), func(c ConnexionGH) bool { return c.Signe }) {
		return "user:email,admin:public_key,admin:ssh_signing_key"
	}
	return "user:email,admin:public_key"
}

// gitSigneSSH: git signs with an SSH key from 2.34 on; an older one would refuse every commit.
var gitSigneSSH = sync.OnceValue(func() bool {
	out, _ := commande("git", "version").Output()
	m := regexp.MustCompile(`(\d+)\.(\d+)`).FindStringSubmatch(string(out))
	if m == nil {
		return false
	}
	maj, _ := strconv.Atoi(m[1])
	mineure, _ := strconv.Atoi(m[2])
	return maj > 2 || maj == 2 && mineure >= 34
})

var errSignatureRefuseeGH = errors.New("GitHub refused the signing key")

// besoinFenetreSignatureGH: what sign --try says when the window must ask GitHub (the app opens it).
const besoinFenetreSignatureGH = "A sign-in is needed to put the signing key on the account."

// installerSignatureGH: a new key, checked by signing with it, put on the account as a signing key, kept as
// this computer's; the previous one, if any, taken off the account.
func installerSignatureGH(ses *sessionGH) error {
	if !gitSigneSSH() {
		return errors.New("git 2.34 or newer is needed to sign with an SSH key: update git")
	}
	d, signature := dossierConnexionGH(ses.login), fichierSignatureGH(ses.login)
	neuve := d + "/signature.neuve"
	os.Remove(neuve)
	os.Remove(neuve + ".pub")
	defer os.Remove(neuve)
	defer os.Remove(neuve + ".pub")
	pc := coupeValide(firstNonEmpty(lireMachinePC().Nom, "PC"), 50)
	commentaire := "athanor-signature-" + coupeOctets(reNonNomCle.ReplaceAllStringFunc(ses.login+"-"+pc, func(s string) string { return strings.Repeat("-", len(s)) }), 60)
	if commande(programmeGH("ssh-keygen"), "-q", "-t", "ed25519", "-N", "", "-C", commentaire, "-f", filepath.ToSlash(neuve)).Run() != nil {
		return errors.New("cannot create the key")
	}
	essai := d + "/signature.essai"
	_ = os.WriteFile(essai, []byte("athanor\n"), 0o600)
	err := commande(programmeGH("ssh-keygen"), "-Y", "sign", "-n", "git", "-f", filepath.ToSlash(neuve), filepath.ToSlash(essai)).Run()
	os.Remove(essai)
	os.Remove(essai + ".sig")
	if err != nil {
		return errors.New("this computer's ssh-keygen cannot sign (OpenSSH 8.0 or newer is needed)")
	}
	pub, _ := os.ReadFile(neuve + ".pub")
	out, _, err := ses.gh.api("-X", "POST", "user/ssh_signing_keys", "-f", "title=Athanor signing ("+pc+")", "-f", "key="+strings.TrimRight(string(pub), "\r\n"))
	var k struct {
		ID json.Number `json:"id"`
	}
	_ = json.Unmarshal(out, &k)
	if err != nil || !reCleIDGH.MatchString(k.ID.String()) {
		return errSignatureRefuseeGH
	}
	ancien := idSignatureGH(ses.login)
	if os.Rename(neuve, signature) != nil || os.Rename(neuve+".pub", signature+".pub") != nil {
		_, _, _ = ses.gh.api("-X", "DELETE", "user/ssh_signing_keys/"+k.ID.String())
		return errors.New("cannot save the key")
	}
	_ = os.Chmod(signature, 0o600)
	if ancien != "" && ancien != k.ID.String() {
		_, _, _ = ses.gh.api("-X", "DELETE", "user/ssh_signing_keys/"+ancien)
	}
	return ecrireFichierPrive(signature+".id", k.ID.String()+"\n")
}

// signerGH: athanor github sign [--try] [LOGIN].
func signerGH(args []string, w io.Writer) int {
	errw := w
	if w == os.Stdout {
		errw = os.Stderr
	}
	essai := argGH(args, 0) == "--try"
	if essai {
		args = args[1:]
	}
	compte := argGH(args, 0)
	c := lireConnexionGH(compte)
	if !c.Connecte || compte != "" && !strings.EqualFold(c.Login, compte) {
		fmt.Fprintln(w, "This computer is not connected to GitHub: connect it first (Settings > Integrations > GitHub).")
		return 1
	}
	verrou := verrouFichierGH(donneesGitHub()+"/connexion.verrou", 0)
	if verrou == nil {
		fmt.Fprintln(w, "Another GitHub window is already open: finish it first.")
		return 1
	}
	defer verrou.Close()
	if essai {
		ses := sessionGardeeGH(compte)
		if ses == nil {
			fmt.Fprintln(w, besoinFenetreSignatureGH)
			return 3
		}
		defer ses.fermer()
		if err := installerSignatureGH(ses); errors.Is(err, errSignatureRefuseeGH) {
			fmt.Fprintln(w, besoinFenetreSignatureGH) // the kept sign-in may not put a signing key: the window asks GitHub for that right
			return 3
		} else if err != nil {
			fmt.Fprintln(w, "Not signed: "+err.Error())
			return 1
		}
		appliquerSignatureProjetsGH()
		fmt.Fprintln(w, "Signing on: the commits of the projects linked with this connection are now signed.")
		return 0
	}
	ses, code := ouvrirSessionGH(w, errw, "user:email,admin:public_key,admin:ssh_signing_key", "=== Sign the commits of this computer's projects ===\n\n"+
		"1. Below, GitHub shows a one-time code. Press Enter: your browser opens on GitHub.\n"+
		"2. Paste the code there and authorize.\n\n"+
		"Athanor puts a key \"Athanor signing (this computer)\" on your GitHub account as a signing key only: it\n"+
		"opens no repository. The commits of the projects linked with this connection are signed with it, and GitHub\n"+
		"marks them Verified. Claude reads it to sign its own commits: unchecking the option in Settings > Integrations\n"+
		"> GitHub takes it off your account.\n\n")
	if ses == nil {
		return code
	}
	defer ses.fermer()
	if !strings.EqualFold(ses.login, c.Login) {
		fmt.Fprintf(w, "\nSigned in as %s, but this computer is connected to GitHub as %s: nothing was signed. Sign in with %s.\n", ses.login, c.Login, c.Login)
		return 1
	}
	if err := installerSignatureGH(ses); err != nil {
		fmt.Fprintf(w, "\nNot signed: %v.\n", err)
		return 1
	}
	_ = garderJetonSessionGH(ses) // the kept sign-in may now take the signing key off too
	appliquerSignatureProjetsGH()
	fmt.Fprintln(w, "\nDone: the commits of the projects linked with this connection are now signed, and GitHub marks them Verified. You can close this window.")
	return 0
}

// nePlusSignerGH: athanor github stop-signing [LOGIN].
func nePlusSignerGH(args []string, w io.Writer) int {
	compte := argGH(args, 0)
	if compte != "" && !strings.EqualFold(lireConnexionGH(compte).Login, compte) {
		fmt.Fprintf(w, "%s is not connected here.\n", compte)
		return 1
	}
	id, signature := idSignatureGH(compte), fichierSignatureGH(compte)
	retiree := false
	if ses := sessionGardeeGH(compte); ses != nil && id != "" {
		_, _, err := ses.gh.api("-X", "DELETE", "user/ssh_signing_keys/"+id)
		retiree = err == nil
		ses.fermer()
	}
	for _, f := range []string{"", ".pub", ".id"} {
		if err := os.Remove(signature + f); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(w, "Cannot remove it: "+err.Error())
			return 1
		}
	}
	appliquerSignatureProjetsGH() // at once: Claude would go on signing with a key GitHub no longer knows (Unverified)
	if retiree {
		fmt.Fprintln(w, "Signing off: the signing key was removed from your GitHub account.")
	} else if id != "" {
		fmt.Fprintln(w, "Signing off on this computer: remove the key \"Athanor signing\" from your GitHub account (Settings > SSH and GPG keys).")
	}
	return 0
}

// reglagesSignatureGH: what the project's git is told to sign Claude's commits with (ssh-keygen named: in native
// Windows, a git started outside Git Bash would not find Git's own).
//
// athanor.signature names the account whose key signs: Claude can write it, and it only chooses among the keys kept here.
func reglagesSignatureGH(copie, compte string) [][2]string {
	return [][2]string{{"gpg.format", "ssh"}, {"user.signingkey", copie}, {"gpg.ssh.program", filepath.ToSlash(programmeGH("ssh-keygen"))},
		{"commit.gpgsign", "true"}, {"athanor.signature", firstNonEmpty(compte, "true")}}
}

// appliquerSignatureProjetsGH: every project linked on this computer follows the setting at once (a running
// cycle included), not only from its next cycle.
func appliquerSignatureProjetsGH() {
	es, _ := os.ReadDir(donneesGitHub())
	for _, e := range es {
		b, err := os.ReadFile(filepath.Join(donneesGitHub(), e.Name(), "projet"))
		if p := cheminNatifPilote(strings.TrimSpace(string(b))); e.IsDir() && err == nil && estDossierGH(p) {
			appliquerSignatureGH(p)
		}
	}
}

// appliquerSignatureGH: the project's git signs as this computer says, at each cycle and when the setting
// changes: on for a project linked with the connection (a copy of the key in its .git, which a worker's copy of
// the project shares), off otherwise; only what Athanor set is taken off.
func appliquerSignatureGH(projet string) {
	commun, err := gitSortie(projet, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || commun == "" {
		return
	}
	copie := commun + "/athanor-signature"
	r, lie := lireReglagesGH(dossierGH(projet))
	if cle, err := os.ReadFile(fichierSignatureGH(r.Compte)); err == nil && lie && r.Connexion && gitSigneSSH() {
		if b, _ := os.ReadFile(copie); !bytes.Equal(b, cle) && ecrireAtomique(copie, cle, 0o600) != nil {
			return
		}
		for _, kv := range reglagesSignatureGH(copie, r.Compte) {
			_ = gitP(projet, nil, "config", kv[0], kv[1]).Run()
		}
		return
	}
	// --local: the project's own settings, not the ones gitP forces (commit.gpgsign=false…)
	if gitP(projet, nil, "config", "--local", "--get", "athanor.signature").Run() != nil {
		return
	}
	for _, kv := range reglagesSignatureGH(copie, "") {
		if v, _ := gitSortie(projet, "config", "--local", "--get", kv[0]); v == kv[1] || kv[0] == "athanor.signature" {
			_ = gitP(projet, nil, "config", "--local", "--unset", kv[0]).Run()
		}
	}
	os.Remove(copie)
}

// optionsSignatureGH: git signing a commit Athanor makes itself in a project that signs (athanor.signature),
// with the key in Athanor's data and the system's ssh-keygen; nothing when this computer does not sign for that account.
func optionsSignatureGH(compte string) []string {
	if !signatureActiveGH(compte) || !gitSigneSSH() {
		return nil
	}
	return []string{"-c", "gpg.format=ssh", "-c", "user.signingkey=" + fichierSignatureGH(compte), "-c", "gpg.ssh.program=" + programmeGH("ssh-keygen"), "-c", "commit.gpgsign=true"}
}
