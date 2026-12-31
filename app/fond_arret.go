package main

// Work still running in the background when the pilot wants to end a session (its context is full, a milestone closes
// the cycle): a sub-agent launched in the background is answered at once, so nothing seemed under way and it was
// stopped in the middle, its work lost. The pilot now waits for it, 20 minutes at most; Claude starts nothing new
// meanwhile, and the next session is told what was cut and gets the reports that came at the last moment.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const attenteFondMin = 20 // minutes, from the moment the session should have ended

// tacheFond: a command or a sub-agent running in the background.
type tacheFond struct{ id, genre, agent, description string }

func (t tacheFond) String() string {
	nom := t.agent
	if t.genre == "local_bash" {
		nom = "command"
	} else if nom == "" {
		nom = "sub-agent"
	}
	if t.description == "" {
		return nom
	}
	return nom + " (" + courtRelais(t.description, 120) + ")"
}

func lireTachesFond(o map[string]any) []tacheFond {
	var l []tacheFond
	for _, x := range liste(o["tasks"]) {
		if m := dict(x); m != nil {
			var t tacheFond
			t.id, _ = texte(m["task_id"])
			t.genre, _ = texte(m["task_type"])
			t.agent, _ = texte(m["subagent_type"])
			t.description, _ = texte(m["description"])
			l = append(l, t)
		}
	}
	return l
}

// tachesEnFond: what runs in the background now; Claude Code writes the whole list each time it changes.
func tachesEnFond(journal string) []tacheFond {
	var l []tacheFond
	for _, o := range lignesJSON(journal, maxLectureRelais) {
		if o["type"] == "system" && o["subtype"] == "background_tasks_changed" {
			l = lireTachesFond(o)
		}
	}
	return l
}

// finSurRefus: Claude's last turn ended because its connection goes no further (limit reached, no credit, key refused)
// and nothing followed. Without background work Claude Code would have closed; with some it stays, for hours, and the
// pilot can neither switch keys nor wait for the limit's end.
func finSurRefus(journal string, ia *FicheIA) bool {
	var f finsCycle
	for _, o := range lignesJSON(journal, maxLectureRelais) {
		f.ligne(o)
	}
	r, enErreur, _, _, finLog, _ := analyserJournalCycle(journal)
	if f.n == 0 || f.apresLaFin || !enErreur {
		return false
	}
	if ia != nil {
		e := classerErreurIA(ia, texteErreurIA(r, finLog))
		return e == "vide" || e == "refusee"
	}
	return journalQuotaPilote(journal) || reCreditTextePilote.MatchString(r) || reConnTextePilote.MatchString(r)
}

func (p *pilote) refuseAvecFond(journal string, vu *int64, maintenant int64) bool {
	*vu = maintenant
	c := p.connexionActuelle()
	return len(tachesEnFond(journal)) > 0 && finSurRefus(journal, c.IA)
}

func nomsTachesFond(l []tacheFond) string {
	var noms []string
	for _, t := range l {
		noms = append(noms, t.String())
	}
	return strings.Join(noms, ", ")
}

// fichierFinCycle: there while the pilot waits; the file tools' hook reads it (gardeFinCycle).
func fichierFinCycle(etat string) string { return filepath.Join(etat, ".verif", "session-ending") }

// attendFond: the session should end now (since depuis) but something runs in the background: it is left the time
// to finish. clos: the cycle's milestones are committed. The first time, the log says so and Claude is kept from starting anything else.
func (p *pilote) attendFond(journal string, depuis, maintenant int64, clos bool) bool {
	l := tachesEnFond(journal)
	limite := attenteFondMin
	if clos && len(l) > 0 && p.seuleAvance(l) { // avance.go
		limite = finAvance
	}
	if len(l) == 0 || maintenant-depuis >= int64(limite*p.secondsPerMinute) {
		return false
	}
	f := fichierFinCycle(p.etat)
	if !fichierRegulierPilote(f) && !estLien(filepath.Dir(f)) {
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		if os.WriteFile(f, []byte(time.Now().Format("2006-01-02 15:04")+"\n"), 0o644) == nil {
			p.log(fmt.Sprintf("The session ends once its background work is over (%d min at most): %s.", limite, nomsTachesFond(l)))
		}
	}
	return true
}

