package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What a native Windows cycle keeps open on purpose goes through its pilot (detache_pilote.go): asked, started once,
// its PID back; refused, the reason back; no pilot, nothing left to start later.
func TestDetachePilote(t *testing.T) {
	prive := t.TempDir()
	var vus []demandeDetache
	lancer := func(d demandeDetache) (int, error) {
		vus = append(vus, d)
		if strings.Contains(d.Ligne, "introuvable") {
			return 0, errors.New("The system cannot find the file specified.")
		}
		return 4242, nil
	}
	fini, arretee := make(chan struct{}), make(chan struct{})
	go func() { // the pilot's loop, every few milliseconds here
		defer close(arretee)
		for {
			select {
			case <-fini:
				return
			default:
				servirDetaches(prive, lancer)
				time.Sleep(5 * time.Millisecond)
			}
		}
	}()
	pid, err := demanderDetache(prive, demandeDetache{Ligne: `"C:\Program Files\Godot\godot.exe" --editor`, Dossier: `C:\projet`, Env: []string{"PORT=8080"}}, 5*time.Second)
	if err != nil || pid != 4242 {
		t.Fatalf("started: %d %v", pid, err)
	}
	if _, err := demanderDetache(prive, demandeDetache{Ligne: "introuvable.exe"}, 5*time.Second); err == nil || !strings.Contains(err.Error(), "cannot find") {
		t.Fatalf("refused: %v", err)
	}
	close(fini)
	<-arretee // the loop may be serving once more when asked to stop (a slow macOS runner): gone before the no-pilot case
	if len(vus) != 2 || vus[0].Dossier != `C:\projet` || vus[0].Env[0] != "PORT=8080" {
		t.Fatalf("requests served: %+v", vus)
	}
	// no pilot to answer: the request is taken back, nothing starts later by surprise
	if _, err := demanderDetache(prive, demandeDetache{Ligne: "plus-tard.exe"}, 300*time.Millisecond); err == nil {
		t.Fatal("answered without a pilot")
	}
	if l, _ := filepath.Glob(filepath.Join(prive, "detaches", "*")); len(l) != 0 {
		t.Fatalf("left behind: %v", l)
	}
	// an invalid request is answered, never started
	_ = os.WriteFile(filepath.Join(prive, "detaches", "x.json"), []byte("{}"), 0o600)
	if l := servirDetaches(prive, lancer); len(l) != 0 || len(vus) != 2 {
		t.Fatalf("invalid request started: %v", l)
	}
	if b, _ := os.ReadFile(filepath.Join(prive, "detaches", "x.err")); string(b) != "invalid request" {
		t.Fatalf("invalid request's answer: %q", b)
	}
	for ligne, nom := range map[string]string{`"C:\Program Files\Godot\godot.exe" --editor`: "godot.exe", `notepad.exe a.txt`: "notepad.exe", `C:\outils\site.exe`: "site.exe"} {
		if p := programmeDeLigne(ligne); p != nom {
			t.Errorf("programmeDeLigne(%q) = %q, want %q", ligne, p, nom)
		}
	}
}
