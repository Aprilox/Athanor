package main

// athanor health ID [KIT]: one check of Setup & health, on the pilot's side (WSL or Linux, native Windows,
// macOS), with the lines and exit codes the application reads (its summary picks the lines that say
// MISSING, FAIL, ERROR, NOT FOUND, ABSENT, UNREACHABLE…). athanor health --repair ID [KIT]: the automatic
// repair of that check. athanor claude-token: Claude Code's own sign-in (claude setup-token), in a window.
// The commands run in the kit folder (the application starts them there), with the kit's .env loaded
// (KEY=VALUE lines, never executed) and ~/.local/bin and system/bin first in the PATH.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func init() {
	enregistrerCommande("health", "health ID [KIT] | health --repair ID [KIT]: one check of Setup & health and its automatic repair (the application)", lancerSante)
	enregistrerCommande("claude-token", "claude-token [KIT]: Claude Code's sign-in, which shows the subscription's token (claude setup-token; the application, in a window)", lancerJetonClaude)
	enregistrerCommande("repair", "repair INSTRUCTION_FILE: a Claude session that repairs the kit, outside the sandbox (the application's Setup & health)", lancerReparation)
	enregistrerCommande("test-sandbox", "test-sandbox [KIT]: a short Claude session really tries to leave the sandbox (the application's Setup & health)", lancerTesterCage)
}

// kitSante: the kit folder of a check (its argument, else the current folder), with its .env loaded and
// the PATH completed.
func kitSante(args []string) string {
	kit := ""
	if len(args) > 0 && args[0] != "" {
		kit = cheminNatifPilote(args[0])
	} else if wd, err := os.Getwd(); err == nil {
		kit = wd
	}
	kit = abspathOS(kit)
	chargerEnvSante(kit)
	return kit
}

var reLigneEnvSante = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)

// chargerEnvSante: the kit's .env exported (as the scripts did: each KEY=VALUE line, never evaluated, the
// value as written), then ~/.local/bin and the kit's system/bin first in the PATH.
func chargerEnvSante(kit string) {
	origine := origineConnexion()
	defer appliquerConnexionProcessus(kit, "", origine) // only the chosen connection (connexion_claude.go)
	kitConnexion = kit
	if b, err := os.ReadFile(filepath.Join(kit, ".env")); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSuffix(l, "\r")
			if m := reLigneEnvSante.FindStringSubmatch(l); m != nil {
				_ = os.Setenv(m[1], m[2])
			}
		}
	}
	prefixerPath(filepath.Join(maisonSante(), ".local", "bin"), filepath.Join(kit, "system", "bin"))
}

func maisonSante() string {
	if h := os.Getenv("HOME"); h != "" && runtime.GOOS != "windows" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}

// prefixerPath: these folders first in the PATH (in this order).
func prefixerPath(dossiers ...string) {
	sep := string(os.PathListSeparator)
	_ = os.Setenv("PATH", strings.Join(dossiers, sep)+sep+os.Getenv("PATH"))
}

// sortieSante: what a check writes (the application reads both streams together).
var sortieSante io.Writer = os.Stdout

func direSante(format string, a ...any) { fmt.Fprintf(sortieSante, format+"\n", a...) }

// executerSante: a program with this command's outputs; its exit code (127: not found, as a shell says).
func executerSante(nom string, args ...string) int {
	chemin, err := exec.LookPath(nom)
	if err != nil {
		direSante("%s: command not found", nom)
		return 127
	}
	c := commande(chemin, args...)
	c.Stdout, c.Stderr = sortieSante, sortieSante
	return codeSortieSante(c.Run(), c)
}

func codeSortieSante(err error, c *exec.Cmd) int {
	if err == nil {
		return 0
	}
	if c != nil && c.ProcessState != nil {
		if code := c.ProcessState.ExitCode(); code >= 0 {
			return code
		}
		return 1
	}
	if errors.Is(err, exec.ErrNotFound) {
		return 127
	}
	return 126
}

