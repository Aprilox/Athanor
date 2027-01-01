package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJalonsChaines(t *testing.T) {
	for _, c := range []struct{ plan, veut string }{
		{"- [x] M1 : a\n- [ ] M2 : b\n- [ ] M3 : c\n- [ ] M4 : d\n", "M2 M3"}, // the plan's last one has its own cycle
		{"- [ ] M1 : a\n- [ ] M2 : b\n- [ ] M3 : c\n- [ ] M4 : d\n- [ ] M5 : e\n- [ ] M6 : f\n", "M1 M2 M3 M4"},
		{"- [ ] M1 : a\n- [ ] M2 : b\n- [ ] S2: Stage 2/3 — name\n- [ ] S3: Stage 3/3 — name\n", "M1 M2"},
		{"- [ ] S2: Stage 2/3 — name\n- [ ] M2 : b\n- [ ] M3 : c\n", ""},
		{"- [ ] M1 : a\n- [ ] M2 : b\n", ""},
		{"- [ ] M1 : a\n- [ ] no name\n- [ ] M3 : c\n", ""},
		{"", ""},
	} {
		if ids := strings.Join(jalonsChaines([]byte(c.plan), chaineMax), " "); ids != c.veut {
			t.Errorf("%q: %q, want %q", c.plan, ids, c.veut)
		}
	}
	ids := []string{"M2", "M3"}
	long := cadenceCheck{espace: true, duree: 16 * time.Minute}
	du := long
	du.du = true
	for nom, c := range map[string]struct {
		but  string
		veut string
	}{
		"short check": {butChaine(ids, false, cadenceCheck{}, 30, ""), "bash .athanor/check.sh has been run on it"},
		"long, later": {butChaine(ids, false, long, 30, ""), "check.sh quick has been run"},
		"long, due":   {butChaine(ids, false, du, 30, ""), "for the first one the full bash"},
		"fast mode":   {butChaine(ids, true, cadenceCheck{}, 30, ""), "check.sh quick has been run"},
	} {
		if !strings.HasPrefix(c.but, "/goal Milestones M2, M3 of ") || !strings.Contains(c.but, c.veut) {
			t.Errorf("%s: %q", nom, c.but)
		}
	}
	if s := consigneChaine(ids, false, true); !strings.Contains(s, "launch `critic` in the background") || !strings.Contains(s, "nor for M3") {
		t.Error("the review beside the work is missing")
	}
	if s := consigneChaine(ids, true, true); strings.Contains(s, "critic") || !strings.Contains(s, "run_in_background") {
		t.Error("fast mode: sub-agents, but no review on the way")
	}
	if s := consigneChaine(ids, false, false); strings.Contains(s, "run_in_background") {
		t.Error("no team: nothing about sub-agents")
	}
}

func TestPeutEnchainer(t *testing.T) {
	etat, prive := t.TempDir(), t.TempDir()
	p := &pilote{etat: etat, prive: prive, closeAfterMilestone: "1"}
	if p.peutEnchainer() {
		t.Error("no check.sh yet: one milestone")
	}
	_ = os.WriteFile(filepath.Join(etat, "check.sh"), []byte("x\n"), 0o755)
	if !p.peutEnchainer() {
		t.Error("want several milestones")
	}
	for nom, regler := range map[string]func(*pilote){
		"parallel": func(p *pilote) { p.parallel = true }, "eco": func(p *pilote) { p.eco = true },
		"automation": func(p *pilote) { p.automatisation = true }, "setting off": func(p *pilote) { p.closeAfterMilestone = "0" },
		"several computers": func(p *pilote) { p.equipePC = &equipePC{} },
	} {
		q := &pilote{etat: etat, prive: prive, closeAfterMilestone: "1"}
		if regler(q); q.peutEnchainer() {
			t.Errorf("%s: one milestone", nom)
		}
	}
	_ = os.WriteFile(filepath.Join(prive, "relais.md"), []byte("x\n"), 0o644)
	if p.peutEnchainer() {
		t.Error("a milestone taken over: one milestone")
	}
}

