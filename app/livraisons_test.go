package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const rapportEssai1 = "# Final report\nSTATUS: DONE\n\n## In short\nA small app.\n\n## How to launch and test\n```\nnpm install && npm run dev\n## not a heading\n```\n\n" +
	"## What was built\n- The core\n- Saves\n\n## Deviations from the request and why\n- None that matters\n\n## Known limits and remaining bugs\n- Slow on big files\n- No dark mode\n\n" +
	"## Important decisions\n- Go\n\n## Figures (milestones, tests, commits, duration)\n- Milestones: 1\n- Tests: 41/41 passing\n\n## Ideas for later\n- Export\n"

// depotLivraisonEssai: a delivered project in its own git repository (.athanor left out, as Athanor does).
func depotLivraisonEssai(t *testing.T) Projet {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git missing")
	}
	conf := filepath.Join(t.TempDir(), "gitconfig")
	ecrireEssai(t, conf, "")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", conf)
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "t")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "t@example.invalid")
	}
	p := projetLivreEssai(t)
	gitEssai(t, p.Dossier, "init", "-q", "-b", "main")
	ecrireEssai(t, filepath.Join(p.Dossier, ".git", "info", "exclude"), ".athanor/\n")
	ecrireEssai(t, filepath.Join(p.Dossier, "app.txt"), "v1\n")
	gitEssai(t, p.Dossier, "add", "-A")
	gitEssai(t, p.Dossier, "commit", "-qm", "M1: core")
	ecrireEssai(t, filepath.Join(p.Atelier(), "FINAL_REPORT.md"), rapportEssai1)
	return p
}

// Each delivery kept once, with its date, its commit, its milestones and its figures; what reopened it and what was
// done since attached to the next one; nothing written in the project's repository.
func TestLivraisonsGardees(t *testing.T) {
	p := depotLivraisonEssai(t)
	d := p.Dossier
	if !archiverLivraison(d, 3600, time.Now(), false) || archiverLivraison(d, 3600, time.Now(), false) {
		t.Fatal("the delivery is kept once")
	}
	l := lireLivraisons(d)
	if len(l) != 1 || l[0].N != 1 || l[0].Commit != gitEssai(t, d, "rev-parse", "HEAD") || l[0].Commits != 1 || len(l[0].Jalons) != 1 || l[0].Tests != "41 / 41" || l[0].Travail != 3600 || l[0].Raison != nil || l[0].Depuis != nil {
		t.Fatalf("delivery 1: %+v", l)
	}
	if lire(t, filepath.Join(dossierLivraisons(d), "1.md")) != rapportEssai1 || gitEssai(t, d, "status", "--porcelain") != "" {
		t.Fatal("the report's copy, out of the repository")
	}

	// a note reopens it: why is kept for the next delivery (the note's text, not its date nor the help line)
	noterLivraison(d)
	pl := &pilote{projet: d, etat: p.Atelier(), prive: t.TempDir()}
	_ = p.AjouterRemarque("Add a dark mode", "## Notes", "(notes)")
	if !pl.rouvrirApresLivraison() {
		t.Fatal("the note did not reopen it")
	}
	if archiverLivraison(d, 3600, time.Now(), false) {
		t.Fatal("a reopened report is not a delivery")
	}
	var r Reouverture
	lireJSONFichier(fichierReouverture(d), &r)
	if r.Le == "" || !slices.Equal(r.Ajouts, []string{"Add a dark mode"}) || r.Modifiee {
		t.Fatalf("why it was reopened: %+v", r)
	}

	// delivered again: a milestone, a commit, a new item in what was built
	plan := filepath.Join(p.Atelier(), "PLAN.md")
	ecrireEssai(t, plan, strings.Replace(lire(t, plan), "- [ ] Resume", "- [x] Resume", 1)+"- [x] M2 : Dark mode\n")
	ecrireEssai(t, filepath.Join(d, "dark.css"), "body{}\n")
	gitEssai(t, d, "add", "-A")
	gitEssai(t, d, "commit", "-qm", "M2: dark mode")
	ecrireEssai(t, filepath.Join(p.Atelier(), "FINAL_REPORT.md"), strings.Replace(rapportEssai1, "- Saves\n", "- Saves.\n- Dark mode\n", 1))
	if !archiverLivraison(d, 5400, time.Now(), false) || archiverLivraison(d, 5400, time.Now(), false) {
		t.Fatal("delivery 2 is kept once")
	}
	l = lireLivraisons(d)
	x := l[len(l)-1]
	if len(l) != 2 || x.N != 2 || x.Raison == nil || !slices.Equal(x.Raison.Ajouts, []string{"Add a dark mode"}) || x.Depuis == nil || x.Depuis.NbCommits != 1 ||
		!slices.Equal(x.Depuis.Fichiers, []string{"dark.css"}) || len(x.Depuis.Jalons) != 2 || !strings.HasSuffix(x.Depuis.Commits[0], " M2: dark mode") {
		t.Fatalf("delivery 2: %+v %+v", x, x.Depuis)
	}
	if _, err := os.Stat(fichierReouverture(d)); err == nil {
		t.Fatal("the reason stays for the next delivery")
	}
	if lire(t, filepath.Join(dossierLivraisons(d), "1.md")) != rapportEssai1 {
		t.Fatal("delivery 1 overwritten")
	}

	// a queued request reopens it: its name is the reason
	ecrireEssai(t, filepath.Join(p.Atelier(), "queue", "01-pricing.md"), "Add a pricing page.\n")
	if !pl.prochaineDemande() {
		t.Fatal("the queued request")
	}
	r = Reouverture{}
	lireJSONFichier(fichierReouverture(d), &r)
	if !slices.Equal(r.Demandes, []string{"01-pricing"}) || len(r.Ajouts) != 0 {
		t.Fatalf("the request's reason: %+v", r)
	}
}

