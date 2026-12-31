package main

// The computer shared by linked projects. One of them keeps it for a check that fails when the others test at the same
// time (groupe_message, genre reserve). Seen on three projects: each one's full check took 26 to 63 minutes, and the
// two others, their milestone built, waited for their turn with nothing to do. So the others go on: the quick check
// closes their milestone, and the full one, owed, is asked as soon as the computer is free. Four milestones at most
// are closed that way, never the last one, a stage's end nor what is sensitive. And the computer is given back by
// itself once the check it was kept for has passed.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	fichierOrdinateur = dossierGroupe + "/computer.json" // in .athanor, only while another project keeps the computer
	fichierCheckDu    = "full-check-owed.json"           // in .athanor/.verif: the milestones closed without it
	fichierOrdiDit    = "computer-told"                  // in .athanor/.verif: the reservation the lead was told about
	fichierCheckRemis = "full-check-may-wait"            // in .athanor/.verif: written by the pilot for a cycle whose full check may be put off
	maxChecksDus      = 4
)

// ordinateurPris: the project that keeps the computer from the one whose workshop is etat, nil when it is free.
func ordinateurPris(etat string) *ReserveGroupe {
	var r ReserveGroupe
	b, err := lireBorne(filepath.Join(etat, filepath.FromSlash(fichierOrdinateur)), 16<<10)
	if err != nil || json.Unmarshal(b, &r) != nil || r.Projet == "" || time.Now().After(r.Fin) || time.Until(r.Fin) > dureeReserve+time.Minute {
		return nil
	}
	return &r
}

func enProjetLie(etat string) bool {
	return fichierRegulierPilote(filepath.Join(etat, dossierGroupe, "GROUP.md"))
}

// checkDu: the milestones closed by the quick check alone because another project kept the computer, since Depuis.
type checkDu struct {
	Depuis int64    `json:"depuis"`
	Jalons []string `json:"jalons"`
}

// lireCheckDu: fini, when the last full check ended: one that ended since has covered them.
func lireCheckDu(etat string, fini int64) checkDu {
	var d checkDu
	b, err := lireBorne(filepath.Join(etat, ".verif", fichierCheckDu), 16<<10)
	if err != nil || json.Unmarshal(b, &d) != nil || fini > d.Depuis {
		return checkDu{}
	}
	return d
}

func noterCheckDu(etat string, fini int64, ids ...string) {
	d, dossier := lireCheckDu(etat, fini), filepath.Join(etat, ".verif")
	if len(d.Jalons) == 0 {
		d.Depuis = time.Now().Unix()
	}
	for _, id := range ids {
		if id != "" && !slices.Contains(d.Jalons, id) {
			d.Jalons = append(d.Jalons, id)
		}
	}
	if estLien(etat) || estLien(dossier) {
		return
	}
	_ = os.MkdirAll(dossier, 0o755)
	b, _ := json.Marshal(d)
	_ = publierFichier(filepath.Join(dossier, fichierCheckDu), b)
}

// placesCheckDu: how many milestones may still be closed without the full check of c while another project keeps the
// computer. 0: it is waited for (a short check, a stage's end, the last milestone, a check that is owed already).
func placesCheckDu(etat string, plan []byte, c cadenceCheck) int {
	ouverts := reJalonOuvertPilote.FindAllSubmatch(plan, 2)
	if !c.espace || len(ouverts) < 2 || reEtapePlan.Match(ouverts[0][1]) ||
		fichierRegulierPilote(filepath.Join(etat, "RECHECK")) || fichierRegulierPilote(filepath.Join(etat, "REVERIFY")) {
		return 0
	}
	d := lireCheckDu(etat, c.fini.Unix())
	n := maxChecksDus - len(d.Jalons)
	if n <= 0 && slices.Contains(d.Jalons, idAvance(ouverts[0][1])) {
		return 1 // the one under way is counted already
	}
	return max(n, 0)
}

