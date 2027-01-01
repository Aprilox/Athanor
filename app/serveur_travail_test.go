package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// bancTravail: an in-memory SSH server whose commands really run in bash, in a home folder of their own, and a project
// linked to it; the hub's loop turns.
type bancTravail struct {
	t       *testing.T
	s       *Serveur
	appel   func(string, map[string]any) (int, map[string]any)
	ssh     *serveurSSHMemoire
	id      string // the server
	maison  string // its home folder
	pr      Projet
	couper  atomic.Bool // the connection drops while the command runs
	coupure atomic.Bool // once, a second after the command started; the server answers again 1.5 s later
	mission string
	prepare atomic.Pointer[chan struct{}] // the server gets ready until it is closed
}

func nouveauBancTravail(t *testing.T, conteneur ...string) *bancTravail {
	for _, x := range []string{"bash", "git", "tar", "timeout"} {
		if _, err := exec.LookPath(x); err != nil {
			t.Skip(x + " missing")
		}
	}
	s, appel, _ := serveursAjoutTest(t)
	motDePasseCoffreTest(t, s)
	_ = os.Remove(s.acces.chemin)
	s.chargerAcces()
	b := &bancTravail{t: t, s: s, appel: appel, maison: t.TempDir()}
	// what the test's processes leave open on Windows is given time to close
	t.Cleanup(func() { time.Sleep(200 * time.Millisecond) })
	signer, prive := nouvelleCleSSH(t)
	b.ssh = lancerSSHMemoire(t, signer.PublicKey(), "", func(cmd string, entree []byte) (string, int) {
		if b.couper.Load() && strings.Contains(cmd, "ATHANOR_REMOTE=1") {
			b.ssh.couper(true)
			return "", 0
		}
		coupure := strings.Contains(cmd, "ATHANOR_REMOTE=1") && b.coupure.CompareAndSwap(true, false)
		if p := b.prepare.Load(); p != nil && strings.Contains(cmd, "apt-get install") {
			<-*p
		}
		c := exec.Command("bash", "-c", cmd)
		c.Env = append(os.Environ(), "HOME="+filepath.ToSlash(b.maison), "CHERE_INVOKING=1", "MSYS2_ARG_CONV_EXCL=*", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_CEILING_DIRECTORIES="+filepath.ToSlash(b.maison))
		c.Stdin = strings.NewReader(string(entree))
		if coupure {
			_ = c.Start()
			time.Sleep(time.Second)
			_ = c.Process.Kill()
			_ = c.Wait()
			b.ssh.couper(true)
			time.AfterFunc(1500*time.Millisecond, func() { b.ssh.couper(false) }) // long enough to be read and said
			return "", 0
		}
		out, _ := c.CombinedOutput()
		return string(out), c.ProcessState.ExitCode()
	})
	e, err := s.coffre.Ajouter(EntreeCoffre{Nom: "SSH vm", Famille: "secret", Type: "ssh", Portee: "infra"}, string(prive))
	if err != nil {
		t.Fatal(err)
	}
	b.id = aleatoire(8)
	b.pr = fauxProjet(t, t.TempDir(), "Mon Projet", 3, 1)
	gitGroupe(t, b.pr.Dossier, "init", "-q")
	gitGroupe(t, b.pr.Dossier, "config", "core.autocrlf", "false")
	b.ecrire(".gitignore", ".athanor/\nnode_modules/\n.env\n")
	b.ecrire("a.txt", "un\n")
	b.ecrire("vieux.txt", "x\n")
	b.ecrire(".env", "TOKEN=temoin-env\n")
	b.ecrire(".athanor/check.sh", "test -f a.txt && [ -z \"$2\" ] && echo CHECK: PASSED\n")
	b.ecrire(".athanor/outils/noms.sh", "echo outil\n")
	b.ecrire(".athanor/secrets.env", "temoin-secret\n")
	b.ecrire(".athanor/logs/gros.log", "journal\n")
	gitGroupe(t, b.pr.Dossier, "add", "-A")
	gitGroupe(t, b.pr.Dossier, "commit", "-q", "-m", "un")
	s.mu.Lock()
	s.config.Projets = []Projet{b.pr}
	s.mu.Unlock()
	if err := modifierServeurs(func(l []ServeurInventaire) ([]ServeurInventaire, error) {
		x := ServeurInventaire{ID: b.id, Nom: "vm", Hote: b.ssh.hote, Port: b.ssh.port, Utilisateur: "athanor", Cle: e.ID, EmpreinteHote: b.ssh.empreinte,
			Roles: []string{}, Cree: time.Now(), Vu: time.Now(), Etat: "ok"}
		for _, c := range conteneur { // a real server instead
			hote, port, _ := net.SplitHostPort(c)
			x.Hote, x.Auth = hote, "mot_de_passe"
			x.Port, _ = strconv.Atoi(port)
			if x.EmpreinteHote, _, err = empreinteHoteSSH(t.Context(), x.Hote, x.Port); err != nil {
				return nil, err
			}
			v, err := s.coffre.Ajouter(EntreeCoffre{Nom: "mdp vm", Famille: "secret", Type: "autre", Portee: "infra"}, motDePasseConteneurSSH)
			if err != nil {
				return nil, err
			}
			x.Cle = v.ID
		}
		return append(l, x), nil
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROJECT", b.pr.Dossier)
	fin, arret := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(arret)
		for {
			select {
			case <-fin:
				return
			case <-b.ssh.commandes: // never full
			case <-time.After(50 * time.Millisecond):
				s.avancerTravaux()
			}
		}
	}()
	t.Cleanup(func() { close(fin); <-arret })
	return b
}

func (b *bancTravail) ecrire(f, contenu string) {
	f = filepath.Join(b.pr.Dossier, filepath.FromSlash(f))
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	ecrireEssai(b.t, f, contenu)
}

func (b *bancTravail) lier(corps map[string]any) (int, map[string]any) {
	return b.appel("/api/serveurs/"+b.id+"/travail", corps)
}

// lancer: athanor remote as Claude runs it: its exit code and its output, both streams.
func (b *bancTravail) lancer(args ...string) (int, string) {
	b.t.Helper()
	f, err := os.CreateTemp(b.t.TempDir(), "sortie")
	if err != nil {
		b.t.Fatal(err)
	}
	so, se := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = f, f
	code := lancerDistant(args)
	os.Stdout, os.Stderr = so, se
	f.Close()
	x, _ := os.ReadFile(f.Name())
	return code, string(x)
}

func (b *bancTravail) attendre(quoi string, f func() bool) {
	b.t.Helper()
	for debut := time.Now(); !f(); time.Sleep(20 * time.Millisecond) {
		if time.Since(debut) > 20*time.Second {
			b.t.Fatal("never: " + quoi)
		}
	}
}

func (b *bancTravail) offert() bool { return len(lireOfferts(b.pr.Atelier())) == 1 }

// TestServeurTravail: linked by the owner, the project's commands run there on the project as it is now, only what
// changed is sent, no secret leaves, the files asked for come back, and the page sees it all.
func TestServeurTravail(t *testing.T) {
	b := nouveauBancTravail(t)
	if code, out := b.lancer("true"); code != codeIndisponible || !strings.Contains(out, "no compute server") {
		t.Fatalf("without a server: %d %s", code, out)
	}
	if x := consigneTravail(b.pr.Atelier()); x != "" {
		t.Fatal("instructions without a server: " + x)
	}
	lien := map[string]any{"actif": true, "usage": "Pas de carte graphique.\nNe touche pas à /srv.", "projets": []string{"mon projet"}}
	if code, v := b.lier(lien); code != 401 {
		t.Fatalf("linked without the owner's proof: %d %v", code, v)
	}
	lien["mot_de_passe"] = "mdp-test"
	if code, v := b.lier(lien); code != 200 {
		t.Fatalf("link: %d %v", code, v)
	}
	b.attendre("the server offered to the project", b.offert)
	b.attendre("the server looked at", func() bool { return b.s.etatTravailDe(b.id).Coeurs > 0 })

	b.ecrire("neuf.txt", "neuf\n") // not committed
	b.ecrire("a.txt", "deux\n")
	_ = os.Remove(filepath.Join(b.pr.Dossier, "vieux.txt"))
	code, out := b.lancer(`cat a.txt neuf.txt; ls -A . .athanor; bash .athanor/outils/noms.sh; echo "remote=$ATHANOR_REMOTE"; mkdir -p dist node_modules .git/x; echo fait > dist/r.txt; echo dep > node_modules/d; exit 7`)
	if code != 7 || !strings.Contains(out, "deux\nneuf\n") || !strings.Contains(out, "outil\n") || !strings.Contains(out, "remote=1") {
		t.Fatalf("first command: %d %s", code, out)
	}
	for _, x := range []string{"vieux.txt", ".env", "secrets.env", "gros.log"} {
		if strings.Contains(out, x) {
			t.Errorf("%s was sent:\n%s", x, out)
		}
	}
	distant := filepath.Join(b.maison, "athanor", "mon-projet")
	if x, _ := os.ReadFile(filepath.Join(distant, "node_modules", "d")); string(x) != "dep\n" {
		t.Error("the ignored files are not there")
	}

	// only the change is sent, the ignored files stay, and what is asked for comes back
	b.ecrire("a.txt", "trois\n")
	if code, out = b.lancer("--bring", "dist", `cat a.txt node_modules/d; [ ! -e dist ] || echo reste; mkdir -p dist; echo fait > dist/r.txt; git ls-files | sort | tr '\n' ' '`); code != 0 || !strings.Contains(out, "trois\ndep\n") || strings.Contains(out, "reste") || !strings.Contains(out, ".gitignore a.txt neuf.txt") {
		t.Fatalf("second command: %d %s", code, out)
	}
	if x, _ := os.ReadFile(filepath.Join(b.pr.Dossier, "dist", "r.txt")); string(x) != "fait\n" {
		t.Error("dist was not brought back")
	}
	_ = os.RemoveAll(filepath.Join(b.pr.Dossier, "dist"))
	if code, out = b.lancer("--bring", "absent", "true"); code != 1 || !strings.Contains(out, "nothing was brought back") {
		t.Errorf("a missing file brought back: %d %s", code, out)
	}
	if code, _ = b.lancer("--bring", ".git/hooks", "true"); code != 2 {
		t.Error(".git may be brought back")
	}
	if code, out = b.lancer("printf", "%s|", "a b", "c'd"); code != 0 || !strings.Contains(out, "a b|c'd|") {
		t.Errorf("several arguments: %d %s", code, out)
	}

	// the full check there counts as the full check, and a computer kept by another project does not refuse it
	if code, out = b.lancer("bash .athanor/check.sh"); code != 0 || !strings.Contains(out, "CHECK: PASSED") {
		t.Errorf("full check: %d %s", code, out)
	}
	_, v := b.appelGet("/api/serveurs/" + b.id)
	w := v["travaux"].(map[string]any)
	l := w["travaux"].([]any)
	if d := l[0].(map[string]any); len(l) != 5 || d["commande"] != "bash .athanor/check.sh" || d["etat"] != "fini" || w["raison"] != "" {
		t.Errorf("on the page: %v", v["travaux"])
	}
	if _, v = b.appelGet("/api/serveurs/" + b.id + "/travaux/" + l[0].(map[string]any)["id"].(string)); !strings.Contains(v["sortie"].(string), "CHECK: PASSED") {
		t.Errorf("its output: %v", v)
	}
	if x := consigneTravail(b.pr.Atelier()); !strings.Contains(x, "**vm**") || !strings.Contains(x, "  > Pas de carte graphique.\n  > Ne touche pas à /srv.") || strings.Contains(x, "Unavailable") {
		t.Error("instructions: " + x)
	}
	if r, _ := os.ReadDir(filepath.Join(b.pr.Atelier(), dossierDistant)); len(r) != 1 {
		t.Errorf("files left behind: %v", r)
	}

	// carried out once, even when its reply is gone before its request
	id := l[0].(map[string]any)["id"].(string)
	r, _ := ouvrirAtelier(b.pr)
	defer r.Close()
	_ = ecrireJSONRacine(r, dossierDistant+"/"+id+".json", demandeTravail{T: time.Now(), Commande: "true"})
	time.Sleep(300 * time.Millisecond)
	if b.s.travailActif(id) != nil {
		t.Error("run a second time")
	}

	// unlinked: nothing more
	if code, _ := b.lier(map[string]any{"actif": false}); code != 200 {
		t.Fatal("unlink refused")
	}
	b.attendre("the server taken away", func() bool { return !b.offert() })
}

func (b *bancTravail) appelGet(chemin string) (int, map[string]any) {
	r := httptest.NewRequest("GET", chemin, nil)
	p := strings.Split(strings.TrimPrefix(chemin, "/api/serveurs/"), "/")
	r.SetPathValue("id", p[0])
	w := httptest.NewRecorder()
	if len(p) > 1 {
		r.SetPathValue("travail", p[2])
		b.s.apiTravailSortie(w, r)
	} else {
		b.s.apiServeur(w, r)
	}
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

// TestServeurTravailPanne: a server that is off, or cut in the middle of a test, sends the project back to this computer
// with the reason, shown on the page, and is used again once it answers.
func TestServeurTravailPanne(t *testing.T) {
	b := nouveauBancTravail(t)
	if code, v := b.lier(map[string]any{"actif": true, "usage": "tests", "projets": []string{"Mon Projet"}, "mot_de_passe": "mdp-test"}); code != 200 {
		t.Fatalf("link: %d %v", code, v)
	}
	b.attendre("the server offered to the project", b.offert)
	b.attendre("the server looked at", func() bool { return b.s.etatTravailDe(b.id).Coeurs > 0 })

	// a new machine where git is being installed: Athanor says at once that it has the command
	pret := make(chan struct{})
	b.prepare.Store(&pret)
	fini := make(chan string)
	go func() { _, out := b.lancer("echo installe"); fini <- out }()
	b.attendre("the command taken while the server gets ready", func() bool {
		l, _ := filepath.Glob(filepath.Join(b.pr.Atelier(), dossierDistant, "*.reply"))
		x, _ := os.ReadFile(append(l, "")[0])
		return strings.Contains(string(x), "vm gets ready")
	})
	b.prepare.Store(nil)
	close(pret)
	if out := <-fini; !strings.Contains(out, "installe") {
		t.Errorf("a new machine: %s", out)
	}

	// the connection cut while it runs: the command goes on there, and its whole output and its code come back
	avant, pas := delaiReprise, pasReprise
	t.Cleanup(func() { delaiReprise, pasReprise = avant, pas })
	delaiReprise, pasReprise = 20*time.Second, 50*time.Millisecond
	b.coupure.Store(true)
	if code, out := b.lancer("echo avant; sleep 3; echo apres; exit 5"); code != 5 || !strings.Contains(out, "avant\napres\n") || !strings.Contains(out, "goes on there") {
		t.Errorf("a short cut: %d %s", code, out)
	}
	if e := b.s.etatTravailDe(b.id); e.Raison != "" {
		t.Errorf("back, and still said unavailable: %s", e.Raison)
	}

	delaiReprise = 300 * time.Millisecond
	b.couper.Store(true)
	code, out := b.lancer("bash .athanor/check.sh")
	if code != codeIndisponible || !strings.Contains(out, errTravailLiaison.Error()) || !strings.Contains(out, "on this computer") {
		t.Fatalf("cut in the middle: %d %s", code, out)
	}
	if code, out = b.lancer("true"); code != codeIndisponible { // known down: answered at once
		t.Fatalf("while it is off: %d %s", code, out)
	}
	b.s.sonderTravail(b.srv())
	if e := b.s.etatTravailDe(b.id); e.Raison != errServeurInjoignable.Error() || e.Coeurs == 0 {
		t.Errorf("shown: %+v", e)
	}
	b.attendre("the reason in the instructions", func() bool { return strings.Contains(consigneTravail(b.pr.Atelier()), "Unavailable at the last look") })
	b.couper.Store(false)
	b.ssh.couper(false)
	b.s.sonderTravail(b.srv())
	if code, out = b.lancer("echo revenu"); code != 0 || !strings.Contains(out, "revenu") {
		t.Errorf("back: %d %s", code, out)
	}

	// Athanor restarted while the command ran: said, never waited for
	id := aleatoire(6)
	r, _ := ouvrirAtelier(b.pr)
	defer r.Close()
	_ = ecrireJSONRacine(r, dossierDistant+"/"+id+".reply", reponseTravail{Etat: "en_cours"})
	_ = ecrireJSONRacine(r, dossierDistant+"/"+id+".json", demandeTravail{T: time.Now(), Commande: "true"})
	b.attendre("the restart said", func() bool {
		var x reponseTravail
		return lireJSONRacine(r, dossierDistant+"/"+id+".reply", &x) == nil && x.Etat == "fini" && x.Raison == errTravailRelance.Error()
	})
}

func (b *bancTravail) srv() ServeurInventaire {
	l, _ := lireServeurs()
	return l[slices.IndexFunc(l, func(x ServeurInventaire) bool { return x.ID == b.id })]
}

// TestServeurTravailPlaces: one full check at a time on a server, the oldest first; another command goes beside it, in a
// copy of its own; one abandoned is cut.
func TestServeurTravailPlaces(t *testing.T) {
	b := nouveauBancTravail(t)
	if code, v := b.lier(map[string]any{"actif": true, "usage": "tests", "projets": []string{"Mon Projet"}, "mot_de_passe": "mdp-test"}); code != 200 {
		t.Fatalf("link: %d %v", code, v)
	}
	b.attendre("the server offered", b.offert)
	b.s.travaux.Lock()
	coupe := false
	b.s.travaux.liste = append(b.s.travaux.liste, &travailDistant{ID: "aaaaaaaaaaaa", Serveur: b.id, Projet: "Autre", Debut: time.Now(), seul: true, dossier: "mon-projet", annuler: func() { coupe = true }})
	b.s.travaux.Unlock()
	if code, out := b.lancer("pwd"); code != 0 || !strings.Contains(out, "mon-projet--2") {
		t.Errorf("beside a full check: %d %s", code, out)
	}
	fini := make(chan string)
	go func() {
		_, out := b.lancer("bash .athanor/check.sh")
		fini <- out
	}()
	r, _ := ouvrirAtelier(b.pr)
	defer r.Close()
	b.attendre("the second full check waits", func() bool {
		l, _ := filepath.Glob(filepath.Join(b.pr.Atelier(), dossierDistant, "*.reply"))
		x, _ := os.ReadFile(append(l, "")[0])
		return strings.Contains(string(x), "Autre runs a full check on vm")
	})
	time.Sleep(time.Second) // the command reads its reply every 250 ms: it says it before its turn comes
	b.s.arreterTravaux(func(x *travailDistant) bool { return x.Projet == "Autre" })
	b.s.travaux.Lock()
	if !coupe {
		t.Error("not cut")
	}
	b.s.travaux.liste[0].Fin = time.Now()
	b.s.travaux.Unlock()
	if out := <-fini; !strings.Contains(out, "waits for its turn") || !strings.Contains(out, "CHECK: PASSED") {
		t.Error("its turn: " + out)
	}
}

// TestServeurTravailRegles: a compute server never serves a deployment nor production, and a mission's server is offered to
// its projects.
func TestServeurTravailRegles(t *testing.T) {
	b := nouveauBancTravail(t)
	m := Mission{ID: "abcdef123456", Phrase: "x", Groupe: &Groupe{Nom: "Le groupe", Etat: "travail", Projets: []ProjetGroupe{{Nom: "Mon Projet", Etat: "lie"}}}}
	if err := ecrireMission(m); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dossierMissions()) })
	corps := map[string]any{"actif": true, "usage": "tests", "missions": []string{m.ID}, "mot_de_passe": "mdp-test"}
	for _, x := range []map[string]any{{"usage": " "}, {"projets": []string{"inconnu"}}, {"missions": []string{"absente"}}} {
		c := map[string]any{"actif": true, "usage": "tests", "mot_de_passe": "mdp-test"}
		for k, v := range x {
			c[k] = v
		}
		if code, v := b.lier(c); code != 400 {
			t.Errorf("%v: %d %v", x, code, v)
		}
	}
	if code, v := b.lier(corps); code != 200 {
		t.Fatalf("link: %d %v", code, v)
	}
	b.attendre("the mission's server offered to its project", b.offert)
	if code, v := b.appel("/api/serveurs/"+b.id, map[string]any{"roles": []string{"prod"}}); code != 400 || v["erreur_key"] != errTravailProd.Error() {
		t.Errorf("production given to a compute server: %d %v", code, v)
	}
	// one project of the mission left out: it goes on on this computer, and giving it back needs the password again
	corps["exclus"] = []string{"Mon Projet", "parti"}
	if code, v := b.lier(corps); code != 200 {
		t.Fatalf("a project left out: %d %v", code, v)
	}
	b.attendre("the server taken back from it", func() bool { return !b.offert() })
	if x := b.srv().Travail; !slices.Equal(x.Exclus, []string{"Mon Projet"}) || !x.pour("Un autre", m.ID) || x.pour("mon projet", m.ID) {
		t.Errorf("left out: %+v", x)
	}
	delete(corps, "exclus")
	delete(corps, "mot_de_passe")
	if code, _ := b.lier(corps); code == 200 {
		t.Error("given back without the password")
	}
	corps["mot_de_passe"] = "mdp-test"
	if code, v := b.lier(corps); code != 200 {
		t.Fatalf("given back: %d %v", code, v)
	}
	b.attendre("offered again", b.offert)
	delete(corps, "mot_de_passe")
	corps["usage"] = "tests, sans carte graphique"
	if code, v := b.lier(corps); code != 200 { // its use alone: no password
		t.Errorf("use changed: %d %v", code, v)
	}
	_ = modifierServeurs(func(l []ServeurInventaire) ([]ServeurInventaire, error) {
		i := slices.IndexFunc(l, func(x ServeurInventaire) bool { return x.ID == b.id })
		l[i].Travail, l[i].Roles = nil, []string{"prod"}
		return l, nil
	})
	corps["mot_de_passe"] = "mdp-test"
	if code, v := b.lier(corps); code != 400 || v["erreur_key"] != errTravailProd.Error() {
		t.Errorf("a production server made a compute server: %d %v", code, v)
	}
}

