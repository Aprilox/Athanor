package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLireTourChat(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x.jsonl")
	_ = os.WriteFile(f, []byte(`{"type":"system","subtype":"init","session_id":"s-1","model":"sonnet"}
{"type":"assistant","message":{"content":[{"type":"text","text":"Je regarde."},{"type":"tool_use","id":"a","name":"Read","input":{"file_path":"/p/src/x.luau"}}]},"session_id":"s-1"}
{"type":"assistant","parent_tool_use_id":"z","message":{"content":[{"type":"text","text":"sous-agent"}]}}
{"type":"result","is_error":false,"result":"Réponse.\n<note>Fais X.</note>","total_cost_usd":0.01,"session_id":"s-1"}
`), 0o644)
	textes, outils, final, session, cout, erreur := lireTour(f)
	if len(textes) != 1 || len(outils) != 1 || !strings.HasPrefix(outils[0], "Reads ") || session != "s-1" || cout != 0.01 || erreur != "" || !strings.Contains(final, "<note>") {
		t.Fatalf("%q %q %q %q %v %q", textes, outils, final, session, cout, erreur)
	}
	if m := reNote.FindStringSubmatch(final); m == nil || m[2] != "Fais X." {
		t.Fatalf("note: %v", m)
	}
}

// One chat turn: read-only or editing tools, the model and the session given to Claude Code, the Go settings
// (the Go file guard as its hook), the stream into ID.jsonl, an edit committed.
func TestSessionChat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake claude is a shell script")
	}
	d, _ := filepath.EvalSymlinks(t.TempDir())
	kit, projet := filepath.Join(d, "kit"), filepath.Join(d, "projet")
	_ = os.MkdirAll(filepath.Join(kit, "logs", "chat"), 0o755)
	_ = os.MkdirAll(projet, 0o755)
	faux := filepath.Join(d, "claude")
	_ = os.WriteFile(faux, []byte("#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > "+filepath.Join(d, "args")+"\necho '{\"type\":\"result\"}'\necho changed > x.txt\n"), 0o755)
	t.Setenv("CLAUDE_BIN", faux)
	for _, f := range []string{"msg", "prompt", "subject"} {
		_ = os.WriteFile(filepath.Join(kit, "logs", "chat", "c1."+f), []byte("x-"+f), 0o644)
	}
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	if code := sessionChat(kit, projet, "c1", "question", "sonnet", ""); code != 0 {
		t.Fatalf("code %d", code)
	}
	a, _ := os.ReadFile(filepath.Join(d, "args"))
	if s := string(a); !strings.Contains(s, "--disallowedTools\nBash\nEdit\nWrite") || strings.Contains(s, "acceptEdits") || !strings.Contains(s, "--model\nsonnet") || !strings.Contains(s, "-p\nx-msg") {
		t.Fatalf("question mode: %s", s)
	}
	if s := string(a); !strings.Contains(s, "x-prompt\n\n## Ponytail: lean work") || strings.Contains(s, "smallest complete change") {
		t.Fatalf("question mode: Ponytail's lean work: %s", s)
	}
	if b, _ := os.ReadFile(filepath.Join(kit, "logs", "chat", "c1.jsonl")); !strings.Contains(string(b), "result") {
		t.Fatalf("stream: %s", b)
	}
	if s, _ := os.ReadFile(filepath.Join(kit, "logs", "chat", "c1.settings.json")); !strings.Contains(string(s), " hook files ") {
		t.Errorf("settings: %s", s)
	}
	if s := string(a); !strings.Contains(s, "\nWebFetch\nWebSearch\nTask\n") || strings.Contains(s, "## Internet") {
		t.Fatalf("no Internet: %s", s)
	}
	// Internet switched on for a message: the web allowed, and only when the message needs it
	_ = os.WriteFile(filepath.Join(kit, "logs", "chat", "c1.internet"), []byte("1"), 0o644)
	if code := sessionChat(kit, projet, "c1", "question", "", ""); code != 0 {
		t.Fatalf("code %d", code)
	}
	a, _ = os.ReadFile(filepath.Join(d, "args"))
	if s := string(a); !strings.Contains(s, "--allowedTools\nRead\nGlob\nGrep\nWebSearch\nWebFetch\n--disallowedTools") || !strings.Contains(s, "## Internet (switched on by the user for this message)") || !strings.Contains(s, "NotebookEdit\nTask\n") {
		t.Fatalf("Internet: %s", s)
	}
	if st, _ := os.ReadFile(filepath.Join(kit, "logs", "chat", "c1.settings.json")); strings.Contains(string(st), "WebFetch") {
		t.Fatalf("Internet: the settings still deny the web: %s", st)
	}
	_ = os.Remove(filepath.Join(kit, "logs", "chat", "c1.internet"))
	// editing: the change is committed with the subject
	g := func(args ...string) { c := exec.Command("git", args...); c.Dir = projet; _ = c.Run() }
	g("init", "-q")
	g("-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@t")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@t")
	if code := sessionChat(kit, projet, "c1", "modif", "", "abc"); code != 0 {
		t.Fatalf("code %d", code)
	}
	a, _ = os.ReadFile(filepath.Join(d, "args"))
	if s := string(a); !strings.Contains(s, "acceptEdits") || !strings.Contains(s, "--resume\nabc") {
		t.Fatalf("modif mode: %s", s)
	}
	if s := string(a); !strings.Contains(s, "## Ponytail: the smallest complete change") {
		t.Fatalf("modif mode: Ponytail's rules: %s", s)
	}
	if h, _ := os.ReadFile(filepath.Join(kit, "logs", "chat", "c1.commit")); len(strings.TrimSpace(string(h))) < 7 {
		t.Fatalf("no commit")
	}
}

