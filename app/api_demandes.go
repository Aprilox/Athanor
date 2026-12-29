package main

// Requests of a project: the current request, the queue, the notes, the full file.

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

type DemandeFaite struct {
	Fichier string `json:"fichier"`
	Date    string `json:"date"`
	Titre   string `json:"titre"`
	Livree  bool   `json:"livree"` // false: taken into the current request and its plan, not delivered yet
}

var reLivre = regexp.MustCompile(`STATUS: *DONE`)

// projetLivre: same test as the pilot's est_termine (FINAL_REPORT.md with STATUS: DONE).
func projetLivre(p Projet) bool {
	b, err := os.ReadFile(filepath.Join(p.Atelier(), "FINAL_REPORT.md"))
	return err == nil && reLivre.Match(b)
}

// done/<date>-<time>-<NN>-<slug>.md, time as HHMMSS (pilot) or HHMM (older versions), NN = queue position
var reNomFaite = regexp.MustCompile(`^(\d{8})-(\d{6}|\d{4})-(?:\d{1,3}-)?(.+)$`)

// lireDemandeFaite: date and readable title of a request moved to done/. The title is the request's
// "# " heading (written by the app); otherwise the slug of the file name.
func lireDemandeFaite(dossier, nom string) (stamp, date, titre string) {
	n := strings.TrimSuffix(nom, ".md")
	titre = n
	if m := reNomFaite.FindStringSubmatch(n); m != nil {
		heure := m[2]
		stamp = m[1] + heure + strings.Repeat("0", 6-len(heure))
		date = m[1][:4] + "-" + m[1][4:6] + "-" + m[1][6:8] + " " + heure[:2] + "h" + heure[2:4]
		titre = strings.TrimSpace(strings.ReplaceAll(m[3], "-", " "))
	}
	if f, err := os.Open(filepath.Join(dossier, nom)); err == nil {
		buf := make([]byte, 4096)
		k, _ := f.Read(buf)
		f.Close()
		for _, l := range strings.Split(string(buf[:k]), "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "# ") {
				if t := strings.TrimSpace(l[2:]); t != "" {
					titre = t
				}
				break
			}
			if l != "" {
				break // the heading, when there is one, is the first line
			}
		}
	}
	return
}

// demandeVide: nothing but headings and lines in parentheses.
func demandeVide(s string) bool {
	for _, l := range strings.Split(s, "\n") {
		t := strings.TrimSpace(l)
		if t != "" && !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "(") {
			return false
		}
	}
	return true
}

