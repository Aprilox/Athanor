package main

// One Athanor at a time. The running instance writes its port and a secret into a file of the user's
// (instance.json, mode 0600); a second launch (double-click, start menu) asks it to show its window
// and stops. Without that, the instance started with Windows (in the notification area) and a
// second one would both watch the same projects.

import (
	"encoding/json"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type infoInstance struct {
	Port  int    `json:"port"`
	Jeton string `json:"jeton"`
	PID   int    `json:"pid"`
}

func fichierInstance() string {
	dir, err := os.UserCacheDir() // %LocalAppData% on Windows, ~/.cache on Linux
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Athanor", "instance.json")
}

// instanceExistante asks the running instance, if any, to show its window ("montrer") or only
// checks that it answers ("ping"). True: it answered, this launch has nothing more to do.
func instanceExistante(action string) bool {
	b, err := os.ReadFile(fichierInstance())
	if err != nil {
		return false
	}
	var i infoInstance
	if json.Unmarshal(b, &i) != nil || i.Port <= 0 || i.Jeton == "" {
		return false
	}
	permettrePremierPlan() // Windows: the running instance may bring its window to the front
	req, _ := http.NewRequest("POST", "http://127.0.0.1:"+strconv.Itoa(i.Port)+"/api/instance/"+action, nil)
	req.Header.Set("X-Athanor-Instance", i.Jeton)
	c := &http.Client{Timeout: 3 * time.Second}
	r, err := c.Do(req)
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == http.StatusOK
}

// verrouInstance: held by the running instance for its whole life (the system lets it go when it ends).
var verrouInstance *os.File

// attendreInstanceQuiDemarre takes the instance lock. Held by another launch (started a moment before, its
// instance.json not written yet): wait until that one answers, then the code below joins it as usual.
// shortcut: after 20 s without an answer this launch starts anyway (a hung first launch must not stop Athanor).
func attendreInstanceQuiDemarre(terminal bool) {
	f := fichierInstance()
	_ = os.MkdirAll(filepath.Dir(f), 0o700)
	if verrouInstance = verrouFichierGH(f+".verrou", 0); verrouInstance != nil {
		return
	}
	for fin := time.Now().Add(20 * time.Second); time.Now().Before(fin); time.Sleep(250 * time.Millisecond) {
		if terminal {
			if _, existe := lienInstanceTerminal(); existe {
				return
			}
		} else if instanceExistante("ping") {
			return
		}
		if verrouInstance = verrouFichierGH(f+".verrou", 0); verrouInstance != nil {
			return // the other launch stopped before serving
		}
	}
}

// The running instance's side.
var (
	jetonInstance   = aleatoire(24)
	demandesFenetre = make(chan struct{}, 1)
	fenetreOuverte  atomic.Bool
)

func ecrireInstance(port int) {
	f := fichierInstance()
	_ = os.MkdirAll(filepath.Dir(f), 0o700)
	b, _ := json.Marshal(infoInstance{port, jetonInstance, os.Getpid()})
	_ = os.WriteFile(f, b, 0o600)
	ecrireAnnonce(port) // hub_annonce.go
}

func effacerInstance() {
	effacerAnnonce()
	b, err := os.ReadFile(fichierInstance())
	var i infoInstance
	if err == nil && json.Unmarshal(b, &i) == nil && i.PID == os.Getpid() {
		_ = os.Remove(fichierInstance())
	}
}

// demanderFenetre: show the window (bring it to the front if it is already open).
func demanderFenetre() {
	if fenetreOuverte.Load() {
		montrerFenetre()
		return
	}
	select {
	case demandesFenetre <- struct{}{}:
	default:
	}
}

func (s *Serveur) apiInstance(w http.ResponseWriter, r *http.Request) {
	if !egal(r.Header.Get("X-Athanor-Instance"), jetonInstance) {
		s.erreur(w, http.StatusForbidden, "Request refused (origin)")
		return
	}
	// C24 C27: any program of the user can read instance.json, so who called is logged (it can do no more
	// than the window, whose sensitive actions need hub_preuve.go's proofs)
	s.ecrireAudit(LigneAudit{Type: "evenement", De: "instance.json", Vers: "hub", Action: "instance " + couper(r.PathValue("action"), 32),
		Resultat: r.RemoteAddr + ", " + couper(r.UserAgent(), 120)})
	switch r.PathValue("action") {
	case "montrer":
		demanderFenetre()
	case "module-code", "module-demandes", "module-decider": // athanor module pair (module_sans_fenetre.go)
		s.apiInstanceModule(w, r)
		return
	case "urgence": // athanor emergency-stop
		s.ecrireJSON(w, s.arretUrgence("terminal"))
		return
	case "pilote": // athanor start in a terminal: the project's hub token, as the Start button gives it
		var c struct {
			Dossier string `json:"dossier"`
		}
		if err := lireCorps(r, &c); err != nil {
			s.erreur(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.jetonPiloteTerminal(c.Dossier); err != nil {
			s.erreur(w, http.StatusConflict, err.Error())
			return
		}
	case "terminal":
		// athanor tui while Athanor runs: a single-use address for the terminal (the secret of instance.json,
		// a file of the user's own, mode 0600, out of reach of Claude's sandbox: as for "montrer")
		s.ecrireJSON(w, map[string]string{"lien": lienApp()})
		return
	}
	s.ecrireJSON(w, map[string]bool{"ok": true})
}

// lienInstanceTerminal: the running instance's single-use address for a terminal; existe: an Athanor
// answers (lien "": a version too old to give one).
func lienInstanceTerminal() (lien string, existe bool) {
	b, err := os.ReadFile(fichierInstance())
	if err != nil {
		return "", false
	}
	var i infoInstance
	if json.Unmarshal(b, &i) != nil || i.Port <= 0 || i.Jeton == "" {
		return "", false
	}
	req, _ := http.NewRequest("POST", "http://127.0.0.1:"+strconv.Itoa(i.Port)+"/api/instance/terminal", nil)
	req.Header.Set("X-Athanor-Instance", i.Jeton)
	r, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return "", false
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return "", true
	}
	var rep struct {
		Lien string `json:"lien"`
	}
	_ = json.NewDecoder(r.Body).Decode(&rep)
	if !strings.HasPrefix(rep.Lien, "http://127.0.0.1:") {
		return "", true
	}
	return rep.Lien, true
}

// apiFenetre: the terminal interface asks for Athanor's window too (on this computer's screen).
// athanorFond: this Athanor serves in the background (started by a terminal); arretFond stops it.
var (
	athanorFond atomic.Bool
	arretFond   = make(chan struct{}, 1)
)

// attendreArretFond: until a terminal's "Stop Athanor completely", or SIGTERM / Ctrl+C sent to it.
func attendreArretFond() {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-arretFond:
	case <-sig:
	}
}

// apiQuitter: POST /api/quitter, the terminal's "Stop Athanor completely": only an Athanor in the background
// stops so (one with its window stops when the window closes); this computer only (interditDistance).
func (s *Serveur) apiQuitter(w http.ResponseWriter, r *http.Request) {
	if !athanorFond.Load() {
		s.erreur(w, http.StatusConflict, "Athanor runs with its window: close the window to stop it.")
		return
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "hub", Action: "stop athanor", Resultat: "from the terminal"})
	s.msg(w, "Athanor stops.")
	go func() {
		time.Sleep(300 * time.Millisecond) // the answer reaches the terminal first
		select {
		case arretFond <- struct{}{}:
		default:
		}
	}()
}

func (s *Serveur) apiFenetre(w http.ResponseWriter, r *http.Request) {
	demanderFenetre()
	s.msg(w, "Athanor's window opens (on this computer's screen).")
}

// avantSortie: what to do before Athanor stops on its own (an update): the terminal interface gives the
// terminal back.
var avantSortie func()
