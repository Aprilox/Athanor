package main

// The hybrid mode (HYBRID=1 in .athanor/.env, beta): Claude groups the milestones of its plan and puts a test zone
// under the last one of each group, an indented line the pilot reads and never counts as a milestone:
//
//   - [ ] M4 : Gallery — …
//       - [ ] Test zone: M2 to M4. Why: pages and styles that go together.
//
// Inside a group, a quick check closes each milestone. A zone whose milestones are all ticked is due: the next cycle
// starts by closing it (full check, review), then goes on with the next group; the zone of several milestones has that
// cycle to itself. No zone ahead in the plan: a cycle
// places them and builds one milestone, with its full check. An open zone reopens a delivery, as the fast mode's debt does.

import (
	"fmt"
	"regexp"
	"strings"
)

// ZoneTest: a test zone of the plan, as the page shows it under its milestone.
type ZoneTest struct {
	Texte    string `json:"texte"`
	Sensible bool   `json:"sensible,omitempty"` // accounts, money, data, security: its review is waited for
	Fait     bool   `json:"fait"`
}

var reZoneTest = regexp.MustCompile(`(?i)^[ \t]+[-*] \[([ x])\] Test zone\s*(\(sensitive\))?\s*:\s*(.*)$`)

// lireZoneTest: the zone an indented line of the plan holds.
func lireZoneTest(ligne string) (ZoneTest, bool) {
	m := reZoneTest.FindStringSubmatch(strings.TrimRight(ligne, "\r"))
	if m == nil {
		return ZoneTest{}, false
	}
	return ZoneTest{Texte: strings.TrimSpace(m[3]), Sensible: m[2] != "", Fait: m[1] != " "}, true
}

// zonesPlan: the first zone that is due (every milestone before it ticked), and the open milestones up to the next
// open zone, that one's included. The plan's last milestone, the delivery, is never part of a group: it keeps its full
// check. groupe is nil when no zone lies ahead before a stage line.
func zonesPlan(plan []byte) (due *ZoneTest, groupe []string) {
	var ids []string
	ouverts := len(reJalonOuvertPilote.FindAllIndex(plan, -1))
	vus, coupe := 0, false
	for _, l := range strings.Split(string(plan), "\n") {
		if m := reJalonOuvertPilote.FindStringSubmatch(l); m != nil {
			vus++
			id := reIdentJalon.FindStringSubmatch(m[1])
			if id == nil || reEtapePlan.MatchString(m[1]) || vus == ouverts {
				coupe = true // a stage line, a line with no number or the delivery: nothing past it
			}
			if !coupe {
				ids = append(ids, id[1])
			}
			continue
		}
		z, ok := lireZoneTest(l)
		if !ok || z.Fait {
			continue
		}
		if vus == 0 {
			if due == nil {
				due = &z
			}
			continue
		}
		return due, ids
	}
	return due, nil
}

// butPoserZones: the goal of a hybrid cycle whose plan has no zone ahead (written before the mode was switched on, or
// a stage just detailed): the zones first, so that the next cycle takes a group.
func butPoserZones(but string) string {
	return "/goal First, the milestones left in .athanor/PLAN.md are in groups with their test zones, written as \"Test zones\" in your instructions says, and nothing else of the plan changed. Then: " + strings.TrimPrefix(but, "/goal ")
}

// butAvecZone: the goal of a cycle that closes a test zone before anything else.
func butAvecZone(but string, z ZoneTest, eco bool) string {
	revue := "critic has been launched on its commits"
	switch {
	case eco:
		revue = "what the check found is fixed"
	case z.Sensible:
		revue = "critic has reviewed its commits and what does not work, or is not safe, is fixed"
	}
	return "/goal First, " + zoneFermee(z, revue) + " Then: " + strings.TrimPrefix(but, "/goal ")
}

func zoneFermee(z ZoneTest, revue string) string {
	return "the test zone \"" + z.Texte + "\" of .athanor/PLAN.md is closed according to \"Test zones\" in your instructions: the full bash .athanor/check.sh passes after the last fix and its output, showing success, is displayed in this conversation; " + revue + "; the zone's line is ticked, and what was fixed is committed."
}

// butZoneSeule: the goal of a cycle that only closes a test zone.
func butZoneSeule(z ZoneTest, tours int, langue string) string {
	return "/goal In .athanor/PLAN.md, " + zoneFermee(z, "critic has reviewed its commits and what does not work is fixed") +
		fmt.Sprintf(" .athanor/LOG.md has its entry. If .athanor/FOR_YOU_ANSWERED exists, every answered task is handled first (athanor todo ok, missing or resolved). No milestone is started: the next one is left to the next cycle, which has a fresh context. Or stop after %d turns. %s", tours, langue)
}

// grandeZone: a zone of several milestones: its review and its fixes fill about half a session. Seen on a real project:
// 6 cycles out of 8 that went on with a milestone after one were cut, their context full; none after a zone of one.
func grandeZone(z ZoneTest) bool {
	texte, _, _ := strings.Cut(z.Texte, "Why:")
	return len(reNumeroJalon.FindAllString(texte, 2)) > 1
}

var reNumeroJalon = regexp.MustCompile(`\b[A-Za-z]+\d+`)

