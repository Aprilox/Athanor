package main

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestMontrerServicesIA serves the real interface on a local port (its address written in the file $ATHANOR_MONTRER_IA) for a few minutes, with a temporary
// kit holding three connections (a subscription, DeepSeek whose key has no credit left, OpenRouter): Settings ›
// Claude › Connection is then seen and photographed as it is. Skipped without ATHANOR_MONTRER_IA; never this PC's data.
func TestMontrerServicesIA(t *testing.T) {
	port := os.Getenv("ATHANOR_MONTRER_IA")
	if port == "" {
		t.Skip("ATHANOR_MONTRER_IA not set")
	}
	d := t.TempDir()
	for _, v := range []string{"LOCALAPPDATA", "LocalAppData", "HOME", "USERPROFILE", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(v, filepath.Join(d, "athanor"))
	}
	kit, essai := filepath.Join(d, "kit"), os.Getenv("ATHANOR_MONTRER_KIT") // essai: a kit kept for TestIAReel, its connections added by hand
	if essai != "" {
		kit = essai
	}
	for _, x := range [][2]string{{"template/CLAUDE.md", "# kit\n"}, {".env", "CLAUDE_AUTH=subscription\n"}} { // (a kept kit: written again, the same)
		_ = os.MkdirAll(filepath.Dir(filepath.Join(kit, x[0])), 0o755)
		if err := os.WriteFile(filepath.Join(kit, x[0]), []byte(x[1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(filepath.Join(kit, "apis"), 0o755)
	entrees, _ := os.ReadDir(filepath.Join("..", "apis"))
	for _, e := range entrees {
		b, _ := os.ReadFile(filepath.Join("..", "apis", e.Name()))
		_ = os.WriteFile(filepath.Join(kit, "apis", e.Name()), b, 0o644)
	}
	if essai != "" {
		// nothing written: the person adds their own key in the page
	} else if err := ecrireConnexions(kit, []ConnexionClaude{
		{ID: "c1", Nom: "Mon forfait Max", Type: modeConnexionAbonnement, Secret: "sk-ant-oat01-" + aleatoire(20), Actif: true},
		{ID: "c2", Nom: "", Type: modeConnexionIA, Fiche: "deepseek", Secret: "sk-" + aleatoire(24), Actif: true},
		{ID: "c3", Nom: "OpenRouter perso", Type: modeConnexionIA, Fiche: "openrouter", Secret: "sk-or-v1-" + aleatoire(24), Actif: true},
	}); err != nil {
		t.Fatal(err)
	}
	if essai == "" {
		noterPanne(kit, "c2", "empty", "DeepSeek (HTTP 402): Insufficient Balance", "")
	}
	p := fauxProjet(t, d, "boutique", 8, 3)
	s := nouveauServeur(Config{Kit: kit, Projets: []Projet{p}, ProjetActif: "boutique", Langue: os.Getenv("ATHANOR_MONTRER_LANGUE"), Theme: "ardoise", BienvenueVue: true, PasAnimation: true})
	if err := ecrireConfig(s.config); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.routes(mux)
	s.routesInterface(mux)
	ln, err := net.Listen("tcp", "127.0.0.1:0") // Windows reserves some ranges: a free port, its address written in the file named
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(port, []byte("http://"+ln.Addr().String()), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	minutes, _ := strconv.Atoi(os.Getenv("ATHANOR_MONTRER_MIN"))
	if minutes <= 0 {
		minutes = 10
	}
	t.Logf("%s for %d min", ln.Addr(), minutes)
	time.Sleep(time.Duration(minutes) * time.Minute)
}