// TestGardeServeurCalcul: while the compute server is free, a check does not run here; with it off, just refused, or for
// what needs this computer, it does.
func TestGardeServeurCalcul(t *testing.T) {
	p := t.TempDir()
	t.Setenv("PROJECT", p)
	etat := filepath.Join(p, ".athanor")
	_ = os.MkdirAll(filepath.Join(etat, dossierDistant), 0o755)
	offrir := func(raison string) {
		b, _ := json.Marshal([]serveurOffert{{ID: "a", Nom: "vm", Usage: "tests", etatTravail: etatTravail{Systeme: "Debian", Raison: raison}}})
		ecrireEssai(t, filepath.Join(etat, filepath.FromSlash(fichierOfferts)), string(b))
	}
	quick := `cd "$PROJECT"; timeout 1200 bash .athanor/check.sh quick '^(TestA|TestB)$' > .athanor/.verif/r.log 2>&1`
	if gardeServeurCalcul(quick) != "" {
		t.Error("refused without a server")
	}
	offrir("")
	for c, refuse := range map[string]bool{
		quick: true, "bash .athanor/check.sh": true, "(bash .athanor/check.sh; echo $?) > f": true, "A=1 bash .athanor/check.sh": true,
		"ATHANOR_LOCAL=1 bash .athanor/check.sh quick x": false, "athanor remote 'bash .athanor/check.sh' > f 2>&1": false,
		"timeout 6900 athanor remote --alone 'a; b && bash .athanor/check.sh quick; bash .athanor/check.sh quick deploy' > f 2>&1; echo $?": false,
		`C:/x/athanor.exe remote --bring d "echo \"x\"; bash .athanor/check.sh"`:                                                            false,
		"athanor remote 'true'; bash .athanor/check.sh quick":                                                                               true,
		"athanor remote 'true' > f\nbash .athanor/check.sh quick":                                                                           true,
		`ps -ef | grep "bash .athanor/check.sh quick"`:                                                                                      false, "sed -n 1,60p .athanor/check.sh": false, "bash scripts/autre.sh": false,
	} {
		if (gardeServeurCalcul(c) != "") != refuse {
			t.Errorf("refused=%v: %s", !refuse, c)
		}
	}
	if s := pointDeDepart(p, etat, nil, cadenceCheck{}); !strings.Contains(s, "**Compute server:** vm answers") || !strings.Contains(consigneTravail(etat), "**This computer is given back.**") {
		t.Errorf("where things stand: %s", s)
	}
	repli := filepath.Join(etat, filepath.FromSlash(fichierRepli))
	ecrireEssai(t, repli, "off\n")
	if gardeServeurCalcul(quick) != "" {
		t.Error("refused just after the server could not run it")
	}
	_ = os.Chtimes(repli, time.Now().Add(-time.Minute), time.Now().Add(-time.Minute))
	if offrir(""); gardeServeurCalcul(quick) == "" {
		t.Error("the server came back after the refusal: this computer is still used")
	}
	_ = os.Chtimes(repli, time.Now().Add(-dureeRepli), time.Now().Add(-dureeRepli))
	if gardeServeurCalcul(quick) == "" {
		t.Error("never sent back to the server")
	}
	offrir("off")
	if gardeServeurCalcul(quick) != "" {
		t.Error("refused while the server is off")
	}
	b, _ := json.Marshal([]serveurOffert{{ID: "a", Nom: "vm", etatTravail: etatTravail{Systeme: "Debian"}, Occupe: "Autre has it to itself"}})
	ecrireEssai(t, filepath.Join(etat, filepath.FromSlash(fichierOfferts)), string(b))
	if gardeServeurCalcul(quick) != "" || !strings.Contains(consigneTravail(etat), "**When this cycle started, Autre has it to itself:**") {
		t.Error("refused while another project has the server to itself")
	}
	if distantEnCours(etat) {
		t.Error("the list of servers taken for a command under way")
	}
	ecrireEssai(t, filepath.Join(etat, dossierDistant, "0123456789ab.json"), "{}")
	if !distantEnCours(etat) {
		t.Error("a command under way not seen")
	}
}

