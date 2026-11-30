package main

// A program a native Windows cycle opens on purpose, to stay open after it (_common.sh's lancer_windows detached: an
// editor, a game to try, a site's server for remote access). The cycle's Windows job no longer lets anything leave
// it: Git Bash took every background process out of a job that allowed it, and a check left running in the
// background outlived its stopped pilot (a Minecraft server started again and again). So the pilot, out of that
// job, starts such a program when the cycle asks (Athanor.exe --isole --detache), and says its PID: the cycle
// stops it when it wants (taskkill /PID … /T). Requests: <private>/detaches/<id>.json, answered by <id>.ok (the
// PID) or <id>.err (why not).

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// demandeDetache: a command line to start out of the cycle, where the cycle would have started it.
type demandeDetache struct {
	Ligne   string   `json:"ligne"`
	Bureau  string   `json:"bureau,omitempty"`  // Claude's desktop ("" the current one)
	Dossier string   `json:"dossier,omitempty"` // its working folder
	Env     []string `json:"env,omitempty"`     // the cycle's environment (a site's PORT, its PATH)
}

const attenteDetache = 15 * time.Second

func ecrireReponseDetache(f, texte string) {
	if os.WriteFile(f+".tmp", []byte(texte), 0o600) == nil {
		_ = os.Rename(f+".tmp", f) // whole or not at all: the cycle never reads half a PID
	}
}

// demanderDetache: the pilot whose private folder this is starts d out of the cycle's job; its PID.
func demanderDetache(prive string, d demandeDetache, attente time.Duration) (int, error) {
	dir := filepath.Join(prive, "detaches")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
	b, err := json.Marshal(d)
	if err != nil {
		return 0, err
	}
	f := filepath.Join(dir, aleatoire(8))
	if err := os.WriteFile(f+".tmp", b, 0o600); err != nil {
		return 0, err
	}
	if err := os.Rename(f+".tmp", f+".json"); err != nil {
		return 0, err
	}
	for fin := time.Now().Add(attente); time.Now().Before(fin); time.Sleep(100 * time.Millisecond) {
		if b, err := os.ReadFile(f + ".ok"); err == nil {
			_ = os.Remove(f + ".ok")
			return strconv.Atoi(strings.TrimSpace(string(b)))
		}
		if b, err := os.ReadFile(f + ".err"); err == nil {
			_ = os.Remove(f + ".err")
			return 0, errors.New(strings.TrimSpace(string(b)))
		}
	}
	_ = os.Remove(f + ".json") // never served (the pilot is gone): nothing starts later by surprise
	return 0, errors.New("no answer from the pilot")
}

// servirDetaches: the pilot starts what its cycle asked for (lancer: the system's way), each request answered once;
// what it started, for its log.
func servirDetaches(prive string, lancer func(demandeDetache) (int, error)) []string {
	fs, _ := filepath.Glob(filepath.Join(prive, "detaches", "*.json"))
	var lances []string
	for _, f := range fs {
		b, err := os.ReadFile(f)
		_ = os.Remove(f)
		if err != nil {
			continue
		}
		base := strings.TrimSuffix(f, ".json")
		var d demandeDetache
		if json.Unmarshal(b, &d) != nil || strings.TrimSpace(d.Ligne) == "" {
			ecrireReponseDetache(base+".err", "invalid request")
			continue
		}
		pid, err := lancer(d)
		if err != nil {
			ecrireReponseDetache(base+".err", err.Error())
			continue
		}
		ecrireReponseDetache(base+".ok", strconv.Itoa(pid))
		lances = append(lances, programmeDeLigne(d.Ligne)+" (pid "+strconv.Itoa(pid)+")")
	}
	return lances
}

// programmeDeLigne: the program's name of a command line, for the log.
func programmeDeLigne(ligne string) string {
	ligne = strings.TrimSpace(ligne)
	prog := ligne
	if strings.HasPrefix(ligne, `"`) {
		if i := strings.Index(ligne[1:], `"`); i >= 0 {
			prog = ligne[1 : i+1]
		}
	} else if i := strings.IndexByte(ligne, ' '); i >= 0 {
		prog = ligne[:i]
	}
	return filepath.Base(strings.ReplaceAll(prog, `\`, "/"))
}
