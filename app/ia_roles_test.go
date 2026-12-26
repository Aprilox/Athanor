package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestIdsOuvriers: the workers' AI first (its keys the project uses, else those on, else any), then the other AIs, the
// lead's last; as the lead when nothing else is asked or possible.
func TestIdsOuvriers(t *testing.T) {
	c := func(id, fiche string, actif bool) ConnexionClaude {
		x := ConnexionClaude{ID: id, Type: modeConnexionAbonnement, Actif: actif}
		if fiche != "" {
			x.Type, x.Fiche = modeConnexionIA, fiche
		}
		return x
	}
	max1, max2, ds1, ds2, gpt := c("max1", "", true), c("max2", "", true), c("ds1", "deepseek", false), c("ds2", "deepseek", true), c("gpt", "openai", true)
	tous := []ConnexionClaude{max1, max2, ds1, ds2, gpt}
	for _, x := range []struct {
		projet   []ConnexionClaude
		ia, veut string
	}{
		{[]ConnexionClaude{max1, max2, gpt}, "deepseek", "ds2,gpt,max1,max2"}, // not in the project's list: its key on in Settings
		{[]ConnexionClaude{max1, ds1}, "deepseek", "ds1,max1"},                // the project's own key, even off in Settings
		{[]ConnexionClaude{ds2, gpt}, "claude", "max1,max2,gpt,ds2"},
		{[]ConnexionClaude{max1, gpt}, "claude", ""},
		{[]ConnexionClaude{max1, gpt}, "", ""},
		{[]ConnexionClaude{max1, gpt}, "gemini", ""}, // its key deleted since
		{nil, "deepseek", ""},
	} {
		if got := strings.Join(idsOuvriers(tous, x.projet, x.ia), ","); got != x.veut {
			t.Errorf("%s for %s: %q, want %q", x.ia, idsConnexions(x.projet), got, x.veut)
		}
	}
	if got := idsOuvriers([]ConnexionClaude{max1, ds1}, []ConnexionClaude{max1}, "deepseek"); strings.Join(got, ",") != "ds1,max1" {
		t.Errorf("a key off everywhere, chosen all the same: %v", got)
	}
}

