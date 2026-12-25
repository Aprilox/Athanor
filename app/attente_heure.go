package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// 4.0.8: a milestone that must wait for a date (a usage limit, a service that opens tomorrow) made the pilot run empty
// cycles, and a limit written in the plan outlived the key it was about: a project's own programs (`claude -p`) use the
// pilot's key, so another key is a reason to try again.

const (
	fichierAttenteHeure = "WAITING_UNTIL" // .athanor/: `athanor todo wait --until`, a Unix time
	maxAttenteHeure     = 8 * 24 * time.Hour
)

// todoAttendreHeure: `athanor todo wait --until TIME`: the pilot pauses after this cycle, until then.
func todoAttendreHeure(projet, quand string) (string, error) {
	f, rep := lireTachesUtil(projet), lireReponsesUtil(projet)
	for _, t := range f.taches {
		if e := etatTacheUtil(t, rep[t.id]); e == "a_verifier" || e == "a_contourner" || e == "a_lire" {
			return "", erreurTache("the user answered tasks: handle them first (athanor todo list)")
		}
	}
	quand = strings.TrimSpace(quand)
	h, err := time.ParseInLocation("2006-01-02 15:04", strings.Replace(quand, "T", " ", 1), time.Local)
	if n, e := strconv.ParseInt(quand, 10, 64); e == nil {
		h, err = time.Unix(n, 0), nil
	}
	switch {
	case err != nil:
		return "", erreurTache(`--until takes this computer's time, "YYYY-MM-DD HH:MM", or a Unix time`)
	case !h.After(time.Now()):
		return "", erreurTache("that time is past: try again what was waiting")
	case time.Until(h) > maxAttenteHeure:
		return "", erreurTache("8 days at most: for longer, ask the user with a task (athanor todo add), then athanor todo wait")
	}
	d, err := dossierAtelierSur(projet)
	if err != nil {
		return "", err
	}
	if err := publierFichier(filepath.Join(d, fichierAttenteHeure), []byte(strconv.FormatInt(h.Unix(), 10)+"\n")); err != nil {
		return "", err
	}
	return "The pilot pauses after this cycle until " + h.Format("2006-01-02 15:04") + " (sooner if the user writes, or if another key takes over). End the cycle now (commit what is done, note it in .athanor/LOG.md).", nil
}

// prendreAttenteHeure: the time Claude asked to wait for in the cycle that ends (0: none, or past); asked once.
func (p *pilote) prendreAttenteHeure() int64 {
	f := filepath.Join(p.etat, fichierAttenteHeure)
	if !fichierRegulierPilote(f) {
		return 0
	}
	h := entier64Pilote(lireTexteCourt(f), 0)
	_ = os.Remove(f)
	if maintenant := time.Now(); h <= maintenant.Unix() || h > maintenant.Add(maxAttenteHeure).Unix() {
		return 0
	}
	return h
}

// attendreHeure: no cycle before h, unless the owner writes or answers, or the connection changes.
func (p *pilote) attendreHeure(h int64) {
	demande := func() string { return lireTexteBrut(filepath.Join(p.etat, "REQUEST.md")) }
	avant := demande() // before anything else: a note written while the wait starts wakes it too
	quand := time.Unix(h, 0).Format("2006-01-02 15:04")
	p.log("Claude has nothing to do before " + quand + ": the pilot waits until then, without using any quota (a note, an answer or another key wakes it).")
	p.attendre("attente", &MessageMoteur{Cle: "Claude has nothing to do before then: no quota is used, and a note, an answer or another key wakes the pilot."})
	p.etatReprise = quand
	p.statut("Waiting until " + quand)
	raison := "the time has come"
	for time.Now().Unix() < h {
		if fichierRegulierPilote(filepath.Join(p.etat, "STOP")) {
			raison = ""
			break
		}
		if p.dormir(10) {
			raison = "the connection changed"
			break
		}
		if _, repondues := p.tachesEtat(); repondues > 0 || demande() != avant {
			raison = "you wrote"
			break
		}
	}
	if raison != "" {
		p.log("Resuming: " + raison + ".")
	}
	p.etatReprise, p.etatPhase = "", "entre_cycles"
}

var reCycleSeul = regexp.MustCompile(`^cycle-(\d{8}-\d{6})-\d+$`)

// noteCleChangee: for Claude, when another key ran this project's cycles less than a week ago (the longest limit): the
// limits it wrote down were that key's. "" else.
func noteCleChangee(dossierLogs string, maintenant time.Time) string {
	cycles := map[string]string{}
	lireJSONFichier(fichierConnexionsCycles(dossierLogs), &cycles)
	cles := slices.DeleteFunc(slices.Sorted(maps.Keys(cycles)), func(k string) bool { return !reCycleSeul.MatchString(k) })
	i := len(cles) - 1
	for i > 0 && cycles[cles[i-1]] == cycles[cles[i]] {
		i--
	}
	if i <= 0 {
		return "" // a single key all along
	}
	depuis, err := time.ParseInLocation("20060102-150405", reCycleSeul.FindStringSubmatch(cles[i])[1], time.Local)
	if err != nil || maintenant.Sub(depuis) > 7*24*time.Hour {
		return ""
	}
	return fmt.Sprintf("\n\n## The key changed\n\nSince %s this project runs on another subscription or API key, and the programs you start (`claude -p` and the like) use it too. A usage limit refused before that was the former key's, even if `.athanor/PLAN.md`, BLOCKERS.md, DECISIONS.md or LOG.md gives a date to wait for: that date no longer holds. If a milestone waits for it, try again once now, on this key, and correct what those files say. Refused again: note the new date, and if nothing else can go on, `athanor todo wait --until \"YYYY-MM-DD HH:MM\"`.\n", depuis.Format("2006-01-02 15:04"))
}
