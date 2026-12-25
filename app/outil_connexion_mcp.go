package main

// athanor mcp-login KIT ID LINE…: the window where the user signs in once to a remote MCP server (its
// OAuth): the lines of explanation, then Claude Code with that server only.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func init() {
	enregistrerCommande("mcp-login", "mcp-login KIT ID LINE…: signing in once to a remote MCP server of the library, in Claude Code (the app's window)", lancerConnexionMCP)
	enregistrerCommande("mcp-status", "mcp-status KIT: the remote MCP servers of the library Claude Code is signed in to (JSON)", lancerEtatMCP)
	enregistrerCommande("mcp-logout", "mcp-logout KIT ID: signing out of a remote MCP server of the library", lancerDeconnexionMCP)
}

// chargerEnvKit: the tool's .env into this process (KEY=VALUE lines, never executed; what is already set
// stays), and the PATH Claude Code and the gateways are found in. dossier: the project the run is for, whose own
// connections it takes ("": Settings').
func chargerEnvKit(kit, dossier string) {
	dossier = dossierDeProjet(dossier)
	origine := origineConnexion()
	defer appliquerConnexionProcessus(kit, dossier, origine) // only the chosen connection (connexion_claude.go)
	kitConnexion, projetConnexion = kit, dossier
	// what the project replaces of Settings › AI (Manage: RTK, Ponytail…), as its pilot: set first, so that .env's
	// own values do not take their place
	if dossier != "" {
		for k, v := range envProjetPilote(dossier) {
			if _, ok := os.LookupEnv(k); !ok {
				_ = os.Setenv(k, v)
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(kit, ".env")); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if m := reCleEnvPilote.FindStringSubmatch(strings.TrimSuffix(l, "\r")); m != nil {
				if _, ok := os.LookupEnv(m[1]); !ok {
					_ = os.Setenv(m[1], m[2])
				}
			}
		}
	}
	home, _ := os.UserHomeDir()
	if h := os.Getenv("HOME"); h != "" {
		home = h
	}
	sep := string(os.PathListSeparator)
	_ = os.Setenv("PATH", filepath.Join(home, ".local", "bin")+sep+filepath.Join(kit, "system", "bin")+sep+os.Getenv("PATH"))
}

func lancerConnexionMCP(args []string) int {
	args = cheminsOutil(args)
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: athanor mcp-login KIT ID [LINE…]")
		return 2
	}
	kit := abspathOS(args[0])
	_ = os.Chdir(kit)
	chargerEnvKit(kit, "")
	f, err := os.CreateTemp("", "athanor-mcp-*.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	f.Close()
	defer os.Remove(f.Name())
	if lancerExtensions([]string{"connection", kit, args[1], f.Name()}) != 0 {
		time.Sleep(8 * time.Second)
		return 1
	}
	for _, l := range args[2:] {
		fmt.Println(l)
	}
	fmt.Println()
	claude := trouverClaudePilote(estWindows)
	if claude == "" {
		claude = "claude"
	}
	c := commande(claude, "--mcp-config", f.Name(), "--strict-mcp-config")
	c.Env = append(os.Environ(), "ENABLE_CLAUDEAI_MCP_SERVERS=false")
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	_ = c.Run()
	return 0
}

// ConnexionMCP: a remote server Claude Code is signed in to; Compte only when its token names it.
type ConnexionMCP struct {
	Compte string `json:"compte,omitempty"`
}

// identifiantsClaude: Claude Code's own credentials, where it keeps them (the login Keychain on a Mac, else a file).
func identifiantsClaude() []byte {
	dossier := os.Getenv("CLAUDE_CONFIG_DIR")
	// shortcut: a Mac with its own CLAUDE_CONFIG_DIR reads the file only, when Claude Code documents that Keychain item's name
	if runtime.GOOS == "darwin" && dossier == "" {
		if out, err := outilCoffre("", "security", "find-generic-password", "-s", "Claude Code-credentials", "-w"); err == nil {
			return []byte(out)
		}
	}
	if dossier == "" {
		h, _ := os.UserHomeDir()
		dossier = filepath.Join(h, ".claude")
	}
	b, _ := os.ReadFile(filepath.Join(dossier, ".credentials.json"))
	return b
}