// bancOuvriersAutreIA (TestBancPilote): Claude leads, DeepSeek builds: the first worker is refused for lack of credit, its
// milestone goes on at once with the lead's AI, and nothing is marked on the lead's key. Then DeepSeek has credit.
func bancOuvriersAutreIA(t *testing.T, bin string) {
	for nom, credit := range map[string]bool{"credit": true, "vide": false} {
		t.Run(nom, func(t *testing.T) {
			d := dossierEssaiPilote(t)
			for _, v := range []string{"LOCALAPPDATA", "LocalAppData", "HOME", "USERPROFILE", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
				t.Setenv(v, filepath.Join(d, "donnees"))
			}
			t.Setenv("GIT_AUTHOR_NAME", "essai")
			t.Setenv("GIT_AUTHOR_EMAIL", "essai@example.invalid")
			t.Setenv("GIT_COMMITTER_NAME", "essai")
			t.Setenv("GIT_COMMITTER_EMAIL", "essai@example.invalid")
			kit, projet := preparerKitEssaiPilote(t, bin), filepath.Join(d, "projet")
			fiche, err := os.ReadFile(filepath.Join("..", "apis", "deepseek.json"))
			if err != nil {
				t.Fatal(err)
			}
			ecrireFichier(t, filepath.Join(kit, "apis", "deepseek.json"), string(fiche), 0o644)
			ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"max","nom":"Max","type":"subscription","secret":"jeton-max","actif":true},{"id":"ds","type":"ia","fiche":"deepseek","secret":"sk-ds-essai","actif":true}]}`, 0o600)
			ecrireFichier(t, filepath.Join(projet, ".athanor", "REQUEST.md"), "# Request\n\nBuild.\n", 0o644)
			ecrireFichier(t, filepath.Join(projet, ".athanor", "PLAN.md"), "# Plan\n\n- [ ] M1 : Skeleton — Files: app.txt. Depends on: —. Acceptance: ok.\n- [ ] M2 : Two — Files: vu-M2.js. Depends on: M1. Acceptance: ok.\n- [ ] M3 : Three — Files: vu-M3.js. Depends on: M1. Acceptance: ok.\n- [ ] M4 : Four — Files: vu-M4.js. Depends on: M1. Acceptance: ok.\n", 0o644)
			ecrireFichier(t, filepath.Join(projet, ".athanor", ".env"), "PARALLEL=1\nPARALLEL_MAX=3\n", 0o644)
			if err := ecrireConfig(Config{Kit: kit, Projets: []Projet{{Nom: "demo", Dossier: projet}}}); err != nil {
				t.Fatal(err)
			}
			if _, err := definirReglageProjet("demo", "ouvriers", "deepseek"); err != nil {
				t.Fatal(err)
			}
			// the pilot reads the application's settings beside its executable: the kit's own copy, as an installed Athanor
			exe := "athanor"
			if runtime.GOOS == "windows" {
				exe = "Athanor.exe"
			}
			for de, vers := range map[string]string{cheminConfig(): filepath.Join(kit, filepath.Base(cheminConfig())), fichierReglagesProjets(): filepath.Join(kit, "modules", "hub", "reglages_projets.json")} {
				b, err := os.ReadFile(de)
				if err != nil {
					t.Fatal(err)
				}
				ecrireFichier(t, vers, string(b), 0o600)
			}
			// each session: a worker or not, where it was sent, with which key; without credit DeepSeek refuses
			vues, vrai, faux := filepath.ToSlash(filepath.Join(kit, "vues")), filepath.Join(kit, "vrai.sh"), filepath.Join(kit, "faux.sh")
			ecrireFichier(t, vrai, strings.ReplaceAll(scriptFauxClaudeParallele, "\r\n", "\n"), 0o755)
			refus := ""
			if !credit {
				refus = `case "${ANTHROPIC_BASE_URL:-}" in *deepseek*) echo '{"type":"result","subtype":"success","is_error":true,"num_turns":1,"duration_ms":10,"duration_api_ms":10,"total_cost_usd":0,"usage":{"input_tokens":0,"output_tokens":0},"result":"API Error: 402 Insufficient Balance"}'; exit 1 ;; esac` + "\n"
			}
			ecrireFichier(t, faux, "#!/usr/bin/env bash\ncase \"${1:-}\" in --help|--version) exec bash '"+filepath.ToSlash(vrai)+"' \"$@\" ;; esac\n"+
				"qui=chef; case \"$PWD\" in *\".athanor/work/\"*) qui=ouvrier ;; esac\n"+
				"echo \"$qui ${ANTHROPIC_BASE_URL:-claude} ${ANTHROPIC_AUTH_TOKEN:-${CLAUDE_CODE_OAUTH_TOKEN:-}}\" >> '"+vues+"'\n"+refus+
				"exec bash '"+filepath.ToSlash(vrai)+"' \"$@\"\n", 0o755)
			sortie := executerPilote(t, filepath.Join(kit, exe), kit, projet, faux, []string{"CLAUDE_CODE_OAUTH_TOKEN=", "LOGIN_WAIT_MIN=600"})

			p := Projet{Nom: "demo", Dossier: projet}
			b, _ := os.ReadFile(filepath.Join(kit, "vues"))
			plan, _ := os.ReadFile(p.Plan())
			journal, _ := os.ReadFile(filepath.Join(p.Atelier(), "pilot.log"))
			cycles := map[string]string{}
			lireJSONFichier(fichierConnexionsCycles(filepath.Join(p.Atelier(), "logs")), &cycles)
			etats := lireEtatsConnexions(kit)
			n := map[string]int{}
			for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
				ch := strings.Fields(l)
				ou := "claude"
				if len(ch) > 1 && strings.Contains(ch[1], "deepseek") {
					ou = "deepseek"
				}
				n[ch[0]+" "+ou]++
				if veut := map[string]string{"claude": "jeton-max", "deepseek": "sk-ds-essai"}[ou]; len(ch) != 3 || ch[2] != veut {
					t.Errorf("credit %v: a session on %s got the wrong key: %q", credit, ou, l)
				}
			}
			surDS := 0
			for _, id := range cycles {
				if id == "ds" {
					surDS++
				}
			}
			bon := strings.Count(string(plan), "- [x]") == 4 && n["chef deepseek"] == 0 && n["chef claude"] > 0 && etats["max"].Jusqua == 0
			if credit {
				bon = bon && n["ouvrier deepseek"] == 3 && n["ouvrier claude"] == 0 && surDS == 3 && len(etats) == 0
				dep := depenseConnexion(kit, "ds", 0)
				bon = bon && fichierRegulierPilote(fichierDepenses(kit)) && dep == depenseConnexion(kit, "ds", time.Now().Unix()-3600)
			} else {
				bon = bon && n["ouvrier deepseek"] >= 1 && n["ouvrier claude"] == 3 && surDS == 0 && lirePannes(kit)["ds"].Raison == "empty" &&
					strings.Contains(string(journal), "The workers go on with the")
			}
			if !bon {
				sautSiQuarantaine(t, bin)
				t.Errorf("credit %v: sessions %v, marks %v, cycles %v\nplan:\n%s\npilot.log:\n%s\noutput:\n%s", credit, n, etats, cycles, plan, journal, sortie)
			}
		})
	}
}

// TestConnexionOuvriers: the workers' connection as the pilot takes it: their AI, the next one once it is marked, the lead's
// at the end; a worker stopped by its AI marks that one alone.
func TestConnexionOuvriers(t *testing.T) {
	s, _ := reglagesTest(t)
	kit := s.config.Kit
	fiche, err := os.ReadFile(filepath.Join("..", "apis", "deepseek.json"))
	if err != nil {
		t.Fatal(err)
	}
	ecrireFichier(t, filepath.Join(kit, "apis", "deepseek.json"), string(fiche), 0o644)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"max","type":"subscription","secret":"jeton-max","actif":true},{"id":"ds","type":"ia","fiche":"deepseek","secret":"sk-ds","actif":true},{"id":"api","type":"api","secret":"cle-api","actif":false}]}`, 0o600)
	demo, _ := s.projetNomme("demo")
	if err := os.MkdirAll(demo.Atelier(), 0o755); err != nil {
		t.Fatal(err)
	}
	p := &pilote{kit: kit, projet: demo.Dossier, etat: demo.Atelier(), prive: t.TempDir(), loginWaitMin: 10, quotaWaitMin: 10, secondsPerMinute: 60}
	p.relireConnexion()
	veut := func(quand, id string) {
		t.Helper()
		if got := p.connexionOuvriers(); got.ID != id {
			t.Errorf("%s: the workers on %q, want %q (lead on %q)", quand, got.ID, id, p.connexionActuelle().ID)
		}
	}
	veut("no AI of their own", "max")
	if _, err := definirReglageProjet("demo", "ouvriers", "deepseek"); err != nil {
		t.Fatal(err)
	}
	veut("DeepSeek chosen", "ds")
	journal := filepath.Join(p.prive, "w.jsonl")
	ecrireFichier(t, journal, `{"type":"result","is_error":false,"result":"Done: the page says 402 Insufficient Balance"}`+"\n", 0o644)
	if p.panneOuvrier("M2", p.connexionOuvriers(), journal) {
		t.Error("a worker that succeeded marked its AI")
	}
	ecrireFichier(t, journal, `{"type":"result","is_error":true,"result":"API Error: 402 Insufficient Balance"}`+"\n", 0o644)
	if !p.panneOuvrier("M2", p.connexionOuvriers(), journal) || lirePannes(kit)["ds"].Raison != "empty" || len(lireEtatsConnexions(kit)) != 1 {
		t.Errorf("no credit: marks %v, trouble %v", lireEtatsConnexions(kit), lirePannes(kit))
	}
	veut("DeepSeek without credit", "max")
	marquerConnexion(kit, "ds", 0, 0, "", "")
	veut("DeepSeek back", "ds")
}

