package main

// The notes along the way ("- 2026-12-24 10h12 : …" under REQUEST.md's notes heading) followed one by one: waiting
// (Claude has not read it), being read, then read with what it changed in the plan. REQUEST.md stays the only
// place a note lives; .athanor/notes.json (this computer's, never shared) only holds what became of each one.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Remarque: a note as the pages show it.
type Remarque struct {
	ID    string `json:"id"`
	Date  string `json:"date,omitempty"`
	Texte string `json:"texte"`
	Etat  string `json:"etat"`           // "attente", "lecture", "lue"
	Auto  bool   `json:"auto,omitempty"` // written by Athanor (noterVersions)
	noteLue
}

// noteLue: what a cycle did with a note.
type noteLue struct {
	Cycle  int      `json:"cycle,omitempty"`
	Effet  string   `json:"effet,omitempty"`  // "ajout", "adapte", "inchange", "cadrage"; "" when it is not known
	Jalons []string `json:"jalons,omitempty"` // the milestones added
	Avec   int      `json:"avec,omitempty"`   // the other notes read at the same time: what changed is theirs too
}

type noteSuivie struct {
	Ajoutee int64  `json:"ajoutee,omitempty"` // unix time
	Etat    string `json:"etat,omitempty"`    // "" (waiting), "lecture", "lue"
	Vue     bool   `json:"vue,omitempty"`     // a cycle ran with it, even cut short
	noteLue
}

type registreNotes struct {
	Notes    map[string]noteSuivie `json:"notes"`
	Retirees []string              `json:"retirees,omitempty"` // withdrawn after Claude may have read them: the pilot tells it
	Section  string                `json:"section,omitempty"`  // the heading AjouterRemarque had to create, as written
}

var (
	reDebutNote  = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2} \d{1,2}h\d{2}) : `)
	rePieceNote  = regexp.MustCompile("^\\.athanor/attachments/request/[^/\\\\`\\n]+$")
	rePiecesNote = regexp.MustCompile("`\\.athanor/(attachments/request/[^/\\\\`\\n]+)`")

	errNoteInconnue = errors.New("This note is no longer in the request.")
	errNoteDejaLue  = errors.New("Claude has read this note meanwhile.")
)

// noteDemande: a note in REQUEST.md, s[debut:fin] with its line ending.
type noteDemande struct {
	id, date, texte string
	debut, fin      int
}

// notesDemande: the notes of REQUEST.md, in the file's order (the newest first).
func notesDemande(s string) []noteDemande {
	i := -1
	for _, m := range marqueursRemarques() {
		if k := strings.Index(s, m); k >= 0 {
			i = k
			break
		}
	}
	if i < 0 {
		return nil
	}
	var notes []noteDemande
	suite := false // the line before belongs to a note: this one may go on with it (typed by hand)
	for pos, tete := i, true; pos < len(s); tete = false {
		fin := len(s)
		if k := strings.Index(s[pos:], "\n"); k >= 0 {
			fin = pos + k + 1
		}
		l := strings.TrimSpace(s[pos:fin])
		switch {
		case tete:
		case strings.HasPrefix(l, "# "), strings.HasPrefix(l, "## "):
			pos = len(s)
			continue
		case strings.HasPrefix(s[pos:fin], "- "):
			notes = append(notes, noteDemande{debut: pos, fin: fin})
			suite = true
		case l != "" && suite:
			notes[len(notes)-1].fin = fin
		default:
			suite = false
		}
		pos = fin
	}
	for k := range notes {
		n := &notes[k]
		brut := strings.TrimSpace(strings.ReplaceAll(s[n.debut:n.fin], "\r", ""))
		h := sha256.Sum256([]byte(brut))
		n.id = hex.EncodeToString(h[:8])
		n.texte = strings.TrimSpace(strings.TrimPrefix(brut, "- "))
		if m := reDebutNote.FindStringSubmatch(n.texte); m != nil {
			n.date, n.texte = m[1], strings.TrimSpace(n.texte[len(m[0]):])
		}
	}
	return notes
}

func fichierNotes(p Projet) string { return filepath.Join(p.Atelier(), "notes.json") }

