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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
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
// starts or ends; N: a sub-agent's kind ("critic"); D: what Claude says a command or a sub-agent is for (its
// description, never the command itself). P: the file, relative to the project. F: the files a command
// names, in order (the sky goes to the first one it draws), E when it writes the first one. ID: the log and the
// line's place in it, so that the sky shows each once.
type ActiviteCiel struct {
	ID string   `json:"id"`
	K  string   `json:"k"`
	P  string   `json:"p,omitempty"`
	F  []string `json:"f,omitempty"`
	E  bool     `json:"e,omitempty"`
	Q  string   `json:"q,omitempty"`
	S  string   `json:"s,omitempty"`
	N  string   `json:"n,omitempty"`
	D  string   `json:"d,omitempty"`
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
	ia := "" // the lead's AI service: the page names Claude only when it is Claude
	if e, ok := p.LireEtat(); ok {
		ia = e.IA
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
	s.ecrireJSON(w, map[string]any{"actif": actif, "ia": ia, "a": a, "pcs": pcs})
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
	qui, agents, dossiers := OuvrierDe(chemin), map[string]string{}, map[string]string{} // agents: the sub-agents started, their kind
	var out []ActiviteCiel
	for {
		k := bytes.IndexByte(b, '\n')
		if k < 0 { // the line being written
			return out
		}
		if l := b[:k]; bytes.Contains(l, []byte(`"tool_use"`)) || len(agents) > 0 && (bytes.Contains(l, []byte(`"tool_result"`)) && !bytes.Contains(l, []byte(agentLance)) || bytes.Contains(l, []byte(`"task_notification"`))) {
			for i, a := range actionsLigne(l, cwd, qui, agents, dossiers) {
				a.ID = filepath.Base(chemin) + ":" + strconv.FormatInt(off+int64(i), 10)
				out = append(out, a)
			}
		}
		off += int64(k + 1)
		b = b[k+1:]
	}
}

// actionsLigne: the tool calls of one line of Claude's stream that the sky shows, and the sub-agents that answered.
// dossiers: the folder each one's shell is in.
func actionsLigne(ligne []byte, cwd, qui string, agents, dossiers map[string]string) []ActiviteCiel {
	var e struct {
		Type    string
		Subtype string
		Outil   string `json:"tool_use_id"`
		Parent  string `json:"parent_tool_use_id"`
		Message struct {
			Content []struct {
				Type, Name, ID string
				Resultat       string `json:"tool_use_id"`
				Input          struct {
					FilePath     string `json:"file_path"`
					NotebookPath string `json:"notebook_path"`
					Type         string `json:"subagent_type"`
					Command      string `json:"command"`
					Description  string `json:"description"`
					Path         string `json:"path"` // Grep's
				}
			}
		}
	}
	if json.Unmarshal(ligne, &e) != nil {
		return nil
	}
	sous := func(id string) string { return qui + ">" + id[max(0, len(id)-8):] }
	ciel := func(p string) string { // a file of a checkout in the workshop (a worker's, a branch's): the project's same one
		if r := cheminCiel(cwd, p); r != "" {
			return r
		}
		if b := strings.SplitN(relatifA(cwd, p), "/", 4); len(b) == 4 && b[0] == ".athanor" {
			if _, err := os.Stat(filepath.Join(cwd, b[0], b[1], b[2], ".git")); err == nil {
				return cheminCiel(cwd, b[3])
			}
		}
		return ""
	}
	if e.Subtype == "task_notification" { // a sub-agent in the background has answered
		if _, ok := agents[e.Outil]; !ok {
			return nil
		}
		return []ActiviteCiel{{Q: qui, K: "fin", S: sous(e.Outil)}}
	}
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
		case c.Name == "Grep":
			a.K, a.P = "lit", c.Input.Path
		case c.Name == "Bash", c.Name == "PowerShell": // most of what Claude does: the files it names show where
			a.K, a.D = "cmd", coupeValide(c.Input.Description, 120)
			ici := dossiers[q] // its shell keeps the folder of its last cd
			if ici == "" {
				ici = cwd
			}
			ecrit, lus, ici := fichiersCommande(c.Input.Command, cwd, ici)
			dossiers[q] = ici
			if r := ciel(ecrit); r != "" {
				a.F, a.E = []string{r}, true
			}
			for _, l := range lus {
				if r := ciel(l); r != "" && !slices.Contains(a.F, r) && len(a.F) < 4 {
					a.F = append(a.F, r)
				}
			}
		case c.Name == "Agent", c.Name == "Task":
			if c.ID == "" {
				continue
			}
			agents[c.ID] = coupeValide(c.Input.Type, 40)
			a.K, a.S, a.N, a.D = "agent", sous(c.ID), agents[c.ID], coupeValide(c.Input.Description, 120)
		default:
			continue
		}
		if a.K == "lit" || a.K == "ecrit" {
			if a.P = ciel(a.P); a.P == "" {
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

var (
	// a path with an extension, as a command names it: src/a.go, ./b.md, C:\p\c.ts, build.gradle.kts
	reFichierCmd = regexp.MustCompile(`[A-Za-z0-9_.~/\\:-]*[A-Za-z0-9_-]\.[A-Za-z][A-Za-z0-9]{0,7}\b`)
	// a redirection's target: > f, >> f (not 2>&1, &>, ->, =>)
	reRedirCmd    = regexp.MustCompile(`(?:^|[^0-9&>=<-])>{1,2}[ \t]*["']?([^\s"'|;&<>()]+)`)
	reTeeCmd      = regexp.MustCompile(`\btee[ \t]+(?:-a[ \t]+)?["']?([^\s"'|;&<>()]+)`)
	reEcritScript = regexp.MustCompile(`\.write\(|write_text\(|writeFileSync\(|open\([^)\n]*["'][wa]b?["']|Set-Content|Out-File`)
	reCiteCmd     = regexp.MustCompile(`["']([^"'\n]{1,300})["']`)
)

// fichiersCommande: the files a command names, in the folder ici its shell is in (racine: the project's, $PROJECT):
// the one it writes ("" when none: a redirection, tee, sed -i, a script of a heredoc that writes), then the others in
// order; and the folder its shell is in after it (its last cd, the project's when it leaves it, as Claude Code does).
// shortcut: words, not a shell: a cd counts for the whole command, a variable or a pattern that looks like a file is
// taken as written; the sky only goes to the files it draws, so a wrong one is passed over there.
func fichiersCommande(cmd, racine, ici string) (ecrit string, lus []string, apres string) {
	const marque = "__PROJET__" // $PROJECT, written with the characters of a path so that a name keeps it
	cmd = strings.NewReplacer(`"$PROJECT"`, marque, "${PROJECT}", marque, "$PROJECT", marque).Replace(cmd)
	tete, corps := cmd, "" // corps: a heredoc's text, where only quoted names count
	if i := strings.Index(cmd, "<<"); i >= 0 {
		if j := strings.IndexByte(cmd[i:], '\n'); j >= 0 {
			tete, corps = cmd[:i+j], cmd[i+j:]
		}
	}
	fichier := func(s string) string { // s, when it is a file's name and nothing more
		if s = strings.Trim(s, `"'`); reFichierCmd.FindString(s) == s && !strings.Contains(s, "//") {
			return s
		}
		return ""
	}
	for _, m := range append(reRedirCmd.FindAllStringSubmatch(tete, -1), reTeeCmd.FindAllStringSubmatch(tete, -1)...) {
		if f := fichier(m[1]); f != "" && ecrit == "" {
			ecrit = f
		}
	}
	for _, seg := range strings.FieldsFunc(tete, func(r rune) bool { return r == '|' || r == ';' || r == '&' || r == '\n' }) {
		mots := strings.Fields(seg)
		if ecrit != "" || len(mots) < 3 || mots[0] != "sed" && mots[0] != "perl" ||
			!slices.ContainsFunc(mots, func(m string) bool { return strings.HasPrefix(m, "-i") || m == "--in-place" || m == "-pi" }) {
			continue
		}
		for k := len(mots) - 1; k > 0 && ecrit == ""; k-- { // edited in place: its last file
			ecrit = fichier(mots[k])
		}
	}
	cites := reCiteCmd.FindAllStringSubmatch(corps, 40)
	if ecrit == "" && reEcritScript.MatchString(corps) {
		for _, m := range cites {
			if ecrit = fichier(m[1]); ecrit != "" {
				break
			}
		}
	}
	ajouter := func(f string) {
		if f != "" && f != ecrit && !strings.Contains(f, "//") && !slices.Contains(lus, f) && len(lus) < 8 {
			lus = append(lus, f)
		}
	}
	for _, m := range reFichierCmd.FindAllString(tete, 40) {
		ajouter(m)
	}
	for _, m := range cites {
		ajouter(fichier(m[1]))
	}
	apres = ici
	ou := func(f string) string { // f from the folder the shell is in
		if r, ok := strings.CutPrefix(f, marque); ok {
			return racine + r
		}
		return depuis(apres, f)
	}
	for _, seg := range strings.FieldsFunc(tete, func(r rune) bool { return r == ';' || r == '&' || r == '|' || r == '\n' }) {
		d, ok := strings.CutPrefix(strings.TrimSpace(seg), "cd ") // "(cd x …)" is a subshell: its cd is not kept
		if d = strings.TrimSpace(d); !ok {
			continue
		}
		if d != "" && (d[0] == '"' || d[0] == '\'') {
			if j := strings.IndexByte(d[1:], d[0]); j >= 0 {
				d = d[1 : j+1]
			}
		} else if j := strings.IndexAny(d, " \t"); j >= 0 {
			d = d[:j]
		}
		if apres = ou(d); d == "" || d == "-" || strings.ContainsAny(d, "$~") || relatifA(racine, apres) == "" {
			apres = racine // a folder only the shell knows, or out of the project: Claude Code brings its shell back
		}
	}
	if ecrit != "" {
		ecrit = ou(ecrit)
	}
	for i := range lus {
		lus[i] = ou(lus[i])
	}
	return ecrit, lus, apres
}

// depuis: the path f names from the folder ici.
func depuis(ici, f string) string {
	if strings.HasPrefix(f, "/") || strings.HasPrefix(f, `\`) || len(f) > 1 && f[1] == ':' || ici == "" {
		return f
	}
	return strings.TrimRight(ici, `/\`) + "/" + f
}

// cheminCiel: a file Claude names, relative to the folder it works in, with "/" ("" outside it, in .git or in the
// workshop .athanor, which the sky does not draw).
func cheminCiel(cwd, p string) string {
	rel := relatifA(cwd, p)
	for _, x := range []string{".git", ".athanor"} {
		if rel == x || strings.HasPrefix(rel, x+"/") {
			return ""
		}
	}
	if rel == "." {
		return ""
	}
	return rel
}

// relatifA: p from the folder cwd, with "/" ("." for cwd itself, "" outside it); Git Bash's /c/… is C:/….
func relatifA(cwd, p string) string {
	norm := func(s string) string { return strings.TrimRight(strings.ReplaceAll(s, `\`, "/"), "/") }
	c, f := norm(cwd), norm(p)
	disque := func(s string) bool { return len(s) > 1 && s[1] == ':' }
	if f == "" || c == "" { // no folder known (or "/": not a project)
		return ""
	}
	if disque(c) && len(f) > 2 && f[0] == '/' && f[2] == '/' && unicode.IsLetter(rune(f[1])) {
		f = strings.ToUpper(f[1:2]) + ":" + f[2:]
	}
	if !strings.HasPrefix(f, "/") && !disque(f) {
		f = c + "/" + f
	}
	if f += "/"; len(f) <= len(c) || f[len(c)] != '/' || f[:len(c)] != c && !(disque(c) && strings.EqualFold(f[:len(c)], c)) {
		return ""
	}
	if rel := path.Clean(f[len(c)+1:]); rel != ".." && !strings.HasPrefix(rel, "../") {
		return rel
	}
	return ""
}
