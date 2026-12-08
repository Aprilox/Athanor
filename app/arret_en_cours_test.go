package main

import (
	"errors"
	"testing"
	"time"
)

// TestArretEnCours: while a stop now runs (the pilot closing Claude's session takes seconds), the project is
// marked stopping, so every page greys its Stop; once over, the mark goes, even when the stop failed.
func TestArretEnCours(t *testing.T) {
	s := nouveauServeur(Config{Kit: t.TempDir()})
	p := Projet{Nom: "arret", Dossier: t.TempDir()}
	arreter := arreterPiloteProjet
	t.Cleanup(func() { arreterPiloteProjet = arreter })
	errTest := errors.New("stop failed")
	dedans, lacher := make(chan struct{}), make(chan struct{})
	arreterPiloteProjet = func(*Serveur, Projet) error { dedans <- struct{}{}; <-lacher; return errTest }
	fini := make(chan error)
	go func() { fini <- s.arreterProjet(p, "arreter") }()
	<-dedans
	marque := func() int { s.mu.Lock(); defer s.mu.Unlock(); return s.arrets[p.Nom] }
	if marque() != 1 {
		t.Fatalf("stopping: %d", marque())
	}
	close(lacher)
	select {
	case err := <-fini:
		if err != errTest || marque() != 0 || len(s.arrets) != 0 {
			t.Fatalf("after: %v %v", err, s.arrets)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("stop never ended")
	}
}