// lireRegistreNotes: without a record yet, the notes of a project that has its plan were read long ago.
func lireRegistreNotes(p Projet, notes []noteDemande) registreNotes {
	var reg registreNotes
	if b, err := lireAtelier(p, "notes.json", 4<<20); err == nil && json.Unmarshal(b, &reg) == nil && reg.Notes != nil {
		return reg
	}
	reg = registreNotes{Notes: map[string]noteSuivie{}}
	if existe(p.Plan()) {
		for _, n := range notes {
			reg.Notes[n.id] = noteSuivie{Etat: "lue"}
		}
	}
	return reg
}

// avecNotes: f on REQUEST.md and the record, the app and the pilot one at a time; what f changed is written.
func avecNotes(p Projet, f func(demande string, notes []noteDemande, reg *registreNotes) (string, error)) error {
	liberer, err := verrouillerFichier(filepath.Join(p.Atelier(), ".notes.lock"))
	if err != nil {
		return err
	}
	defer liberer()
	b, err := os.ReadFile(p.Demande())
	if err != nil && !os.IsNotExist(err) {
		return err // never written over when it could not be read
	}
	demande := string(b)
	notes := notesDemande(demande)
	reg := lireRegistreNotes(p, notes)
	nouvelle, err := f(demande, notes, &reg)
	if err != nil {
		return err
	}
	if nouvelle != demande {
		if err := ecrireSur(p.Demande(), []byte(nouvelle)); err != nil {
			return err
		}
		notes = notesDemande(nouvelle)
	}
	for id := range reg.Notes { // a note no longer in the request leaves the record too
		if !slices.ContainsFunc(notes, func(n noteDemande) bool { return n.id == id }) {
			delete(reg.Notes, id)
		}
	}
	return ecrireJSONFichier(fichierNotes(p), reg, 0o644)
}

// AjouterRemarque adds a timestamped note in the notes section of REQUEST.md
// (created if absent, in the current language; every variant of the heading is recognised).
func (p Projet) AjouterRemarque(texte, marque, aide string) error {
	return avecNotes(p, func(s string, notes []noteDemande, reg *registreNotes) (string, error) {
		ligne := ligneNote(DateCourte(), texte)
		id := notesDemande(marque + "\n" + ligne)
		if len(id) == 1 {
			if slices.ContainsFunc(notes, func(n noteDemande) bool { return n.id == id[0].id }) {
				return s, nil // the same note sent twice within the minute (a double tap)
			}
			reg.Notes[id[0].id] = noteSuivie{Ajoutee: time.Now().Unix()}
		}
		i := -1
		for _, m := range marqueursRemarques() {
			if k := strings.Index(s, m); k >= 0 {
				i = k
				break
			}
		}
		if i < 0 {
			reg.Section = "\n\n" + marque + "\n" + aide + "\n\n"
			return s + reg.Section + ligne, nil
		}
		if !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		pos := i + strings.Index(s[i:], "\n") + 1
		for pos < len(s) { // skip the help line in parentheses and the blank line after it
			fin := strings.Index(s[pos:], "\n")
			l := strings.TrimSpace(s[pos : pos+fin])
			if !strings.HasPrefix(l, "(") && l != "" {
				break
			}
			pos += fin + 1
		}
		return s[:pos] + ligne + s[pos:], nil
	})
}

func ligneNote(date, texte string) string {
	if date != "" {
		date += " : "
	}
	return "- " + date + strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(texte), "\r", ""), "\n", " ") + "\n"
}

// noteEnLecture: the cycle under way is the one that reads it.
func noteEnLecture(p Projet, n noteSuivie) bool {
	if n.Etat != "lecture" {
		return false
	}
	e, ok := p.LireEtat()
	return ok && e.Phase == "travail" && int(e.Cycle) == n.Cycle && p.PiloteActif()
}

// noteConnueDeClaude: Claude may know the note (it was read, a cycle ran since it was written, or the pilot copied
// it into the plan of a project it reopened): withdrawn, it has to be told.
func noteConnueDeClaude(p Projet, n noteDemande, suivi noteSuivie) bool {
	if suivi.Vue || suivi.Etat != "" {
		return true
	}
	if plan, err := os.ReadFile(p.Plan()); err == nil && strings.Contains(string(plan), string([]rune(n.texte)[:min(100, len([]rune(n.texte)))])) {
		return true
	}
	for _, f := range p.JournauxCycle() {
		if st, err := os.Stat(f); err == nil && st.ModTime().Unix() >= suivi.Ajoutee {
			return true
		}
	}
	return false
}