// permettreReport: whether the hooks may put off the full check of the cycle that starts: the modes with checks of
// their own (fast, parallel, automation) never do.
func permettreReport(etat string, oui bool) {
	f := filepath.Join(etat, ".verif", fichierCheckRemis)
	if !oui || estLien(etat) || estLien(filepath.Dir(f)) {
		_ = os.Remove(f)
		return
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	_ = os.WriteFile(f, []byte("1\n"), 0o644)
}

// reportPermis: this milestone may be closed without its full check, now.
func reportPermis(etat string, plan []byte, c cadenceCheck) bool {
	return fichierRegulierPilote(filepath.Join(etat, ".verif", fichierCheckRemis)) && placesCheckDu(etat, plan, c) > 0
}

const sensibles = "accounts and permissions, payments, the user's data and its migrations, deletion, security"

// attendreOrdinateur: the command that ends when the computer is free.
const attendreOrdinateur = "timeout 3700 bash -c 'while [ -f .athanor/" + fichierOrdinateur + " ]; do sleep 10; done'"

// phraseOrdinateur: what the goal of a linked project's cycle says besides (butJalonSerie, butChaine, butAvecZone).
func phraseOrdinateur(places int) string {
	s := " A milestone set aside for another linked project (groupe_message, genre bloque) is replaced by the next unticked one that does not need it."
	if places > 0 {
		s += " When the pilot refuses the full check because another linked project keeps the computer, bash .athanor/check.sh quick on what was built takes its place here, except for what is sensitive (" + sensibles + "); a test zone then stays open for a later cycle."
	}
	return s
}

// refusOrdinateur: the full check asked while another project keeps the computer; "" when it is free.
func refusOrdinateur(etat string) string {
	r, c := ordinateurPris(etat), cadenceCheckComplet(etat, time.Now())
	if r == nil || !c.espace { // a check of less than a minute disturbs nobody
		return ""
	}
	plan, _ := lireBorne(filepath.Join(etat, "PLAN.md"), 4<<20)
	plan = planLibre(etat, plan)
	tete := fmt.Sprintf("Refused by the pilot: the linked project %s keeps the computer until %s at the latest, and a full check now would fail or make its own fail. ", r.Projet, r.Fin.Local().Format("15:04"))
	attente := "run `" + attendreOrdinateur + "` with run_in_background: true (it ends when the computer is free), have the next milestone begun ahead meanwhile when your instructions offer it, then run this check again."
	if !reportPermis(etat, plan, c) {
		return tete + "This one cannot be put off: " + attente
	}
	if m := reJalonOuvertPilote.FindSubmatch(plan); m != nil {
		noterCheckDu(etat, c.fini.Unix(), idAvance(m[1]))
	}
	return tete + "Do not wait for it: run `bash .athanor/check.sh quick <pattern>` on what the milestone built and on what it may have broken, see its CHECK: PASSED, then tick, log (\"full check owed\"), commit and go on. " +
		"The pilot asks for the full check as soon as the computer is free, and it covers everything built meanwhile. Only a milestone that touches something sensitive (" + sensibles + ") waits for it: " + attente
}

// attenteOrdinateur: the lead is about to wait while another project keeps the computer: told once for each time it is
// kept, whatever it waits for.
func attenteOrdinateur(e map[string]any) string {
	projet := os.Getenv("PROJECT")
	if projet == "" || e["agent_id"] != nil {
		return ""
	}
	etat := filepath.Join(projet, ".athanor")
	r := ordinateurPris(etat)
	f := filepath.Join(etat, ".verif", fichierOrdiDit)
	if r == nil || estLien(filepath.Dir(f)) || fichierRegulierPilote(fichierFinCycle(etat)) {
		return ""
	}
	cle := r.Projet + " " + r.Fin.UTC().Format(time.RFC3339)
	plan, _ := lireBorne(filepath.Join(etat, "PLAN.md"), 4<<20)
	if lireTexteCourt(f) == cle || !reportPermis(etat, planLibre(etat, plan), cadenceCheckComplet(etat, time.Now())) {
		return ""
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	if os.WriteFile(f, []byte(cle+"\n"), 0o644) != nil {
		return ""
	}
	return fmt.Sprintf("Do not wait for the computer that %s keeps (until %s at the latest). If only its full check is missing for this milestone: run `bash .athanor/check.sh quick <pattern>` on what it built, "+
		"see its CHECK: PASSED, then tick, log (\"full check owed\"), commit and go on. The pilot asks for the full check once the computer is free. Wait only for a milestone that touches something sensitive (%s), "+
		"or for something else than the computer (a test of yours already running, a sub-agent): then just do again what you were doing. (Said once.)", r.Projet, r.Fin.Local().Format("15:04"), sensibles)
}

// consignePris: the line of "Where things stand" of a cycle whose full check was due while another project keeps the
// computer.
func (c cadenceCheck) consignePris() string {
	return fmt.Sprintf("- **Full check: owed, not asked in this cycle.** The linked project %s keeps the computer until %s at the latest. Do not wait for it: `bash .athanor/check.sh quick <pattern>`, on what the milestone built and on what it may have broken, takes the place of the full check of \"Start and end of each cycle\": see its `CHECK: PASSED`, then tick, log (\"full check owed\") and commit. The pilot asks for the full check as soon as the computer is free, and it covers everything built meanwhile. **What is sensitive waits for it** (%s): close such a milestone only after its full check, `%s` in the background tells you when the computer is free.\n",
		c.pris.Projet, c.pris.Fin.Local().Format("15:04"), sensibles, attendreOrdinateur)
}

// ecrireOrdinateur: each linked project knows at once who keeps the computer.
func (s *Serveur) ecrireOrdinateur(g *Groupe) {
	reserve := g.reservePar()
	for _, p := range g.Projets {
		pr, ok := s.projetLocalChat(p.Nom)
		if p.Etat != "lie" || !ok || !pr.Existe() {
			continue
		}
		r, err := ouvrirAtelier(pr)
		if err != nil {
			continue
		}
		if reserve == nil || strings.EqualFold(reserve.Projet, p.Nom) {
			err = r.Remove(fichierOrdinateur)
		} else if err = r.MkdirAll(dossierGroupe, 0o755); err == nil {
			b, _ := json.Marshal(reserve)
			err = ecrireSiChange(r, fichierOrdinateur, string(b))
		}
		r.Close()
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "multi-project computer:", pr.Nom+":", err)
		}
	}
}

