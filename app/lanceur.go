package main

// The application runs the kit's executable on the pilot's side, never a script: "athanor COMMAND ARGS"
// in WSL (wsl.exe --exec, no shell in between), Athanor.exe itself in native Windows, the kit's athanor on
// Linux and macOS. The arguments go as they are (a project folder as Windows names it: the Linux side
// converts it, cheminNatifPilote). lanceur_windows.go and lanceur_autre.go hold the system parts.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// argsKit: the global options every call made by the application gets: the user's login environment on
// the Linux and macOS side (their PATH: ~/.local/bin, Homebrew, nvm…), as a login shell would give it.
func argsKit(args []string) []string {
	return append([]string{"--login-env"}, args...)
}

// executerKitArgs: COMMAND ARGS on the pilot's side, its output (both streams), stopped after delai.
func executerKitArgs(k Kit, delai time.Duration, args ...string) (string, error) {
	c := commandeKit(k, args...)
	cacherFenetre(c)
	c.WaitDelay = 5 * time.Second
	var bout strings.Builder
	c.Stdout, c.Stderr = &bout, &bout
	err := c.Start()
	if err == nil {
		// the whole tree: wsl.exe starts a second wsl.exe that would keep the kit folder busy
		minuteur := time.AfterFunc(delai, func() { terminerProcessus(c.Process.Pid); _ = c.Process.Kill() })
		err = c.Wait()
		if !minuteur.Stop() {
			err = fmt.Errorf("no answer after %d s", int(delai.Seconds()))
		}
	}
	texte := strings.TrimSpace(nettoyerANSI(bout.String()))
	if err != nil {
		return texte, fmt.Errorf("%s (%v)", texte, err)
	}
	return texte, nil
}

// citerLigne: a command line as a POSIX shell reads it (the macOS .command file, messages).
func citerLigne(ligne []string) string {
	parts := make([]string, len(ligne))
	for i, a := range ligne {
		parts[i] = citerShell(a)
	}
	return strings.Join(parts, " ")
}

// msgFenetreAilleurs: a step that opens a window (an installer, a sign-in, a token), clicked from a paired device
// (a phone, another Athanor): the window would open on this computer's screen, where nobody may be looking.
const msgFenetreAilleurs = "This step opens a window on {0}, the computer this Athanor runs on: nothing was opened from here. Run it there, in a terminal (an SSH session works too): {1}"

// msgSansEcran: the same step on a Linux computer with no graphical session (a server reached through SSH).
const msgSansEcran = "{0} has no screen to open this step's window on. Run it there, in a terminal (an SSH session works too): {1}"

// fenetreAilleurs: true when the request comes from a paired device, or this Linux has no screen, answered
// then: nothing opens, the answer names this computer and the command to type in its terminal ("terminal",
// for the Copy button). windows: a step of Athanor.exe itself (fenetreWindows), else the pilot's side (fenetreKit).
func (s *Serveur) fenetreAilleurs(w http.ResponseWriter, r *http.Request, windows bool, args ...string) bool {
	cle := msgFenetreAilleurs
	if appareilDe(r) == "" {
		if runtime.GOOS != "linux" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
			return false
		}
		cle = msgSansEcran
	}
	ligne := ligneTerminal(s.kitCourant(), windows, args)
	nom := s.nomAthanor()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(map[string]any{"erreur_key": cle, "args": []string{nom, ligne},
		"erreur": erreurEntreeArgs{cle, []string{nom, ligne}}.Error(), "terminal": ligne})
	return true
}

var (
	reMotNu        = regexp.MustCompile(`^[A-Za-z0-9_./:=@%+,-]+$`)
	reMotNuWindows = regexp.MustCompile(`^[A-Za-z0-9_./:=@+,\\-]+$`) // a Windows path's \ as it is
)

// ligneTerminal: what the window would have run, typed in a terminal of this computer: the kit's executable
// (Athanor.exe wsl … for the pilot's side in WSL mode), quoted only where a shell needs it (PowerShell on Windows).
func ligneTerminal(k Kit, windows bool, args []string) string {
	exe := exeKit(k)
	if runtime.GOOS != "windows" {
		l := []string{}
		for _, a := range append([]string{exe}, args...) {
			if !reMotNu.MatchString(a) {
				a = citerShell(a)
			}
			l = append(l, a)
		}
		return strings.Join(l, " ")
	}
	if !windows && !modeNatif.Load() {
		args = append([]string{"wsl"}, args...)
	}
	l := []string{exe}
	if !reMotNuWindows.MatchString(exe) {
		l = []string{"&", `"` + exe + `"`} // PowerShell runs a quoted path only after &
	}
	for _, a := range args {
		if !reMotNuWindows.MatchString(a) {
			a = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
		l = append(l, a)
	}
	return strings.Join(l, " ")
}
