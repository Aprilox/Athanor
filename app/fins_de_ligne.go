package main

// The line endings of a project's text files. Claude's tools do not all write the same ones (an edit keeps the
// file's, a script or a heredoc writes its own): in a project whose git keeps files with Windows line endings
// and sets no rule, each such rewrite made the whole file look changed, and Claude spent its cycles putting the
// endings back (a cycle in three on a Windows project, 2026-12), amending commits already pushed to do it.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
)

const reglesFinsDeLigne = "# Line endings: LF in the repository and in the folder, whatever tool wrote the file (Athanor)\n" +
	"* text=auto eol=lf\n*.bat text eol=crlf\n*.cmd text eol=crlf\n\n"

// normaliserFinsDeLigne: a project whose git keeps text files with CRLF (or mixed) line endings, with no
// line-ending rule of its own for them, gets the rule at the top of its .gitattributes (its own rules after it
// still win) and those files stored again with LF, in a commit of their own; the folder's copies are left as
// they are. Only when no tracked file has changes under way (else the next cycle tries again), never with
// several computers or several branches (a file stored again would conflict with their changes). How many
// files it stored again.
func normaliserFinsDeLigne(projet string, plusieursPC bool) int {
	attributs := filepath.Join(projet, ".gitattributes")
	avant, errLu := os.ReadFile(attributs)
	if bytes.Contains(avant, []byte(reglesFinsDeLigne[:strings.IndexByte(reglesFinsDeLigne, '\n')])) || plusieursPC ||
		estLien(attributs) || gitP(projet, nil, "rev-parse", "-q", "--verify", "HEAD").Run() != nil {
		return 0
	}
	// shortcut: one branch only (parallel workers' included), a file stored again conflicts in a merge with
	// another branch's change of it; with several, the endings stay as they are (git merge -X renormalize if needed)
	if br, err := gitSortie(projet, "for-each-ref", "--format=%(refname)", "refs/heads"); err != nil || strings.Contains(br, "\n") {
		return 0
	}
	liste, err := gitSortie(projet, "ls-files", "--eol")
	if err != nil {
		return 0
	}
	n := 0
	for _, l := range strings.Split(liste, "\n") {
		info, _, _ := strings.Cut(l, "\t")
		if c := strings.Fields(info); len(c) == 3 && (c[0] == "i/crlf" || c[0] == "i/mixed") && c[2] == "attr/" {
			n++
		}
	}
	if n == 0 {
		return 0
	}
	// changes under way (staged or not, .gitattributes' own included): a file whose only change is its line
	// endings is not one, the rule takes it as it is
	// (--no-ext-diff: gitP's empty diff.external would make git answer "different" without comparing)
	if gitP(projet, nil, "diff", "--no-ext-diff", "--quiet", "--ignore-cr-at-eol", "HEAD", "--").Run() != nil {
		return 0
	}
	if os.WriteFile(attributs, append([]byte(reglesFinsDeLigne), avant...), 0o644) != nil {
		return 0
	}
	env := envIdentiteGH(projet)
	if gitP(projet, env, "add", "--renormalize", "--", ".").Run() != nil || gitP(projet, env, "add", "--", ".gitattributes").Run() != nil ||
		gitP(projet, env, "commit", "-q", "-m", "Store text files with LF line endings (.gitattributes)").Run() != nil {
		_ = gitP(projet, nil, "reset", "-q").Run() // the index was HEAD's before (the diff above): only what was staged here goes
		if errLu == nil {
			_ = os.WriteFile(attributs, avant, 0o644)
		} else {
			_ = os.Remove(attributs)
		}
		return 0
	}
	return n
}
