package main

import (
	"path/filepath"
	"slices"
	"testing"
)

// TestLigneWorkflowSensible: the lines a workflow change is held for, and the everyday ones it goes with.
func TestLigneWorkflowSensible(t *testing.T) {
	for l, sensible := range map[string]bool{
		"      NPM_TOKEN: ${{ secrets.NPM_TOKEN }}":         true,
		"      x: ${{ toJSON(secrets) }}":                   true,
		"    secrets: inherit":                              true,
		"      token: ${{ github.token }}":                  true,
		"      GH: $GITHUB_TOKEN":                           true,
		"  pull_request_target:":                            true,
		"  workflow_run:":                                   true,
		"permissions:":                                      true,
		"  contents: write":                                 true,
		"permissions: write-all":                            true,
		"  id-token: read":                                  true,
		"      - uses: someone/deploy-action@v2":            true,
		"        uses: 'docker://alpine:3'":                 true,
		"      - uses: actions/checkout@v4":                 false,
		"      - uses: github/codeql-action/init@v3":        false,
		"      - uses: ./.github/actions/build":             false,
		"      - run: npm test":                             false,
		"        node-version: 22":                          false,
		"    runs-on: [ubuntu-latest, macos-latest]":        false,
		"  contents: read":                                  false,
		"    name: Secrets (gitleaks)":                      false,
		"      - run: echo 'write the report' > report.txt": false,
	} {
		if ligneWorkflowSensible(l) != sensible {
			t.Errorf("%q: sensitive should be %v", l, sensible)
		}
	}
}

// TestWorkflowsSensiblesGH: a workflow change goes on its own unless a line it adds touches the secrets, the
// token's rights or an outside action; then only those lines are held, with their line numbers.
func TestWorkflowsSensiblesGH(t *testing.T) {
	d := t.TempDir()
	gitEssai(t, d, "init", "-q", "-b", "main")
	gitEssai(t, d, "config", "user.email", "a@b.c")
	gitEssai(t, d, "config", "user.name", "a")
	ci := filepath.Join(d, ".github", "workflows", "ci.yml")
	ecrireEssai(t, ci, "on: push\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n")
	gitEssai(t, d, "add", "-A")
	gitEssai(t, d, "commit", "-qm", "first")
	gitEssai(t, d, "update-ref", "refs/athanor/pousse/main", "HEAD") // what GitHub has
	miroir := filepath.Join(d, ".git")
	const genre = "\tGitHub Actions workflow"
	trouves := []string{"a.txt:3\tAWS key", ".github/workflows/ci.yml" + genre}

	// an everyday change: another system, a test step, GitHub's own action
	ecrireEssai(t, ci, "on: push\njobs:\n  test:\n    runs-on: ${{ matrix.os }}\n    strategy:\n      matrix:\n        os: [ubuntu-latest, macos-latest]\n    steps:\n      - uses: actions/checkout@v4\n      - uses: actions/setup-node@v4\n      - run: npm test\n")
	gitEssai(t, d, "commit", "-qam", "test on macOS")
	if got := workflowsSensiblesGH(miroir, gitEssai(t, d, "rev-parse", "HEAD"), trouves); !slices.Equal(got, []string{"a.txt:3\tAWS key"}) {
		t.Fatalf("an everyday change is held: %q", got)
	}

	// a secret and an outside action added: those two lines held, the rest goes
	ecrireEssai(t, ci, "on: push\njobs:\n  test:\n    runs-on: ${{ matrix.os }}\n    strategy:\n      matrix:\n        os: [ubuntu-latest, macos-latest]\n    steps:\n      - uses: actions/checkout@v4\n      - uses: actions/setup-node@v4\n      - run: npm test\n      - uses: someone/publish@v1\n        env:\n          NPM_TOKEN: ${{ secrets.NPM_TOKEN }}\n")
	gitEssai(t, d, "commit", "-qam", "publish")
	got := workflowsSensiblesGH(miroir, gitEssai(t, d, "rev-parse", "HEAD"), trouves)
	if want := []string{"a.txt:3\tAWS key", ".github/workflows/ci.yml:12" + genre, ".github/workflows/ci.yml:14" + genre}; !slices.Equal(got, want) {
		t.Fatalf("held: %q, want %q", got, want)
	}

	// no workflow finding: nothing read; a git error: everything kept as the scanner said
	if got := workflowsSensiblesGH(miroir, "HEAD", []string{"a\tx"}); !slices.Equal(got, []string{"a\tx"}) {
		t.Fatal(got)
	}
	if got := workflowsSensiblesGH(filepath.Join(d, "absent"), "HEAD", trouves); !slices.Equal(got, trouves) {
		t.Fatalf("a git error lets the workflows through: %q", got)
	}
}
