package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// bancGroupe: a hub with a fake principal lead (chef answers each prompt), fake pilots and a fake GitHub; every
// background step runs at once.
type bancGroupe struct {
	*bancCarteProjet
	t        *testing.T
	chef     func(texte string) string
	demandes []string // the prompts the principal lead got
	arrets   []string
	depots   []string
	liens    []ProjetCarte // what githubProjet was asked, in the same order
}

func nouveauBancGroupe(t *testing.T) *bancGroupe {
	b := &bancGroupe{bancCarteProjet: nouveauBancCarteProjet(t), t: t}
	b.s.mu.Lock()
	b.s.config.ProjetActif = "site"
	b.s.mu.Unlock()
	_ = os.RemoveAll(dossierMissions())
	groupesVol.Lock()
	groupesVol.cles, groupesVol.demarres = nil, nil
	groupesVol.Unlock()
	fond, principal, arret, github, demarrer := enFondGroupe, demanderPrincipal, arreterPiloteProjet, githubProjet, demarrerPiloteProjet
	t.Cleanup(func() {
		enFondGroupe, demanderPrincipal, arreterPiloteProjet, githubProjet, demarrerPiloteProjet = fond, principal, arret, github, demarrer
		_ = os.RemoveAll(dossierMissions())
	})
	enFondGroupe = func(f func()) { f() }
	demanderPrincipal = func(_ *Serveur, texte string, _ []string) (string, error) {
		b.demandes = append(b.demandes, texte)
		return b.chef(texte), nil
	}
	arreterPiloteProjet = func(_ *Serveur, p Projet) error {
		b.arrets = append(b.arrets, p.Nom)
		return os.Remove(filepath.Join(p.Atelier(), "pilot.pid"))
	}
	githubProjet = func(_ *Serveur, p Projet, c ProjetCarte) error {
		b.depots, b.liens = append(b.depots, p.Nom+" "+c.GitHub+" "+c.Depot), append(b.liens, c)
		return nil
	}
	demarrerPiloteProjet = func(s *Serveur, p Projet) (string, error) {
		b.pilotes = append(b.pilotes, p.Nom)
		if m, _ := os.ReadFile(filepath.Join(p.Atelier(), "PLAN.md")); len(m) == 0 {
			ecrireEssai(t, p.Plan(), "# Plan\n\n- [ ] M1 : Core\n")
		}
		_ = os.Remove(filepath.Join(p.Atelier(), "FINAL_REPORT.md"))
		ecrireEssai(t, filepath.Join(p.Atelier(), "pilot.pid"), "1")
		return "Pilot started.", nil
	}
	return b
}