func TestNoterDureePreuve(t *testing.T) {
	d := t.TempDir()
	ecrireFichier(t, filepath.Join(dossierPreuves(d), "M3.json"), `{"id":"M3","minutes":2,"cycles":1}`, 0o644)
	noterDureePreuve(d, "M3", 7.54)
	noterDureePreuve(d, "M4", 1) // no proofs kept: nothing written
	var x PreuveJalon
	if b, _ := os.ReadFile(filepath.Join(dossierPreuves(d), "M3.json")); json.Unmarshal(b, &x) != nil || x.Minutes != 9.5 || x.Cycles != 2 {
		t.Errorf("M3: %+v", x)
	}
	if fichierRegulierPilote(filepath.Join(dossierPreuves(d), "M4.json")) {
		t.Error("M4 written")
	}
}

// scriptFauxClaudeChaine: a fake Claude that carries out the milestones of its goal one after the other, and goes
// on past what the pilot allows when nobody stops it. FAUTE: the milestone it ticks without any check.
const scriptFauxClaudeChaine = `#!/bin/bash
case "$1" in
  --help) echo "  --append-system-prompt-file <f>  --agents <json>  --plugin-dir <d>"; exit 0 ;;
  --version) echo "claude 2.1.285"; exit 0 ;;
esac
ETAT="$PWD/.athanor"
but=""
for a in "$@"; do case "$a" in "/goal "*) but="$a" ;; esac; done
liste=$(printf '%s' "$but" | sed -n 's/^\/goal Milestones\{0,1\} \([M0-9, ]*\) of .*/\1/p' | tr -d ',')
echo "[$liste] fond=$CLAUDE_CODE_DISABLE_BACKGROUND_TASKS" >> "$ETAT/cycles_vus"
dit() { printf '{"type":"assistant","message":{"usage":{"input_tokens":2000,"output_tokens":20},"content":[{"type":"text","text":"%s"}]}}\n' "$1"; }
for id in $liste; do
  dit "building $id"
  echo "$id" >> "$PWD/app.txt"
  [ "$id" = "$(cat "$ETAT/faute" 2>/dev/null)" ] && rm -f "$ETAT/faute" || dit "CHECK: PASSED"
  sed -i.bak "s/^- \[ \] $id /- [x] $id /" "$ETAT/PLAN.md" && rm -f "$ETAT/PLAN.md.bak"
  git add -A && git commit -qm "$id: built"
  # the next one is already begun when the pilot looks: its notes and its first lines stay
  if [ "$id" = M3 ]; then echo begun >> "$PWD/app.txt"; echo "M4 begun" > "$ETAT/HANDOFF.md"; fi
  sleep 6
  if [ "$id" = M3 ]; then cp "$ETAT/HANDOFF.md" "$ETAT/notes_vues"; rm -f "$ETAT/HANDOFF.md"; fi
done
rm -f "$ETAT/RECHECK"
if ! grep -q '^- \[ \]' "$ETAT/PLAN.md"; then
  printf '# Final Report\nSTATUS: DONE\n' > "$ETAT/FINAL_REPORT.md"
fi
printf '{"type":"result","subtype":"success","is_error":false,"num_turns":2,"duration_ms":3000,"duration_api_ms":2000,"total_cost_usd":0.02,"usage":{"input_tokens":2000,"output_tokens":200},"result":"done"}\n'
`

