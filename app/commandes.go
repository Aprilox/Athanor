package main

// The sub-commands of the single executable: "athanor COMMAND ARGUMENTS…" (Athanor.exe on Windows).
// The kit moves to Go step by step (docs: "Athanor en Go — plan de migration"): each script that becomes
// Go becomes one of these, and the scripts that remain call it. Without a sub-command (or with the app's
// own options, --kit=…), the executable is the application.
//
// Their French names before 3.6.0 stay valid (anciens_noms.go).

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
)

// versionAthanor: kept equal to ProductVersion of winres/athanor.rc (TestVersionAlignee).
const versionAthanor = "5.4.0"

type sousCommande struct {
	aide  string
	lance func(args []string) int
}

var sousCommandes map[string]sousCommande

// enregistrerCommande: a sub-command declared in its own file (func init), whatever the order of the files.
func enregistrerCommande(nom, aide string, lance func(args []string) int) {
	if sousCommandes == nil {
		sousCommandes = map[string]sousCommande{}
	}
	sousCommandes[nom] = sousCommande{aide, lance}
}

func init() {
	for n, c := range map[string]sousCommande{
		"team":                 {"team import KIT PROJECT | json KIT PROJECT AGENTS_DIR [--worker] | sheet KIT PROJECT AGENTS_DIR: the team of sub-agents (the pilot)", lancerEquipe},
		"extensions":           {"extensions prepare KIT PROJECT PRIVATE_DIR [...] | mcp KIT PROJECT FILE [...] | test KIT PROJECT ID | connection KIT ID FILE: the skills, plugins and MCP servers of a session", lancerExtensions},
		"screenshots":          {"screenshots [folder] | --accept: Claude's screenshots against the reference, sheets to look at (athanor screenshots in the workshop)", lancerAtelier("screenshots")},
		"map":                  {"map: writes .athanor/MAP.md, the files, functions and outlines of $PROJECT", lancerAtelier("map")},
		"archive":              {"archive: old checked milestones and old log entries of $PROJECT into .athanor/archives/", lancerAtelier("archive")},
		"todo":                 {"todo add|edit|list|ok|missing|resolved|wait ...: the tasks for the user (Claude's command)", lancerTodo},
		"task-status":          {"task-status PROJECT: how many tasks wait for the user or for Claude (the pilot)", lancerEtatTaches},
		"plan":                 {"plan list PLAN | overlap PLAN LINE [RUNNING...] | documentation | tick PLAN ID: the plan's milestones for the parallel mode (the pilot)", lancerPlan},
		"solutions":            {"solutions tidy FILE WHAT | merge MAIN COPY: .athanor/SOLUTIONS.md kept short, a worker's merged (the pilot)", lancerSolutions},
		"worker-settings":      {"worker-settings SETTINGS DIR...: a parallel worker's settings, the project's .git and tools folder opened in its sandbox (the pilot)", lancerReglagesOuvrier},
		"bridge":               {"bridge KIT [PROJECT]: the bridge between Claude's sandbox and the PC tools (the pilot, WSL and Linux)", lancerPont},
		"roblox-sync":          {"roblox-sync serve PROJECT PIDFILE | payload PROJECT: a Rojo project's scripts, live in the open Roblox Studio (the pilot)", lancerRobloxSync},
		"rebuild":              {"rebuild --diff | --compile [--tests] [--force] | --undo [KIT]: rebuilds this executable from the kit's app/ (after a repair), checked, the previous one kept", lancerReparer},
		"github":               {"github status|push|published|test|save|auto|branch|unlink|move|identity|set-identity|pilot-identity … | scan | workshop | hook: a project's GitHub link, on every system (the former system/github.sh)", lancerGitHub},
		"gateway":              {"gateway adb|blender|install-windows|pc-exec|roblox-studio|tool|unreal-cmd|unreal-editor|unreal-uat|windows-var ARGS: the PC side of the gateways of system/bin (WSL; the bridge and the pilot)", lancerPasserelle},
		"mcp-cage":             {"mcp-cage NAME TOOLS [--rw DIR]... [--ro DIR]... [--env NAME VALUE]... -- COMMAND...: a local MCP server in its cage (bubblewrap; Seatbelt on macOS)", lancerMCPCage},
		"build-deployment":     {"build-deployment KIT REPO COMMIT FOLDER ARCHIVE [--no-barrier] -- COMMAND: a deployment's build command in the pilot's barrier (the application)", lancerConstruireDeploiement},
		"mcp-windows":          {"mcp-windows [--env NAME VALUE]... -- PROGRAM...: an MCP server that is a Windows program, through WSL", lancerMCPWindows},
		"mcp-windows-watchdog": {"mcp-windows-watchdog PIDFILE SYS32 LAUNCHER PARENT: mcp-windows' watchdog", lancerGardeMCPWindows},
		"screen":               {"screen run PROGRAM... | capture PROJECT: Claude's screen on the Linux side", lancerEcran},
		"pilot":                {"pilot [PROJECT]: the autonomous work loop, parallel workers included (started by start)", lancerPilote},
		"resume":               {"resume PROJECT PRIVATE_DIR: at the pilot's start, what a stop in the middle or another PC left (git locks repaired, the rest in .athanor/RESUME.md for Claude)", lancerReprise},
		"mcp-open":             {"mcp-open KIT PROJECT OPENINGS.json: the programs the cycle's MCP servers drive, opened before it (the pilot)", lancerMCPOuvrir},
		"detect":               {"detect [KIT]: the PC tools and the toolchain, into system/pc_tools.env and PROJECT/.athanor/PC_TOOLS.md (the pilot)", lancerDetecter},
		"hook":                 {"hook files ALLOWED... [--read=DIR...] [--no-secrets] | hook bash | hook stop: the hooks of Claude's tools and of the end of its turn (stdin: the call)", lancerHook},
		"remote":               {"remote [--on NAME] [--alone] [--bring PATH] 'COMMAND': a command run on the project's compute server (Claude's command)", lancerDistant},
		"ahead":                {"ahead MILESTONE | ahead take|drop MILESTONE: the next milestone begun by a sub-agent in a copy of the project during a wait (Claude's command)", lancerAvance},
		"settings":             {"settings KIT OUTPUT.json: the Claude Code settings of a cycle (PROJECT in the environment; the pilot)", lancerReglages},
		"chat":                 {"chat settings PROJECT OUT: the Claude Code settings of the app's chat", lancerChatOutil},
		"handoff":              {"handoff context LOG | idle LOG | summary LOG [HANDOFF]: taking over a milestone when a session's context is full (the pilot)", lancerRelais},
		"cost":                 {"cost learn PRICES LOG | estimate PRICES LOG [CONFIG]: the prices learned on this PC and the cost of a cycle (the pilot)", lancerCout},
		"quota":                {"quota check RULES LOG...: the automatic stops on the subscription's quota (the pilot)", lancerQuota},
		"display":              {"display LOG END: the live display of a session that writes its stream into its log file (native Windows), until END exists", lancerAffichage},
		"images":               {"images frozen|passed LOG: a session silent right after a large image (its size), the largest image a session got past (the pilots)", lancerImages},
		"configure":            {"configure [KIT]: the configuration assistant, a few questions written into the tool's .env", lancerConfigurer},
		"install":              {"install [KIT]: the installation of Linux, WSL and macOS, once: Claude Code, the sandbox, RTK, the basic tools", lancerInstaller},
		"version":              {"version: prints the version of Athanor", lancerVersion},
		"help":                 {"help [COMMAND]: lists the commands, or the usage of one", lancerAide},
		"self-test":            {"self-test [KIT]: checks this executable and the kit (built-in files, scripts, texts, local/ replacements)", lancerAutotest},
		"isolate":              {"isolate [--detach] [--here] [--stop-all] [--pid FILE] -- PROGRAM ARGS: runs a Windows program in a job, on Claude's desktop when that option is on", LancerIsole},
		"keep-awake":           {"keep-awake FILE: keeps the PC awake while FILE is touched (a running pilot)", GarderEveille},
		"desktop-guard":        {"desktop-guard PID: brings the user back from Claude's desktop when the app disappears", GardienRetour},
	} {
		enregistrerCommande(n, c.aide, c.lance)
	}
}

