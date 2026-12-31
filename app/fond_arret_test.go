package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	fondCritic   = `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"a1","task_type":"local_agent","subagent_type":"critic","description":"review of M2"}]}` + "\n"
	fondCommande = `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"b1","task_type":"local_bash","description":"full check"}]}` + "\n"
	fondVide     = `{"type":"system","subtype":"background_tasks_changed","tasks":[]}` + "\n"
	// launched in the background: the call has its answer at once
	fondLance = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Agent","input":{"run_in_background":true}}]}}` + "\n" +
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"Async agent launched successfully"}]}}` + "\n"
)

// A session is not between two steps while a sub-agent or a command runs in the background; the pilot waits for it,
// up to a limit, and keeps the lead from starting anything else meanwhile.
func TestAttendFond(t *testing.T) {
	d := t.TempDir()
	etat, j := filepath.Join(d, ".athanor"), filepath.Join(d, "c.jsonl")
	p := &pilote{projet: d, etat: etat, prive: t.TempDir(), secondsPerMinute: 60}
	for nom, tache := range map[string]string{"sub-agent": fondCritic, "command": fondCommande} {
		_ = os.Remove(fichierFinCycle(etat))
		ecrireFichier(t, j, fondLance+tache, 0o644)
		if relaisSur(j) || !p.attendFond(j, 1000, 1000, false) || !p.attendFond(j, 1000, 1000+attenteFondMin*60-1, false) {
			t.Errorf("%s: stopped while it runs", nom)
		}
		if p.attendFond(j, 1000, 1000+attenteFondMin*60, false) {
			t.Errorf("%s: waited for past the limit", nom)
		}
		ecrireFichier(t, j, fondLance+tache+fondVide, 0o644)
		if !relaisSur(j) || p.attendFond(j, 1000, 1001, false) {
			t.Errorf("%s: over, and still waited for", nom)
		}
	}

	garde := func(agent, chemin string) string {
		e := map[string]any{"tool_name": "Edit", "cwd": d, "tool_input": map[string]any{"file_path": filepath.Join(d, chemin)}}
		if agent != "" {
			e["agent_id"] = agent
		}
		b, _ := json.Marshal(e)
		return gardeFichiers([]string{d}, b)
	}
	t.Setenv("PROJECT", d)
	if garde("", "app.go") != "" {
		t.Error("refused outside the pilot's session (the chat)")
	}
	t.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", "0")
	if r := garde("", "app.go"); !strings.Contains(r, "about to end") {
		t.Errorf("the lead starts something else: %q", r)
	}
	if r := garde("", ".athanor/HANDOFF.md") + garde("a1", "app.go"); r != "" {
		t.Errorf("its notes and the sub-agent at work must go through: %q", r)
	}
	if r := gardeFond("timeout 900 npm test", map[string]any{"tool_input": map[string]any{"run_in_background": true}}); !strings.Contains(r, "about to end") {
		t.Errorf("a new command in the background: %q", r)
	}
	_ = os.Remove(fichierFinCycle(etat))
	if r := garde("", "app.go"); r != "" {
		t.Errorf("no session ending: %q", r)
	}
}

// The next session is told what was cut, and gets the report that came while the pilot waited.
func TestTransmettreFond(t *testing.T) {
	d := t.TempDir()
	j := filepath.Join(d, "c.jsonl")
	p := &pilote{projet: d, etat: filepath.Join(d, ".athanor"), prive: t.TempDir(), secondsPerMinute: 60}
	lire := func(f string) string { b, _ := os.ReadFile(filepath.Join(p.prive, f)); return string(b) }
	debut := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	rapport := func(min int) string {
		return fmt.Sprintf(`{"type":"system","subtype":"task_notification","task_id":"a1","status":"completed","summary":"The cart loses its items.","output_file":"C:\\tmp\\a1.output","written_at":%q}`+"\n", debut.Add(time.Duration(min)*time.Minute).Format(time.RFC3339Nano))
	}
	ecrireFichier(t, j, fondCritic+rapport(-5)+fondVide, 0o644)
	if p.transmettreFond(j, debut.Unix()); lire("fond.md") != "" {
		t.Errorf("a report Claude had long before: %q", lire("fond.md"))
	}
	ecrireFichier(t, j, fondCritic+rapport(3)+fondVide, 0o644)
	if p.transmettreFond(j, debut.Unix()); !strings.Contains(lire("fond.md"), "critic (review of M2), completed: The cart loses its items.") || strings.Contains(lire("fond.md"), "Stopped before") {
		t.Errorf("the last report: %q", lire("fond.md"))
	}
	// a relay: in its notes, after what they already say
	ecrireFichier(t, j, fondCritic+fondCommande, 0o644)
	ecrireFichier(t, filepath.Join(p.prive, "relais.md"), "## Relay\n\n", 0o644)
	ecrireFichier(t, filepath.Join(p.prive, "cycle_relais"), "", 0o644)
	if p.transmettreFond(j, 0); !strings.HasPrefix(lire("relais.md"), "## Relay\n\n### Background work") || !strings.Contains(lire("relais.md"), "- command (full check)") || strings.Contains(lire("relais.md"), "critic (") {
		t.Errorf("what was cut: %q", lire("relais.md"))
	}
}

// The number of milestones a cycle announces follows the context the project's last ones took.
func TestTailleChaine(t *testing.T) {
	f := filepath.Join(t.TempDir(), "stats.tsv")
	ecrire := func(n int, ctxK int, options string) {
		s := "horodatage\tcycle\n"
		for i := range n {
			s += fmt.Sprintf("x\t%d\topus\tok\t5\t5\t9\t1\t1\t1\t1\t1\t%d\tabc\t0\t%s\n", i+1, ctxK*1000, options)
		}
		ecrireFichier(t, f, s, 0o644)
	}
	for _, c := range []struct {
		n, ctx  int
		options string
		seuil   int
		veut    int
	}{
		{20, 128, "fast", 200, 1},         // one milestone goes past 60 % of the threshold: one at a time
		{20, 50, "fast", 200, 4},          // small ones
		{20, 70, "fast", 200, 3},          // 40k each: the third starts at 110k
		{20, 110, "fast,chain:4", 200, 4}, // 20k each
		{20, 128, "fast,chain:1", 200, 1},
		{20, 190, "fast", 300, 1}, // 160k each: two would fill the session
		{4, 128, "fast", 200, 4},  // not enough known
		{20, 128, "fast", 0, 4},   // no relay
	} {
		if ecrire(c.n, c.ctx, c.options); tailleChaine(f, c.seuil, chaineMax, chaineContexK) != c.veut {
			t.Errorf("%+v: %d", c, tailleChaine(f, c.seuil, chaineMax, chaineContexK))
		}
	}
	if tientEncore(180000, 160000, 300) || !tientEncore(100000, 160000, 300) || !tientEncore(180000, 0, 300) || !tientEncore(180000, 160000, 0) {
		t.Error("the next milestone is begun only when it fits")
	}
	plan := []byte("- [ ] M1 : a\n- [ ] M2 : b\n- [ ] M3 : c\n- [ ] M4 : d\n- [ ] M5 : e\n")
	if jalonsChaines(plan, 1) != nil || len(jalonsChaines(plan, 3)) != 3 {
		t.Error("the plan's milestones do not follow the size")
	}
}

// scriptFauxClaudeFondArret: a sub-agent still at work when the pilot wants to end the session, because its context is
// full ("plein") or because its milestone, committed with no check, closes the cycle ("clos"); "sansfin": it never ends.
const scriptFauxClaudeFondArret = `#!/bin/bash
case "$1" in
  --help) echo "  --append-system-prompt-file <f>  --agents <json>  --plugin-dir <d>"; exit 0 ;;
  --version) echo "claude 2.1.285"; exit 0 ;;
