package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// gitHubEssai: GitHub's API answered here: moi (member of octo-org, which lets Athanor in, and of ferme, which does not) and
// second; the account is the one of the token. Every call but the reads of the account is kept.
func gitHubEssai(t *testing.T) (appels *[]string) {
	t.Helper()
	appels = &[]string{}
	ancien, pause := appelerGH, pauseLierGH
	pauseLierGH = 0
	t.Cleanup(func() { appelerGH, pauseLierGH = ancien, pause })
	appelerGH = func(env []string, args ...string) ([]byte, string, error) {
		qui := ""
		for _, e := range env {
			if v, ok := strings.CutPrefix(e, "GH_TOKEN=temoin_de_test_0123456789_"); ok {
				qui = v
			}
		}
		a := strings.Join(args, " ")
		if a != "user" && a != "meta" {
			*appels = append(*appels, qui+": "+a)
		}
		rep := map[string]string{
			"user": `{"login":"` + qui + `"}`,
			"meta": `{"ssh_keys":["ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"]}`,
		}[a]
		switch {
		case rep != "":
		case a == "user/orgs?per_page=100" && qui == "moi":
			rep = `[{"login":"octo-org"},{"login":"ferme"},{"login":"lecture"}]`
		case a == "user/orgs?per_page=100":
			rep = `[]`
		case strings.HasPrefix(a, "graphql "): // one organisation refuses: null, an error, and gh fails
			return []byte(`{"data":{"o0":{"viewerCanCreateRepositories":true},"o1":null,"o2":{"viewerCanCreateRepositories":false}},"errors":[{"path":["o1"]}]}`), "gh: access restricted", errors.New("exit 1")
		case a == "user/memberships/orgs/octo-org" && qui == "second":
			rep = `{"state":"active"}`
		case strings.HasPrefix(a, "-X POST orgs/octo-org/repos -f name=site "):
			rep = `{"full_name":"octo-org/site"}`
		case strings.HasPrefix(a, "-X POST user/repos -f name="):
			rep = `{"full_name":"` + qui + "/" + strings.Fields(strings.TrimPrefix(a, "-X POST user/repos -f name="))[0] + `"}`
		case strings.HasPrefix(a, "-X POST user/keys "):
			rep = `{"id":` + map[string]string{"moi": "11", "second": "22"}[qui] + `}`
		case strings.HasPrefix(a, "-X DELETE user/keys/"):
			rep = `{}`
		default:
			return nil, "HTTP 404: Not Found", errors.New("exit 1")
		}
		return []byte(rep), "", nil
	}
	return appels
}