// lancerSousCommande: the exit code and true when args name a sub-command ("isolate", or an older name of it).
// consolePartagee: the sub-command shares the console of the program that started it (console_windows.go).
var consolePartagee bool

// consoleMontree: the pilot's console when "Show the pilot's terminal" is on (Windows), where the pilot's
// output is copied; nil otherwise.
var consoleMontree *os.File

func lancerSousCommande(args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	// --window TITLE COMMAND…: an interactive step in a window of its own (the application opens it):
	// the step's own console on Windows, then "Press Enter to close" whatever its outcome
	// --login-env: the user's login environment first (a call from the application: wsl.exe --exec and
	// a Finder-started app have a bare PATH); env_connexion_unix.go
	// (--fenetre and --env-connexion: their names before 3.6.0, anciens_noms.go)
	fenetre := ""
	for len(args) > 0 {
		if len(args) >= 3 && (args[0] == "--window" || args[0] == "--fenetre") {
			fenetre, args = args[1], args[2:]
		} else if args[0] == "--login-env" || args[0] == "--env-connexion" {
			chargerEnvConnexion()
			args = args[1:]
		} else {
			break
		}
	}
	if len(args) == 0 {
		return 0, false
	}
	args = traduireAnciens(args)
	nom := args[0]
	switch nom {
	case "--version":
		nom = "version"
	case "--help", "-h":
		nom = "help"
	}
	c, ok := sousCommandes[nom]
	if !ok {
		if strings.HasPrefix(nom, "-") { // the application's own options (--kit=…, --yes)
			return 0, false
		}
		// a word that names no command (a typo in a terminal): said, never the application started instead
		partagerConsoleParent()
		fmt.Fprintf(os.Stderr, "athanor: unknown command %q. The commands: athanor help\n", nom)
		return 2, true
	}
	if fenetre == "" {
		consolePartagee = partagerConsoleParent()
		if !consolePartagee && (nom == "pilot" || (nom == "start" && slices.Contains(args, "--watch"))) {
			consolePartagee = consoleCachee(lireConfig().TerminalPilote)
		}
		return c.lance(args[1:]), true
	}
	ouvrirConsole(fenetre)
	consolePartagee = true
	code := c.lance(args[1:])
	fmt.Fprint(os.Stdout, "\nPress Enter to close")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	return code, true
}

