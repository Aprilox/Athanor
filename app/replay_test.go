package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// git log's two listings of a commit become one entry per file: its status from --raw, its lines from --numstat
// (a binary file's "-" counted as 0); a subject with tabs kept whole.
func TestLireLogReplay(t *testing.T) {
	log := "@@abc1234\t1700000000\tM1: core\tand more\n\n:000000 100644 0000000 1111111 A\tsrc/a.go\n:000000 100644 0000000 2222222 A\timg/logo.png\n" +
		"12\t0\tsrc/a.go\n-\t-\timg/logo.png\n" +
		"@@def5678\t1700000600\tM2: remove\n\n:100644 000000 1111111 0000000 D\tsrc/a.go\n0\t12\tsrc/a.go\n"
	l := lireLogReplay(log)
	if len(l) != 2 || l[0].H != "abc1234" || l[0].T != 1700000000 || l[0].M != "M1: core\tand more" || len(l[0].F) != 2 {
		t.Fatalf("%+v", l)
	}
	if f := l[0].F[0]; f[0] != "src/a.go" || f[1] != 12 || f[2] != 0 || f[3] != "A" {
		t.Fatalf("first file: %v", f)
	}
	if f := l[0].F[1]; f[1] != 0 || f[3] != "A" {
		t.Fatalf("binary file: %v", f)
	}
	if f := l[1].F[0]; f[2] != 12 || f[3] != "D" {
		t.Fatalf("deleted file: %v", f)
	}
}

// The API: every commit at first, then only the new ones after the last known; a delivery and the reopening that
// followed it given with their commit and reason.
func TestApiReplay(t *testing.T) {
	p := depotLivraisonEssai(t)
	s := nouveauServeur(Config{Kit: t.TempDir()})
	s.mu.Lock()
	s.config.Projets = []Projet{p}
	s.mu.Unlock()
	lire := func(depuis string) map[string]any {
		r := httptest.NewRequest("GET", "/api/projets/"+p.Nom+"/replay?depuis="+depuis, nil)
		r.SetPathValue("nom", p.Nom)
		w := httptest.NewRecorder()
		s.apiReplay(w, r)
		var v map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatalf("%v %s", err, w.Body.String())
		}
		return v
	}
	if !archiverLivraison(p.Dossier, 60, time.Now(), false) {
		t.Fatal("delivery not kept")
	}
	tete1 := lire("")["tete"].(string)
	noterReouverture(p.Dossier, Reouverture{Ajouts: []string{"- Work offline"}})
	ecrireEssai(t, filepath.Join(p.Dossier, "src", "b.ts"), "x\ny\n")
	gitEssai(t, p.Dossier, "add", "-A")
	gitEssai(t, p.Dossier, "commit", "-qm", "M2: offline")
	v := lire("")
	c, _ := v["commits"].([]any)
	if len(c) != 2 || v["suite"] != false || v["rouvert"] != true || v["reouverture"] != "Work offline" {
		t.Fatalf("all: %v", v)
	}
	premier := c[0].(map[string]any)
	l := v["livraisons"].([]any)[0].(map[string]any)
	if premier["m"] != "M1: core" || l["n"] != 1.0 || len(l["commit"].(string)) < len(premier["h"].(string)) || l["commit"].(string)[:len(premier["h"].(string))] != premier["h"] {
		t.Fatalf("first commit %v, delivery %v", premier, l)
	}
	v = lire(tete1)
	c, _ = v["commits"].([]any)
	if v["suite"] != true || len(c) != 1 || c[0].(map[string]any)["m"] != "M2: offline" {
		t.Fatalf("after the first: %v", v)
	}
	if v = lire(v["tete"].(string)); v["suite"] != true || len(v["commits"].([]any)) != 0 {
		t.Fatalf("nothing new: %v", v)
	}
	for _, d := range []string{"0000000", strings.Repeat("0", 40), premier["h"].(string), "--output=x"} { // unknown, short, or not a hash
		if v = lire(d); v["suite"] != false || len(v["commits"].([]any)) != 2 {
			t.Fatalf("%q: everything again: %v", d, v)
		}
	}
	if _, err := os.Stat(filepath.Join(p.Dossier, ".athanor", "replay")); err == nil {
		t.Fatal("nothing is written for the replay")
	}
}

