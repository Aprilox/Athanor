package main

import (
	"os/exec"
	"testing"
)

// TestEssaisHorsDuDepot: git, in a test folder under ../logs, finds no repository: never Athanor's own.
func TestEssaisHorsDuDepot(t *testing.T) {
	d := nouveauDossierEssai(t, "test-pilote-*")
	t.Cleanup(func() { _ = supprimerEssaiPilote(d) })
	if out, err := exec.Command("git", "-C", d, "rev-parse", "--show-toplevel").CombinedOutput(); err == nil {
		t.Fatalf("a test folder is inside the repository %s: a pilot under test would write its .git/config", out)
	}
}
