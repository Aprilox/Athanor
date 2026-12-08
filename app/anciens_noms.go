package main

// Before 3.6.0 the commands, their sub-commands and their options had French names. They are all English now,
// and the French ones stay understood, listed nowhere: a pilot an older version started, a project's hooks, a
// Windows task, a service or a script one wrote still call them so. traduireAnciens puts them in English once,
// as the executable starts; past that point only the English names exist.

import "strings"

// anciensNoms: the commands.
var anciensNoms = map[string]string{
	"admin-tache": "admin-task", "affichage": "display", "aide": "help", "ameliorer": "improve",
	"arret-urgence": "emergency-stop", "arreter": "stop", "autoriser-admin": "allow-admin", "autotest": "self-test",
	"configurer": "configure", "connexion-mcp": "mcp-login", "construire": "build",
	"construire-deploiement": "build-deployment", "cout": "cost", "demarrer": "start", "depense": "spend",
	"detecter": "detect", "ecran": "screen", "equipe": "team", "etat-taches": "task-status", "eveil": "keep-awake",
	"installer": "install", "installer-natif": "install-native", "installer-windows": "install-wsl",
	"isole": "isolate", "jeton-claude": "claude-token", "mcp-ouvrir": "mcp-open",
	"mcp-windows-garde": "mcp-windows-watchdog", "mise-a-jour": "update", "passerelle": "gateway", "pilote": "pilot",
	"pont": "bridge", "raccourci": "shortcut", "reglages": "settings", "reglages-ouvrier": "worker-settings",
	"relais": "handoff", "relais-unreal": "unreal-relay", "reparation": "repair", "reparer": "rebuild",
	"reprise": "resume", "reseau-unreal": "unreal-network", "retour": "desktop-guard", "sante": "health",
	"session-serveurs": "servers-session", "suivre": "follow", "tester-cage": "test-sandbox",
	"tester-coffre": "test-vault", "tester-mcp": "test-mcp",
	// the spellings of the gateways and pilots of the oldest kits
	"--isole": "isolate", "--eveil": "keep-awake", "--retour": "desktop-guard",
}

// anciensSousNoms: per command (its English name), the French names of its sub-commands (its first argument).
var anciensSousNoms = map[string]map[string]string{
	"cost": {"apprendre": "learn", "estimer": "estimate"},
	"extensions": {"preparer": "prepare", "tester": "test", "corriger": "fix", "annuler-correction": "undo-fix",
		"corrections": "fixes", "appliquer-corrections": "apply-fixes", "tester-skill": "test-skill",
		"corriger-skill": "fix-skill", "appliquer-skill": "apply-skill", "annuler-skill": "undo-skill",
		"mode-blender": "blender-mode", "connexion": "connection"},
	"gateway": {"rojo-construire": "rojo-build", "ouvrir-windows": "windows-open"},
	"github": {"etat": "status", "pousser": "push", "publie": "published", "tester": "test", "enregistrer": "save",
		"branche": "branch", "partage": "share", "delier": "unlink", "suivre": "move", "identite": "identity",
		"regler-identite": "set-identity", "identite-pilote": "pilot-identity", "lier": "link",
		"lier-compte": "link-account", "recuperer": "pull", "connecter": "connect", "deconnecter": "disconnect",
		"garder-acces": "keep-access", "oublier-acces": "forget-access", "signer": "sign",
		"ne-plus-signer": "stop-signing", "connexion": "connection", "pcs-activer": "pcs-enable",
		"cle-deploiement": "deploy-key", "scanner": "scan", "atelier": "workshop", "crochet": "hook"},
	"handoff":    {"contexte": "context", "sur": "idle", "resume": "summary"},
	"hook":       {"fichiers": "files"},
	"images":     {"gel": "frozen", "passee": "passed", "consigne": "instructions"},
	"mcp-client": {"appairer": "pair"},
	"module":     {"appairer": "pair"},
	"plan":       {"lister": "list", "chevauchement": "overlap", "cocher": "tick"},
	"quota":      {"verifier": "check", "sonde": "probe"},
	"screen":     {"lancer": "run"},
	"solutions":  {"ranger": "tidy", "fusionner": "merge"},
	"spend":      {"arret": "stop"},
	"team":       {"importer": "import", "fiche": "sheet"},
}