// TestServeurTravailDeverrouille: unlocking looks at once at a server that could not be used, and only at it.
func TestServeurTravailDeverrouille(t *testing.T) {
	ancien := sondeAuto
	sondeAuto = true
	t.Cleanup(func() { sondeAuto = ancien })
	s := nouveauServeur(Config{Kit: t.TempDir()})
	s.travaux.etats = map[string]etatTravail{"ferme": {Raison: errCoffreVerrouille.Error()}, "bon": {}}
	s.travaux.sondes = map[string]time.Time{"ferme": time.Now(), "bon": time.Now()}
	if s.aSonder("ferme", true) {
		t.Fatal("looked at twice in a row")
	}
	s.resonderTravail()
	if !s.aSonder("ferme", false) || s.aSonder("bon", true) {
		t.Error("after the unlock")
	}
}

// TestServeurPris: a command that keeps the server to itself is told to the other projects, never to its own.
func TestServeurPris(t *testing.T) {
	s := nouveauServeur(Config{Kit: t.TempDir()})
	s.travaux.liste = []*travailDistant{{Serveur: "a", Projet: "Daemon", seul: true}, {Serveur: "b", Projet: "Daemon"}}
	if s.serveurPris("a", "Website") != "Daemon has it to itself" || s.serveurPris("a", "Daemon") != "" || s.serveurPris("b", "Website") != "" {
		t.Error("who has the server to itself")
	}
	for range placesTravail - 1 {
		s.travaux.liste = append(s.travaux.liste, &travailDistant{Serveur: "b", Projet: "Website"})
	}
	if s.serveurPris("b", "Website") == "" {
		t.Error("every place is taken: said free")
	}
}