// consignesCadrageHybride: added to the framing steps, and to a cycle whose plan has no zone left ahead.
const consignesCadrageHybride = `

## Test zones in the plan (hybrid mode)

The user chose the **hybrid mode**: you decide in the plan where the long checks are worth their time. Under the last milestone of each group, write an **indented** line, exactly so (` + "`Test zone`" + ` in English, never numbered, never counted as a milestone):
` + "```" + `
- [ ] M4 : Gallery — Files: … Acceptance: …
  - [ ] Test zone: M2 to M4. Why: pages and styles that go together.
- [ ] M5 : Sign-in — Files: … Acceptance: …
  - [ ] Test zone (sensitive): M5. Why: accounts and passwords.
` + "```" + `
- **M1, the base everything rests on, has a zone of its own.**
- **What is sensitive has a zone of its own, right away:** accounts and permissions, payments, the user's data and its migrations, deletion, security. Write ` + "`Test zone (sensitive)`" + `.
- **The rest goes in groups of 2 to 5 milestones** that make one thing to look at together. Shorter groups when a mistake would spread (a game's core loop, a shared engine, a feel that must be seen), longer ones for content, texts and styles.
- **No zone under the last milestone**, the delivery: it always has the full check and the final review.
`

// consignesHybride: the rules of a hybrid cycle, last like the fast mode's; eco: one review, at the delivery; seule: the
// cycle only closes a zone.
func consignesHybride(eco, zones, seule bool) string {
	var b strings.Builder
	b.WriteString("\n\n## Test zones\n\nThese rules come before \"Start and end of each cycle\", \"Working fast and frugally\", \"Your team (sub-agents)\" and the phases wherever they differ.\n\n")
	b.WriteString("- **Inside a group**, a milestone is closed by one `bash .athanor/check.sh quick <pattern>` on what it built, its `CHECK: PASSED` seen, then ticked, logged and committed. No full check and no review before the group's test zone. While you build, run only the one test of what you are changing.\n")
	b.WriteString("- **A defect seen on the way** is fixed at once when what comes next rests on it, else one line in `.athanor/BUGS.md`: the zone fixes it.\n")
	b.WriteString("- **Closing a test zone** (its milestones are all ticked): run the full `bash .athanor/check.sh`")
	if eco {
		b.WriteString(", fix what fails and the lines of `.athanor/BUGS.md` that belong to the group. No sub-agent: the eco mode's single review comes at the delivery.")
	} else {
		b.WriteString(" and, at the same time, launch `critic` in the background with the group's commits (`git diff <before its first>..<its last>`), their lines of the plan and the words \"review of a group\". Fix what fails and the lines of `.athanor/BUGS.md` that belong to the group. " + attenteRevue(seule) + "")
	}
	b.WriteString("\n- **Run again only what failed**, then the full check once when the fix reached something else. Tick the zone's line (`- [x] Test zone…`), note it in `.athanor/LOG.md` and commit what was fixed (the plan alone needs no commit when git leaves `.athanor/` out).\n")
	b.WriteString("- **The zones follow the plan:** a milestone added, split or moved goes in a group, and what becomes sensitive gets its own zone. Never remove a zone or make a group longer to go faster. `tester` and `critic` on the whole project come once, before the delivery, which the pilot reopens while a zone is open.\n")
	if !zones {
		b.WriteString("- **This plan has no test zone ahead yet:** before your first edit, place them on the milestones left, as said below. Until then every milestone keeps its full check.\n" + consignesCadrageHybride)
	}
	return b.String()
}

func attenteRevue(seule bool) string {
	if seule {
		return "**This cycle only closes the zone:** wait for the report (end your turn, it wakes you up), fix what does not work, and write the rest, one line each, in `.athanor/BUGS.md`. Start no milestone."
	}
	return "**A zone marked `(sensitive)` waits for the report** and for its fixes. For another one, once the check has passed, tick it and go on: when the report arrives, what does not work is fixed before the milestone under way is committed, in a commit of its own, and the rest is one line each in `.athanor/BUGS.md`."
}

// enGroupe: this hybrid cycle builds milestones of a group (quick checks); its ids, at most maxi.
func (p *pilote) enGroupe(plan []byte, maxi int) []string {
	if !p.hybrideActif() {
		return nil
	}
	_, ids := zonesPlan(plan)
	return ids[:min(len(ids), maxi)]
}

// hybrideActif: the mode is on and no mode with rules of its own is (the page keeps them apart; the file may not).
func (p *pilote) hybrideActif() bool {
	return p.hybride && !p.rapide && !p.parallel && !p.automatisation && p.jalonPC == nil && p.equipePC == nil
}

// zoneDue: the test zone this serial cycle closes first, even once the hybrid mode is off (its milestones only had
// quick checks); the modes that verify at the delivery leave it to that.
func (p *pilote) zoneDue(plan []byte) *ZoneTest {
	if p.rapide || p.parallel || p.automatisation || p.jalonPC != nil || p.equipePC != nil {
		return nil
	}
	z, _ := zonesPlan(plan)
	return z
}

// phraseGroupe: what the goal of a group's milestone says of its check (butJalonSerie).
func phraseGroupe() string {
	return fmt.Sprintf("bash .athanor/check.sh quick has been run on what the milestone built (the full check comes at the test zone, as %q says)", "Test zones")
}
