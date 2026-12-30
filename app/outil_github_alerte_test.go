package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const enteteCleEssai = "-----BEGIN OPENSSH " + "PRIVATE KEY-----"

// TestEnteteDeCleSeul: a private key's header alone between quotes is no secret; with a key after it, or anything
// else on its line, it still is.
func TestEnteteDeCleSeul(t *testing.T) {
	corps := strings.Repeat("b3BlbnNz", 8)
	for nom, c := range map[string]struct {
		lignes  []string
		attendu string
	}{
		"refused by a test":      {[]string{`for _, l := range []string{"", "` + enteteCleEssai + `"} {`, "	add(l)", "}"}, ""},
		"a key in a file":        {[]string{enteteCleEssai, corps}, "a.go:1\tprivate key\n"},
		"a header in a file":     {[]string{enteteCleEssai}, "a.go:1\tprivate key\n"},
		"a key in one string":    {[]string{`k = "` + enteteCleEssai + `\n` + corps + `"`}, "a.go:1\tprivate key\n"},
		"a key in a list":        {[]string{`k = ["` + enteteCleEssai + `",`, `  "` + corps + `",`}, "a.go:1\tprivate key\n"},
		"a key two lines below":  {[]string{`k = ["` + enteteCleEssai + `",`, `  "Proc-Type: 4,ENCRYPTED",`, `  "` + corps + `",`}, "a.go:1\tprivate key\n"},
		"a key joined":           {[]string{`k = "` + enteteCleEssai + `" + "` + corps + `"`}, "a.go:1\tprivate key\n"},
		"another key beside":     {[]string{`x("` + enteteCleEssai + `", "ghp_` + strings.Repeat("a", 36) + `")`}, "a.go:1\tprivate key\n"},
		"two headers then a key": {[]string{`"` + enteteCleEssai + `"`, `"` + enteteCleEssai + `"`, corps}, "a.go:1\tprivate key\na.go:2\tprivate key\n"},
	} {
		diff := fmt.Sprintf("\x01%040d\n\ndiff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -0,0 +1,%d @@\n+%s\n", 1, len(c.lignes), strings.Join(c.lignes, "\n+"))
		var b bytes.Buffer
		if code := scannerSecrets("diff", strings.NewReader(diff), &b); code != 0 {
			t.Fatalf("%s: code %d", nom, code)
		}
		got := strings.TrimSuffix(b.String(), "#FIN#\n")
		if nom == "two headers then a key" { // one of the two is enough to hold the push
			if got == "" {
				t.Errorf("%s: nothing found", nom)
			}
		} else if got != c.attendu {
			t.Errorf("%s: %q, expected %q", nom, got, c.attendu)
		}
	}
}

