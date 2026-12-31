package main

// The next milestone begun ahead. Measured on three linked projects (120 cycles, 50 hours): the lead's turn was over
// and it waited for a test, or for the computer another project kept, 45 to 52 % of the time, its context too full to
// read for the next milestone. A sub-agent has a context of its own: during such a wait it writes the next milestone
// in a copy of the project (.athanor/work/ID, branch auto/ID, as a parallel worker's), where it disturbs neither the
// test under way nor the commit to come. The next cycle puts that work in the project, checks it and closes it.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	refsAvance      = "refs/athanor/ahead/" // ID: the state of the project the copy was made from
	maxFichierCopie = 1 << 20               // bytes: code is smaller, a bigger file is an image, a video, a 3D model
	fichierProposee = "ahead"               // in .athanor/.verif: the milestone the pilot offers in this cycle
)

var maxCopieAvance int64 = 2 << 30 // bytes: a project up to there is copied whole, a bigger one without its big files

var reIDAvance = regexp.MustCompile(`^[A-Za-z]+\d+(?:[.\-]?[A-Za-z0-9]+)?$`) // reIdentJalon, whole: also a folder and a branch

func dossierAvance(projet, id string) string { return filepath.Join(projet, ".athanor", "work", id) }

func notesAvance(projet, id string) string {
	return filepath.Join(projet, ".athanor", "next", id+".md")
}

func baseAvance(projet, id string) string {
	return sortieGit(projet, "rev-parse", "-q", "--verify", refsAvance+id+"^{commit}")
}

const (
	maxAvances  = 3               // milestones begun ahead at the same time
	attenteUtil = 5 * time.Minute // a wait shorter than that is not worth a sub-agent
	finAvance   = 5               // minutes left to a sub-agent that writes the next milestone, once the cycle's is committed
)

// longueAttente: this cycle will wait long enough for the next milestone to be begun meanwhile: a linked project may keep
// the computer, the full check is long, or a command of the last cycle was. Seen without it (a full check of 44 s): the
// sub-agent was launched with nothing to wait for, and the cycle then waited 7 to 12 min for it, once in two.
func (p *pilote) longueAttente(c cadenceCheck, lie bool) bool {
	return lie || c.du && c.duree >= attenteUtil || slices.ContainsFunc(p.lentesDernierCycle, func(l commandeLente) bool {
		return l.total/time.Duration(max(l.n, 1)) >= attenteUtil
	})
}

// seuleAvance: all that still runs is the sub-agent that writes the next milestone; its work is kept whenever it stops.
func (p *pilote) seuleAvance(l []tacheFond) bool {
	return len(avances(p.projet)) > 0 && !slices.ContainsFunc(l, func(t tacheFond) bool { return t.agent != "developer" })
}

// jalonAAvancer: the first milestone after the one under way that a sub-agent may begin: not begun (commence), and
// needing no other open one (its line says so, unless it is the very next). "": none, or one that needs all the others
// done (a stage line, the last one).
func jalonAAvancer(plan []byte, commence func(id string) bool) string {
	ouverts, attendus, n := reJalonOuvertPilote.FindAllSubmatch(plan, -1), map[string]bool{}, 0
	for i, m := range ouverts {
		id := idAvance(m[1])
		if i == len(ouverts)-1 || reEtapePlan.Match(m[1]) || id == "" || n >= maxAvances {
			return ""
		}
		if i == 0 {
			continue
		}
		besoins, dit := dependances(string(m[1]))
		switch {
		case commence(id):
			n++
		case len(attendus) == 0 || dit && !slices.ContainsFunc(besoins, func(d string) bool { return attendus[d] }):
			return id
		}
		attendus[identJalon(string(m[1]))] = true
	}
	return ""
}

// avancable: a milestone the lead may choose instead, when it is building the offered one itself (the first of the plan
// waits for the user): any open one between the first and the last, before the stage's end.
func avancable(plan []byte, id string) bool {
	ouverts := reJalonOuvertPilote.FindAllSubmatch(plan, -1)
	for i, m := range ouverts {
		if reEtapePlan.Match(m[1]) || i == len(ouverts)-1 {
			return false
		}
		if i > 0 && idAvance(m[1]) == id {
			return true
		}
	}
	return false
}

func idAvance(ligne []byte) string {
	if m := reIdentJalon.FindSubmatch(ligne); m != nil {
		return string(m[1])
	}
	return ""
}

