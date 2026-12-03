package main

// The code's replay (Suivi, Delivery): a project's git history drawn as a sky of files, live while the pilot works,
// replayed on demand up to the present or to each delivery. Read from what exists: git, the milestones' proofs
// (3.4.0), the quota waits of phases.tsv (3.4.1), the deliveries kept (3.3.7). Nothing asks Claude, the pilot
// writes nothing new.

import (
	"net/http"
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
