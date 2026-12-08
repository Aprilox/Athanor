package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestAnciensNoms: the French names of before 3.6.0 still reach the English commands, nothing past "--" or
// under wsl or gateway is touched, and no French name is a command of its own any more.
func TestAnciensNoms(t *testing.T) {
	for _, c := range []struct{ avant, apres []string }{
		{[]string{"demarrer", "--surveiller", "--detache", "p"}, []string{"start", "--watch", "--detach", "p"}},
		{[]string{"--isole", "--detache", "--ici", "--", "prog", "--oui"}, []string{"isolate", "--detach", "--here", "--", "prog", "--oui"}},
		{[]string{"github", "lier", "p", "creer", "x"}, []string{"github", "link", "p", "create", "x"}},
		{[]string{"github", "atelier", "p", "n", "ecrire"}, []string{"github", "workshop", "p", "n", "write"}},
		{[]string{"github", "cle-deploiement", "p", "ajouter", "k"}, []string{"github", "deploy-key", "p", "add", "k"}},
		{[]string{"github", "pousser", "--remplacer=abc", "--auto"}, []string{"github", "push", "--replace=abc", "--auto"}},
		{[]string{"github", "signer", "--essai"}, []string{"github", "sign", "--try"}},
		{[]string{"depense", "arret", "5"}, []string{"spend", "stop", "5"}},
		{[]string{"depense", "kit", "arret", "off"}, []string{"spend", "kit", "stop", "off"}},
		{[]string{"extensions", "mode-blender", "k", "blender", "arriere-plan"}, []string{"extensions", "blender-mode", "k", "blender", "background"}},
		{[]string{"mise-a-jour", "--oui", "kit", "1"}, []string{"update", "--yes", "kit", "1"}},
		{[]string{"admin-tache", "--dossier", "d"}, []string{"admin-task", "--dir", "d"}},
		{[]string{"wsl", "demarrer", "--oui"}, []string{"wsl", "demarrer", "--oui"}},                          // the other athanor's
		{[]string{"passerelle", "pc-exec", "--garder", "x"}, []string{"gateway", "pc-exec", "--garder", "x"}}, // a program's
		{[]string{"start", "--watch", "--after-cycle"}, []string{"start", "--watch", "--after-cycle"}},        // English as it is
		{[]string{"todo", "add", "titre", "--nom=x"}, []string{"todo", "add", "titre", "--name=x"}},
	} {
		avant := slices.Clone(c.avant)
		if got := traduireAnciens(c.avant); !slices.Equal(got, c.apres) || !slices.Equal(c.avant, avant) {
			t.Errorf("%q → %q, want %q (input left %q)", avant, got, c.apres, c.avant)
		}
	}
	// every English name exists in the code, none of the French ones is registered (the help lists English only)
	var code strings.Builder
	fichiers, _ := filepath.Glob("*.go")
	for _, f := range fichiers {
		if !strings.HasSuffix(f, "_test.go") && f != "anciens_noms.go" {
			b, _ := os.ReadFile(f)
			code.Write(b)
		}
	}
	existe := func(n string) bool { return strings.Contains(code.String(), `"`+n+`"`) }
	for ancien, n := range anciensNoms {
		if !existe(n) {
			t.Errorf("%s → %s: no such command", ancien, n)
		}
		if _, ok := sousCommandes[ancien]; ok {
			t.Errorf("%s still registered", ancien)
		}
	}
	for cmd, l := range anciensSousNoms {
		for ancien, n := range l {
			if !existe(n) {
				t.Errorf("%s %s → %s: not in the code", cmd, ancien, n)
			}
		}
	}
	for ancien, n := range anciennesOptions {
		if !existe(n) && !existe(n+"=") {
			t.Errorf("%s → %s: not in the code", ancien, n)
		}
	}
}