// The report's sections, whatever the language of its headings; a code block's lines are never headings.
func TestSectionsRapport(t *testing.T) {
	en, autres := sectionsRapportAutres(rapportEssai1)
	if en["bref"] != "A small app." || !strings.Contains(en["lancer"], "npm install") || !strings.Contains(en["lancer"], "## not a heading") || en["construit"] != "- The core\n- Saves" ||
		en["ecarts"] == "" || !strings.Contains(en["limites"], "No dark mode") || en["decisions"] != "- Go" || !strings.Contains(en["chiffres"], "41/41") || en["idees"] != "- Export" || len(autres) != 0 {
		t.Fatalf("English: %q %v", en, autres)
	}
	fr := sectionsRapport("# Rapport final\n**STATUS: DONE**\n\n## En bref\nUne appli.\n\n## Comment lancer et tester\nnpm start\n\n## Ce qui a été construit\n- Le cœur\n\n## Écarts avec la demande et pourquoi\nAucun.\n\n" +
		"## Limites connues et bugs restants\n- Lent\n\n## Décisions importantes\n- Go\n\n## Chiffres (jalons, tests, commits, durée)\n- 12 tests\n\n## Idées pour plus tard\n- Export\n")
	if fr["bref"] != "Une appli." || fr["lancer"] != "npm start" || fr["construit"] != "- Le cœur" || fr["ecarts"] != "Aucun." || fr["limites"] != "- Lent" || fr["decisions"] != "- Go" || fr["idees"] != "- Export" || testsRapport(fr["chiffres"]) != "12" {
		t.Fatalf("French: %q", fr)
	}
	// headings no word recognises take the template's place; one more in the middle is shown apart
	ja, autres := sectionsRapportAutres("# 報告\n\n## 概要\nA\n\n## 起動\nB\n\n## 構築\nC\n\n## スクリーンショット\nS\n\n## Deviations\nD\n")
	if ja["bref"] != "A" || ja["lancer"] != "B" || ja["construit"] != "C" || ja["ecarts"] != "D" || len(autres) != 1 || autres[0].Titre != "スクリーンショット" {
		t.Fatalf("by place: %q %+v", ja, autres)
	}
	for chiffres, tests := range map[string]string{"- Tests: 41/41 passing": "41 / 41", "120 tests pass": "120", "- 48 passing tests": "48", "Tests : 12 / 12 OK": "12 / 12", "Pruebas: 7": "7", "- Milestones: 3": ""} {
		if g := testsRapport(chiffres); g != tests {
			t.Errorf("%q: %q, not %q", chiffres, g, tests)
		}
	}
	if n := pucesNouvelles("- The core\n- Saves", "- The core\n- Saves.\n- Dark mode\n1. Export"); !slices.Equal(n, []string{"Dark mode", "Export"}) {
		t.Fatalf("new items: %q", n)
	}
	if ligneAjoutee("- 2026-12-02 16h30 : Translate into English") != "Translate into English" || ligneAjoutee("(notes)") != "" {
		t.Fatal("a note's line")
	}
}

