package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestFenetreAilleurs: a step that opens a window, clicked from a paired device, opens nothing on this computer:
// the answer names it and gives the command to type in its terminal.
func TestFenetreAilleurs(t *testing.T) {
	s := nouveauServeur(Config{Kit: t.TempDir()})
	appel := func(h http.HandlerFunc, corps string) (int, map[string]any) {
		r := httptest.NewRequest("POST", "/", strings.NewReader(corps))
		r = r.WithContext(context.WithValue(r.Context(), cleContexte(nomCleAppareil), "telephone"))
		w := httptest.NewRecorder()
		h(w, r)
		var v map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	for nom, c := range map[string]struct {
		h           http.HandlerFunc
		corps, voir string
	}{
		"GitHub":     {s.apiGitHubConnexion, `{"action":"connecter"}`, "github connect"},
		"completion": {s.apiGitHubConnexion, `{"action":"garder-acces"}`, "github keep-access"},
		"token":      {s.apiReparer, `{"id":"jeton"}`, "claude-token"},
	} {
		code, v := appel(c.h, c.corps)
		ligne, _ := v["terminal"].(string)
		args, _ := v["args"].([]any)
		if code != http.StatusConflict || v["erreur_key"] != msgFenetreAilleurs || !strings.HasSuffix(ligne, c.voir) || len(args) != 2 || args[0] != s.nomAthanor() || args[1] != ligne {
			t.Errorf("%s: %d %v", nom, code, v)
		}
		if strings.Contains(ligne, "--window") || strings.Contains(ligne, "--login-env") {
			t.Errorf("%s: %q", nom, ligne)
		}
	}

	if runtime.GOOS == "linux" { // a server with no screen, its page opened through SSH: the same answer
		t.Setenv("DISPLAY", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		w := httptest.NewRecorder()
		s.apiGitHubConnexion(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"action":"connecter"}`)))
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"erreur_key":"{0} has no screen`) {
			t.Errorf("no screen: %d %s", w.Code, w.Body)
		}
	}

	// a kit folder with a space: the executable quoted (PowerShell's & on Windows)
	k := Kit{Racine: filepath.Join(t.TempDir(), "mon athanor")}
	exe := map[bool]string{true: "Athanor.exe", false: "athanor"}[runtime.GOOS == "windows"]
	if os.MkdirAll(k.Racine, 0o755) != nil || os.WriteFile(filepath.Join(k.Racine, exe), nil, 0o755) != nil {
		t.Fatal("kit")
	}
	if runtime.GOOS == "windows" {
		avant := modeNatif.Load()
		defer modeNatif.Store(avant)
		modeNatif.Store(false)
		if l := ligneTerminal(k, false, []string{"github", "link", `C:\jeux\mon jeu`, "create", ""}); !strings.HasPrefix(l, `& "`) || !strings.HasSuffix(l, ` wsl github link "C:\jeux\mon jeu" create ""`) {
			t.Errorf("WSL: %s", l)
		}
		if l := ligneTerminal(k, true, []string{"install-wsl"}); strings.Contains(l, " wsl ") || !strings.HasSuffix(l, `" install-wsl`) {
			t.Errorf("Windows side: %s", l)
		}
		modeNatif.Store(true)
		if l := ligneTerminal(k, false, []string{"claude-token"}); strings.Contains(l, " wsl ") || !strings.HasSuffix(l, `" claude-token`) {
			t.Errorf("native: %s", l)
		}
		return
	}
	if l := ligneTerminal(k, false, []string{"mcp-login", k.Racine, "notion"}); l != citerShell(filepath.Join(k.Racine, exe))+" mcp-login "+citerShell(k.Racine)+" notion" {
		t.Errorf("unix: %s", l)
	}
}
