//go:build !windows

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// the fake gh, which also gives its token and says which one each API call used
var faux_gh_acces = strings.Replace(strings.Replace(faux_gh, `  "auth refresh") exit 0 ;;`, `  "auth refresh") exit 0 ;;
  "auth token") echo "gho_jetonGardeDeMoi0123456789"; exit 0 ;;`, 1), `[ "$1" = api ] || exit 2
shift`, `[ "$1" = api ] || exit 2
shift
echo "api-token=${GH_TOKEN:-none}" >> "$TRACE_GH"
case "$GH_TOKEN" in revoque*) echo "HTTP 401: Bad credentials" >&2; exit 1 ;; esac`, 1)

// One connection for everything (3.5.2): connecting keeps its sign-in's token (0600) for the connection's
// account only; a creation then signs in no more; revoked on GitHub, forgotten here and the creation signs
// in again; Forget removes it, Complete the connection keeps one again; Disconnect takes the key off the
// account with it, then removes both.
func TestAccesGardeGH(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	sshKeygenUtilisable(t)
	bin := t.TempDir()
	trace := filepath.Join(t.TempDir(), "trace")
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(faux_gh_acces), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TRACE_GH", trace)
	t.Setenv("ATHANOR_GITHUB_DIR", filepath.Join(t.TempDir(), "github"))
	t.Setenv("ATHANOR_GITHUB_SSH", "127.0.0.1:1")
	t.Setenv("ATHANOR_GITHUB_SSH_SECOURS", "")
	t.Setenv("GH_TOKEN", "jeton-de-l-utilisateur")
	pauseLierGH = 0
	var b bytes.Buffer
	if code := garderAccesGH(nil, &b); code != 1 || !strings.Contains(b.String(), "not connected") {
		t.Fatalf("kept without a connection: %d %s", code, b.String())
	}
	b.Reset()
	if code := connecterGH(nil, &b); code != 0 || !lireConnexionGH().AccesGarde || !strings.Contains(b.String(), "now push, create repositories and read their checks") {
		t.Fatalf("connected, its sign-in kept: %d %s", code, b.String())
	}
	if st, err := os.Stat(fichierAccesGH()); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("the kept access: %v %v", st, err)
	}
	b.Reset()
	connexionGHCommande(nil, &b)
	if !strings.Contains(b.String(), `"acces_garde":true`) || strings.Contains(b.String(), "gho_") {
		t.Fatalf("state: %s", b.String())
	}
	if l, _ := filepath.Glob(filepath.Join(os.Getenv("ATHANOR_GITHUB_DIR"), ".connexion.*")); len(l) != 0 {
		t.Fatalf("the sign-in's folder kept: %v", l)
	}
	// a creation: no sign-in, the kept token (never the user's own GH_TOKEN)
	projet := filepath.Join(t.TempDir(), "site")
	_ = os.MkdirAll(filepath.Join(projet, ".athanor"), 0o755)
	_ = os.Truncate(trace, 0)
	b.Reset()
	if code := lierGH([]string{projet, "creer", "site"}, &b); code != 0 || !strings.Contains(b.String(), "with the sign-in kept by this computer's connection") || !strings.Contains(b.String(), "Private repository created: moi/site") {
		t.Fatalf("create: %d %s", code, b.String())
	}
	tr, _ := os.ReadFile(trace)
	if strings.Contains(string(tr), "auth login") || !strings.Contains(string(tr), "api-token=gho_jetonGardeDeMoi0123456789") || strings.Contains(string(tr), "jeton-de-l-utilisateur") {
		t.Fatalf("gh calls:\n%s", tr)
	}
	if l, _ := filepath.Glob(filepath.Join(os.Getenv("ATHANOR_GITHUB_DIR"), ".acces.*")); len(l) != 0 {
		t.Fatalf("a temporary folder kept: %v", l)
	}
	// another account's token: not used
	a, _ := lireAccesGH()
	a.Login = "autre"
	j, _ := json.Marshal(a)
	ecrireEssai(t, fichierAccesGH(), string(j))
	if lireConnexionGH().AccesGarde || sessionGardeeGH() != nil {
		t.Fatal("another account's access used")
	}
	// revoked on GitHub: forgotten here, the creation signs in again
	a.Login, a.Jeton = "moi", "revoque_0123456789abcdefghij"
	j, _ = json.Marshal(a)
	ecrireEssai(t, fichierAccesGH(), string(j))
	_ = os.Truncate(trace, 0)
	projet2 := filepath.Join(t.TempDir(), "site2")
	_ = os.MkdirAll(filepath.Join(projet2, ".athanor"), 0o755)
	b.Reset()
	if code := lierGH([]string{projet2, "creer", "site2"}, &b); code != 0 || !strings.Contains(b.String(), "Signed in as moi.") {
		t.Fatalf("revoked: %d %s", code, b.String())
	}
	if _, err := os.Stat(fichierAccesGH()); err == nil {
		t.Fatal("a revoked access kept")
	}
	if tr, _ := os.ReadFile(trace); !strings.Contains(string(tr), "auth login") {
		t.Fatal("no sign-in after the revoked access")
	}
	// Forget; Complete the connection (a computer connected before 3.5.2); Disconnect
	b.Reset()
	if code := oublierAccesGH(nil, &b); code != 0 || lireConnexionGH().AccesGarde {
		t.Fatalf("forget: %s", b.String())
	}
	_ = os.Truncate(trace, 0)
	b.Reset()
	if code := garderAccesGH(nil, &b); code != 0 || !lireConnexionGH().AccesGarde || !strings.Contains(b.String(), "Completed: this computer creates repositories and reads their checks as moi") {
		t.Fatalf("complete: %d %s", code, b.String())
	}
	if tr, _ := os.ReadFile(trace); !strings.Contains(string(tr), "--scopes user:email,admin:public_key") {
		t.Fatalf("completed without the right to take the key off:\n%s", tr)
	}
	_ = os.Truncate(trace, 0)
	b.Reset()
	deconnecterGH(nil, &b)
	if tr, _ := os.ReadFile(trace); !strings.Contains(string(tr), "-X DELETE user/keys/888") || !strings.Contains(b.String(), "key was removed from your GitHub account") {
		t.Fatalf("disconnect, the key off the account: %s\n%s", b.String(), tr)
	}
	if _, err := os.Stat(fichierAccesGH()); err == nil || connexionPresenteGH() {
		t.Fatal("the access kept after Disconnect")
	}
}