// The AI chosen in Chat for a message: its connection first, the project's others after; a conversation taken over by
// another AI starts a new session that is told what was said, short enough for Windows' command line.
func TestChatIAChoisie(t *testing.T) {
	s, _ := reglagesTest(t)
	kit := s.config.Kit
	fiche, err := os.ReadFile(filepath.Join("..", "apis", "deepseek.json"))
	if err != nil {
		t.Fatal(err)
	}
	ecrireFichier(t, filepath.Join(kit, "apis", "deepseek.json"), string(fiche), 0o644)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"max","type":"subscription","secret":"jeton-max","actif":true},{"id":"ds","type":"ia","fiche":"deepseek","secret":"sk-ds","actif":true}]}`, 0o600)
	demo, _ := s.projetNomme("demo")
	for ia, veut := range map[string]string{"": "max", "claude": "max", "deepseek": "ds", "gemini": "max"} {
		if c := connexionCouranteIA(kit, demo.Dossier, ia); c.ID != veut {
			t.Errorf("AI %q: on %q, want %q", ia, c.ID, veut)
		}
	}
	marquerConnexion(kit, "ds", 0, 0, "", "")
	if !iaConnectee(kit, "deepseek") || !iaConnectee(kit, "claude") || iaConnectee(kit, "gemini") {
		t.Error("iaConnectee")
	}
	l := []MessageChat{{Role: "vous", Texte: "first"}, {Role: "claude", Texte: "answer"}, {Role: "erreur", Texte: "Stopped."}, {Role: "vous", Texte: "now"}}
	if r := rappelConversation(l, 3); !strings.Contains(r, "User: first\n\nAssistant: answer\n\n") || strings.Contains(r, "Stopped") || strings.Contains(r, ": now") {
		t.Errorf("reminder: %q", r)
	}
	if r := rappelConversation(l[3:], 3); r != "" {
		t.Errorf("nothing said before: %q", r)
	}
	long := []MessageChat{}
	for range 50 {
		long = append(long, MessageChat{Role: "claude", Texte: strings.Repeat("x", 5000)})
	}
	if n := len(rappelConversation(long, 100)); n > 6300 || n < 3000 {
		t.Errorf("a long conversation: %d", n)
	}
	if r := rappelConversation(long, 20000); r != "" {
		t.Errorf("a long message leaves no room: %d", len(r))
	}
}

// bancChatAutreIA (TestBancPilote): Chat through the real executable: Claude, then DeepSeek chosen for a message (its key,
// a new session told what was said), then DeepSeek again (its session resumed).
func bancChatAutreIA(t *testing.T, bin string) {
	s, p, _, appel := serveurChatEssai(t)
	kit := preparerKitEssaiPilote(t, bin)
	s.kitMu.Lock()
	s.kit = Kit{Racine: kit}
	s.kitMu.Unlock()
	avant := modeNatif.Load()
	modeNatif.Store(true)
	t.Cleanup(func() { modeNatif.Store(avant) })
	fiche, err := os.ReadFile(filepath.Join("..", "apis", "deepseek.json"))
	if err != nil {
		t.Fatal(err)
	}
	ecrireFichier(t, filepath.Join(kit, "apis", "deepseek.json"), string(fiche), 0o644)
	ecrireFichier(t, filepath.Join(kit, ".env"), "LANGUAGE=en\n", 0o600)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"max","type":"subscription","secret":"jeton-max","actif":true},{"id":"ds","type":"ia","fiche":"deepseek","secret":"sk-ds-essai","actif":true}]}`, 0o600)
	// a program, not a script: Windows starts no script for the chat, and a message of several lines must arrive whole
	src, faux := filepath.Join(kit, "faux", "main.go"), filepath.Join(kit, "faux", "faux.exe")
	ecrireFichier(t, src, `package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	reprise, msg, ou, cle := "-", "", "claude", os.Getenv("CLAUDE_CODE_OAUTH_TOKEN")
	if len(os.Args) == 2 && os.Args[1] == "--help" {
		fmt.Println("  --system-prompt-snapshot <on|off>")
		return
	}
	if !strings.Contains(strings.Join(os.Args, " "), "--system-prompt-snapshot off") { // else a resumed conversation keeps old instructions
		ou = "stale"
	}
	for i, a := range os.Args[1:] {
		if a == "--resume" {
			reprise = os.Args[i+2]
		} else if a == "-p" {
			msg = os.Args[i+2]
		}
	}
	if strings.Contains(os.Getenv("ANTHROPIC_BASE_URL"), "deepseek") {
		ou, cle = "ds", os.Getenv("ANTHROPIC_AUTH_TOKEN")
	}
	f, _ := os.OpenFile(os.Getenv("FAUX_VUES"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	fmt.Fprintln(f, ou, cle, reprise, strings.Contains(msg, "Assistant: said by claude"))
	f.Close()
	fmt.Printf("{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false,\"session_id\":\"s-%s\",\"result\":\"said by %s\"}\n", ou, ou)
}
`, 0o644)
	if out, err := exec.Command("go", "build", "-o", faux, src).CombinedOutput(); err != nil {
		t.Fatalf("fake claude: %v %s", err, out)
	}
	t.Setenv("FAUX_VUES", filepath.Join(kit, "vues"))
	t.Setenv("CLAUDE_BIN", faux)
	for i, ia := range []string{"", "deepseek", "deepseek"} {
		if c, v := appel("POST", "/api/chat?p=a", map[string]any{"message": "hello", "ia": ia}); c != 200 {
			t.Fatalf("message %d: %d %v", i, c, v)
		}
		for n := 0; chatEnCoursPour(p); n++ {
			if n > 600 {
				t.Fatal("no answer")
			}
			time.Sleep(50 * time.Millisecond)
		}
		if i == 0 { // as a conversation written before 4.0.8, which does not say its AI
			c := lireConversation(Kit{Racine: kit}, p)
			c.IA = ""
			if err := ecrireJSONFichier(filepath.Join(dossierChat(Kit{Racine: kit}), idChat(p)+".json"), c, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	conv := lireConversation(Kit{Racine: kit}, p)
	b, _ := os.ReadFile(filepath.Join(kit, "vues"))
	if veut := "claude jeton-max - false\nds sk-ds-essai - true\nds sk-ds-essai s-ds false\n"; string(b) != veut {
		sautSiQuarantaine(t, bin)
		t.Errorf("sessions:\n%swant:\n%smessages: %+v", b, veut, conv.Messages)
	}
	if len(conv.Messages) != 6 || conv.Messages[1].IA != "claude" || conv.Messages[3].IA != "deepseek" || conv.IA != "deepseek" {
		t.Errorf("conversation: %+v", conv)
	}
	if c, _ := appel("POST", "/api/chat?p=a", map[string]any{"message": "hello", "ia": "gemini"}); c != 400 {
		t.Errorf("an AI with no connection: %d", c)
	}
}
