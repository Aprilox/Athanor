//go:build windows

package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestDeplacerDossierOccupe: a file held for a moment does not stop the move; held for good, its program is named, else
// Windows' reason is given, and the project stays where it was.
func TestDeplacerDossierOccupe(t *testing.T) {
	racine := t.TempDir()
	p := Projet{Nom: "alpha", Dossier: filepath.Join(racine, "a")}
	f := filepath.Join(p.Dossier, "src", "a.txt")
	ecrire(t, p.Plan(), planTest)
	ecrire(t, f, "a")
	s := nouveauServeur(Config{Kit: t.TempDir(), Projets: []Projet{p}, ProjetActif: "alpha"})
	anciens, pause := programmesBloquants, pauseCorbeille
	t.Cleanup(func() { programmesBloquants, pauseCorbeille = anciens, pause })
	pauseCorbeille = 50 * time.Millisecond
	deplacer := func(vers string) (int, string) {
		r := httptest.NewRequest("POST", "/api/projets/gestion", strings.NewReader(`{"nom":"alpha","action":"deplacer","valeur":`+jsonTexte(filepath.Join(racine, vers))+`}`))
		w := httptest.NewRecorder()
		s.apiGestion(w, r)
		return w.Code, w.Body.String()
	}
	tenir := func() *os.File {
		t.Helper()
		h, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	h := tenir()
	programmesBloquants = func(string) []ProgrammeBloquant { return []ProgrammeBloquant{{PID: 7, Nom: "Editeur"}} }
	if c, v := deplacer("b"); c != 409 || !strings.Contains(v, "Editeur (7)") {
		t.Errorf("held by a program: %d %s", c, v)
	}
	programmesBloquants = func(string) []ProgrammeBloquant { return nil }
	if c, v := deplacer("b"); c != 400 || !strings.Contains(v, "Cannot move the folder: ") || strings.Contains(v, "a.txt") {
		t.Errorf("held, nobody named: %d %s", c, v)
	}
	if s.config.Projets[0].Dossier != p.Dossier {
		t.Errorf("the project left: %s", s.config.Projets[0].Dossier)
	}
	time.AfterFunc(150*time.Millisecond, func() { h.Close() })
	if c, v := deplacer("b"); c != 200 || s.config.Projets[0].Dossier != filepath.Join(racine, "b") {
		t.Errorf("held for a moment: %d %s", c, v)
	}
	if !autreDisque(&os.LinkError{Err: syscall.Errno(17)}) || autreDisque(fmt.Errorf("x")) {
		t.Error("another drive")
	}
}