func (b *bancGroupe) appel(methode, chemin string, corps any) (int, map[string]any) {
	b.t.Helper()
	j, _ := json.Marshal(corps)
	r := httptest.NewRequest(methode, chemin, strings.NewReader(string(j)))
	m := strings.Split(strings.TrimPrefix(chemin, "/api/missions"), "/")
	w := httptest.NewRecorder()
	if len(m) > 1 {
		r.SetPathValue("id", m[1])
	}
	switch {
	case methode == "DELETE":
		b.s.apiSupprimerMission(w, r)
	case methode == "GET" && len(m) > 1:
		b.s.apiMission(w, r)
	case methode == "GET":
		b.s.apiMissions(w, r)
	case len(m) > 2 && m[2] == "groupe":
		b.s.apiGroupe(w, r)
	case len(m) > 2:
		r.SetPathValue("action", m[2])
		b.s.apiAgirMission(w, r)
	case len(m) > 1:
		b.s.apiModifierMission(w, r)
	default:
		b.s.apiLancerMission(w, r)
	}
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func (b *bancGroupe) groupe(id string) *Groupe {
	b.t.Helper()
	m, err := lireMission(id)
	if err != nil || m.Groupe == nil {
		b.t.Fatalf("group %s: %v", id, err)
	}
	return m.Groupe
}

func (b *bancGroupe) projet(nom string) Projet {
	b.t.Helper()
	p, ok := b.s.projetLocalChat(nom)
	if !ok {
		b.t.Fatalf("project %s missing", nom)
	}
	return p
}

// livrer: nom's lead commits, delivers and ends.
func (b *bancGroupe) livrer(nom string) {
	b.t.Helper()
	p := b.projet(nom)
	if _, err := os.Stat(filepath.Join(p.Dossier, ".git")); err != nil {
		gitGroupe(b.t, p.Dossier, "init", "-q")
	}
	ecrireEssai(b.t, filepath.Join(p.Dossier, "api.txt"), nom+" "+aleatoire(4))
	ecrireEssai(b.t, filepath.Join(p.Dossier, ".gitignore"), ".athanor/\n.env\n")
	ecrireEssai(b.t, filepath.Join(p.Dossier, ".env"), "SECRET=1")
	gitGroupe(b.t, p.Dossier, "add", "-A")
	gitGroupe(b.t, p.Dossier, "commit", "-q", "-m", "work of "+nom)
	for _, f := range p.LireFileAttente() {
		b, _ := os.ReadFile(filepath.Join(p.FileAttente(), f.Fichier))
		r, _ := os.ReadFile(p.Demande())
		_ = os.WriteFile(p.Demande(), append(r, b...), 0o644)
		_ = os.Remove(filepath.Join(p.FileAttente(), f.Fichier))
	}
	ecrireEssai(b.t, p.Plan(), "# Plan\n\n- [x] M1 : Core\n")
	ecrireEssai(b.t, filepath.Join(p.Atelier(), "FINAL_REPORT.md"), "# Final Report\nSTATUS: DONE\n"+aleatoire(6)+"\n")
	noterLivraison(p.Dossier)
	b.finir(nom)
}

// finir: nom's pilot ends its cycle.
func (b *bancGroupe) finir(nom string) {
	_ = os.Remove(filepath.Join(b.projet(nom).Atelier(), "pilot.pid"))
	noterDemarrage(nom, time.Time{})
}

func gitGroupe(t *testing.T, d string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-c", "user.name=essai", "-c", "user.email=essai@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
	c.Dir = d
	if s, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, s)
	}
}

func (b *bancGroupe) outil(projet, nom, args string) (string, error) {
	x := SessionHub{Agent: "pilote", Projet: projet}
	if !slices.Contains(outilsSession(x), nom) {
		b.t.Helper()
		b.t.Fatalf("%s has no tool %s", projet, nom)
	}
	return outilsHub[nom].Faire(b.s, x, json.RawMessage(args))
}

const decoupeEssai = `Here is the cut.
<decision>{"resume":"The daemon first.","contrat":"GET /status returns {ok}","projets":[
{"nom":"Panel","role":"The web panel","demande":"Build the panel.","depend":["Daemon","Nobody"]},
{"nom":"Daemon","role":"Runs the games","demande":"Build the daemon.","depend":[]}]}</decision>`

// lancerEssai: a group of two new projects, its cut accepted.
func (b *bancGroupe) lancerEssai() string {
	b.t.Helper()
	b.chef = func(string) string { return decoupeEssai }
	code, v := b.appel("POST", "/api/missions", map[string]any{"texte": "A panel and a daemon.", "groupe": map[string]any{"nom": "Games", "dossier": filepath.Join(b.racine, "Games"),
		"projets": []map[string]any{{"nom": "Panel", "voulu": "the site", "github": "creer"}, {"nom": "Daemon", "github": "lier", "depot": "octocat/daemon"}}}})
	if code != 200 {
		b.t.Fatalf("launch: %d %v", code, v)
	}
	id := v["mission"].(map[string]any)["id"].(string)
	if g := b.groupe(id); g.Etat != "accord" || g.Version != 1 || !slices.Equal(g.projet("panel").Depend, []string{"Daemon"}) {
		b.t.Fatalf("after the cut: %+v", g)
	}
	if _, la := b.s.projetLocalChat("Panel"); la || len(b.pilotes) != 0 {
		b.t.Fatal("something was created before the owner accepted")
	}
	g := b.groupe(id)
	if code, v := b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "valider", "projets": g.Projets}); code != 200 {
		b.t.Fatalf("accept: %d %v", code, v)
	}
	b.s.avancerGroupe(id)
	return id
}