// anciensMots: a French word at a fixed place of a command's arguments (0: the command itself).
var anciensMots = []struct {
	commande, sous string
	place          int
	mots           map[string]string
}{
	{"github", "link", 3, map[string]string{"creer": "create", "existant": "existing"}}, // github link PROJECT create|existing …
	{"github", "workshop", 4, map[string]string{"ecrire": "write", "effacer": "erase"}}, // github workshop PROJECT NAME write|erase
	{"github", "deploy-key", 3, map[string]string{"ajouter": "add"}},                    // github deploy-key PROJECT add KEY
	{"extensions", "blender-mode", 4, map[string]string{"apercu": "preview", "arriere-plan": "background"}},
	{"spend", "", 2, map[string]string{"arret": "stop"}}, // spend KIT stop …
}

// anciennesOptions: the options, of whichever command, before "--" (what follows belongs to another program).
var anciennesOptions = map[string]string{
	"--annuler": "--undo", "--appliquer": "--apply", "--apres-cycle": "--after-cycle", "--arret": "--stop",
	"--capacites": "--capabilities", "--detache": "--detach", "--dossier": "--dir", "--dossier-mcp": "--mcp-dir",
	"--eleve": "--elevated", "--essai": "--try", "--fin-tout": "--stop-all", "--forcer": "--force", "--ici": "--here",
	"--integrer": "--merge", "--journal": "--log", "--lien": "--link", "--mots": "--keywords",
	"--nom": "--name", "--oui": "--yes", "--ouvrier": "--worker", "--pilote": "--pilot", "--port-relais": "--relay-port",
	"--port-unreal": "--unreal-port", "--principal": "--main", "--publier": "--publish", "--recompiler": "--compile",
	"--reparer": "--repair", "--retirer": "--remove", "--sans-barriere": "--no-barrier", "--sans-secrets": "--no-secrets",
	"--sorte": "--kind", "--surveiller": "--watch", "--utilisateur": "--user", "--verifier": "--check",
}

// anciennesOptionsValeur: the options written --NAME=VALUE.
var anciennesOptionsValeur = map[string]string{"--lecture=": "--read=", "--malgre=": "--anyway=", "--nom=": "--name=", "--remplacer=": "--replace="}

// traduireAnciens: args (the command first) with their French names put in English; args itself is left as it
// is. The arguments of wsl are another athanor's, which puts them in English itself; a gateway's are a program's.
func traduireAnciens(args []string) []string {
	if len(args) == 0 {
		return args
	}
	a := append([]string{}, args...)
	if n, ok := anciensNoms[a[0]]; ok {
		a[0] = n
	}
	if a[0] == "wsl" {
		return a
	}
	if len(a) > 1 {
		if n, ok := anciensSousNoms[a[0]][a[1]]; ok {
			a[1] = n
		}
	}
	if a[0] == "gateway" {
		return a
	}
	for _, m := range anciensMots {
		if len(a) > m.place && a[0] == m.commande && (m.sous == "" || a[1] == m.sous) {
			if n, ok := m.mots[a[m.place]]; ok {
				a[m.place] = n
			}
		}
	}
	for i := 1; i < len(a) && a[i] != "--"; i++ {
		if n, ok := anciennesOptions[a[i]]; ok {
			a[i] = n
			continue
		}
		for ancien, n := range anciennesOptionsValeur {
			if strings.HasPrefix(a[i], ancien) {
				a[i] = n + strings.TrimPrefix(a[i], ancien)
			}
		}
	}
	return a
}