esac
ETAT="$PWD/.athanor"
n=$(cat "$ETAT/n" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "$ETAT/n"
prec=""; for a in "$@"; do case "$prec" in --append-system-prompt-file) cp "$a" "$ETAT/consignes$n" ;; --append-system-prompt) printf '%s\n' "$a" > "$ETAT/consignes$n" ;; esac; prec="$a"; done
dit() { printf '{"type":"assistant","message":{"usage":{"input_tokens":%s,"output_tokens":20},"content":[{"type":"text","text":"%s"}]}}\n' "$1" "$2"; }
fait() { echo "$1" >> "$PWD/app.txt"; sed -i.bak "s/^- \[ \] $1 /- [x] $1 /" "$ETAT/PLAN.md" && rm -f "$ETAT/PLAN.md.bak"; git add -A && git commit -qm "$1: built"; }
if [ $n = 1 ]; then
  printf '{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"a1","task_type":"local_agent","subagent_type":"critic","description":"review of M0"}]}\n'
  if [ -f "$ETAT/plein" ]; then dit 250000 "context full"; else dit 2000 "building"; fait M1; fi
  if [ ! -f "$ETAT/sansfin" ]; then
    sleep 12
    echo x > "$ETAT/fini"
    printf '{"type":"system","subtype":"task_notification","task_id":"a1","status":"completed","summary":"The cart is broken.","written_at":"%s"}\n' "$(date -u +%Y-%m-%dT%H:%M:%S.000Z)"
    printf '{"type":"system","subtype":"background_tasks_changed","tasks":[]}\n'
  fi
  sleep 90
  echo x > "$ETAT/jamais_arrete"
  exit 0