// TestGroupeVie: the whole life of a group: cut, accepted, created, two leads at once, delivered, tried together
// (a failure sent back by the principal lead, then good), done, and no test again without something new.
func TestGroupeVie(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	if !slices.Equal(b.depots, []string{"Panel creer Panel", "Daemon lier octocat/daemon"}) {
		t.Errorf("repositories: %v", b.depots)
	}
	if !slices.Equal(b.pilotes, []string{"Daemon", "Panel"}) { // the one the other needs first
		t.Fatalf("pilots: %v", b.pilotes)
	}
	if r, _ := os.ReadFile(b.projet("Daemon").Demande()); !strings.Contains(string(r), "Build the daemon.") {
		t.Errorf("request: %s", r)
	}
	b.s.mu.Lock()
	courant := b.s.config.ProjetActif
	b.s.mu.Unlock()
	if courant != "site" {
		t.Errorf("the owner's project was changed for %s", courant)
	}

	// a question of a lead, answered by the other; a request decided by the principal lead
	if _, err := b.outil("Panel", "groupe_message", `{"genre":"question","a":"Daemon","texte":"Which port?"}`); err != nil {
		t.Fatal(err)
	}
	q := b.groupe(id).Messages[len(b.groupe(id).Messages)-1]
	b.s.avancerGroupe(id)
	if f, _ := os.ReadFile(filepath.Join(b.projet("Daemon").Atelier(), "group", "GROUP.md")); !strings.Contains(string(f), "Which port?") || !strings.Contains(string(f), q.ID) {
		t.Errorf("the daemon's lead does not see the question:\n%s", f)
	}
	if _, err := b.outil("Daemon", "groupe_message", `{"genre":"reponse","id":"`+q.ID+`","texte":"8080"}`); err != nil {
		t.Fatal(err)
	}
	if s, _ := b.outil("Panel", "groupe", `{}`); !strings.Contains(s, "8080") {
		t.Errorf("the panel's lead does not see the answer:\n%s", s)
	}
	b.chef = func(texte string) string {
		if !strings.Contains(texte, "Add /logs") || !strings.Contains(texte, "GET /status") {
			t.Errorf("the principal lead was not told:\n%s", texte)
		}
		id := b.groupe(id).pourPrincipal()[0].ID
		return `<decision>{"resume":"Yes to /logs.","contrat":"GET /status, GET /logs","reponses":[{"id":"` + id + `","texte":"Accepted"}],"demandes":[{"projet":"Daemon","titre":"Logs","texte":"Add GET /logs."}]}</decision>`
	}
	if _, err := b.outil("Panel", "groupe_message", `{"genre":"demande","texte":"Add /logs to the contract"}`); err != nil {
		t.Fatal(err)
	}
	b.s.avancerGroupe(id)
	if g := b.groupe(id); g.Version != 2 || len(g.pourPrincipal()) != 0 || len(b.projet("Daemon").LireFileAttente()) != 1 {
		t.Fatalf("after the decision: %+v", g)
	}
	appels := len(b.demandes)
	b.s.avancerGroupe(id)
	if len(b.demandes) != appels {
		t.Error("the principal lead was called with nothing to decide")
	}

	// the daemon delivers; the panel's copy of it: its last commit, never what git ignores
	b.livrer("Daemon")
	b.s.avancerGroupe(id)
	copie := filepath.Join(b.projet("Panel").Atelier(), "group", "projects", "Daemon")
	if _, err := os.Stat(filepath.Join(copie, "api.txt")); err != nil {
		t.Error("no copy of the daemon:", err)
	}
	if _, err := os.Stat(filepath.Join(copie, ".env")); err == nil {
		t.Error("an ignored file was copied")
	}
	if b.groupe(id).Etat != "travail" {
		t.Error("tried before the panel was delivered")
	}
	b.pilotes = nil
	b.livrer("Panel")
	b.s.avancerGroupe(id) // the test is asked
	b.s.avancerGroupe(id) // its project starts
	if g := b.groupe(id); g.Etat != "essai" || g.Testeur != "Panel" || !slices.Equal(b.pilotes, []string{"Panel"}) {
		t.Fatalf("whole test: %s by %q, pilots %v", g.Etat, g.Testeur, b.pilotes)
	}
	if _, err := b.outil("Daemon", "groupe_essai", `{"ok":true,"details":"x"}`); err == nil {
		t.Error("a project that does not run the test gave its result")
	}

	// it fails: the principal lead sends the correction to the daemon
	b.chef = func(texte string) string {
		id := b.groupe(id).pourPrincipal()[0].ID
		if !strings.Contains(texte, "status answers 500") {
			t.Errorf("the failure is not told:\n%s", texte)
		}
		return `<decision>{"resume":"The daemon is wrong.","reponses":[{"id":"` + id + `","texte":"Seen"}],"demandes":[{"projet":"Daemon","titre":"Fix","texte":"GET /status must answer 200."}]}</decision>`
	}
	if _, err := b.outil("Panel", "groupe_essai", `{"ok":false,"details":"Daemon: GET /status answers 500"}`); err != nil {
		t.Fatal(err)
	}
	b.livrer("Panel")
	b.pilotes = nil
	b.s.avancerGroupe(id)
	b.s.avancerGroupe(id)
	if !slices.Equal(b.pilotes, []string{"Daemon"}) {
		t.Fatalf("after the failure: pilots %v", b.pilotes)
	}
	b.livrer("Daemon")
	b.s.avancerGroupe(id)
	b.s.avancerGroupe(id)
	if g := b.groupe(id); g.Etat != "essai" {
		t.Fatalf("no second test: %s", g.Etat)
	}
	if _, err := b.outil("Panel", "groupe_essai", `{"ok":true,"details":"Panel and daemon talk to each other."}`); err != nil {
		t.Fatal(err)
	}
	b.livrer("Panel") // the test's own project delivers after its result: no new test for that
	b.pilotes = nil
	for range 3 {
		b.s.avancerGroupe(id)
	}
	if g := b.groupe(id); g.Etat != "termine" || g.Resultat != "ok" || len(b.pilotes) != 0 {
		t.Fatalf("end: %s %s, pilots %v", g.Etat, g.Resultat, b.pilotes)
	}
	// new work: the group goes on, and a new test follows
	if _, _, err := b.s.ajouterDemande(b.projet("Daemon"), "More", "Add restarts."); err != nil {
		t.Fatal(err)
	}
	b.s.avancerGroupe(id)
	if g := b.groupe(id); g.Etat != "travail" || !slices.Equal(b.pilotes, []string{"Daemon"}) {
		t.Fatalf("new work: %s, pilots %v", g.Etat, b.pilotes)
	}
	b.livrer("Daemon")
	b.s.avancerGroupe(id)
	if g := b.groupe(id); g.Etat != "essai" {
		t.Errorf("new work delivered: %s, a new test was expected", g.Etat)
	}
}