// TestVoirAlertes: a held push shows its lines and never the secrets in them, then what Claude made of them.
func TestVoirAlertes(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git missing")
	}
	depot := filepath.Join(t.TempDir(), "github.git")
	gitEssai(t, filepath.Dir(depot), "init", "-q", "--bare", "-b", "main", depot)
	ancien := depotEssaiGH
	depotEssaiGH = depot
	t.Cleanup(func() { depotEssaiGH = ancien })
	p := pcVideEssai(t, "PC", nil)
	gitEssai(t, p.projet, "init", "-q", "-b", "main")
	gitEssai(t, p.projet, "config", "user.name", "Moi")
	gitEssai(t, p.projet, "config", "user.email", "moi@example.com")
	ecrireEssai(t, filepath.Join(p.projet, ".git", "info", "exclude"), ".athanor/\n")
	commit := func(message string) string {
		gitEssai(t, p.projet, "add", "-A")
		gitEssai(t, p.projet, "commit", "-q", "-m", message)
		return gitEssai(t, p.projet, "rev-parse", "HEAD")
	}
	jeton, aws := "ghp_"+strings.Repeat("temoin", 6), "AKIA"+strings.Repeat("Z9", 8)
	corps, fin := strings.Repeat("temoin42", 8), "temoinFinal="
	ecrireEssai(t, filepath.Join(p.projet, "app.go"), "package app\n\nfunc a() {\n	// before\n	send(\""+jeton+"\", \""+aws+"\")\n	// after\n}\n")
	ecrireEssai(t, filepath.Join(p.projet, ".env"), "PORT=80\nMDP=temoin-mot-de-passe\nVIDE=\n")
	ecrireEssai(t, filepath.Join(p.projet, "cle.txt"), "a\n"+enteteCleEssai+"\n"+corps+"\n"+fin+"\n-----END OPENSSH "+"PRIVATE KEY-----\nplain text again\n")
	ecrireEssai(t, filepath.Join(p.projet, "long.js"), strings.Repeat("x();", 400)+"k='"+jeton+"';"+strings.Repeat("y();", 400)+"\n")
	commit("First\n\nwith " + jeton)
	// the lines move in a later commit: the ones shown are those of the commit found
	ecrireEssai(t, filepath.Join(p.projet, "app.go"), "package app\n")
	sha := commit("Second")
	if code, out := pousserEssai(t, p, "--auto"); code != 4 {
		t.Fatalf("not held: %d %s", code, out)
	}
	voir := func(sha string) (int, string) {
		var b bytes.Buffer
		code := 0
		p.faire(t, func() { code = voirAlertesGH([]string{p.projet, sha}, &b) })
		return code, b.String()
	}
	code, out := voir(sha)
	if code != 0 {
		t.Fatalf("view: %d %s", code, out)
	}
	for _, s := range []string{jeton, aws, "temoin-mot", corps, fin, "temoinFinal", jeton[:8]} {
		if strings.Contains(out, s) {
			t.Errorf("%q shown: %s", s, out)
		}
	}
	var v struct {
		Alertes []trouvailleGH `json:"alertes"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	vus := map[string]string{}
	for _, a := range v.Alertes {
		var l []string
		for _, x := range a.Lignes {
			m := " "
			if x.Ici {
				m = ">"
			}
			l = append(l, fmt.Sprintf("%s%d %s", m, x.N, x.T))
		}
		if strings.HasPrefix(a.F, "commit ") {
			a.F = "message"
		}
		vus[a.F] = strings.Join(l, "\n")
	}
	for f, attendu := range map[string]string{
		"app.go:5":  " 2 \n 3 func a() {\n 4 	// before\n>5 	send(\"ghp_••••••(40)\", \"AKIA••••••(20)\")\n 6 	// after\n 7 }",
		".env":      " 1 PORT=••••••(2)\n 2 MDP=temo••••••(19)\n 3 VIDE=",
		"cle.txt:2": " 1 a\n>2 " + enteteCleEssai + "\n 3 ••••••\n 4 ••••••\n 5 -----END OPENSSH " + "PRIVATE KEY-----",
		"message":   ">0 with ghp_••••••(40)",
	} {
		if vus[f] != attendu {
			t.Errorf("%s:\n%s\nexpected:\n%s", f, vus[f], attendu)
		}
	}
	if l := vus["long.js:1"]; !strings.Contains(l, "k='ghp_••••••(40)'") || len([]rune(l)) > largeurAlerte+10 {
		t.Errorf("long line: %s", l)
	}
	if code, out := voir(strings.Repeat("a", 40)); code != 1 || !strings.Contains(out, "no longer the one that was blocked") {
		t.Errorf("another commit: %d %s", code, out)
	}

	avis := func(attendu string) {
		t.Helper()
		got := ""
		p.faire(t, func() { got = avisAlertesGH(p.projet, dossierGH(p.projet)) })
		if got != attendu {
			t.Errorf("verdict %q, expected %q", got, attendu)
		}
	}
	avis("attente")
	if err := os.Remove(filepath.Join(p.projet, ".athanor", "SECRETS_FOUND.md")); err != nil {
		t.Fatal(err)
	}
	avis("fausse")
	gitEssai(t, p.projet, "commit", "-q", "--amend", "-m", "Secrets taken out")
	avis("") // rewritten: never called a false alarm
}
