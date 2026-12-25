package main

// RELAY_CONTEXT_K=auto: the context past which a fresh session takes the milestone over, worked out for the
// project from its own cycles. High enough for most of its milestones to fit in one session (each relay costs a
// fresh session that finds its way again), and no higher: every turn rereads the whole context, and a session
// that grows far beyond what the project's milestones need is more often one that has lost its way.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	seuilRelaisDefautK = 200 // until the project has finished enough milestones to tell
	seuilRelaisMinK    = 110
	seuilRelaisMaxK    = 300
	contexteDepartK    = 30 // what a session holds before its first step (the instructions, the tools)
)

// seuilRelaisAuto: the threshold, in thousands of tokens, that three in four of the project's last 30 finished
// milestones fit under, plus 15 % (each milestone's need: the context of the cycle that finished it, plus the
// work of the sessions that relayed it before), between 110 and 300; 200 until 8 milestones are known.
func seuilRelaisAuto(stats string) int {
	var besoins []int
	for _, c := range cyclesFinis(stats) {
		if c.enchaines == 0 { // several milestones: says nothing of what one needs
			besoins = append(besoins, c.contexte)
		}
	}
	if len(besoins) < 8 {
		return seuilRelaisDefautK
	}
	if len(besoins) > 30 {
		besoins = besoins[len(besoins)-30:]
	}
	sort.Ints(besoins)
	k := besoins[len(besoins)*3/4] * 115 / 100 / 1000
	k = (k + 9) / 10 * 10 // up to the next ten
	return min(max(k, seuilRelaisMinK), seuilRelaisMaxK)
}

// cycleFini: the context it took to finish a cycle's milestone, the work of the sessions relayed before it
// included; enchaines: how many milestones it ticked when it took several (0: a cycle of one).
type cycleFini struct{ contexte, enchaines int }

// cyclesFinis: the project's finished cycles, from stats.tsv; the framing and the parallel workers apart.
func cyclesFinis(stats string) []cycleFini {
	b, err := lireBorne(stats, 32<<20)
	if err != nil {
		return nil
	}
	var l []cycleFini
	avant := 0 // the work of the relayed sessions of the milestone being finished
	for i, x := range strings.Split(string(b), "\n") {
		c := strings.Split(strings.TrimRight(x, "\r"), "\t")
		if i == 0 || len(c) < 13 || strings.Contains(c[1], "·") { // a parallel worker's line apart
			continue
		}
		ctx, err := strconv.Atoi(strings.TrimSpace(c[12]))
		if err != nil || ctx <= 0 || len(c) > 15 && strings.Contains(c[15], "cadrage") {
			continue
		}
		if len(c) > 15 && strings.Contains(c[15], "chain:") {
			_, n, _ := strings.Cut(c[15], "chain:")
			n, _, _ = strings.Cut(n, ",")
			if faits, _ := strconv.Atoi(n); faits > 0 && c[3] == "ok" {
				l = append(l, cycleFini{avant + ctx, faits})
			}
			avant = 0
			continue
		}
		switch c[3] {
		case "relais":
			avant += max(ctx-contexteDepartK*1000, 0)
		case "ok":
			l = append(l, cycleFini{avant + ctx, 0})
			avant = 0
		}
	}
	return l
}

// consigneTailleJalons: the framing's rule for the size of a milestone, from the context a session may reach.
// fenetreConnexionK: the most context of the model a session on an AI connection leads with, in thousands of tokens
// (its key's own for its level, else its fiche's window: FicheIA.fenetre); 0 for Claude's own connections and when
// neither says.
func fenetreConnexionK(c connexionClaude) int {
	if !c.ia() || c.IA == nil {
		return 0
	}
	return c.IA.fenetre(c.niveauSession()) / 1000
}

// seuilRelaisConnexion: the relay threshold of a session on c, never past three quarters of its AI's window: a fresh
// session takes the milestone over, with its handoff, before Claude Code compacts the conversation or the server cuts
// it (a 64K Ollama: 48K). 0 (no relay) stays 0, and so does a window too small for one (a 32K one: a fresh session
// would start past its threshold and hand over again every minute; Claude Code compacts it by itself).
func seuilRelaisConnexion(seuilK int, c connexionClaude) int {
	f := fenetreConnexionK(c)
	if f <= 0 || seuilK <= f*3/4 {
		return seuilK
	}
	if f*3/4 < contexteDepartK+10 {
		return 0
	}
	return f * 3 / 4
}

func consigneTailleJalons(seuilK int) string {
	if seuilK <= contexteDepartK {
		return ""
	}
	return fmt.Sprintf("\n\n**Size of a milestone.** Each milestone must fit in one session: about %dk tokens of work (what Claude reads, writes and runs, its checks included) once the session has started. Past that, the pilot hands the milestone to a fresh session, which loses time finding its way again. Split a milestone that would not fit (several screens, several levels, a whole subsystem) into smaller ones; never drop any part of the request.\n", seuilK-contexteDepartK)
}

// consigneLecture: how much a session may read before it starts writing, a quarter of its room for work (measured on a
// real project, 2026-12-25: the sessions that read more were full before their milestone had begun).
func consigneLecture(seuilK int) string {
	if seuilK <= contexteDepartK {
		return ""
	}
	k := max((seuilK-contexteDepartK)/4, 1)
	return fmt.Sprintf("\n\n**Write early.** This session has room for about %dk tokens of work. Past about %dk tokens read (some %d,000 characters) with nothing written yet, stop reading: write the part you already understand, then read for the next one.\n", seuilK-contexteDepartK, k, k*3)
}

// consigneDecoupageRelais: after a relay, what is left of the milestone is split when it will not fit in this session.
func consigneDecoupageRelais(seuilK int) string {
	if seuilK <= contexteDepartK {
		return ""
	}
	return fmt.Sprintf("### This milestone did not fit in one session\n\nIf what is left of it will not be finished in this session (about %dk tokens of work), first split it in `.athanor/PLAN.md`: replace its line by sub-milestones (`M7a`, `M7b`…) that each fit in one session, each with its own `Files:` and `Acceptance:`, the part already done ticked, nothing of it dropped. Then carry on with the first one left. If it is nearly done, just finish it.\n", seuilK-contexteDepartK)
}
