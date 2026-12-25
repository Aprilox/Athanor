package main

// Seen (4.1.1): the owner read a task of For you or the last delivery and leaves it there: it stops ringing (the tab,
// the bell, Home, Projects). A task is seen as it is written: changed by Claude, it rings again; so does the next delivery.

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"sync"
)

// vusProjet: what was seen of a project.
type vusProjet struct {
	Taches    map[string]string `json:"taches,omitempty"`    // task → its fingerprint when it was seen
	Livraison string            `json:"livraison,omitempty"` // the last delivery seen (its date, Livraison.Le)
}

var vusMu sync.Mutex // reads too: on Windows a file being renamed cannot be read, and everything would ring again

// vue: marked as seen as it is, or left there by a note of the owner that Claude has read (`athanor todo noted`).
func (v vusProjet) vue(t TacheUtilisateur) bool {
	return t.Statut == "notee" || v.Taches[t.ID] == empreinteTache(t)
}

func fichierVus() string { return filepath.Join(dossierModule("hub"), "vus.json") }

// lireVus: by project folder.
func lireVus() map[string]vusProjet {
	m := map[string]vusProjet{}
	lireJSONFichier(fichierVus(), &m)
	return m
}

func vusDe(p Projet) vusProjet {
	vusMu.Lock()
	defer vusMu.Unlock()
	return lireVus()[p.Dossier]
}

// empreinteTache: what the task says and where it stands, its dates left out (saved again unchanged, it is the same).
func empreinteTache(t TacheUtilisateur) string {
	t.Cree, t.Maj, t.Historique = "", "", nil
	b, _ := json.Marshal(t)
	return hacherTexte(string(b))[:24]
}

// marquerVu adds what was seen; the tasks that no longer wait are forgotten.
func marquerVu(p Projet, v vusProjet) error {
	attendent, _ := p.tachesAttendues()
	vusMu.Lock()
	defer vusMu.Unlock()
	m := lireVus()
	avant := m[p.Dossier]
	garde := vusProjet{Taches: map[string]string{}, Livraison: firstNonEmpty(v.Livraison, avant.Livraison)}
	for _, t := range attendent {
		if e := firstNonEmpty(v.Taches[t.ID], avant.Taches[t.ID]); e != "" {
			garde.Taches[t.ID] = e
		}
	}
	m[p.Dossier] = garde
	return ecrireJSONFichier(fichierVus(), m, 0o600)
}

// apiVu: POST /api/projets/{nom}/vu {taches: {id: fingerprint}, livraison: date}: as the page showed them, so a task
// Claude changed meanwhile still rings.
func (s *Serveur) apiVu(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetNomme(r.PathValue("nom"))
	if !ok {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	var c vusProjet
	if err := lireCorps(r, &c); err != nil || len(c.Livraison) > 64 || len(c.Taches) == 0 && c.Livraison == "" {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	for _, e := range c.Taches {
		if len(e) > 64 {
			s.erreur(w, http.StatusBadRequest, "Invalid request")
			return
		}
	}
	if err := marquerVu(p, c); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireJSON(w, map[string]bool{"ok": true})
}
