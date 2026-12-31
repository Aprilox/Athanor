package main

// Several milestones in one cycle: a small milestone no longer costs a fresh session (reading the project again,
// starting the tools). Each one is still closed on its own (its check passed, ticked, logged, committed) and the
// pilot looks at each: its check, its proofs, its push. While one is built, the `critic` reviews the one before in
// the background, and the parts that do not touch each other go to sub-agents. The pilot ends the cycle at a
// milestone's commit, never in the middle of one, as soon as the context fills up, an hour has gone by, a note or
// an answer of the user waits, or a milestone was committed with no successful check in sight.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	chaineMax     = 4  // milestones in one cycle, at most
	chaineContexK = 60 // no other one is started past this share (%) of the context that calls for a fresh session
	chaineMinutes = 60 // nor once the cycle has lasted this long

	// the fast and hybrid modes: the session goes on as long as its context allows; two hours leave a milestone
	// begun late the time to end before CYCLE_MAX_MIN
	chaineMaxLibre, chaineContexLibre, chaineMinutesLibre = 10, 75, 120
)

// limitesChaine: how many milestones, what share of the context (%) and how many minutes for this cycle.
func (p *pilote) limitesChaine() (maxi, contexte, minutes int) {
	if p.rapide || p.hybrideActif() {
		return chaineMaxLibre, chaineContexLibre, chaineMinutesLibre
	}
	return chaineMax, chaineContexK, chaineMinutes
}

// chaineJalons: the milestones of the cycle under way, and where the last one committed on the way left things.
type chaineJalons struct {
	ids    []string
	faits  int             // committed on the way, the cycle going on after them
	tete   string          // the commit of the last of them ("": none yet)
	pos    int64           // the length of the cycle's log then: the next one's check is looked for after it
	depuis int64           // when
	vus    map[string]bool // the plan's ticked milestones then
}

// jalonsChaines: the next milestones of the plan one cycle takes. It stops before a stage line and before the
// plan's last milestone: those have a cycle of their own, with the full check. nil: one milestone, as ever.
// maxi: how many at most (tailleChaine).
func jalonsChaines(plan []byte, maxi int) []string {
	ouverts := reJalonOuvertPilote.FindAllSubmatch(plan, -1)
	var ids []string
	for i, m := range ouverts {
		id := reIdentJalon.FindSubmatch(m[1])
		if i == len(ouverts)-1 || len(ids) == maxi || id == nil || reEtapePlan.Match(m[1]) {
			break
		}
		ids = append(ids, string(id[1]))
	}
	if len(ids) < 2 {
		return nil
	}
	return ids
}

// tailleChaine: how many milestones one cycle may announce, from the context the project's last ones took: the last
// of them must start before that share of the threshold, and all of them fit under it (clotCycle ends the cycle
// otherwise). 1: one at a time. Fewer than 5 cycles known, or no threshold: maxi.
func tailleChaine(stats string, seuilK, maxi, contexte int) int {
	travail := travailJalon(stats)
	if travail == 0 || seuilK <= 0 {
		return maxi
	}
	place := seuilK*1000*contexte/100 - contexteDepartK*1000
	return min(maxi, 1+max(place, 0)/travail, max(1, (seuilK-contexteDepartK)*1000/travail))
}

// travailJalon: the tokens one milestone of this project adds to the context a session starts with, the usual one of the
// last 20 cycles; 0 with fewer than 5 known.
func travailJalon(stats string) int {
	var travail []int
	for _, c := range cyclesFinis(stats) {
		travail = append(travail, max(c.contexte-contexteDepartK*1000, 1)/max(c.enchaines, 1))
	}
	if len(travail) < 5 {
		return 0
	}
	travail = travail[max(0, len(travail)-20):]
	slices.Sort(travail)
	return max(travail[len(travail)/2], 1)
}

// tientEncore: the next milestone fits in what is left of the context. Seen without it: begun at 60 to 75 % of the
// threshold, it filled the session before its end, and a fresh one had to take it over.
func tientEncore(contexte, travail, seuilK int) bool {
	return seuilK <= 0 || contexte+travail <= seuilK*1000
}

// peutEnchainer: the modes with rules of their own keep one milestone per cycle (parallel, eco, automation,
// several computers, the fast mode's debt), and so does a milestone taken over from a full session.
func (p *pilote) peutEnchainer() bool {
	return !p.parallel && !p.eco && !p.automatisation && p.jalonPC == nil && p.equipePC == nil &&
		p.closeAfterMilestone == "1" && fichierRegulierPilote(filepath.Join(p.etat, "check.sh")) &&
		tailleFichierPilote(filepath.Join(p.prive, "relais.md")) == 0
}

