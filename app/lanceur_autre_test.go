//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The macOS window: the command typed into Terminal after a space (a question of the shell's start takes
// it, not the path's "/"); Terminal opens the .command itself when the control of Terminal is refused.
func TestFenetreTerminalMac(t *testing.T) {
	for _, refuse := range []bool{false, true} {
		bin, k := t.TempDir(), Kit{Racine: t.TempDir()}
		trace := filepath.Join(bin, "trace")
		code := map[bool]string{false: "0", true: "1"}[refuse]
		for nom, sortie := range map[string]string{"osascript": code, "open": "0"} {
			s := "#!/bin/sh\nfor a in " + nom + " \"$@\"; do printf '%s|' \"$a\"; done >> " + citerShell(trace) + "\necho >> " + citerShell(trace) + "\nexit " + sortie + "\n"
			if err := os.WriteFile(filepath.Join(bin, nom), []byte(s), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
		if err := fenetreTerminalMacArgs(k, []string{"/a b/athanor", "--fenetre", "GitHub"}); err != nil {
			t.Fatal(err)
		}
		fichiers, _ := filepath.Glob(filepath.Join(k.Journaux(), "window-*.command"))
		if len(fichiers) != 1 {
			t.Fatalf("command files: %v", fichiers)
		}
		attendu := 1
		if refuse {
			attendu = 2
		}
		for fin := time.Now().Add(5 * time.Second); time.Now().Before(fin); time.Sleep(20 * time.Millisecond) {
			if b, _ := os.ReadFile(trace); strings.Count(string(b), "\n") >= attendu {
				break
			}
		}
		time.Sleep(200 * time.Millisecond) // no open after a control that worked
		b, _ := os.ReadFile(trace)
		lignes := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		if len(lignes) != attendu || !strings.HasSuffix(lignes[0], "| exec /bin/sh "+citerShell(fichiers[0])+"|") {
			t.Fatalf("refused=%v: %q", refuse, lignes)
		}
		if refuse && lignes[1] != "open|-a|Terminal|"+fichiers[0]+"|" {
			t.Fatalf("Terminal not opening the file: %q", lignes[1])
		}
	}
}
