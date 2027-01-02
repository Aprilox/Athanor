package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGardeFond(t *testing.T) {
	garde := func(cmd string, fond bool, agent string) string {
		e := map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": cmd, "run_in_background": fond}}
		if agent != "" {
			e["agent_id"] = agent
		}
		b, _ := json.Marshal(e)
		return gardeBash(b)
	}
	t.Setenv("PROJECT", t.TempDir())
	for _, ouvert := range []bool{true, false} {
		t.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", map[bool]string{true: "0", false: "1"}[ouvert])
		for _, c := range []struct {
			cmd    string
			fond   bool
			agent  string
			refuse bool
		}{
			{"timeout 600 bash tests/scene.sh > s.log 2>&1", true, "", false},
			{"X=1 timeout -k 5 600 bash tests/scene.sh", true, "", false},
			{"bash tests/scene.sh > s.log 2>&1", true, "", true}, // no limit
			{"timeout 600 bash tests/scene.sh", true, "a1", true},
			{"timeout 870 bash -c 'until grep -q \"^CHECK:\" .athanor/.verif/full.log; do sleep 20; done'", false, "", ouvert},
			{"timeout 870 bash -c 'until grep -q \"^CHECK:\" .athanor/.verif/full.log; do sleep 20; done'", true, "", false},
			{"for i in $(seq 1 84); do kill -0 $p || break; sleep 5; done", false, "", ouvert},
			{"for i in $(seq 1 84); do kill -0 $p || break; sleep 5; done", false, "a1", false},
			{"timeout 60 bash -c 'until curl -s localhost:8080; do sleep 1; done'", false, "", false}, // a server that starts
			{"for f in *.sh; do bash $f; done", false, "", false},
			{"cat >> BUGS.md <<'EOF'\nwhile kill -0 $P; do sleep 5; done\nEOF", false, "", false}, // only written
			{"cat > a <<'EOF'\nx\nEOF\nwhile kill -0 $P; do sleep 5; done", false, "", ouvert},
			{"ls", false, "", false},
		} {
			if r := garde(c.cmd, c.fond, c.agent); (r != "") != c.refuse {
				t.Errorf("open %v, background %v, agent %q, %s: %q", ouvert, c.fond, c.agent, c.cmd, r)
			}
		}
	}
}