// bancJalonsChaines: the real pilot on a plan of six milestones, two of which the fake Claude closes badly.
func bancJalonsChaines(t *testing.T, bin string) {
	kit := preparerKitEssaiPilote(t, bin)
	faux := filepath.Join(kit, "fake-claude.sh")
	if err := os.WriteFile(faux, []byte(strings.ReplaceAll(scriptFauxClaudeChaine, "\r\n", "\n")), 0o755); err != nil {
		t.Fatal(err)
	}
	projet := filepath.Join(dossierEssaiPilote(t), "projet")
	at := filepath.Join(projet, ".athanor")
	_ = os.MkdirAll(at, 0o755)
	ecrireFichier(t, filepath.Join(at, "REQUEST.md"), "# My Request\n\nBuild an app.\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "check.sh"), "#!/bin/bash\necho 'CHECK: PASSED'\n", 0o755)
	ecrireFichier(t, filepath.Join(at, "PLAN.md"), "# Plan\n- [ ] M1 : a\n- [ ] M2 : b\n- [ ] M3 : c\n- [ ] M4 : d\n- [ ] M5 : e\n- [ ] M6 : f\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "faute"), "M2", 0o644) // ticked with no check: the cycle ends there
	sortie := executerPilote(t, bin, kit, projet, faux, []string{"CLOSE_AFTER_MILESTONE=1", "SECONDS_PER_MINUTE=60"})
	b, _ := os.ReadFile(filepath.Join(at, "cycles_vus"))
	if v := strings.TrimSpace(string(b)); v != "[M1 M2 M3 M4] fond=0\n[M3 M4 M5] fond=0\n[M6] fond=0" {
		t.Errorf("cycles: %s", v)
	}
	for _, veut := range []string{"Milestones of this cycle: M1, M2, M3, M4", "Milestone M1 done and committed (1 of 4 in this cycle)", "milestone ticked without a visible successful full check", "Milestone M3 done and committed (1 of 3 in this cycle)"} {
		if !strings.Contains(sortie, veut) {
			t.Errorf("log: %q missing", veut)
		}
	}
	for _, id := range []string{"M1", "M2", "M3", "M4", "M5", "M6"} {
		if !fichierRegulierPilote(filepath.Join(at, "jalons", id+".json")) {
			t.Errorf("no proofs for %s", id)
		}
	}
	if n, _ := os.ReadFile(filepath.Join(at, "notes_vues")); strings.TrimSpace(string(n)) != "M4 begun" {
		t.Errorf("the notes of the milestone begun during the check: %q", n)
	}
	var x PreuveJalon
	if b, _ := os.ReadFile(filepath.Join(at, "jalons", "M3.json")); json.Unmarshal(b, &x) != nil || x.Cycles != 1 || x.Fichiers != 1 {
		t.Errorf("proofs of M3: %+v", x)
	}
	var stats []string
	for _, s := range (Projet{Nom: "t", Dossier: projet}).LireStats() {
		stats = append(stats, s.Cycle+":"+s.Etat+":"+s.Options)
	}
	if v := strings.Join(stats, " "); !strings.Contains(v, "chain:2") || !strings.Contains(v, "chain:3") {
		t.Errorf("stats.tsv: %s", v)
	}
	if t.Failed() {
		sautSiQuarantaine(t, bin)
		t.Logf("pilot output:\n%s", sortie)
	}
}

// scriptFauxClaudeFond: a session silent far longer than IDLE_MAX_MIN; "$PWD/.athanor/fond" says whether a command
// runs in the background meanwhile.
const scriptFauxClaudeFond = `#!/bin/bash
case "$1" in
  --help) echo "  --append-system-prompt-file <f>  --agents <json>  --plugin-dir <d>"; exit 0 ;;
  --version) echo "claude 2.1.285"; exit 0 ;;
esac
ETAT="$PWD/.athanor"
echo x >> "$ETAT/lancements"
res() { printf '{"type":"result","subtype":"success","is_error":false,"num_turns":2,"duration_ms":3000,"duration_api_ms":2000,"total_cost_usd":0.02,"usage":{"input_tokens":2000,"output_tokens":200},"result":"%s"}\n' "$1"; }
printf '{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"b1","task_type":"local_bash","description":"the check"}]}\n'
res waiting
sleep 25
printf '{"type":"system","subtype":"background_tasks_changed","tasks":[]}\n'
printf '{"type":"assistant","message":{"usage":{"input_tokens":2000,"output_tokens":20},"content":[{"type":"text","text":"CHECK: PASSED"}]}}\n'
echo built >> "$PWD/app.txt"
sed -i.bak "s/^- \[ \] M1 /- [x] M1 /" "$ETAT/PLAN.md" && rm -f "$ETAT/PLAN.md.bak"
git add -A && git commit -qm "M1: built"
printf '# Final Report\nSTATUS: DONE\n' > "$ETAT/FINAL_REPORT.md"
res finished
`

// bancCommandeEnFond: the watchdog leaves a session alone while its command runs in the background, and the end of
// its turn meanwhile is not shown as the end of the cycle.
func bancCommandeEnFond(t *testing.T, bin string) {
	kit := preparerKitEssaiPilote(t, bin)
	faux := filepath.Join(kit, "fake-claude.sh")
	ecrireFichier(t, faux, strings.ReplaceAll(scriptFauxClaudeFond, "\r\n", "\n"), 0o755)
	projet := filepath.Join(dossierEssaiPilote(t), "projet")
	at := filepath.Join(projet, ".athanor")
	ecrireFichier(t, filepath.Join(at, "REQUEST.md"), "# My Request\n\nBuild an app.\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "check.sh"), "#!/bin/bash\necho 'CHECK: PASSED'\n", 0o755)
	ecrireFichier(t, filepath.Join(at, "PLAN.md"), "# Plan\n- [ ] M1 : a\n", 0o644)
	sortie := executerPilote(t, bin, kit, projet, faux, []string{"SECONDS_PER_MINUTE=1", "IDLE_MAX_MIN=8", "CYCLE_MAX_MIN=120"})
	b, _ := os.ReadFile(filepath.Join(at, "lancements"))
	if strings.Count(string(b), "x") != 1 || strings.Contains(sortie, "no activity for") || strings.Contains(sortie, "End of cycle: waiting") || !strings.Contains(sortie, "End of cycle: finished") {
		sautSiQuarantaine(t, bin)
		t.Errorf("launched %q; pilot output:\n%s", b, sortie)
	}
}

// bancAttenteServeur: a cycle past its limit goes on while its command waits for the compute server or runs there.
func bancAttenteServeur(t *testing.T, bin string) {
	kit := preparerKitEssaiPilote(t, bin)
	faux := filepath.Join(kit, "fake-claude.sh")
	demande := `mkdir -p "$ETAT/remote"; for i in $(seq 25); do echo '{}' > "$ETAT/remote/0123456789ab.json"; sleep 1; done; rm -f "$ETAT/remote/0123456789ab.json"`
	ecrireFichier(t, faux, strings.Replace(strings.ReplaceAll(scriptFauxClaudeFond, "\r\n", "\n"), "sleep 25", demande, 1), 0o755)
	projet := filepath.Join(dossierEssaiPilote(t), "projet")
	at := filepath.Join(projet, ".athanor")
	ecrireFichier(t, filepath.Join(at, "REQUEST.md"), "# My Request\n\nBuild an app.\n", 0o644)
	ecrireFichier(t, filepath.Join(at, "check.sh"), "#!/bin/bash\necho 'CHECK: PASSED'\n", 0o755)
	ecrireFichier(t, filepath.Join(at, "PLAN.md"), "# Plan\n- [ ] M1 : a\n", 0o644)
	sortie := executerPilote(t, bin, kit, projet, faux, []string{"SECONDS_PER_MINUTE=1", "IDLE_MAX_MIN=80", "CYCLE_MAX_MIN=18"})
	if strings.Contains(sortie, "stopped by the watchdog") || !strings.Contains(sortie, "End of cycle: finished") {
		sautSiQuarantaine(t, bin)
		t.Errorf("pilot output:\n%s", sortie)
	}
}