// sortieDe: a program's output (both streams) and its exit code, stopped after delai (code 124, as timeout).
func sortieDe(delai time.Duration, nom string, args ...string) (string, int) {
	chemin, err := exec.LookPath(nom)
	if err != nil {
		return nom + ": command not found", 127
	}
	ctx, fin := context.WithTimeout(context.Background(), delai)
	defer fin()
	c := commandeContexte(ctx, chemin, args...)
	c.WaitDelay = 5 * time.Second
	var b strings.Builder
	c.Stdout, c.Stderr = &b, &b
	err = c.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return b.String(), 124
	}
	return b.String(), codeSortieSante(err, c)
}

func premiereLigneSante(s string) string {
	l, _, _ := strings.Cut(strings.ReplaceAll(s, "\r", ""), "\n")
	return l
}

func lancerSante(args []string) int {
	reparer := false
	if len(args) > 0 && args[0] == "--repair" {
		reparer, args = true, args[1:]
	}
	if !argsValides("health", args, 2) {
		return 2
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: athanor health [--repair] ID [KIT]")
		return 2
	}
	id := args[0]
	kit := kitSante(args[1:])
	if err := os.Chdir(kit); err != nil {
		fmt.Fprintln(os.Stderr, "Tool folder not accessible: "+kit)
		return 1
	}
	if reparer {
		return reparerSante(id, kit)
	}
	f := verifSante(runtime.GOOS, id)
	if f == nil {
		fmt.Fprintf(os.Stderr, "athanor health: unknown check %q\n", id)
		return 2
	}
	return f(kit)
}

// verifSante: the check ID of this system (the lists of sante.go, natif.go and sante_mac.go).
func verifSante(goos, id string) func(kit string) int {
	communs := map[string]func(string) int{"jeton": santeJeton, "outils_pc": santeOutilsPC, "outils_kit": santeOutilsKit, "ponytail": santePonytail}
	var propres map[string]func(string) int
	switch goos {
	case "windows":
		propres = map[string]func(string) int{"git_bash": santeGitBash, "outils": santeOutilsNatifs, "claude": santeClaudeNatif, "rtk": santeRTK}
	case "darwin":
		propres = map[string]func(string) int{"macos": santeMacOS, "internet": santeInternetMac, "paquets": santePaquetsMac, "barriere": santeBarriereMac, "claude": santeClaude, "rtk": santeRTK}
	default:
		propres = map[string]func(string) int{"wsl": santeWSL, "linux": santeLinux, "internet": santeInternet, "paquets": santePaquets, "barriere": santeBarriere,
			"claude": santeClaude, "rtk": santeRTK, "docker": santeDocker, "admin": santeAdmin}
	}
	if f := propres[id]; f != nil {
		return f
	}
	return communs[id]
}

// ---------------------------------------------------------------------------- the checks

// santeLinux: the distribution and its kernel (the Linux app).
func santeLinux(string) int {
	noyau, _ := sortieDe(10*time.Second, "uname", "-r")
	nom := "Linux"
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
				nom = strings.Trim(v, `"'`)
				break
			}
		}
	}
	direSante("%s, kernel %s", nom, strings.TrimSpace(noyau))
	return santeRoot()
}

// texteRoot: why Athanor cannot run as root (the check says it, and Start refuses with it).
const texteRoot = "Athanor runs as root: Claude Code refuses to work as root. Create a normal user (adduser NAME, then usermod -aG sudo NAME), log in as that user and start Athanor again."

// santeRoot: Claude Code refuses to work with full permissions as root (a fresh server's only account).
func santeRoot() int {
	if estRoot() {
		direSante("%s", texteRoot)
		return 1
	}
	return 0
}

// estRoot: Athanor runs as root (Linux, macOS).
func estRoot() bool { return runtime.GOOS != "windows" && os.Geteuid() == 0 }