// a full check known to be long never runs in the foreground; a short one, or a session without background, may
func TestGardeCheckLongEnFond(t *testing.T) {
	d := t.TempDir()
	for _, a := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "x"}} {
		if err := gitP(d, nil, a...).Run(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PROJECT", d)
	f := filepath.Join(d, ".athanor", ".verif", "athanor-full-check.json")
	noter := func(duree int64) {
		b, _ := json.Marshal(passageCheck{Fini: time.Now().Unix() - 9999, Duree: duree})
		ecrireFichier(t, f, string(b), 0o644)
	}
	entree := func(fond bool) []byte {
		return []byte(fmt.Sprintf(`{"tool_input":{"command":"timeout 900 bash .athanor/check.sh > .athanor/.verif/full.log 2>&1","run_in_background":%v}}`, fond))
	}
	t.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", "0")
	noter(300)
	if r := gardeBash(entree(false)); !strings.Contains(r, "about 5 min") || !strings.Contains(r, "timeout 900 ") {
		t.Errorf("a check of 5 min in the foreground: %q", r)
	}
	if r := gardeBash(entree(true)); r != "" {
		t.Errorf("in the background: %q", r)
	}
	noter(1500)
	if r := gardeBash(entree(false)); !strings.Contains(r, "timeout 3000 ") {
		t.Errorf("a check of 25 min: %q", r)
	}
	noter(20)
	if r := gardeBash(entree(false)); r != "" {
		t.Errorf("a short check: %q", r)
	}
	noter(300)
	t.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", "1")
	if r := gardeBash(entree(false)); r != "" {
		t.Errorf("no background in this session: %q", r)
	}
}

// TestSuiviDeJournal: a log is never followed in the foreground; read once, or followed in the background, it may be.
func TestSuiviDeJournal(t *testing.T) {
	t.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", "0")
	for commande, refusee := range map[string]bool{
		`timeout 560 tail -n +1 -F .athanor/.verif/m78-full.log | grep --line-buffered -m1 -a "CHECK:"`: true,
		"timeout 560 tail -n +1 -f a.log 2>/dev/null | grep -m1 fini":                                   true,
		"tail --follow=name a.log":           true,
		"tail -n 32 a.log | cut -f 1":        false,
		"tail -n 5 a.log; grep -f mots b":    false,
		"docker logs base | tail -2; ls -lF": false,
	} {
		if r := gardeFond(commande, map[string]any{"tool_input": map[string]any{"command": commande}}); (r != "") != refusee {
			t.Errorf("%s: %q", commande, r)
		}
	}
	if r := gardeFond("timeout 560 tail -f a.log", map[string]any{"tool_input": map[string]any{"run_in_background": true}}); r != "" {
		t.Errorf("in the background: %q", r)
	}
}

func TestCommandeEnFond(t *testing.T) {
	j := filepath.Join(t.TempDir(), "c.jsonl")
	lancee := `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"b1","task_type":"local_bash"}]}` + "\n"
	for _, c := range []struct {
		texte string
		veut  bool
	}{
		{lancee, true},
		{lancee + `{"type":"system","subtype":"background_tasks_changed","tasks":[]}` + "\n", false},
		{`{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"a1","task_type":"local_agent"}]}` + "\n", false},
		{"", false},
	} {
		ecrireFichier(t, j, c.texte, 0o644)
		if commandeEnFond(j) != c.veut {
			t.Errorf("%s: want %v", c.texte, c.veut)
		}
	}
	// what it took is counted until its end, not until its launch
	ecrireFichier(t, j, `{"type":"assistant","timestamp":"2026-12-25T10:00:00Z","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"timeout 600 bash tests/scene.sh","run_in_background":true}}]}}
{"type":"user","timestamp":"2026-12-25T10:00:01Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"started"}]}}
{"type":"system","subtype":"task_notification","tool_use_id":"t1","status":"completed","written_at":"2026-12-25T10:05:00Z"}
`, 0o644)
	if c := commandesDuCycle(j); len(c) != 1 || c[0].duree != 5*time.Minute {
		t.Errorf("a background command's length: %+v", c)
	}
	// cut with the session: not what a run of it takes
	ecrireFichier(t, j, strings.Replace(lire(t, j), `"completed"`, `"stopped"`, 1), 0o644)
	if c := commandesDuCycle(j); len(c) != 0 {
		t.Errorf("a stopped command counts: %+v", c)
	}
}

func TestFamilleCommande(t *testing.T) {
	for cmd, veut := range map[string]string{
		"cd /x && timeout 890 bash .athanor/check.sh > f.log 2>&1; tail f.log":      ".athanor/check.sh",
		"bash .athanor/check.sh quick scene > q.log":                                ".athanor/check.sh quick",
		"XEMU_A=1 timeout 880 bash tests/test_scene.sh 300 > .athanor/.verif/a.log": "tests/test_scene.sh",
		"timeout 600 lune run tests/run.luau Duel":                                  "tests/run.luau",
		"python3 - <<'EOF'\nopen('tools/a.py')\nEOF":                                "",
		"cat > a.txt <<EOF\npython tools/a.py\nEOF\nbash tests/b.sh":                "tests/b.sh",
		"bash .athanor/tmp/passage.sh":                                              "",
		"python -m tools.perf_client --quick a":                                     "tools.perf_client",
		"./gradlew build --offline":                                                 "gradlew build",
		"ls":                                                                        "",
	} {
		if f := familleCommande(cmd); f != veut {
			t.Errorf("%q: %q, want %q", cmd, f, veut)
		}
	}
}

func TestAccelerer(t *testing.T) {
	d := t.TempDir()
	etat, prive := filepath.Join(d, ".athanor"), t.TempDir()
	p := &pilote{projet: d, etat: etat, prive: prive, language: "fr", fichierLog: filepath.Join(etat, "logs", "x.jsonl")}
	planDe := func() string { b, _ := os.ReadFile(filepath.Join(etat, "PLAN.md")); return string(b) }
	const plan = "# Plan\n- [x] M1 : a\n- [ ] M2 : b\n- [ ] M3 : c\n- [ ] M4 : d\n"
	ecrireFichier(t, filepath.Join(etat, "PLAN.md"), plan, 0o644)
	cycles := func(de, a int, duree int64) {
		for c := de; c <= a; c++ {
			p.noterDurees([]dureeFamille{{Cycle: c, Total: 1000}, {Cycle: c, Famille: "tests/scene.sh", N: 1, Total: duree}, {Cycle: c, Famille: "tools/petit.py", N: 9, Total: 270}})
		}
	}
	cycles(1, 9, 300)
	if p.accelerer(); planDe() != plan {
		t.Fatal("nine cycles: too early to tell")
	}
	cycles(10, 12, 300)
	p.cycle = 13
	p.accelerer()
	if s := planDe(); !strings.Contains(s, "- [x] M1 : a\n- [ ] T1 : Accélérer `tests/scene.sh`, sans tester moins — It took 30 % ") || !strings.Contains(s, "\n- [ ] M2 : b\n") {
		t.Fatalf("plan: %s", s)
	}
	avant := planDe()
	if p.accelerer(); planDe() != avant {
		t.Error("asked twice")
	}
	ecrireFichier(t, filepath.Join(etat, "PLAN.md"), strings.Replace(avant, "- [ ] T1", "- [x] T1", 1), 0o644)
	p.cycle = 14
	p.accelerer()
	cycles(14, 18, 100)
	p.cycle = 19
	p.accelerer()
	b, _ := os.ReadFile(filepath.Join(prive, "acceleration.json"))
	var x map[string]demandeAccel
	if json.Unmarshal(b, &x) != nil || x["tests/scene.sh"] != (demandeAccel{Jalon: "T1", Moyenne: 300, Fait: 13, Apres: 100}) {
		t.Errorf("acceleration.json: %s", b)
	}
	// nothing for a plan about to end
	ecrireFichier(t, filepath.Join(etat, "PLAN.md"), "- [ ] M8 : a\n- [ ] M9 : b\n", 0o644)
	_ = os.Remove(filepath.Join(prive, "acceleration.json"))
	if p.accelerer(); strings.Contains(planDe(), "T1") {
		t.Error("two milestones left: it would not pay back")
	}
}

// the team and the log: a sub-agent in the background works until its report, and the lead's turn that ends
// meanwhile is not the end of the cycle.
func TestJournalFond(t *testing.T) {
	j := NouveauJournal(Projet{Dossier: t.TempDir()})
	j.nouveauCycle()
	pousser := func(l string) { j.pousserCycle(l, "") }
	fins := func() (n int) {
		for _, e := range j.evenements {
			if e.Genre == "fin" {
				n++
			}
		}
		return n
	}
	pousser(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"a1","name":"Agent","input":{"subagent_type":"critic","description":"Review M4","prompt":"x","run_in_background":true}}]}}`)
	pousser(`{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"x","task_type":"local_agent"}]}`)
	pousser(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a1","content":[{"type":"text","text":"Async agent launched successfully. (internal)"}]}]}}`)
	if a := j.agents["a1"]; a == nil || a.Statut != "travaille" || a.Rapport != "" {
		t.Fatalf("launched: %+v", a)
	}
	const fin = `{"type":"result","subtype":"success","result":"waiting"}`
	if pousser(fin); fins() != 0 {
		t.Error("the end of a turn taken for the end of the cycle")
	}
	pousser(`{"type":"system","subtype":"task_notification","tool_use_id":"a1","status":"completed","summary":"Nothing serious."}`)
	if a := j.agents["a1"]; a.Statut != "termine" || a.Rapport != "Nothing serious." {
		t.Errorf("report: %+v", a)
	}
	pousser(`{"type":"system","subtype":"background_tasks_changed","tasks":[]}`)
	if pousser(fin); fins() != 1 {
		t.Error("the end of the cycle is missing")
	}
	if pousser(strings.Replace(fin, "waiting", "all done", 1)); fins() != 1 || j.evenements[len(j.evenements)-1].Detail != "all done" {
		t.Error("two ends at once: the last one alone is kept")
	}
	var vu strings.Builder
	var f finEnAttente
	f.ecrire(&vu, []string{finDirect + "waiting", "  ▶ ls", finDirect + "one"})
	f.ecrire(&vu, []string{finDirect + "two"})
	f.finir(&vu)
	if vu.String() != "  ▶ ls\n"+finDirect+"two\n" {
		t.Errorf("live display: %q", vu.String())
	}
	agents := map[string]string{"a1": "critic"}
	if l := actionsLigne([]byte(`{"type":"system","subtype":"task_notification","tool_use_id":"a1"}`), t.TempDir(), "chef", agents, map[string]string{}); len(l) != 1 || l[0].K != "fin" {
		t.Errorf("sky: %+v", l)
	}
	if l := actionsLigne([]byte(`{"type":"system","subtype":"task_notification","tool_use_id":"b1"}`), t.TempDir(), "chef", agents, map[string]string{}); len(l) != 0 {
		t.Errorf("sky, a command: %+v", l)
	}
}