// The tab: a project delivered before 3.3.7 becomes Livraison 1 (DONE, or reopened since its delivery); a report
// refused before it counted (the fast mode's debt) is no delivery.
func TestApiLivraisons(t *testing.T) {
	p := depotLivraisonEssai(t)
	s := nouveauServeur(Config{Kit: t.TempDir()})
	s.mu.Lock()
	s.config.Projets = []Projet{p}
	s.mu.Unlock()
	lireApi := func() map[string]any {
		r := httptest.NewRequest("GET", "/api/projets/"+p.Nom+"/livraisons", nil)
		r.SetPathValue("nom", p.Nom)
		w := httptest.NewRecorder()
		s.apiLivraisons(w, r)
		var v map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatalf("%v %s", err, w.Body.String())
		}
		return v
	}
	fr := filepath.Join(p.Atelier(), "FINAL_REPORT.md")
	ecrireEssai(t, fr, strings.Replace(rapportEssai1, "STATUS: DONE", "STATUS: REOPENED (the final verification of the fast mode is owed: .athanor/FAST_DEBT)", 1))
	if v := lireApi(); v["detail"] != nil || etatLivraisonsN(p) != 0 {
		t.Fatalf("not delivered: %v", v)
	}
	ecrireEssai(t, filepath.Join(p.DemandesFaites(), ".last-delivery"), "20261128-184000\n")
	ecrireEssai(t, fr, strings.Replace(rapportEssai1, "STATUS: DONE", "STATUS: REOPENED (since the delivery: REQUEST.md changed (a note or an edit))", 1))
	if etatLivraisonsN(p) != 1 {
		t.Fatal("the count before the tab is opened")
	}
	v := lireApi()
	x, _ := v["detail"].(map[string]any)
	ec, _ := v["en_cours"].(map[string]any)
	sections, _ := x["sections"].(map[string]any)
	if len(v["livraisons"].([]any)) != 1 || x["n"] != 1.0 || !strings.HasPrefix(x["le"].(string), "2026-11-28T18:40:00") || x["travail"] != 0.0 || sections["bref"] != "A small app." || strings.Contains(x["rapport"].(string), "STATUS") ||
		ec == nil || ec["n"] != 2.0 || v["livre"] != false {
		t.Fatalf("delivered before 3.3.7, reopened: %v", v)
	}
	if v := lireApi(); len(v["livraisons"].([]any)) != 1 {
		t.Fatal("kept once")
	}
}

func etatLivraisonsN(p Projet) int { n, _ := etatLivraisons(p); return n }