// TestGroupeArretDelierRelier: a project the owner stops stays stopped and the others go on; the whole group held
// then started again leaves it so; unlinked, a project keeps the contract alone, its group told; linked again, the
// principal lead reads what changed before it starts.
func TestGroupeArretDelierRelier(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	b.livrer("Daemon")
	b.s.avancerGroupe(id)
	b.pilotes = nil

	// Panel stopped alone
	if err := b.s.arreterProjet(b.projet("Panel"), "arreter"); err != nil {
		t.Fatal(err)
	}
	b.finir("Panel")
	b.s.avancerGroupe(id)
	if len(b.pilotes) != 0 || b.groupe(id).Etat != "travail" {
		t.Fatalf("a project stopped by the owner was started: %v", b.pilotes)
	}
	// the whole group stopped then started: Panel, stopped alone before, stays stopped
	if code, _ := b.appel("POST", "/api/missions/"+id+"/arreter", map[string]any{}); code != 200 {
		t.Fatal("stop the group", code)
	}
	if code, _ := b.appel("POST", "/api/missions/"+id+"/reprendre", map[string]any{}); code != 200 || len(b.pilotes) != 0 {
		t.Fatalf("start the group: %d, pilots %v", code, b.pilotes)
	}
	noterArret("Panel", "")
	b.s.avancerGroupe(id)
	if !slices.Equal(b.pilotes, []string{"Panel"}) {
		t.Fatalf("Panel allowed again: %v", b.pilotes)
	}
	// now at work: held and started again with the group
	b.pilotes, b.arrets = nil, nil
	b.appel("POST", "/api/missions/"+id+"/pause", map[string]any{})
	b.s.avancerGroupe(id)
	if !slices.Equal(b.arrets, []string{"Panel"}) || len(b.pilotes) != 0 {
		t.Fatalf("group paused: stopped %v, started %v", b.arrets, b.pilotes)
	}
	b.appel("POST", "/api/missions/"+id+"/reprendre", map[string]any{})
	if !slices.Equal(b.pilotes, []string{"Panel"}) {
		t.Fatalf("group started again: %v", b.pilotes)
	}

	// Daemon unlinked
	daemon := b.projet("Daemon")
	contrat := filepath.Join(daemon.Atelier(), "group", "CONTRACT.md")
	avant, _ := lireMission(id)
	if code, v := b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "delier", "projet": "Daemon"}); code != 200 {
		t.Fatalf("unlink: %d %v", code, v)
	}
	b.s.ecrireFichiersGroupe(avant) // a round that had started before
	b.s.avancerGroupe(id)
	if _, la := groupeDe("Daemon"); la || slices.Contains(outilsSession(SessionHub{Agent: "pilote", Projet: "Daemon"}), "groupe") {
		t.Error("still linked")
	}
	if _, err := os.Stat(contrat); err != nil {
		t.Error("the contract did not stay with it")
	}
	if consigneGroupe(daemon.Atelier()) != "" {
		t.Error("its cycles still read the group")
	}
	if s, _ := b.outil("Panel", "groupe", `{}`); !strings.Contains(s, "**Daemon** left the group") {
		t.Errorf("Panel is not told:\n%s", s)
	}
	if _, err := os.Stat(filepath.Join(b.projet("Panel").Atelier(), "group", "projects", "Daemon")); err == nil {
		t.Error("its copy stayed in Panel")
	}

	// it goes on alone, then comes back finished, with what it did since
	ecrireEssai(t, filepath.Join(daemon.Dossier, "neuf.txt"), "alone")
	gitGroupe(t, daemon.Dossier, "add", "-A")
	gitGroupe(t, daemon.Dossier, "commit", "-q", "-m", "Alone: backups")
	noterLivraison(daemon.Dossier)
	vu := ""
	b.chef = func(texte string) string {
		vu = texte
		return `<decision>{"resume":"Panel adapts.","contrat":"GET /status, backups","reponses":[{"id":"` + b.groupe(id).pourPrincipal()[0].ID + `","texte":"The daemon is the reference."}],"demandes":[{"projet":"Panel","titre":"Backups","texte":"Show the backups."}],"fiches":[{"projet":"Daemon","texte":"Backups at /backups."}]}</decision>`
	}
	b.pilotes = nil
	if code, v := b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "relier", "projet": "Daemon"}); code != 200 {
		t.Fatalf("link again: %d %v", code, v)
	}
	b.s.avancerGroupe(id)
	for _, x := range []string{"LINKED AGAIN", "Alone: backups", "FINISHED and delivered"} {
		if !strings.Contains(vu, x) {
			t.Errorf("the principal lead is not told %q:\n%s", x, vu)
		}
	}
	g := b.groupe(id)
	if p := g.projet("Daemon"); p == nil || p.Fiche != "Backups at /backups." || len(g.Delies) != 0 || g.Etat != "travail" {
		t.Errorf("linked again: %+v", g)
	}
	if len(b.projet("Panel").LireFileAttente()) != 1 || len(b.projet("Daemon").LireFileAttente()) != 0 || slices.Contains(b.pilotes, "Daemon") {
		t.Error("the finished project must be the reference: only Panel has something to do")
	}
	// a project is in one group at a time
	if code, _ := b.appel("POST", "/api/missions", map[string]any{"texte": "Other", "groupe": map[string]any{"nom": "Other", "projets": []map[string]any{{"nom": "daemon"}}}}); code != 400 {
		t.Error("a project was taken in two groups:", code)
	}

	// renamed: its place follows; removed: the others are told
	renommerDansGroupes("Daemon", "Core")
	if g := b.groupe(id); g.projet("Core") == nil || !slices.Equal(g.projet("Panel").Depend, []string{"Core"}) {
		t.Errorf("renamed: %+v", g.Projets)
	}
	renommerDansGroupes("Core", "Daemon")
	if err := b.s.retirerProjet(b.projet("Daemon")); err != nil {
		t.Fatal(err)
	}
	if g := b.groupe(id); g.projet("Daemon") != nil || len(g.Delies) != 0 {
		t.Errorf("removed: %+v", g)
	}

	// the mission deleted: its projects stay
	if code, v := b.appel("DELETE", "/api/missions/"+id, nil); code != 200 {
		t.Fatalf("delete: %d %v", code, v)
	}
	if _, la := groupeDe("Panel"); la || consigneGroupe(b.projet("Panel").Atelier()) != "" {
		t.Error("Panel is still linked")
	}
}

