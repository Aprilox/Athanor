package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bancVersion: a project pushed to a fake GitHub that keeps its tags and releases; no real account, no network.
type bancVersion struct {
	t             *testing.T
	projet, d     string
	runs          string            // the workflow runs GitHub answers
	tags          map[string]string // tag -> commit
	releases      map[string]map[string]any
	refus, appels int
	refusLire     bool   // the runs cannot be read
	couper        string // the upload of that file fails
	recus         map[string]string
	anciennes     string // the releases made before Athanor
}

func nouveauBancVersion(t *testing.T, choix string) *bancVersion {
	t.Helper()
	t.Setenv("ATHANOR_GITHUB_DIR", filepath.Join(t.TempDir(), "github"))
	b := &bancVersion{t: t, projet: t.TempDir(), tags: map[string]string{}, releases: map[string]map[string]any{}, runs: `{"workflow_runs":[]}`, recus: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(b.repondre))
	ancien, envois := githubAPI, githubEnvois
	githubAPI, githubEnvois = srv.URL, srv.URL
	t.Cleanup(func() { githubAPI, githubEnvois = ancien, envois; srv.Close() })
	if err := os.MkdirAll(dossierConnexionGH(), 0o700); err != nil {
		t.Fatal(err)
	}
	ecrireFichier(t, fichierAccesGH(), `{"jeton":"temoin_`+strings.Repeat("a", 30)+`","login":"moi","le":"x"}`, 0o600)
	b.git("init", "-q")
	b.git("config", "user.name", "t")
	b.git("config", "user.email", "t@example.invalid")
	b.git("config", "commit.gpgsign", "false")
	if err := os.MkdirAll(filepath.Join(b.projet, ".athanor"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.projet, _ = cheminProjetGH(b.projet)
	b.d = dossierGH(b.projet)
	if err := os.MkdirAll(b.d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ecrireReglagesGH(b.d, reglagesGH{Depot: "moi/app", Branche: "main", Auto: true, Connexion: true, Versions: choix}); err != nil {
		t.Fatal(err)
	}
	return b
}

func (b *bancVersion) git(args ...string) string {
	b.t.Helper()
	out, err := gitSortie(b.projet, args...)
	if err != nil {
		b.t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(out)
}

// pousser: a commit with these files, on the fake GitHub.
func (b *bancVersion) pousser(etatCI string, fichiers map[string]string) string {
	b.t.Helper()
	b.appels++
	ecrireFichier(b.t, filepath.Join(b.projet, "a.txt"), fmt.Sprint(b.appels), 0o644)
	for f, c := range fichiers {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(b.projet, f)), 0o755)
		ecrireFichier(b.t, filepath.Join(b.projet, f), c, 0o644)
	}
	b.git("add", "-A", "--", ":!.athanor")
	b.git("commit", "-q", "-m", "x")
	sha := b.git("rev-parse", "HEAD")
	ecrireCIGH(b.d, ciGH{Sha: sha, Depot: "moi/app", Pousse: "2026-01-01T00:00:00Z", Etat: etatCI})
	return sha
}

func (b *bancVersion) demander(version, notes string) {
	ecrireFichier(b.t, filepath.Join(b.projet, ".athanor", fichierVersion), "version: "+version+"\n\n"+notes+"\n", 0o644)
}

func (b *bancVersion) suivre(etat string) versionGH {
	b.t.Helper()
	v, _ := suivreVersionGH(b.projet)
	if v.Etat != etat {
		b.t.Fatalf("state %q (%s), want %q: %+v", v.Etat, v.Raison, etat, v)
	}
	return v
}

func (b *bancVersion) a(f string) bool { return existeGH(filepath.Join(b.projet, ".athanor", f)) }

func (b *bancVersion) repondre(w http.ResponseWriter, r *http.Request) {
	if b.refus != 0 && r.Method != "GET" {
		w.WriteHeader(b.refus)
		return
	}
	var corps map[string]any
	c, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(c, &corps)
	p := strings.TrimPrefix(r.URL.Path, "/repos/moi/app")
	switch {
	case p == "/actions/runs" && b.refusLire:
		w.WriteHeader(403)
	case p == "/actions/runs":
		fmt.Fprint(w, b.runs)
	case strings.HasSuffix(p, "/runs/9/jobs"): // no credit: no step ran
		fmt.Fprint(w, `{"jobs":[{"id":2,"name":"Build","conclusion":"failure","steps":[]}]}`)
	case strings.HasSuffix(p, "/jobs"):
		fmt.Fprint(w, `{"jobs":[{"id":1,"name":"Build","conclusion":"failure","steps":[{"name":"Pack","conclusion":"failure"}]}]}`)
	case p == "/git/matching-refs/tags/":
		l := []map[string]any{}
		for n, s := range b.tags {
			l = append(l, map[string]any{"ref": "refs/tags/" + n, "object": map[string]string{"sha": s}})
		}
		_ = json.NewEncoder(w).Encode(l)
	case p == "/git/refs" && r.Method == "POST":
		b.tags[strings.TrimPrefix(corps["ref"].(string), "refs/tags/")] = corps["sha"].(string)
		w.WriteHeader(201)
	case strings.HasPrefix(p, "/git/refs/tags/") && r.Method == "DELETE":
		delete(b.tags, strings.TrimPrefix(p, "/git/refs/tags/"))
		w.WriteHeader(204)
	case strings.HasPrefix(p, "/releases/tags/"):
		if x, ok := b.releases[strings.TrimPrefix(p, "/releases/tags/")]; ok && x["draft"] != true {
			_ = json.NewEncoder(w).Encode(x)
			return
		}
		http.NotFound(w, r)
	case strings.HasSuffix(p, "/assets") && r.Method == "POST":
		nom := r.URL.Query().Get("name")
		if nom == b.couper {
			w.WriteHeader(502)
			return
		}
		for _, x := range b.releases {
			if fmt.Sprint(x["id"]) == strings.Split(p, "/")[2] {
				l, _ := x["assets"].([]any)
				x["assets"], b.recus[nom] = append(l, map[string]any{"name": nom, "state": "uploaded"}), string(c)+fmt.Sprint(" draft:", x["draft"])
				w.WriteHeader(201)
			}
		}
	case strings.HasPrefix(p, "/releases/") && r.Method == "DELETE":
		for n, x := range b.releases {
			if fmt.Sprint(x["id"]) == strings.TrimPrefix(p, "/releases/") {
				delete(b.releases, n)
			}
		}
		w.WriteHeader(204)
	case strings.HasPrefix(p, "/releases/"):
		for _, x := range b.releases {
			if fmt.Sprint(x["id"]) == strings.TrimPrefix(p, "/releases/") {
				for k, v := range corps {
					x[k] = v
				}
				_ = json.NewEncoder(w).Encode(x)
				return
			}
		}
		http.NotFound(w, r)
	case p == "/releases" && r.Method == "GET":
		l := []any{}
		_ = json.Unmarshal([]byte(b.anciennes), &l)
		for _, x := range b.releases {
			l = append(l, x)
		}
		_ = json.NewEncoder(w).Encode(l)
	case p == "/releases" && r.Method == "POST":
		tag := corps["tag_name"].(string)
		if corps["draft"] != true {
			b.tags[tag] = corps["target_commitish"].(string)
		}
		corps["html_url"], corps["id"] = "https://github.com/moi/app/releases/tag/"+tag, 100+len(b.releases)
		b.releases[tag] = corps
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(corps)
	default:
		http.NotFound(w, r)
	}
}

// TestVersionAutomatique: prepared by Claude, published once pushed and checked; the next number, never the same one.
func TestVersionAutomatique(t *testing.T) {
	b := nouveauBancVersion(t, "auto")
	b.pousser("ok", nil)
	b.git("commit", "-q", "--allow-empty", "-m", "not pushed yet")
	b.demander("0.1.0", "First version.")
	if v, _ := suivreVersionGH(b.projet); v.Etat != "" || !b.a(fichierVersion) {
		t.Fatalf("taken before its commit is on GitHub: %+v", v)
	}
	sha := b.pousser("en_cours", nil)
	b.runs = `{"workflow_runs":[{"id":7,"name":"CI","status":"in_progress"}]}`
	b.suivre("ci")
	if len(b.tags) != 0 || b.a(fichierVersion) {
		t.Fatal("published before the CI, or the request left there")
	}
	b.runs = `{"workflow_runs":[{"id":7,"name":"CI","status":"completed","conclusion":"success"}]}`
	v := b.suivre("publiee")
	r := b.releases["v0.1.0"]
	if b.tags["v0.1.0"] != sha || r["body"] != "First version." || r["prerelease"] != true || v.URL == "" || v.Derniere != "0.1.0" {
		t.Fatalf("release: %+v, version %+v", r, v)
	}
	if !strings.Contains(consigneVersions(b.projet), "Last version published: 0.1.0") {
		t.Fatal("the pilot is not told the last number")
	}

	// the same number again, then a number under it: refused, back to Claude with the reason; then the next one
	for _, n := range []string{"0.1.0", "0.0.9"} {
		b.pousser("aucune", nil)
		b.demander(n, "Again.")
		b.suivre("echec")
		if c, _ := os.ReadFile(filepath.Join(b.projet, ".athanor", fichierVersionKO)); !strings.Contains(string(c), "already published") {
			t.Fatalf("the reason: %s", c)
		}
	}
	b.pousser("aucune", nil)
	b.demander("1.0.0", "Delivered.")
	if b.suivre("publiee"); b.releases["v1.0.0"]["prerelease"] != false || b.a(fichierVersionKO) {
		t.Fatal("1.0.0 is a full release, and what failed before is closed")
	}
	// the pages keep every version that came out, the newest first, also while another one is prepared
	b.pousser("en_cours", nil)
	b.runs = `{"workflow_runs":[{"id":7,"name":"CI","status":"in_progress"}]}`
	b.demander("1.1.0", "Next.")
	b.suivre("ci")
	var g SuiviGitHub
	c, _ := os.ReadFile(filepath.Join(b.projet, ".athanor", "github.json"))
	if json.Unmarshal(c, &g) != nil || g.Versions != "auto" || g.Version == nil || len(g.Version.Publiees) != 2 || g.Version.Publiees[0].Version != "1.0.0" || !strings.HasSuffix(g.Version.Publiees[1].URL, "/v0.1.0") {
		t.Fatalf("%s", c)
	}
}

// TestVersionDemandee: the owner publishes with the notes they corrected, or refuses; no credit, no access: they decide.
func TestVersionDemandee(t *testing.T) {
	b := nouveauBancVersion(t, "ask")
	b.pousser("ok", nil)
	b.demander("0.1.0", "Written by Claude.")
	b.suivre("attente")
	b.suivre("attente")
	if len(b.releases) != 0 {
		t.Fatal("published without the owner")
	}
	if a := attenteVersion(&versionGH{Version: "0.1.0", Etat: "attente"}); a == nil || a.Page != "#livraison" {
		t.Fatal("the bell does not say it waits")
	}
	if err := deciderVersionGH(b.projet, true, "token = ghp_"+strings.Repeat("a1B2", 9)); err == nil {
		t.Fatal("a secret in the notes was accepted")
	}
	if err := deciderVersionGH(b.projet, true, "Corrected."); err != nil {
		t.Fatal(err)
	}
	if b.suivre("publiee"); b.releases["v0.1.0"]["body"] != "Corrected." {
		t.Fatalf("notes: %v", b.releases["v0.1.0"])
	}

	b.pousser("ok", nil)
	b.demander("0.2.0", "x")
	b.suivre("attente")
	if err := deciderVersionGH(b.projet, false, ""); err != nil {
		t.Fatal(err)
	}
	if b.suivre("refusee"); len(b.releases) != 1 || deciderVersionGH(b.projet, true, "") == nil {
		t.Fatal("a refused version came out")
	}

	// automatic, but GitHub started no check (no credit), then no right to write: the owner is asked
	r, _ := lireReglagesGH(b.d)
	r.Versions = "auto"
	_ = ecrireReglagesGH(b.d, r)
	b.pousser("refus", nil)
	b.demander("0.3.0", "x")
	if v := b.suivre("attente"); v.Raison != "credit" {
		t.Fatalf("%+v", v)
	}
	_ = deciderVersionGH(b.projet, true, "")
	b.refus = 403
	if v := b.suivre("attente"); v.Raison != "acces" || v.Accord {
		t.Fatalf("%+v", v)
	}
	b.refus = 503 // GitHub down: the owner's yes is kept, tried again
	_ = deciderVersionGH(b.projet, true, "")
	if v := b.suivre("attente"); !v.Accord {
		t.Fatalf("%+v", v)
	}
	b.refus = 0
	b.suivre("publiee")
}

// TestVersionConstruite: a workflow of the tag builds first; it fails: the tag goes, Claude corrects, the same number
// again; three times in a row: the owner. A release already public is never replaced.
func TestVersionConstruite(t *testing.T) {
	b := nouveauBancVersion(t, "auto")
	const wf = "on:\n  push:\n    tags: ['v*']\n"
	run := func(tag, fin string) {
		b.runs = `{"workflow_runs":[{"id":1,"name":"CI","status":"completed","conclusion":"success","head_branch":"main"},{"id":7,"name":"Release","status":"completed","conclusion":"` + fin + `","head_branch":"` + tag + `"}]}`
	}
	for i := 1; i <= maxEchecsVersion; i++ {
		b.pousser("ok", map[string]string{".github/workflows/release.yml": wf})
		b.demander("0.1.0", "x")
		b.runs = `{"workflow_runs":[{"id":7,"name":"Release","status":"queued","head_branch":"v0.1.0"}]}`
		if b.suivre("construction"); b.tags["v0.1.0"] == "" || len(b.releases) != 0 {
			t.Fatal("the tag first, the release only once it is built")
		}
		run("v0.1.0", "failure")
		if i < maxEchecsVersion {
			b.suivre("echec")
			c, _ := os.ReadFile(filepath.Join(b.projet, ".athanor", fichierVersionKO))
			if !strings.Contains(string(c), "Failed step: Pack") {
				t.Fatalf("Claude is not told what failed: %s", c)
			}
			_ = os.Remove(filepath.Join(b.projet, ".athanor", fichierVersionKO))
		} else if v := b.suivre("arret"); v.Raison != "echecs" || b.a(fichierVersionKO) {
			t.Fatalf("%+v", v)
		}
		if len(b.tags) != 0 {
			t.Fatal("the tag of a failed build stays")
		}
	}
	if err := deciderVersionGH(b.projet, true, ""); err != nil || !b.a(fichierVersionKO) {
		t.Fatalf("Try again does not go back to Claude: %v", err)
	}
	b.pousser("ok", nil)
	b.demander("0.1.0", "Built.")
	run("v0.1.0", "success")
	if b.suivre("publiee"); b.releases["v0.1.0"]["body"] != "Built." {
		t.Fatal("not published after its build")
	}
	// its workflow made the release, with notes of GitHub's own: the project's take their place
	b.pousser("ok", nil)
	b.demander("0.1.1", "Corrected.")
	run("v0.1.1", "success")
	b.releases["v0.1.1"] = map[string]any{"id": 5, "html_url": "u", "body": "Full Changelog: ...", "prerelease": false}
	if b.suivre("publiee"); b.releases["v0.1.1"]["body"] != "Corrected." || b.releases["v0.1.1"]["prerelease"] != true {
		t.Fatalf("%+v", b.releases["v0.1.1"])
	}
	// its workflow published, then failed: the version stays, the next number corrects it
	b.pousser("ok", nil)
	b.demander("0.2.0", "x")
	run("v0.2.0", "failure")
	b.releases["v0.2.0"] = map[string]any{"id": 2, "html_url": "u", "body": "x"}
	if v := b.suivre("echec"); v.Derniere != "0.2.0" || b.tags["v0.2.0"] == "" {
		t.Fatalf("%+v %v", v, b.tags)
	}
}

// TestVersionConstruiteSansAcces: the build cannot be read, then GitHub has no credit to run it: the owner's yes always
// leads somewhere.
func TestVersionConstruiteSansAcces(t *testing.T) {
	b := nouveauBancVersion(t, "auto")
	b.pousser("ok", map[string]string{".github/workflows/release.yml": "on:\n  push:\n    tags: ['v*']\n"})
	b.demander("0.1.0", "x")
	b.refusLire = true
	if v := b.suivre("attente"); v.Raison != "acces" || b.tags["v0.1.0"] == "" {
		t.Fatalf("%+v %v", v, b.tags)
	}
	b.refusLire = false
	b.runs = `{"workflow_runs":[{"id":9,"name":"Release","status":"completed","conclusion":"failure","head_branch":"v0.1.0"}]}`
	_ = deciderVersionGH(b.projet, true, "")
	if v := b.suivre("arret"); v.Raison != "credit" || len(b.tags) != 0 {
		t.Fatalf("%+v %v", v, b.tags)
	}
	_ = deciderVersionGH(b.projet, true, "")
	if b.suivre("publiee"); b.releases["v0.1.0"] == nil {
		t.Fatal("not published")
	}
}

// TestConsigneVersions: what the pilot is told follows the setting at each cycle: versions, none, nothing when unlinked.
func TestConsigneVersions(t *testing.T) {
	b := nouveauBancVersion(t, "")
	if c := consigneVersions(b.projet); !strings.Contains(c, "wants no versions") {
		t.Fatalf("off: %q", c)
	}
	b.pousser("ok", nil)
	b.demander("0.1.0", "Asked in a note.")
	b.suivre("attente") // off, but asked for: the owner confirms it
	var w strings.Builder
	if reglageGH("releases", []string{b.projet, "auto"}, &w) != 0 || !strings.Contains(consigneVersions(b.projet), "publishes versions") {
		t.Fatal("on: the pilot is not told")
	}
	if !strings.Contains(consigneVersions(b.projet), ".athanor/guides/RELEASES.md") || !existeGH("../template/guides/RELEASES.md") {
		t.Fatal("the guide of the builds")
	}
	if reglageGH("releases", []string{b.projet, "often"}, &w) != 2 || reglageGH("releases", []string{b.projet, "never"}, &w) != 0 {
		t.Fatal("setting")
	}
	if r, _ := lireReglagesGH(b.d); r.Versions != "" {
		t.Fatal("never")
	}
	_ = os.Remove(b.d + "/reglages")
	if consigneVersions(b.projet) != "" {
		t.Fatal("not linked")
	}
}

// TestVersionDue: a stage or a delivery without its version is said once, never in a loop.
func TestVersionDue(t *testing.T) {
	b := nouveauBancVersion(t, "auto")
	b.pousser("ok", nil)
	p := &pilote{projet: b.projet, etat: filepath.Join(b.projet, ".athanor"), prive: t.TempDir()}
	plan := func(s string) { ecrireFichier(t, filepath.Join(p.etat, "PLAN.md"), "- [x] M1: a\n"+s, 0o644) }
	plan("- [ ] S2: Stage 2/3 — b. Goal: c\n- [ ] S3: Stage 3/3 — d. Goal: e\n")
	if p.versionDue(false) || p.versionDue(false) {
		t.Fatal("due in the first stage")
	}
	plan("- [x] S2: Stage 2/3 — b. Goal: c\n- [ ] M2: f\n- [ ] S3: Stage 3/3 — d. Goal: e\n")
	if !p.versionDue(false) || !b.a(fichierVersionDu) || p.versionDue(false) {
		t.Fatal("the stage that ended has no version, said once")
	}
	n := 0
	for i := 0; i < 5; i++ {
		if p.versionDue(true) {
			n++
		}
		b.pousser("ok", nil)
	}
	if n != maxRappelsVersion {
		t.Fatalf("a delivery reopened %d times", n)
	}
}

// TestVersionPrevue: "Release: X.Y.Z" at the end of a milestone's line is its planned version; once done, it is due.
func TestVersionPrevue(t *testing.T) {
	const m = "- [x] M4: Accounts — Files: a.js. Depends on: M1. Acceptance: signing in works. Release: 0.2.0"
	j := analyserPlan(m + ".\n- [ ] S3: Stage 3/3 — d. Goal: e. Release: 0.3.0\n- [ ] M5: Release: 1.0.0 is written somewhere here\n")
	if j[0].Version != "0.2.0" || j[0].Acceptation != "signing in works." || j[0].Complet != m[6:]+"." || j[1].Version != "" || j[2].Version != "" {
		t.Fatalf("%+v", j)
	}
	b := nouveauBancVersion(t, "auto")
	b.pousser("ok", nil)
	p := &pilote{projet: b.projet, etat: filepath.Join(b.projet, ".athanor"), prive: t.TempDir()}
	f := filepath.Join(p.etat, "PLAN.md")
	ecrireFichier(t, f, strings.Replace(m, "[x]", "[ ]", 1)+"\n", 0o644)
	if p.versionDue(false) {
		t.Fatal("due before its milestone is done")
	}
	ecrireFichier(t, f, m+"\n", 0o644)
	if !p.versionDue(false) || p.versionDue(false) {
		t.Fatal("a marked milestone is done: said once")
	}
	if c, _ := os.ReadFile(filepath.Join(p.etat, fichierVersionDu)); !strings.Contains(string(c), "Release: 0.2.0") {
		t.Fatalf("%s", c)
	}
	var w strings.Builder
	if reglageGH("releases", []string{b.projet, "never"}, &w) != 0 || b.a(fichierVersionDu) {
		t.Fatal("switched off, a version is still owed")
	}
	// its version is out, and its milestone left the plan (archived): nothing is due
	_ = reglageGH("releases", []string{b.projet, "auto"}, &w)
	b.demander("0.2.0", "x")
	b.suivre("publiee")
	b.pousser("ok", nil)
	ecrireFichier(t, f, "- [x] S2: Stage 2/3 — b. Goal: c\n- [ ] M6: f\n- [ ] S3: Stage 3/3 — d. Goal: e\n", 0o644)
	if p.versionDue(false) {
		t.Fatal("due again")
	}
}

// TestNoteVersions: switching the releases on or off leaves a note when there is a plan; one not read yet is taken back.
func TestNoteVersions(t *testing.T) {
	s := &Serveur{}
	s.config.Langue = "fr"
	p := Projet{Nom: "x", Dossier: t.TempDir()}
	if err := os.MkdirAll(p.Atelier(), 0o755); err != nil {
		t.Fatal(err)
	}
	const demande = "# x\n\nUn site.\n"
	ecrireFichier(t, p.Demande(), demande, 0o644)
	notes := func() []Remarque { b, _ := os.ReadFile(p.Demande()); return p.remarquesDe(string(b)) }
	if s.noterVersions(p, true) || len(notes()) != 0 {
		t.Fatal("no plan yet: it is written with them")
	}
	ecrireFichier(t, p.Plan(), "- [ ] M1: a\n", 0o644)
	if !s.noterVersions(p, true) || len(notes()) != 1 || !notes()[0].Auto || notes()[0].Etat != "attente" {
		t.Fatalf("%+v", notes())
	}
	if s.noterVersions(p, false) || len(notes()) != 0 {
		t.Fatal("not read yet: taken back, no second note")
	}
	if b, _ := os.ReadFile(p.Demande()); string(b) != demande {
		t.Fatalf("the request changed: %q", b)
	}
	// read by a cycle: switched off, a new note says so; switched on again before it is read, that one is taken back
	s.noterVersions(p, true)
	if err := avecNotes(p, func(d string, l []noteDemande, reg *registreNotes) (string, error) {
		reg.Notes[l[0].id] = noteSuivie{Etat: "lue", Vue: true}
		return d, nil
	}); err != nil {
		t.Fatal(err)
	}
	if !s.noterVersions(p, false) || len(notes()) != 2 || notes()[0].Texte != libelle("fr", "releases_non") {
		t.Fatalf("%+v", notes())
	}
	if s.noterVersions(p, true) || len(notes()) != 1 || notes()[0].Etat != "lue" {
		t.Fatalf("%+v", notes())
	}
}

func TestVersionSuperieure(t *testing.T) {
	for _, x := range []struct {
		a, b string
		oui  bool
	}{{"1.0.0", "0.9.9", true}, {"0.10.0", "0.9.0", true}, {"1.0.0", "1.0.0-rc.1", true}, {"1.0.0-rc.1", "1.0.0", false}, {"1.0.0", "1.0.0", false}} {
		if versionSuperieure(x.a, x.b) != x.oui {
			t.Errorf("%s > %s", x.a, x.b)
		}
	}
	for _, x := range []string{"0.1.0\n", "version: 1.2\n\nx", "version: 1.2.3\n", "hello\n\nx"} {
		if _, _, err := lireDemandeVersion(x); err == nil {
			t.Errorf("accepted: %q", x)
		}
	}
	if v, n, err := lireDemandeVersion("**Version: v1.2.3**\r\n\r\n- a\r\n- b\r\n"); err != nil || v != "1.2.3" || n != "- a\n- b" {
		t.Errorf("%q %q %v", v, n, err)
	}
}

// TestVersionCommeAvant: a project that already had releases keeps their title, their language and their files.
func TestVersionCommeAvant(t *testing.T) {
	b := nouveauBancVersion(t, "auto")
	b.anciennes = `[{"tag_name":"v1.18.0","name":"draft","draft":true},{"tag_name":"v1.17.0","name":"1.17.0","body":"Nouveau","assets":[]},
		{"tag_name":"v1.16.0","name":"Pixel 1.16.0","body":"## What's new","assets":[{"name":"Pixel-Setup-1.16.0.exe"}]}]`
	if err := ecrireVersionGH(b.d, versionGH{Version: "1.17.0", Sha: strings.Repeat("a", 40), Etat: "publiee", Derniere: "1.17.0", CI: ciGH{Depot: "moi/app"}, Publiees: []versionPubliee{{Version: "1.17.0"}}}); err != nil {
		t.Fatal(err)
	}
	ko := func() string {
		c, _ := os.ReadFile(filepath.Join(b.projet, ".athanor", fichierVersionKO))
		return string(c)
	}

	// nothing builds its .exe: not published, Claude is told; then without it on purpose, under the title asked for
	b.pousser("ok", nil)
	b.demander("1.17.1", "Fixed.")
	if b.suivre("echec"); len(b.releases)+len(b.tags) != 0 || !strings.Contains(ko(), "Pixel-Setup-1.16.0.exe") {
		t.Fatalf("published without its files: %v %s", b.releases, ko())
	}
	if c := consigneVersions(b.projet); !strings.Contains(c, "`Pixel 1.16.0`") || !strings.Contains(c, "## What's new") || strings.Contains(c, "Nouveau") {
		t.Fatalf("Claude is not shown the owner's last release: %s", c)
	}
	b.pousser("ok", nil)
	b.demander("1.17.1", "title: The small one\nfiles: none\n\nFixed.")
	if b.suivre("publiee"); b.releases["v1.17.1"]["name"] != "The small one" || b.releases["v1.17.1"]["body"] != "Fixed." {
		t.Fatalf("%v", b.releases)
	}

	// built by the project's workflow: the title of before; its .exe missing, the next number corrects it
	vieillir := func() {
		v, _ := lireVersionGH(b.d)
		v.CI.Pousse = "2026-01-01T00:00:00Z"
		_ = ecrireVersionGH(b.d, v)
	}
	b.runs = `{"workflow_runs":[{"id":7,"name":"Release","head_branch":"v1.18.0","status":"in_progress"}]}`
	b.pousser("ok", map[string]string{".github/workflows/release.yml": "on:\n  push:\n    tags: ['v*']\n"})
	b.demander("1.18.0", "New.")
	b.suivre("construction")
	b.releases["v1.18.0"] = map[string]any{"id": 5, "name": "v1.18.0", "html_url": "x", "assets": []any{}}
	b.runs = `{"workflow_runs":[{"id":7,"name":"Release","head_branch":"v1.18.0","status":"completed","conclusion":"success"}]}`
	b.suivre("construction") // another workflow may still attach it
	vieillir()
	if v := b.suivre("echec"); b.releases["v1.18.0"]["name"] != "Pixel 1.18.0" || v.Echecs != 1 || v.Derniere != "1.18.0" || !strings.Contains(ko(), "next number") {
		t.Fatalf("%+v %v %s", v, b.releases["v1.18.0"], ko())
	}
	b.pousser("ok", nil)
	b.demander("1.18.1", "With its installer.")
	b.runs = `{"workflow_runs":[{"id":8,"name":"Release","head_branch":"v1.18.1","status":"in_progress"}]}`
	b.suivre("construction")
	b.releases["v1.18.1"] = map[string]any{"id": 6, "name": "v1.18.1", "html_url": "x", "assets": []any{map[string]any{"name": "Pixel-1.18.1.exe"}}}
	b.runs = `{"workflow_runs":[{"id":8,"name":"Release","head_branch":"v1.18.1","status":"completed","conclusion":"success"}]}`
	if v := b.suivre("publiee"); v.Echecs != 0 || b.releases["v1.18.1"]["name"] != "Pixel 1.18.1" || b.a(fichierVersionKO) {
		t.Fatalf("%+v %v", v, b.releases["v1.18.1"])
	}
}

// The files built on this computer: checked, copied when the version is prepared, on the release before it is public.
func TestVersionFichiersDuPC(t *testing.T) {
	b := nouveauBancVersion(t, "auto")
	b.anciennes = `[{"tag_name":"v1.17.0","name":"1.17.0","body":"Bare","assets":[{"name":"Other-1.17.0.exe"}]},
		{"tag_name":"v1.16.0","name":"Pixel 1.16.0","body":"` + strings.Repeat("a", 3000) + `## SHA-256","assets":[{"name":"Pixel-1.16.0-x64.exe"},{"name":"latest.yml"}]}]`
	if err := ecrireVersionGH(b.d, versionGH{Version: "1.17.0", Sha: strings.Repeat("a", 40), Etat: "publiee", Derniere: "1.17.0", CI: ciGH{Depot: "moi/app"}, Publiees: []versionPubliee{{Version: "1.17.0"}}}); err != nil {
		t.Fatal(err)
	}
	livrable := filepath.Join(b.projet, ".athanor", "deliverable")
	_ = os.MkdirAll(livrable, 0o755)
	for f, c := range map[string]string{"Pixel-1.18.0-x64.exe": "MZ new", "latest.yml": "version: 1.18.0", "Setup.exe": "MZ", "server.key": "x", "vide.exe": "", "conf.yml": "k: ghp_" + strings.Repeat("a1B2", 9)} {
		ecrireFichier(t, filepath.Join(livrable, f), c, 0o644)
	}
	ecrireFichier(t, filepath.Join(b.projet, ".athanor", "LOG.md"), "log", 0o644)
	const bons = "files: .athanor/deliverable/Pixel-1.18.0-x64.exe, `.athanor\\deliverable\\latest.yml`\n\n"
	for corps, veut := range map[string]string{
		"files: .athanor/deliverable/Setup.exe, .athanor/deliverable/latest.yml\n\nNew.": "Pixel-1.18.0-x64.exe", // another name
		"files: .athanor/deliverable/server.key\n\nNew.":                                 "private key",
		"files: .athanor/deliverable/conf.yml\n\nNew.":                                   "GitHub token",
		"files: .athanor/deliverable/vide.exe\n\nNew.":                                   "is empty",
		"files: .athanor/LOG.md\n\nNew.":                                                 "not a file to publish",
		"files: ../elsewhere.exe\n\nNew.":                                                "cannot be read",
		bons + "New.\n\nPixel-1.18.0-x64.exe: " + strings.Repeat("0", 64):                "SHA-256",
	} {
		v, _ := lireVersionGH(b.d)
		v.Echecs = 0
		_ = ecrireVersionGH(b.d, v)
		b.pousser("ok", nil)
		b.demander("1.18.0", corps)
		b.suivre("echec")
		if c, _ := os.ReadFile(filepath.Join(b.projet, ".athanor", fichierVersionKO)); !strings.Contains(string(c), veut) || len(b.releases) != 0 {
			t.Errorf("%q: %s", corps, c)
		}
	}
	if c := consigneVersions(b.projet); !strings.Contains(c, "`Pixel 1.16.0`") || !strings.Contains(c, "[…]") || !strings.Contains(c, "## SHA-256") {
		t.Fatalf("the model: its two ends: %s", c)
	}

	// GitHub cuts the second file: a draft nobody sees, then it goes on from there, with the files as they were prepared
	b.couper = "latest.yml"
	b.pousser("ok", nil)
	b.demander("1.18.0", bons+"New.")
	if v := b.suivre("attente"); v.Brouillon == 0 || b.releases["v1.18.0"]["draft"] != true {
		t.Fatalf("%+v %v", v, b.releases)
	}
	ecrireFichier(t, filepath.Join(livrable, "latest.yml"), "changed since", 0o644)
	b.couper = ""
	v := b.suivre("publiee")
	if r := b.releases["v1.18.0"]; r["draft"] != false || r["name"] != "Pixel 1.18.0" || len(r["assets"].([]any)) != 2 || b.recus["latest.yml"] != "version: 1.18.0 draft:true" || b.recus["Pixel-1.18.0-x64.exe"] != "MZ new draft:true" {
		t.Fatalf("%v %v", r, b.recus)
	}
	if v.Brouillon != 0 || existeGH(dossierFichiersGH(b.d)) {
		t.Fatal("the copies stay")
	}

	// the project's workflow makes a release with its text only (as a draft here): the files join it
	b.runs = `{"workflow_runs":[{"id":7,"name":"Release","head_branch":"v1.18.1","status":"completed","conclusion":"success"}]}`
	b.releases["v1.18.1"] = map[string]any{"id": 5, "tag_name": "v1.18.1", "name": "v1.18.1", "draft": true, "html_url": "x", "assets": []any{map[string]any{"name": "app.zip"}}, "body": "By the workflow\n" + strings.Repeat("c", 64) + "  app.zip"}
	b.pousser("ok", map[string]string{".github/workflows/release.yml": "on:\n  push:\n    tags: ['v*']\n"})
	b.demander("1.18.1", "files: new, .athanor/deliverable/Setup.exe\n\nFixed.")
	b.suivre("publiee")
	if r := b.releases["v1.18.1"]; r["draft"] != false || len(r["assets"].([]any)) != 2 || !strings.HasPrefix(r["body"].(string), "Fixed.") || !strings.Contains(r["body"].(string), strings.Repeat("c", 64)+"  app.zip") || strings.Contains(r["body"].(string), "By the workflow") {
		t.Fatalf("%v", r)
	}
}
