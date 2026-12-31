package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// journalEssai: a cycle's stream-json log where each Bash command of the lead took the given time.
func journalEssai(t *testing.T, d string, cmds map[string]time.Duration, ordre []string) string {
	t.Helper()
	debut := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	var b strings.Builder
	ligne := func(v any) { j, _ := json.Marshal(v); b.Write(j); b.WriteByte('\n') }
	for i, c := range ordre {
		id := "t" + string(rune('a'+i))
		ligne(map[string]any{"type": "assistant", "timestamp": debut.Format(time.RFC3339Nano), "parent_tool_use_id": nil,
			"message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": c}}}}})
		debut = debut.Add(cmds[c])
		ligne(map[string]any{"type": "user", "timestamp": debut.Format(time.RFC3339Nano), "parent_tool_use_id": nil,
			"message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": "ok"}}}})
	}
	// a sub-agent's command is not the lead's
	ligne(map[string]any{"type": "assistant", "timestamp": debut.Format(time.RFC3339Nano), "parent_tool_use_id": "x",
		"message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": "sous", "name": "Bash", "input": map[string]any{"command": "sleep 600"}}}}})
	f := filepath.Join(d, "cycle.jsonl")
	_ = os.WriteFile(f, []byte(b.String()), 0o644)
	return f
}

func TestCommandesLentes(t *testing.T) {
	d := t.TempDir()
	q := "cd \"$PROJECT\"; bash .athanor/check.sh quick n3 > .athanor/.verif/q.log 2>&1"
	durees := map[string]time.Duration{q: 50 * time.Second, "./gradlew build": 3 * time.Minute, "ls": time.Second}
	f := journalEssai(t, d, durees, []string{q, "ls", "./gradlew build", q})
	cmds := commandesDuCycle(f)
	if len(cmds) != 4 {
		t.Fatalf("commands: %v", cmds)
	}
	l := commandesLentes(cmds)
	if len(l) != 2 || l[0].cmd != "./gradlew build" || l[1].cmd != "bash .athanor/check.sh quick n3" || l[1].n != 2 || l[1].total != 100*time.Second {
		t.Fatalf("slow commands: %+v", l)
	}
}

// TestOutilsLents: the slow MCP tools are measured, whatever their server; quick calls, calls made together and the
// sub-agents' do not count, and what was measured reaches the instructions.
func TestOutilsLents(t *testing.T) {
	ligne := func(sec int, genre, bloc, parent string) string {
		return fmt.Sprintf(`{"type":%q,"timestamp":"2026-12-25T10:%02d:%02dZ","parent_tool_use_id":%s,"message":{"content":[%s]}}`+"\n", genre, sec/60, sec%60, parent, bloc)
	}
	appel := func(debut, fin int, id, nom, parent string) string {
		return ligne(debut, "assistant", fmt.Sprintf(`{"type":"tool_use","id":%q,"name":%q,"input":{}}`, id, nom), parent) +
			ligne(fin, "user", fmt.Sprintf(`{"type":"tool_result","tool_use_id":%q,"content":"ok"}`, id), parent)
	}
	j := filepath.Join(t.TempDir(), "cycle.jsonl")
	ensemble := ligne(900, "assistant", `{"type":"tool_use","id":"f","name":"mcp__any__slow","input":{}},{"type":"tool_use","id":"g","name":"mcp__any__quick","input":{}}`, "null") +
		ligne(1100, "user", `{"type":"tool_result","tool_use_id":"f"},{"type":"tool_result","tool_use_id":"g"}`, "null")
	_ = os.WriteFile(j, []byte(appel(0, 100, "a", "mcp__any__render", "null")+appel(100, 300, "b", "mcp__any__render", "null")+
		appel(300, 305, "c", "mcp__other__look", "null")+appel(305, 500, "d", "Bash", "null")+appel(500, 700, "e", "mcp__other__look", `"x"`)+ensemble), 0o644)
	l := outilsLents(j)
	if len(l) != 1 || l[0] != (commandeLente{cmd: "mcp__any__render", n: 2, total: 5 * time.Minute}) {
		t.Fatalf("slow tools: %+v", l)
	}
	if c := consigneFond(nil, l); !strings.Contains(c, "`mcp__any__render` (2 times, about 2 min 30 s each)") {
		t.Fatal(c)
	}
	if a, b := consigneLecture(210), consigneLecture(48); !strings.Contains(a, "about 45k tokens read") || !strings.Contains(b, "about 4k tokens read") || consigneLecture(0) != "" {
		t.Fatal(a, b)
	}
}