// TestGroupeVoulu: what the owner writes of a project reaches the principal lead whole, also when the cut is made
// again; the other leads get its short sentence; a text too long is refused, never cut in silence.
func TestGroupeVoulu(t *testing.T) {
	b := nouveauBancGroupe(t)
	b.chef = func(string) string { return decoupeEssai }
	lancer := func(voulu string) (int, map[string]any) {
		return b.appel("POST", "/api/missions", map[string]any{"texte": "A panel and a daemon.", "groupe": map[string]any{"nom": "Games", "dossier": filepath.Join(b.racine, "Games"),
			"projets": []map[string]any{{"nom": "Panel", "voulu": voulu}, {"nom": "Daemon"}}}})
	}
	if code, v := lancer(strings.Repeat("é", maxVouluProjet+1)); code != 400 {
		t.Fatalf("a text too long: %d %v", code, v)
	}
	voulu := strings.Repeat("é", maxVouluProjet-17) + " The last detail."
	code, v := lancer(voulu)
	if code != 200 {
		t.Fatalf("launch: %d %v", code, v)
	}
	id := v["mission"].(map[string]any)["id"].(string)
	b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "refaire", "texte": "Simpler"})
	if len(b.demandes) != 2 || !strings.Contains(b.demandes[0], voulu) || !strings.Contains(b.demandes[1], voulu) {
		t.Errorf("the principal lead did not get the whole text each time (%d calls)", len(b.demandes))
	}
	if p := b.groupe(id).projet("Panel"); p.Voulu != voulu || p.Role != "The web panel" {
		t.Errorf("after the cut: role %q", p.Role)
	}
}