// gitAvance: git with an identity of its own: these commits never reach the project's history.
func gitAvance(dossier string, env []string, args ...string) (string, error) {
	c := gitP(dossier, append([]string{"GIT_AUTHOR_NAME=Athanor", "GIT_AUTHOR_EMAIL=athanor@localhost",
		"GIT_COMMITTER_NAME=Athanor", "GIT_COMMITTER_EMAIL=athanor@localhost", "GIT_LFS_SKIP_SMUDGE=1"}, env...), args...)
	var e strings.Builder
	c.Stderr = &e
	out, err := c.Output()
	if err != nil {
		err = fmt.Errorf("git %s: %s", args[0], cmpOr(strings.TrimSpace(e.String()), err.Error()))
	}
	return strings.TrimSpace(string(out)), err
}

// instantane: a commit of the folder as it is now, new files included, on no branch and without touching the index.
// The files that changed and are bigger than max stay as they were: never gigabytes of new images stored in .git for a copy.
func instantane(dossier string, max int64) (string, error) {
	d, err := os.MkdirTemp("", "athanor-ahead-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(d)
	index := filepath.Join(d, "index")
	if b, err := os.ReadFile(cheminSortie(sortieGit(dossier, "rev-parse", "--git-path", "index"), dossier)); err == nil {
		_ = os.WriteFile(index, b, 0o600) // git reads again only what changed
	}
	env := []string{"GIT_INDEX_FILE=" + index}
	var changes strings.Builder
	for _, f := range strings.Split(sortieGitBrute(dossier, "ls-files", "-z", "-m", "-o", "--exclude-standard"), "\x00") {
		if st, err := os.Lstat(filepath.Join(dossier, f)); f != "" && (err != nil || st.Mode().IsRegular() && st.Size() <= max) {
			changes.WriteString(f + "\x00")
		}
	}
	if changes.Len() > 0 {
		liste := filepath.Join(d, "files")
		if err := os.WriteFile(liste, []byte(changes.String()), 0o600); err != nil {
			return "", err
		}
		if _, err := gitAvance(dossier, append(env, "GIT_LITERAL_PATHSPECS=1"), "add", "-A", "--pathspec-from-file="+liste, "--pathspec-file-nul"); err != nil {
			return "", err
		}
	}
	arbre, err := gitAvance(dossier, env, "write-tree")
	if err != nil {
		return "", err
	}
	if arbre == sortieGit(dossier, "rev-parse", "HEAD^{tree}") {
		return sortieGit(dossier, "rev-parse", "HEAD"), nil
	}
	return gitAvance(dossier, nil, "commit-tree", arbre, "-p", "HEAD", "-m", "Athanor: the work under way")
}

// grosFichiers: what a copy of this commit leaves out, each name ended by NUL: "" when the project is small enough.
func grosFichiers(projet, commit string) (gros string) {
	var n int64
	for _, l := range strings.Split(sortieGitBrute(projet, "ls-tree", "-r", "-l", "-z", commit), "\x00") {
		infos, nom, _ := strings.Cut(l, "\t")
		if f := strings.Fields(infos); len(f) == 4 {
			t, _ := strconv.ParseInt(f[3], 10, 64)
			if n += t; t > maxFichierCopie {
				gros += nom + "\x00"
			}
		}
	}
	if n <= maxCopieAvance {
		return ""
	}
	return gros
}

// copier: the commit's files in a folder of their own, on the milestone's branch; those left out are known to git as
// absent on purpose, not as deleted.
func copier(projet, id, commit, gros string) error {
	d := dossierAvance(projet, id)
	if _, err := gitAvance(projet, nil, "worktree", "add", "-q", "--no-checkout", "-b", "auto/"+id, d, commit); err != nil {
		return err
	}
	if _, err := gitAvance(d, nil, "read-tree", "HEAD"); err != nil {
		return err
	}
	if gros != "" {
		c := gitP(d, nil, "update-index", "-z", "--skip-worktree", "--stdin")
		c.Stdin = strings.NewReader(gros)
		if err := c.Run(); err != nil {
			return err
		}
	}
	_, err := gitAvance(d, nil, "checkout-index", "-q", "-u", "-a")
	return err
}

// commencerAvance: the copy, and what to tell the sub-agent about it.
func commencerAvance(projet, id string) (string, error) {
	plan, err := lireBorne(filepath.Join(projet, ".athanor", "PLAN.md"), 4<<20)
	if err != nil {
		return "", err
	}
	if !avancable(plan, id) {
		if s := jalonAAvancer(planLibre(filepath.Join(projet, ".athanor"), plan), func(id string) bool { return baseAvance(projet, id) != "" }); s != "" {
			return "", fmt.Errorf("%s cannot be begun ahead: take %s, or the open milestone after the one you are building", id, s)
		}
		return "", errors.New("no milestone of the plan can be begun ahead now: end your turn")
	}
	if baseAvance(projet, id) != "" {
		return "", fmt.Errorf("%s is begun already: end your turn", id)
	}
	if sortieGit(projet, "rev-parse", "-q", "--verify", "auto/"+id) != "" {
		return "", fmt.Errorf("the branch auto/%s holds a worker's work on it: end your turn", id)
	}
	base, err := instantane(projet, maxFichierCopie)
	if err != nil {
		return "", err
	}
	_ = os.Remove(notesAvance(projet, id))
	_ = os.MkdirAll(filepath.Dir(notesAvance(projet, id)), 0o755)
	if err := copier(projet, id, base, grosFichiers(projet, base)); err != nil {
		oublierAvance(projet, id)
		return "", err
	}
	if _, err := gitAvance(projet, nil, "update-ref", refsAvance+id, base); err != nil {
		oublierAvance(projet, id)
		return "", err
	}
	_ = os.Remove(filepath.Join(projet, ".athanor", ".verif", fichierProposee))
	d := filepath.ToSlash(dossierAvance(projet, id))
	return fmt.Sprintf(`The copy is ready. Launch `+"`developer`"+` now with run_in_background: true. Its brief: the milestone's line of the plan, the documents and files to read, what you know that it cannot guess, then these lines as they are:

Work only in %[1]s, a copy of the project: every path you read, search or write starts with it, and every command begins with cd "%[1]s". Never touch a file of the project itself: it is being tested right now.
Never run check.sh, a test, a build, a server, a container or anything that uses the screen or a port: they would disturb the tests under way. Install nothing: what is missing in the copy (dependencies, generated files, sometimes the big images) stays missing. Check your work by reading it again.
Write the whole milestone, its code and its tests, not notes about it. Do not commit.
Write as you go in %[2]s, 25 lines at most: what is done, what is left, what must be checked first.

Then end your turn. The next cycle puts this work in the project (athanor ahead take %[3]s) and checks it.`,
		d, filepath.ToSlash(notesAvance(projet, id)), id), nil
}

// garderAvance: what the sub-agent wrote is committed on its branch and the copy goes away; how many files (0: none,
// everything is removed).
func garderAvance(projet, id string) (int, error) {
	base := baseAvance(projet, id)
	if base == "" {
		return 0, fmt.Errorf("%s was not begun ahead", id)
	}
	if d := dossierAvance(projet, id); fichierRegulierPilote(filepath.Join(d, ".git")) {
		if _, err := gitAvance(d, nil, "add", "-A"); err != nil {
			return 0, err // the copy stays: nothing is lost
		}
		if gitP(d, nil, "diff", "--cached", "--quiet").Run() != nil {
			if _, err := gitAvance(d, nil, "commit", "-q", "--no-verify", "-m", "Athanor: "+id+" begun ahead"); err != nil {
				return 0, err
			}
		}
		retirerCopie(projet, id)
	}
	var fichiers int
	if s := sortieGit(projet, "diff", "--name-only", base, "auto/"+id); s != "" {
		fichiers = len(strings.Split(s, "\n"))
	}
	if fichiers == 0 {
		oublierAvance(projet, id)
	}
	return fichiers, nil
}

func retirerCopie(projet, id string) {
	if d := dossierAvance(projet, id); gitP(projet, nil, "worktree", "remove", "--force", d).Run() != nil {
		_ = os.RemoveAll(d)
	}
	_ = gitP(projet, nil, "worktree", "prune").Run()
}

func oublierAvance(projet, id string) {
	retirerCopie(projet, id)
	_ = gitP(projet, nil, "branch", "-D", "auto/"+id).Run()
	_ = gitP(projet, nil, "update-ref", "-d", refsAvance+id).Run()
}

// prendreAvance: the work put in the project, not committed, on top of what was done since the copy.
func prendreAvance(projet, id string) (string, error) {
	n, err := garderAvance(projet, id)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return id + " was begun ahead but nothing was written: build it as usual.", nil
	}
	base := baseAvance(projet, id)
	x, err := gitAvance(projet, nil, "commit-tree", "auto/"+id+"^{tree}", "-p", base, "-m", id)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if _, err := gitAvance(projet, nil, "cherry-pick", "--no-commit", x); err != nil {
		conflits := sortieGit(projet, "diff", "--name-only", "--diff-filter=U")
		if conflits == "" { // refused before it began: a file it changes has changes of its own
			return "", fmt.Errorf("nothing was put in the project, commit or set aside what is not committed first (%w)", err)
		}
		b.WriteString("Both this work and what was done since changed the same lines. Settle these files first (<<<<<<< marks):\n" + conflits + "\n\n")
	}
	fmt.Fprintf(&b, "%s is in the project, not committed (%d files). Nobody has run it yet: read it as a reviewer, complete it, then test and close it as any milestone.\n\n%s\n",
		id, n, sortieGit(projet, "diff", "--stat", base, "auto/"+id))
	if t, err := lireBorne(notesAvance(projet, id), 64<<10); err == nil {
		b.WriteString("\nThe notes of who wrote it:\n" + donnees(string(t)) + "\n")
	}
	oublierAvance(projet, id)
	_ = os.Remove(notesAvance(projet, id))
	return b.String(), nil
}

