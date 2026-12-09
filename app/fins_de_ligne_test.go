package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestNormaliserFinsDeLigne: a project storing files with CRLF and no rule for them gets the rule and those files
// stored with LF, in a commit of their own, the folder's copies untouched; then a file rewritten with LF (as a
// script of Claude's does) shows only its real change. Never over changes under way, with several computers or
// another branch, never twice.
func TestNormaliserFinsDeLigne(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git missing")
	}
	conf := filepath.Join(t.TempDir(), "gitconfig")
	ecrireEssai(t, conf, "")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	projet := t.TempDir()
	gitEssai(t, projet, "init", "-q", "-b", "main")
	gitEssai(t, projet, "config", "user.name", "A")
	gitEssai(t, projet, "config", "user.email", "a@example.com")
	gitEssai(t, projet, "config", "core.autocrlf", "false") // as the native Windows pilot sets it
	attributs, a := filepath.Join(projet, ".gitattributes"), filepath.Join(projet, "a.cpp")
	ecrireEssai(t, attributs, "*.png binary\n")
	ecrireEssai(t, a, "int a;\r\nint b;\r\n")
	ecrireEssai(t, filepath.Join(projet, "b.txt"), "lf\n")
	ecrireEssai(t, filepath.Join(projet, "run.cmd"), "@echo off\r\n")
	ecrireEssai(t, filepath.Join(projet, "c.h"), "#pragma once\r\n")
	gitEssai(t, projet, "add", "-A")
	gitEssai(t, projet, "commit", "-q", "-m", "M1")
	ecrireEssai(t, filepath.Join(projet, "c.h"), "#pragma once\n") // its line endings only: not a change under way
	rien := func(quoi string, plusieursPC bool) {
		t.Helper()
		if n := normaliserFinsDeLigne(projet, plusieursPC); n != 0 {
			t.Fatalf("%s: %d files stored again", quoi, n)
		}
		if b, _ := os.ReadFile(attributs); string(b) != "*.png binary\n" {
			t.Fatalf("%s: .gitattributes changed: %q", quoi, b)
		}
	}

	ecrireEssai(t, filepath.Join(projet, "b.txt"), "changed\n")
	rien("a change under way", false)
	gitEssai(t, projet, "checkout", "--", "b.txt")
	rien("several computers", true)
	gitEssai(t, projet, "branch", "autre")
	rien("another branch", false)
	gitEssai(t, projet, "branch", "-D", "autre")

	if n := normaliserFinsDeLigne(projet, false); n != 3 {
		t.Fatalf("%d files stored again, want 3 (a.cpp, c.h, run.cmd)", n)
	}
	if s := gitEssai(t, projet, "log", "-1", "--format=%s"); s != "Store text files with LF line endings (.gitattributes)" {
		t.Fatalf("commit: %q", s)
	}
	if eol := gitEssai(t, projet, "ls-files", "--eol", "a.cpp"); !strings.HasPrefix(eol, "i/lf") {
		t.Fatalf("a.cpp still stored with CRLF: %q", eol)
	}
	if b, _ := os.ReadFile(a); string(b) != "int a;\r\nint b;\r\n" {
		t.Fatalf("the folder's copy changed: %q", b)
	}
	if b, _ := os.ReadFile(attributs); !strings.HasPrefix(string(b), reglesFinsDeLigne) || !strings.HasSuffix(string(b), "*.png binary\n") {
		t.Fatalf(".gitattributes: %q", b)
	}
	if s := gitEssai(t, projet, "status", "--porcelain"); s != "" {
		t.Fatalf("not clean after it: %q", s)
	}

	ecrireEssai(t, a, "int a;\nint b;\nint c;\n")
	if s := gitEssai(t, projet, "diff", "--numstat", "--", "a.cpp"); s != "1\t0\ta.cpp" {
		t.Fatalf("a rewrite with LF and one more line: %q", s)
	}
	gitEssai(t, projet, "commit", "-q", "-am", "M2")
	if n := normaliserFinsDeLigne(projet, false); n != 0 {
		t.Fatalf("done again: %d", n)
	}
}