// butChaine: the goal of a cycle of several milestones (butJalonSerie: of one).
func butChaine(ids []string, rapide bool, c cadenceCheck, tours int, langue string) string {
	check := "bash .athanor/check.sh has been run on it"
	switch {
	case rapide || c.espace && !c.du:
		check = "bash .athanor/check.sh quick has been run on what it built"
	case c.espace:
		check = "a check has been run on it (for the first one " + c.phraseBut() + "; for the others bash .athanor/check.sh quick on what they built)"
	}
	return fmt.Sprintf("/goal Milestones %s of .athanor/PLAN.md are completed and verified one after the other, in that order, according to your instructions. For each one, before the next one is started: %s and its output, showing success, is displayed in this conversation; .athanor/PLAN.md ticks it; .athanor/LOG.md has its entry, which says who did what (the parts given to the team, or \"alone\" and why); git log shows a commit of its own. A milestone that waits for a task of the user (athanor todo list) is left out; one that is split into smaller milestones is replaced by the first of them; if every unticked milestone waits for the user, the goal is reached once athanor todo wait has run (athanor todo wait --until when it waits for a date). If .athanor/FOR_YOU_ANSWERED exists, every answered task is handled first (athanor todo ok, missing or resolved). Nothing after %s: it is left to the next cycle. Or stop after %d turns. %s",
		strings.Join(ids, ", "), check, ids[len(ids)-1], tours, langue)
}

// consigneChaine: the rules of a cycle of several milestones; equipe: this Claude Code takes Athanor's sub-agents.
func consigneChaine(ids []string, rapide, equipe bool) string {
	dernier := ids[len(ids)-1]
	var b strings.Builder
	fmt.Fprintf(&b, "\n\n## Several milestones in this cycle\n\nThis cycle takes **%s**, in that order. These rules replace \"one milestone per cycle\" and come before \"Your team (sub-agents)\" wherever they differ.\n\n", strings.Join(ids, ", "))
	b.WriteString("- **Each milestone is closed on its own**, by the steps of \"At the end\": its check passed, then ticked, logged and committed, before the first edit of the next one. Never two milestones in one commit. The pilot looks for a `CHECK: PASSED` for each of them and ends the cycle when one is missing.\n")
	b.WriteString("- **Only the milestone under way:** read, prepare and hand out nothing for the ones after it before its commit, not even while a test runs: the context they fill is the one it needs, and a full context ends the session before anything is finished. Their lines in the plan are enough to know what comes.\n")
	b.WriteString("- When **Where things stand** asks for the full check, it closes the first milestone; the quick check closes the others.\n")
	fmt.Fprintf(&b, "- **Then go straight on with the next one**, up to %s. Start `.athanor/HANDOFF.md` afresh for it. Never hurry or cut a milestone short to fit more of them: the pilot ends the cycle by itself, at a milestone's commit, when the context fills up, when it has lasted long enough or when the user wrote something.\n", dernier)
	if !equipe {
		return b.String()
	}
	b.WriteString("- **Sub-agents work beside you in this cycle:** launched with `run_in_background: true`, they leave you free, and their report reaches you by itself while you work. Never wait for one with `sleep` or a loop: do something else, or, with nothing left to do, end your turn; the report wakes you up. \n")
	b.WriteString("- **Hand out the parts of a milestone that do not depend on each other:** before you build one, look for the pieces that touch distinct files (a screen, a module and its tests, content, assets) and give them to `developer` or `creator`, two at a time at most, with a complete brief (files, acceptance, what to read, what not to touch), while you build the central part. A brief covers this milestone alone, never a part of a later one. Never edit a file you handed out, and check and commit the milestone only once they are all back. A small milestone, or one in a single piece: do it yourself, handing it out would be slower.\n")
	if !rapide {
		fmt.Fprintf(&b, "- **Each finished milestone is reviewed while you build the next one:** right after its commit, launch `critic` in the background with the commit, the milestone's line and the words \"review of a commit\", then go on without waiting. When its report arrives: what does not work or misses the acceptance is fixed before you commit the milestone under way, in a commit of its own; the rest is one line each in `.athanor/BUGS.md`. Note it in `.athanor/LOG.md` (`critic: M4 …`). Not for a milestone that changes only documents or settings, nor for %s, the last one of this cycle: the next cycle launches its review. So, at the start of this one: if `.athanor/LOG.md` has no `critic:` line for the last ticked milestone, launch that review first, the same way.\n", dernier)
	}
	return b.String()
}