// changerRemarque: the note withdrawn (nouveau ""), or its text replaced as long as Claude has not read it.
// confirme: the owner knows that Claude has read it. connue: Claude is told at its next cycle.
func (p Projet) changerRemarque(id, nouveau string, confirme bool) (connue bool, err error) {
	var retiree noteDemande
	var reste, section string
	err = avecNotes(p, func(s string, notes []noteDemande, reg *registreNotes) (string, error) {
		k := slices.IndexFunc(notes, func(n noteDemande) bool { return n.id == id })
		if k < 0 {
			return s, errNoteInconnue
		}
		n, suivi := notes[k], reg.Notes[id]
		if (suivi.Etat == "lue" || noteEnLecture(p, suivi)) && !confirme {
			return s, errNoteDejaLue
		}
		ligne := ""
		if nouveau != "" {
			ligne = ligneNote(n.date, nouveau)
			if ligne == s[n.debut:n.fin] {
				return s, nil
			}
		}
		connue = noteConnueDeClaude(p, n, suivi)
		if connue {
			reg.Retirees = append(reg.Retirees, court(n.texte, 2000))
			p.noterLog("REQUEST.md: note withdrawn by the user: " + court(n.texte, 200))
		}
		retiree = n
		reste = s[:n.debut] + ligne + s[n.fin:]
		if ligne != "" {
			for _, x := range notesDemande(reste) {
				if x.debut == n.debut {
					reg.Notes[x.id] = noteSuivie{Ajoutee: time.Now().Unix()}
				}
			}
		} else if reg.Section != "" && len(notes) == 1 && strings.HasSuffix(reste, reg.Section) {
			section, reg.Section = reg.Section, ""
			reste = strings.TrimSuffix(reste, section) // as before the note: nothing changed for the pilot
		}
		return reste, nil
	})
	if err != nil || retiree.id == "" {
		return connue, err
	}
	if nouveau == "" {
		oublierNoteLivree(p, id, section)
	}
	if !connue {
		retirerPiecesNote(p, retiree.texte, reste)
	}
	return connue, nil
}

// oublierNoteLivree: a note withdrawn from a delivered project does not reopen it (livraison.go compares REQUEST.md
// with the copy kept at the delivery): it leaves that copy too, with the notes' heading when that one left as well.
func oublierNoteLivree(p Projet, id, section string) {
	copie := lireTexteLivraison(copieDemandeLivree(p.Atelier()))
	var e empreinteLivraison
	lireJSONFichier(fichierLivraison(p.Atelier()), &e)
	if copie == "" || e.Demande != hacherTexte(copie) {
		return
	}
	apres := copie
	for _, n := range notesDemande(copie) {
		if n.id == id {
			apres = copie[:n.debut] + copie[n.fin:]
			break
		}
	}
	if section != "" {
		apres = strings.TrimSuffix(apres, section)
	}
	if apres == copie || ecrireAtomique(copieDemandeLivree(p.Atelier()), []byte(apres), 0o644) != nil {
		return
	}
	e.Demande = hacherTexte(apres)
	b, _ := json.Marshal(e)
	_ = ecrireAtomique(fichierLivraison(p.Atelier()), b, 0o644)
}

// retirerPiecesNote: the files attached to a note Claude never saw go with it, unless the request still names them.
func retirerPiecesNote(p Projet, texte, demande string) {
	r, err := ouvrirAtelier(p)
	if err != nil {
		return
	}
	defer r.Close()
	for _, m := range rePiecesNote.FindAllStringSubmatch(texte, -1) {
		if !strings.Contains(demande, m[1]) {
			_ = r.Remove(m[1])
		}
	}
}

// remarquesDe: the notes of the request with what became of each.
func (p Projet) remarquesDe(demande string) []Remarque {
	notes := notesDemande(demande)
	l := make([]Remarque, 0, len(notes))
	if len(notes) == 0 {
		return l
	}
	reg := lireRegistreNotes(p, notes)
	for _, n := range notes {
		s := reg.Notes[n.id]
		r := Remarque{ID: n.id, Date: n.date, Texte: n.texte, Etat: "attente", Auto: noteVersions(n.texte)}
		if s.Etat == "lue" || noteEnLecture(p, s) {
			r.Etat, r.noteLue = s.Etat, s.noteLue
		}
		l = append(l, r)
	}
	return l
}