// TestPlusieursServeurs: with several servers, every command names its own; a name mistaken runs nothing, here or there.
func TestPlusieursServeurs(t *testing.T) {
	p := t.TempDir()
	t.Setenv("PROJECT", p)
	etat := filepath.Join(p, ".athanor")
	_ = os.MkdirAll(filepath.Join(etat, dossierDistant), 0o755)
	offrir := func(l ...serveurOffert) {
		b, _ := json.Marshal(l)
		ecrireEssai(t, filepath.Join(etat, filepath.FromSlash(fichierOfferts)), string(b))
	}
	pret := etatTravail{Systeme: "Debian"}
	docker, gpu := serveurOffert{Nom: "NODE DOCKER - A", Usage: "Docker", etatTravail: pret}, serveurOffert{Nom: "gpu", Usage: "3D", etatTravail: pret}
	offrir(docker, gpu)
	b := &bancTravail{t: t}
	for _, args := range [][]string{{"true"}, {"--on", "absent", "true"}} {
		if code, out := b.lancer(args...); code != 2 || !strings.Contains(out, "- NODE DOCKER - A: Docker\n- gpu: 3D") {
			t.Errorf("%v: %d %s", args, code, out)
		}
	}
	if _, err := os.Stat(filepath.Join(etat, filepath.FromSlash(fichierRepli))); err == nil {
		t.Error("a missing name lets the checks through here")
	}
	if code, out := b.lancer("--on", "node docker - a", "true"); code != codeIndisponible || !strings.Contains(out, "it did not run on") {
		t.Errorf("the right name: %d %s", code, out)
	}
	_ = os.Remove(filepath.Join(etat, filepath.FromSlash(fichierRepli)))
	if r := gardeServeurCalcul("bash .athanor/check.sh quick"); !strings.Contains(r, "NODE DOCKER - A, gpu") || !strings.Contains(r, "--on 'NAME' 'bash") {
		t.Error("refusal: " + r)
	}
	if gardeServeurCalcul("athanor remote --on 'NODE DOCKER - A' 'npm ci; bash .athanor/check.sh quick'") != "" {
		t.Error("refused although sent there")
	}
	if c := consigneTravail(etat); !strings.Contains(c, "every command names its own") {
		t.Error("instructions: " + c)
	}
	offrir(docker)
	if strings.Contains(consigneTravail(etat), "every command names its own") || optionServeur(etat) != "" {
		t.Error("a name asked with one server")
	}
}

