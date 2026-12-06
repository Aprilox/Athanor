package main

// A milestone split again and again. Seen on 2026-12-06: one milestone re-split about forty times
// (M132b2b2…b2b3), each cycle ruling one more idea out and committing its notes, while what the milestone asked
// for came no closer; the guard on cycles without a commit never saw it. Measured on four projects' plans: the
// milestones that moved forward were never split deeper than 5 characters past their number (M48c2f3a, 58 parts;
// R8p4b1b; M70d2a1), the four that went round in circles reached 12 to 44. Past seuilAvertDecoupe the cycle's
// instructions ask Claude to step back and change method; past seuilDecisionDecoupe a short cycle without code
// asks the owner (a task on the For you page, which their devices are told about).

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	seuilAvertDecoupe    = 7  // levels past the number: Claude steps back (point_cycle.go)
	seuilDecisionDecoupe = 10 // a cycle without code asks the owner
	ecartDecisionDecoupe = 6  // once asked, asked again only that much deeper (the owner said go on)
	fichierDecoupe       = "decoupe_demandee"
)

var reIdDecoupe = regexp.MustCompile(`^([A-Za-z]+\d+)([A-Za-z0-9._-]*)`)

// profondeurDecoupe: a milestone line's identifier, its root and how deep it was split (the letters and digits
// past the root's number: "M132b2b2 : …" is M132b2b2, M132, 4). "" when the line starts with no identifier.
func profondeurDecoupe(ligne string) (id, racine string, n int) {
	m := reIdDecoupe.FindStringSubmatch(strings.TrimSpace(ligne))
	if m == nil {
		return "", "", 0
	}
	for _, c := range m[2] {
		if c != '.' && c != '-' && c != '_' {
			n++
		}
	}
	return strings.TrimRight(m[1]+m[2], "._-"), m[1], n
}

// decoupeADecider: the first unticked milestone of the plan split seuilDecisionDecoupe levels or more, unless
// its root was already asked about at nearly that depth (demandes: root -> depth asked at).
func decoupeADecider(plan []byte, demandes map[string]int) (id, racine string, n int) {
	for _, m := range reJalonOuvertPilote.FindAllSubmatch(plan, -1) {
		i, r, k := profondeurDecoupe(string(m[1]))
		if k >= seuilDecisionDecoupe && k >= demandes[r]+ecartDecisionDecoupe {
			return i, r, k
		}
	}
	return "", "", 0
}

// lireDemandesDecoupe: what the pilot already asked the owner about, one "root depth" per line.
func lireDemandesDecoupe(prive string) map[string]int {
	d := map[string]int{}
	b, _ := lireBorne(filepath.Join(prive, fichierDecoupe), 64<<10)
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) == 2 {
			if n, err := strconv.Atoi(f[1]); err == nil {
				d[f[0]] = n
			}
		}
	}
	return d
}

func noterDemandeDecoupe(prive, racine string, n int) {
	d := lireDemandesDecoupe(prive)
	d[racine] = n
	var l []string
	for r, k := range d {
		l = append(l, r+" "+strconv.Itoa(k))
	}
	sort.Strings(l)
	_ = os.WriteFile(filepath.Join(prive, fichierDecoupe), []byte(strings.Join(l, "\n")+"\n"), 0o644)
}

// tacheDecoupeOuverte: whether a task for the user not closed yet blocks the root or a milestone split from it.
func tacheDecoupeOuverte(projet, racine string) bool {
	f, rep := lireTachesUtil(projet), lireReponsesUtil(projet)
	for _, t := range f.taches {
		if etatTacheUtil(t, rep[t.id]) == "close" {
			continue
		}
		for _, j := range t.jalons {
			if _, r, _ := profondeurDecoupe(j); strings.EqualFold(r, racine) {
				return true
			}
		}
	}
	return false
}

// butDecisionDecoupe: the goal of the short cycle that asks the owner about a milestone split again and again.
func butDecisionDecoupe(id, racine string, n int, langue string) string {
	bloque := racine
	if id != racine && reJalon.MatchString(id) {
		bloque += "," + id
	}
	return fmt.Sprintf("/goal The owner is asked what to do with milestone %[2]s, split again and again (%[1]s is %[3]d levels deep): a task for the user exists for it (athanor todo add \"<title>\" --milestone %[4]s with its details on the standard input), written for the owner, who is not a developer: in a few lines what the parts of %[2]s tried and ruled out (from .athanor/LOG.md and .athanor/BUGS.md, found with grep), what of its acceptance is still not reached, and two or three choices, your advice first (go on with a different method you name, change approach, or set this goal aside and go on without it); .athanor/LOG.md has a new entry. No code, no build, no test and no measure in this cycle. %[2]s and every milestone split from it then wait for the owner's answer: the next cycles go on with the milestones that do not depend on it. Or stop after 15 turns. %[5]s", id, racine, n, bloque, langue)
}

// avertissementDecoupe: the cycle's instructions when the next milestone was split seuilAvertDecoupe levels or
// more; "" otherwise.
func avertissementDecoupe(plan []byte) string {
	m := reJalonOuvertPilote.FindSubmatch(plan)
	if m == nil {
		return ""
	}
	id, racine, n := profondeurDecoupe(string(m[1]))
	if n < seuilAvertDecoupe {
		return ""
	}
	return fmt.Sprintf("\n### `%[2]s` keeps being split\n\nThe next milestone, `%[1]s`, comes from `%[2]s` split again and again (%[3]d levels). A milestone that moves forward is split once or twice; a remainder split again and again is most often one problem attacked attempt after attempt, each part ruling one more idea out while what `%[2]s` asks for comes no closer. Before anything else, look at what `.athanor/LOG.md` says about `%[2]s` (with grep, not the whole file) and write your verdict on `%[1]s` in one line of `.athanor/DECISIONS.md` (when it is already there, follow it at once):\n\n- each part delivered a piece of what `%[2]s` asks for: say so and carry on;\n- the parts are attempts at one problem: change method as rule 2 of your instructions says, and rewrite what is left of `%[2]s` in `.athanor/PLAN.md` as three milestones at most. Never split it again for one more attempt.\n\nAt %[4]d levels the pilot stops it and asks the owner.\n", id, racine, n, seuilDecisionDecoupe)
}