// notesNonLues: the texts of the notes no cycle has taken in.
func notesNonLues(p Projet) []string {
	var l []string
	for _, r := range p.remarquesDe(lireTexteLivraison(p.Demande())) {
		if r.Etat != "lue" {
			l = append(l, court(r.Texte, 400))
		}
	}
	return l
}

// remarquesDuPlan: those the plan shows: not read yet, or with a milestone they added still to do.
func remarquesDuPlan(l []Remarque, plan []Jalon) []Remarque {
	var v []Remarque
	for _, r := range l {
		if r.Etat != "lue" || slices.ContainsFunc(plan, func(j Jalon) bool { return !j.Fait && j.ID != "" && slices.Contains(r.Jalons, j.ID) }) {
			if r.Etat == "lue" {
				r.Texte = court(r.Texte, 300)
			}
			v = append(v, r)
		}
	}
	return v
}

// ----------------------------------------------------------------------------- the pilot

// suivreNotes: before a cycle, whether a note still waits for Claude, and those withdrawn after it knew them (handed
// over once). inchangee: REQUEST.md is as the pilot last saw it.
func (p *pilote) suivreNotes(inchangee bool) (attendues bool, retirees []string) {
	lues := inchangee && p.planPret() && !fichierRegulierPilote(filepath.Join(p.etat, "REQUEST_CHANGED"))
	err := avecNotes(Projet{Dossier: p.projet}, func(s string, notes []noteDemande, reg *registreNotes) (string, error) {
		retirees, reg.Retirees = reg.Retirees, nil
		for _, n := range notes {
			x := reg.Notes[n.id]
			if x.Etat == "lue" {
				continue
			}
			if lues { // taken in by a cycle this pilot did not see end (stopped meanwhile, an older version)
				x.Etat = "lue"
				reg.Notes[n.id] = x
			} else {
				attendues = true
			}
		}
		return s, nil
	})
	if err != nil {
		return attendues, nil // still in the record: handed over next time
	}
	return attendues, retirees
}

// commencerNotes: the cycle that starts reads the notes that wait (the framing reads the whole request).
func (p *pilote) commencerNotes(cadrage bool) {
	p.notesLues = nil
	if !cadrage && !fichierRegulierPilote(filepath.Join(p.etat, "REQUEST_CHANGED")) {
		return
	}
	p.notesCadrage = cadrage
	p.notesPlan = lireTexteLivraison(filepath.Join(p.etat, "PLAN.md"))
	_ = avecNotes(Projet{Dossier: p.projet}, func(s string, notes []noteDemande, reg *registreNotes) (string, error) {
		for _, n := range notes {
			if x := reg.Notes[n.id]; x.Etat != "lue" {
				x.Etat, x.Vue, x.noteLue = "lecture", true, noteLue{Cycle: p.cycle}
				reg.Notes[n.id] = x
				p.notesLues = append(p.notesLues, n.id)
			}
		}
		return s, nil
	})
}

