package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestIAReel runs the real Claude Code on each AI connection of the kit $ATHANOR_IA_REEL (added by hand in
// TestMontrerServicesIA's page, the key in its protected field): a plain answer, then a tool call (Read), the way a
// pilot gives it its environment. A DeepSeek connection is also run through the translator (DeepSeek's OpenAI
// format). A few tokens are spent on the person's key; nothing of it is printed. Skipped without ATHANOR_IA_REEL.
func TestIAReel(t *testing.T) {
	kit := os.Getenv("ATHANOR_IA_REEL")
	if kit == "" {
		t.Skip("ATHANOR_IA_REEL not set")
	}
	claude := trouverClaudePilote(estWindows)
	if claude == "" {
		claude = "claude"
	}
	var cas []connexionClaude
	for _, x := range lireListeConnexions(kit) {
		if x.Type != modeConnexionIA {
			continue
		}
		c := connexionClaude{ID: x.ID, Nom: x.Nom, Mode: x.Type, Cle: x.Secret, Fiche: x.Fiche, IA: ficheDeConnexion(kit, x.Fiche)}
		cas = append(cas, c)
		if x.Fiche == "deepseek" { // the same key through the translator
			f := &FicheIA{ID: "deepseek-openai", Nom: "DeepSeek (OpenAI format)", Format: "openai", URL: "https://api.deepseek.com",
				Modeles: map[string]string{"opus": "deepseek-flash", "sonnet": "deepseek-flash", "haiku": "deepseek-flash"}, Caprices: "deepseek", Prix: c.IA.Prix}
			if e := f.verifier(); e != "" {
				t.Fatal(e)
			}
			cas = append(cas, connexionClaude{ID: x.ID, Mode: x.Type, Cle: x.Secret, Fiche: f.ID, IA: f})
		}
	}
	if len(cas) == 0 {
		t.Fatal("no AI connection in " + kit)
	}
	dossier := t.TempDir()
	if err := os.WriteFile(filepath.Join(dossier, "mot.txt"), []byte("PAPILLON-42\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range cas {
		for _, essai := range []struct{ nom, consigne, attendu string }{
			{"answer", "Answer exactly: OK", "OK"},
			{"tool", "Read the file mot.txt with the Read tool, then answer with its content only.", "PAPILLON-42"},
		} {
			args := argsIA(c, []string{"-p", essai.consigne, "--output-format", "json", "--max-turns", "4", "--strict-mcp-config",
				"--allowedTools", "Read", "--model", modelePourConnexion(kit, c, "claude-sonnet-5-5")}, "")
			ctx, fin := context.WithTimeout(context.Background(), 4*time.Minute)
			cmd := commandeContexte(ctx, claude, args...)
			cmd.Dir, cmd.Env = dossier, c.environnement(os.Environ())
			sortie, err := cmd.Output()
			fin()
			var res map[string]any
			d := json.NewDecoder(strings.NewReader(string(sortie)))
			d.UseNumber()
			_ = d.Decode(&res)
			texteRes, _ := res["result"].(string)
			modeles := []string{}
			for m := range dict(res["modelUsage"]) {
				modeles = append(modeles, m)
			}
			if err != nil || res["is_error"] == true || !strings.Contains(texteRes, essai.attendu) {
				t.Errorf("%s, %s: %v, %q (%s)", c.IA.Nom, essai.nom, err, strings.ReplaceAll(texteRes, c.Cle, "…"), classerErreurIA(c.IA, texteRes))
				continue
			}
			usage, _ := json.Marshal(res["modelUsage"]) // the tokens counted, to check the cost (never the key)
			t.Logf("%s, %s: ok, %v, %.5f $, %s", c.IA.Nom, essai.nom, modeles, coutIA(c.IA, res), usage)
		}
	}
}
