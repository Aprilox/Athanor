package main

// The module without a window (ARCHITECTURE.md §Ouverture): athanor module servers [--name NAME] runs Athanor
// on a server (a VPS) as its Servers module only: no window, no terminal interface, the API on 127.0.0.1
// and the remote access tunnel started so that your Athanor adds it to My Athanors. athanor module pair shows the
// pairing link and the code of its "screen" in this terminal, and takes the owner's yes there, since there is no
// window to give it.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// modeModule: this process is a module without a window (the terminal pairing routes answer only then).
var modeModule bool

// modulesSansFenetre: what a module without a window keeps (the hub, its settings, the vault for the keys).
var modulesSansFenetre = []string{"hub", "reglages", "coffre", "servers"}

func init() {
	enregistrerCommande("module", "module servers [--name NAME] | module pair: Athanor without a window as its Servers module; add it to My Athanors on your Athanor from this terminal", lancerModule)
}

func lancerModule(args []string) int {
	if len(args) > 0 && args[0] == "pair" {
		if len(args) > 1 {
			return argInconnu("module", args[1])
		}
		return appairerModule(os.Stdin, os.Stdout)
	}
	if len(args) == 0 || args[0] != "servers" {
		fmt.Fprintln(os.Stderr, "Usage: athanor module servers [--name NAME]   or   athanor module pair")
		return 2
	}
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--name" && i+1 < len(args):
			i++
			nomInstance = args[i]
		case strings.HasPrefix(a, "--name="):
			nomInstance = strings.TrimPrefix(a, "--name=")
		default:
			return argInconnu("module", a)
		}
	}
	if instanceExistante("ping") {
		fmt.Fprintln(os.Stderr, "An Athanor already runs for this user: stop it first.")
		return 1
	}
	modeModule = true
	modulesMu.Lock() // before anything reads the registry: Dev and Missions are not loaded
	modules = slices.DeleteFunc(modules, func(m Module) bool { return !slices.Contains(modulesSansFenetre, m.ID()) })
	modulesMu.Unlock()

	config := lireConfig()
	s := nouveauServeur(config)
	s.cleAcces = aleatoire(24)
	if os.Getenv("ATHANOR_TEST") != "1" { // shortcut: the tests run without cloudflared; a real module always opens its tunnel
		s.mu.Lock()
		s.config.Distance.Actif = true
		s.mu.Unlock()
	}
	go s.fichesServeursFond()
	go s.oublierDistants() // the hubs linked before 3.6.0 (distants_retires.go)
	mux := http.NewServeMux()
	s.routes(mux)
	s.routesInterface(mux)
	s.demarrerDistance(mux)
	ecoute, err := ecouterLocal(config.Port)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	port := servirLocal(ecoute, mux)
	ecrireInstance(port)
	fmt.Printf("Athanor (module servers) runs with no window on http://127.0.0.1:%d/. To add it to My Athanors on your Athanor: athanor module pair\n", port)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	effacerInstance()
	return 0
}

// apiInstanceModule: the terminal pairing (POST /api/instance/module-code|module-decider, the secret of instance.json,
// a file of the user's own): in a module without a window only. module-code: remote access's state, the pairing link,
// the code and the requests waiting, as the window's Remote shows them; module-decider {id, accepter}: the owner's
// answer, typed in the terminal.
func (s *Serveur) apiInstanceModule(w http.ResponseWriter, r *http.Request) {
	if !modeModule {
		s.erreur(w, http.StatusForbidden, "Only an Athanor module without a window pairs from its terminal: use Remote › Pair a device.")
		return
	}
	if r.PathValue("action") != "module-decider" {
		s.ecrireJSON(w, s.vueDistance())
		return
	}
	var c struct {
		ID       string `json:"id"`
		Accepter bool   `json:"accepter"`
	}
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	if err := s.repondreDemande(c.ID, c.Accepter, "", false, nil); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	s.ecrireJSON(w, map[string]bool{"ok": true})
}

// appelInstance: one call to the running module, with the secret of instance.json.
func appelInstance(action string, corps, rep any) error {
	b, err := os.ReadFile(fichierInstance())
	var i infoInstance
	if err != nil || json.Unmarshal(b, &i) != nil || i.Port <= 0 {
		return errors.New("No Athanor module runs for this user: start it with athanor module servers.")
	}
	j, _ := json.Marshal(corps)
	req, _ := http.NewRequest("POST", "http://127.0.0.1:"+strconv.Itoa(i.Port)+"/api/instance/"+action, bytes.NewReader(j))
	req.Header.Set("X-Athanor-Instance", i.Jeton)
	r, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return errors.New("The Athanor module does not answer: start it with athanor module servers.")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		var e struct{ Erreur string }
		_ = json.NewDecoder(r.Body).Decode(&e)
		return errors.New(firstNonEmpty(e.Erreur, r.Status))
	}
	return json.NewDecoder(r.Body).Decode(rep)
}