// M227b: the sober writing instruction is written once and closes every conversation's prompt (project chat and
// the Studio's "Discuss" through consigneChat, the home chat through consigneAccueil, both modes).
func TestConsigneSobre(t *testing.T) {
	for nom, c := range map[string][2]string{
		"projet question": {consigneChat, consigneQuestion}, "projet modif": {consigneChat, consigneModif},
		"accueil lecture": {consigneAccueil, consigneLectureAccueil}, "accueil ecriture": {consigneAccueil, consigneEcritureAccueil},
	} {
		p := promptChat(c[0], c[1])
		if strings.Count(p, "no emojis") != 1 || !strings.HasSuffix(p, consigneSobre) || strings.Contains(p, "%s") || !strings.Contains(p, c[1]) {
			t.Fatalf("%s: %q", nom, p[max(0, len(p)-400):])
		}
	}
	n := 0
	fichiers, _ := filepath.Glob("*.go")
	for _, f := range fichiers {
		if b, _ := os.ReadFile(f); !strings.HasSuffix(f, "_test.go") {
			n += strings.Count(string(b), "no emojis, no pictograms")
			if strings.Contains(string(b), `".prompt":`) && !strings.Contains(string(b), "promptChat(gabarit, consigne)") {
				t.Fatalf("%s writes a chat prompt without promptChat", f)
			}
		}
	}
	if n != 1 {
		t.Fatalf("the instruction is written %d times, once expected", n)
	}
}

// A note not sent yet: Claude is told so with the user's next message, and its note that takes it up (<note replaces>)
// marks the earlier one replaced, never one already sent.
func TestNotesChatEnAttente(t *testing.T) {
	ms := []MessageChat{
		{Role: "vous", Texte: "Ajoute un pied de page."},
		{Role: "claude", Texte: "Voici.\n<note>Ajouter un pied de page.</note>", Note: true},
		{Role: "vous", Texte: "Et un menu."},
		{Role: "claude", Texte: "<note>Ajouter un menu.</note>"},
	}
	e := etatNotesChat(ms)
	if !strings.Contains(e, "Not sent yet (the user has not clicked Send): “Ajouter un menu.”") || !strings.Contains(e, "Already sent to the pilot: “Ajouter un pied de page.”") {
		t.Fatalf("%q", e)
	}
	m := MessageChat{Role: "claude", Texte: "<note replaces>Ajouter un menu, avec une recherche.</note>"}
	if n := reNote.FindStringSubmatch(m.Texte); n == nil || !strings.Contains(n[1], "replaces") || n[2] != "Ajouter un menu, avec une recherche." {
		t.Fatalf("%q", n)
	}
	remplacerNoteChat(ms)
	if !ms[3].Remplacee || ms[1].Remplacee {
		t.Fatalf("%+v", ms)
	}
	ms = append(ms, m)
	if e := etatNotesChat(ms); strings.Contains(e, "Ajouter un menu.”") || !strings.Contains(e, "avec une recherche") {
		t.Fatalf("the replaced note is still given: %q", e)
	}
	ms[4].Note = true
	remplacerNoteChat(ms) // the latest note already sent: nothing replaced
	if ms[4].Remplacee || etatNotesChat(nil) != "" {
		t.Fatalf("%+v", ms[4])
	}
}

// Claude's safeguards stopping an answer: a plain message, and the other model offered to send it again (Opus after
// Sonnet or the account's default, Sonnet after Opus).
func TestChatGardeFous(t *testing.T) {
	d := t.TempDir()
	k, p := Kit{Racine: d}, Projet{Dossier: filepath.Join(d, "p")}
	s := &Serveur{}
	for _, c := range []struct{ modele, erreur, autre string }{
		{"sonnet", "API Error: Sonnet 5.5's safeguards flagged this session (https://www.anthropic.com/legal/aup).", "opus"},
		{"", "API Error: Sonnet 5.5's safeguards flagged this session.", "opus"},
		{"opus", "API Error: Opus 5.5's safeguards flagged this session.", "sonnet"},
		{"sonnet", "No conversation found with session ID: 0a1b2c3d", "nouvelle"},
		{"sonnet", "API Error: Overloaded", ""},
	} {
		j := filepath.Join(d, "tour.jsonl")
		b, _ := json.Marshal(map[string]any{"type": "result", "is_error": true, "result": c.erreur})
		_ = os.WriteFile(j, b, 0o644)
		s.finChat(k, p, &chatEnCours{journal: j, mode: "question", modele: c.modele}, "", "")
		ms := lireConversation(k, p).Messages
		m := ms[len(ms)-1]
		if m.Role != "erreur" || m.Reessayer != c.autre || (c.autre == "opus" || c.autre == "sonnet") != strings.HasPrefix(m.Texte, "Claude's safeguards stopped this answer.") ||
			(c.autre == "nouvelle") != strings.HasPrefix(m.Texte, "Claude no longer has this conversation") {
			t.Fatalf("%s: %+v", c.erreur, m)
		}
	}
}