func santeWSL(string) int {
	noyau, _ := sortieDe(10*time.Second, "uname", "-r")
	nom := ""
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.Contains(l, "PRETTY") {
				if _, v, ok := strings.Cut(l, "="); ok {
					nom = v
				}
				break
			}
		}
	}
	direSante("WSL_OK %s %s", strings.TrimSpace(noyau), nom)
	return 0
}

// santeInternet: claude.ai's name resolves (as getent hosts), then an answer from it (as curl -s, no redirect
// followed: its HTTP code; 000 when nothing answered).
func santeInternet(string) int {
	if _, err := net.LookupHost("claude.ai"); err != nil {
		return 2
	}
	return santeInternetMac("")
}

func santeInternetMac(string) int {
	cl := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cl.Get("https://claude.ai/")
	if err != nil {
		direSante("claude.ai reachable (code 000)")
		return 1
	}
	io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
	r.Body.Close()
	direSante("claude.ai reachable (code %03d)", r.StatusCode)
	return 0
}

func listerProgrammes(noms []string) int {
	m := 0
	for _, p := range noms {
		if _, err := exec.LookPath(p); err == nil {
			direSante("ok  %s", p)
		} else {
			direSante("MISSING %s", p)
			m = 1
		}
	}
	return m
}

func santePaquets(string) int {
	return listerProgrammes([]string{"git", "jq", "curl", "node", "npm", "bwrap", "socat", "rg", "convert", "ffmpeg", "zip", "Xvfb", "ssh", "gh"})
}

func santePaquetsMac(string) int {
	prefixerPath("/opt/homebrew/bin", "/usr/local/bin")
	return listerProgrammes([]string{"brew", "git", "jq", "curl", "node", "npm", "rg", "magick", "ffmpeg", "gh"})
}

func santeBarriere(string) int {
	if c := executerSante("bwrap", "--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc", "true"); c != 0 {
		return c
	}
	direSante("bubblewrap OK")
	if _, c := sortieDe(2*time.Minute, "npm", "ls", "-g", "@anthropic-ai/sandbox-runtime"); c != 0 {
		direSante("seccomp filter MISSING")
		return 2
	}
	direSante("seccomp filter OK")
	return 0
}

// santeBarriereMac: Seatbelt really refuses a write it was told to refuse.
func santeBarriereMac(string) int {
	const se = "/usr/bin/sandbox-exec"
	if _, err := os.Stat(se); err != nil {
		direSante("sandbox-exec MISSING (%s)", se)
		return 1
	}
	d, err := os.MkdirTemp("", "athanor-seatbelt-")
	if err != nil {
		direSante("Seatbelt check IMPOSSIBLE: %v", err)
		return 1
	}
	defer os.RemoveAll(d)
	if r, err := filepath.EvalSymlinks(d); err == nil {
		d = r // /var/folders is /private/var/folders: Seatbelt matches the real path
	}
	c := commande(se, "-p", `(version 1)(allow default)(deny file-write* (subpath "`+d+`"))`, "/usr/bin/touch", filepath.Join(d, "x"))
	_ = c.Run()
	if _, err := os.Stat(filepath.Join(d, "x")); err == nil {
		direSante("sandbox-exec does NOT block writing")
		return 1
	}
	direSante("Seatbelt OK")
	return 0
}

func santeClaude(string) int { return executerSante("claude", "--version") }

// santePonytail: Ponytail is built into Athanor (ponytail.go); the check says whether Settings switch it on.
func santePonytail(kit string) int {
	if !ponytailDansEnv(filepath.Join(kit, ".env")) {
		direSante("Ponytail %s built in, switched OFF in Settings (PONYTAIL=0)", versionPonytail)
		return 1
	}
	direSante("Ponytail %s built in and on: the lead, the workers, every sub-agent and the chat get it", versionPonytail)
	if n := noteAmont(kit, "Ponytail", "dietrichgebert/ponytail", versionPonytail); n != "" {
		direSante("%s", n)
	}
	return 0
}