// connexionsMCP: among the library's remote servers, those with a sign-in that still works (or renews itself).
func connexionsMCP(kit string, identifiants []byte, maintenant time.Time) map[string]ConnexionMCP {
	var c struct {
		OAuth map[string]struct {
			Nom          string  `json:"serverName"`
			URL          string  `json:"serverUrl"`
			Jeton        string  `json:"accessToken"`
			Renouveler   string  `json:"refreshToken"`
			ExpirationMs float64 `json:"expiresAt"`
		} `json:"mcpOAuth"`
	}
	_ = json.Unmarshal(identifiants, &c)
	biblio := lireJSONOrdonne(filepath.Join(kit, "extensions", "bibliotheque.json")).objet("mcp")
	secrets := lireJSONOrdonne(filepath.Join(kit, "extensions", "secrets.json"))
	r := map[string]ConnexionMCP{}
	for _, x := range c.OAuth {
		if x.Jeton == "" || !biblio.a(x.Nom) || x.Renouveler == "" && x.ExpirationMs > 0 && x.ExpirationMs <= float64(maintenant.UnixMilli()) {
			continue
		}
		s, _ := serveurMCP(kit, x.Nom, biblio.objet(x.Nom), secrets.objet(x.Nom), kit, "")
		if s == nil {
			continue
		}
		if u, _ := s.brut("url").(string); u == x.URL { // the same name at another address: another sign-in
			r[x.Nom] = ConnexionMCP{Compte: compteDuJeton(x.Jeton)}
		}
	}
	return r
}

// compteDuJeton: the account a token names, for display only (its signature is not checked); "" for an opaque one.
func compteDuJeton(jeton string) string {
	p := strings.Split(jeton, ".")
	if len(p) != 3 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(p[1])
	var c struct {
		Email string `json:"email"`
		Nom   string `json:"preferred_username"`
	}
	if err != nil || json.Unmarshal(b, &c) != nil {
		return ""
	}
	return firstNonEmpty(c.Email, c.Nom)
}

func lancerEtatMCP(args []string) int {
	args = cheminsOutil(args)
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: athanor mcp-status KIT")
		return 2
	}
	kit := abspathOS(args[0])
	chargerEnvKit(kit, "")
	b, _ := json.Marshal(connexionsMCP(kit, identifiantsClaude(), time.Now()))
	fmt.Println(string(b))
	return 0
}

// lancerDeconnexionMCP: "claude mcp logout" only knows the servers of its folder or its configuration: the server
// is given to it in a folder of its own.
func lancerDeconnexionMCP(args []string) int {
	args = cheminsOutil(args)
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: athanor mcp-logout KIT ID")
		return 2
	}
	kit, id := abspathOS(args[0]), args[1]
	chargerEnvKit(kit, "")
	d, err := os.MkdirTemp("", "athanor-mcp-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(d)
	if lancerExtensions([]string{"connection", kit, id, filepath.Join(d, ".mcp.json")}) != 0 {
		return 1
	}
	c := commande(firstNonEmpty(trouverClaudePilote(estWindows), "claude"), "--settings", `{"enableAllProjectMcpServers":true}`, "mcp", "logout", id)
	c.Dir = d
	out, err := c.CombinedOutput()
	if _, reste := connexionsMCP(kit, identifiantsClaude(), time.Now())[id]; err != nil || reste {
		fmt.Fprintln(os.Stderr, firstNonEmpty(strings.TrimSpace(string(out)), "Claude Code kept the sign-in"))
		return 1
	}
	return 0
}
