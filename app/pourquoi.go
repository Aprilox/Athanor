package main

// Why a project's pilot is not working (3.3.4), as the app reads it: the day's phases (.athanor/logs/phases.tsv,
// written by the pilot: pourquoi_pilote.go) and a pilot gone without a stop (the PC off, a crash), which the
// owner must start again.

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PhaseJour: a phase of the pilot today, from Debut (local time, as the page reads it).
type PhaseJour struct {
	Debut  string         `json:"debut"`
	Phase  string         `json:"phase"`
	Raison *MessageMoteur `json:"raison,omitempty"`
}

const formatJour = "2006-01-02T15:04:05"

// journeeProjet: today's phases of p's pilot, oldest first: the one it was in at midnight, from 00:00, then each
// change. A pilot gone without saying so ends with "arrete" at its last heartbeat (pilot.pid).
func journeeProjet(p Projet, maintenant time.Time) []PhaseJour {
	minuit := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, maintenant.Location())
	var out []PhaseJour
	var veille *PhaseJour
	for _, l := range QueueFichier(fichierPhases(p.Atelier()), 3000) {
		ch := strings.SplitN(strings.TrimRight(l, "\r"), "\t", 3)
		if len(ch) < 2 || ch[1] == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, ch[0])
		if err != nil {
			continue
		}
		x := PhaseJour{Debut: t.In(maintenant.Location()).Format(formatJour), Phase: ch[1]}
		if len(ch) == 3 && ch[2] != "" {
			var m MessageMoteur
			if json.Unmarshal([]byte(ch[2]), &m) == nil {
				x.Raison = &m
			}
		}
		if t.Before(minuit) {
			veille = &x
			continue
		}
		out = append(out, x)
	}
	if veille != nil {
		veille.Debut = minuit.Format(formatJour)
		out = append([]PhaseJour{*veille}, out...)
	}
	if n := len(out); n > 0 && !p.PiloteActif() && !phaseFinale(out[n-1].Phase) {
		fin := maintenant
		if st, err := os.Stat(filepath.Join(p.Atelier(), "pilot.pid")); err == nil && st.ModTime().Before(maintenant) {
			fin = st.ModTime()
		}
		if !fin.Before(minuit) {
			out = append(out, PhaseJour{Debut: fin.Format(formatJour), Phase: "arrete"})
		}
	}
	return out
}

// AttenteQuota: a time the pilot waited for its quota to start again (RFC 3339).
type AttenteQuota struct {
	Debut string `json:"debut"`
	Fin   string `json:"fin"`
}

// attentesQuota (3.4.1): the pilot's waits for the quota reset in phases.tsv (weeks of changes), oldest first, for
// the Progress chart, which draws them in orange; one still going is left out (the chart stops at the last cycle).
func attentesQuota(p Projet) []AttenteQuota {
	var out []AttenteQuota
	debut := ""
	for _, l := range QueueFichier(fichierPhases(p.Atelier()), 3000) {
		ch := strings.SplitN(strings.TrimRight(l, "\r"), "\t", 3)
		if len(ch) < 2 || ch[1] == "" {
			continue
		}
		if _, err := time.Parse(time.RFC3339, ch[0]); err != nil {
			continue
		}
		if ch[1] == "quota" && debut == "" {
			debut = ch[0]
		} else if ch[1] != "quota" && debut != "" { // a new line in "quota" (its reason changed) is the same wait
			out = append(out, AttenteQuota{Debut: debut, Fin: ch[0]})
			debut = ""
		}
	}
	return out
}

// phaseFinale: the pilot wrote it before it ended (stopped, or the project finished).
func phaseFinale(phase string) bool { return phase == "arrete" || phase == "termine" }

// arretImprevu: p's pilot is gone without a stop of its own nor of the owner's (its last phase was a working one):
// the PC switched off, a crash. Start picks it up.
func arretImprevu(actif bool, e Etat, lu bool, arret string) bool {
	return !actif && lu && e.Maj != "" && e.Phase != "" && !phaseFinale(e.Phase) && arret == ""
}

// derniereLignePilote: the last line of p's pilot.log (its last 8 KB read), what it said before it went.
func derniereLignePilote(p Projet) string {
	f, err := os.Open(p.PiloteLog())
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 8<<10 {
		_, _ = f.Seek(st.Size()-8<<10, io.SeekStart)
	}
	b, _ := io.ReadAll(f)
	lignes := strings.Split(strings.TrimRight(string(b), "\r\n"), "\n")
	return limiter(strings.TrimRight(lignes[len(lignes)-1], "\r"), 300)
}