fi
dit 2000 "CHECK: PASSED"
rm -f "$ETAT/RECHECK"
for id in M1 M2 M3; do grep -q "^- \[ \] $id " "$ETAT/PLAN.md" && fait $id; done
printf '# Final Report\nSTATUS: DONE\n' > "$ETAT/FINAL_REPORT.md"
printf '{"type":"result","subtype":"success","is_error":false,"num_turns":2,"duration_ms":3000,"duration_api_ms":2000,"total_cost_usd":0.02,"usage":{"input_tokens":2000,"output_tokens":200},"result":"done"}\n'
`

// bancFondArret: the real pilot leaves the sub-agent the time to finish, then ends the session and hands its report
// over; past the limit it stops it, and says so to the next session.
func bancFondArret(t *testing.T, bin, cas string) {
	kit := preparerKitEssaiPilote(t, bin)
	faux := filepath.Join(kit, "fake-claude.sh")
	ecrireFichier(t, faux, strings.ReplaceAll(scriptFauxClaudeFondArret, "\r\n", "\n"), 0o755)
	projet := filepath.Join(dossierEssaiPilote(t), "projet")
	at := filepath.Join(projet, ".athanor")
	ecrireFichier(t, filepath.Join(at, "REQUEST.md"), "# My Request\n\nBuild an app.\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "check.sh"), "#!/bin/bash\necho 'CHECK: PASSED'\n", 0o755)
	ecrireFichier(t, filepath.Join(at, "PLAN.md"), "# Plan\n- [ ] M1 : a\n- [ ] M2 : b\n- [ ] M3 : c\n", 0o644)
	minute := "SECONDS_PER_MINUTE=60"
	for _, x := range strings.Split(cas, "+") {
		ecrireFichier(t, filepath.Join(at, x), "x", 0o644)
		if x == "sansfin" {
			minute = "SECONDS_PER_MINUTE=1" // the limit: 20 s
		}
	}
	sortie := executerPilote(t, bin, kit, projet, faux, []string{"CLOSE_AFTER_MILESTONE=1", "RELAY_CONTEXT_K=200", "IDLE_MAX_MIN=80", "CYCLE_MAX_MIN=200", minute})
	b, _ := os.ReadFile(filepath.Join(at, "consignes2"))
	veut := "critic (review of M0), completed: The cart is broken."
	if strings.Contains(cas, "sansfin") {
		veut = "- critic (review of M0)\n"
	} else if !fichierRegulierPilote(filepath.Join(at, "fini")) {
		t.Error("the sub-agent was cut")
	}
	if !strings.Contains(string(b), veut) || !strings.Contains(sortie, "The session ends once its background work is over") || fichierRegulierPilote(filepath.Join(at, "jamais_arrete")) ||
		strings.Contains(string(b), "## Relay") != strings.Contains(cas, "plein") || fichierRegulierPilote(fichierFinCycle(at)) {
		sautSiQuarantaine(t, bin)
		i := max(0, strings.Index(string(b), "### Background work"))
		t.Errorf("%s: next session told %q; pilot output:\n%s", cas, court(string(b)[i:], 900), sortie)
	}
}

const (
	refusFond   = `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"b1","task_type":"local_bash","description":"keep the screen on"}]}` + "\n"
	refusLimite = `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":1798357200,"rateLimitType":"five_hour"}}` + "\n" +
		`{"type":"assistant","message":{"model":"<synthetic>","content":[{"type":"text","text":"You've hit your 5-hour limit"}]}}` + "\n" +
		`{"type":"result","is_error":true,"result":"You've hit your 5-hour limit"}` + "\n"
)

