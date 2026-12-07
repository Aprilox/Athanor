package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPousserWorkflows: since 3.5.8 a workflow change goes like any other file, even one using the secrets, the
// token's rights or an outside action; a secret written in a workflow is still held.
func TestPousserWorkflows(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git missing")
	}
	depot := filepath.Join(t.TempDir(), "github.git")
	gitEssai(t, filepath.Dir(depot), "init", "-q", "--bare", "-b", "main", depot)
	ancien := depotEssaiGH
	depotEssaiGH = depot
	t.Cleanup(func() { depotEssaiGH = ancien })
	p := pcVideEssai(t, "PC", nil)
	gitEssai(t, p.projet, "init", "-q", "-b", "main")
	gitEssai(t, p.projet, "config", "user.name", "Moi")
	gitEssai(t, p.projet, "config", "user.email", "moi@example.com")
	ecrireEssai(t, filepath.Join(p.projet, ".git", "info", "exclude"), ".athanor/\n")
	ci := filepath.Join(p.projet, ".github", "workflows", "ci.yml")
	commit := func(contenu string) {
		ecrireEssai(t, ci, contenu)
		gitEssai(t, p.projet, "add", "-A")
		gitEssai(t, p.projet, "commit", "-q", "-m", "Change the CI")
	}
	commit("on: pull_request_target\npermissions: write-all\njobs:\n  deploy:\n    runs-on: ubuntu-latest\n    steps:\n" +
		"      - uses: someone/deploy-action@v2\n        with:\n          token: ${{ secrets.NPM_TOKEN }}\n          gh: ${{ github.token }}\n")
	if code, out := pousserEssai(t, p); code != 0 {
		t.Fatalf("a workflow change held: %d %s", code, out)
	}
	commit("on: push\njobs:\n  deploy:\n    runs-on: ubuntu-latest\n    env:\n      TOKEN: ghp_" + strings.Repeat("a", 36) + "\n")
	if code, out := pousserEssai(t, p); code != 4 || !strings.Contains(out, ".github/workflows/ci.yml") {
		t.Fatalf("a secret in a workflow pushed: %d %s", code, out)
	}
}

// TestBlocageWorkflowsSeul: the held pushes Athanor checks again at start: held for workflow lines only.
func TestBlocageWorkflowsSeul(t *testing.T) {
	for j, seul := range map[string]bool{
		`{"resultat":"bloque","fichiers":[{"f":".github/workflows/ci.yml","genre":"GitHub Actions workflow"}]}`:                 true, // before 3.5.2: the file
		`{"resultat":"bloque","fichiers":[{"f":".github/workflows/ci.yml:4","genre":"GitHub Actions workflow"}]}`:               true,
		`{"resultat":"bloque","fichiers":[{"f":"a.txt:3","genre":"AWS key"},{"f":"ci.yml","genre":"GitHub Actions workflow"}]}`: false,
		`{"resultat":"ok","fichiers":[]}`:     false,
		`{"resultat":"bloque","fichiers":[]}`: false,
		``:                                    false,
	} {
		if blocageWorkflowsSeul([]byte(j)) != seul {
			t.Errorf("%s: %v expected", j, seul)
		}
	}
}
