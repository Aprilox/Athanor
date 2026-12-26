package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ciEssai: a fake GitHub API (its answers set per test) and a kept access, so no real token is ever read.
func ciEssai(t *testing.T) (d string, reponses map[string]string, vus *[]string) {
	t.Helper()
	t.Setenv("ATHANOR_GITHUB_DIR", filepath.Join(t.TempDir(), "github"))
	if err := os.MkdirAll(dossierConnexionGH(), 0o700); err != nil {
		t.Fatal(err)
	}
	ecrireFichier(t, fichierAccesGH(), `{"jeton":"gho_`+strings.Repeat("a", 30)+`","login":"moi","le":"x"}`, 0o600)
	reponses = map[string]string{}
	vus = &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*vus = append(*vus, r.URL.Path+" "+r.Header.Get("Authorization"))
		if r.URL.Path == "/repos/moi/app/actions/jobs/42/logs" { // GitHub answers with a redirect to the log itself
			http.Redirect(w, r, "/journal/42", http.StatusFound)
			return
		}
		rep, ok := reponses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, rep)
	}))
	t.Cleanup(srv.Close)
	ancien := githubAPI
	githubAPI = srv.URL
	t.Cleanup(func() { githubAPI = ancien })
	d = dossierGH(t.TempDir())
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	return d, reponses, vus
}

// TestVerifierCIGH: running, passed, failed (its jobs, failed steps and log lines), unreadable, no workflow.
func TestVerifierCIGH(t *testing.T) {
	d, rep, vus := ciEssai(t)
	sha := strings.Repeat("ab", 20)
	const runs = "/repos/moi/app/actions/runs"
	if _, ok := verifierCIGH(d); ok {
		t.Fatal("nothing pushed: nothing followed")
	}
	noterPousseCIGH(d, "moi/app", sha, true)
	rep[runs] = `{"workflow_runs":[{"id":7,"name":"CI","status":"in_progress","conclusion":null}]}`
	if c, ok := verifierCIGH(d); !ok || c.Etat != "en_cours" || c.Verifie == "" {
		t.Fatalf("running: %+v", c)
	}
	if !strings.HasSuffix((*vus)[0], " Bearer gho_"+strings.Repeat("a", 30)) {
		t.Fatalf("asked without the kept access: %q", *vus)
	}

	rep[runs] = `{"workflow_runs":[{"id":7,"name":"CI","status":"completed","conclusion":"success"},{"id":8,"name":"CodeQL","status":"completed","conclusion":"cancelled"}]}`
	if c, _ := verifierCIGH(d); c.Etat != "ok" {
		t.Fatalf("passed: %+v", c)
	}
	n := len(*vus)
	if c, _ := verifierCIGH(d); c.Etat != "ok" || len(*vus) != n {
		t.Fatal("a known result is asked again")
	}
	noterPousseCIGH(d, "moi/app", sha, true)
	if c, _ := lireCIGH(d); c.Etat != "ok" {
		t.Fatal("the same commit pushed again forgot its result")
	}

	// a new commit that fails on macOS
	sha2 := strings.Repeat("cd", 20)
	noterPousseCIGH(d, "moi/app", sha2, true)
	rep[runs] = `{"workflow_runs":[{"id":7,"name":"CI","status":"completed","conclusion":"failure","html_url":"https://github.com/moi/app/actions/runs/7"}]}`
	rep["/repos/moi/app/actions/runs/7/jobs"] = `{"jobs":[{"id":41,"name":"Lint","conclusion":"success"},{"id":42,"name":"E2E (macos-latest)","conclusion":"failure","html_url":"https://github.com/moi/app/actions/runs/7/job/42",
		"steps":[{"name":"Run npm ci","conclusion":"success"},{"name":"Playwright (Windows, macOS)","conclusion":"failure"}]}]}`
	var log strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&log, "2026-12-03T17:20:%02d.1234567Z ok %d\n", i%60, i)
	}
	log.WriteString("2026-12-03T17:23:08.5459130Z     Error: expect(locator).toHaveAttribute(expected) failed\n")
	log.WriteString("2026-12-03T17:23:08.5465710Z \x1b[31m    Expected: \"Carnet (Ctrl+2)\"\x1b[39m\n")
	log.WriteString("2026-12-03T17:23:08.5645940Z ##[error]Process completed with exit code 1.\n")
	log.WriteString("2026-12-03T17:23:09.0000000Z Post job cleanup.\n")
	rep["/journal/42"] = log.String()
	c, _ := verifierCIGH(d)
	if c.Etat != "echec" || c.URL != "https://github.com/moi/app/actions/runs/7" || len(c.Echecs) != 1 {
		t.Fatalf("failed: %+v", c)
	}
	e := c.Echecs[0]
	if e.Job != "E2E (macos-latest)" || e.Workflow != "CI" || strings.Join(e.Etapes, ",") != "Playwright (Windows, macOS)" || !strings.HasSuffix(e.URL, "/job/42") {
		t.Fatalf("the failed job: %+v", e)
	}
	if !strings.Contains(e.Lignes, `    Expected: "Carnet (Ctrl+2)"`) || !strings.HasSuffix(e.Lignes, "##[error]Process completed with exit code 1.\nPost job cleanup.") ||
		strings.Contains(e.Lignes, "2026-12-03T") || strings.Contains(e.Lignes, "\x1b") || strings.Count(e.Lignes, "\n") >= maxLignesLogCI {
		t.Fatalf("its log lines:\n%s", e.Lignes)
	}

	// no Actions credit left: GitHub starts no job, nothing in the project is to fix; one job that ran and failed is
	const credit = `{"id":51,"name":"Lint","conclusion":"failure","steps":[]}`
	for i, x := range []struct{ jobs, etat string }{{credit, "refus"}, {credit + `,{"id":42,"name":"E2E","conclusion":"failure","steps":[{"name":"Run","conclusion":"failure"}]}`, "echec"}} {
		noterPousseCIGH(d, "moi/app", strings.Repeat([]string{"a1", "b2"}[i], 20), true)
		rep["/repos/moi/app/actions/runs/7/jobs"] = `{"jobs":[` + x.jobs + `]}`
		if c, _ := verifierCIGH(d); c.Etat != x.etat || x.etat == "refus" && len(c.Echecs) != 0 || x.etat == "echec" && len(c.Echecs) != 1 {
			t.Fatalf("job never started: %+v, want %s", c, x.etat)
		}
	}

	// no access to the repository, then no workflow running on the commit
	sha3 := strings.Repeat("ef", 20)
	noterPousseCIGH(d, "moi/app", sha3, true)
	delete(rep, runs)
	if c, _ := verifierCIGH(d); c.Etat != "acces" {
		t.Fatalf("unreadable: %+v", c)
	}
	rep[runs] = `{"total_count":0,"workflow_runs":[]}`
	if c, _ := verifierCIGH(d); c.Etat != "en_cours" {
		t.Fatalf("just pushed, no run yet: %+v", c)
	}
	c, _ = lireCIGH(d)
	c.Pousse = time.Now().Add(-sansCIApres - time.Minute).Format(time.RFC3339)
	ecrireCIGH(d, c)
	if c, _ := verifierCIGH(d); c.Etat != "aucune" {
		t.Fatalf("no workflow runs on it: %+v", c)
	}

	// a commit without any workflow: nothing to ask, nothing to wait for; a test repository: nothing followed
	n = len(*vus)
	noterPousseCIGH(d, "moi/app", strings.Repeat("12", 20), false)
	if c, _ := verifierCIGH(d); c.Etat != "aucune" || len(*vus) != n {
		t.Fatalf("without workflows: %+v", c)
	}
	depotEssaiGH = t.TempDir()
	t.Cleanup(func() { depotEssaiGH = "" })
	noterPousseCIGH(d, "moi/app", strings.Repeat("34", 20), true)
	if c, _ := lireCIGH(d); c.Sha != strings.Repeat("12", 20) {
		t.Fatal("a push to a test repository is followed")
	}
}