// reserveFinie: the check the computer was kept for has passed, or the project that keeps it is no longer at work.
func (s *Serveur) reserveFinie(g *Groupe) bool {
	r := g.reservePar()
	if r == nil {
		return false
	}
	debut := r.Debut
	if debut.IsZero() { // kept by an earlier version
		debut = r.Fin.Add(-dureeReserve)
	}
	pr, ok := s.projetLocalChat(r.Projet)
	if !ok || g.projet(r.Projet) == nil || !pr.PiloteActif() && time.Since(debut) > graceDemarre {
		return true
	}
	var c passageCheck
	b, err := lireBorne(filepath.Join(pr.Atelier(), ".verif", "athanor-full-check.json"), 64<<10)
	return err == nil && json.Unmarshal(b, &c) == nil && c.Debut >= debut.Unix() && checkPasse(c)
}

// suivreOrdinateur: one step: the computer given back when it can be, and every project told.
func (s *Serveur) suivreOrdinateur(m Mission) Mission {
	if s.reserveFinie(m.Groupe) {
		fin := m.Groupe.Reserve.Fin
		if n, err := modifierGroupe(m.ID, func(m *Mission) error {
			if r := m.Groupe.Reserve; r == nil || !r.Fin.Equal(fin) {
				return errRienAFaire
			}
			m.Groupe.Reserve = nil
			return nil
		}); err == nil {
			m = n
		}
	}
	s.ecrireOrdinateur(m.Groupe)
	return m
}
