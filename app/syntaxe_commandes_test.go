package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

// sortiesCommande: what a command says on each output, and its exit code.
func sortiesCommande(t *testing.T, args ...string) (sortie, erreur string, code int, connue bool) {
	t.Helper()
	ro, wo, _ := os.Pipe()
	re, we, _ := os.Pipe()
	avantO, avantE := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = wo, we
	code, connue = lancerSousCommande(args)
	os.Stdout, os.Stderr = avantO, avantE
	wo.Close()
	we.Close()
	bo, _ := io.ReadAll(ro)
	be, _ := io.ReadAll(re)
	return string(bo), string(be), code, connue
}

// TestSyntaxeCommandes: a command typed wrong says so, with its usage, and does nothing (exit code 2); a word that
// names no command is said too, instead of starting the application. Each case fails before the command acts.
func TestSyntaxeCommandes(t *testing.T) {
	if _, _, _, connue := sortiesCommande(t, "--kit=x"); connue {
		t.Error("--kit=…: the application's option, not a command")
	}
	_, e, code, connue := sortiesCommande(t, "stpo")
	if !connue || code != 2 || !strings.Contains(e, `unknown command "stpo"`) || !strings.Contains(e, "athanor help") {
		t.Errorf("stpo: %v %d %q", connue, code, e)
	}
	o, _, code, _ := sortiesCommande(t, "help", "arreter") // the French name gives the English help
	if code != 0 || !strings.HasPrefix(o, "stop [--after-cycle] [PROJECT]: ") {
		t.Errorf("help arreter: %d %q", code, o)
	}
	if _, e, code, _ := sortiesCommande(t, "help", "zzz"); code != 2 || !strings.Contains(e, `unknown command "zzz"`) {
		t.Errorf("help zzz: %d %q", code, e)
	}
	cas := [][]string{
		{"version", "x"}, {"help", "a", "b"}, {"stop", "--zzz"}, {"stop", "a", "b"}, {"follow", "--x"},
		{"start", "--zzz"}, {"start", "a", "b"}, {"spend", "--x"}, {"build", "--x"}, {"rebuild", "--x"},
		{"self-test", "--x"}, {"configure", "--x"}, {"install", "--x"}, {"instances", "x"}, {"emergency-stop", "x"},
		{"shortcut", "--x"}, {"health", "a", "b", "c"}, {"module", "servers", "--x"}, {"module", "pair", "x"},
		{"claude-token", "--x"}, {"test-sandbox", "--x"},
		// Windows only
		{"allow-admin", "--x"}, {"install-wsl", "--x"}, {"install-native", "--x"}, {"unreal-network", "--x"},
		{"unreal-relay", "--relay-port", "abc"},
	}
	for _, c := range cas {
		if _, ok := sousCommandes[c[0]]; !ok {
			continue
		}
		o, e, code, _ := sortiesCommande(t, c...)
		if code != 2 || o != "" || !strings.Contains(e, "Usage: athanor "+c[0]) {
			t.Errorf("%v: exit %d, output %q, error %q", c, code, o, e)
		}
	}
	for _, c := range [][]string{{"github", "zzz"}, {"github", "scan"}, {"github", "unlink"}, {"github", "set-identity"}} {
		_, e, code, _ := sortiesCommande(t, c...)
		if code != 2 || e == "" {
			t.Errorf("%v: exit %d, nothing said: %q", c, code, e)
		}
	}
	// a folder gone: its GitHub settings stay named after it, unlink says there is no link
	if o, _, code, _ := sortiesCommande(t, "github", "unlink", "/nulle/part"); code != 0 || !strings.Contains(o, "Not linked") {
		t.Errorf("github unlink /nulle/part: %d %q", code, o)
	}
}