// TestExtraitLogCIGH: without an error mark, the end of the log; a long line block cut at a line's start.
func TestExtraitLogCIGH(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&b, "line %d %s\n", i, strings.Repeat("x", 200))
	}
	s := extraitLogCIGH(b.String())
	if len(s) > maxOctetsLogCI || !strings.HasPrefix(s, "line ") || !strings.Contains(s, "line 299 ") {
		t.Fatalf("%d bytes, starts %q", len(s), s[:20])
	}
}

// TestSuivreCI: a failure goes to Claude once (CI_FAILED.md), a later push that passes takes the file away.
func TestSuivreCI(t *testing.T) {
	_, rep, _ := ciEssai(t)
	projet := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projet, ".athanor"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := &pilote{projet: projet, etat: filepath.Join(projet, ".athanor"), prive: t.TempDir()}
	d := dossierGH(projet)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if p.suivreCI() != "" {
		t.Fatal("nothing pushed")
	}
	noterPousseCIGH(d, "moi/app", strings.Repeat("ab", 20), true)
	if p.suivreCI() != "" {
		t.Fatal("followed while the project is not linked")
	}
	if err := ecrireReglagesGH(d, reglagesGH{Depot: "moi/app", Branche: "main"}); err != nil {
		t.Fatal(err)
	}
	rep["/repos/moi/app/actions/runs"] = `{"workflow_runs":[{"id":7,"name":"CI","status":"completed","conclusion":"failure","html_url":"https://github.com/moi/app/actions/runs/7"}]}`
	rep["/repos/moi/app/actions/runs/7/jobs"] = `{"jobs":[{"id":43,"name":"Tests (windows-latest)","conclusion":"failure","steps":[{"name":"go test","conclusion":"failure"}]}]}`
	f := filepath.Join(p.etat, "CI_FAILED.md")
	if p.suivreCI() != "echec" {
		t.Fatal("not failed")
	}
	b, err := os.ReadFile(f)
	if err != nil || !strings.Contains(string(b), "## CI › Tests (windows-latest)") || !strings.Contains(string(b), "Failed step: go test") ||
		!strings.Contains(string(b), "never rewrite what was pushed") || !strings.Contains(string(b), "could not be read from here") {
		t.Fatalf("CI_FAILED.md:\n%s", b)
	}
	os.Remove(f) // Claude fixed it and deleted the file: not written again for the same commit
	if p.suivreCI() != "echec" || fichierRegulierPilote(f) {
		t.Fatal("written again for the same commit")
	}
	ecrireFichier(t, f, "x", 0o644)
	noterPousseCIGH(d, "moi/app", strings.Repeat("cd", 20), true)
	rep["/repos/moi/app/actions/runs"] = `{"workflow_runs":[{"id":9,"name":"CI","status":"completed","conclusion":"success"}]}`
	if p.suivreCI() != "ok" || fichierRegulierPilote(f) {
		t.Fatal("a push that passes leaves CI_FAILED.md")
	}
	if err := ecrireReglagesGH(d, reglagesGH{Depot: "moi/autre", Branche: "main"}); err != nil {
		t.Fatal(err)
	}
	if p.suivreCI() != "" {
		t.Fatal("linked to another repository since: still followed")
	}
}