// clotCycle: the plan has more ticks than at the start of the cycle and there is a new commit; does the cycle
// end there? maintenant: at once (Claude would otherwise start another milestone; what runs in the background, a
// review most often, is waited for first: attendFond), else after the usual delay,
// which leaves it the time to finish its answer. A milestone the cycle goes on after gets here what a cycle's
// end gives it: its proofs, and its place as the new reference.
func (p *pilote) clotCycle(journal, avant, tete string, faits int, debut, ecoule int64) (clos, maintenant bool) {
	ch := p.chaine
	if ch == nil || faits >= len(ch.ids) {
		return true, false
	}
	// ticked just before its commit: seen again once that commit is there
	if faits <= ch.faits || tete == ch.tete || !p.dossierPropre() && !p.coche() {
		return false, false
	}
	if ch.tete != "" {
		avant, debut = ch.tete, ch.depuis
	}
	_, contexte, minutes := p.limitesChaine()
	if !produitChangePilote(p.projet, avant, tete) || // nothing of the project changed: the end of the cycle looks into it (SAVE_CHECK)
		!checkReussiDepuis(p.etat, journal, ch.pos, debut) ||
		p.relayContextK > 0 && p.relaisContexte(journal)*100 >= p.relayContextK*1000*contexte ||
		!tientEncore(p.relaisContexte(journal), travailJalon(filepath.Join(p.prive, "stats.tsv")), p.relayContextK) ||
		ecoule >= int64(minutes*p.secondsPerMinute) || p.utilisateurAttend() {
		return true, true
	}
	fin := time.Now()
	message, _ := gitSortie(p.projet, "log", "-1", "--format=%B", tete)
	garderPreuvesJalons(p.projet, ch.vus, avant, tete, p.cycle, message, fin)
	p.accepterCaptures()
	if p.dossierPropre() { // else these notes are the next milestone's, begun while this one was checked
		_ = os.Remove(filepath.Join(p.etat, "HANDOFF.md"))
	}
	apres := faitsPlan(p.projet)
	var ids []string // two of them when they were committed between two looks: the time is shared
	for _, id := range ch.ids {
		if apres[id] && !ch.vus[id] {
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		noterDureePreuve(p.projet, id, float64(fin.Unix()-debut)/60/float64(len(ids)))
	}
	ch.vus, ch.faits, ch.tete, ch.depuis = apres, faits, tete, time.Now().Unix()
	ch.pos = int64(tailleFichierPilote(journal))
	p.log(fmt.Sprintf("Milestone %s done and committed (%d of %d in this cycle): Claude goes straight on with the next one.", strings.Join(ids, ", "), faits, len(ch.ids)))
	return false, false
}

func (p *pilote) dossierPropre() bool {
	return gitP(p.projet, nil, "diff", "--quiet", "--no-ext-diff", "--no-textconv", "HEAD").Run() == nil
}

// coche: the last commit came with the last change of the plan (after it, or a moment before: Claude sometimes
// commits first): the milestone just ticked is in it, whatever the folder already holds of the next one.
func (p *pilote) coche() bool {
	st, err := os.Stat(filepath.Join(p.etat, "PLAN.md"))
	quand, _ := gitSortie(p.projet, "log", "-1", "--format=%ct")
	return err == nil && entier64Pilote(strings.TrimSpace(quand), 0) >= st.ModTime().Unix()-60
}

// noterDureePreuve: the time a milestone took, when its cycle, still running, has no line in stats.tsv.
func noterDureePreuve(projet, id string, minutes float64) {
	f := filepath.Join(dossierPreuves(projet), id+".json")
	var x PreuveJalon
	if b, err := lireBorne(f, 1<<20); err != nil || json.Unmarshal(b, &x) != nil {
		return
	}
	x.Minutes, x.Cycles = math.Round((x.Minutes+minutes)*10)/10, x.Cycles+1
	if b, err := json.MarshalIndent(x, "", " "); err == nil {
		_ = os.WriteFile(f, b, 0o644)
	}
}

// utilisateurAttend: a note, an answer or a stop that only the end of the cycle takes into account.
func (p *pilote) utilisateurAttend() bool {
	if fichierRegulierPilote(filepath.Join(p.etat, "STOP")) {
		return true
	}
	if _, repondues := p.tachesEtat(); repondues > 0 {
		return true
	}
	b, err := os.ReadFile(filepath.Join(p.etat, "REQUEST.md"))
	somme := sha256.Sum256(b)
	return err == nil && hex.EncodeToString(somme[:]) != lireTexteCourt(filepath.Join(p.prive, "demande.sha"))
}

// optionChaine: for stats.tsv, how many milestones a cycle of several ticked ("chain:3"); the relay's threshold
// and the Progress curve count one a cycle otherwise.
func optionChaine(options string, faits int) string {
	return strings.TrimPrefix(options+",chain:"+strconv.Itoa(faits), ",")
}