// connecterEssai: login signed in, as the window does it.
func connecterEssai(t *testing.T, login string) {
	t.Helper()
	ses := &sessionGH{gh: ghLier{[]string{"GH_TOKEN=temoin_de_test_0123456789_" + login}}, login: login, fiche: "login=" + login + "\n"}
	var b bytes.Buffer
	if err := installerConnexionGH(ses, &b); err != nil {
		t.Fatalf("%s: %v %s", login, err, b.String())
	}
	j, _ := json.Marshal(accesGardeGH{Jeton: "temoin_de_test_0123456789_" + login, Login: login})
	if err := os.WriteFile(fichierAccesGH(login), j, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Several accounts (5.0.0): the second one is added beside the first, a repository is created for an account or for an
// organisation with the account that may, the project keeps that account; the first one gone, the next takes its place.
func TestComptesGitHub(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	sshKeygenUtilisable(t)
	t.Setenv("ATHANOR_GITHUB_DIR", filepath.Join(t.TempDir(), "github"))
	t.Setenv("ATHANOR_GITHUB_SSH", "127.0.0.1:1") // nothing answers
	t.Setenv("ATHANOR_GITHUB_SSH_SECOURS", "")
	appels := gitHubEssai(t)
	connecterEssai(t, "moi")
	connecterEssai(t, "second")
	connecterEssai(t, "moi") // connected again: its place kept, its former key off its account
	logins := func() (l []string) {
		for _, c := range comptesGH() {
			l = append(l, c.Login)
		}
		return l
	}
	if l := logins(); !slices.Equal(l, []string{"moi", "second"}) || lireConnexionGH("second").CleID != "22" || lireConnexionGH("inconnu").Login != "moi" {
		t.Fatalf("accounts: %v", l)
	}
	if !slices.Contains(*appels, "moi: -X DELETE user/keys/11") && lireConnexionGH().CleID != "11" {
		t.Fatalf("connected again: %v", *appels)
	}

	var b bytes.Buffer
	var vus ComptesGH
	if code := comptesGHCommande(nil, &b); code != 0 || json.Unmarshal(b.Bytes(), &vus) != nil || strings.Contains(b.String(), "jeton_de_test") {
		t.Fatalf("accounts: %d %s", code, b.String())
	}
	if len(vus.Comptes) != 2 || !vus.Comptes[0].Lu || !slices.Equal(vus.Comptes[0].Organisations, []OrganisationGH{{"ferme", "refuse"}, {"lecture", "membre"}, {"octo-org", "creer"}}) ||
		!vus.Comptes[1].Lu || len(vus.Comptes[1].Organisations) != 0 {
		t.Fatalf("organisations: %+v", vus)
	}

	creer := func(cible string) (reglagesGH, string, int) {
		t.Helper()
		projet := filepath.Join(t.TempDir(), "projet")
		_ = os.MkdirAll(filepath.Join(projet, ".athanor"), 0o755)
		b.Reset()
		code := lierGH([]string{projet, "create", cible, "0", "", "1"}, &b)
		r, _ := lireReglagesGH(dossierGH(projet))
		return r, b.String(), code
	}
	for _, c := range []struct{ cible, depot, compte string }{
		{"site", "moi/site", "moi"}, {"second/outil", "second/outil", "second"}, {"octo-org/site", "octo-org/site", "second"}} {
		if r, out, code := creer(c.cible); code != 0 || r.Depot != c.depot || r.Compte != c.compte || r.Auto || !r.Atelier {
			t.Errorf("%s: %d %+v\n%s", c.cible, code, r, out)
		} else if cle, _ := fichiersCleGH("", r); cle != dossierConnexionGH(c.compte)+"/cle" {
			t.Errorf("%s pushes with %s", c.cible, cle)
		}
	}
	if r, out, code := creer("ferme/site"); code != 1 || r.Depot != "" || !strings.Contains(out, "may not create a repository there") {
		t.Errorf("an organisation closed to Athanor: %d %+v %s", code, r, out)
	}
	if _, out, code := creer("a/b/c"); code != 2 {
		t.Errorf("invalid: %d %s", code, out)
	}

	b.Reset()
	if code := deconnecterGH([]string{"inconnu"}, &b); code != 1 || len(logins()) != 2 {
		t.Fatalf("an unknown account disconnected: %d %s", code, b.String())
	}
	if code := deconnecterGH([]string{"moi"}, &b); code != 0 || !slices.Equal(logins(), []string{"second"}) || lireConnexionGH().CleID != "22" {
		t.Fatalf("the first one gone: %d %v %s", code, logins(), b.String())
	}
	if code := deconnecterGH(nil, &b); code != 0 || len(logins()) != 0 {
		t.Fatalf("all gone: %d %v", code, logins())
	}
}

func TestDepotACreer(t *testing.T) {
	for _, c := range []struct{ depot, attendu string }{{"", "Mon-Site"}, {"octo-org/", "octo-org/Mon-Site"}, {"x", "x"}, {" octo-org/x ", "octo-org/x"},
		{"a b", ""}, {"/x", ""}, {"octo/..", ""}, {"a/b/c", ""}} {
		if v, err := depotACreer(c.depot, "Mon Site"); v != c.attendu || (err != nil) != (c.attendu == "") {
			t.Errorf("%q: %q %v", c.depot, v, err)
		}
	}
}

// sshKeygenUtilisable: skips when ssh-keygen is missing or cannot make a key here (a container user
// without a passwd entry, for one).
func sshKeygenUtilisable(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath(programmeGH("ssh-keygen")); err != nil {
		t.Skip("no ssh-keygen")
	}
	if out, err := exec.Command(programmeGH("ssh-keygen"), "-q", "-t", "ed25519", "-N", "", "-f", filepath.ToSlash(filepath.Join(t.TempDir(), "k"))).CombinedOutput(); err != nil {
		t.Skipf("ssh-keygen cannot make a key here: %v %s", err, out)
	}
}