// TestHistoriqueSecret: a secret file removed from the project is still in its old commits: they stay here.
func TestHistoriqueSecret(t *testing.T) {
	d := t.TempDir()
	gitGroupe(t, d, "init", "-q")
	commit := func(f string) {
		t.Helper()
		ecrireEssai(t, filepath.Join(d, f), "x\n")
		gitGroupe(t, d, "add", "-A")
		gitGroupe(t, d, "commit", "-q", "-m", "plus "+f)
		_ = os.Remove(filepath.Join(d, f))
		ecrireEssai(t, filepath.Join(d, "a.txt"), f)
		gitGroupe(t, d, "add", "-A")
		gitGroupe(t, d, "commit", "-q", "-m", "moins "+f)
	}
	for _, f := range []string{"b.txt", ".env.example", "secrets.go"} {
		if commit(f); historiqueEnvoye(d, "") == "" {
			t.Error(f + ": the history is kept here")
		}
	}
	avant := sortieGit(d, "rev-parse", "HEAD")
	if commit(".env"); historiqueEnvoye(d, "") != "" || historiqueEnvoye(d, "^"+avant+"\n") != "" {
		t.Error("the old commits hold a secret, and go")
	}
}

// TestServeurTravailHistorique: the copy on the server has the project's commits, whether its files have changed since or not.
func TestServeurTravailHistorique(t *testing.T) {
	b := nouveauBancTravail(t)
	if code, v := b.lier(map[string]any{"actif": true, "usage": "tests", "projets": []string{"Mon Projet"}, "mot_de_passe": "mdp-test"}); code != 200 {
		t.Fatalf("link: %d %v", code, v)
	}
	b.attendre("the server offered", b.offert)
	log := func() string {
		t.Helper()
		code, out := b.lancer("git log --format=%s; git fsck --connectivity-only 2>&1 | grep -c missing; cat suite.txt")
		if code != 0 {
			t.Fatalf("%d %s", code, out)
		}
		return out
	}
	commit := func(texte string) {
		b.ecrire("suite.txt", texte)
		gitGroupe(t, b.pr.Dossier, "add", "-A")
		gitGroupe(t, b.pr.Dossier, "commit", "-q", "-m", texte)
	}
	commit("deux")
	if out := log(); !strings.Contains(out, "deux\nun\n0\ndeux") || strings.Contains(out, "as sent") {
		t.Errorf("nothing changed since the commit: %s", out)
	}
	b.ecrire("suite.txt", "en cours")
	if out := log(); !strings.Contains(out, "as sent to the compute server\ndeux\nun\n0\nen cours") {
		t.Errorf("changed, not committed: %s", out)
	}
	commit("trois")
	if out := log(); !strings.Contains(out, "trois\ndeux\nun\n0\ntrois") || strings.Contains(out, "as sent") {
		t.Errorf("committed since: %s", out)
	}
	// what a project wrote to bring its history there, when Athanor did not
	if _, out := b.lancer(`git fetch -q . +HEAD:refs/heads/h; git replace -f --graft "$(git rev-list --max-parents=0 HEAD)" h; git log --reverse --format=%s -- suite.txt`); !strings.Contains(out, "\ndeux\ntrois\n") || strings.Contains(out, "\nun\n") {
		t.Errorf("history grafted on itself: %s", out)
	}
}