// A parallel worker's branch (or another computer's work) merged after the live view read the project: its commits
// are dated before the last one seen, and come all the same, once each.
func TestApiReplayTravailFusionne(t *testing.T) {
	p := depotLivraisonEssai(t) // M1: core
	s := nouveauServeur(Config{Kit: t.TempDir()})
	s.mu.Lock()
	s.config.Projets = []Projet{p}
	s.mu.Unlock()
	lire := func(depuis string) (string, []string, bool) {
		r := httptest.NewRequest("GET", "/api/projets/"+p.Nom+"/replay?depuis="+depuis, nil)
		r.SetPathValue("nom", p.Nom)
		w := httptest.NewRecorder()
		s.apiReplay(w, r)
		var v struct {
			Tete    string         `json:"tete"`
			Suite   bool           `json:"suite"`
			Commits []CommitReplay `json:"commits"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatalf("%v %s", err, w.Body.String())
		}
		var m []string
		for _, c := range v.Commits {
			m = append(m, c.M)
		}
		return v.Tete, m, v.Suite
	}
	commit := func(quand int, msg string) {
		t.Setenv("GIT_AUTHOR_DATE", fmt.Sprintf("@%d +0000", quand))
		t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("@%d +0000", quand))
		gitEssai(t, p.Dossier, "commit", "-q", "--allow-empty", "-m", msg)
	}
	maintenant := int(time.Now().Unix())
	gitEssai(t, p.Dossier, "branch", "auto/M2")
	gitEssai(t, p.Dossier, "checkout", "-q", "auto/M2")
	commit(maintenant+100, "M2: worker")
	gitEssai(t, p.Dossier, "checkout", "-q", "main")
	commit(maintenant+200, "M3: lead")
	tete, m, _ := lire("")
	if strings.Join(m, ",") != "M1: core,M3: lead" {
		t.Fatalf("before the merge: %v", m)
	}
	t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("@%d +0000", maintenant+300))
	gitEssai(t, p.Dossier, "merge", "-q", "--no-ff", "--no-edit", "auto/M2")
	tete2, m, suite := lire(tete)
	if !suite || strings.Join(m, ",") != "M2: worker" {
		t.Fatalf("after the merge, from %s: suite %v, %v", tete, suite, m)
	}
	if _, m, suite = lire(tete2); !suite || len(m) != 0 {
		t.Fatalf("nothing new: suite %v, %v", suite, m)
	}
}

// The live sky's actions: the tool calls at the end of the cycle's logs, their files relative to the folder Claude
// works in (a Windows path whatever its drive's case, a worker's worktree), the workshop, .git and the outside left out.
// TestFichiersCommande: commands as the leads and sub-agents of real projects write them (95 % of their actions)
func TestFichiersCommande(t *testing.T) {
	for cmd, attendu := range map[string]string{
		"sed -n 1556,1592p src/dlls/d3d12_xs/cmdlist.cpp":                                                                         "| src/dlls/d3d12_xs/cmdlist.cpp",
		`grep -n "st\b\|->st" src/a.cpp | sed -n 1,40p | grep -n -i -E "st =|Width" | head -20`:                                   "| src/a.cpp",
		"git diff --stat; git diff src/ tests/ docs/ | head -200":                                                                 "|",
		"bash .athanor/check.sh quick d3d12_ > .athanor/.verif/q.log 2>&1; echo \"code $?\"; tail -n 6 x.log":                     ".athanor/.verif/q.log| .athanor/check.sh x.log",
		"cat >> RAPPORT.md <<'EOF'\n## 2026-12-06 — M132 : la perte\n- *Mesure* (test.sh)\nEOF":                                   "RAPPORT.md|",
		"python3 - <<'EOF'\np='tests/test_d3d12.cpp'\ns=open(p,'rb').read().decode('utf-8')\nopen(p,'wb').write(s.encode())\nEOF": "tests/test_d3d12.cpp|",
		"python3 - <<'EOF'\nprint(open('docs/a.md').read().count('x'))\nEOF":                                                      "| docs/a.md",
		`sed -i 's/^FAST=1/FAST=0/' "$PROJECT/src/conf.toml" && git add -A`:                                                       "src/conf.toml|",
		`cd "$PROJECT"; npm test 2>&1 | tee build/test.log | tail -5; cat src/app.ts`:                                             "build/test.log| src/app.ts",
		`curl -s https://example.com/a.js -o /dev/null; Get-Content C:\p\web\b.ps1`:                                               `| C:\p\web\b.ps1`,
		"ls -t logs | head -12; echo $((0x180000000+1))":                                                                          "|",
	} {
		ecrit, lus, _ := fichiersCommande(cmd, "/p", "/p") // "written| read read", from /p
		if g := strings.TrimSpace(strings.ReplaceAll(ecrit+"| "+strings.Join(lus, " "), "/p/", "")); g != attendu {
			t.Errorf("%q:\n got %q\nwant %q", cmd, g, attendu)
		}
	}
	// the folder of a cd, kept from one command to the next ($PROJECT always the project's, which the shell is
	// brought back to when it leaves it)
	for _, c := range [][5]string{ // command, project, folder before, files, folder after
		{"cd .athanor && cat PLAN.md", "/p", "/p", "/p/.athanor/PLAN.md", "/p/.athanor"},
		{"cat src/a.go", "/p", "/p/.athanor", "/p/.athanor/src/a.go", "/p/.athanor"},
		{`cd "$PROJECT"; cat src/a.go`, "/p", "/p/.athanor", "/p/src/a.go", "/p"},
		{`grep -n x "$PROJECT/src/a.go"`, "/p", "/p/web", "/p/src/a.go", "/p/web"},
		{"cd web/src 2>/dev/null; cat ../b.ts", "/p", "/p", "/p/web/src/../b.ts", "/p/web/src"},
		{"(cd web && make); cat a.md", "/p", "/p", "/p/a.md", "/p"},
		{"cd /tmp && ls", "/p", "/p/web", "", "/p"},
		{"cd $HOME/x; ls", "/p", "/p/web", "", "/p"},
		{"cd /c/p/.athanor/wt/a; cat b.java", `C:\p`, `C:\p`, "/c/p/.athanor/wt/a/b.java", "/c/p/.athanor/wt/a"},
		{`cd "C:/p/My docs" && cat a.md`, `C:\p`, `C:\p`, "C:/p/My docs/a.md", "C:/p/My docs"},
	} {
		ecrit, lus, apres := fichiersCommande(c[0], c[1], c[2])
		if g := strings.TrimSpace(ecrit + " " + strings.Join(lus, " ")); g != c[3] || apres != c[4] {
			t.Errorf("%q from %s: %q, in %q; expected %q, in %q", c[0], c[2], g, apres, c[3], c[4])
		}
	}
}

func TestActiviteCiel(t *testing.T) {
	cas := map[[2]string]string{
		{`C:\p`, `C:\p\src\a.go`}: "src/a.go", {`C:\p`, `c:\P\src\a.go`}: "src/a.go", {"/home/u/p", "/home/u/p/a/../b.md"}: "b.md",
		{"/home/u/p", "src/c.go"}: "src/c.go", {"/home/u/p", "/home/u/pp/x.go"}: "", {"/home/u/p", "/home/u/p/../q/x.go"}: "",
		{"/home/u/p", "/home/u/p/.athanor/STATUS.txt"}: "", {"/home/u/p", "/home/u/p/.git/config"}: "", {"/home/u/p", "/home/u/p"}: "",
		{"/home/u/p", "/home/u/p/.github/workflows/ci.yml"}: ".github/workflows/ci.yml", {"", "/x"}: "",
		{`C:\p`, "/c/p/src/a.go"}: "src/a.go", {`C:\p`, "/c/p/.athanor/PLAN.md"}: "", {"/home/u/p", "/h/u/p/a.go"}: "",
	}
	for c, attendu := range cas {
		if r := cheminCiel(c[0], c[1]); r != attendu {
			t.Errorf("cheminCiel(%q, %q) = %q, expected %q", c[0], c[1], r, attendu)
		}
	}

	p := Projet{Nom: "ciel", Dossier: t.TempDir()}
	appel := func(nom string, input any) string {
		b, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "tool_use", "id": "toolu_x", "name": nom, "input": input}}}})
		return string(b) + "\n"
	}
	// a checkout in the workshop (a branch's worktree there): its files are the project's; a mere folder is not
	ecrireEssai(t, filepath.Join(p.Atelier(), "wt", "v2", ".git"), "gitdir: x\n")
	ecrireEssai(t, filepath.Join(p.Atelier(), "notes", "v2", "src", "a.go"), "")
	dossiers := map[string]string{}
	var vus []string
	for _, l := range []string{appel("Bash", map[string]any{"command": "cd .athanor/wt/v2 && cat src/a.go"}),
		appel("Read", map[string]any{"file_path": filepath.Join(p.Atelier(), "wt", "v2", "web", "b.ts")}),
		appel("Read", map[string]any{"file_path": filepath.Join(p.Atelier(), "notes", "v2", "src", "a.go")})} {
		for _, a := range actionsLigne([]byte(l), p.Dossier, "", map[string]string{}, dossiers) {
			vus = append(vus, a.P+strings.Join(a.F, ","))
		}
	}
	if strings.Join(vus, " ") != "src/a.go web/b.ts" {
		t.Fatalf("the workshop's checkouts: %q", vus)
	}
	trav := filepath.Join(p.Atelier(), "work", "M2")
	ecrireEssai(t, filepath.Join(p.LogsDir(), "cycle-20261203-100000-0001.jsonl"),
		`{"type":"system","subtype":"hook_started"}`+"\n"+
			`{"type":"system","subtype":"init","cwd":`+strconv.Quote(p.Dossier)+`}`+"\n"+
			appel("Read", map[string]any{"file_path": filepath.Join(p.Dossier, "src", "a.go")})+
			appel("Read", map[string]any{"file_path": filepath.Join(p.Atelier(), "PLAN.md")})+
			`{"type":"assistant","message":{"content":[{"type":"text","text":"x"},{"type":"tool_use","name":"Bash","input":{"command":"go test","description":"Run the tests"}},{"type":"tool_use","name":"Write","input":{"file_path":`+strconv.Quote(filepath.Join(p.Dossier, "neuf.go"))+`}}]}}`+"\n"+
			appel("Grep", map[string]any{"pattern": "x"})+
			appel("Bash", map[string]any{"command": "sed -n 1,20p src/a.go .athanor/PLAN.md; cat > web/c.ts <<'EOF'\nexport {}\nEOF"})+
			appel("Bash", map[string]any{"command": "cd web && npm test"})+appel("Bash", map[string]any{"command": "cat c.ts"})+
			`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_0123456789abcdef","name":"Agent","input":{"subagent_type":"critic","description":"Review the diff","prompt":"p"}}]}}`+"\n"+
			`{"type":"assistant","parent_tool_use_id":"toolu_0123456789abcdef","message":{"content":[{"type":"tool_use","id":"toolu_y","name":"Read","input":{"file_path":`+strconv.Quote(filepath.Join(p.Dossier, "src", "a.go"))+`}}]}}`+"\n"+
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_y","content":"x"}]}}`+"\n"+
			`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_0123456789abcdef","content":"done"}]}}`+"\n"+
			`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Edit","input":{"file_path":"`) // being written
	ecrireEssai(t, filepath.Join(p.LogsDir(), "cycle-20261203-100000-0001-M2.jsonl"),
		`{"type":"system","subtype":"init","cwd":`+strconv.Quote(trav)+`}`+"\n"+appel("Edit", map[string]any{"file_path": filepath.Join(trav, "web", "b.ts")}))
	ecrireEssai(t, p.Plan(), "# Plan\n\n- [ ] M7 : Contact form — Files: contact.html, `js/contact.js` (new), ../x.js. Depends on: M1. Acceptance: it sends\n")

	s := nouveauServeur(Config{Kit: t.TempDir()})
	s.mu.Lock()
	s.config.Projets = []Projet{p}
	s.mu.Unlock()
	lire := func() (bool, []ActiviteCiel, []PCCiel) {
		r := httptest.NewRequest("GET", "/api/projets/ciel/activite", nil)
		r.SetPathValue("nom", "ciel")
		w := httptest.NewRecorder()
		s.apiActiviteCiel(w, r)
		var v struct {
			Actif bool
			A     []ActiviteCiel
			PCs   []PCCiel
		}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatalf("%v %s", err, w.Body.String())
		}
		return v.Actif, v.A, v.PCs
	}
	if actif, a, pcs := lire(); actif || len(a) != 0 || len(pcs) != 0 {
		t.Fatalf("pilot stopped, no team: %v %v %v", actif, a, pcs)
	}
	ecrireEssai(t, filepath.Join(p.Atelier(), "pilot.pid"), "1")
	pcsMu.Lock()
	pcsCache["ciel"] = &cachePCs{quand: time.Now(), vue: VuePCs{Actif: true, PCs: []PresencePC{
		{Nom: "Atelier", EnLigne: true, Pilote: true, Jalon: "M7"}, {Nom: "Parti", Jalon: "M7"}, {Nom: "Libre", EnLigne: true, Pilote: true}}}}
	pcsMu.Unlock()
	t.Cleanup(func() { pcsMu.Lock(); delete(pcsCache, "ciel"); pcsMu.Unlock() })
	actif, a, pcs := lire()
	var vu []string
	ids := map[string]bool{}
	for _, x := range a {
		vu = append(vu, strings.Join([]string{x.K, x.P, x.Q, x.S, x.N}, " "))
		ids[x.ID] = true
	}
	attendu := "lit src/a.go   |cmd    |ecrit neuf.go   |cmd    |cmd    |cmd    |agent   >89abcdef critic|lit src/a.go >89abcdef  critic|fin   >89abcdef |ecrit web/b.ts M2  "
	if !actif || strings.Join(vu, "|") != attendu || len(ids) != len(a) {
		t.Fatalf("got %v\n%q\nexpected\n%q, with distinct ids", actif, strings.Join(vu, "|"), attendu)
	}
	// a command: the files it names, the one it writes first, the workshop left out, from the folder of its last cd
	if len(a) < 6 || a[1].F != nil || strings.Join(a[3].F, " ") != "web/c.ts src/a.go" || !a[3].E || a[1].E ||
		strings.Join(a[5].F, " ") != "web/c.ts" || a[5].E {
		t.Fatalf("the commands' files: %+v %+v %+v", a[1], a[3], a[5])
	}
	if a[1].D != "Run the tests" || a[6].D != "Review the diff" || a[3].D != "" { // what each is for, as Claude says it
		t.Fatalf("the descriptions: %+v %+v %+v", a[1], a[3], a[6])
	}
	if len(pcs) != 1 || pcs[0].Nom != "Atelier" || strings.Join(pcs[0].Fichiers, " ") != "contact.html js/contact.js" {
		t.Fatalf("the team: %+v", pcs)
	}

	// only the end of a long log is read: the cut line is left out, the last actions kept with their offset
	long := filepath.Join(t.TempDir(), "cycle-1.jsonl")
	ecrireEssai(t, long, `{"type":"system","subtype":"init","cwd":"/p"}`+"\n"+appel("Read", map[string]any{"file_path": "/p/vieux.go"})+
		`{"type":"user","x":"`+strings.Repeat("y", finJournalActivite)+`"}`+"\n"+appel("Read", map[string]any{"file_path": "/p/neuf.go"}))
	if a := activiteJournal(long); len(a) != 1 || a[0].P != "neuf.go" || !strings.HasPrefix(a[0].ID, "cycle-1.jsonl:") {
		t.Fatalf("end of a long log: %v", a)
	}
}
