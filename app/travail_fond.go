package main

// Claude never waits for a test. Measured on five real projects (their last 120 cycles): 41 to 75 % of the time of
// four of them went to commands of a minute or more, almost all of them real tests, with Claude doing nothing
// meanwhile. In the lead's cycles such a command now runs in the background: its end is announced to Claude, which
// goes on with something else until then. The Bash hook holds the rules that matter: a limit on each of them, the
// long full check never in the foreground, no loop that waits.

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const longueCommande = time.Minute // from this length on, a command is not waited for

var (
	reLimite = regexp.MustCompile(`(?:^|[\s;&|('"])timeout\s+(?:-\S+\s+(?:\d+[smh]?\s+)?)*\d`)
	// a loop that sleeps until a program ends or writes something in its log
	reBoucle      = regexp.MustCompile(`(?s)\b(?:until|while|for)\b.*\bdo\b.*\bsleep\s`)
	reSuivi       = regexp.MustCompile(`\btail\s[^|;&\n]*(?:\s-\w*[fF]\b|--follow)`) // a log followed: over when the program is
	reFinAttendue = regexp.MustCompile(`kill -0|\bpgrep\b|\btasklist\b|CHECK:|grep[^|;&]*\.(?:log|txt|out)\b`)
)

// fondOuvert: this session may run commands in the background (the hook runs with Claude's variables).
func fondOuvert() bool { return os.Getenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS") == "0" }

// gardeFond: the refusals of a command launched in the background, or of one that should be.
func gardeFond(commande string, e map[string]any) string {
	fond, _ := dict(e["tool_input"])["run_in_background"].(bool)
	sousAgent, _ := e["agent_id"].(string)
	commande = sansHeredoc(commande)
	switch {
	case fond && sousAgent != "":
		return "Refused by the pilot: a sub-agent runs its commands in the foreground (its report would leave before the result)."
	case fond && gardeFinCycle(e, "") != "":
		return gardeFinCycle(e, "") // fond_arret.go
	case fond && !reLimite.MatchString(commande):
		return "Refused by the pilot: a command in the background needs a limit, or it could keep the session open for " +
			"good. Launch it again with timeout N before the program (twice its usual length) and its output in a file."
	case !fond && sousAgent == "" && fondOuvert() && (reSuivi.MatchString(commande) || reBoucle.MatchString(commande) && reFinAttendue.MatchString(commande)):
		return "Refused by the pilot: never wait for a program to end or to write in its log. Launch the program itself " +
			"with run_in_background: true, its end is announced to you; to be told of something it writes on the way, run " +
			"this same command with run_in_background: true. Meanwhile, do something else that is useful (\"Never wait for a test\")."
	}
	return ""
}

// consigneFond: the rules of a cycle where the long commands run in the background; lentes, outils: the last
// cycle's commands and MCP tools (outilsLents).
func consigneFond(lentes, outils []commandeLente) string {
	var connues []string
	for _, l := range lentes {
		if moyenne := l.total / time.Duration(max(l.n, 1)); moyenne >= longueCommande {
			connues = append(connues, fmt.Sprintf("`%s` (about %s)", strings.ReplaceAll(l.cmd, "`", "'"), dureeCourte(moyenne)))
		}
	}
	var b strings.Builder
	b.WriteString("\n\n## Never wait for a test\n\nIn this cycle a long command does not hold you up. These rules replace, for the commands, \"never launch in the background\", the 15-minute limit of a command and the detached runs (`nohup`).\n\n")
	b.WriteString("- **Whatever takes a minute or more (a check, a test run, a build, an engine, a game) is launched with `run_in_background: true`**, with a limit that lets it end (`timeout N`, twice its usual length, beyond 15 minutes if it needs it) and its output in a file. You are told when it ends: read the end of that file then. No `sleep`, no loop that watches it.")
	if len(connues) > 0 {
		b.WriteString(" Known here: " + strings.Join(connues, ", ") + ".")
	}
	b.WriteString("\n- **While it runs, do the next useful thing for the project**, in this order: the parts of this milestone the test does not cover; its tests still to write, its documents, its log entry; a careful reread of your own changes (a mistake found now saves a whole run)")
	b.WriteString("; an open line of `.athanor/BUGS.md`. Never build the next milestone yourself: what you read for it fills the context this one needs (a sub-agent has its own: **Never wait with nothing to do**, when your instructions hold it).\n")
	b.WriteString("- **Never change what the running test still reads:** its result would mean nothing. A build reads the sources at its start: once its output says that it is over, they are free again; a script, a page or a module loaded along the way is not. In doubt, write the new version under `.athanor/next/` and put it in place once the test has ended.\n")
	b.WriteString("- **What is committed is what was checked:** stage the milestone (`git add`) before the check that closes it; once its `CHECK: PASSED` is there, commit what is staged and nothing you wrote meanwhile. After a failure, stage the fix and run again what failed.\n")
	b.WriteString("- **One heavy run at a time:** two of them fight over the processor, a port, the screen or the game, and fail for no reason. Light ones that share nothing run together.\n")
	b.WriteString("- **A tool of an MCP server cannot run in the background:** a long call holds you up until its answer. When the tool can start the work and answer at once, its result kept for later, do that, go on with something useful, and read the result in another call.")
	var bloquants []string
	for _, o := range outils {
		bloquants = append(bloquants, fmt.Sprintf("`%s` (%d times, about %s each)", o.cmd, o.n, dureeCourte(o.total/time.Duration(max(o.n, 1)))))
	}
	if len(bloquants) > 0 {
		b.WriteString(" Those that held the last cycle up: " + strings.Join(bloquants, ", ") + ".")
	}
	b.WriteString("\n")
	b.WriteString("- **A command that only holds something is not work** (it keeps the screen or the computer on, it follows a log): whether the computer and its screen stay on is the pilot's business. Launch none for that; stop any other you started before you end your last turn, or the next cycle waits for it.\n")
	if libre, total := memoireDispo(); total > 0 { // garde_memoire.go
		const go1 = 1 << 30
		fmt.Fprintf(&b, "- **Memory: this computer has %d GB, %d GB free now, shared with the user and the other projects.** Always leave about a fifth of it free (%d GB). Before starting several copies of a heavy program at once (game clients, containers, browsers, editors), look at what is free and start only as many as fit; run the others after.\n", (total+go1/2)/go1, libre/go1, max(1, (total/5+go1/2)/go1))
	}
	b.WriteString("- Nothing useful left: end your turn, the end of the command wakes you up. Never fill the time with work the request and the plan do not ask for.\n")
	return b.String()
}

// agentLance: how the immediate answer to a sub-agent launched in the background starts; its report comes later.
const agentLance = "Async agent launched successfully"

// fondDeLigne: a line of a cycle's log that tells what runs in the background now (ok), and whether something does.
func fondDeLigne(l string) (actif, ok bool) {
	var o struct {
		Subtype string
		Tasks   []json.RawMessage
	}
	if !strings.Contains(l, `"background_tasks_changed"`) || json.Unmarshal([]byte(l), &o) != nil || o.Subtype != "background_tasks_changed" {
		return false, false
	}
	return len(o.Tasks) > 0, true
}

// finEnAttente: the live display's "End of cycle" line, shown once nothing followed it: a session with work in the
// background writes one at the end of each of its turns, sometimes several at once when all is over.
type finEnAttente struct{ ligne string }

func (f *finEnAttente) ecrire(w io.Writer, lignes []string) {
	for _, l := range lignes {
		if f.ligne = ""; strings.HasPrefix(l, finDirect) {
			f.ligne = l
			continue
		}
		fmt.Fprintln(w, l)
	}
}

func (f *finEnAttente) finir(w io.Writer) {
	if f.ligne != "" {
		fmt.Fprintln(w, f.ligne)
		f.ligne = ""
	}
}

// rapportDeFond: the report of a task that ran in the background, as the answer to the call that launched it.
func rapportDeFond(l string) (Evenement, bool) {
	var o struct {
		Subtype, Summary, Status string
		Outil                    string `json:"tool_use_id"`
	}
	if !strings.Contains(l, `"task_notification"`) || json.Unmarshal([]byte(l), &o) != nil || o.Subtype != "task_notification" {
		return Evenement{}, false
	}
	genre := "resultat"
	if o.Status != "completed" {
		genre = "erreur"
	}
	return Evenement{Genre: genre, Titre: court(o.Summary, 150), Detail: couper(o.Summary, maxTexteJournal), Brut: couper(l, maxTexteJournal), OutilID: o.Outil}, true
}

// finsCycle: a session with work in the background writes a "result" line each time its turn ends. The last one has
// the whole cost, but only its own turns, tokens and length (seen with Claude Code 2.1.358): they are added up here.
type finsCycle struct {
	n          int
	tours      int64
	usage      map[string]int64
	debut, vu  string // the first and the last time of the log
	apresLaFin bool   // Claude worked again after the last one: the session was closed before its next "result"
}

// ligne: any line of the log, already decoded; a "result" of a session that has several gets the totals.
func (f *finsCycle) ligne(o map[string]any) {
	if q, _ := o["timestamp"].(string); q != "" {
		if f.vu = q; f.debut == "" {
			f.debut = q
		}
	}
	f.apresLaFin = o["type"] == "assistant" || f.apresLaFin && o["type"] != "result"
	if o["type"] != "result" {
		return
	}
	if f.n++; f.usage == nil {
		f.usage = map[string]int64{}
	}
	n, _ := nombreJSON(o["num_turns"])
	f.tours += int64(n)
	u := dict(o["usage"])
	for _, k := range []string{"input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens", "output_tokens"} {
		v, _ := nombreJSON(u[k])
		f.usage[k] += int64(v)
	}
	if f.n == 1 {
		return // the only one, as ever: left as it is
	}
	nombre := func(v int64) json.Number { return json.Number(strconv.FormatInt(v, 10)) }
	o["num_turns"] = nombre(f.tours)
	if u != nil {
		for k, v := range f.usage {
			u[k] = nombre(v)
		}
	}
	a, err1 := time.Parse(time.RFC3339Nano, f.debut)
	b, err2 := time.Parse(time.RFC3339Nano, f.vu)
	if err1 == nil && err2 == nil {
		o["duration_ms"] = nombre(b.Sub(a).Milliseconds())
	}
}

// cumulee: the same for the Log, which reads line by line: only the lines that count are decoded.
func (f *finsCycle) cumulee(l string) string {
	if i := strings.LastIndex(l, `"timestamp":"`); i >= 0 && !strings.Contains(l, `"type":"result"`) {
		q, _, _ := strings.Cut(l[i+len(`"timestamp":"`):], `"`)
		f.ligne(map[string]any{"timestamp": q})
		return l
	}
	var o map[string]any
	d := json.NewDecoder(strings.NewReader(l))
	d.UseNumber()
	if !strings.Contains(l, `"type":"result"`) || d.Decode(&o) != nil || o["type"] != "result" {
		return l
	}
	if f.ligne(o); f.n > 1 {
		if b, err := json.Marshal(o); err == nil {
			return string(b)
		}
	}
	return l
}

// commandeEnFond: a command of the lead is still running in the background: the session is silent because it has
// nothing else to do, not because it froze. (A sub-agent writes in the log as it works: its silence is one.)
func commandeEnFond(journal string) bool {
	return slices.ContainsFunc(tachesEnFond(journal), func(t tacheFond) bool { return t.genre == "local_bash" })
}

// silencieux: nothing runs in the background, and the journal was not written since derniere, the watchdog's look at it:
// a long command that ended between the two left a journal old of its whole length, and the cycle was stopped for it.
func silencieux(journal string, derniere int64) bool {
	if commandeEnFond(journal) {
		return false
	}
	st, err := os.Stat(journal)
	return err != nil || st.ModTime().Unix() <= derniere
}