// santeRTK: RTK in the kit answers (Linux, macOS, native Windows), and whether Settings switch it on.
func santeRTK(kit string) int {
	r := cheminRTK(kit)
	if !rtkUtilisable(r) {
		direSante("RTK not installed (optional): Repair downloads it")
		return 1
	}
	// the RTK of this version of Athanor, the same on every Athanor (versions_outils.go)
	inst := versionRTKInstallee(r)
	if inst == "" {
		return executerSante(r, "--version")
	}
	if "v"+inst != versionRTK {
		direSante("RTK %s installed, but this version of Athanor uses %s: Repair installs it", inst, strings.TrimPrefix(versionRTK, "v"))
		return 1
	}
	direSante("RTK %s, the version this Athanor uses", inst)
	if n := noteAmont(kit, "RTK", "rtk-ai/rtk", versionRTK); n != "" {
		direSante("%s", n)
	}
	for _, l := range LireEnv(filepath.Join(kit, ".env")) {
		if l.Cle == "RTK" && strings.TrimSpace(l.Valeur) == "0" {
			direSante("RTK installed, switched OFF in Settings (RTK=0)")
			return 1
		}
	}
	return 0
}

func santeDocker(string) int {
	if _, c := sortieDe(2*time.Minute, "docker", "info"); c != 0 {
		direSante("Docker UNREACHABLE (optional)")
		return 1
	}
	direSante("Docker reachable")
	return 0
}

// santeAdmin: the scheduled task "Athanor - installations" exists (WSL: through schtasks.exe).
func santeAdmin(string) int {
	s := "/mnt/c/Windows/System32/schtasks.exe"
	if st, err := os.Stat(s); err != nil || st.Mode()&0o111 == 0 {
		direSante("schtasks UNREACHABLE")
		return 1
	}
	c := commande(s, "/query", "/tn", "Athanor - installations")
	if st, err := os.Stat("/mnt/c"); err == nil && st.IsDir() {
		c.Dir = "/mnt/c" // a WSL folder as the current one makes Windows warn
	}
	if c.Run() != nil {
		direSante("Task ABSENT: Claude can only install portable software")
		return 1
	}
	// a task made by an older version runs the former PowerShell script, removed since: allowed again
	if presente, aJour := tacheAdminEtat(); presente && !aJour {
		direSante("Task OUTDATED (made by an older version): Repair allows it again (one UAC prompt)")
		return 1
	}
	direSante("Task present")
	return 0
}

// santeOutilsPC: the PC tools detected (athanor detect, into logs/detection), the head of PC_TOOLS.md.
func santeOutilsPC(kit string) int {
	projet := filepath.Join(kit, "logs", "detection")
	_ = os.MkdirAll(projet, 0o755)
	_ = os.MkdirAll(filepath.Join(kit, "tools"), 0o755)
	_ = os.Setenv("PROJECT", projet)
	if exe, err := os.Executable(); err == nil {
		c := commande(exe, "detect", kit)
		c.Dir = kit
		_ = c.Run()
	}
	f := filepath.Join(projet, ".athanor", "PC_TOOLS.md")
	b, err := os.ReadFile(f)
	if err != nil {
		direSante("sed: can't read %s: No such file or directory", f)
		return 2
	}
	return imprimerLignes(string(b), 3, 25)
}

// imprimerLignes: lines de..a (from 1) of a text, as sed -n 'de,ap'.
func imprimerLignes(texte string, de, a int) int {
	sc := bufio.NewScanner(strings.NewReader(texte))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for n := 1; sc.Scan() && n <= a; n++ {
		if n >= de {
			direSante("%s", sc.Text())
		}
	}
	return 0
}