// TestPremierContact: a server that refuses the first tries is not said unreachable: it is tried again, and the page shows
// a contact under way until then; an outage that lasts is said.
func TestPremierContact(t *testing.T) {
	b := nouveauBancTravail(t)
	avant, reseau := pausesContact, dialSSH
	t.Cleanup(func() { pausesContact, dialSSH = avant, reseau })
	pausesContact = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	var essais, refus atomic.Int32
	dialSSH = func(ctx context.Context, adresse string, conf *ssh.ClientConfig) (*ssh.Client, error) {
		if essais.Add(1) <= refus.Load() {
			return nil, io.EOF
		}
		return reseau(ctx, adresse, conf)
	}
	l, _ := lireServeurs()
	srv := l[0]
	srv.Travail = &TravailServeur{}
	if !b.s.vueTravaux([]ServeurInventaire{srv})[srv.ID].Contact {
		t.Error("no contact under way at the start")
	}
	refus.Store(3)
	c, err := b.s.connecterTravail(t.Context(), srv, pausesContact...)
	if err != nil || essais.Load() != 4 {
		t.Fatalf("given up: %v after %d", err, essais.Load())
	}
	c.Close()
	refus.Store(1000)
	if e := b.s.sonderTravail(srv); e.Raison != errServeurInjoignable.Error() || essais.Load() != 8 {
		t.Errorf("the outage: %+v after %d", e, essais.Load())
	}
	b.s.sonderTravail(srv)
	if essais.Load() != 9 || b.s.vueTravaux([]ServeurInventaire{srv})[srv.ID].Contact {
		t.Errorf("a known outage: one try each time, said: %d", essais.Load())
	}
}