// appairerModule: shows the pairing link and the code (it changes every 20 seconds), then asks the owner, in this
// terminal, about each request that typed it: your Athanor adds the module in My Athanors › Add an Athanor.
func appairerModule(in io.Reader, out io.Writer) int {
	lecteur := bufio.NewScanner(in)
	lien, chiffres, attente := "", "", false
	vues := map[string]bool{}
	for fin := time.Now().Add(10 * time.Minute); time.Now().Before(fin); time.Sleep(time.Second) {
		var v DistanceVue
		if err := appelInstance("module-code", nil, &v); err != nil {
			fmt.Fprintln(out, err)
			return 1
		}
		switch {
		case v.Etat == "arret":
			fmt.Fprintln(out, "Remote access is off on this module: it opens by itself when the module starts (athanor module servers).")
			return 1
		case v.Etat == "erreur":
			fmt.Fprintln(out, "Remote access did not start: "+firstNonEmpty(v.Message, "the tunnel did not open."))
			return 1
		case v.Lien == "":
			if !attente {
				fmt.Fprintln(out, "Waiting for remote access (its Cloudflare tunnel) to open…")
				attente = true
			}
			continue
		}
		if lien == "" {
			fmt.Fprintf(out, "On your Athanor: My Athanors › Add an Athanor.\nPairing link (single use, renewed by itself; never send it to anyone):\n%s\n", v.Lien)
		} else if v.Lien != lien {
			fmt.Fprintf(out, "New pairing link:\n%s\n", v.Lien)
		}
		lien = v.Lien
		if len(v.Chiffres) == 6 && v.Chiffres != chiffres {
			chiffres = v.Chiffres
			fmt.Fprintf(out, "Code to type there: %s %s (it changes every 20 seconds)\n", chiffres[:3], chiffres[3:])
		}
		for _, d := range v.Demandes {
			if vues[d.ID] {
				continue
			}
			vues[d.ID] = true
			qui := "a device"
			if d.Athanor {
				qui = "an Athanor"
			}
			if d.Lieu != "" {
				qui += ", from " + d.Lieu
			}
			fmt.Fprintf(out, "%q (%s) asks to pair with this module. Allow it only if it is yours. Allow? [y/N] ", d.Nom, qui)
			reponse := ""
			if lecteur.Scan() {
				reponse = strings.ToLower(strings.TrimSpace(lecteur.Text()))
			}
			oui := slices.Contains([]string{"y", "yes", "o", "oui"}, reponse)
			var r struct{ OK bool }
			if err := appelInstance("module-decider", map[string]any{"id": d.ID, "accepter": oui}, &r); err != nil {
				fmt.Fprintln(out, err)
				return 1
			}
			if !oui {
				fmt.Fprintln(out, "Refused.")
				return 1
			}
			fmt.Fprintln(out, "Paired: your Athanor opens this module from My Athanors.")
			return 0
		}
	}
	fmt.Fprintln(out, "No request came in 10 minutes: run athanor module pair again.")
	return 1
}

// The Servers module on the bus: its sheet (reading) and its refresh (I6 on a prod server: the owner of the
// Athanor that holds the server accepts first).
func (moduleServeurs) Actions() []string { return []string{"fiche", "rafraichir_fiche"} }
func (moduleServeurs) Risque(action string) string {
	if action == "fiche" {
		return "lecture"
	}
	return ""
}
func (moduleServeurs) Recevoir(s *Serveur, m MessageHub) (MessageHub, error) {
	id, _ := m.Donnees["serveur"].(string)
	l, err := lireServeurs()
	if err != nil {
		return MessageHub{}, err
	}
	i := slices.IndexFunc(l, func(v ServeurInventaire) bool { return v.ID == id })
	if i < 0 || !idServeurValide.MatchString(id) {
		return MessageHub{}, errServeurInconnu
	}
	if m.Action == "rafraichir_fiche" {
		ctx, annuler := context.WithTimeout(context.Background(), 2*time.Minute)
		defer annuler()
		f, err := s.rafraichirFiche(ctx, l[i])
		if err != nil {
			return MessageHub{}, err
		}
		return MessageHub{Donnees: map[string]any{"fiche": f}}, nil
	}
	b, err := os.ReadFile(dossierModule("servers") + string(os.PathSeparator) + id + string(os.PathSeparator) + "FICHE.md")
	if errors.Is(err, os.ErrNotExist) {
		return MessageHub{Donnees: map[string]any{"texte": "No sheet yet for this server."}}, nil
	}
	if err != nil {
		return MessageHub{}, err
	}
	return MessageHub{Donnees: map[string]any{"texte": s.masquerSecrets(string(b))}}, nil
}
