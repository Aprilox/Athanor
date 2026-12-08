package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestModuleSansFenetre: the real executable as a module without a window (athanor module servers): only
// 127.0.0.1, no Dev page, and its terminal pairing (athanor module pair) needs its remote access.
func TestModuleSansFenetre(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the executable")
	}
	// not t.TempDir: on a loaded Windows the killed module's folder stays held longer than the 2 s testing
	// retries, which failed this test twice in a full check (M311b, M311d) though it checks nothing of it
	kit, err := os.MkdirTemp("", "TestModuleSansFenetre")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for i := 0; i < 100 && os.RemoveAll(kit) != nil; i++ {
			time.Sleep(100 * time.Millisecond)
		}
	})
	exe := filepath.Join(kit, "athanor")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-ldflags=-s -w", "-o", exe, ".").CombinedOutput(); err != nil {
		sautSiDefender(t, string(out))
		t.Fatalf("go build: %v\n%s", err, out)
	}
	b, _ := json.Marshal(Config{PasVerifierMaj: true})
	ecrireFichier(t, filepath.Join(kit, nomConfig()), string(b), 0o600)
	local, config := filepath.Join(kit, "local"), filepath.Join(kit, "config")
	annonces := config
	if runtime.GOOS == "darwin" { // os.UserConfigDir there: HOME/Library/Application Support, never XDG
		annonces = filepath.Join(kit, "home", "Library", "Application Support")
	}
	// a prod server in the module's inventory (both places Athanor's folder can be, next to the exe or local)
	inv, _ := json.Marshal(fichierServeurs{Version: 1, Serveurs: []ServeurInventaire{{ID: "abc123", Nom: "vps-prod", Hote: "192.0.2.10", Port: 22,
		Utilisateur: "deploy", Roles: []string{"prod"}, Etat: "ok", Cree: time.Now()}}})
	for _, d := range []string{kit, filepath.Join(local, "Athanor")} {
		ecrireFichier(t, filepath.Join(d, "modules", "servers", "serveurs.json"), string(inv), 0o600)
	}
	env := append(os.Environ(), "ATHANOR_TEST=1", "LocalAppData="+local, "LOCALAPPDATA="+local, "APPDATA="+config,
		"HOME="+filepath.Join(kit, "home"), "XDG_CACHE_HOME="+filepath.Join(kit, "cache"), "XDG_CONFIG_HOME="+config)
	module := exec.Command(exe, "module", "servers", "--name", "vps-test")
	module.Dir, module.Env = kit, env
	if err := module.Start(); err != nil {
		sautSiDefender(t, err.Error())
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = module.Process.Kill(); _ = module.Wait() })

	// its announcement: its name, its port, the Servers module and no Dev
	var a Annonce
	for i := 0; i < 300 && a.Port == 0; i++ {
		f, _ := filepath.Glob(filepath.Join(annonces, "athanor-instances", "*.json"))
		if len(f) == 1 {
			if c, err := os.ReadFile(f[0]); err == nil {
				_ = json.Unmarshal(c, &a)
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if a.Port == 0 {
		t.Fatal("the module never announced itself")
	}
	if a.Nom != "vps-test" || !slices.Contains(a.Modules, "servers") || slices.Contains(a.Modules, "dev") || slices.Contains(a.Modules, "missions") {
		t.Fatalf("announcement = %+v, want vps-test with servers, without dev nor missions", a)
	}
	// I7: 127.0.0.1 only, never this computer's network address
	if c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(a.Port), 2*time.Second); err != nil {
		t.Fatal(err)
	} else {
		c.Close()
	}
	if ips, _ := net.InterfaceAddrs(); len(ips) > 0 {
		for _, x := range ips {
			if n, ok := x.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
				if c, err := net.DialTimeout("tcp", n.IP.String()+":"+strconv.Itoa(a.Port), time.Second); err == nil {
					c.Close()
					t.Errorf("the module answers on %s", n.IP)
				}
			}
		}
	}

	// the terminal pairing (athanor module pair): My Athanors' link and code need the module's tunnel, which the tests
	// never open (ATHANOR_TEST): it says so, and stops (TestModuleMesAthanor pairs one with a tunnel of its own)
	appairer := exec.Command(exe, "module", "pair")
	appairer.Dir, appairer.Env = kit, env
	sortie, err := appairer.CombinedOutput()
	if err == nil || !strings.Contains(string(sortie), "Remote access is off on this module") {
		t.Fatalf("athanor module pair without a tunnel: %v\n%s", err, sortie)
	}
}

// TestModuleMesAthanor: a module without a window joins My Athanors from its terminal: the link and the code it shows
// (module-code), the request of the Athanor that typed them, the owner's yes typed there (module-decider); then that
// Athanor opens the module's Servers through the relay, as its device.
func TestModuleMesAthanor(t *testing.T) {
	isolerDonnees(t)
	module, srvModule := athanorTest(t, "vps")
	hub, _ := athanorTest(t, "PC")
	clientsTest(t, srvModule)
	v := module.vueDistance()
	if v.Lien == "" || len(v.Chiffres) != 6 {
		t.Fatalf("the module shows no link or code: %+v", v)
	}
	if a, err := hub.lierAthanor(v.Lien, chiffresLisiblesTest(v.Chiffres), ""); err != nil || a.Etat != "attente" {
		t.Fatalf("pairing: %+v %v", a, err)
	}
	l := module.demandesEnAttente()
	if len(l) != 1 || !l[0].Athanor {
		t.Fatalf("the module's requests: %+v", l)
	}
	if err := module.repondreDemande(l[0].ID, true, "", false, nil); err != nil {
		t.Fatal(err)
	}
	if err := module.repondreDemande(l[0].ID, true, "", false, nil); err == nil {
		t.Error("a request answered twice")
	}
	var lien AthanorLie
	for i := 0; i < 3000 && lien.ID == ""; i++ {
		hub.mu.Lock()
		if len(hub.config.MesAthanor) == 1 {
			lien = hub.config.MesAthanor[0]
		}
		hub.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	if lien.ID == "" {
		t.Fatal("the Athanor never kept the module")
	}
	module.mu.Lock()
	appareils := append([]Appareil{}, module.config.Distance.Appareils...)
	module.mu.Unlock()
	if len(appareils) != 1 || !appareils[0].Athanor || appareils[0].MesAthanor {
		t.Fatalf("the module's devices: %+v", appareils)
	}
	if w := fenetreTest(hub, "GET", "/athanors/"+lien.ID+"/api/serveurs", "", "X-Athanor", module.csrf); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"serveurs"`) {
		t.Fatalf("the module's Servers through My Athanors: %d %s", w.Code, w.Body.String())
	}
}