// TestGroupePrincipal: a wrong answer changes nothing, is given back to the principal lead and tried again later;
// a comment of the owner makes the cut again; a new project waits for the owner unless the group is autonomous.
func TestGroupePrincipal(t *testing.T) {
	b := nouveauBancGroupe(t)
	reponse := `<decision>{"resume":"x","contrat":"c","projets":[{"nom":"site","role":"r","demande":"d"},{"nom":"Api","role":"r","demande":"d"}]}</decision>`
	b.chef = func(string) string { return reponse }
	code, v := b.appel("POST", "/api/missions", map[string]any{"texte": "Two parts.", "groupe": map[string]any{"nom": "Duo", "dossier": filepath.Join(b.racine, "Duo"), "projets": []any{}}})
	if code != 200 {
		t.Fatalf("launch: %d %v", code, v)
	}
	id := v["mission"].(map[string]any)["id"].(string)
	if g := b.groupe(id); g.Etat != "decoupage" || g.Echecs != 1 || !strings.Contains(g.Rejet, "site") { // the owner's own project, never taken
		t.Fatalf("a project of the owner was taken: %+v", g)
	}
	n := len(b.demandes)
	b.s.avancerGroupe(id)
	if len(b.demandes) != n {
		t.Error("tried again at once")
	}
	reponse = `<decision>` + "```json\n" + `{"resume":"x","contrat":"c","projets":[{"nom":"Web","role":"r","demande":"d","depend":["Api"]},{"nom":"Api","role":"r","demande":"d"}]}` + "\n```</decision>"
	b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "reessayer"})
	if g := b.groupe(id); g.Etat != "accord" || g.Echecs != 0 || !strings.Contains(b.demandes[len(b.demandes)-1], "could not be used") {
		t.Fatalf("second answer: %+v", g)
	}
	b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "refaire", "texte": "Call it Backend"})
	if !strings.Contains(b.demandes[len(b.demandes)-1], "Call it Backend") || b.groupe(id).Etat != "accord" {
		t.Error("the owner's comment did not reach the principal lead")
	}
	if len(b.s.alertesGroupes()) != 1 {
		t.Error("the cut to accept does not ring")
	}
	b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "valider", "projets": []any{}})

	// a new project proposed on the way, then a question to the owner
	reponse = `<decision>{"resume":"A worker is needed.","projets":[{"nom":"Worker","role":"r","demande":"d","depend":["Api"]}],"question":"Which currency?"}</decision>`
	b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "dire", "texte": "Add the invoices"})
	g := b.groupe(id)
	if p := g.projet("Worker"); p == nil || p.Etat != "propose" {
		t.Fatalf("proposed: %+v", g.Projets)
	}
	if _, la := b.s.projetLocalChat("Worker"); la {
		t.Error("created without the owner")
	}
	q := g.Messages[slices.IndexFunc(g.Messages, func(x MessageGroupe) bool { return x.A == "vous" })]
	reponse = `<decision>{"resume":"Euros."}</decision>`
	b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "repondre", "id": q.ID, "texte": "Euros"})
	if !strings.Contains(b.demandes[len(b.demandes)-1], "The owner's answer: Euros") || len(b.groupe(id).pourPrincipal()) != 0 {
		t.Error("the owner's answer was not read once")
	}
	b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "creer", "projet": "Worker"})
	if _, la := groupeDe("Worker"); !la {
		t.Error("accepted, but not created")
	}

	// each waits for another: the principal lead is woken
	for _, x := range [][2]string{{"Web", "Api"}, {"Api", "Worker"}, {"Worker", "Web"}} {
		if _, err := b.outil(x[0], "groupe_message", `{"genre":"attente","a":"`+x[1]+`","texte":"nothing to do without it"}`); err != nil {
			t.Fatal(err)
		}
		b.finir(x[0])
	}
	b.s.avancerGroupe(id)
	reponse = `<decision>{"resume":"Api first, with a stand-in."}</decision>`
	b.s.avancerGroupe(id)
	if !strings.Contains(b.demandes[len(b.demandes)-1], "every project waits for another one") {
		t.Errorf("not woken:\n%s", b.demandes[len(b.demandes)-1])
	}
	if slices.ContainsFunc(b.groupe(id).Projets, func(p ProjetGroupe) bool { return p.Attend != "" }) {
		t.Error("they still wait")
	}
}

