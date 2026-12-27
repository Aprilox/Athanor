package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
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
	demanderPrincipal = func(_ *Serveur, texte string, _ []string, _ *directPrincipal) (string, error) {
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
	case len(m) > 1 && m[1] == "importer":
		b.s.apiImporterMissions(w, r)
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
	_ = os.RemoveAll(filepath.Join(p.Atelier(), "group", "requests")) // taken up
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
	if g := b.groupe(id); g.Version != 2 || len(g.pourPrincipal()) != 0 || len(demandesConfiees(b.projet("Daemon"))) != 1 || len(b.projet("Daemon").LireFileAttente()) != 0 {
		t.Fatalf("after the decision: %+v", g)
	}
	// its lead reads it at its next cycle, once: it deletes the file it took up
	confiee := demandesConfiees(b.projet("Daemon"))[0]
	b.s.avancerGroupe(id)
	if f := consigneGroupe(b.projet("Daemon").Atelier()); !strings.Contains(f, "requests/"+confiee) {
		t.Errorf("the request is not given to its lead's next cycle:\n%s", f)
	}
	if err := os.Remove(filepath.Join(b.projet("Daemon").Atelier(), "group", "requests", confiee)); err != nil {
		t.Fatal(err)
	}
	b.s.avancerGroupe(id)
	if f := consigneGroupe(b.projet("Daemon").Atelier()); f == "" || strings.Contains(f, "Requests of the principal lead") {
		t.Errorf("a request taken up is asked again:\n%s", f)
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
	// the whole group stopped then started: Panel, stopped alone before, starts too: nothing else would
	if code, _ := b.appel("POST", "/api/missions/"+id+"/arreter", map[string]any{}); code != 200 {
		t.Fatal("stop the group", code)
	}
	if code, _ := b.appel("POST", "/api/missions/"+id+"/reprendre", map[string]any{}); code != 200 || !slices.Equal(b.pilotes, []string{"Panel"}) {
		t.Fatalf("start the group: %d, pilots %v", code, b.pilotes)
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
	if len(demandesConfiees(b.projet("Panel"))) != 1 || len(demandesConfiees(b.projet("Daemon")))+len(b.projet("Daemon").LireFileAttente()) != 0 || slices.Contains(b.pilotes, "Daemon") {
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
	if len(demandesConfiees(b.projet("Panel"))) != 0 || len(b.projet("Panel").LireFileAttente()) != 1 {
		t.Error("the request Panel had not taken up is lost")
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
	if a := b.s.alertesGroupes(); len(a) != 1 || a[0].Actions[0].Page != "#missions/"+id {
		t.Error("the cut to accept does not ring")
	}
	b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "valider", "projets": []any{}})

	// a new project proposed on the way, then a question to the owner
	reponse = `<decision>{"resume":"A worker is needed.","projets":[{"nom":"Worker","role":"r","demande":"d","depend":["Api"]}],"question":"Which currency?"}</decision>`
	if _, err := modifierGroupe(id, func(m *Mission) error {
		m.Groupe.noterMessage(MessageGroupe{De: "Web", A: "chef", Genre: "demande", Texte: "Add the invoices"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b.s.avancerGroupe(id)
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

// TestGroupeArretDecoupage: the cut stopped, everything changed, started again: the answer to what was asked before is
// dropped, the new one gets the changes; once the cut is ready, a setting alone does not make it again.
func TestGroupeArretDecoupage(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := ""
	b.chef = func(string) string { // stopped while it works
		id = lireMissions()[0].ID
		if code, v := b.appel("POST", "/api/missions/"+id+"/pause", nil); code != 200 {
			t.Errorf("stop: %d %v", code, v)
		}
		return decoupeEssai
	}
	demande := func(texte string, projets ...map[string]any) map[string]any {
		return map[string]any{"texte": texte, "groupe": map[string]any{"nom": "Games", "dossier": filepath.Join(b.racine, "Games"), "projets": projets}}
	}
	if code, v := b.appel("POST", "/api/missions", demande("A panel and a daemon.", map[string]any{"nom": "Panel", "voulu": "the site"}, map[string]any{"nom": "Old", "voulu": "forgotten"})); code != 200 {
		t.Fatalf("launch: %d %v", code, v)
	}
	b.s.avancerGroupe(id)
	if g := b.groupe(id); g.Etat != "decoupage" || g.Arret != "pause" || g.Resume != "" || g.Erreur != "" || g.Echecs != 0 || len(b.demandes) != 1 {
		t.Fatalf("stopped: %d calls, %+v", len(b.demandes), g)
	}

	b.chef = func(string) string { return decoupeEssai }
	panel, daemon := map[string]any{"nom": "Panel", "voulu": "the site, in two languages"}, map[string]any{"nom": "Daemon"}
	if code, v := b.appel("POST", "/api/missions/"+id, demande("A panel, a daemon and backups.", panel, daemon)); code != 200 {
		t.Fatalf("change: %d %v", code, v)
	}
	g, dernier := b.groupe(id), b.demandes[len(b.demandes)-1]
	if g.Etat != "accord" || g.Arret != "" || g.projet("Old") != nil || len(b.demandes) != 2 {
		t.Fatalf("started again: %d calls, %+v", len(b.demandes), g)
	}
	if !strings.Contains(dernier, "and backups") || !strings.Contains(dernier, "in two languages") || strings.Contains(dernier, "forgotten") {
		t.Errorf("the changes were not asked:\n%s", dernier)
	}

	panel["github"], panel["depot"] = "creer", "panel-web"
	b.appel("POST", "/api/missions/"+id, demande("A panel, a daemon and backups.", panel, daemon))
	if p := b.groupe(id).projet("Panel"); b.groupe(id).Etat != "accord" || len(b.demandes) != 2 || p.Depot != "panel-web" || p.Demande != "Build the panel." {
		t.Errorf("a repository alone made the cut again (%d calls): %+v", len(b.demandes), p)
	}
	panel["voulu"] = "the site, in three languages"
	b.appel("POST", "/api/missions/"+id, demande("A panel, a daemon and backups.", panel, daemon))
	if len(b.demandes) != 3 || !strings.Contains(b.demandes[2], "in three languages") {
		t.Errorf("a changed text did not make the cut again (%d calls)", len(b.demandes))
	}
	if _, la := b.s.projetLocalChat("Panel"); la {
		t.Error("something was created before the owner accepted")
	}
}

// TestGroupeAthanorFerme: Athanor closed in the middle of a cut: the next one opened takes it up by itself.
func TestGroupeAthanorFerme(t *testing.T) {
	b := nouveauBancGroupe(t)
	b.chef = func(string) string { return decoupeEssai }
	enFondGroupe = func(func()) {} // closed before its end
	code, v := b.appel("POST", "/api/missions", map[string]any{"texte": "A panel and a daemon.", "groupe": map[string]any{"nom": "Games", "dossier": filepath.Join(b.racine, "Games"), "projets": []any{}}})
	if code != 200 {
		t.Fatalf("launch: %d %v", code, v)
	}
	id := v["mission"].(map[string]any)["id"].(string)
	if g := b.groupe(id); g.Etat != "decoupage" || len(b.demandes) != 0 {
		t.Fatalf("before: %+v", g)
	}
	groupesVol.Lock() // another program: nothing of the memory is left
	groupesVol.cles, groupesVol.demarres = nil, nil
	groupesVol.Unlock()
	enFondGroupe = func(f func()) { f() }
	b.s.avancerGroupes()
	if g := b.groupe(id); g.Etat != "accord" || len(b.demandes) != 1 {
		t.Errorf("after: %d calls, %+v", len(b.demandes), g)
	}
}

// TestDirectPrincipal: what the owner sees of a session, from its stream; one asked to stop before its program runs
// is stopped as soon as it does; nobody reads the stream any more: the session ends.
func TestDirectPrincipal(t *testing.T) {
	b := nouveauBancGroupe(t)
	const id = "00000000000000aa"
	if err := ecrireMission(Mission{ID: id, Phrase: "x", Etat: "lancee", Groupe: &Groupe{Nom: "Games", Etat: "decoupage"}}); err != nil {
		t.Fatal(err)
	}
	d, fin := suivreDirect(id, []string{filepath.Join(b.racine, "Daemon")})
	if v := b.s.vueDirect(id); v == nil || v.Lignes == nil { // null on the page: "Try again" said "reading 'length'"
		t.Error("nothing said yet: no list")
	}
	flux := fluxLignes{lire: func(l []byte) error { d.lire(l); return nil }}
	delta := func(x string) string {
		j, _ := json.Marshal(x)
		return `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":` + string(j) + `}}}` + "\n"
	}
	fichier, _ := json.Marshal(filepath.Join(b.racine, "Daemon", "src", "api.go"))
	texte := `{"type":"system"}` + "\n" + `{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"thinking"}}}` + "\n" +
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"text"}}}` + "\n" + delta("I read the daemon.") +
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":` + string(fichier) + `}}]}}` + "\n" +
		`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"text"}}}` + "\n" + delta("Two projects.\n<deci") + delta("sion>{\"resume\":\"x\",\"contrat\":\"c\",\"projets\":[{\"nom\":\"Panel\",\"role\":")
	for i := 0; i < len(texte); i += 7 { // cut anywhere
		if _, err := flux.Write([]byte(texte[i:min(i+7, len(texte))])); err != nil {
			t.Fatal(err)
		}
	}
	veut := []LigneDirect{{Genre: "pense"}, {"dit", "I read the daemon."}, {"lit", "Daemon/src/api.go"}, {"dit", "Two projects."}, {Genre: "contrat"}, {"demande", "Panel"}}
	if v := b.s.vueDirect(id); v == nil || !slices.Equal(v.Lignes, veut) {
		t.Errorf("shown: %+v", v)
	}
	if _, v := b.appel("GET", "/api/missions", nil); v["directs"].(map[string]any)[id] == nil {
		t.Error("not on the Missions page")
	}
	_, _ = flux.Write([]byte(`{"type":"result","result":"done"}` + "\n"))
	if r, _, _ := reponseJSONClaude(flux.resultat); r != "done" {
		t.Errorf("answer: %q", r)
	}
	arretee := false
	arreterPrincipal(id)
	if d.partir(func() { arretee = true }); !arretee {
		t.Error("asked to stop before it ran: it goes on")
	}
	if fin(); b.s.vueDirect(id) != nil {
		t.Error("ended, still shown")
	}
	ferme := fluxLignes{lire: func([]byte) error { return os.ErrClosed }}
	if _, err := ferme.Write([]byte("{}\n")); err == nil {
		t.Error("nobody reads: the session goes on")
	}
}

// TestGroupeEnregistre: a mission saved without launching starts nothing, however long; Launch starts its cut. The
// principal lead knows the group's folder and repositories; each project gets the owner's files, and nothing else.
func TestGroupeEnregistre(t *testing.T) {
	b := nouveauBancGroupe(t)
	b.chef = func(string) string { return decoupeEssai }
	d := filepath.Join(b.racine, "Games")
	ecrireEssai(t, filepath.Join(d, "logo.svg"), "<svg/>")
	ecrireEssai(t, filepath.Join(d, "docs", "rules.md"), "# Rules")
	ecrireEssai(t, filepath.Join(d, ".env"), "SECRET=1")
	ecrireEssai(t, filepath.Join(d, "server.pem"), "x")
	ecrireEssai(t, filepath.Join(d, "other", ".git", "HEAD"), "x")
	ecrireEssai(t, filepath.Join(d, "other", "code.go"), "x")
	code, v := b.appel("POST", "/api/missions", map[string]any{"texte": "A panel and a daemon.", "groupe": map[string]any{"nom": "Games", "dossier": d, "arret": "pause",
		"projets": []map[string]any{{"nom": "Panel", "github": "creer", "depot": "octo-org/panel"}, {"nom": "Daemon"}}}})
	if code != 200 {
		t.Fatalf("save: %d %v", code, v)
	}
	id := v["mission"].(map[string]any)["id"].(string)
	b.s.avancerGroupes()
	if g := b.groupe(id); len(b.demandes) != 0 || g.Etat != "decoupage" || g.Arret != "pause" {
		t.Fatalf("saved only: %d calls, %+v", len(b.demandes), g)
	}
	if code, v := b.appel("POST", "/api/missions/"+id+"/reprendre", nil); code != 200 || b.groupe(id).Etat != "accord" {
		t.Fatalf("launch: %d %v", code, v)
	}
	for _, x := range []string{"Folder (read it when you need it): " + d + "\n", "`docs/rules.md`, `logo.svg`", "GitHub: octo-org/panel, private", "GitHub: none for now", filepath.Join(d, "Daemon")} {
		if !strings.Contains(b.demandes[0], x) {
			t.Errorf("the principal lead was not told %q:\n%s", x, b.demandes[0])
		}
	}
	if code, v := b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "valider", "projets": b.groupe(id).Projets}); code != 200 {
		t.Fatalf("accept: %d %v", code, v)
	}
	b.s.avancerGroupe(id)
	communs := filepath.Join(b.projet("Panel").Atelier(), filepath.FromSlash(communsGroupe))
	lire := func() (l []string) {
		_ = filepath.Walk(communs, func(c string, i os.FileInfo, err error) error {
			if err == nil && !i.IsDir() {
				l = append(l, i.Name())
			}
			return nil
		})
		return l
	}
	if l := lire(); !slices.Equal(l, []string{"rules.md", "logo.svg"}) {
		t.Errorf("given to the project: %v", l)
	}
	if b, _ := os.ReadFile(filepath.Join(b.projet("Panel").Atelier(), "group", "GROUP.md")); !strings.Contains(string(b), "`logo.svg`") {
		t.Errorf("GROUP.md does not say so:\n%s", b)
	}
	_ = os.Remove(filepath.Join(d, "logo.svg"))
	ecrireEssai(t, filepath.Join(d, "docs", "rules.md"), "# New rules")
	b.s.avancerGroupe(id)
	if x, _ := os.ReadFile(filepath.Join(communs, "docs", "rules.md")); string(x) != "# New rules" || len(lire()) != 1 {
		t.Errorf("not kept up to date: %q %v", x, lire())
	}
}

// TestGroupeReglages: the settings of the form, one connection's own limit included, are the new project's; a wrong
// one is refused before anything is written.
func TestGroupeReglages(t *testing.T) {
	b := nouveauBancGroupe(t)
	b.chef = func(string) string { return decoupeEssai }
	if err := ecrireConnexions(b.s.kitCourant().Racine, []ConnexionClaude{{ID: "s1", Nom: "One", Type: "subscription", Secret: "x", Actif: true}, {ID: "s2", Nom: "Two", Type: "subscription", Secret: "y", Actif: true}}); err != nil {
		t.Fatal(err)
	}
	lancer := func(reglages map[string]string) (int, map[string]any) {
		return b.appel("POST", "/api/missions", map[string]any{"texte": "A panel and a daemon.", "groupe": map[string]any{"nom": "Games", "dossier": filepath.Join(b.racine, "Games"),
			"modes": map[string]any{"modeles": map[string]string{"SUBAGENT_MODEL": "sonnet", "CHEAP_MODEL": "haiku"}}, "reglages": reglages, "projets": []map[string]any{{"nom": "Panel"}, {"nom": "Daemon"}}}})
	}
	if code, _ := lancer(map[string]string{"quota_five_hour@../x": "80:pause"}); code != 400 {
		t.Errorf("a wrong connection: %d", code)
	}
	veut := map[string]string{"connexions": "s1,s2", "quota_five_hour@s1": "80:pause", "intelligent": "1", "intelligent_cles": "s1"}
	code, v := lancer(veut)
	if code != 200 {
		t.Fatalf("launch: %d %v", code, v)
	}
	id := v["mission"].(map[string]any)["id"].(string)
	b.appel("POST", "/api/missions/"+id+"/groupe", map[string]any{"faire": "valider", "projets": b.groupe(id).Projets})
	b.s.avancerGroupe(id)
	for cle, x := range veut {
		if y := reglageProjet("Panel", cle); y != x {
			t.Errorf("%s: %q, not %q", cle, y, x)
		}
	}
}

// TestGroupeImport: the group's folder copied to another computer: the mission comes back paused with its projects,
// their plan and the contract; twice, a damaged file, a hostile one and a name already taken are refused; the mission
// deleted, its copy goes, not the projects.
func TestGroupeImport(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	b.livrer("Daemon")
	b.s.avancerGroupe(id)
	d, base := filepath.Join(b.racine, "Games"), filepath.Join("Games", ".athanor", "missions", id)
	if x, _ := os.ReadFile(filepath.Join(b.racine, base, "MISSION.md")); !strings.Contains(string(x), "A panel and a daemon.") || !strings.Contains(string(x), "the site") {
		t.Fatalf("MISSION.md: %s", x)
	}
	j, _ := os.ReadFile(filepath.Join(b.racine, base, "mission.json"))
	if strings.Contains(string(j), filepath.Base(b.racine)) || !strings.Contains(string(j), `"dossier": "Panel"`) {
		t.Errorf("not portable:\n%s", j)
	}
	if code, _ := b.appel("POST", "/api/missions/importer", map[string]any{"dossier": d}); code != 400 {
		t.Errorf("already here: %d", code)
	}

	// the other computer: neither the mission nor the projects, the folder elsewhere
	for _, n := range []string{"Panel", "Daemon"} {
		_ = os.Remove(filepath.Join(b.projet(n).Atelier(), "pilot.pid"))
	}
	ailleurs := filepath.Join(b.racine, "Copy")
	if err := os.Rename(d, ailleurs); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(dossierMissions())
	b.s.mu.Lock()
	b.s.config.Projets = slices.DeleteFunc(b.s.config.Projets, func(p Projet) bool { return p.Nom == "Panel" || p.Nom == "Daemon" })
	b.s.mu.Unlock()
	groupesVol.Lock()
	groupesVol.cles, groupesVol.demarres = nil, nil
	groupesVol.Unlock()
	b.pilotes = nil
	f := filepath.Join(ailleurs, ".athanor", "missions", id, "mission.json")
	for nom, x := range map[string]string{"damaged": "{", "hostile": strings.Replace(string(j), `"etat": "travail"`, `"etat": "x"`, 1), "another id": strings.Replace(string(j), id, "0000000000000000", 1)} {
		ecrireEssai(t, f, x)
		if code, _ := b.appel("POST", "/api/missions/importer", map[string]any{"dossier": ailleurs}); code != 400 || len(lireMissions()) != 0 {
			t.Errorf("%s: %d", nom, code)
		}
	}
	ecrireEssai(t, f, strings.Replace(string(j), `"dossier": "Panel"`, `"dossier": "../../Panel"`, 1)) // never out of the group's folder
	if m, err := b.s.importerGroupe([]byte(strings.Replace(string(j), `"dossier": "Panel"`, `"dossier": "../site"`, 1)), id, ailleurs); err == nil && m.Groupe.projet("Panel").Dossier != "" {
		t.Errorf("a path out of the folder was kept: %q", m.Groupe.projet("Panel").Dossier)
	}
	_ = os.RemoveAll(dossierMissions())
	b.s.mu.Lock()
	b.s.config.Projets = slices.DeleteFunc(b.s.config.Projets, func(p Projet) bool { return p.Nom == "Panel" || p.Nom == "Daemon" })
	b.s.mu.Unlock()
	ecrireEssai(t, f, string(j))
	code, v := b.appel("POST", "/api/missions/importer", map[string]any{"dossier": ailleurs})
	if code != 200 {
		t.Fatalf("import: %d %v", code, v)
	}
	g := b.groupe(id)
	if g.Arret != "pause" || g.Etat != "travail" || g.Contrat == "" || g.Dossier != ailleurs || len(b.pilotes) != 0 {
		t.Fatalf("imported: %+v", g)
	}
	if p := b.projet("Daemon"); p.Dossier != filepath.Join(ailleurs, "Daemon") || len(p.LirePlan()) != 1 || !projetLivre(p) {
		t.Errorf("the daemon's work was not taken up: %+v", p)
	}
	b.s.mu.Lock()
	actif := b.s.config.ProjetActif
	b.s.mu.Unlock()
	if actif != "site" {
		t.Errorf("the owner's project was changed for %s", actif)
	}
	if code, _ := b.appel("POST", "/api/missions/"+id+"/reprendre", nil); code != 200 || !slices.Contains(b.pilotes, "Panel") {
		t.Errorf("started: %d %v", code, b.pilotes)
	}
	if code, _ := b.appel("DELETE", "/api/missions/"+id, nil); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if existeP(f) || !existeP(filepath.Join(ailleurs, "Panel")) {
		t.Error("deleted: its copy stays, or its projects are gone")
	}
}

// TestGroupeDemandeConfiee: a request that comes while its project delivers is never lost: it reopens the project.
func TestGroupeDemandeConfiee(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	if err := b.s.confierDemande(b.projet("Panel"), "Too late", "Add a page."); err != nil {
		t.Fatal(err)
	}
	reste := filepath.Join(b.projet("Panel").Atelier(), "group", "requests")
	garde, _ := os.ReadFile(filepath.Join(reste, demandesConfiees(b.projet("Panel"))[0]))
	b.livrer("Panel")
	ecrireEssai(t, filepath.Join(reste, "20260101-000000.000-too-late.md"), string(garde))
	b.pilotes = nil
	b.s.avancerGroupe(id)
	f := b.projet("Panel").LireFileAttente()
	if len(f) != 1 || len(demandesConfiees(b.projet("Panel"))) != 0 || !slices.Contains(b.pilotes, "Panel") {
		t.Fatalf("queue %+v, pilots %v", f, b.pilotes)
	}
	if x, _ := os.ReadFile(filepath.Join(b.projet("Panel").FileAttente(), f[0].Fichier)); !strings.HasPrefix(string(x), "# Too late\n") || !strings.Contains(string(x), "Add a page.") {
		t.Errorf("the request put back:\n%s", x)
	}
}

// TestGroupeReserve: one project at a time keeps the computer, the others are told, and it ends by itself.
func TestGroupeReserve(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	if _, err := b.outil("Panel", "groupe_message", `{"genre":"reserve","texte":"a measure"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := b.outil("Daemon", "groupe_message", `{"genre":"reserve","texte":"restart Docker"}`); err == nil || !strings.Contains(err.Error(), "a measure") {
		t.Errorf("two projects keep the computer: %v", err)
	}
	if _, err := b.outil("Daemon", "groupe_message", `{"genre":"libre","texte":"x"}`); err == nil {
		t.Error("the daemon freed what the panel keeps")
	}
	if s, _ := b.outil("Daemon", "groupe", `{}`); !strings.Contains(s, "**Panel keeps the computer") {
		t.Errorf("the daemon's lead is not told:\n%s", s)
	}
	if _, err := modifierGroupe(id, func(m *Mission) error { m.Groupe.Reserve.Fin = time.Now().Add(-time.Second); return nil }); err != nil {
		t.Fatal(err)
	}
	if s, _ := b.outil("Daemon", "groupe", `{}`); strings.Contains(s, "keeps the computer until") {
		t.Error("over, and still told")
	}
	if _, err := b.outil("Daemon", "groupe_message", `{"genre":"reserve","texte":"restart Docker"}`); err != nil {
		t.Error("free again, refused:", err)
	}
}

// TestGroupeArretLimite: a project a limit of the owner's stopped is not started again and again: it waits for the owner.
func TestGroupeArretLimite(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	p := b.projet("Panel")
	q := &pilote{projet: p.Dossier, etat: p.Atelier(), prive: t.TempDir()}
	arrete := func() { // its pilot ended a while ago
		_ = os.Remove(filepath.Join(p.Atelier(), "pilot.pid"))
		groupesVol.Lock()
		groupesVol.demarres = nil
		groupesVol.Unlock()
		b.pilotes = nil
	}
	arrete()
	b.s.avancerGroupe(id)
	if !slices.Contains(b.pilotes, "Panel") {
		t.Fatalf("control: Panel is started when nothing holds it: %v", b.pilotes)
	}
	q.attendre("arrete", raisonArretSeuil(&depassementQuota{nom: "five_hour", pct: 80, seuil: 70, reinit: 1}, connexionClaude{}))
	q.etatLimite = "quota"
	q.statut("stopped")
	arrete()
	b.s.avancerGroupe(id)
	if slices.Contains(b.pilotes, "Panel") {
		t.Error("started again at its limit")
	}
	for _, pv := range b.s.vuesProjets("") { // told once, like an end
		if pv.Nom == "Panel" && (pv.Limite != "quota" || pv.Raison == nil || pv.Fin == nil || pv.Imprevu) {
			t.Errorf("the projects do not say why: %+v", pv)
		}
	}
	m, _ := lireMission(id)
	var v VueMission
	b.s.vueGroupe(m, &v, true)
	for _, x := range v.Membres {
		if x.Nom == "Panel" && (x.Statut != "arretee" || x.Limite != "quota" || x.Pourquoi == nil) {
			t.Errorf("the page does not say why: %+v", x)
		}
	}
}

// TestGroupeFinirJalon: the group stopped at the end of the milestones: the projects at work finish, nothing starts
// meanwhile, and Start (or a stop withdrawn) sets everything going again.
func TestGroupeFinirJalon(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	var demandes []string
	var mu sync.Mutex
	b.s.arretTest = func(p Projet) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		demandes = append(demandes, p.Nom)
		return "", os.WriteFile(filepath.Join(p.Atelier(), "STOP"), nil, 0o644)
	}
	agir := func(quoi string) {
		t.Helper()
		if code, v := b.appel("POST", "/api/missions/"+id+"/"+quoi, nil); code != 200 {
			t.Fatalf("%s: %d %v", quoi, code, v)
		}
	}
	statut := func() (string, map[string]MembreGroupeVue) {
		m, _ := lireMission(id)
		var v VueMission
		b.s.vueGroupe(m, &v, true)
		l := map[string]MembreGroupeVue{}
		for _, x := range v.Membres {
			l[x.Nom] = x
		}
		return v.Statut, l
	}
	oublie := func() { // the grace after a start is over
		groupesVol.Lock()
		groupesVol.demarres = nil
		groupesVol.Unlock()
	}
	oublie()
	panel, daemon := b.projet("Panel"), b.projet("Daemon")
	ecrireEssai(t, filepath.Join(panel.Atelier(), "pilot.pid"), strconv.Itoa(os.Getpid()))
	_ = os.Remove(filepath.Join(daemon.Atelier(), "pilot.pid"))
	if !panel.PiloteActif() || daemon.PiloteActif() {
		t.Fatal("the bench: Panel at work, Daemon not")
	}
	agir("jalon")
	st, l := statut()
	if st != "arret_jalon" || !l["Panel"].Finit || l["Daemon"].Statut != "pause" || !slices.Equal(demandes, []string{"Panel"}) || len(b.arrets) != 0 {
		t.Fatalf("finishing: %s %+v, asked %v, cut %v", st, l, demandes, b.arrets)
	}
	b.pilotes = nil
	b.s.avancerGroupe(id)
	if len(b.pilotes) != 0 {
		t.Error("started while the group stops:", b.pilotes)
	}
	// withdrawn: Panel goes on, its stop removed, and Daemon starts again
	agir("reprendre")
	if _, err := os.Stat(filepath.Join(panel.Atelier(), "STOP")); err == nil || !slices.Contains(b.pilotes, "Daemon") || slices.Contains(b.pilotes, "Panel") {
		t.Fatalf("withdrawn: STOP %v, started %v", err, b.pilotes)
	}
	if st, l = statut(); st != "en_cours" || l["Panel"].Finit {
		t.Errorf("withdrawn: %s %+v", st, l["Panel"])
	}
	// to its end: the group is stopped, and Start starts it
	agir("jalon")
	oublie()
	for _, p := range []Projet{panel, daemon} {
		_ = os.Remove(filepath.Join(p.Atelier(), "pilot.pid"))
	}
	if st, _ = statut(); st != "arretee" {
		t.Errorf("ended: %s", st)
	}
	b.pilotes = nil
	agir("reprendre")
	if !slices.Contains(b.pilotes, "Panel") {
		t.Error("not started again:", b.pilotes)
	}
	// Panel stopped alone, then the group: Start starts Daemon and leaves Panel; both stopped alone: it starts both
	stopper := func(noms ...string) {
		for _, p := range []Projet{panel, daemon} {
			_ = os.Remove(filepath.Join(p.Atelier(), "pilot.pid"))
		}
		oublie()
		for _, n := range noms {
			noterArret(n, "jalon")
		}
		agir("arreter")
		b.pilotes = nil
		agir("reprendre")
	}
	if stopper("Panel"); !slices.Equal(b.pilotes, []string{"Daemon"}) {
		t.Error("Panel stopped alone:", b.pilotes)
	}
	if stopper("Panel", "Daemon"); len(b.pilotes) != 2 {
		t.Error("each stopped alone, then the group started:", b.pilotes)
	}
	// just started by its group, then stopped alone: its card says it at once
	if err := b.s.arreterProjet(panel, "arreter"); err != nil {
		t.Fatal(err)
	}
	if _, l = statut(); l["Panel"].Statut != "arretee" || l["Daemon"].Statut != "en_cours" {
		t.Errorf("Panel stopped just after its start: %s, Daemon %s", l["Panel"].Statut, l["Daemon"].Statut)
	}
}

// TestFonctionsDeLaPage: a function the page waits for exists (Start of a linked project called one that did not).
func TestFonctionsDeLaPage(t *testing.T) {
	b, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`\bawait ([A-Za-z_$][\w$]*)\(`).FindAllStringSubmatch(string(b), -1) {
		if nom := regexp.QuoteMeta(m[1]); m[1] != "fetch" && !regexp.MustCompile(`(?:function|const|let) `+nom+`\b|[(,] ?`+nom+`[,)]`).Match(b) {
			t.Errorf("%s() is not defined", m[1])
		}
	}
	// a web address opens in its own tab, and a bare "#" is no page: it opened Home (and nothing on a phone)
	for _, l := range regexp.MustCompile(`<a href="(?:https?:|\$\{h\((?:[a-z]\w*\.)?(?:url|page|homepage|u)\)).{0,120}`).FindAllString(string(b), -1) {
		if !strings.Contains(l, `target="_blank"`) {
			t.Errorf("a web link without its own tab: %s", l)
		}
	}
	if !strings.Contains(string(b), `a.dataset.href !== "#"`) {
		t.Error(`a link "#" opens Home`)
	}
}

// The home's assistant knows what runs, the groups and what is asked of the owner, and its cards stop and start a
// whole group; a device needs the missions' permission.
func TestHubChatGroupe(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	b.s.arretTest = func(p Projet) (string, error) { return "", nil }
	nom := b.groupe(id).Nom
	if _, err := modifierGroupe(id, func(m *Mission) error {
		m.Groupe.Messages = append(m.Groupe.Messages, MessageGroupe{ID: "q1", De: "chef", A: "vous", Genre: "question", Texte: "Which currency?"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ecrireEssai(t, filepath.Join(b.projet("Panel").Atelier(), "pilot.pid"), strconv.Itoa(os.Getpid()))
	etat := b.s.texteEtatHub()
	for _, x := range []string{"Projects running now: ", "- [dev] Panel: running", "in the group “" + nom + "”", "- [group] " + nom + ": ", "NEEDS THE OWNER, question: Which currency?"} {
		if !strings.Contains(etat, x) {
			t.Fatalf("%q missing from the state:\n%s", x, etat)
		}
	}

	k := b.s.kitCourant()
	carte := func(j string) (int, string) { return b.poserCarte(t, k, j, "") }
	if c := b.s.carteActionChat(ActionChat{Type: "demarrer_groupe", Projet: nom}); c.Erreur != "This group is not stopped." {
		t.Fatalf("start of a group at work: %q", c.Erreur)
	}
	if c := b.s.carteActionChat(ActionChat{Type: "arreter_groupe", Projet: "nowhere"}); !strings.HasPrefix(c.Erreur, "Unknown group") {
		t.Fatalf("unknown group: %q", c.Erreur)
	}
	stop := `{"type":"arreter_groupe","projet":"` + strings.ToUpper(nom) + `","arret":"pause"}`
	if c, r := b.poserCarte(t, k, stop, "telephone"); c != 403 || b.groupe(id).Arret != "" {
		t.Fatalf("from a device without the permission: %d %s", c, r)
	}
	if c, r := carte(stop); c != 200 || b.groupe(id).Arret != "pause" {
		t.Fatalf("stop the group: %d %s, %q", c, r, b.groupe(id).Arret)
	}
	if etat = b.s.texteEtatHub(); !strings.Contains(etat, "- [group] "+nom+": paused by the owner") {
		t.Fatalf("the state does not say the pause:\n%s", etat)
	}
	if c, r := carte(`{"type":"demarrer_groupe","projet":"` + nom + `"}`); c != 200 || b.groupe(id).Arret != "" {
		t.Fatalf("start the group: %d %s", c, r)
	}
	cles := []string{"“{0}” finishes its milestone, then stops: nothing is lost.", "Unknown group: choose one of Missions.", "This group is not stopped.", "This group is already stopped.",
		"The projects of this group are not created yet: open its mission.", "A group is stopped or started from a device once Remote › Permissions allows missions."}
	for _, a := range []ActionChat{{Type: "arreter_groupe"}, {Type: "demarrer_groupe"}} {
		c := b.s.carteActionChat(a)
		cles = append(append(cles, c.Quoi), c.Acces...)
	}
	for _, m := range accesArretChat {
		for _, x := range m {
			cles = append(cles, x)
		}
	}
	for _, l := range []string{"fr", "es", "de", "it", "pt"} {
		dico := dicoTUI(l)
		for _, c := range cles {
			if dico[c] == "" {
				t.Errorf("%s: no translation of %q", l, c)
			}
		}
	}
}

// poserCarte: j proposed as the home's last message, then launched (from a device when named).
func (b *bancGroupe) poserCarte(t *testing.T, k Kit, j, appareil string) (int, string) {
	t.Helper()
	conv := lireConversation(k, projetAccueil(k))
	conv.Messages = append(conv.Messages, MessageChat{Role: "claude", Texte: "<action>" + j + "</action>"})
	ecrireConversation(k, projetAccueil(k), conv)
	return b.lancer(t, len(conv.Messages)-1, appareil, nil)
}

// The owner talks with the principal lead: what it proposes is a card, applied once when they send it; one written on
// an older contract, or before the group moved on, is refused; before the accord, it prepares the cut again.
func TestGroupeDiscuterChef(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	k := b.s.kitCourant()
	p := projetChef(k, id)
	version := b.groupe(id).Version
	dit := func(v int, reponse string) int {
		conv := lireConversation(k, p)
		conv.Messages = append(conv.Messages, MessageChat{Role: "vous", Texte: "?", Contrat: v}, MessageChat{Role: "claude", Texte: "Here.\n<decision>" + reponse + "</decision>"})
		ecrireConversation(k, p, conv)
		return len(conv.Messages) - 1
	}
	envoyer := func(i int) (int, string) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"index":%d}`, i)))
		r.SetPathValue("id", id)
		r.SetPathValue("action", "appliquer")
		w := httptest.NewRecorder()
		b.s.apiChatChefAgir(w, r)
		return w.Code, w.Body.String()
	}
	i := dit(version, "```json\n"+`{"demandes":[{"projet":"Panel","titre":"Dark theme","texte":"Add a dark theme."}],"contrat":"New contract","projets":[{"nom":"Docs","role":"r","demande":"d"}]}`+"\n```")
	r := httptest.NewRequest("GET", "/", nil)
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	b.s.apiChatChef(w, r)
	if !strings.Contains(w.Body.String(), `"titre":"Dark theme"`) || strings.Contains(w.Body.String(), `"erreur":"`) {
		t.Fatalf("the card: %s", w.Body.String())
	}
	if len(b.groupe(id).Projets) != 2 && b.groupe(id).projet("Docs") != nil || b.groupe(id).Version != version {
		t.Fatal("applied before the owner sent it")
	}
	if c, x := envoyer(i); c != 200 {
		t.Fatalf("send: %d %s", c, x)
	}
	g := b.groupe(id)
	if g.Contrat != "New contract" || g.Version != version+1 || g.projet("Docs") == nil || g.projet("Docs").Etat == "propose" {
		t.Fatalf("not applied: v%d %q %+v", g.Version, g.Contrat, g.Projets)
	}
	if x := g.Messages[len(g.Messages)-1]; x.Genre != "envoi" || !strings.Contains(x.Texte, "Dark theme") {
		t.Errorf("Between the leads does not say it was sent from the talk: %+v", x)
	}
	recu := false
	_ = filepath.WalkDir(b.projet("Panel").Atelier(), func(f string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			x, _ := os.ReadFile(f)
			recu = recu || strings.Contains(string(x), "Add a dark theme.")
		}
		return nil
	})
	if !recu {
		t.Error("Panel did not get its request")
	}
	if c, _ := envoyer(i); c != 409 {
		t.Errorf("sent twice: %d", c)
	}
	cles := []string{"Sent: each project takes its request up at its next cycle.", "The principal lead is cutting the goal into projects: talk with it once its cut is ready."}
	for _, x := range []struct {
		v           int
		dit, attend string
	}{
		{version, `{"contrat":"Older one"}`, "The common contract changed since this proposal: ask the principal lead to write it again."},
		{version + 1, `{"demandes":[{"projet":"Nowhere","titre":"x","texte":"y"}]}`, erreurCarteChef},
		{version + 1, `not json`, erreurCarteChef},
		{version + 1, `{"remarque":"One project only"}`, "The group has moved on since this proposal: ask the principal lead to write it again."},
	} {
		if c, r := envoyer(dit(x.v, x.dit)); c == 200 || !strings.Contains(r, x.attend) {
			t.Errorf("%s: %d %s", x.dit, c, r)
		}
		cles = append(cles, x.attend)
	}
	if g := b.groupe(id); g.Contrat != "New contract" {
		t.Errorf("a refused card changed the contract: %q", g.Contrat)
	}
	m, _ := lireMission(id)
	if x := b.s.texteChefChat(m); !strings.Contains(x, "New contract") || !strings.Contains(x, "### Panel") || strings.Contains(x, "Waiting for you") {
		t.Errorf("what it knows:\n%s", x)
	}
	// before the accord: the cut prepared again from what was settled
	if _, err := modifierGroupe(id, func(m *Mission) error { m.Groupe.Etat = "accord"; return nil }); err != nil {
		t.Fatal(err)
	}
	fond := enFondGroupe
	enFondGroupe = func(func()) {} // the new cut is not asked here
	c, x := envoyer(dit(version+1, `{"remarque":"Panel and Daemon together"}`))
	enFondGroupe = fond
	if g := b.groupe(id); c != 200 || g.Etat != "decoupage" || !strings.Contains(g.Remarque, "Panel and Daemon together") {
		t.Fatalf("the cut again: %d %s, %s %q", c, x, g.Etat, g.Remarque)
	}
	for _, l := range []string{"fr", "es", "de", "it", "pt"} {
		dico := dicoTUI(l)
		for _, c := range cles {
			if dico[c] == "" {
				t.Errorf("%s: no translation of %q", l, c)
			}
		}
	}
	b.s.oublierChatChef(id)
	if len(lireConversation(k, p).Messages) != 0 {
		t.Error("the talk outlived its mission")
	}
}

// Every text of the mission page's i, its tabs and its goal exists in the five other languages (shown through a
// variable: the scan of t("…") does not see them).
func TestGroupeAidesTraduites(t *testing.T) {
	js, err := os.ReadFile(filepath.Join("static", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	_, bloc, _ := strings.Cut(string(js), "const AIDES_GROUPE = {")
	bloc, _, _ = strings.Cut(bloc, "\n};")
	textes := []string{"The goal", "Beta", "Sent from your chat: {0}", "What is this?", "Overview", "Chat with the principal lead"}
	for _, m := range regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`).FindAllStringSubmatch(bloc, -1) {
		textes = append(textes, m[1])
	}
	if len(textes) < 20 {
		t.Fatalf("only %d texts found", len(textes))
	}
	for _, l := range []string{"fr", "es", "de", "it", "pt"} {
		dico := dicoTUI(l)
		for _, x := range textes {
			if dico[x] == "" || strings.Count(dico[x], "**") != strings.Count(x, "**") {
				t.Errorf("%s: %q is not translated", l, x)
			}
		}
	}
}

// A running project's dot says what its pilot does: the phase is given to the group's card and to the project's own.
func TestGroupePhaseQuota(t *testing.T) {
	b := nouveauBancGroupe(t)
	id := b.lancerEssai()
	p := b.projet("Panel")
	ecrireEssai(t, filepath.Join(p.Atelier(), "pilot.pid"), strconv.Itoa(os.Getpid()))
	ecrireEssai(t, filepath.Join(p.Atelier(), "STATE.json"), `{"phase":"quota","reprise_prevue":"18:32"}`)
	m, _ := lireMission(id)
	var v VueMission
	b.s.vueGroupe(m, &v, true)
	for _, x := range v.Membres {
		if x.Nom == "Panel" && (x.Statut != "en_cours" || x.Phase != "quota" || x.Reprise != "18:32") {
			t.Errorf("the group's card: %+v", x)
		}
	}
	for _, e := range (moduleDev{}).Elements(b.s) {
		if e.Projet == "Panel" && (e.Etat != "actif" || e.Phase != "quota") {
			t.Errorf("the project's card: %+v", e)
		}
	}
	// gone without a stop: an error; finished: no error
	_ = os.Remove(filepath.Join(p.Atelier(), "pilot.pid"))
	for phase, veut := range map[string][2]string{"travail": {"inactif", "erreur"}, "termine": {"termine", ""}} {
		ecrireEssai(t, filepath.Join(p.Atelier(), "STATE.json"), `{"phase":"`+phase+`","maj":"2026-12-27T10:00:00Z"}`)
		for _, e := range (moduleDev{}).Elements(b.s) {
			if e.Projet == "Panel" && (e.Etat != veut[0] || e.Phase != veut[1]) {
				t.Errorf("stopped in the phase %s: %+v", phase, e)
			}
		}
	}
}

// The principal lead goes on with the keys of the projects it leads when Settings' are full or without credit, and
// nothing of an AI service stays behind; every key full: the refusal is said.
func TestPrincipalConnexions(t *testing.T) {
	b := nouveauBancGroupe(t)
	b.lancerEssai()
	kit := t.TempDir()
	fiche, err := os.ReadFile(filepath.Join("..", "apis", "deepseek.json"))
	if err != nil {
		t.Fatal(err)
	}
	ecrireEssai(t, filepath.Join(kit, "apis", "deepseek.json"), string(fiche))
	ecrireEssai(t, filepath.Join(kit, ".env"), "LANGUAGE=en\n")
	ecrireEssai(t, fichierConnexions(kit), `{"liste":[{"id":"ds","type":"ia","fiche":"deepseek","secret":"temoin-ds","actif":true},{"id":"max","type":"subscription","secret":"temoin-max","actif":true},{"id":"projet","type":"subscription","secret":"temoin-projet","actif":false}]}`)
	if err := ecrireReglagesProjets(map[string]map[string]string{"Panel": {"connexions": "projet"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(fichierReglagesProjets()) })
	src, faux := filepath.Join(kit, "faux", "main.go"), filepath.Join(kit, "faux", "faux.exe")
	ecrireEssai(t, src, `package main

import (
	"fmt"
	"os"
)

func main() {
	cle := os.Getenv("CLAUDE_CODE_OAUTH_TOKEN") + os.Getenv("ANTHROPIC_AUTH_TOKEN")
	f, _ := os.OpenFile(os.Getenv("FAUX_VUES"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	fmt.Fprintln(f, cle, os.Getenv("ANTHROPIC_BASE_URL") != "")
	f.Close()
	refus := map[string]string{"temoin-ds": "Credit balance is too low", "temoin-max": "You've hit your weekly limit"}[cle]
	if os.Getenv("FAUX_PLEIN") != "" {
		refus = "You've hit your weekly limit"
	}
	fmt.Printf("{\"type\":\"result\",\"is_error\":%v,\"result\":%q}\n", refus != "", refus+"ok")
	if refus != "" {
		os.Exit(1)
	}
}
`)
	if out, err := exec.Command("go", "build", "-o", faux, src).CombinedOutput(); err != nil {
		t.Fatalf("fake claude: %v %s", err, out)
	}
	vues, texte := filepath.Join(kit, "vues"), filepath.Join(kit, "texte")
	ecrireEssai(t, texte, "decide")
	t.Setenv("FAUX_VUES", vues)
	t.Setenv("CLAUDE_BIN", faux)
	for _, k := range append(slices.Clone(variablesClaudeIA), "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "MODEL", "PATH") { // put back after the test
		t.Setenv(k, os.Getenv(k))
		if k != "PATH" {
			_ = os.Unsetenv(k)
		}
	}
	args := []string{kit, texte, b.projet("Daemon").Dossier, b.projet("Panel").Dossier}
	if code := lancerPrincipal(args); code != 0 {
		t.Errorf("one key works: code %d", code)
	}
	if v, _ := os.ReadFile(vues); string(v) != "temoin-ds true\ntemoin-max false\ntemoin-projet false\n" {
		sautSiQuarantaine(t, faux)
		t.Errorf("tried:\n%s", v)
	}
	// a key already known full is not even tried
	for _, k := range []string{"CLAUDE_CODE_OAUTH_TOKEN"} {
		_ = os.Unsetenv(k)
	}
	_ = os.Remove(vues)
	marquerConnexion(kit, "ds", time.Now().Add(time.Hour).Unix(), 0, "", "no credit")
	marquerConnexion(kit, "max", time.Now().Add(time.Hour).Unix(), 0, "seven_day", "full")
	if code := lancerPrincipal(args); code != 0 {
		t.Errorf("known full: code %d", code)
	}
	if v, _ := os.ReadFile(vues); string(v) != "temoin-projet false\n" {
		t.Errorf("known full, tried:\n%s", v)
	}
	t.Setenv("FAUX_PLEIN", "1")
	_ = os.Unsetenv("CLAUDE_CODE_OAUTH_TOKEN")
	if code := lancerPrincipal(args); code != 1 {
		t.Errorf("every key full: code %d", code)
	}
}

// Every key full, the principal lead asks again every 5 minutes at most, however long it lasts; another failure waits
// longer and longer.
func TestPrincipalAttenteQuota(t *testing.T) {
	b := nouveauBancGroupe(t)
	const id = "00000000000000ab"
	for texte, maxi := range map[string]time.Duration{"You've hit your weekly limit": 5 * time.Minute, "Credit balance is too low": 5 * time.Minute, "API Error: getaddrinfo ENOTFOUND api.anthropic.com": 5 * time.Minute, "Claude took too long: try again in a moment": time.Hour} {
		if err := ecrireMission(Mission{ID: id, Phrase: "x", Etat: "lancee", Groupe: &Groupe{Nom: "Games", Etat: "decoupage", Echecs: 8}}); err != nil {
			t.Fatal(err)
		}
		demanderPrincipal = func(*Serveur, string, []string, *directPrincipal) (string, error) { return "", errors.New(texte) }
		b.s.appelerPrincipal(id)
		quand, _ := time.Parse(time.RFC3339, b.groupe(id).Prochain)
		if d := time.Until(quand); d > maxi || d < maxi-time.Minute {
			t.Errorf("%s: tried again in %v", texte, d)
		}
		if n := b.groupe(id).Echecs; (n == 8) != (maxi < time.Hour) {
			t.Errorf("%s: %d failures counted", texte, n)
		}
	}
	// Athanor opened again: at once, whatever was waited for
	b.s.relancerPrincipaux()
	if g := b.groupe(id); g.Prochain != "" || g.Echecs != 0 {
		t.Fatalf("still waits: %q, %d", g.Prochain, g.Echecs)
	}
}

// The principal lead sends only the sections of the contract that change; the rest stays letter for letter.
func TestContratSections(t *testing.T) {
	const c = "# Contract\n\nIntro.\n\n## 1. API\n\nGET /a\n\n```sh\n# 2. Files\n```\n\n### Errors\n\n404\n\n### Limits\n\n10\n\n## 2. Files\n\nzip"
	for nom, x := range map[string]struct {
		l    []SectionContrat
		veut string
	}{
		"one section, its heading without its marks": {[]SectionContrat{{"2. files", "tar"}}, strings.Replace(c, "## 2. Files\n\nzip", "## 2. files\n\ntar", 1)},
		"a sub-section":                {[]SectionContrat{{"### Limits", "### Limits\n\n20"}}, strings.Replace(c, "10", "20", 1)},
		"with one of its sub-sections": {[]SectionContrat{{"## 1. API", "## 1. API\n\nGET /b\n\n### Errors\n\n500"}}, "# Contract\n\nIntro.\n\n## 1. API\n\nGET /b\n\n### Errors\n\n500\n\n### Limits\n\n10\n\n## 2. Files\n\nzip"},
		"a new one":                    {[]SectionContrat{{"## 3. Events", "restart"}}, c + "\n\n## 3. Events\n\nrestart"},
		"one taken away":               {[]SectionContrat{{"### Limits", ""}}, strings.Replace(c, "### Limits\n\n10\n\n", "", 1)},
	} {
		d := DecisionPrincipal{Sections: x.l}
		if err := d.fondreSections(c); err != nil || d.Contrat != x.veut {
			t.Errorf("%s: %v\n%s", nom, err, d.Contrat)
		}
	}
	d := DecisionPrincipal{Sections: []SectionContrat{{"A", "x"}}}
	if d.fondreSections("## A\n\n1\n\n## A\n\n2") == nil || d.Contrat != "" {
		t.Error("two headings of the same name: which one?")
	}

	// whole way: the answer to a lead's request, the contract too long to be written again
	b := nouveauBancGroupe(t)
	const id = "00000000000000ac"
	long := "# C\n\n" + strings.Repeat("x", 59000) + "\n\n## Manifest\n\nprovisional"
	if err := ecrireMission(Mission{ID: id, Phrase: "x", Etat: "lancee", Groupe: &Groupe{Nom: "Games", Etat: "travail", Contrat: long, Version: 23,
		Messages: []MessageGroupe{{ID: "q1", De: "Panel", A: "chef", Genre: "demande", Texte: "Settle the manifest."}}}}); err != nil {
		t.Fatal(err)
	}
	demanderPrincipal = func(_ *Serveur, texte string, _ []string, _ *directPrincipal) (string, error) {
		return `<decision>{"resume":"Settled.","sections":[{"titre":"## Manifest","texte":"## Manifest\n\n` + strings.Repeat("y", 3000) + `"}],"reponses":[{"id":"q1","texte":"Accepted"}]}</decision>`, nil
	}
	b.s.appelerPrincipal(id)
	if g := b.groupe(id); g.Erreur != "" || g.Version != 24 || !strings.HasPrefix(g.Contrat, "# C\n\nxxx") || strings.Contains(g.Contrat, "provisional") || g.Messages[0].Reponse != "Accepted" {
		t.Fatalf("%s %s, version %d, %q", g.Erreur, g.Rejet, g.Version, g.Messages[0].Reponse)
	}
}