// santeOutilsKit: the executable passes its autotest, and the kit has its texts.
func santeOutilsKit(kit string) int {
	nom := "athanor"
	if runtime.GOOS == "windows" {
		nom = "Athanor.exe"
	}
	exe, err := os.Executable()
	if err != nil {
		direSante("%s ERROR: its autotest fails (Rebuild Athanor)", nom)
		return 1
	}
	c := commande(exe, "self-test", kit)
	c.Dir = kit
	if c.Run() != nil {
		direSante("%s ERROR: its autotest fails (Rebuild Athanor)", nom)
		return 1
	}
	if st, err := os.Stat(filepath.Join(kit, "template", "CLAUDE.md")); err != nil || !st.Mode().IsRegular() {
		direSante("ERROR: template/CLAUDE.md is missing (open Athanor again: it puts its files back)")
		return 1
	}
	direSante("kit OK")
	return 0
}

// santeJeton: the connection chosen in Settings (the subscription's token, an API key, or another AI service's key)
// is in .env, and a tiny Haiku session answers with it (on another AI, its fastest model: the process has its
// variables, appliquerConnexionProcessus).
func santeJeton(kit string) int {
	c := connexionCourante(kit, "") // the list's first usable connection, the one this process was given
	if c.ia() {
		if c.IA == nil || !c.IA.utilisable() {
			pourquoi := "its file is missing"
			if c.IA != nil {
				pourquoi = c.IA.Probleme
			}
			direSante("The AI service %s cannot be used: %s (Settings › AI › AI connections)", c.nomService(), pourquoi)
			return 3
		}
		if c.Cle == "" {
			direSante("Key ABSENT for %s (Settings › AI › AI connections)", c.nomService())
			return 3
		}
	} else if c.api() {
		if len(c.Cle) < 20 {
			direSante("API key ABSENT from .env (Settings › AI › AI connections: API mode is chosen)")
			return 3
		}
		if !strings.HasPrefix(c.Cle, "sk-ant-") {
			direSante(`WARNING: the API key does not start with "sk-ant-": is it the right one?`)
		}
	} else if len(c.Jeton) < 20 {
		direSante("Token ABSENT from .env (Settings)")
		return 3
	}
	_ = os.Setenv("ENABLE_CLAUDEAI_MCP_SERVERS", "false")
	brut, code := sortieDe(120*time.Second, "claude", "-p", "Answer exactly: TOKEN_OK", "--model", "haiku", "--max-turns", "1", "--output-format", "json")
	sortie, _, _ := reponseJSONClaude(brut)
	noterDepenseCourte(brut, "health check") // a fraction of a cent, counted with the rest in API mode
	if strings.Contains(sortie, "TOKEN_OK") {
		if c.ia() {
			direSante("Connection OK (%s, %s)", c.nomService(), c.IA.modele("haiku"))
		} else if c.api() {
			direSante("Connection OK (API key: each run is billed to the API account)")
		} else {
			direSante("Connection OK")
		}
		return 0
	}
	if c.ia() {
		switch classerErreurIA(c.IA, sortie+"\n"+brut) {
		case "refusee":
			direSante("%s refused the key: change it in Settings › AI › AI connections", c.nomService())
			return 1
		case "vide":
			direSante("%s accepted the key, but it has no credit left: add credit on the service's site, or put another key", c.nomService())
			return 1
		}
	} else if reCreditTextePilote.MatchString(sortie + "\n" + brut) {
		direSante("API key accepted, but the API account has no credit left: add credit (console.anthropic.com › Billing), or put another key")
		return 1
	}
	lignes := strings.Split(strings.TrimRight(strings.ReplaceAll(sortie, "\r", ""), "\n"), "\n")
	derniere := ""
	for i := len(lignes) - 1; i >= 0; i-- {
		if strings.TrimSpace(lignes[i]) != "" {
			derniere = lignes[i]
			break
		}
	}
	direSante("Test session FAILED (code %d): %s", code, couperCaracteres(derniere, 200))
	direSante("--- full output ---")
	if len(lignes) > 12 {
		lignes = lignes[len(lignes)-12:]
	}
	for _, l := range lignes {
		direSante("%s", l)
	}
	return 1
}

