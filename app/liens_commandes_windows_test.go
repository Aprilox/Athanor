//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestCommandesClaudeEnCours: an update made while a pilot runs the command athanor still gives its new version to
// the next ones.
func TestCommandesClaudeEnCours(t *testing.T) {
	kit := t.TempDir()
	d := dossierCommandesClaude(kit)
	_ = os.MkdirAll(d, 0o755)
	l := filepath.Join(d, "athanor.exe")
	if err := copierFichierExe(filepath.Join(os.Getenv("SystemRoot"), "System32", "ping.exe"), l); err != nil {
		t.Skip(err)
	}
	c := exec.Command(l, "-n", "60", "127.0.0.1")
	if err := c.Start(); err != nil {
		t.Skip(err)
	}
	fin := func() { _ = c.Process.Kill(); _ = c.Wait() }
	defer fin()
	exe := filepath.Join(kit, "Athanor.exe")
	ecrireFichier(t, exe, "neuf", 0o755)
	meme := func() bool {
		a, e1 := os.Stat(exe)
		b, e2 := os.Stat(l)
		return e1 == nil && e2 == nil && os.SameFile(a, b)
	}
	if err := preparerCommandesClaude(kit); err != nil || !meme() {
		t.Fatalf("the old version is still there: %v", err)
	}
	fin()
	_ = preparerCommandesClaude(kit)
	if v, _ := filepath.Glob(filepath.Join(d, ".vieux-*")); len(v) != 0 || !meme() {
		t.Errorf("left behind: %v", v)
	}
}
