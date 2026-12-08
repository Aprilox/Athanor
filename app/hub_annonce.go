package main

// The announcement (ARCHITECTURE.md §Ouverture, stage 11): each running Athanor writes
// UserConfigDir()/athanor-instances/<id>.json {id, nom, version, port, pid, modules, dossier} when its server
// starts and removes it when it stops. An entry whose pid is dead or whose port does not answer
// GET /api/annonce with the same id is skipped, then deleted. "athanor instances" lists them; Settings ›
// Remote Athanors › On this PC shows the others with Pair: a discovered instance is only a proposal, never
// a link without the 6-digit code the other one shows.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Annonce struct {
	ID      string   `json:"id"`
	Nom     string   `json:"nom"`
	Version string   `json:"version"`
	Port    int      `json:"port"`
	PID     int      `json:"pid"`
	Modules []string `json:"modules"`
	Dossier string   `json:"dossier"`
}

// nomInstance: the name given by athanor module servers --name (the host name otherwise).
var nomInstance string

func dossierAnnonces() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "athanor-instances")
}

// idInstance: stable for an Athanor folder (the same instance after a restart keeps its id).
func idInstance() string {
	h := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(dossierAthanor()))))
	return hex.EncodeToString(h[:6])
}

func fichierAnnonce() string { return filepath.Join(dossierAnnonces(), idInstance()+".json") }

// nomCetteInstance: the name this Athanor shows to the others (--name, the host name otherwise).
func nomCetteInstance() string {
	if nomInstance != "" {
		return nomInstance
	}
	nom, _ := os.Hostname()
	return nom
}

func ecrireAnnonce(port int) {
	nom := nomCetteInstance()
	a := Annonce{ID: idInstance(), Nom: nom, Version: versionAthanor, Port: port, PID: os.Getpid(), Dossier: dossierAthanor()}
	for _, m := range modulesHub() {
		a.Modules = append(a.Modules, m.ID())
	}
	_ = os.MkdirAll(dossierAnnonces(), 0o700)
	b, _ := json.Marshal(a)
	_ = ecrireAtomique(fichierAnnonce(), b, 0o600)
}

func effacerAnnonce() {
	var a Annonce
	if b, err := os.ReadFile(fichierAnnonce()); err == nil && json.Unmarshal(b, &a) == nil && a.PID == os.Getpid() {
		_ = os.Remove(fichierAnnonce())
	}
}

// repondreAnnonce: GET /api/annonce, public and minimal (the id and the version, nothing else).
func repondreAnnonce(id func() string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		repondreDirect(w, http.StatusOK, map[string]string{"id": id(), "version": versionAthanor})
	}
}

// lireAnnonces: the live instances of dossier; a dead entry (pid gone, port silent or another id) is deleted.
func lireAnnonces(dossier string) []Annonce {
	entrees, _ := os.ReadDir(dossier)
	client := &http.Client{Timeout: 2 * time.Second}
	var res []Annonce
	for _, e := range entrees {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		f := filepath.Join(dossier, e.Name())
		var a Annonce
		if b, err := os.ReadFile(f); err != nil || json.Unmarshal(b, &a) != nil || a.ID+".json" != e.Name() ||
			!processusVivantPilote(a.PID) || !annonceRepond(client, a) {
			_ = os.Remove(f)
			continue
		}
		res = append(res, a)
	}
	return res
}

func annonceRepond(client *http.Client, a Annonce) bool {
	if a.Port <= 0 || a.Port > 65535 {
		return false
	}
	r, err := client.Get("http://127.0.0.1:" + strconv.Itoa(a.Port) + "/api/annonce")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var v struct{ ID string }
	return r.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&v) == nil && v.ID == a.ID
}

func init() {
	enregistrerCommande("instances", "instances: the Athanors running on this computer (their announcement)", func(args []string) int {
		if !argsValides("instances", args, 0) {
			return 2
		}
		liste := lireAnnonces(dossierAnnonces())
		if len(liste) == 0 {
			fmt.Println("No Athanor is running on this computer.")
			return 0
		}
		for _, a := range liste {
			moi := ""
			if a.ID == idInstance() {
				moi = "  (this folder)"
			}
			fmt.Printf("%s  %s  %s  port %d  pid %d  modules %s  %s%s\n", a.ID, a.Nom, a.Version, a.Port, a.PID, strings.Join(a.Modules, ","), a.Dossier, moi)
		}
		return 0
	})
}