func lancerAvance(args []string) int {
	projet := projetAtelier()
	var sortie string
	err := errors.New("usage: athanor ahead MILESTONE | athanor ahead take|drop MILESTONE")
	switch {
	case len(args) == 1 && reIDAvance.MatchString(args[0]):
		sortie, err = commencerAvance(projet, args[0])
	case len(args) == 2 && args[0] == "take" && reIDAvance.MatchString(args[1]):
		sortie, err = prendreAvance(projet, args[1])
	case len(args) == 2 && args[0] == "drop" && reIDAvance.MatchString(args[1]):
		oublierAvance(projet, args[1])
		sortie, err = args[1]+": what was begun ahead is dropped.", nil
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(sortie)
	return 0
}

// avances: the milestones begun ahead.
func avances(projet string) []string {
	var ids []string
	for _, l := range strings.Fields(sortieGit(projet, "for-each-ref", "--format=%(refname)", refsAvance)) {
		if id := strings.TrimPrefix(l, refsAvance); reIDAvance.MatchString(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// garderAvances: at the end of a session, before the copies are cleaned.
func (p *pilote) garderAvances() {
	for _, id := range avances(p.projet) {
		if !dossierExistePilote(dossierAvance(p.projet, id)) {
			continue
		}
		if n, err := garderAvance(p.projet, id); err != nil {
			p.log(fmt.Sprintf("Milestone %s begun ahead: its work cannot be kept (%v).", id, err))
		} else if n > 0 {
			p.log(fmt.Sprintf("Milestone %s begun ahead while the tests ran: %d file(s), kept for the cycle that takes it.", id, n))
		}
	}
}

// avanceDuCycle: the instructions of this cycle: the milestone already begun ahead to take, the next one to hand out
// during a wait (offerte: this kind of cycle may).
func (p *pilote) avanceDuCycle(offerte bool) string {
	f := filepath.Join(p.etat, ".verif", fichierProposee)
	_ = os.Remove(f)
	plan, err := lireBorne(filepath.Join(p.etat, "PLAN.md"), 4<<20)
	if err != nil {
		return ""
	}
	ouverts := map[string]bool{} // the milestones set aside too: what was begun of them is kept
	for _, m := range reJalonOuvertPilote.FindAllSubmatch(plan, -1) {
		ouverts[idAvance(m[1])] = true
	}
	plan, courant := planLibre(p.etat, plan), ""
	if m := reJalonOuvertPilote.FindSubmatch(plan); m != nil {
		courant = idAvance(m[1])
	}
	var b strings.Builder
	for _, id := range avances(p.projet) {
		switch {
		case !ouverts[id]:
			oublierAvance(p.projet, id)
		case id == courant:
			fmt.Fprintf(&b, "\n\n## %[1]s was begun ahead\n\nA sub-agent wrote a first version of %[1]s while the tests of the milestone before ran. **Before anything else for %[1]s, run `athanor ahead take %[1]s`:** it puts that work in the project, not committed, with the notes of who wrote it. Nobody has run it, and it may have been stopped before its end (its notes say what is left): read it as a reviewer, complete it, test it and close it as any milestone. Never write again what it does well. If it is worth nothing, `git status` shows what to undo.\n", id)
			p.optionsCycle = strings.TrimPrefix(p.optionsCycle+",ahead", ",")
			p.log(fmt.Sprintf("Milestone %s was begun ahead: this cycle starts from that work.", id))
		default: // the first of the plan may wait for the user: the lead then builds one of these
			fmt.Fprintf(&b, "\n\n**%[1]s was begun ahead by a sub-agent.** If %[1]s is the milestone you build in this cycle (those before it wait for the user), run `athanor ahead take %[1]s` before anything else for it: that work is put in the project, not committed, for you to read, complete and test. Else leave it.\n", id)
		}
	}
	if id := jalonAAvancer(plan, func(id string) bool { return baseAvance(p.projet, id) != "" }); offerte && id != "" && !estLien(filepath.Dir(f)) {
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		_ = os.WriteFile(f, []byte(id+"\n"), 0o644)
		fmt.Fprintf(&b, "\n\n## Never wait with nothing to do\n\nWhen all that is left of this milestone is to wait (a test, a measure, the computer another project keeps), **have %[1]s begun by a sub-agent**, as soon as a wait of more than 5 minutes begins, never when the milestone is about to be closed: `athanor ahead %[1]s` makes a copy of the project as it is now and tells you what to give `developer`, launched in the background. It writes the code in that copy, so it disturbs neither your test nor your commit; reading and writing files does not disturb a measure either. Once per cycle. Read nothing for %[1]s yourself beyond its line of the plan: your context is for the milestone under way. If %[1]s is the one you are building yourself, or waits for the user, take the next open milestone of the plan that waits for nobody. The exception: it cannot be written without the result you are waiting for.\n", id)
	}
	return b.String()
}

// avanceProposee: the milestone the pilot offers in this cycle, not begun nor recalled yet ("": none), and its file.
func avanceProposee(e map[string]any) (id, f string) {
	projet := os.Getenv("PROJECT")
	if projet == "" || !fondOuvert() || e["agent_id"] != nil {
		return "", ""
	}
	etat := filepath.Join(projet, ".athanor")
	f = filepath.Join(etat, ".verif", fichierProposee)
	if id = lireTexteCourt(f); !reIDAvance.MatchString(id) || fichierRegulierPilote(fichierFinCycle(etat)) {
		return "", ""
	}
	return id, f
}

const attenteLongue = 45 // seconds: a command that sleeps that long waits for something

// gardeAttente (Bash hook): the lead waits inside a command instead of ending its turn, and the milestone offered is not
// begun: it is told once, as at the end of a turn (seen in 22 cycles out of 103: nothing was begun ahead in them).
func gardeAttente(commande string, e map[string]any) string {
	if secondesAttente(commande) < attenteLongue {
		return ""
	}
	if r := attenteOrdinateur(e); r != "" { // groupe_ordinateur.go
		return "Not now: this command only waits. " + r
	}
	id, f := avanceProposee(e)
	if id == "" || os.Remove(f) != nil {
		return ""
	}
	return fmt.Sprintf("Not now: this command only waits. Run `athanor ahead %[1]s` first: it makes a copy of the project and tells you how to have "+
		"%[1]s begun there by `developer`, in the background, without disturbing what runs. Then wait as you meant to, or better, end your turn: the end of a "+
		"command in the background wakes you up. If %[1]s is the one you are building, or waits for the user, take the next open milestone of the plan "+
		"instead; if it cannot be written before the result you are waiting for, just run this command again. (Said once.)", id)
}

// gardeFinTour (Stop hook): Claude ends its turn with a command still running and nothing else under way, and the
// milestone the pilot offered is not begun: it is told once. "": the turn ends.
func gardeFinTour(e map[string]any) string {
	id, f := avanceProposee(e)
	attend := false
	for _, x := range liste(e["background_tasks"]) {
		if _, commande := dict(x)["command"].(string); !commande {
			return "" // a sub-agent is at work already
		}
		attend = true
	}
	if !attend {
		return ""
	}
	if r := attenteOrdinateur(e); r != "" { // groupe_ordinateur.go
		return r
	}
	if id == "" || os.Remove(f) != nil {
		return ""
	}
	return fmt.Sprintf("You are about to wait with nothing to do. Run `athanor ahead %[1]s` now: it makes a copy of the project and tells you how to have "+
		"%[1]s begun there by `developer`, in the background, without disturbing what runs. Then end your turn. If %[1]s is the one you are building, or waits for "+
		"the user, take the next open milestone of the plan instead; if it cannot be written before the result you are waiting for, say so in one sentence and end your turn.", id)
}