// TestGroupeAssistant: the home assistant's proposal fills the form (names and roles only), its card never launches by
// itself, and the mission launched from the form marks it.
func TestGroupeAssistant(t *testing.T) {
	b := nouveauBancGroupe(t)
	b.chef = func(string) string { return decoupeEssai }
	k := b.s.kitCourant()
	conv := lireConversation(k, projetAccueil(k))
	conv.Messages = append(conv.Messages, MessageChat{Role: "claude", Texte: `Here it is.
<action>{"type":"groupe","texte":"A panel and a daemon.","groupe":{"nom":"Games","chefs":8,"dossier":"C:/x","projets":[{"nom":"Panel","voulu":"the site","github":"creer","etat":"lie"},{"nom":"Daemon"}]}}</action>`})
	ecrireConversation(k, projetAccueil(k), conv)
	i := len(conv.Messages) - 1
	c := b.s.cartesConversation(conv)[strconv.Itoa(i)]
	if c.Mission == nil || c.Mission.Groupe == nil || c.Erreur == "" {
		t.Fatalf("card: %+v", c)
	}
	if g := c.Mission.Groupe; g.Nom != "Games" || g.Chefs != 0 || g.Dossier != "" || len(g.Projets) != 2 || g.Projets[0].Voulu != "the site" || g.Projets[0].GitHub != "creer" || g.Projets[0].Etat != "" {
		t.Errorf("proposal: %+v", g)
	}
	code, v := b.appel("POST", "/api/missions", map[string]any{"texte": c.Mission.Texte, "groupe": c.Mission.Groupe, "index": i})
	if code != 200 {
		t.Fatalf("launch: %d %v", code, v)
	}
	if a := lireConversation(k, projetAccueil(k)).Messages[i].Action; a == nil || a.Etat != "lancee" || a.Projet != "Games" {
		t.Errorf("the card is not marked: %+v", a)
	}
}