func afficherAide() {
	noms := make([]string, 0, len(sousCommandes))
	for n := range sousCommandes {
		noms = append(noms, n)
	}
	sort.Strings(noms)
	fmt.Fprintf(os.Stdout, "Athanor %s\nUsage: athanor [COMMAND ARGUMENTS…]   (no command: the application)\n"+
		"       athanor tui | gui              the application in the terminal (Linux, macOS) | in its window\n\n", versionAthanor)
	for _, n := range noms {
		fmt.Fprintf(os.Stdout, "  %s\n", aideCommande(n, sousCommandes[n].aide))
	}
	fmt.Fprintln(os.Stdout, "\nathanor help COMMAND: the usage of one command.")
}

func lancerVersion(args []string) int {
	if !argsValides("version", args, 0) {
		return 2
	}
	fmt.Println(versionAthanor)
	return 0
}

// aideCommande: a command's help, its name first (most helps start with their usage: never written twice).
func aideCommande(nom, a string) string {
	if !strings.HasPrefix(a, nom+" ") && !strings.HasPrefix(a, nom+":") {
		return nom + ": " + a
	}
	return a
}

// lancerAide: athanor help, or athanor help COMMAND (its help alone).
func lancerAide(args []string) int {
	if !argsValides("help", args, 1) {
		return 2
	}
	if len(args) == 0 {
		afficherAide()
		return 0
	}
	nom := traduireAnciens(args[:1])[0]
	c, ok := sousCommandes[nom]
	if !ok {
		fmt.Fprintf(os.Stderr, "athanor: unknown command %q. The commands: athanor help\n", args[0])
		return 2
	}
	fmt.Fprintln(os.Stdout, aideCommande(nom, c.aide))
	return 0
}

// argsValides: a command's arguments checked against its usage: each option among those it knows, at most max
// other arguments (-1: any number). False after saying what is wrong, with the command's usage.
func argsValides(nom string, args []string, max int, options ...string) bool {
	n := 0
	for _, a := range args {
		if len(a) > 1 && a[0] == '-' {
			if !slices.Contains(options, a) {
				return syntaxeFausse(nom, "unknown option "+a)
			}
		} else if n++; max >= 0 && n > max {
			return syntaxeFausse(nom, "unexpected argument "+a)
		}
	}
	return true
}

// syntaxeFausse: what is wrong in a command's arguments, then its usage (false, for argsValides).
func syntaxeFausse(nom, quoi string) bool {
	fmt.Fprintf(os.Stderr, "athanor %s: %s.\nUsage: athanor %s\n", nom, quoi, usageCommande(nom))
	return false
}

// argInconnu: an argument a command does not take, said with its usage (exit code 2).
func argInconnu(nom, a string) int {
	if len(a) > 1 && a[0] == '-' {
		syntaxeFausse(nom, "unknown option "+a)
	} else {
		syntaxeFausse(nom, "unexpected argument "+a)
	}
	return 2
}

// usageCommande: the usage its help starts with ("stop [--after-cycle] [PROJECT]"), else its name.
func usageCommande(nom string) string {
	if u, _, ok := strings.Cut(sousCommandes[nom].aide, ": "); ok && (u == nom || strings.HasPrefix(u, nom+" ")) {
		return u
	}
	return nom
}