// several "result" lines in one session (work in the background): turns, tokens and length are the whole session's
func TestFinsCycle(t *testing.T) {
	d := t.TempDir()
	const (
		un     = `{"type":"assistant","timestamp":"2026-12-25T10:00:00Z","message":{"id":"m1","model":"m","content":[],"usage":{"input_tokens":4,"output_tokens":1}}}` + "\n" + `{"type":"result","num_turns":8,"duration_ms":2000,"duration_api_ms":1000,"total_cost_usd":0.12,"usage":{"input_tokens":4,"output_tokens":100},"result":"waiting"}` + "\n"
		reveil = `{"type":"assistant","timestamp":"2026-12-25T10:06:00Z","message":{"id":"m2","model":"m","content":[],"usage":{"input_tokens":6,"output_tokens":1}}}` + "\n"
		deux   = `{"type":"result","num_turns":2,"duration_ms":1000,"duration_api_ms":60000,"total_cost_usd":0.18,"usage":{"input_tokens":6,"output_tokens":20},"result":"done"}` + "\n"
	)
	stats := func(journal string) []string {
		p := &pilote{projet: d, etat: filepath.Join(d, ".athanor"), prive: t.TempDir(), kit: t.TempDir()}
		f := filepath.Join(d, "c.jsonl")
		ecrireFichier(t, f, journal, 0o644)
		p.enregistrerStats(f, "ok", "1", "", connexionClaude{})
		b, _ := os.ReadFile(filepath.Join(p.prive, "stats.tsv"))
		l := strings.Split(strings.TrimSpace(string(b)), "\n")
		return strings.Split(l[len(l)-1], "\t")
	}
	if c := stats(un + reveil + deux); c[4] != "6" || c[5] != "1" || c[6] != "10" || c[7] != "0.18" || c[8] != "10" || c[11] != "120" || c[14] != "0" {
		t.Errorf("two ends: %q", c)
	}
	if c := stats(un); c[6] != "8" || c[7] != "0.12" || c[14] != "0" {
		t.Errorf("one end: %q", c)
	}
	if c := stats(un + reveil); c[7] == "0.12" {
		t.Errorf("closed while it worked again: the first end's cost is not the whole: %q", c)
	}
	j := NouveauJournal(Projet{Dossier: d})
	j.nouveauCycle()
	for _, l := range strings.Split(strings.TrimSpace(un+reveil+deux), "\n") {
		j.pousserCycle(l, "")
	}
	if e := j.evenements[len(j.evenements)-1]; !strings.HasPrefix(e.Titre, "End of cycle: 10 turns, 6 min") {
		t.Errorf("Log: %q", e.Titre)
	}
}

// TestSilencieux: a command that ends between the watchdog's two looks is no silence.
func TestSilencieux(t *testing.T) {
	j := filepath.Join(t.TempDir(), "j.jsonl")
	const fond = `{"type":"system","subtype":"background_tasks_changed","tasks":[`
	ecrireFichier(t, j, fond+`{"task_id":"b1","task_type":"local_bash"}]}`+"\n", 0o644)
	vu := time.Now().Add(-time.Hour)
	_ = os.Chtimes(j, vu, vu)
	if silencieux(j, vu.Unix()) {
		t.Error("its command runs")
	}
	ecrireFichier(t, j, fond+"]}\n", 0o644)
	if silencieux(j, vu.Unix()) {
		t.Error("its command has just ended")
	}
	_ = os.Chtimes(j, vu, vu)
	if !silencieux(j, vu.Unix()) {
		t.Error("nothing since: silent")
	}
}