func nomFichierSur(f string) bool {
	return f != "" && !strings.ContainsAny(f, `/\`) && strings.HasSuffix(f, ".md") && !strings.HasPrefix(f, ".")
}

func (s *Serveur) apiDemandes(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	b, _ := os.ReadFile(p.Demande())
	faites := []DemandeFaite{}
	if entrees, err := os.ReadDir(p.DemandesFaites()); err == nil {
		// Moved to done/ = taken into the current request (and its plan). Delivered only if the project
		// is finished now, or if a delivery happened after it was taken.
		livraison := ""
		if b, err := os.ReadFile(filepath.Join(p.DemandesFaites(), ".last-delivery")); err == nil {
			livraison = strings.TrimSpace(string(b))
		}
		fini := projetLivre(p)
		for _, e := range entrees {
			if !nomFichierSur(e.Name()) || e.IsDir() {
				continue
			}
			stamp, date, titre := lireDemandeFaite(p.DemandesFaites(), e.Name())
			livree := fini || (stamp != "" && livraison != "" && stamp < livraison)
			faites = append(faites, DemandeFaite{e.Name(), date, titre, livree})
		}
	}
	att := p.LireFileAttente()
	if att == nil {
		att = []DemandeAttente{}
	}
	s.ecrireJSON(w, map[string]any{"demande": string(b), "attente": att, "faites": faites, "plan": p.LirePlan(), "remarques": p.remarquesDe(string(b))})
}

func (s *Serveur) apiAjouterDemande(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Titre  string   `json:"titre"`
		Texte  string   `json:"texte"`
		Pieces []string `json:"pieces"` // files already sent, as for a note: the pilot never takes the request before them
	}
	if err := lireCorps(r, &c); err != nil || strings.TrimSpace(c.Texte) == "" || slices.ContainsFunc(c.Pieces, func(x string) bool { return !rePieceNote.MatchString(x) }) {
		s.erreur(w, http.StatusBadRequest, "Missing text")
		return
	}
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(c.Titre) == "" {
		c.Titre = court(c.Texte, 50)
	}
	if len(c.Pieces) > 0 {
		c.Texte = strings.TrimSpace(c.Texte) + "\n\n" + firstNonEmpty(enteteFichiers[s.langue()], enteteFichiers["en"]) + "\n\n- `" + strings.Join(c.Pieces, "`\n- `") + "`"
	}
	ou, f, err := s.ajouterDemande(p, c.Titre, c.Texte)
	switch {
	case err != nil:
		s.erreur(w, http.StatusInternalServerError, err.Error())
	case ou == "demande":
		s.ecrireJSON(w, map[string]any{"message_key": "Request saved: all that is left is to start.", "ou": "demande"})
	default:
		s.ecrireJSON(w, map[string]any{"message_key": "Queued: {0}", "args": []string{f}, "ou": "attente", "fichier": filepath.Base(f)})
	}
}

// ajouterDemande: texte becomes the project's request if it has none yet (ou "demande"), otherwise a request
// queued in file f (ou "attente").
func (s *Serveur) ajouterDemande(p Projet, titre, texte string) (ou, f string, err error) {
	if b, _ := os.ReadFile(p.Demande()); demandeVide(string(b)) {
		_ = os.MkdirAll(p.Atelier(), 0o755)
		return "demande", "", os.WriteFile(p.Demande(), []byte(s.texteDemande(titre, texte)), 0o644)
	}
	texte = "# " + strings.TrimSpace(titre) + "\n\n" + libelle(s.langue(), "demande_le") + " " + DateCourte() + ".\n\n" + strings.TrimSpace(texte) + "\n"
	f, err = p.AjouterDemande(titre, texte)
	return "attente", f, err
}

func (s *Serveur) apiOrdreDemandes(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Ordre []string `json:"ordre"`
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	for _, f := range c.Ordre {
		if !nomFichierSur(f) {
			s.erreur(w, http.StatusBadRequest, "Invalid file name")
			return
		}
	}
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	if err := p.ReordonnerFile(c.Ordre); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireJSON(w, map[string]bool{"ok": true})
}

func (s *Serveur) apiSupprimerDemande(w http.ResponseWriter, r *http.Request) {
	f := r.PathValue("fichier")
	if !nomFichierSur(f) {
		s.erreur(w, http.StatusBadRequest, "Invalid name")
		return
	}
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	if err := retirerFichier(filepath.Join(p.FileAttente(), f)); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireJSON(w, map[string]bool{"ok": true})
}

func (s *Serveur) apiRemarque(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Texte  string   `json:"texte"`
		Pieces []string `json:"pieces"` // files already sent (api_pieces.go, "remarque"): named in the note, they go with it
	}
	err := lireCorps(r, &c)
	bonnes := !slices.ContainsFunc(c.Pieces, func(x string) bool { return !rePieceNote.MatchString(x) })
	if err != nil || !bonnes || strings.TrimSpace(c.Texte) == "" && len(c.Pieces) == 0 {
		s.erreur(w, http.StatusBadRequest, "Missing text")
		return
	}
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	texte := noteAvecPieces(strings.TrimSpace(c.Texte), []MessageChat{{Role: "vous", Pieces: c.Pieces}}, s.langue())
	if err := p.AjouterRemarque(texte, libelle(s.langue(), "remarques"), libelle(s.langue(), "remarques_aide")); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	if projetLivre(p) && !p.PiloteActif() {
		s.msg(w, "Note added. The project was delivered: Start reopens it with this note.")
		return
	}
	s.msg(w, "Note added: Claude reads it at the start of the next cycle.")
}

// texteSansClaude: Start without a connection to Claude (no .env in the tool folder).
const texteSansClaude = "Claude is not connected yet: connect it in Settings › AI, then start the pilot."

// texteSansCle: Start on a project with no key of its own (cles_projet.go).
const texteSansCle = "This project has no key to work with: choose at least one in Manage › Keys of this project, then start the pilot."

// texteLivreRienDeNeuf: Start on a delivered project to which nothing was added.
const texteLivreRienDeNeuf = "This project is delivered and nothing new came since: add a request to the queue or a note, then start it again."

func (s *Serveur) apiEcrireDemande(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Texte string `json:"texte"`
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	_ = os.MkdirAll(p.Atelier(), 0o755)
	// through the notes' record: a note typed here by hand waits for Claude like the others
	if err := avecNotes(p, func(string, []noteDemande, *registreNotes) (string, error) { return c.Texte, nil }); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.msg(w, "REQUEST.md saved.")
}

// retirerFichier: a file removed; gone already counts as removed. On Windows, a file another program has
// open for a moment (the antivirus scanning a new file, a read of the queue) cannot be removed: tried
// again for up to two seconds.
func retirerFichier(f string) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = os.Remove(f); err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if runtime.GOOS != "windows" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}