// TestSignerGH (3.5.9): signing on, with the kept sign-in when GitHub lets it put a signing key, else in a window
// that asks for that right and keeps the new sign-in; Connect again asks it too; off takes the key off the account,
// on again needs no window; Disconnect takes both keys off.
func TestSignerGH(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil || !gitSigneSSH() {
		t.Skip("no git 2.34 or newer")
	}
	sshKeygenUtilisable(t)
	bin := t.TempDir()
	trace := filepath.Join(t.TempDir(), "trace")
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(faux_gh_acces), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TRACE_GH", trace)
	t.Setenv("ATHANOR_GITHUB_DIR", filepath.Join(t.TempDir(), "github"))
	t.Setenv("ATHANOR_GITHUB_SSH", "127.0.0.1:1")
	t.Setenv("ATHANOR_GITHUB_SSH_SECOURS", "")
	t.Setenv("GH_TOKEN", "jeton-de-l-utilisateur")
	pauseLierGH = 0
	var b bytes.Buffer
	if code := signerGH([]string{"--essai"}, &b); code != 1 || !strings.Contains(b.String(), "not connected") {
		t.Fatalf("signing without a connection: %d %s", code, b.String())
	}
	if code := connecterGH(nil, &b); code != 0 {
		t.Fatalf("connect: %s", b.String())
	}
	// the kept sign-in may not put a signing key: the app opens the window, which asks for that right
	t.Setenv("REFUS_SIGNATURE_GH", "1")
	b.Reset()
	if code := signerGH([]string{"--essai"}, &b); code != 3 || !strings.Contains(b.String(), besoinFenetreSignatureGH) || signatureActiveGH() {
		t.Fatalf("refused: %d %s", code, b.String())
	}
	t.Setenv("REFUS_SIGNATURE_GH", "")
	_ = os.Truncate(trace, 0)
	b.Reset()
	if code := signerGH(nil, &b); code != 0 || !lireConnexionGH().Signe || idSignatureGH() != "999" {
		t.Fatalf("the window: %d %s", code, b.String())
	}
	tr, _ := os.ReadFile(trace)
	if !strings.Contains(string(tr), "--scopes user:email,admin:public_key,admin:ssh_signing_key") || !strings.Contains(string(tr), "-X POST user/ssh_signing_keys -f title=Athanor signing (") {
		t.Fatalf("gh calls:\n%s", tr)
	}
	if st, err := os.Stat(fichierSignatureGH()); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("the signing key: %v %v", st, err)
	}
	b.Reset()
	connexionGHCommande(nil, &b)
	if !strings.Contains(b.String(), `"signe":true`) {
		t.Fatalf("state: %s", b.String())
	}
	// Connect again keeps the right to take the signing key off
	_ = os.Truncate(trace, 0)
	if code := connecterGH(nil, &b); code != 0 {
		t.Fatal(b.String())
	}
	if tr, _ := os.ReadFile(trace); !strings.Contains(string(tr), "admin:ssh_signing_key") {
		t.Fatalf("connected again without the signing right:\n%s", tr)
	}
	// off, then on again without a window
	_ = os.Truncate(trace, 0)
	b.Reset()
	if code := nePlusSignerGH(nil, &b); code != 0 || signatureActiveGH() || !strings.Contains(b.String(), "removed from your GitHub account") {
		t.Fatalf("off: %d %s", code, b.String())
	}
	if tr, _ := os.ReadFile(trace); !strings.Contains(string(tr), "-X DELETE user/ssh_signing_keys/999") {
		t.Fatalf("off, the key left on the account:\n%s", tr)
	}
	_ = os.Truncate(trace, 0)
	b.Reset()
	if code := signerGH([]string{"--essai"}, &b); code != 0 || !signatureActiveGH() {
		t.Fatalf("on again: %d %s", code, b.String())
	}
	if tr, _ := os.ReadFile(trace); strings.Contains(string(tr), "auth login") {
		t.Fatalf("on again opened a sign-in:\n%s", tr)
	}
	// Disconnect: both keys off the account
	_ = os.Truncate(trace, 0)
	b.Reset()
	deconnecterGH(nil, &b)
	if tr, _ := os.ReadFile(trace); !strings.Contains(string(tr), "-X DELETE user/keys/888") || !strings.Contains(string(tr), "-X DELETE user/ssh_signing_keys/999") {
		t.Fatalf("disconnect: %s\n%s", b.String(), tr)
	}
	if signatureActiveGH() || lireConnexionGH().Signe {
		t.Fatal("signing left after Disconnect")
	}
}
