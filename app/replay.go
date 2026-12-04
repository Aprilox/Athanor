package main

// The code's replay (Suivi, Delivery): a project's git history drawn as a sky of files, live while the pilot works,
// replayed on demand up to the present or to each delivery. Read from what exists: git, the milestones' proofs
// (3.4.0), the quota waits of phases.tsv (3.4.1), the deliveries kept (3.3.7). Nothing asks Claude, the pilot
// writes nothing new.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// CommitReplay: one commit as the sky draws it. F: [path, lines added, lines deleted, "A"|"M"|"D"].
type CommitReplay struct {
	H string  `json:"h"`
	T int64   `json:"t"`
	M string  `json:"m"`
	F [][]any `json:"f"`
}

const (
	maxCommitsReplay  = 5000 // shortcut: the newest 5000 commits only; a bigger history starts there
	maxFichiersCommit = 400  // shortcut: a commit's first 400 files (an imported framework is not drawn whole)
)

type cacheReplayProjet struct {
	tete    string
	commits []CommitReplay
}

var cacheReplay sync.Map // project folder → cacheReplayProjet, read again when HEAD moves

// commitsReplay: the project's commits, the oldest first, and its HEAD ("" without a repository or a commit).
func commitsReplay(dossier string) (string, []CommitReplay) {
	tete := sortieGit(dossier, "rev-parse", "HEAD")
	if tete == "" {
		return "", nil
	}
	if v, ok := cacheReplay.Load(dossier); ok && v.(cacheReplayProjet).tete == tete {
		return tete, v.(cacheReplayProjet).commits
	}
	l := logReplay(dossier, tete)
	cacheReplay.Store(dossier, cacheReplayProjet{tete, l})
	return tete, l
}

// logReplay: the commits of a revision or a range, the oldest first. Given the HEAD read once, not "HEAD": a commit
// made meanwhile is not in the listing and comes with the next request, never twice.
func logReplay(dossier, plage string) []CommitReplay {
	return lireLogReplay(sortieGitBrute(dossier, "-c", "core.quotepath=false", "log", "--reverse", "--no-merges", "--no-renames",
		"-n", strconv.Itoa(maxCommitsReplay), "--raw", "--numstat", "--format=@@%h%x09%ct%x09%s", plage, "--"))
}

// lireLogReplay: git log --raw --numstat with "@@hash<TAB>time<TAB>subject" before each commit.
func lireLogReplay(log string) []CommitReplay {
	var l []CommitReplay
	var c *CommitReplay
	index := map[string]int{}
	for _, ligne := range strings.Split(strings.ReplaceAll(log, "\r", ""), "\n") {
		switch {
		case strings.HasPrefix(ligne, "@@"):
			ch := strings.SplitN(ligne[2:], "\t", 3)
			if len(ch) < 3 {
				c = nil
				continue
			}
			t, _ := strconv.ParseInt(ch[1], 10, 64)
			l = append(l, CommitReplay{H: ch[0], T: t, M: ch[2], F: [][]any{}})
			c, index = &l[len(l)-1], map[string]int{}
		case c == nil || strings.TrimSpace(ligne) == "":
		case strings.HasPrefix(ligne, ":"): // :100644 100644 abc def M<TAB>path
			meta, p, ok := strings.Cut(ligne, "\t")
			if f := strings.Fields(meta); ok && len(f) > 0 && f[len(f)-1] != "" {
				ajouterFichierReplay(c, index, p)[3] = f[len(f)-1][:1]
			}
		default: // added<TAB>deleted<TAB>path ("-" for a binary file)
			ch := strings.SplitN(ligne, "\t", 3)
			if len(ch) == 3 {
				a, _ := strconv.Atoi(ch[0])
				d, _ := strconv.Atoi(ch[1])
				e := ajouterFichierReplay(c, index, ch[2])
				e[1], e[2] = a, d
			}
		}
	}
	for i := range l {
		if len(l[i].F) > maxFichiersCommit {
			l[i].F = l[i].F[:maxFichiersCommit]
		}
	}
	return l
}

