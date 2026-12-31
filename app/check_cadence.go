package main

// The full check asked less often once it is long. Measured on a real project (62 cycles, a full check that had
// grown from 54 s to 16 min, run at every milestone and run whole again after each failure): 80 % of the cycles'
// time went to waiting for it, 18 % to Claude working. A check under a minute stays at every milestone; a longer one
// is asked once in a while, so that it takes about a fifth of the time, and the quick check closes the
// milestones in between. A full check that fails is not run whole again: what failed is fixed and run alone.

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"
)

const (
	checkLong     = time.Minute      // from this length on, the full check is no longer asked at every milestone
	checkDureeMax = 30 * time.Minute // a longer measure (the computer asleep in the middle) counts as this much
	checkFacteur  = 4                // asked again once this many times its length has gone by since the last one
)

// cadenceCheck: whether the full check is asked in the cycle that starts.
type cadenceCheck struct {
	espace bool          // the full check is long: no longer at every milestone
	du     bool          // asked in this cycle
	duree  time.Duration // what it takes
	fini   time.Time     // when the last one ended
	// due, but another linked project keeps the computer: the quick check meanwhile (groupe_ordinateur.go)
	pris *ReserveGroupe
}

// cadenceCheckComplet: the zero value (the full check at every milestone, as the instructions say) while no full
// check was measured or while it is short.
func cadenceCheckComplet(etat string, maintenant time.Time) cadenceCheck {
	var r passageCheck
	b, err := lireBorne(filepath.Join(etat, ".verif", "athanor-full-check.json"), 64<<10)
	if err != nil || json.Unmarshal(b, &r) != nil {
		return cadenceCheck{}
	}
	fini, duree := r.dernierFini()
	c := cadenceCheck{duree: time.Duration(duree) * time.Second, fini: time.Unix(fini, 0)}
	if c.duree < checkLong {
		return cadenceCheck{}
	}
	c.espace = true
	// RECHECK: a milestone was ticked with no check seen at all (template, "Start and end of each cycle")
	c.du = !maintenant.Before(c.prochain()) || fichierRegulierPilote(filepath.Join(etat, "RECHECK"))
	return c
}

// pourPlan: the full check is asked all the same in the cycle that closes a stage (its line is the next one) and
// in the one of the plan's last milestone: what follows, the next stage or the delivery, starts from a whole
// verification. With no milestone left (the delivery), the instructions as they are.
func (c cadenceCheck) pourPlan(plan []byte) cadenceCheck {
	ouverts := reJalonOuvertPilote.FindAllSubmatch(plan, 2)
	if len(ouverts) == 0 {
		return cadenceCheck{}
	}
	if c.espace && (len(ouverts) == 1 || len(ouverts) > 0 && reEtapePlan.Match(ouverts[0][1])) {
		c.du = true
	}
	return c
}

func (c cadenceCheck) prochain() time.Time {
	return c.fini.Add(checkFacteur * min(c.duree, checkDureeMax))
}

func (c cadenceCheck) minutes() int {
	return int(c.duree.Round(time.Minute) / time.Minute)
}

// consigne: the line of "Where things stand" that says which check closes this cycle's milestone.
func (c cadenceCheck) consigne() string {
	if !c.espace {
		return ""
	}
	if c.pris != nil {
		return c.consignePris()
	}
	if c.du {
		return fmt.Sprintf("- **Full check: asked in this cycle.** It takes about %d min here, so the pilot no longer asks for it at every milestone; the last one ended at %s and this cycle is its turn. Run it once, when the milestone is built (in the background, with a limit that lets it end), and write the log entry while it runs. If it fails, fix what fails, whichever milestone it comes from, then run again only what failed (`bash .athanor/check.sh quick <pattern>`, or the failed step alone) and see it pass: never the whole check a second time in this cycle. Then tick, log and commit.\n",
			c.minutes(), c.fini.Format("15:04"))
	}
	return fmt.Sprintf("- **Full check: not asked in this cycle.** It takes about %d min here, so the pilot no longer asks for it at every milestone: the last one ended at %s, the next is asked from %s. In this cycle `bash .athanor/check.sh quick <pattern>`, on what the milestone built and on what it may have broken, takes the place of the full check of \"Start and end of each cycle\": see its `CHECK: PASSED`, then tick, log and commit. Run the full one all the same only if the milestone changes what the quick check cannot cover (`check.sh` itself, the dependencies, something every part of the project rests on).\n",
		c.minutes(), c.fini.Format("15:04"), c.prochain().Format("15:04"))
}

// phraseBut: what the cycle's goal says of the check (butJalonSerie).
func (c cadenceCheck) phraseBut() string {
	switch {
	case !c.espace:
		return ""
	case c.du:
		return "the full bash .athanor/check.sh has been run once (and, if it failed, what failed has been fixed and run again alone, as \"Where things stand\" says)"
	}
	return "bash .athanor/check.sh quick has been run on what the milestone built (the full check is not asked in this cycle, as \"Where things stand\" says)"
}