// TestGroupeGitHub: the group's GitHub settings: each repository created where the owner says (an organisation, its name
// or the project's), a project the principal lead adds going with the others; the two boxes common to all, or a project's own.
func TestGroupeGitHub(t *testing.T) {
	b := nouveauBancGroupe(t)
	b.chef = func(string) string {
		return `<decision>{"resume":"Three.","contrat":"JSON","projets":[{"nom":"Web","role":"r","demande":"d"},{"nom":"API","role":"r","demande":"d"},{"nom":"Docs","role":"r","demande":"d"}]}</decision>`
	}
	code, v := b.appel("POST", "/api/missions", map[string]any{"texte": "A shop.", "groupe": map[string]any{"nom": "Shop", "dossier": filepath.Join(b.racine, "Shop"), "chefs": 1, "atelier": true, "sans_pousse": true,
		"projets": []map[string]any{{"nom": "Web", "github": "creer", "depot": "octo-org/shop-web"}, {"nom": "API", "github": "creer", "modes": map[string]any{}, "atelier": false, "sans_pousse": false}}}})
	if code != 200 {
		t.Fatalf("launch: %d %v", code, v)
	}
	id := v["mission"].(map[string]any)["id"].(string)
	if code, v := b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "valider", "projets": b.groupe(id).Projets}); code != 200 {
		t.Fatalf("accept: %d %v", code, v)
	}
	b.s.avancerGroupe(id)
	if !slices.Equal(b.depots, []string{"Web creer octo-org/shop-web", "API creer API", "Docs creer octo-org/Docs"}) {
		t.Errorf("repositories: %v", b.depots)
	}
	for i, propre := range []bool{false, true, false} { // the second one has its own settings
		if l := b.liens[i]; l.Atelier == propre || l.SansPousse == propre {
			t.Errorf("%s: %+v", l.Nom, l)
		}
	}
	if code, v := b.appel("POST", "/api/missions/"+id, map[string]any{"texte": "A shop.", "groupe": map[string]any{"nom": "Shop", "chefs": 1}}); code != 200 {
		t.Fatalf("change: %d %v", code, v)
	}
	if g := b.groupe(id); g.Atelier || g.SansPousse {
		t.Error("the common boxes do not follow the form")
	}
}
