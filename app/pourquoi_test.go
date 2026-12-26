package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestRaisonDeLaPhase: a reason holds for the phase it was given with; a cycle that starts forgets it, so an older
// one never comes back with the same phase set without a reason.
func TestRaisonDeLaPhase(t *testing.T) {
	p := &pilote{}
	m := &MessageMoteur{Cle: "Every connection of this project is at its limit."}
	p.attendre("quota", m)
	if p.raisonEcrite("quota") != m || p.raisonEcrite("erreur") != nil {
		t.Fatal("the reason of its own phase only")
	}
	if p.raisonEcrite("travail") != nil {
		t.Fatal("no reason while it works")
	}
	p.etatPhase = "quota" // a quota wait without a reason of its own
	if p.raisonEcrite("quota") != nil {
		t.Fatal("the reason of before came back")
	}
}

// TestRaisonArretSeuil: a pilot stopped by its quota limit says the limit, what is used, and when it starts again.
func TestRaisonArretSeuil(t *testing.T) {
	d := &depassementQuota{nom: "five_hour", pct: 80, seuil: 70, reinit: time.Now().Add(time.Hour).Unix()}
	if m := raisonArretSeuil(d, connexionClaude{Nom: "Pro"}); m.Args[0] != "70" || m.Args[1] != "80" || m.Args[4] != time.Unix(d.reinit, 0).Format("2006-01-02 15:04") {
		t.Fatalf("%+v", m)
	}
	if d.reinit = 0; strings.Contains(raisonArretSeuil(d, connexionClaude{}).Cle, "starts again") {
		t.Fatal("a reset time nobody gave")
	}
	// STATE.json says which limit, so that the page leads to it, and forgets it once the pilot works again
	projet := Projet{Nom: "demo", Dossier: t.TempDir()}
	p := &pilote{projet: projet.Dossier, etat: projet.Atelier(), prive: t.TempDir()}
	_ = os.MkdirAll(p.etat, 0o755)
	p.attendre("arrete", &MessageMoteur{Cle: "x"})
	p.etatLimite = "duree"
	p.statut("stopped")
	if e, _ := projet.LireEtat(); e.Limite != "duree" || e.Raison == nil {
		t.Fatalf("stopped: %+v", e)
	}
	p.etatPhase = "travail"
	p.statut("works")
	if e, _ := projet.LireEtat(); e.Limite != "" {
		t.Fatalf("working: %+v", e)
	}
}

// TestEtatDitPourquoi: STATE.json says the phase's reason and the troubles the pilot goes on despite, and phases.tsv
// gets one line per change (not one per statut), with the time and its offset.
func TestEtatDitPourquoi(t *testing.T) {
	d := t.TempDir()
	projet := Projet{Nom: "demo", Dossier: d}
	p := &pilote{projet: d, etat: projet.Atelier(), prive: t.TempDir()}
	if err := os.MkdirAll(p.etat, 0o755); err != nil {
		t.Fatal(err)
	}
	p.attendre("demarrage", nil)
	p.statut("Starting: preparing the cycle")
	p.attendre("quota", raisonQuotaPlein("five_hour", connexionClaude{Nom: "Pro"}))
	p.noterSouci("mcp", &MessageMoteur{Cle: "MCP server {0} did not connect: Claude went on without it.", Args: []any{"figma"}})
	p.statut("Quota reached")
	p.statut("Quota reached") // the same phase again: no new line
	e, ok := projet.LireEtat()
	if !ok || e.Phase != "quota" || e.Raison == nil || e.Raison.Cle != "Claude refused: {0} is full on {1}." || len(e.Soucis) != 1 {
		t.Fatalf("STATE.json: %+v", e)
	}
	if f, ok := e.Raison.Args[0].(*MessageMoteur); !ok || f.Cle != "the 5-hour session" || e.Raison.Args[1] != "Pro" {
		t.Fatalf("its arguments: %#v", e.Raison.Args)
	}
	p.oublierSouci("mcp")
	p.etatPhase = "travail"
	p.statut("Claude is working (cycle 1)")
	if e, _ := projet.LireEtat(); e.Raison != nil || len(e.Soucis) != 0 {
		t.Fatalf("working: %+v", e)
	}
	l := QueueFichier(fichierPhases(p.etat), 10)
	var phases []string
	for _, x := range l {
		ch := strings.Split(x, "\t")
		if _, err := time.Parse(time.RFC3339, ch[0]); err != nil {
			t.Fatalf("its time: %q", x)
		}
		phases = append(phases, ch[1])
	}
	if !slices.Equal(phases, []string{"demarrage", "quota", "travail"}) {
		t.Fatalf("phases.tsv: %q", l)
	}
}