func ajouterFichierReplay(c *CommitReplay, index map[string]int, p string) []any {
	if i, ok := index[p]; ok {
		return c.F[i]
	}
	index[p] = len(c.F)
	c.F = append(c.F, []any{p, 0, 0, "M"})
	return c.F[len(c.F)-1]
}

// raisonReouverture: why the project was reopened, in a few words (the first line added to the request, else the
// first queued request taken).
func raisonReouverture(r *Reouverture) string {
	if r == nil {
		return ""
	}
	if len(r.Ajouts) > 0 {
		return r.Ajouts[0]
	}
	if len(r.Demandes) > 0 {
		return r.Demandes[0]
	}
	return ""
}

// apiReplay: GET /api/projets/{nom}/replay?depuis=<HEAD already seen>. Without depuis, or when that HEAD is no longer
// in the history (rewritten), every commit ("suite": false); with it, the commits HEAD has that it had not ("suite":
// true), so the live view asks often for little. Not "the commits after it in the listing": a parallel worker's
// branch or another computer's work, merged, brings commits dated before it. The milestones, quota waits and
// deliveries come each time, the sky places them.
func (s *Serveur) apiReplay(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetNomme(r.PathValue("nom"))
	if !ok {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	var tete string
	var commits []CommitReplay
	suite := false
	d := r.URL.Query().Get("depuis")
	if reShaGH.MatchString(d) { // a full hash only: it goes into git's arguments
		tete = sortieGit(p.Dossier, "rev-parse", "HEAD")
	}
	switch {
	case tete != "" && d == tete:
		commits, suite = []CommitReplay{}, true
	case tete != "" && gitP(p.Dossier, nil, "merge-base", "--is-ancestor", d, tete).Run() == nil:
		commits, suite = logReplay(p.Dossier, d+".."+tete), true
	default:
		tete, commits = commitsReplay(p.Dossier)
	}
	// a milestone's rank in the plan: its proofs exist only since 3.4.0, the count goes on from the plan
	rang, total := map[string]int{}, 0
	for _, j := range p.LirePlan() {
		if !j.Etape && j.ID != "" {
			total++
			rang[j.ID] = total
		}
	}
	jalons := []map[string]any{}
	for _, x := range lirePreuves(dossierPreuves(p.Dossier)) {
		if x.Commit != "" {
			jalons = append(jalons, map[string]any{"commit": x.Commit, "n": x.ID, "t": x.Titre, "rang": rang[x.ID]})
		}
	}
	livraisons := []map[string]any{}
	for _, x := range lireLivraisons(p.Dossier) {
		livraisons = append(livraisons, map[string]any{"n": x.N, "commit": x.Commit, "le": x.Le, "raison": raisonReouverture(x.Raison)})
	}
	var rouverte Reouverture
	lireJSONFichier(fichierReouverture(p.Dossier), &rouverte)
	s.ecrireJSON(w, map[string]any{
		"projet": p.Nom, "tete": tete, "suite": suite, "commits": commits,
		"jalons": jalons, "total": total, "attentes": attentesQuota(p), "livraisons": livraisons,
		"reouverture": raisonReouverture(&rouverte), "rouvert": rouverte.Le != "",
		"livre": reStatusDonePilote.MatchString(lireTexteLivraison(filepath.Join(p.Atelier(), "FINAL_REPORT.md"))),
	})
}

// ActiviteCiel: one thing Claude does in the pilot's current cycle, as the live sky shows it between two commits.
// K: "lit" (Read), "ecrit" (Edit, Write), "cmd" (a command), "agent" (a sub-agent starts), "fin" (it has answered).
// Q: who does it: "" the lead, "M4" a parallel worker, "M4>ab12cd34" one of their sub-agents; S: the sub-agent that
// starts or ends; N: a sub-agent's kind ("critic"). P: the file, relative to the project. ID: the log and the
// line's place in it, so that the sky shows each once.
type ActiviteCiel struct {
	ID string `json:"id"`
	K  string `json:"k"`
	P  string `json:"p,omitempty"`
	Q  string `json:"q,omitempty"`
	S  string `json:"s,omitempty"`
	N  string `json:"n,omitempty"`
}

// PCCiel: another computer of the team building a milestone now, and the files the plan gives it.
type PCCiel struct {
	Nom      string   `json:"nom"`
	Jalon    string   `json:"jalon"`
	Fichiers []string `json:"fichiers"`
}

const finJournalActivite = 256 << 10 // shortcut: the last 256 KB of each log; a huge tool result last hides the call before it

// apiActiviteCiel: GET /api/projets/{nom}/activite: what Claude is doing in the pilot's cycle (the lead, its parallel
// workers and their sub-agents), read from the end of their logs, nothing while the pilot does not run; and the
// other computers of the team at work, from what they published last (their logs stay on them).
func (s *Serveur) apiActiviteCiel(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetNomme(r.PathValue("nom"))
	if !ok {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	a, actif := []ActiviteCiel{}, p.PiloteActif()
	if actif {
		for _, j := range p.JournauxCycle() {
			a = append(a, activiteJournal(j)...)
		}
	}
	pcs := []PCCiel{}
	pcsMu.Lock()
	c := pcsCache[p.Nom]
	pcsMu.Unlock()
	if c != nil && c.vue.Actif {
		plan := p.LirePlan()
		for _, x := range c.vue.PCs {
			if x.EnLigne && x.Pilote && x.Jalon != "" {
				pcs = append(pcs, PCCiel{Nom: x.Nom, Jalon: x.Jalon, Fichiers: fichiersJalonCiel(plan, x.Jalon)})
			}
		}
	}
	s.ecrireJSON(w, map[string]any{"actif": actif, "a": a, "pcs": pcs})
}

// fichiersJalonCiel: the files a milestone's "Files:" names ("src/a.ts (new)" → "src/a.ts").
func fichiersJalonCiel(plan []Jalon, jalon string) []string {
	f := []string{}
	for _, j := range plan {
		if j.ID != identJalon(jalon) {
			continue
		}
		for _, x := range strings.Split(j.Fichiers, ",") {
			if m := strings.Fields(x); len(m) > 0 {
				if c := path.Clean(strings.Trim(m[0], "`*")); c != "." && !strings.HasPrefix(c, "../") && !path.IsAbs(c) {
					f = append(f, c)
				}
			}
		}
	}
	return f
}

// activiteJournal: the actions at the end of a cycle log, oldest first, their files relative to the folder Claude
// works in (its init line: the project, a worker's worktree, a WSL path alike).
func activiteJournal(chemin string) []ActiviteCiel {
	f, err := os.Open(chemin)
	if err != nil {
		return nil
	}
	defer f.Close()
	cwd := ""
	br := bufio.NewReaderSize(io.LimitReader(f, 4<<20), 64<<10)
	for i := 0; i < 20 && cwd == ""; i++ { // hooks' lines can come before it
		l, err := br.ReadBytes('\n')
		var e struct{ Subtype, Cwd string }
		if json.Unmarshal(l, &e) == nil && e.Subtype == "init" {
			cwd = e.Cwd
		}
		if err != nil {
			break
		}
	}
	st, err := f.Stat()
	if cwd == "" || err != nil {
		return nil
	}
	off := max(0, st.Size()-finJournalActivite)
	b := make([]byte, st.Size()-off)
	n, _ := f.ReadAt(b, off)
	b = b[:n]
	if off > 0 { // the first line is cut in half
		k := bytes.IndexByte(b, '\n')
		if k < 0 {
			return nil
		}
		off += int64(k + 1)
		b = b[k+1:]
	}
	qui, agents := OuvrierDe(chemin), map[string]string{} // agents: the sub-agents started, their kind
	var out []ActiviteCiel
	for {
		k := bytes.IndexByte(b, '\n')
		if k < 0 { // the line being written
			return out
		}
		if l := b[:k]; bytes.Contains(l, []byte(`"tool_use"`)) || len(agents) > 0 && bytes.Contains(l, []byte(`"tool_result"`)) {
			for i, a := range actionsLigne(l, cwd, qui, agents) {
				a.ID = filepath.Base(chemin) + ":" + strconv.FormatInt(off+int64(i), 10)
				out = append(out, a)
			}
		}
		off += int64(k + 1)
		b = b[k+1:]
	}
}

// actionsLigne: the tool calls of one line of Claude's stream that the sky shows, and the sub-agents that answered.
func actionsLigne(ligne []byte, cwd, qui string, agents map[string]string) []ActiviteCiel {
	var e struct {
		Type    string
		Parent  string `json:"parent_tool_use_id"`
		Message struct {
			Content []struct {
				Type, Name, ID string
				Resultat       string `json:"tool_use_id"`
				Input          struct {
					FilePath     string `json:"file_path"`
					NotebookPath string `json:"notebook_path"`
					Type         string `json:"subagent_type"`
				}
			}
		}
	}
	if json.Unmarshal(ligne, &e) != nil {
		return nil
	}
	sous := func(id string) string { return qui + ">" + id[max(0, len(id)-8):] }
	q, nq := qui, ""
	if e.Parent != "" {
		q, nq = sous(e.Parent), agents[e.Parent]
	}
	var out []ActiviteCiel
	for _, c := range e.Message.Content {
		a := ActiviteCiel{Q: q, N: nq}
		switch {
		case c.Type == "tool_result" && e.Type == "user":
			if _, ok := agents[c.Resultat]; !ok {
				continue
			}
			a.K, a.S, a.N = "fin", sous(c.Resultat), ""
		case c.Type != "tool_use" || e.Type != "assistant":
			continue
		case c.Name == "Read":
			a.K, a.P = "lit", c.Input.FilePath
		case c.Name == "Edit", c.Name == "Write", c.Name == "MultiEdit":
			a.K, a.P = "ecrit", c.Input.FilePath
		case c.Name == "NotebookEdit":
			a.K, a.P = "ecrit", c.Input.NotebookPath
		case c.Name == "Bash", c.Name == "PowerShell":
			a.K = "cmd"
		case c.Name == "Agent", c.Name == "Task":
			if c.ID == "" {
				continue
			}
			agents[c.ID] = coupeValide(c.Input.Type, 40)
			a.K, a.S, a.N = "agent", sous(c.ID), agents[c.ID]
		default:
			continue
		}
		if a.K == "lit" || a.K == "ecrit" {
			if a.P = cheminCiel(cwd, a.P); a.P == "" {
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

// cheminCiel: a file Claude names, relative to the folder it works in, with "/" ("" outside it, in .git or in the
// workshop .athanor, which the sky does not draw).
func cheminCiel(cwd, p string) string {
	norm := func(s string) string { return strings.TrimRight(strings.ReplaceAll(s, `\`, "/"), "/") }
	c, f := norm(cwd), norm(p)
	disque := func(s string) bool { return len(s) > 1 && s[1] == ':' }
	if f == "" || c == "" { // no folder known (or "/": not a project)
		return ""
	}
	if !strings.HasPrefix(f, "/") && !disque(f) {
		f = c + "/" + f
	}
	if len(f) <= len(c)+1 || f[len(c)] != '/' || f[:len(c)] != c && !(disque(c) && strings.EqualFold(f[:len(c)], c)) {
		return ""
	}
	rel := path.Clean(f[len(c)+1:])
	for _, x := range []string{"..", ".git", ".athanor"} {
		if rel == x || strings.HasPrefix(rel, x+"/") {
			return ""
		}
	}
	if rel == "." {
		return ""
	}
	return rel
}
