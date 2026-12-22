package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNoteCleChangee(t *testing.T) {
	d := t.TempDir()
	h := time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local)
	for _, x := range []struct {
		json  string
		quand time.Time
		veut  string
	}{
		{`{}`, h, ""},
		{`{"cycle-20261222-071215-0053":"max","cycle-20261222-081215-0054":"max"}`, h, ""},
		{`{"cycle-20261222-071215-0053":"max","cycle-20261222-071919-0054":"pro","cycle-20261222-081215-0055":"pro"}`, h, "Since 2026-12-22 07:19"},
		{`{"cycle-20261222-071215-0053":"max","cycle-20261222-071919-0054":"max","cycle-20261222-071919-0054-M3":"ds"}`, h, ""}, // a worker's own AI
		{`{"cycle-20261222-071215-0053":"max","cycle-20261222-071919-0054":"pro"}`, h.AddDate(0, 0, 8), ""},
	} {
		ecrireFichier(t, fichierConnexionsCycles(d), x.json, 0o644)
		if n := noteCleChangee(d, x.quand); (x.veut == "") != (n == "") || !strings.Contains(n, x.veut) {
			t.Errorf("%s: %q", x.json, n)
		}
	}
}

func TestAttendreHeure(t *testing.T) {
	projet := t.TempDir()
	at := filepath.Join(projet, ".athanor")
	ecrireFichier(t, filepath.Join(at, "REQUEST.md"), "# Request\n", 0o644)
	p := &pilote{projet: projet, kit: t.TempDir(), etat: at, prive: t.TempDir(), secondsPerMinute: 1}
	for _, q := range []string{"", "tomorrow", "2020-01-01 08:00", time.Now().AddDate(0, 0, 20).Format("2006-01-02 15:04")} {
		if s, err := todoAttendreHeure(projet, q); err == nil {
			t.Errorf("%q accepted: %s", q, s)
		}
	}
	demain := time.Now().Add(24 * time.Hour).Truncate(time.Minute)
	for _, q := range []string{demain.Format("2006-01-02 15:04"), demain.Format("2006-01-02T15:04"), strconv.FormatInt(demain.Unix(), 10)} {
		if _, err := todoAttendreHeure(projet, q); err != nil {
			t.Fatal(err)
		}
		if h := p.prendreAttenteHeure(); h != demain.Unix() {
			t.Errorf("%q: %d, want %d", q, h, demain.Unix())
		}
	}
	if p.prendreAttenteHeure() != 0 {
		t.Error("asked once, taken twice")
	}
	attendre := func(h time.Time, pendant func()) time.Duration {
		debut, fin := time.Now(), make(chan struct{})
		go func() { p.attendreHeure(h.Unix()); close(fin) }()
		if pendant != nil {
			time.Sleep(300 * time.Millisecond)
			pendant()
		}
		select {
		case <-fin:
		case <-time.After(20 * time.Second):
			t.Fatal("still waiting")
		}
		return time.Since(debut)
	}
	if d := attendre(time.Now().Add(2*time.Second), nil); d < 900*time.Millisecond {
		t.Errorf("woke before the time: %v", d)
	}
	attendre(demain, func() { ecrireFichier(t, filepath.Join(at, "REQUEST.md"), "# Request\n\nA note.\n", 0o644) })
	attendre(demain, func() { _ = os.WriteFile(filepath.Join(at, "STOP"), nil, 0o644) })
	if p.etatReprise != "" || p.etatPhase != "entre_cycles" {
		t.Errorf("state left: %q %q", p.etatReprise, p.etatPhase)
	}
}

// bancAttenteHeure (TestBancPilote), a real project's day (2026-12-22): the first key is full, the pilot takes the second;
// Claude is told the key changed, asks to wait for a time, and the pilot starts its next cycle then, with no alert.
func bancAttenteHeure(t *testing.T, bin string) {
	kit := preparerKitEssaiPilote(t, bin)
	projet := filepath.Join(dossierEssaiPilote(t), "projet")
	vrai, faux := filepath.Join(kit, "vrai.sh"), filepath.Join(kit, "faux.sh")
	ecrireFichier(t, vrai, strings.ReplaceAll(scriptFauxClaudePlein, "\r\n", "\n"), 0o755)
	ecrireFichier(t, faux, `#!/usr/bin/env bash
case "${1:-}" in --help|--version) exec bash '`+filepath.ToSlash(vrai)+`' "$@" ;; esac
E="$PWD/.athanor"
if [ "${CLAUDE_CODE_OAUTH_TOKEN:-}" = jeton-libre ]; then
  dit=non; for a in "$@"; do case "$a" in *"## The key changed"*) dit=oui ;; esac; [ "$av" = --append-system-prompt-file ] && grep -q '^## The key changed' "$a" && dit=oui; av=$a; done
  echo "$(date +%s) $dit" >> "$E/vues"
  if [ "$(wc -l < "$E/vues")" -eq 1 ]; then
    '`+filepath.ToSlash(bin)+`' todo wait --until $(( $(date +%s) + 12 )) >> "$E/sortie_todo" 2>&1
    echo '{"type":"result","subtype":"success","is_error":false,"num_turns":2,"duration_ms":10,"duration_api_ms":10,"usage":{"input_tokens":10,"output_tokens":1},"result":"Blocked until then."}'
    exit 0
  fi
fi
exec bash '`+filepath.ToSlash(vrai)+`' "$@"
`, 0o755)
	ecrireFichier(t, fichierConnexions(kit), `{"liste":[{"id":"plein","type":"subscription","secret":"jeton-plein","actif":true},{"id":"libre","type":"subscription","secret":"jeton-libre","actif":true}]}`, 0o600)
	ecrireFichier(t, filepath.Join(projet, ".athanor", "REQUEST.md"), "# Request\n\nBuild M1.\n", 0o644)
	ecrireFichier(t, filepath.Join(projet, ".athanor", "PLAN.md"), "# Plan\n\n- [ ] M1 : Core feature\n", 0o644)
	sortie := executerPilote(t, bin, kit, projet, faux, []string{"CLAUDE_CODE_OAUTH_TOKEN=", "QUOTA_WAIT_MIN=600"})
	at := filepath.Join(projet, ".athanor")
	vues := strings.Fields(lireTexteBrut(filepath.Join(at, "vues")))
	journal := lireTexteBrut(filepath.Join(at, "pilot.log"))
	bon := len(vues) == 4 && vues[1] == "oui" && vues[3] == "oui" && entier64Pilote(vues[2], 0)-entier64Pilote(vues[0], 0) >= 11
	if !bon || !strings.Contains(journal, "Claude has nothing to do before") || !strings.Contains(journal, "Resuming: the time has come") ||
		strings.Contains(journal, "without a new commit") || !strings.Contains(journal, "DONE") || fichierRegulierPilote(filepath.Join(at, fichierAttenteHeure)) {
		sautSiQuarantaine(t, bin)
		t.Errorf("sessions %q\ntodo: %s\npilot.log:\n%s\noutput:\n%s", vues, lireTexteBrut(filepath.Join(at, "sortie_todo")), journal, sortie)
	}
}
