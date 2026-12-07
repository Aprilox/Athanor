package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSignatureGH (3.5.9): a project linked with the connection signs Claude's commits (its own git, a copy of
// the key in its .git) and Athanor's (the key in Athanor's data, never the program the project names); a commit
// in Athanor's name stays unsigned; a project not linked signs nothing; signing off takes back only what Athanor
// set.
func TestSignatureGH(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil || !gitSigneSSH() {
		t.Skip("no git 2.34 or newer")
	}
	t.Setenv("ATHANOR_GITHUB_DIR", filepath.Join(t.TempDir(), "github"))
	_ = os.MkdirAll(dossierConnexionGH(), 0o700)
	cle := fichierSignatureGH()
	if out, err := exec.Command(programmeGH("ssh-keygen"), "-q", "-t", "ed25519", "-N", "", "-C", "essai", "-f", filepath.ToSlash(cle)).CombinedOutput(); err != nil {
		t.Skipf("ssh-keygen cannot make a key here: %v %s", err, out)
	}
	pub, _ := os.ReadFile(cle + ".pub")
	signataires := filepath.Join(t.TempDir(), "signataires")
	ecrireEssai(t, signataires, "moi@example.com "+string(pub))
	projet := t.TempDir()
	gitEssai(t, projet, "init", "-q", "-b", "main")
	gitEssai(t, projet, "config", "user.name", "Moi")
	gitEssai(t, projet, "config", "user.email", "moi@example.com")
	signe := func(quoi string) string {
		return gitEssai(t, projet, "-c", "gpg.ssh.allowedSignersFile="+filepath.ToSlash(signataires), "-c", "gpg.ssh.program="+programmeGH("ssh-keygen"),
			"log", "-1", "--format=%G?", quoi)
	}
	commitClaude := func(f string) {
		ecrireEssai(t, filepath.Join(projet, f), f+"\n")
		gitEssai(t, projet, "add", "-A")
		gitEssai(t, projet, "commit", "-qm", f)
	}
	commitAthanor := func(f string) {
		ecrireEssai(t, filepath.Join(projet, f), f+"\n")
		if out, err := gitP(projet, nil, "add", "-A").CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		if out, err := gitP(projet, nil, "commit", "-qm", f).CombinedOutput(); err != nil {
			t.Fatalf("Athanor's commit: %v %s", err, out)
		}
	}

	appliquerSignatureGH(projet)
	commitClaude("a")
	if s := signe("HEAD"); s != "N" {
		t.Fatalf("a project not linked signs: %q", s)
	}
	d := dossierGH(projet)
	_ = os.MkdirAll(d, 0o700)
	if err := ecrireReglagesGH(d, reglagesGH{Depot: "moi/essai", Branche: "main", Auto: true, Connexion: true}); err != nil {
		t.Fatal(err)
	}
	appliquerSignatureGH(projet)
	commun := gitEssai(t, projet, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if b, err := os.ReadFile(filepath.Join(commun, "athanor-signature")); err != nil || len(b) == 0 {
		t.Fatalf("no copy of the key in .git: %v", err)
	}
	commitClaude("b")
	if s := signe("HEAD"); s != "G" {
		t.Fatalf("Claude's commit: %q", s)
	}
	// Athanor signs with its own key and ssh-keygen, whatever the project's settings name
	gitEssai(t, projet, "config", "gpg.ssh.program", "programme-de-claude")
	gitEssai(t, projet, "config", "user.signingkey", filepath.Join(projet, "autre-cle"))
	commitAthanor("c")
	if s := signe("HEAD"); s != "G" {
		t.Fatalf("Athanor's commit: %q", s)
	}
	appliquerSignatureGH(projet) // the next cycle puts Athanor's settings back
	commitClaude("d")
	if s := signe("HEAD"); s != "G" {
		t.Fatalf("Claude's commit after its settings were changed: %q", s)
	}
	// a commit in Athanor's name (pcs_encours.go): never signed
	sha, err := gTravailGH(projet, "commit-tree", "--no-gpg-sign", "HEAD^{tree}", "-p", "HEAD", "-m", "Athanor: work in progress").Output()
	if err != nil {
		t.Fatal(err)
	}
	if s := signe(strings.TrimSpace(string(sha))); s != "N" {
		t.Fatalf("a commit in Athanor's name signed: %q", s)
	}

	// signing off: at once, with no cycle; Athanor's settings and the copy go, the user's own stay
	gitEssai(t, projet, "config", "tag.gpgsign", "true")
	ecrireEssai(t, filepath.Join(d, "projet"), cleProjetGH(projet)+"\n") // as linking writes it
	var b strings.Builder
	if code := nePlusSignerGH(nil, &b); code != 0 || signatureActiveGH() {
		t.Fatalf("off: %d %s", code, b.String())
	}
	commitClaude("e")
	commitAthanor("f")
	if s := signe("HEAD~1"); s != "N" {
		t.Fatalf("Claude's commit with signing off: %q", s)
	}
	if s := signe("HEAD"); s != "N" {
		t.Fatalf("Athanor's commit with signing off: %q", s)
	}
	if _, err := os.Stat(filepath.Join(commun, "athanor-signature")); err == nil {
		t.Fatal("the copy of the key left in .git")
	}
	for _, k := range []string{"athanor.signature", "commit.gpgsign", "gpg.format", "gpg.ssh.program", "user.signingkey"} {
		if gitP(projet, nil, "config", "--local", "--get", k).Run() == nil {
			t.Fatalf("%s left", k)
		}
	}
	if gitEssai(t, projet, "config", "--get", "tag.gpgsign") != "true" {
		t.Fatal("the user's own setting removed")
	}
}