// ---------------------------------------------------------------------------- native Windows

func santeGitBash(string) int {
	b := trouverBashNatifPilote()
	if b == "" {
		direSante("Native Windows mode: Git for Windows (Git Bash) is missing. Setup & health -> Install everything, or Options -> back to the WSL mode.")
		return 1
	}
	v, code := sortieDe(30*time.Second, b, "--version")
	if code != 0 || strings.TrimSpace(v) == "" {
		direSante("Git Bash ERROR: %s does not run (code %d)", b, code)
		return 1
	}
	direSante("Git Bash OK: %s", premiereLigneSante(v))
	return 0
}

// jqWindows: jq.exe in the PATH, else where winget puts it, else in the kit's tools/bin.
func jqWindows(kit string) string {
	if j, err := exec.LookPath("jq.exe"); err == nil {
		return j
	}
	la := os.Getenv("LOCALAPPDATA")
	var c []string
	if la != "" {
		c = append(c, filepath.Join(la, "Microsoft", "WinGet", "Links", "jq.exe"))
		for _, motif := range []string{"jq.exe", "jq-windows-amd64.exe"} {
			g, _ := filepath.Glob(filepath.Join(la, "Microsoft", "WinGet", "Packages", "jqlang.jq_*", motif))
			c = append(c, g...)
		}
	}
	c = append(c, `C:\ProgramData\chocolatey\bin\jq.exe`, filepath.Join(kit, "tools", "bin", "jq.exe"))
	for _, f := range c {
		if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
			return f
		}
	}
	return ""
}

// santeOutilsNatifs: the Windows programs the pilot needs, with their version (jq, python, node, gh and uv
// are optional: Athanor itself no longer uses jq). A program counts when it is found and answers --version.
func santeOutilsNatifs(kit string) int {
	m := 0
	for _, p := range []string{"git", "jq", "curl", "python", "node", "gh", "uv"} {
		prog := p
		if p == "jq" {
			prog = jqWindows(kit)
		}
		v, code := "", 127
		if prog != "" {
			v, code = sortieDe(60*time.Second, prog, "--version")
		}
		v = strings.TrimSpace(premiereLigneSante(v))
		if code == 0 && v != "" {
			direSante("ok  %s: %s", p, v)
			continue
		}
		switch p {
		case "jq", "python", "node", "gh", "uv":
			direSante("MISSING %s (optional)", p)
		default:
			direSante("MISSING %s", p)
			m = 1
		}
	}
	return m
}