// TestLecturesLourdes: big outputs of the lead's commands are told to the next cycle, small ones and the sub-agents' not.
func TestLecturesLourdes(t *testing.T) {
	appel := func(id, cmd, parent string, n int) string {
		return fmt.Sprintf(`{"type":"assistant","parent_tool_use_id":%s,"message":{"content":[{"type":"tool_use","id":%q,"name":"Bash","input":{"command":%q}}]}}`+"\n", parent, id, cmd) +
			fmt.Sprintf(`{"type":"user","parent_tool_use_id":%s,"message":{"content":[{"type":"tool_result","tool_use_id":%q,"content":%q}]}}`+"\n", parent, id, strings.Repeat("é", n))
	}
	j := filepath.Join(t.TempDir(), "c.jsonl")
	_ = os.WriteFile(j, []byte(appel("a", "cat a.go b.go", "null", 60000)+appel("b", "cat c.go", "null", 30000)+appel("c", "ls", "null", 500)+appel("d", "cat big", `"x"`, 90000)), 0o644)
	if s := lecturesLourdes(j); s != "" {
		t.Errorf("90,000 characters: nothing to say, got %s", s)
	}
	_ = os.WriteFile(j, []byte(appel("a", "cat a.go b.go", "null", 60000)+appel("b", "cat c.go", "null", 45000)), 0o644)
	if s := lecturesLourdes(j); !strings.Contains(s, "2 commands printed 105,000 characters") || !strings.Contains(s, "60,000 characters: `cat a.go b.go`") {
		t.Errorf("got %s", s)
	}
}

func TestPointDeDepart(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	projet := t.TempDir()
	etat := filepath.Join(projet, ".athanor")
	_ = os.MkdirAll(filepath.Join(etat, ".verif"), 0o755)
	_ = os.WriteFile(filepath.Join(etat, "PLAN.md"), []byte("- [x] M1 : Skeleton\n- [ ] M2 : Contact form — Files: contact.html\n"), 0o644)
	for _, a := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-q", "-m", "M1: Add the skeleton"}} {
		if a[0] == "add" {
			_ = os.WriteFile(filepath.Join(projet, "index.html"), []byte("x"), 0o644)
		}
		c := exec.Command("git", append([]string{"-C", projet, "-c", "user.name=e", "-c", "user.email=e@example.invalid"}, a...)...)
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", a, err, b)
		}
	}
	// a full check that passed on this very state
	t.Setenv("PROJECT", projet)
	journal := filepath.Join(etat, ".verif", "full.log")
	b, _ := json.Marshal(map[string]any{"tool_input": map[string]any{"command": "bash .athanor/check.sh > .athanor/.verif/full.log 2>&1"}})
	_ = gardeBash(b)
	_ = os.WriteFile(journal, []byte("CHECK: PASSED\n"), 0o644)
	p := pointDeDepart(projet, etat, []commandeLente{{cmd: "./gradlew build", n: 2, total: 6 * time.Minute}}, cadenceCheck{})
	for _, attendu := range []string{"M2 : Contact form — Files: contact.html", "M1: Add the skeleton", "**Not committed:** nothing",
		"passed on exactly this state", "6 min 00 s (2×): `./gradlew build`", "without testing less"} {
		if !strings.Contains(p, attendu) {
			t.Errorf("missing %q in\n%s", attendu, p)
		}
	}
	// a change since: the check is no longer said to hold, and short slow commands are not worth a line
	_ = os.WriteFile(filepath.Join(projet, "index.html"), []byte("y"), 0o644)
	p = pointDeDepart(projet, etat, []commandeLente{{cmd: "./gradlew build", n: 1, total: 2 * time.Minute}}, cadenceCheck{})
	if strings.Contains(p, "exactly this state") || !strings.Contains(p, "the project changed since") || !strings.Contains(p, "index.html") || strings.Contains(p, "cost the most time") {
		t.Errorf("after a change:\n%s", p)
	}
}