// TestFinSurRefus: a session refused by its connection ends at once, whatever still runs in the background; one that
// works again, or that waits for a test, goes on.
func TestFinSurRefus(t *testing.T) {
	j := filepath.Join(t.TempDir(), "c.jsonl")
	reveil := `{"type":"assistant","message":{"content":[{"type":"text","text":"The test is over"}]}}` + "\n"
	fini := `{"type":"result","is_error":false,"result":"waiting for the test"}` + "\n"
	erreur := func(s string) string {
		return refusFond + `{"type":"result","is_error":true,"result":"` + s + `"}` + "\n"
	}
	for _, c := range []struct {
		texte string
		ia    *FicheIA
		veut  bool
	}{
		{refusFond + refusLimite, nil, true},
		{refusFond + refusLimite + reveil, nil, false},
		{refusFond + refusLimite + reveil + fini, nil, false},
		{refusFond + fini, nil, false},
		{refusFond, nil, false},
		{erreur("Credit balance is too low"), nil, true},
		{erreur("Invalid API key"), nil, true},
		{erreur("API Error: 529 overloaded"), nil, false}, // the end of the test wakes Claude up
		{erreur("402 insufficient balance"), &FicheIA{}, true},
		{erreur("529 overloaded"), &FicheIA{}, false},
	} {
		ecrireFichier(t, j, c.texte, 0o644)
		if finSurRefus(j, c.ia) != c.veut {
			t.Errorf("%s: want %v", c.texte, c.veut)
		}
	}
}

// TestSessionRefusee: the whole loop, with this test program in Claude's place: it is stopped within seconds, and
// nothing says that the pilot cut it (the cycle is judged on the refusal: another key, or the limit's end).
func TestSessionRefusee(t *testing.T) {
	if os.Getenv("ATHANOR_TEST_REFUSED") == "1" {
		fmt.Print(refusFond + refusLimite)
		time.Sleep(time.Minute)
		return
	}
	d, kit := t.TempDir(), t.TempDir()
	t.Setenv("ATHANOR_TEST_REFUSED", "1")
	p := &pilote{projet: d, etat: filepath.Join(d, ".athanor"), prive: t.TempDir(), kit: kit, claudeBin: os.Args[0], natif: runtime.GOOS == "windows",
		cheminClaude: os.Getenv("PATH"), secondsPerMinute: 2, watchInterval: 1, idleMaxMin: 1000, cycleMaxMin: 1000, arretCh: make(chan struct{})}
	debut := time.Now()
	p.lancerClaudeSurveille(filepath.Join(d, "cycle.jsonl"), []string{"-test.run=^TestSessionRefusee$"}, false, 0, false)
	if s := time.Since(debut); s > 40*time.Second {
		t.Fatal("still waiting for the background work:", s)
	}
	if s := lireTexteCourt(filepath.Join(p.prive, "cycle_arrete")); s != "" {
		t.Fatal("told as cut by the pilot:", s)
	}
	if b, _ := os.ReadFile(filepath.Join(p.prive, "fond.md")); !strings.Contains(string(b), "keep the screen on") {
		t.Fatalf("the next cycle is not told what was cut: %s", b)
	}
}