// TestServeurTravailConteneur: on a real sshd (as TestConnexionSSHConteneur): the output comes as the command writes it, what
// root wrote does not stop the next copy, and a command abandoned here is really stopped there.
func TestServeurTravailConteneur(t *testing.T) {
	cible := os.Getenv("ATHANOR_SSH_TEST")
	if cible == "" {
		t.Skip("ATHANOR_SSH_TEST missing")
	}
	b := nouveauBancTravail(t, cible)
	if code, v := b.lier(map[string]any{"actif": true, "usage": "tests", "projets": []string{"Mon Projet"}, "mot_de_passe": "mdp-test"}); code != 200 {
		t.Fatalf("link: %d %v", code, v)
	}
	b.attendre("the server offered", b.offert)
	b.attendre("the server looked at", func() bool { return b.s.etatTravailDe(b.id).Coeurs > 0 })
	if e := b.s.etatTravailDe(b.id); !e.Sudo || !strings.Contains(e.Systeme, "Debian") || e.Memoire == 0 || e.Disque == 0 {
		t.Errorf("looked at: %+v", e)
	}
	debut := time.Now()
	if code, out := b.lancer(`cat a.txt; pwd; sudo sh -c 'mkdir -p racine && echo x > racine/f && chown root a.txt && rm -f /tmp/fin-travail'`); code != 0 || !strings.Contains(out, "un\n/home/athanor/athanor/mon-projet") {
		t.Fatalf("first command: %d %s", code, out)
	}
	t.Logf("first command, everything sent: %s", time.Since(debut))
	b.ecrire("a.txt", "deux\n")
	debut = time.Now()
	if code, out := b.lancer(`cat a.txt; ls`); code != 0 || !strings.Contains(out, "deux\n") || strings.Contains(out, "racine") {
		t.Fatalf("after root wrote there: %d %s", code, out)
	}
	t.Logf("second command: %s", time.Since(debut))
	// the connections of this user cut by the server in the middle: each line comes back once, in order
	veut := ""
	for i := range 40 {
		veut += fmt.Sprintf("ligne %d\n", i+1)
	}
	code, out := b.lancer(`(sleep 1.5; sudo pkill -f 'sshd(-session)?: athanor') & for i in $(seq 40); do echo ligne $i; sleep 0.1; done; exit 6`)
	if code != 6 || !strings.Contains(out, "goes on there") || strings.Join(slices.DeleteFunc(strings.SplitAfter(out, "\n"), func(l string) bool { return !strings.HasPrefix(l, "ligne") }), "") != veut {
		t.Errorf("cut in the middle: %d %s", code, out)
	}
	t.Logf("after the cut: %s", time.Since(debut))
	// the same, the server restarted meanwhile: its pids mean nothing any more
	if code, out := b.lancer(`(sleep 1; echo autre > ~/athanor/.run/$(ls ~/athanor/.run | sed -n 's/\.boot$//p' | tail -1).boot; sudo pkill -f 'sshd(-session)?: athanor') & sleep 25`); code != codeIndisponible {
		t.Errorf("a server restarted: %d %s", code, out)
	}
	if code, out := b.lancer(`head -c 60000000 /dev/zero | tr '\0' 'x'; exit 4`); code != 4 || len(out) < journalMaxTravail || len(out) > journalMaxTravail+1000 {
		t.Errorf("a command that writes too much: %d, %d bytes", code, len(out))
	}
	fini := make(chan int)
	go func() {
		code, _ := b.lancer(`trap 'echo oui > /tmp/fin-travail; exit' TERM; echo parti; sleep 300 & wait`)
		fini <- code
	}()
	var f string
	b.attendre("its output while it runs", func() bool {
		l, _ := filepath.Glob(filepath.Join(b.pr.Atelier(), dossierDistant, "*.log"))
		for _, f = range l {
			x, _ := os.ReadFile(f)
			return strings.Contains(string(x), "parti")
		}
		return false
	})
	b.s.arreterTravaux(func(*travailDistant) bool { return true })
	if code := <-fini; code != codeIndisponible {
		t.Errorf("stopped: %d", code)
	}
	if code, out := b.lancer(`cat /tmp/fin-travail; pgrep -fc '^sleep 300'; ls ~/athanor/.run`); !strings.Contains(out, "oui\n0\n") {
		t.Errorf("still running there: %d %s", code, out)
	}
}