// gardeFinCycle: the lead of the pilot's session changes nothing more in the project while the pilot waits for its
// background work; the workshop's files (HANDOFF.md, BUGS.md, LOG.md) stay open, and so do the sub-agents'.
func gardeFinCycle(e map[string]any, chemin string) string {
	projet := os.Getenv("PROJECT")
	if projet == "" || !fondOuvert() || e["agent_id"] != nil || !fichierRegulierPilote(fichierFinCycle(filepath.Join(projet, ".athanor"))) ||
		strings.Contains(filepath.ToSlash(chemin), "/.athanor/") {
		return ""
	}
	return "Refused by the pilot: this session is about to end, a fresh one goes on right after it. Start nothing new. Note " +
		"where the work stands in .athanor/HANDOFF.md if a milestone is under way, then end your turn: the pilot only waits for what " +
		"runs in the background. When a report arrives, write what it found in .athanor/BUGS.md (one line each), and end your turn."
}

// bilanFond: for the next session, what was cut with this one, and the reports that came while the pilot was
// waiting (depuis, 0: it did not); "" when there is nothing to say.
func bilanFond(journal string, depuis int64) string {
	noms := map[string]tacheFond{}
	var coupees []tacheFond
	var rapports []string
	for _, o := range lignesJSON(journal, maxLectureRelais) {
		if o["type"] != "system" {
			continue
		}
		switch o["subtype"] {
		case "background_tasks_changed":
			coupees = lireTachesFond(o)
			for _, t := range coupees {
				noms[t.id] = t
			}
		case "task_notification":
			id, _ := texte(o["task_id"])
			quand, _ := texte(o["written_at"])
			le, err := time.Parse(time.RFC3339Nano, quand)
			t, connue := noms[id]
			if depuis == 0 || !connue || err != nil || le.Unix() < depuis {
				continue
			}
			statut, _ := texte(o["status"])
			resume, _ := texte(o["summary"])
			x := "- " + t.String() + ", " + statut + ": " + courtRelais(resume, 3000)
			if f, _ := texte(o["output_file"]); f != "" {
				x += " (whole: `" + f + "`)"
			}
			rapports = append(rapports, x)
		}
	}
	if len(coupees) == 0 && len(rapports) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("### Background work of the previous session\n\n")
	if len(coupees) > 0 {
		b.WriteString("**Stopped before the end**, without a result: what a sub-agent was building may be half written (`git status`). Look at what is there, then launch again what is still needed; a review (`critic`) of a committed milestone is launched again first, in the background.\n\n")
		for _, t := range coupees {
			b.WriteString("- " + t.String() + "\n")
		}
		b.WriteString("\n")
	}
	if len(rapports) > 0 {
		b.WriteString("**Ended at the last moment**: the previous session may not have acted on it. Fix what does not work, unless `.athanor/LOG.md` or `.athanor/BUGS.md` shows it is handled.\n\n" + strings.Join(rapports, "\n") + "\n\n")
	}
	return b.String()
}

// transmettreFond: bilanFond, in the relay's notes when there are some, else for the next cycle's instructions.
func (p *pilote) transmettreFond(journal string, depuis int64) {
	s := bilanFond(journal, depuis)
	if s == "" {
		return
	}
	if l := tachesEnFond(journal); len(l) > 0 {
		p.log("Stopped with the session, the next one is told: " + nomsTachesFond(l) + ".")
	}
	f := filepath.Join(p.prive, "fond.md")
	if r := filepath.Join(p.prive, "relais.md"); fichierRegulierPilote(filepath.Join(p.prive, "cycle_relais")) {
		b, _ := os.ReadFile(r)
		f, s = r, string(b)+s
	}
	_ = os.WriteFile(f, []byte(s), 0o644)
}