// TestJourneeProjet: today's phases from midnight (the one of the evening before goes on), each reason read back,
// and a pilot gone without a stop ends with "arrete".
func TestJourneeProjet(t *testing.T) {
	projet := Projet{Nom: "demo", Dossier: t.TempDir()}
	f := fichierPhases(projet.Atelier())
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	maintenant := time.Date(2026, 12, 2, 15, 0, 0, 0, time.Local)
	h := func(j, hh int) string {
		return time.Date(2026, 12, j, hh, 0, 0, 0, time.Local).Format(time.RFC3339)
	}
	ecrireFichier(t, f, h(1, 20)+"\ttravail\t\n"+h(1, 23)+"\tquota\t\n"+h(2, 8)+"\ttravail\t\n"+
		h(2, 10)+"\tquota\t{\"cle\":\"Claude refused: {0} is full.\",\"args\":[{\"cle\":\"the 5-hour session\"}]}\n"+h(2, 11)+"\ttravail\t\n", 0o644)
	j := journeeProjet(projet, maintenant)
	var phases []string
	for _, x := range j {
		phases = append(phases, x.Debut[11:16]+" "+x.Phase)
	}
	if !slices.Equal(phases, []string{"00:00 quota", "08:00 travail", "10:00 quota", "11:00 travail", "15:00 arrete"}) {
		t.Fatalf("today: %q", phases)
	}
	if r := j[2].Raison; r == nil || r.Cle != "Claude refused: {0} is full." || len(r.Args) != 1 {
		t.Fatalf("the reason: %+v", r)
	}
	if j := journeeProjet(Projet{Nom: "vide", Dossier: t.TempDir()}, maintenant); j != nil {
		t.Fatalf("no file: %v", j)
	}
	// the quota waits (3.4.1): each from its first "quota" line to the next other phase, one still going left out
	ecrireFichier(t, f, h(1, 20)+"\ttravail\t\n"+h(1, 23)+"\tquota\t\n"+h(2, 1)+"\tquota\t{\"cle\":\"x\"}\n"+h(2, 8)+"\tdemarrage\t\n"+
		h(2, 10)+"\tquota\t\n", 0o644)
	if a := attentesQuota(projet); len(a) != 1 || a[0].Debut != h(1, 23) || a[0].Fin != h(2, 8) {
		t.Fatalf("quota waits: %+v", a)
	}
}

// TestArretImprevu: a pilot gone in a working phase, not stopped by the owner, is an unexpected stop; a stop of its
// own (arrete, termine), one asked by the owner, a pilot still running or never started is not.
func TestArretImprevu(t *testing.T) {
	e := func(phase string) Etat { return Etat{Maj: "2026-12-02T10:00:00", Phase: phase} }
	cas := []struct {
		actif bool
		etat  Etat
		lu    bool
		arret string
		oui   bool
	}{
		{false, e("travail"), true, "", true},
		{false, e("demarrage"), true, "", true},
		{false, e("attente"), true, "", true},
		{false, e("arrete"), true, "", false},
		{false, e("termine"), true, "", false},
		{false, e("travail"), true, "pause", false},
		{true, e("travail"), true, "", false},
		{false, Etat{}, false, "", false},
	}
	for _, c := range cas {
		if arretImprevu(c.actif, c.etat, c.lu, c.arret) != c.oui {
			t.Errorf("%+v", c)
		}
	}
}

// TestMcpNonConnectes: the servers the init event says failed or wait for a sign-in; pending and connected are not
// troubles; no init event, nothing known.
func TestMcpNonConnectes(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "cycle.jsonl")
	ecrireFichier(t, f, `{"type":"system","subtype":"hook_started"}`+"\n"+
		`{"type":"system","subtype":"init","mcp_servers":[{"name":"athanor-hub","status":"connected"},{"name":"figma","status":"failed"},{"name":"notion","status":"needs-auth"},{"name":"lent","status":"pending"}]}`+"\n", 0o644)
	if n, ok := mcpNonConnectes(f); !ok || !slices.Equal(n, []string{"figma", "notion"}) {
		t.Fatalf("%v %v", n, ok)
	}
	p := &pilote{}
	p.souciMCP(f)
	if s := p.soucisEcrits(); len(s) != 1 || s[0].Args[0] != "figma, notion" {
		t.Fatalf("the trouble: %+v", s)
	}
	ecrireFichier(t, f, `{"type":"system","subtype":"init","mcp_servers":[{"name":"figma","status":"connected"}]}`+"\n", 0o644)
	p.souciMCP(f)
	if len(p.soucisEcrits()) != 0 {
		t.Fatal("a cycle that connects them all clears it")
	}
	ecrireFichier(t, f, `{"type":"assistant"}`+"\n", 0o644)
	if _, ok := mcpNonConnectes(f); ok {
		t.Fatal("no init event")
	}
}

// TestPublierFichierLuEnMemeTemps: STATE.json replaced while a reader has it open (the app, all the time): the new
// content is there once the reader lets go (Windows refuses the rename meanwhile).
func TestPublierFichierLuEnMemeTemps(t *testing.T) {
	f := filepath.Join(t.TempDir(), "STATE.json")
	ecrireFichier(t, f, "avant", 0o644)
	lecteur, err := os.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(150 * time.Millisecond)
		lecteur.Close()
	}()
	if err := publierFichier(f, []byte("après")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "après" {
		t.Fatalf("%q", b)
	}
}

// TestGitHubRepare: a failed automatic push stays a trouble until a push recorded after it went through (the GitHub
// page's Push now); a failure recorded after it, or an older success, keeps it.
func TestGitHubRepare(t *testing.T) {
	t.Setenv("ATHANOR_GITHUB_DIR", filepath.Join(t.TempDir(), "github"))
	projet := t.TempDir()
	p := &pilote{projet: projet}
	d := dossierGH(projet)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	dernier := func(resultat string, quand time.Time) {
		f := filepath.Join(d, "dernier.json")
		ecrireFichier(t, f, `{"resultat":"`+resultat+`"}`, 0o644)
		if err := os.Chtimes(f, quand, quand); err != nil {
			t.Fatal(err)
		}
	}
	dernier("ok", time.Now().Add(-time.Hour)) // an older success
	p.souciGitHub(1)
	if p.githubRepare() || len(p.soucisEcrits()) != 1 {
		t.Fatal("a success older than the failure cleared it")
	}
	dernier("erreur", time.Now().Add(time.Minute))
	if p.githubRepare() || len(p.soucisEcrits()) != 1 {
		t.Fatal("a later failure cleared it")
	}
	dernier("ok", time.Now().Add(2*time.Minute))
	if !p.githubRepare() || len(p.soucisEcrits()) != 0 {
		t.Fatal("the push done by hand did not clear it")
	}
	if p.githubRepare() {
		t.Fatal("nothing left to clear")
	}
}