func TestCheckDistant(t *testing.T) {
	if demandeAccesServeur(nil, "Open UDP port 30000 towards the compute server: the game client is tested from outside. Check: the client connects to it") {
		t.Error("a port of the compute server cannot be asked")
	}
	for c, oui := range map[string]bool{
		"athanor remote 'bash .athanor/check.sh' > .athanor/.verif/full.log 2>&1":   true,
		"timeout 3000 athanor remote --alone 'bash .athanor/check.sh' > f 2>&1":     true,
		"athanor.exe remote -- bash .athanor/check.sh":                              true,
		"athanor remote --on 'a b' 'npm ci && bash .athanor/check.sh; echo $?' > f": true,
		"athanor remote 'bash .athanor/check.sh quick'":                             false,
		"athanor remote 'true'; bash .athanor/check.sh > f":                         false,
		"bash .athanor/check.sh > f 2>&1":                                           false,
	} {
		if checkDistant(c) != oui {
			t.Error(c)
		}
	}
	for c, oui := range map[string]bool{"athanor remote 'npm test'": true, "timeout -k 5 900 athanor remote 'npm test' > f 2>&1": true, "npm test && athanor remote 'npm test'": false, "npm test": false} {
		if reDistant.MatchString(c) != oui {
			t.Error(c)
		}
	}
	m := reSortieCheck.FindStringSubmatch("athanor remote 'bash .athanor/check.sh' > .athanor/.verif/full.log 2>&1")
	if m == nil || m[1] != ".athanor/.verif/full.log" {
		t.Errorf("its output file: %q", m)
	}
}