// TestAttendreCI: the CI announced with a delivery only when the delivered commit holds workflows and goes to GitHub
// on its own; a request that comes while a delivered project's CI runs ends the wait at once.
func TestAttendreCI(t *testing.T) {
	_, rep, _ := ciEssai(t)
	projet := t.TempDir()
	gitEssai(t, projet, "init", "-q", "-b", "main")
	gitEssai(t, projet, "config", "user.email", "a@b.c")
	gitEssai(t, projet, "config", "user.name", "a")
	ecrireFichier(t, filepath.Join(projet, "a.txt"), "a", 0o644)
	gitEssai(t, projet, "add", "-A")
	gitEssai(t, projet, "commit", "-qm", "first")
	d := dossierGH(projet)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if ciALivraison(projet) {
		t.Fatal("not linked: no CI announced")
	}
	if err := ecrireReglagesGH(d, reglagesGH{Depot: "moi/app", Branche: "main", Auto: false}); err != nil {
		t.Fatal(err)
	}
	ecrireFichier(t, filepath.Join(projet, ".github", "workflows", "ci.yml"), "on: push\n", 0o644)
	gitEssai(t, projet, "add", "-A")
	gitEssai(t, projet, "commit", "-qm", "ci")
	if ciALivraison(projet) {
		t.Fatal("not pushed on its own: no CI announced")
	}
	if err := ecrireReglagesGH(d, reglagesGH{Depot: "moi/app", Branche: "main", Auto: true}); err != nil {
		t.Fatal(err)
	}
	if !ciALivraison(projet) {
		t.Fatal("workflows, pushed on its own: its CI announced")
	}
	gitEssai(t, projet, "rm", "-rq", ".github")
	gitEssai(t, projet, "commit", "-qm", "no ci")
	if ciALivraison(projet) {
		t.Fatal("no workflow left: no CI announced")
	}

	p := &pilote{projet: projet, etat: filepath.Join(projet, ".athanor"), prive: t.TempDir()}
	noterPousseCIGH(d, "moi/app", strings.Repeat("ab", 20), true)
	rep["/repos/moi/app/actions/runs"] = `{"workflow_runs":[{"id":7,"name":"CI","status":"in_progress"}]}`
	ecrireFichier(t, filepath.Join(p.etat, "queue", "suite.md"), "more", 0o644)
	if e := p.attendreCI(); e != "en_cours" {
		t.Fatalf("a request came while the CI runs: %q", e)
	}
}

// TestRouvrirSurCI: the delivered project reopened by its CI, said in FINAL_REPORT.md (read by the phone's
// notification) and in the Delivery tab's why.
func TestRouvrirSurCI(t *testing.T) {
	projet := t.TempDir()
	p := &pilote{projet: projet, etat: filepath.Join(projet, ".athanor"), prive: t.TempDir()}
	ecrireFichier(t, filepath.Join(p.etat, "FINAL_REPORT.md"), "# Report\n\nSTATUS: DONE\n", 0o644)
	p.rouvrirSurCI()
	if b, _ := os.ReadFile(filepath.Join(p.etat, "FINAL_REPORT.md")); !strings.Contains(string(b), ciRouverte) || p.estTermine() {
		t.Fatalf("FINAL_REPORT.md:\n%s", b)
	}
	var r Reouverture
	if b, err := os.ReadFile(fichierReouverture(projet)); err != nil || json.Unmarshal(b, &r) != nil || !r.CI || r.Le == "" {
		t.Fatalf("the why: %+v %v", r, err)
	}
}