// conclureNotes: Claude deletes REQUEST_CHANGED once the plan is adapted: looked at during the cycle, so that what
// the cycle itself changes in the plan afterwards is never taken for the notes'. fin: the cycle is over.
func (p *pilote) conclureNotes(fin bool) {
	if len(p.notesLues) == 0 || p.notesCadrage && !fin {
		return
	}
	lue := !fichierRegulierPilote(filepath.Join(p.etat, "REQUEST_CHANGED"))
	r := noteLue{Cycle: p.cycle, Avec: len(p.notesLues) - 1}
	if p.notesCadrage {
		lue, r.Effet = p.planPret(), "cadrage"
	} else if lue {
		r.Effet, r.Jalons = effetNotes(p.notesPlan, lireTexteLivraison(filepath.Join(p.etat, "PLAN.md")))
	}
	if !lue && !fin {
		return
	}
	lue = lue || p.estTermine() // delivered with the note in the request: read, though the flag was left
	ids := p.notesLues
	p.notesLues = nil
	_ = avecNotes(Projet{Dossier: p.projet}, func(s string, notes []noteDemande, reg *registreNotes) (string, error) {
		if lue && p.notesCadrage { // a new plan: its milestones are not those of the notes read before
			for id, x := range reg.Notes {
				x.Jalons = nil
				reg.Notes[id] = x
			}
		}
		for _, id := range ids {
			x, ok := reg.Notes[id]
			if !ok {
				continue // withdrawn meanwhile
			}
			x.Etat, x.noteLue = "", noteLue{} // the cycle was cut before the plan was adapted: it waits again
			if lue {
				x.Etat, x.noteLue = "lue", r
			}
			reg.Notes[id] = x
		}
		return s, nil
	})
	if lue {
		quoi := map[string]string{"": "the project was delivered with them", "ajout": strings.Join(r.Jalons, ", ") + " added to the plan", "adapte": "the plan was adapted", "inchange": "the plan stays as it is", "cadrage": "the plan was written with them"}[r.Effet]
		p.log(fmt.Sprintf("Notes read by Claude: %d (%s).", len(ids), quoi))
	}
}

// effetNotes: what changed between two states of the plan, its ticks left out, and the milestones added. Those that
// come from splitting a milestone or detailing a stage are the plan's own: only "adapted".
func effetNotes(avant, apres string) (string, []string) {
	type jalonPlan struct{ id, texte string }
	lire := func(s string, garder func(blocPlan) bool) (l []jalonPlan) {
		for _, b := range decouperPlan(s) {
			if b.jalon && garder(b) {
				l = append(l, jalonPlan{b.id, b.lignes[0][6:] + "\n" + strings.Join(b.lignes[1:], "\n")})
			}
		}
		return l
	}
	faits, connus := map[string]bool{}, map[string]bool{}
	for _, b := range decouperPlan(avant) {
		if b.jalon && b.id != "" {
			connus[b.id] = true
			faits[b.id] = b.fait
		}
	}
	restants := lire(avant, func(b blocPlan) bool { return !b.fait })
	suivants := lire(apres, func(b blocPlan) bool { return !faits[b.id] && (b.id != "" || !b.fait) })
	present := map[string]bool{}
	for _, j := range suivants {
		present[j.id] = true
	}
	var jalons []string
	for _, j := range suivants {
		if j.id == "" || connus[j.id] || slices.Contains(jalons, j.id) || len(jalons) == 20 {
			continue
		}
		issu := slices.ContainsFunc(restants, func(v jalonPlan) bool {
			if v.id == "" || present[v.id] {
				return false
			}
			suite, ok := strings.CutPrefix(j.id, v.id)
			return v.id[0] == 'S' || ok && !unicode.IsDigit(rune(suite[0]))
		})
		if !issu {
			jalons = append(jalons, j.id)
		}
	}
	switch {
	case len(jalons) > 0:
		return "ajout", jalons
	case !slices.Equal(restants, suivants):
		return "adapte", nil
	}
	return "inchange", nil
}

// ----------------------------------------------------------------------------- the pages

// apiChangerRemarque: PUT /api/remarque/{id} {texte} changes a note Claude has not read; DELETE withdraws one
// (?confirme=1: Claude has read it, and the owner was told so).
func (s *Serveur) apiChangerRemarque(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Texte string `json:"texte"`
	}
	if r.Method == http.MethodPut {
		if err := lireCorps(r, &c); err != nil || strings.TrimSpace(c.Texte) == "" {
			s.erreur(w, http.StatusBadRequest, "Missing text")
			return
		}
	}
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	connue, err := p.changerRemarque(r.PathValue("id"), strings.TrimSpace(c.Texte), r.Method == http.MethodDelete && r.URL.Query().Get("confirme") == "1")
	switch {
	case errors.Is(err, errNoteInconnue):
		s.erreur(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errNoteDejaLue):
		s.erreur(w, http.StatusConflict, err.Error())
	case err != nil:
		s.erreur(w, http.StatusInternalServerError, err.Error())
	case r.Method == http.MethodPut:
		s.msg(w, "Note changed.")
	case connue:
		s.msg(w, "Note removed: Claude is told at its next cycle.")
	default:
		s.msg(w, "Note removed.")
	}
}