// The report's alerts (3.4.0): a GitHub alert block, a line that starts with an alert word; never a code block's line,
// a label of the decisions, a note or a plain quote. The tab's badge counts them.
func TestAlertesRapport(t *testing.T) {
	r := "# Final report\nSTATUS: DONE\n\n> [!WARNING]\n> The demo key is still in config.js.\n> Remove it before going online.\n\n## How to launch and test\n```\n# ALERT: not this one, a comment\n```\n\n" +
		"## Known limits and remaining bugs\n- **ALERTE :** la sauvegarde échoue au-delà de 2 Go\n- Slow on big files\n- ⚠️ Attention : no backup yet\n\n" +
		"## Important decisions\n- Security: HTTPS only\n- Important: Vite was chosen\n- **IMPORTANT**: the database is reset at each deployment\n- Note: nothing else\n\n> [!NOTE]\n> A note.\n\n> A plain quote, Warning: not an alert\n"
	want := []AlerteRapport{
		{"attention", "The demo key is still in config.js. Remove it before going online.", "> [!WARNING]", ""},
		{"danger", "la sauvegarde échoue au-delà de 2 Go", "- **ALERTE :** la sauvegarde échoue au-delà de 2 Go", "Known limits and remaining bugs"},
		{"attention", "no backup yet", "- ⚠️ Attention : no backup yet", "Known limits and remaining bugs"},
		{"important", "the database is reset at each deployment", "- **IMPORTANT**: the database is reset at each deployment", "Important decisions"},
		{"note", "A note.", "> [!NOTE]", "Important decisions"},
	}
	if l := alertesRapport(r); !slices.Equal(l, want) || alertesAVoir(l) != 4 {
		t.Fatalf("alerts:\n%+v", l)
	}
	p := projetLivreEssai(t)
	ecrireEssai(t, filepath.Join(p.Atelier(), "FINAL_REPORT.md"), r)
	if n, a := etatLivraisons(p); n != 1 || a != 4 {
		t.Fatalf("the badge: %d deliveries, %d alerts", n, a)
	}
	if n, a := etatLivraisons(projetLivreEssai(t)); n != 1 || a != 0 {
		t.Fatalf("no alert: %d %d", n, a)
	}
}

// The deliverable: in the workshop, else at the project's root as older projects keep it, never an empty folder.
func TestDossierLivrable(t *testing.T) {
	d := t.TempDir()
	atelier, racine := filepath.Join(d, ".athanor", "deliverable"), filepath.Join(d, "deliverable")
	if err := os.MkdirAll(atelier, 0o755); err != nil {
		t.Fatal(err)
	}
	if x := dossierLivrable(d); x != "" {
		t.Fatalf("an empty folder: %q", x)
	}
	ecrireEssai(t, filepath.Join(racine, "old.zip"), "x")
	if x := dossierLivrable(d); x != racine {
		t.Fatalf("an older project: %q", x)
	}
	ecrireEssai(t, filepath.Join(atelier, "app.zip"), "x")
	if x := dossierLivrable(d); x != atelier {
		t.Fatalf("the workshop first: %q", x)
	}
}

// The files git follows that name the workshop, the shared workshop and an old deliverable apart.
func TestCitentAtelier(t *testing.T) {
	p := depotLivraisonEssai(t)
	if l := citentAtelier(p.Dossier); l != nil {
		t.Fatalf("a clean project: %q", l)
	}
	for _, f := range []string{"README.md", "tests/un é.txt", "deliverable/a.txt", ".athanor/PLAN.md"} {
		ecrireEssai(t, filepath.Join(p.Dossier, filepath.FromSlash(f)), "bash .athanor/check.sh\n")
	}
	gitEssai(t, p.Dossier, "add", "-A", "-f")
	ecrireEssai(t, filepath.Join(p.Dossier, "untracked.txt"), ".athanor/\n")
	if l := citentAtelier(p.Dossier); !slices.Equal(l, []string{"README.md", "tests/un é.txt"}) {
		t.Fatalf("%q", l)
	}
}

// The instructions: the deliverable in the workshop, its command in the project, the proof from a clone.
func TestConsignesLivrable(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "template", "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"**The project never needs the workshop.**", "`.athanor/deliverable/` (never in git)", "the command that makes it is in the project", "While it fails, the project is not delivered."} {
		if !strings.Contains(string(b), x) {
			t.Errorf("the template misses %q", x)
		}
	}
}