var reVersionClaudeSante = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+`)

// santeClaudeNatif: Claude Code for Windows, recent enough for the native mode.
func santeClaudeNatif(string) int {
	v, _ := sortieDe(60*time.Second, "claude", "--version")
	v = premiereLigneSante(v)
	direSante("%s", v)
	n := reVersionClaudeSante.FindString(v)
	if n == "" {
		return 1
	}
	if !versionPlusRecenteOuEgale(n, "2.1.281") {
		direSante("Claude Code %s is too OLD for the native mode (2.1.281 at least, and the latest models): Install everything updates it", n)
		return 1
	}
	return 0
}

// ---------------------------------------------------------------------------- macOS

func santeMacOS(string) int {
	v, _ := sortieDe(10*time.Second, "sw_vers", "-productVersion")
	m, _ := sortieDe(10*time.Second, "uname", "-m")
	direSante("macOS %s (%s)", strings.TrimSpace(v), strings.TrimSpace(m))
	return santeRoot()
}

// ---------------------------------------------------------------------------- repairs

func reparerSante(id, kit string) int {
	switch id {
	case "claude":
		return reparerClaude()
	case "rtk":
		return reparerRTK(kit)
	case "ponytail":
		if err := EcrireEnv(filepath.Join(kit, ".env"), map[string]string{"PONYTAIL": "1"}); err != nil {
			direSante("Ponytail: .env IMPOSSIBLE to write: %v", err)
			return 1
		}
		direSante("Ponytail switched on (PONYTAIL=1): from the next start of a pilot")
		return santePonytail(kit)
	case "outils_kit":
		return reparerOutilsKit(kit)
	}
	fmt.Fprintf(os.Stderr, "athanor health: no automatic repair for %q\n", id)
	return 2
}

// reparerClaude: Anthropic's installer (https://claude.ai/install.sh) run with sh, then ~/.local/bin in
// the PATH of the user's shells (Linux).
func reparerClaude() int {
	cl := &http.Client{Timeout: 2 * time.Minute}
	r, err := cl.Get("https://claude.ai/install.sh")
	if err != nil {
		direSante("Download of Claude Code's installer FAILED: %v", err)
		return 1
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		direSante("Download of Claude Code's installer FAILED: HTTP %d", r.StatusCode)
		return 1
	}
	f, err := os.CreateTemp("", "claude-install-*.sh")
	if err != nil {
		direSante("Claude Code's installer IMPOSSIBLE: %v", err)
		return 1
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, io.LimitReader(r.Body, 20<<20))
	f.Close()
	if err != nil {
		direSante("Download of Claude Code's installer FAILED: %v", err)
		return 1
	}
	if code := executerSante("sh", f.Name()); code != 0 {
		return code
	}
	if runtime.GOOS == "linux" {
		ajouterPathBashrc(filepath.Join(maisonSante(), ".bashrc"))
	}
	return 0
}

// ajouterPathBashrc: the line that puts ~/.local/bin in the PATH, unless .bashrc already names it.
func ajouterPathBashrc(f string) {
	b, _ := os.ReadFile(f)
	if strings.Contains(string(b), ".local/bin") {
		return
	}
	g, err := os.OpenFile(f, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer g.Close()
	if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
		g.WriteString("\n")
	}
	g.WriteString(`export PATH="$HOME/.local/bin:$PATH"` + "\n")
}

// reparerRTK: RTK downloaded when missing, then switched on in Settings when it was off.
func reparerRTK(kit string) int {
	if !rtkUtilisable(cheminRTK(kit)) || "v"+versionRTKInstallee(cheminRTK(kit)) != versionRTK {
		if err := installerRTK(kit); err != nil {
			direSante("RTK download FAILED: %v", err)
			return 1
		}
	}
	for _, l := range LireEnv(filepath.Join(kit, ".env")) {
		if l.Cle == "RTK" && strings.TrimSpace(l.Valeur) == "0" {
			if err := EcrireEnv(filepath.Join(kit, ".env"), map[string]string{"RTK": "1"}); err != nil {
				direSante("RTK: .env IMPOSSIBLE to write: %v", err)
				return 1
			}
			direSante("RTK switched on (RTK=1): from the next start of a pilot")
		}
	}
	return santeRTK(kit)
}

// reparerOutilsKit: the kit's executable gets its execute bits back (an archive extracted without them).
func reparerOutilsKit(kit string) int {
	for _, nom := range []string{"athanor", filepath.Join("system", "bin", "rtk")} {
		f := filepath.Join(kit, nom)
		if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
			_ = os.Chmod(f, st.Mode()|0o111)
		}
	}
	direSante("permissions restored")
	return 0
}

// lancerJetonClaude: claude setup-token in this window (sign in in the browser, the token is shown).
func lancerJetonClaude(args []string) int {
	if !argsValides("claude-token", args, 1) {
		return 2
	}
	kitSante(args)
	chemin, err := exec.LookPath("claude")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Claude Code NOT FOUND: repair the \"Claude Code\" line first.")
		return 127
	}
	c := commande(chemin, "setup-token")
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return codeSortieSante(c.Run(), c)
}
