package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	reEspacesPilote      = regexp.MustCompile(`\s+`)
	reVaguePlanPilote    = regexp.MustCompile(`(?im)^## +Wave|Depends on:`)
	reParalleleMaxPilote = regexp.MustCompile(`^([2-9]|10)$`)
)

func courtPilote(v any, n int) string {
	var s string
	switch x := v.(type) {
	case string:
		s = x
	case nil:
		s = "null"
	case json.RawMessage:
		s = string(x)
	default:
		b, err := json.Marshal(x)
		if err != nil {
			s = fmt.Sprint(x)
		} else {
			s = string(b)
		}
	}
	s = reEspacesPilote.ReplaceAllString(s, " ")
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

const finDirect = "  ■ End of cycle: "

// lignesEnDirectPilote: pilot.sh's afficher_en_direct (turns one JSON line of Claude's stream into readable lines).
func lignesEnDirectPilote(ligne string) []string {
	ligne = strings.TrimSpace(ligne)
	if ligne == "" || ligne[0] != '{' {
		return nil
	}
	var obj map[string]any
	dec := json.NewDecoder(strings.NewReader(ligne))
	dec.UseNumber()
	if dec.Decode(&obj) != nil || obj == nil {
		return nil
	}
	pref := "  "
	if p := obj["parent_tool_use_id"]; p != nil && p != false {
		pref = "      ↳ "
	}
	var out []string
	switch obj["type"] {
	case "assistant":
		msg := dict(obj["message"])
		if msg == nil {
			return nil
		}
		// the inputs as Claude wrote them (jq's tostring keeps the keys in their order; a Go map sorts them)
		var bruts struct {
			Message struct {
				Content []struct {
					Input json.RawMessage `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		_ = json.Unmarshal([]byte(ligne), &bruts)
		for k, raw := range liste(msg["content"]) {
			c := dict(raw)
			if c == nil {
				continue
			}
			var entreeBrute any = c["input"]
			if k < len(bruts.Message.Content) && len(bruts.Message.Content[k].Input) > 0 {
				var b bytes.Buffer
				if json.Compact(&b, bruts.Message.Content[k].Input) == nil && b.Len() > 0 && b.Bytes()[0] == '{' {
					entreeBrute = json.RawMessage(b.Bytes())
				}
			}
			switch c["type"] {
			case "text":
				if t, ok := c["text"].(string); ok && len([]rune(t)) > 0 {
					out = append(out, pref+"💬 "+courtPilote(t, 300))
				}
			case "tool_use":
				nom, _ := c["name"].(string)
				inp := dict(c["input"])
				switch nom {
				case "Bash":
					var cmd any
					if inp != nil {
						cmd = inp["command"]
					}
					out = append(out, pref+"▶ "+courtPilote(cmd, 200))
				case "Edit", "Write", "MultiEdit":
					fp := ""
					if inp != nil && inp["file_path"] != nil && inp["file_path"] != false {
						fp = fmt.Sprint(inp["file_path"])
					}
					out = append(out, pref+"✎ "+nom+" "+fp)
				case "Read":
					fp := ""
					if inp != nil && inp["file_path"] != nil && inp["file_path"] != false {
						fp = fmt.Sprint(inp["file_path"])
					}
					out = append(out, pref+"👁 Read "+fp)
				case "Agent", "Task":
					st := "?"
					var desc any = ""
					if inp != nil {
						if inp["subagent_type"] != nil && inp["subagent_type"] != false {
							st = fmt.Sprint(inp["subagent_type"])
						}
						if inp["description"] != nil && inp["description"] != false {
							desc = inp["description"]
						}
					}
					out = append(out, pref+"👥 Sub-agent "+st+": "+courtPilote(desc, 120))
				default:
					out = append(out, pref+"• "+nom+" "+courtPilote(entreeBrute, 120))
				}
			}
		}
	case "result":
		var r any = ""
		if obj["result"] != nil && obj["result"] != false {
			r = obj["result"]
		} else if obj["subtype"] != nil && obj["subtype"] != false {
			r = obj["subtype"]
		}
		out = append(out, finDirect+courtPilote(r, 300))
	}
	return out
}

func checkReussiPilote(etat, journal string, debut int64) bool {
	return checkReussiDepuis(etat, journal, 0, debut)
}

// checkReussiDepuis: the same, looked for in the log from this position on (the milestones before have their own).
func checkReussiDepuis(etat, journal string, pos, debut int64) bool {
	if b, err := os.ReadFile(journal); err == nil && bytes.Contains(b[min(pos, int64(len(b))):], []byte("CHECK: PASSED")) {
		return true
	}
	seuil := time.Unix(debut, 0)
	var meilleur string
	var meilleurTemps time.Time
	for _, racine := range []string{filepath.Join(etat, ".verif"), filepath.Join(etat, "check-logs")} {
		_ = filepath.WalkDir(racine, func(chemin string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(racine, chemin)
			prof := 0
			if rel != "." && rel != "" {
				prof = len(strings.Split(filepath.ToSlash(rel), "/"))
			}
			if d.IsDir() {
				if prof >= 2 {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			st, err := d.Info()
			if err != nil || st.Size() >= 20<<20 || st.ModTime().Before(seuil) {
				return nil
			}
			if meilleur == "" || st.ModTime().After(meilleurTemps) {
				meilleur = chemin
				meilleurTemps = st.ModTime()
			}
			return nil
		})
	}
	if meilleur == "" {
		return false
	}
	b, err := os.ReadFile(meilleur)
	if err != nil {
		return false
	}
	derniere := ""
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, "CHECK: ") {
			derniere = l
		}
	}
	return strings.Contains(derniere, "CHECK: PASSED")
}

func produitChangePilote(projet, avant, apres string) bool {
	if avant == apres {
		return false
	}
	if avant == "aucun" {
		return true
	}
	return gitP(projet, nil, "diff", "--quiet", avant, apres).Run() != nil
}

func estScriptShellPilote(chemin string) bool {
	f, err := os.Open(chemin)
	if err != nil {
		return false
	}
	defer f.Close()
	var b [2]byte
	n, _ := f.Read(b[:])
	return n == 2 && b[0] == '#' && b[1] == '!'
}

func cheminWindowsPilote(p string) string {
	p = cheminNatifPilote(p)
	if runtime.GOOS == "windows" {
		return filepath.FromSlash(p)
	}
	return p
}

func cheminMixtePilote(p string) string {
	return filepath.ToSlash(cheminWindowsPilote(p))
}

func (p *pilote) argsNatifs(args []string, prefixe string) []string {
	if !p.natif {
		return args
	}
	var out []string
	k := 0
	for i := 0; i < len(args); {
		o := args[i]
		v := ""
		if i+1 < len(args) {
			v = args[i+1]
		}
		switch o {
		case "--settings", "--mcp-config", "--plugin-dir", "--append-system-prompt-file":
			out = append(out, o, cheminMixtePilote(v))
			i += 2
		case "--append-system-prompt":
			if p.appendFichierOK {
				k++
				f := fmt.Sprintf("%s.consignes%d.md", prefixe, k)
				_ = os.WriteFile(f, []byte(v), 0o644)
				out = append(out, "--append-system-prompt-file", cheminMixtePilote(f))
			} else {
				out = append(out, o, v)
			}
			i += 2
		case "--agents":
			if p.agentsFichierOK {
				f := prefixe + ".agents.json"
				_ = os.WriteFile(f, []byte(v), 0o644)
				out = append(out, "--agents", cheminMixtePilote(f))
			} else {
				out = append(out, o, v)
			}
			i += 2
		default:
			out = append(out, o)
			i++
		}
	}
	return out
}

func (p *pilote) ciblesClaude() []string {
	if p.natif && runtime.GOOS == "windows" && estScriptShellPilote(p.claudeBin) {
		if b := trouverBashNatifPilote(); b != "" {
			return []string{b, filepath.ToSlash(p.claudeBin)}
		}
	}
	if p.natif {
		return []string{cheminWindowsPilote(p.claudeBin)}
	}
	return []string{p.claudeBin}
}

func (p *pilote) progClaude(fWin string) []string {
	cibles := p.ciblesClaude()
	if p.natif {
		exeAthanor := filepath.Join(p.kit, "Athanor.exe")
		if st, err := os.Stat(exeAthanor); err == nil && !st.IsDir() {
			prog := []string{exeAthanor, "isolate", "--stop-all"}
			if fWin != "" {
				_ = os.Remove(fWin)
				prog = append(prog, "--pid", cheminWindowsPilote(fWin))
			}
			if _, err := os.Stat(filepath.Join(p.kit, "logs", "bureau-isole")); err != nil {
				prog = append(prog, "--here")
			}
			prog = append(prog, "--")
			prog = append(prog, cibles...)
			return prog
		}
		return cibles
	}
	if x := os.Getenv("ATHANOR_X11_DIR"); x != "" && dossierExistePilote(x) {
		if bwrap, err := exec.LookPath("bwrap"); err == nil {
			a := []string{bwrap, "--dev-bind", "/", "/", "--bind", x, "/tmp/.X11-unix"}
			if r := os.Getenv("XDG_RUNTIME_DIR"); r != "" {
				l, _ := filepath.Glob(r + "/wayland-*")
				for _, s := range append(l, r+"/bus") {
					if st, err := os.Stat(s); err == nil && st.Mode()&os.ModeSocket != 0 {
						a = append(a, "--ro-bind", "/dev/null", s)
					}
				}
			}
			a = append(a, "--")
			return append(a, cibles...)
		}
	}
	return cibles
}

func (p *pilote) envClaude() []string {
	c := p.connexionActuelle()
	c.Chef = p.modeleChef(c)
	return p.envClaudeSur(c)
}

// envClaudeSur: envClaude on the connection c (a worker's), whose Chef is the model the session leads with: an AI's
// context is that model's.
func (p *pilote) envClaudeSur(c connexionClaude) []string {
	var out []string
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		// a user's variable named like a secret never reaches the pilot (I1); Claude's own connection is set below
		if strings.EqualFold(k, "PATH") || strings.EqualFold(k, "MSYS2_ARG_CONV_EXCL") || EstSecret(k) {
			continue
		}
		out = append(out, e)
	}
	out = append(out, "PATH="+p.cheminClaude)
	if p.natif {
		out = append(out, "MSYS2_ARG_CONV_EXCL=*")
	}
	return c.environnement(out) // only the chosen connection (the subscription or the API)
}

func (p *pilote) gitHead(dossier string) string {
	out, err := gitP(dossier, nil, "rev-parse", "HEAD").Output()
	if err != nil {
		return "aucun"
	}
	s := strings.TrimSpace(string(out))
	if s == "" {
		return "aucun"
	}
	return s
}

// veille: the seconds between two looks of the watchdog when far more than its interval passed (the computer
// was asleep: nothing of the pilot ran meanwhile), else 0.
func veille(precedent, maintenant int64, intervalle time.Duration) int64 {
	if saut := maintenant - precedent; precedent != 0 && saut > int64(intervalle/time.Second)+120 {
		return saut
	}
	return 0
}

func (p *pilote) relaisContexte(journal string) int {
	return int(relaisContexte(journal))
}

func (p *pilote) relaisSur(journal string) bool {
	return relaisSur(journal)
}

func (p *pilote) relaisResume(journal, handoff string) string {
	return relaisResume(journal, handoff)
}

// rienEcrit: the session that started at the commit tete has changed nothing in the project.
func (p *pilote) rienEcrit(tete string) bool {
	s, err := gitSortie(p.projet, "status", "--porcelain")
	return err == nil && strings.TrimSpace(s) == "" && p.gitHead(p.projet) == tete
}

// accepterCaptures: the project's screenshots become the reference the next ones are compared with.
func (p *pilote) accepterCaptures() {
	if exe, err := os.Executable(); err == nil {
		c := commande(exe, "screenshots", "--accept")
		c.Env = append(os.Environ(), "PROJECT="+p.projet)
		cacherFenetre(c)
		_ = c.Run()
	}
}

func (p *pilote) lancerClaudeSurveille(journal string, args []string, cadrage bool, limiteCycleMin int, relaisOK bool) int {
	fSid := filepath.Join(p.prive, "claude_sid")
	fCode := filepath.Join(p.prive, "claude_code")
	fWin := filepath.Join(p.prive, "claude_winpid")
	journalArret := filepath.Join(p.prive, "arret.log")
	args = p.argsNatifs(args, filepath.Join(p.prive, "claude"))
	prog := p.progClaude(fWin)
	for _, f := range []string{fSid, fCode, filepath.Join(p.prive, "cycle_arrete"), filepath.Join(p.prive, "cycle_clos"), filepath.Join(p.prive, "cycle_relais"), fichierFinCycle(p.etat)} {
		_ = os.Remove(f)
	}
	tete := p.gitHead(p.projet)
	cochesDebut := p.cochesPlan()
	cochesEnvoi, jalonEnvoi, dernierEnvoi := cochesDebut, int64(0), int64(0) // the push as soon as a milestone is committed
	_ = os.WriteFile(journal, nil, 0o644)

	// Native Windows: Claude writes its stream straight into its log file, never into a pipe (a pipe can
	// stall Claude's write of an image's long line for good); the live display reads the file as it grows.
	direct := p.natif || os.Getenv("JOURNAL_DIRECT") == "1"
	fFin := filepath.Join(p.prive, "claude_fin")
	_ = os.Remove(fFin)
	var pr, pw, jDirect *os.File
	var err error
	if direct {
		// not O_APPEND: on Windows that opens the file for appending only (FILE_APPEND_DATA without
		// FILE_WRITE_DATA), and some programs writing to such an inherited handle fail (Git Bash's do): the
		// log stayed empty and every cycle was taken for an error. The file was just emptied: position 0.
		if jDirect, err = os.OpenFile(journal, os.O_WRONLY|os.O_CREATE, 0o644); err != nil {
			return 1
		}
	} else if pr, pw, err = os.Pipe(); err != nil {
		return 1
	}
	cmd := commande(prog[0], append(prog[1:], args...)...)
	cmd.Dir = p.projet
	if direct {
		cmd.Stdout, cmd.Stderr = jDirect, jDirect
	} else {
		cmd.Stdout, cmd.Stderr = pw, pw
	}
	cmd.Env = p.envClaude()
	preparerSessionClaude(cmd)
	if err := cmd.Start(); err != nil {
		if direct {
			jDirect.Close()
		} else {
			pw.Close()
			pr.Close()
		}
		assainirAtelier(p.etat)
		return 127
	}
	if direct {
		jDirect.Close()
	} else {
		pw.Close()
	}
	pid := cmd.Process.Pid
	_ = os.WriteFile(fSid, []byte(strconv.Itoa(pid)+"\n"), 0o644)
	if p.natif {
		if _, err := os.Stat(fWin); err != nil {
			_ = os.WriteFile(fWin, []byte(strconv.Itoa(pid)+"\n"), 0o644)
		}
	}

	attendu := make(chan struct{})
	go func() {
		defer p.recupererPanique()
		defer close(attendu)
		err := cmd.Wait()
		code := 0
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() >= 0 {
				code = ee.ExitCode()
			} else {
				code = 1
			}
		}
		_ = os.WriteFile(fCode, []byte(strconv.Itoa(code)+"\n"), 0o644)
	}()

	fluxDone := make(chan struct{})
	affichageFini := make(chan struct{})
	if direct {
		go func() { <-attendu; close(fluxDone) }()
		go func() {
			defer p.recupererPanique()
			defer close(affichageFini)
			suivreJournal(journal, fFin, os.Stdout, 250*time.Millisecond, 6*time.Hour)
		}()
	} else {
		close(affichageFini)
	}
	lu := make(chan struct{})
	if !direct {
		// the stream ends once Claude's output is closed AND Claude's exit code is written: the end of the
		// output alone can come first (the code would be read missing, the cycle taken for an error)
		go func() { <-lu; <-attendu; close(fluxDone) }()
	}
	go func() {
		defer p.recupererPanique()
		if direct {
			return
		}
		defer close(lu)
		defer pr.Close()
		jf, _ := os.OpenFile(journal, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if jf != nil {
			defer jf.Close()
		}
		br := bufio.NewReaderSize(pr, 64<<10)
		var fin finEnAttente // travail_fond.go
		defer fin.finir(os.Stdout)
		for {
			b, err := br.ReadBytes('\n')
			if len(b) > 0 {
				if jf != nil {
					_, _ = jf.Write(b)
				}
				fin.ecrire(os.Stdout, lignesEnDirectPilote(string(b)))
			}
			if err != nil {
				break
			}
		}
	}()

	debut := time.Now().Unix()
	defer os.Remove(fichierFinCycle(p.etat))
	var aClore, fondVu int64 // the cycle ends as soon as nothing runs in the background any more; waited for since (fond_arret.go)
	var refusVu int64
	refus := false // stopped on a refusal: judged as a session that ended by itself on it
	var jalonVu, finVu, relaisVu, dernierCtx, dernierQuota, dernierVerrou, dernierGH int64
	// the computer put to sleep: its sleep counts neither as Claude's silence nor in the cycle's time
	var precedent, reveil, dormi int64
	var distant int64 // what the compute server took, its queue included: not the cycle's time either, up to one more cycle
	motif := ""
	intervalle := time.Duration(max(1, p.watchInterval)) * time.Second

boucleSurveillance:
	for {
		avant := time.Now().Unix()
		select {
		case <-fluxDone:
			break boucleSurveillance
		case <-p.arretCh:
			p.quitterSurSignal()
		case <-time.After(intervalle):
		}
		select {
		case <-fluxDone:
			break boucleSurveillance
		default:
		}
		maintenant := time.Now().Unix()
		if saut := veille(precedent, maintenant, intervalle); saut > 0 {
			dormi += saut
			reveil = maintenant
			if veille(avant, maintenant, intervalle) > 0 { // else this loop's own work was slow (a push, a computer short of memory)
				p.log(fmt.Sprintf("The computer was asleep for %d min: the cycle goes on.", saut/60))
			}
		}
		if precedent != 0 && veille(precedent, maintenant, intervalle) == 0 && distant < int64(p.cycleMaxMin*p.secondsPerMinute) && distantEnCours(p.etat) {
			distant += maintenant - precedent
		}
		precedent = maintenant
		p.conclureNotes(false)
		if maintenant-dernierGH >= 60 { // the push failed and was done by hand meanwhile: the yellow line goes
			dernierGH = maintenant
			if p.githubRepare() {
				p.statut(p.dernierEtat)
			}
		}
		derniere := debut
		if st, err := os.Stat(journal); err == nil {
			derniere = st.ModTime().Unix()
		}
		derniere = max(derniere, reveil)
		if st, err := os.Stat(fCode); err == nil && st.Size() > 0 {
			if finVu == 0 {
				finVu = maintenant
			}
		}
		limiteMin := p.cycleMaxMin
		if limiteCycleMin > 0 {
			limiteMin = limiteCycleMin
		}
		if finVu != 0 && maintenant-finVu >= 30 {
			arreterSessionClaude(true, fSid, fWin, journalArret)
			break
		} else if gel := min(p.idleMaxMin, 10); maintenant-derniere >= int64(gel*p.secondsPerMinute) && imageGeleeOK(journal) && silencieux(journal, derniere) {
			// Claude Code silent right after receiving an image: it froze on it (large images, athanor images);
			// 10 minutes are enough to tell, a session that works writes something long before
			kb, _ := imageGelee(journal)
			motif = fmt.Sprintf("no activity for %d min, right after an image of %d KB", gel, kb)
		} else if maintenant-derniere >= int64(p.secondsPerMinute) && maintenant-refusVu >= int64(p.secondsPerMinute) && p.refuseAvecFond(journal, &refusVu, maintenant) {
			motif, refus = "Claude was refused (limit, credit or connection) and only its background work kept the session open", true
			p.log("Claude was refused (limit, credit or connection): the session ends now, without waiting for what runs in the background.")
		} else if maintenant-derniere >= int64(p.idleMaxMin*p.secondsPerMinute) && silencieux(journal, derniere) {
			motif = fmt.Sprintf("no activity for %d min", p.idleMaxMin)
		} else if maintenant-debut-dormi-distant >= int64(limiteMin*p.secondsPerMinute) {
			if limiteCycleMin > 0 {
				motif = fmt.Sprintf("framing time box of %d min spent", limiteCycleMin)
			} else {
				motif = fmt.Sprintf("cycle longer than %d min", p.cycleMaxMin)
			}
		} else if p.closeAfterMilestone == "1" {
			if jalonVu == 0 && aClore == 0 {
				h := p.gitHead(p.projet)
				c := p.cochesPlan()
				if h != tete && c > cochesDebut {
					clos, toutDeSuite := p.clotCycle(journal, tete, h, c-cochesDebut, debut, maintenant-debut-dormi)
					if toutDeSuite {
						aClore = maintenant
					} else if clos {
						jalonVu = maintenant
					}
				}
			}
			if aClore != 0 {
				if p.attendFond(journal, aClore, maintenant, true) {
					fondVu = aClore
				} else {
					motif = "milestone delivered and committed"
					_ = os.WriteFile(filepath.Join(p.prive, "cycle_clos"), nil, 0o644)
				}
			}
			if jalonVu != 0 {
				ecart := maintenant - jalonVu
				verifie := true
				teteJ, posJ, debutJ := tete, int64(0), debut // the last milestone alone, in a cycle of several
				if ch := p.chaine; ch != nil && ch.faits > 0 {
					teteJ, posJ, debutJ = ch.tete, ch.pos, ch.depuis
				}
				if fichierRegulierPilote(filepath.Join(p.etat, "check.sh")) && produitChangePilote(p.projet, teteJ, p.gitHead(p.projet)) && !checkReussiDepuis(p.etat, journal, posJ, debutJ) {
					verifie = false
				}
				propre := func() bool {
					return gitP(p.projet, nil, "diff", "--quiet", "--no-ext-diff", "--no-textconv", "HEAD").Run() == nil
				}
				if ecart < 1200 && !(verifie && (ecart >= 600 || (ecart >= 120 && propre()))) {
					// Claude finishes its answer
				} else if p.attendFond(journal, jalonVu, maintenant, true) {
					fondVu = jalonVu
				} else {
					motif = "milestone delivered and committed"
					_ = os.WriteFile(filepath.Join(p.prive, "cycle_clos"), nil, 0o644)
				}
			}
		}
		// a milestone ticked and committed: pushed now (the tree clean, or 10 min later), not at the end of
		// the cycle, which may come much later (the parallel verification merges several)
		if motif == "" && !cadrage && maintenant-dernierEnvoi >= 30 {
			dernierEnvoi = maintenant
			if c := p.cochesPlan(); c > cochesEnvoi && p.gitHead(p.projet) != tete {
				if jalonEnvoi == 0 {
					jalonEnvoi = maintenant
				}
				if maintenant-jalonEnvoi >= 600 || gitP(p.projet, nil, "diff", "--quiet", "--no-ext-diff", "--no-textconv", "HEAD").Run() == nil {
					cochesEnvoi, jalonEnvoi = c, 0
					p.githubPousserNouveau()
				}
			}
		}
		if motif == "" && p.relayContextK > 0 && relaisOK && !cadrage && jalonVu == 0 && aClore == 0 && (maintenant-dernierCtx >= 60 || relaisVu != 0 && maintenant-dernierCtx >= 15) {
			ctx := p.relaisContexte(journal)
			if ctx > 0 { // a session that has not answered yet is read again at the next tick: its log is still tiny
				dernierCtx = maintenant
			}
			if ctx >= p.relayContextK*1000 && relaisVu == 0 && p.relaisMaxK > p.relayContextK && p.rienEcrit(tete) {
				p.log(fmt.Sprintf("Context at %dk tokens, but this session has only read so far: it goes on, up to %dk, rather than have a fresh one read it all again.", ctx/1000, p.relaisMaxK))
				p.relayContextK = p.relaisMaxK
			}
			if ctx >= p.relayContextK*1000 {
				if relaisVu == 0 {
					relaisVu = maintenant
				}
				if p.attendFond(journal, relaisVu, maintenant, false) {
					fondVu = relaisVu
				} else if p.relaisSur(journal) || maintenant-relaisVu >= int64(10*p.secondsPerMinute) {
					res := p.relaisResume(journal, filepath.Join(p.etat, "HANDOFF.md"))
					_ = os.WriteFile(filepath.Join(p.prive, "relais.md"), []byte(res), 0o644)
					_ = os.WriteFile(filepath.Join(p.prive, "relais_k"), []byte(strconv.Itoa(ctx/1000)+"\n"), 0o644)
					_ = os.WriteFile(filepath.Join(p.prive, "cycle_relais"), nil, 0o644)
					motif = fmt.Sprintf("context full (%dk tokens): a fresh session takes over", ctx/1000)
				}
			} else if relaisVu != 0 && ctx > 0 { // compacted while the pilot waited: the session goes on
				relaisVu = 0
				_ = os.Remove(fichierFinCycle(p.etat))
			}
		}
		if (p.robloxMCP || p.unrealMCP || p.blenderMCP || p.mcpProgrammes) && maintenant-dernierVerrou >= 300 {
			dernierVerrou = maintenant
			if processusTourne("LogonUI.exe") {
				if !p.verrouVu {
					p.log("Windows session locked: the programs your MCP servers drive (Roblox Studio, Unreal, Blender…) draw nothing until you unlock it (captures, play tests). Claude goes on with what needs no image.")
				}
				p.verrouVu = true
			} else if p.verrouVu {
				p.verrouVu = false
				p.log("Windows session unlocked: the programs draw again.")
			}
		}
		if motif == "" && maintenant-dernierQuota >= 60 { // (seuilQuota: nothing without a rule, the kit's or the project's)
			dernierQuota = maintenant
			lq := p.seuilQuota()
			if strings.HasPrefix(lq, "maintenant\t") {
				idx := strings.LastIndexByte(lq, '\t')
				motif = "quota threshold reached: " + lq[idx+1:]
			}
		}
		if motif != "" {
			if !refus {
				_ = os.WriteFile(filepath.Join(p.prive, "cycle_arrete"), []byte(motif+"\n"), 0o644)
			}
			p.transmettreFond(journal, fondVu)
			arreterSessionClaude(false, fSid, fWin, journalArret)
			select {
			case <-fluxDone:
			case <-p.arretCh:
				p.quitterSurSignal()
			case <-time.After(10 * time.Second):
			}
			arreterSessionClaude(true, fSid, fWin, journalArret)
			break
		}
	}

	attente := 0
	for {
		select {
		case <-fluxDone:
			goto fluxTermine
		case <-p.arretCh:
			p.quitterSurSignal()
		case <-time.After(5 * time.Second):
			attente += 5
			if attente%60 == 0 {
				if attente == 60 {
					m := ""
					if motif != "" {
						m = " (" + motif + ")"
					}
					p.log(fmt.Sprintf("Cycle %d: Claude is still running after the stop%s; the pilot keeps stopping it (taskkill output: arret.log in the pilot's folder).", p.cycle, m))
				}
				arreterSessionClaude(true, fSid, fWin, journalArret)
			}
		}
	}
fluxTermine:
	_ = os.WriteFile(fFin, nil, 0o644) // the live display shows the end of the log, then stops
	select {
	case <-affichageFini:
	case <-time.After(3 * time.Second):
	}
	if attente >= 60 {
		p.log(fmt.Sprintf("Cycle %d: Claude stopped after %d min of attempts.", p.cycle, attente/60))
	}
	arreterSessionClaude(true, fSid, fWin, journalArret)
	_ = os.Remove(fWin)
	_ = os.Remove(fSid) // its pid, soon another program's: a later stop would kill that one (taskkill /T)
	assainirAtelier(p.etat)
	if b, err := os.ReadFile(fCode); err == nil && strings.TrimSpace(string(b)) != "" {
		return entierPilote(strings.TrimSpace(string(b)), 1)
	}
	return 124
}

// livraisonANoter (M315): the delivery mark is missing or older than the report that says DONE. A start on a
// project already delivered leaves its mark: rewritten, the app would take the next saved work for a delivery and
// put it online before it is finished (relais_jalon.go, noterLivraison).
func livraisonANoter(etat string) bool {
	m, errM := os.Stat(filepath.Join(etat, "done", ".last-delivery"))
	r, errR := os.Stat(filepath.Join(etat, "FINAL_REPORT.md"))
	return errM != nil || errR != nil || r.ModTime().After(m.ModTime())
}

func fichierRegulierPilote(chemin string) bool {
	st, err := os.Stat(chemin)
	return err == nil && st.Mode().IsRegular()
}

func dossierExistePilote(chemin string) bool {
	st, err := os.Stat(chemin)
	return err == nil && st.IsDir()
}

func tailleFichierPilote(chemin string) int64 {
	st, err := os.Stat(chemin)
	if err != nil {
		return 0
	}
	return st.Size()
}

func (p *pilote) rangerSolutions(fichier, quoi string) {
	_ = lancerSolutions([]string{"tidy", fichier, quoi})
}

// prendreReglagesProjet: the models of the cycle that starts, the project's own (Manage › Working mode › Models,
// its .athanor/.env: modeles_projet.go) over the ones of Settings; read once per cycle, a change during a cycle
// waits for the next one.
func (p *pilote) prendreReglagesProjet() {
	p.appliquerModelesProjet(false)
}

func (p *pilote) preparerEquipe() {
	p.prendreReglagesProjet()
	dossierAgents := filepath.Join(p.prive, "agents")

	for _, l := range equipeImporter(p.kit, p.projet) {
		if l != "" {
			p.log(l)
		}
	}
	_ = os.Setenv("SUBAGENT_MODEL", p.subagentModel)
	_ = os.Setenv("CHEAP_MODEL", p.cheapModel)
	p.agentsJSON = strings.TrimSpace(avecPonytailAgents(equipeJSON(p.kit, p.projet, dossierAgents, false)))
	if p.agentsJSON == "" {
		p.agentsJSON = "{}"
	}
	_ = equipeFiche(p.kit, p.projet, dossierAgents)
}

func (p *pilote) unrealDepuisMCP() {
	p.unrealMCP = false
	b, err := os.ReadFile(filepath.Join(p.prive, "mcp.json"))
	if err == nil {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			if u, ok := texte(dict(dict(m["mcpServers"])["unreal"])["url"]); ok && u != "" {
				p.unrealMCP = true
				p.unrealURL = u
				if u != p.unrealPrecedent {
					p.log("Unreal MCP: " + u)
				}
				p.unrealPrecedent = u
			}
		}
	}
	if p.unrealMCP {
		_ = os.Setenv("UNREAL_MCP", "1")
		_ = os.Setenv("UNREAL_MCP_URL", p.unrealURL)
	} else {
		_ = os.Setenv("UNREAL_MCP", "0")
	}
}

func (p *pilote) robloxDepuisMCP() {
	p.robloxMCP = false
	b, err := os.ReadFile(filepath.Join(p.prive, "mcp.json"))
	if err == nil {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			for k, raw := range dict(m["mcpServers"]) {
				if strings.Contains(strings.ToLower(k), "roblox") {
					p.robloxMCP = true
					break
				}
				var as []string
				for _, a := range liste(dict(raw)["args"]) {
					as = append(as, fmt.Sprint(a))
				}
				if regexp.MustCompile(`(?i)Roblox\\mcp\.bat`).MatchString(strings.Join(as, " ")) {
					p.robloxMCP = true
					break
				}
			}
		}
	}
	if p.robloxMCP {
		_ = os.Setenv("ROBLOX_MCP", "1")
	} else {
		_ = os.Setenv("ROBLOX_MCP", "0")
	}
}

func (p *pilote) blenderDepuisMCP() {
	p.blenderMCP = false
	p.mcpProgrammes = false
	fOuvrir := filepath.Join(p.prive, "ouvrir.json")
	if tailleFichierPilote(fOuvrir) > 0 {
		p.mcpProgrammes = true
	} else {
		_ = os.Remove(fOuvrir)
	}
	geres := map[string]bool{}
	if b, err := os.ReadFile(fOuvrir); err == nil {
		var l []map[string]any
		if json.Unmarshal(b, &l) == nil {
			for _, o := range l {
				if id, ok := o["id"].(string); ok {
					geres[id] = true
				}
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(p.prive, "mcp.json")); err == nil {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			for k := range dict(m["mcpServers"]) {
				if strings.Contains(strings.ToLower(k), "blender") && !geres[k] {
					p.blenderMCP = true
					break
				}
			}
		}
	}
	if p.blenderMCP {
		_ = os.Setenv("BLENDER_MCP", "1")
	} else {
		_ = os.Setenv("BLENDER_MCP", "0")
	}
	if p.mcpProgrammes {
		_ = os.Setenv("MCP_PROGRAMMES", "1")
	} else {
		_ = os.Setenv("MCP_PROGRAMMES", "0")
	}
}

// fichierEveil: this pilot's own: with one name for all, the keep-awake program of a pilot started again at once took
// the new one's file for its own and stayed beside it.
func (p *pilote) fichierEveil() string {
	return filepath.Join(p.prive, "eveil-"+strconv.Itoa(os.Getpid()))
}

func (p *pilote) demarrerEveil() {
	eveil := p.fichierEveil()
	anciens, _ := filepath.Glob(filepath.Join(p.prive, "eveil*")) // an earlier pilot's: its program ends within 20 s
	for _, f := range anciens {
		_ = os.Remove(f)
	}
	exeAthanor := filepath.Join(p.kit, "Athanor.exe")
	windows := fichierRegulierPilote(exeAthanor) && (p.natif || interopWindows())
	if p.keepAwake == "0" && !windows {
		return
	}
	// Windows: Athanor.exe keep-awake also guards the mouse against the programs of Claude's desktop
	// (garde_souris_windows.go), even with KEEP_AWAKE=0 ("aucun": nothing else)
	mode := "system"
	if p.keepAwake == "0" {
		mode = "aucun"
	}
	_ = os.WriteFile(eveil, []byte(mode+"\n"), 0o644)
	if windows {
		argEveil := eveil
		if !p.natif {
			if w := wslpathW(eveil); w != "" {
				argEveil = w
			}
		}
		cmd := commande(exeAthanor, "keep-awake", argEveil)
		// never the project's folder: it outlives the pilot by up to 25 s and would hold it (no rename, no removal)
		cmd.Dir = p.kit
		if !p.natif && dossierExistePilote("/mnt/c") {
			cmd.Dir = "/mnt/c"
		}
		cacherFenetre(cmd)
		_ = cmd.Start()
		if cmd.Process != nil {
			go func() { _ = cmd.Wait() }()
		}
		return
	}
	// macOS: caffeinate holds the sleep off as long as this pilot runs (-w), the screen too with KEEP_AWAKE=screen
	if c, err := exec.LookPath("caffeinate"); err == nil && runtime.GOOS == "darwin" {
		opts := "-ims"
		if p.keepAwake == "screen" {
			opts = "-imsd"
		}
		cmd := commande(c, opts, "-w", strconv.Itoa(os.Getpid()))
		_ = cmd.Start()
		if cmd.Process != nil {
			go func() { _ = cmd.Wait() }()
		}
		return
	}
	if _, err := exec.LookPath("systemd-inhibit"); err == nil {
		cmd := commande("systemd-inhibit", "--what=sleep:idle", "--who=Athanor", "--why=Athanor: a pilot is running", "--mode=block", "tail", fmt.Sprintf("--pid=%d", os.Getpid()), "-f", "/dev/null")
		_ = cmd.Start()
		if cmd.Process != nil {
			go func() { _ = cmd.Wait() }()
		}
		return
	}
	_ = os.Remove(eveil)
}

func (p *pilote) modeEveil() {
	eveil := p.fichierEveil()
	if !fichierRegulierPilote(eveil) {
		return
	}
	m := "system"
	if p.keepAwake == "0" {
		m = "aucun"
	} else if p.keepAwake == "screen" || (p.keepAwake == "1" && (p.robloxMCP || p.unrealMCP || p.blenderMCP || p.mcpProgrammes)) {
		m = "screen"
	}
	if lireTexteCourt(eveil) != m {
		_ = os.WriteFile(eveil, []byte(m+"\n"), 0o644)
	}
}

func (p *pilote) preparerExtensions() {
	var r string

	choix := choixDuProjetKit(p.kit, p.projet)
	_ = os.MkdirAll(p.prive, 0o755)
	skills := construirePlugin(p.kit, choix, p.prive)
	plugins := construirePlugins(p.kit, choix, p.prive)
	mcp, notes := construireMCP(p.kit, choix, filepath.Join(p.prive, "mcp.json"), p.projet, "")
	notes = append(notes, construireOuvertures(p.kit, mcp, filepath.Join(p.prive, "ouvrir.json"), p.projet)...)
	aucun := func(l []string) string {
		if len(l) == 0 {
			return "none"
		}
		return strings.Join(l, ", ")
	}
	r = "skills: " + aucun(skills) + " · plugins: " + aucun(plugins) + " · MCP: " + aucun(mcp)
	if len(notes) > 0 {
		r += " · " + strings.Join(notes, "; ")
	}

	p.pluginAthanor = ""
	p.pluginsDirs = nil
	if fichierRegulierPilote(filepath.Join(p.prive, "plugin", ".claude-plugin", "plugin.json")) {
		if p.pluginDirOK {
			p.pluginAthanor = filepath.Join(p.prive, "plugin")
		} else {
			r += " (skills ignored: this Claude Code version has no --plugin-dir, update it with repair)"
		}
	}
	if entrees, err := os.ReadDir(filepath.Join(p.prive, "plugins")); err == nil {
		for _, e := range entrees {
			d := filepath.Join(p.prive, "plugins", e.Name())
			if !estLien(d) && fichierRegulierPilote(filepath.Join(d, ".claude-plugin", "plugin.json")) && p.pluginDirOK {
				p.pluginsDirs = append(p.pluginsDirs, d)
			}
		}
	}
	if r != "" && r != p.extensionsAvant {
		p.log("Skills & MCP: " + r)
	}
	p.extensionsAvant = r
	p.unrealDepuisMCP()
	p.robloxDepuisMCP()
	p.blenderDepuisMCP()
	p.modeEveil()
}

var ecranVariablesPilote = []string{
	"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "DBUS_SESSION_BUS_ADDRESS",
	"XDG_SESSION_TYPE", "GDK_BACKEND", "QT_QPA_PLATFORM", "SDL_VIDEODRIVER", "ELECTRON_OZONE_PLATFORM_HINT",
}

func (p *pilote) arreterEcran() {
	if p.ecranCmd != nil && p.ecranCmd.Process != nil {
		_ = p.ecranCmd.Process.Kill()
		p.ecranCmd = nil
	}
	_ = os.Remove(filepath.Join(p.prive, "ecran"))
	if os.Getenv("ATHANOR_X11_DIR") != "" {
		_ = os.Unsetenv("ATHANOR_X11_DIR")
		for _, v := range ecranVariablesPilote {
			if val, ok := p.ecranAvant[v]; ok {
				_ = os.Setenv(v, val)
			} else {
				_ = os.Unsetenv(v)
			}
		}
	}
}

func (p *pilote) preparerEcran() {
	if p.natif || !fichierRegulierPilote(filepath.Join(p.kit, "logs", "bureau-isole")) || p.ecranImposs {
		p.arreterEcran()
		return
	}
	if _, err := exec.LookPath("Xvfb"); err != nil {
		if !p.ecranSignale {
			p.log("Claude's screen: Xvfb is missing (Setup & health -> Install everything): Linux windows open on your screen.")
			p.ecranSignale = true
		}
		p.arreterEcran()
		return
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		if !p.ecranSignale {
			p.log("Claude's screen: Xvfb is missing (Setup & health -> Install everything): Linux windows open on your screen.")
			p.ecranSignale = true
		}
		p.arreterEcran()
		return
	}
	vivant := p.ecranCmd != nil && p.ecranCmd.Process != nil && processusVivantPilote(p.ecranCmd.Process.Pid)
	if !vivant {
		p.arreterEcran()
		tmp := os.Getenv("TMPDIR")
		if tmp == "" {
			tmp = "/tmp"
		}
		dir := filepath.Join(tmp, fmt.Sprintf("athanor-ecran-%d-%s", os.Getuid(), filepath.Base(p.prive)))
		_ = os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			p.log("Claude's screen: cannot create " + dir + ".")
			return
		}
		n := 90
		for n = 90; n <= 189; n++ {
			if _, err := os.Lstat(fmt.Sprintf("/tmp/.X%d-lock", n)); os.IsNotExist(err) {
				break
			}
		}
		fLog, _ := os.OpenFile(filepath.Join(p.prive, "ecran.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		cmd := commande("bwrap", "--dev-bind", "/", "/", "--bind", dir, "/tmp/.X11-unix", "--die-with-parent", "--",
			"Xvfb", fmt.Sprintf(":%d", n), "-screen", "0", "1920x1080x24", "-nolisten", "tcp", "-nolisten", "local", "-nolock")
		if fLog != nil {
			cmd.Stdout = fLog
			cmd.Stderr = fLog
		}
		if err := cmd.Start(); err != nil {
			if fLog != nil {
				fLog.Close()
			}
			p.log(fmt.Sprintf("Claude's screen: Xvfb did not start (see %s/ecran.log): Linux windows open on your screen.", p.prive))
			p.ecranImposs = true
			return
		}
		if fLog != nil {
			fLog.Close()
		}
		p.ecranCmd = cmd
		go func() { _ = cmd.Wait() }()
		pret := false
		for i := 0; i < 50; i++ {
			if st, err := os.Stat(filepath.Join(dir, fmt.Sprintf("X%d", n))); err == nil && st.Mode()&os.ModeSocket != 0 {
				pret = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !pret {
			p.log(fmt.Sprintf("Claude's screen: Xvfb did not start (see %s/ecran.log): Linux windows open on your screen.", p.prive))
			_ = cmd.Process.Kill()
			p.ecranCmd = nil
			p.ecranImposs = true
			return
		}
		testCmd := commande("bwrap", "--dev-bind", "/", "/", "--bind", dir, "/tmp/.X11-unix", "--",
			"bwrap", "--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc", "--unshare-net", "--", "true")
		if testCmd.Run() != nil {
			p.log("Claude's screen: the system sandbox cannot run inside it on this system: Linux windows open on your screen.")
			_ = cmd.Process.Kill()
			p.ecranCmd = nil
			p.ecranImposs = true
			return
		}
		_ = os.WriteFile(filepath.Join(p.prive, "ecran"), []byte(fmt.Sprintf("%d %s\n", n, dir)), 0o644)
		p.log(fmt.Sprintf("Claude's screen ready: Linux windows open there (:%d), never on your screen.", n))
	}
	b, err := os.ReadFile(filepath.Join(p.prive, "ecran"))
	if err != nil {
		return
	}
	champs := strings.Fields(string(b))
	if len(champs) < 2 {
		return
	}
	n, dir := champs[0], champs[1]
	_ = os.Setenv("ATHANOR_X11_DIR", dir)
	_ = os.Setenv("DISPLAY", ":"+n)
	_ = os.Setenv("XDG_SESSION_TYPE", "x11")
	_ = os.Setenv("GDK_BACKEND", "x11")
	_ = os.Setenv("QT_QPA_PLATFORM", "xcb")
	_ = os.Setenv("SDL_VIDEODRIVER", "x11")
	_ = os.Setenv("ELECTRON_OZONE_PLATFORM_HINT", "x11")
	for _, v := range []string{"WAYLAND_DISPLAY", "XAUTHORITY", "DBUS_SESSION_BUS_ADDRESS"} {
		_ = os.Unsetenv(v)
	}
}

func (p *pilote) robloxProjetRojo() string {
	def := filepath.Join(p.projet, "default.project.json")
	if fichierRegulierPilote(def) {
		return def
	}
	var trouve string
	_ = filepath.WalkDir(p.projet, func(chemin string, d fs.DirEntry, err error) error {
		if err != nil || trouve != "" {
			return nil
		}
		rel, _ := filepath.Rel(p.projet, chemin)
		prof := 0
		if rel != "." && rel != "" {
			prof = len(strings.Split(filepath.ToSlash(rel), "/"))
		}
		if d.IsDir() {
			if chemin != p.projet && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "build" || d.Name() == "Packages" || prof >= 2) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && strings.HasSuffix(d.Name(), ".project.json") {
			trouve = chemin
		}
		return nil
	})
	return trouve
}

func (p *pilote) robloxPlaceStudio(rojoF string) string {
	nom := ""
	if b, err := os.ReadFile(rojoF); err == nil {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			if s, ok := m["name"].(string); ok {
				var sb strings.Builder
				for _, r := range s {
					if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
						sb.WriteRune(r)
						if sb.Len() >= 60 {
							break
						}
					}
				}
				nom = sb.String()
			}
		}
	}
	if nom == "" {
		nom = "place"
	}
	return filepath.Join(p.projet, ".athanor", "studio", nom+".rbxl")
}

func (p *pilote) robloxSyncDemarrer() {
	if p.syncCmd != nil && p.syncCmd.Process != nil && processusVivantPilote(p.syncCmd.Process.Pid) {
		return
	}
	fLog, _ := os.OpenFile(filepath.Join(p.prive, "roblox-sync.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	var cmd *exec.Cmd

	if exe, err := os.Executable(); err == nil {
		cmd = commande(exe, "roblox-sync", "serve", p.projet, filepath.Join(p.prive, "pilot.pid"))
	}
	if cmd != nil {
		if fLog != nil {
			cmd.Stdout = fLog
			cmd.Stderr = fLog
		}
		cacherFenetre(cmd)
		if cmd.Start() == nil {
			p.syncCmd = cmd
			go func() { _ = cmd.Wait() }()
		}
	}
	if fLog != nil {
		fLog.Close()
	}
	if !p.syncAnnonce {
		p.syncAnnonce = true
		p.log("Roblox Studio: Rojo project, the scripts reach the open Studio live (.athanor/studio/SYNC.luau), without restarting it.")
	}
}

func (p *pilote) preparerCycle() {
	exe, errExe := os.Executable()
	if errExe == nil {
		cmd := commande(exe, "archive")
		cmd.Env = append(os.Environ(), "PROJECT="+p.projet)
		cacherFenetre(cmd)
		if out, err := cmd.CombinedOutput(); err == nil && bytes.Contains(out, []byte(" archived")) {
			p.log("Archiving: " + strings.ReplaceAll(strings.TrimSpace(string(out)), "\n", " "))
		}
		cmdMap := commande(exe, "map")
		cmdMap.Env = append(os.Environ(), "PROJECT="+p.projet)
		cacherFenetre(cmdMap)
		_ = cmdMap.Run()
	} else if athanorBin, err := exec.LookPath("athanor"); err == nil {
		cmd := commande(athanorBin, "archive")
		cmd.Env = append(os.Environ(), "PROJECT="+p.projet)
		cacherFenetre(cmd)
		if out, err := cmd.CombinedOutput(); err == nil && bytes.Contains(out, []byte(" archived")) {
			p.log("Archiving: " + strings.ReplaceAll(strings.TrimSpace(string(out)), "\n", " "))
		}
		cmdMap := commande(athanorBin, "map")
		cmdMap.Env = append(os.Environ(), "PROJECT="+p.projet)
		cacherFenetre(cmdMap)
		_ = cmdMap.Run()
	}

	// a task made by an older version runs powershell.exe: its console window opens (in Windows Terminal) and takes
	// the focus at every run; the health check asks for Repair (one UAC prompt), until then the cycle leaves it alone
	if (p.natif || interopWindows()) && tacheAdminAJour(p.kit) {
		sch := "schtasks.exe"
		if runtime.GOOS == "windows" {
			sch = "schtasks"
		}
		c := commande(sch, "/run", "/tn", "Athanor - installations")
		if runtime.GOOS != "windows" && dossierExistePilote("/mnt/c") {
			c.Dir = "/mnt/c"
		}
		c.Env = append(os.Environ(), "MSYS2_ARG_CONV_EXCL=*")
		cacherFenetre(c)
		_ = c.Run()
	}

	if p.unrealMCP {
		uproject := fichierDuProjet(p.projet, []string{"*.uproject"})
		if uproject != "" {
			url := p.unrealURL
			if url == "" {
				url = "http://127.0.0.1:8000/mcp"
			}
			cl := &http.Client{Timeout: 3 * time.Second}
			resp, err := cl.Get(url)
			if resp != nil {
				resp.Body.Close()
			}
			if err != nil {
				p.log(fmt.Sprintf("Opening the Unreal editor (%s) for the MCP server…", filepath.Base(uproject)))
				c := p.commandePasserelle("unreal-editor", "--wait-mcp", uproject)
				fLog, _ := os.OpenFile(filepath.Join(p.prive, "pilot.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
				if fLog != nil {
					c.Stdout = fLog
					c.Stderr = fLog
				}
				if c.Run() != nil {
					p.log("Unreal MCP unavailable for this cycle.")
				}
				if fLog != nil {
					fLog.Close()
				}
			}
		}
	}

	if p.robloxMCP {
		place := ""
		if rojoF := p.robloxProjetRojo(); rojoF != "" {
			p.robloxSyncDemarrer()
			place = p.robloxPlaceStudio(rojoF)
			if !studioRobloxOuvert() {
				c := p.commandePasserelleInterne("rojo-build", rojoF, place)
				fLog, _ := os.OpenFile(filepath.Join(p.prive, "pilot.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
				if fLog != nil {
					c.Stderr = fLog
				}
				cacherFenetre(c)
				if c.Run() != nil {
					p.log("Roblox Studio: rojo build failed (see the pilot's log), Studio opens on the place built last.")
					if !fichierRegulierPilote(place) {
						place = ""
					}
				}
				if fLog != nil {
					fLog.Close()
				}
			}
		}
		if place == "" {
			place = fichierDuProjet(p.projet, []string{"*.rbxl", "*.rbxlx"})
		}
		if place != "" {
			c := p.commandePasserelle("roblox-studio", "--wait", place)
			out, _ := c.CombinedOutput()
			s := string(out)
			switch {
			case strings.Contains(s, "already open"):
			case strings.Contains(s, "started"):
				p.log(fmt.Sprintf("Roblox Studio opened on %s for its MCP server.", filepath.Base(place)))
			default:
				lignes := strings.Split(strings.TrimSpace(s), "\n")
				derniere := lignes[len(lignes)-1]
				p.log("Roblox Studio unavailable for this cycle: " + tronquerRunes(derniere, 200))
			}
		} else if !p.robloxSansPlace {
			p.robloxSansPlace = true
			p.log("Roblox Studio MCP: no .rbxl/.rbxlx place in the project, the pilot does not open Studio (open it yourself, or let Claude save the place into the project).")
		}
	}

	if p.blenderMCP {
		blend := fichierDuProjet(p.projet, []string{"*.blend"})
		argsB := []string{"--open"}
		if blend != "" {
			argsB = append(argsB, blend)
		}
		c := p.commandePasserelle("blender", argsB...)
		out, _ := c.CombinedOutput()
		s := string(out)
		switch {
		case strings.Contains(s, "already open"):
			p.blenderEchec = ""
		case strings.Contains(s, "started"):
			sur := ""
			if blend != "" {
				sur = " on " + filepath.Base(blend)
			}
			p.log("Blender opened" + sur + " for its MCP server.")
			p.blenderEchec = ""
		default:
			lignes := strings.Split(strings.TrimSpace(s), "\n")
			derniere := tronquerRunes(lignes[len(lignes)-1], 200)
			if derniere != p.blenderEchec {
				p.log("Blender unavailable for this cycle: " + derniere)
			}
			p.blenderEchec = derniere
			return
		}
	}

	if p.mcpProgrammes {
		lignes := ouvrirServeurs(p.kit, p.projet, filepath.Join(p.prive, "ouvrir.json"), time.Sleep)
		var tout strings.Builder
		for _, l := range lignes {
			if l == "" {
				continue
			}
			tout.WriteString(l + "\n")
			if !strings.Contains(p.ouvrirAvant, l) {
				p.log(l)
			}
		}
		p.ouvrirAvant = tout.String()
	}
}

func (p *pilote) commandePasserelle(nom string, args ...string) *exec.Cmd {
	return commandePasserelleKit(p.kit, p.projet, nom, args...)
}

// commandePasserelleInterne: a PC-side step of the pilot's own (athanor gateway rojo-build…), never
// one of Claude's commands.
func (p *pilote) commandePasserelleInterne(etape string, args ...string) *exec.Cmd {
	c := commandePasserelleKit(p.kit, p.projet, "athanor", append([]string{"gateway", etape}, args...)...)
	return c
}

func (p *pilote) commandeBash(script string, args ...string) *exec.Cmd {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		b := trouverBashNatifPilote()
		a := append([]string{filepath.ToSlash(script)}, args...)
		cmd = commande(b, a...)
	} else {
		cmd = commande("bash", append([]string{script}, args...)...)
	}
	cacherFenetre(cmd)
	return cmd
}

func (p *pilote) ecrireReglages() bool {
	return construireReglages(p.kit, p.reglages) == nil
}

func (p *pilote) appliquerIdentite() {
	// the author chosen in the GitHub block: "name\temail\t0|1" (athanor github pilot-identity, here)
	var buf bytes.Buffer
	identitePiloteGH([]string{p.projet}, &buf)
	l := strings.TrimRight(buf.String(), "\r\n")
	parts := strings.SplitN(l, "\t", 3)
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	nom, email, sans := parts[0], parts[1], parts[2]
	if nom != "" && email != "" {
		for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
			_ = os.Setenv(k, nom)
		}
		for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
			_ = os.Setenv(k, email)
		}
		_ = gitP(p.projet, nil, "config", "user.name", nom).Run()
		_ = gitP(p.projet, nil, "config", "user.email", email).Run()
	} else {
		for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
			_ = os.Unsetenv(k)
		}
		if gitP(p.projet, nil, "config", "user.name").Run() != nil {
			_ = gitP(p.projet, nil, "config", "user.name", "Athanor").Run()
		}
		if gitP(p.projet, nil, "config", "user.email").Run() != nil {
			_ = gitP(p.projet, nil, "config", "user.email", "athanor@localhost").Run()
		}
	}
	if sans == "1" {
		_ = os.Setenv("ATHANOR_SANS_COAUTEUR", "1")
	} else {
		_ = os.Unsetenv("ATHANOR_SANS_COAUTEUR")
	}
	sansArg := sans
	if sansArg == "" {
		sansArg = "0"
	}

	_ = crochetCommit(p.projet, sansArg == "1")
	appliquerSignatureGH(p.projet) // the commits signed when this computer signs (Settings > Integrations > GitHub)

	if l != p.identitePrecedente {
		if p.reglages != "" && fichierRegulierPilote(p.reglages) {
			p.ecrireReglages()
		}
		if nom != "" {
			co := ""
			if sans == "1" {
				co = ", without Claude as co-author"
			}
			p.log(fmt.Sprintf("Commits by %s <%s>%s.", nom, email, co))
		}
		p.identitePrecedente = l
	}
}

// githubPousser: the automatic push after a milestone (athanor github push --auto, here); its exit
// code: 0 pushed or up to date, 3 nothing to do, 4 blocked (a secret), 5 refused by GitHub, 1 an error.
func (p *pilote) githubPousser() (code int) {
	defer func() { p.souciGitHub(code) }()     // a failed push never stops the pilot: the page shows it, in yellow
	if code, equipe := p.pousserPC(); equipe { // several computers: the others' work merged first
		return code
	}
	var out bytes.Buffer
	code = pousserGH([]string{p.projet, "--auto"}, &out)
	if code != 3 {
		lignes := strings.Split(strings.TrimRight(out.String(), "\r\n"), "\n")
		derniere := lignes[len(lignes)-1]
		p.log(tronquerRunes(derniere, 300))
	} else if strings.Contains(out.String(), "Automatic push is off.") {
		p.logUneFois("github-auto-off", "GitHub: automatic push is off for this project, the commits stay on this computer (GitHub page: Push now, or switch automatic push on).")
	}
	return code
}

// plusieursPC: the project is worked on by several computers (its team maybe not opened yet).
func (p *pilote) plusieursPC() bool {
	if p.equipePC != nil || p.jalonPC != nil {
		return true
	}
	r, lie := lireReglagesGH(dossierGH(p.projet))
	return lie && r.Equipe
}

// githubPousserNouveau: the automatic push when the project has a commit it was not tried with yet: as
// soon as a milestone is committed, and at the end of every cycle whatever way it ended (the context,
// the time limit or the quota may cut the cycle that committed a milestone). Several computers: their
// own pushes (pousserPC merges the others' work first), at the moments they have always had.
func (p *pilote) githubPousserNouveau() {
	if p.plusieursPC() {
		return
	}
	if _, lie := lireReglagesGH(dossierGH(p.projet)); !lie {
		return
	}
	h := p.gitHead(p.projet)
	if h == "aucun" || h == p.envoiGH {
		return
	}
	p.envoiGH = h
	p.githubPousser()
}

func (p *pilote) lireModeParallele() {
	p.parallel = false
	p.parallelMax = 3
	b, _ := os.ReadFile(filepath.Join(p.etat, ".env"))
	// what this cycle runs with, from the very bytes parsed below; the models from the ones applied at the
	// start of the cycle (appliquerModelesProjet)
	p.modesLus = modesBase(string(b)) + suffixeModeles(p.modelesLus)
	parStr, maxStr, ecoStr, rapideStr, autoStr, hybStr := "0", "3", "0", "0", "0", "0"
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSuffix(l, "\r")
		switch {
		case strings.HasPrefix(l, "ECO="):
			ecoStr = l[len("ECO="):]
		case strings.HasPrefix(l, "FAST="):
			rapideStr = l[len("FAST="):]
		case strings.HasPrefix(l, "HYBRID="):
			hybStr = l[len("HYBRID="):]
		case strings.HasPrefix(l, "AUTOMATION="):
			autoStr = l[len("AUTOMATION="):]
		case strings.HasPrefix(l, "PARALLEL="):
			parStr = l[len("PARALLEL="):]
		case strings.HasPrefix(l, "PARALLELE="):
			parStr = l[len("PARALLELE="):]
		case strings.HasPrefix(l, "PARALLEL_MAX="):
			maxStr = l[len("PARALLEL_MAX="):]
		case strings.HasPrefix(l, "PARALLELE_MAX="):
			maxStr = l[len("PARALLELE_MAX="):]
		}
	}
	p.eco = ecoStr == "1"
	if ponytailActif() {
		p.logUneFois("ponytail", "Ponytail "+versionPonytail+" on: Claude builds each milestone with the smallest complete change (never less than the request and the plan). Settings: PONYTAIL.")
	}
	if e := map[bool]string{true: "1", false: "0"}[p.eco]; e != p.ecoAnnonce {
		if p.eco {
			p.log("Eco mode on: the quota first. The lead does the work itself (sub-agents only when indispensable, one review at delivery), few images, short outputs. The model and the effort stay as set.")
		} else if p.ecoAnnonce != "" {
			p.log("Eco mode off: back to the usual way of working.")
		}
		p.ecoAnnonce = e
	}
	p.rapide = rapideStr == "1"
	if e := map[bool]string{true: "1", false: "0"}[p.rapide]; e != p.rapideAnnonce {
		if p.rapide {
			p.log("Fast mode on: speed first. Quick checks only at each milestone, no review on the way; the full check, the tester, the critic and every fix come in the final verification, before the delivery.")
		} else if p.rapideAnnonce != "" {
			p.log("Fast mode off: back to the usual way of working. What was built in the fast mode is verified first (.athanor/FAST_DEBT).")
		}
		p.rapideAnnonce = e
	}
	p.hybride = hybStr == "1"
	if e := map[bool]string{true: "1", false: "0"}[p.hybride]; e != p.hybrideAnnonce {
		if p.hybride {
			p.log("Hybrid mode on (beta): quick checks inside a group of milestones, the full check and a review at each test zone of the plan.")
		} else if p.hybrideAnnonce != "" {
			p.log("Hybrid mode off: back to the usual way of working. A test zone still due is closed first.")
		}
		p.hybrideAnnonce = e
	}
	p.automatisation = autoStr == "1"
	if e := map[bool]string{true: "1", false: "0"}[p.automatisation]; e != p.automatisationVue {
		if p.automatisation {
			p.log("Automation: Claude carries out the request's tasks and writes what it finds in a report; it fixes nothing, in the fast mode too.")
		} else if p.automatisationVue != "" {
			p.log("Development: Claude builds the project and fixes what it finds, as usual.")
		}
		p.automatisationVue = e
	}
	if p.jalonPC != nil {
		// several computers: each one builds one milestone at a time (the others are the parallel workers)
		if parStr == "1" {
			p.logUneFois("pcs-parallele", "Several computers: the parallel mode is off on this project, each computer building one milestone at a time.")
		}
		return
	}
	if parStr == "1" {
		p.parallel = true
	}
	if reParalleleMaxPilote.MatchString(maxStr) {
		p.parallelMax, _ = strconv.Atoi(maxStr)
	}
	if p.parallel {
		out, _ := gitP(p.projet, nil, "ls-files", "--", ".athanor").Output()
		if strings.TrimSpace(string(out)) != "" {
			p.parallel = false
			if !p.paralleleRefusSignale {
				p.log("Parallel mode ignored: .athanor/ is tracked by git. Run 'git rm -r --cached .athanor' in the project, then commit, to enable it.")
				p.paralleleRefusSignale = true
			}
		}
	}
}

func (p *pilote) absorberFileParallele() {
	fs, _ := filepath.Glob(filepath.Join(p.etat, "queue", "*.md"))
	sort.Strings(fs)
	n := 0
	for _, f := range fs {
		if estLien(f) || !fichierRegulierPilote(f) {
			continue
		}
		nom := strings.TrimSuffix(filepath.Base(f), ".md")
		faite := filepath.Join(p.etat, "done", fmt.Sprintf("%s-%s.md", time.Now().Format("20060102-150405"), nom))
		if os.MkdirAll(filepath.Join(p.etat, "done"), 0o755) != nil || os.Rename(f, faite) != nil {
			continue
		}
		b, _ := os.ReadFile(faite)
		ajout := fmt.Sprintf("\n\n## Additional request (%s, %s)\n\n%s\n",
			time.Now().Format("2006-01-02 15:04"), nom, strings.ReplaceAll(string(b), "\r", ""))
		rf, err := os.OpenFile(filepath.Join(p.etat, "REQUEST.md"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err == nil {
			_, _ = rf.WriteString(ajout)
			rf.Close()
		}
		n++
	}
	if n > 0 {
		p.log(fmt.Sprintf("Parallel mode: %d queued request(s) joined the current plan.", n))
	}
}

// dureeMaxAtteinte: the work time limit in hours (the project's own, else the global MAX_HOURS; 0:
// unlimited) and whether the time the pilot worked on the project reached it.
func (p *pilote) dureeMaxAtteinte() (int, bool) {
	maxH := p.maxHours
	if n, ok := dureeMaxProjet(filepath.Join(p.etat, ".env")); ok {
		maxH = n
	}
	return maxH, maxH > 0 && p.travail >= time.Duration(maxH)*time.Hour
}

// compterTravail adds the time since the last count, minus the pilot's waits, to its work time, and keeps
// it in prive/travail (out of Claude's reach). shortcut: a cycle cut by a stop of the pilot itself is not
// counted (the count happens between cycles), which only ever undercounts.
func (p *pilote) compterTravail() {
	maintenant := time.Now()
	if !p.ticTravail.IsZero() {
		if d := maintenant.Sub(p.ticTravail) - p.sommeil; d > 0 {
			p.travail += d
		}
	}
	p.ticTravail, p.sommeil = maintenant, 0
	_ = os.WriteFile(filepath.Join(p.prive, "temps_travail"), []byte(strconv.FormatInt(int64(p.travail/time.Second), 10)+"\n"), 0o644)
}

func (p *pilote) planADesVagues() bool {
	b, err := os.ReadFile(filepath.Join(p.etat, "PLAN.md"))
	return err == nil && reVaguePlanPilote.Match(b)
}

func (p *pilote) jalonsPretsParallele() [][4]string {
	lignes, err := listerPlan(filepath.Join(p.etat, "PLAN.md"))
	if err != nil {
		return nil
	}
	faits := map[string]bool{}
	var tous [][4]string
	for _, l := range lignes {
		parts := strings.SplitN(l, "\t", 4)
		if len(parts) < 4 {
			continue
		}
		if parts[1] == "1" {
			faits[parts[0]] = true
		}
		tous = append(tous, [4]string{parts[0], parts[1], parts[2], parts[3]})
	}
	var prets [][4]string
	for _, j := range tous {
		if j[1] != "0" || reEtapePlan.MatchString(j[3]) { // a stage line: planned by the lead alone
			continue
		}
		ok := true
		for _, d := range strings.Split(j[2], ",") {
			if d != "" && !faits[d] {
				ok = false
				break
			}
		}
		if ok {
			prets = append(prets, j)
		}
	}
	return prets
}

func (p *pilote) quotaRestantParallele() string {
	fs, _ := filepath.Glob(filepath.Join(p.etat, "logs", "*.jsonl"))
	type j struct {
		f string
		t time.Time
	}
	var js []j
	for _, f := range fs {
		if st, err := os.Stat(f); err == nil {
			js = append(js, j{f, st.ModTime()})
		}
	}
	sort.Slice(js, func(i, k int) bool { return js[i].t.After(js[k].t) })
	if len(js) > 6 {
		js = js[:6]
	}
	var ev map[string]any
	for _, x := range js {
		for _, o := range lignesJSON(x.f, 0) {
			if o["type"] == "rate_limit_event" {
				ev = o
			}
		}
		if ev != nil {
			break
		}
	}
	if ev == nil {
		return ""
	}
	w := dict(dict(ev["rate_limit_info"])["unifiedWindows"])
	if w == nil {
		return ""
	}
	now := float64(time.Now().Unix())
	verif := func(cle string, seuil float64, label string) string {
		win := dict(w[cle])
		if win == nil {
			return ""
		}
		u, _ := nombreJSON(win["utilization"])
		r, _ := nombreJSON(win["resetsAt"])
		if u >= seuil && r > now {
			return fmt.Sprintf("%s quota at %d%%", label, int(math.Floor(u*100)))
		}
		return ""
	}
	if s := verif("five_hour", 0.75, "5-hour"); s != "" {
		return s
	}
	return verif("seven_day", 0.85, "weekly")
}

func (p *pilote) raisonSerieParallele() string {
	prets := p.jalonsPretsParallele()
	n := len(prets)
	if n == 0 {
		return "the other milestones wait for the next one"
	}
	if n < 3 {
		pl := ""
		if n > 1 {
			pl = "s"
		}
		return fmt.Sprintf("only %d milestone%s can start now", n, pl)
	}
	var textes []string
	for _, j := range prets {
		textes = append(textes, j[3])
	}
	if documentationSeule(strings.Join(textes, "\n")) {
		return "the milestones ready are documentation only"
	}
	return p.quotaRestantParallele()
}

func (p *pilote) branchesPartielles() []string {
	lignes, _ := listerPlan(filepath.Join(p.etat, "PLAN.md"))
	etatJalon := map[string]string{}
	for _, l := range lignes {
		parts := strings.SplitN(l, "\t", 4)
		if len(parts) >= 2 {
			etatJalon[parts[0]] = parts[1]
		}
	}
	out, err := gitP(p.projet, nil, "for-each-ref", "--format=%(refname:short)", "refs/heads/auto/*").Output()
	if err != nil {
		return nil
	}
	var res []string
	for i, br := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if i >= 50 || br == "" {
			break
		}
		id := strings.TrimPrefix(br, "auto/")
		if baseAvance(p.projet, id) != "" {
			continue // begun ahead (avance.go): taken another way
		}
		switch etatJalon[id] {
		case "1":
			if gitP(p.projet, nil, "branch", "-D", br).Run() == nil {
				p.log(fmt.Sprintf("Branch %s deleted: its milestone is done.", br))
			}
		case "0":
			cntOut, _ := gitP(p.projet, nil, "rev-list", "--count", "HEAD.."+br).Output()
			if entierPilote(string(cntOut), 0) > 0 {
				res = append(res, id)
			}
		}
	}
	return res
}

const consignesParallelePilote = `
## Parallel mode (active for this project)

Workers build milestones **at the same time**, each in its own git worktree and branch ` + "`auto/<milestone>`" + `; the pilot merges each one as soon as it finishes and immediately starts the next milestone whose dependencies are met. Your job as the lead is therefore a **precise, fine-grained plan** with explicit dependencies: the better it is cut, the more work runs in parallel and the simpler the merges.

Plan rules (` + "`.athanor/PLAN.md`" + `):
- One milestone = one worker session = a small, self-contained piece of work (one page, one module, one feature with its tests), doable alone by someone who only knows the documents, the skeleton and the milestone text. Prefer many small milestones (10 to 25) to a few big ones.
- Every milestone line ends with ` + "`Files: <files it creates or modifies>. Depends on: <milestone ids, or none>. Acceptance: <verifiable criteria>. Read: <the document sections the worker needs>.`" + ` Example: ` + "`- [ ] M7 : Contact form with client-side validation — Files: contact.html, css/contact.css, js/contact.js, tests/e2e/test_contact.py. Depends on: M1. Acceptance: empty submit shows 5 errors; valid submit shows \"Thank you\"; check.sh quick contact passes. Read: DESIGN.md §Contact.`" + ` A worker reads only its line and what ` + "`Read`" + ` names: everything it needs is there.
- **M1 is always the foundation**: the runnable skeleton, ` + "`check.sh`" + `, and the **contracts** everything else relies on (data structures, interfaces, conventions, shared stylesheet, header/footer, test helpers). Everything shared is built before it is parallelised; milestones that only depend on M1 can all run at once.
- Two milestones that modify the same file must depend on one another (one after the other). A shared file discovered later is changed minimally and flagged in the worker's report.
- Milestones that test, review or polish the work of others (cross-cutting tests, tester/critic passes, polish, documentation, delivery) depend on everything they cover; the final delivery milestone depends on all the others.
- ` + "`## Wave N`" + ` headings are still accepted (a milestone without ` + "`Depends on:`" + ` depends on every milestone of the earlier waves), but explicit dependencies are preferred: they let the pilot start work earlier.
- **Additional requests** (sections "Additional request" of REQUEST.md, flagged by ` + "`.athanor/REQUEST_CHANGED`" + `): turn each into milestones with their dependencies and append them to the plan; keep a single final delivery milestone at the very end that depends on everything.
- **Stage lines** (` + "`- [ ] S3: Stage 3/6 — …`" + `, a large request cut into stages): never give them ` + "`Depends on:`" + ` nor a wave; they stay after the milestones of the stage under way, which depend on nothing of later stages. The pilot never hands a stage line to a worker: you detail it yourself when it comes up, its new milestones with their dependencies, and the final delivery milestone belongs to the last stage.
If the plan already exists without ` + "`Depends on:`" + ` nor waves, add the dependencies without changing the milestones' content (commit), and stop there for this cycle.
`

// bashMaxEco: the longest command output Claude receives in the eco mode (BASH_MAX_OUTPUT_LENGTH).
const bashMaxEco = 8000

// consignesEcoPilote: the eco mode's rules, added last to the instructions of every cycle. Measured on a real
// project, sub-agents used most of the quota (80 to 87 %): each one starts from zero and pays for its whole
// context at every turn. The model and the effort are the user's choice and are not touched.
const consignesEcoPilote = `

## Eco mode (active for this project)

The user switched on the **eco mode**: in this project the quota comes before everything else, speed included. These rules come before "Working fast and frugally", "Your team (sub-agents)", the phases and the framing steps wherever they differ. Measured on a real project, sub-agents used most of the quota: each one starts from zero and pays again for its whole context (documents, code, images) at every one of its turns.

- **Do the work yourself.** No sub-agent for an ordinary milestone, nor for a large chunk: split the milestone in ` + "`.athanor/PLAN.md`" + ` instead. Call one of the project's own sub-agents (` + "`.athanor/TEAM.md`" + `) only when the request or the user's notes demand that agent for this precise milestone. Do not propose new sub-agents.
- **One review, at the end.** ` + "`critic`" + ` and ` + "`tester`" + ` run only for the delivery (phase 5), once each: not at the end of the complete slice, not at the end of a stage, not in the polish, never a second review or a counter-review of the same work. Their feedback goes to ` + "`.athanor/BUGS.md`" + `; you fix the important items yourself.
- **Framing:** as few milestones as the request allows, each one filling a session (every new session pays again for its instructions and for finding its way); no ` + "`scout`" + ` unless attachments or existing code are too large to read yourself (one at most), and no ` + "`critic`" + ` on the plan.
- **When a sub-agent does run,** its brief names the files it may read and says to read nothing else, allows 4 image reads at most, asks for long outputs redirected to files, and for an answer of 15 lines at most. Do not refine its work through messages back and forth: finish it yourself.
- ` + "`executor`" + ` stays allowed for mechanical work that produces a lot of text for little thinking (it spares your context), with a closed brief.
- **Images: 4 reads at most per cycle,** captures through MCP servers included. Judge several at once on a reduced contact sheet (` + "`montage a.png b.png c.png d.png -tile 2x2 -geometry 480x270+4+4 /tmp/sheet.png`" + `) or on a crop; take a new screenshot only after a visible change; never read again an image identical to its reference (` + "`athanor screenshots`" + `).
- **Read less:** the end of ` + "`.athanor/LOG.md`" + ` (` + "`tail -n 40`" + `), the current milestone's lines of ` + "`.athanor/PLAN.md`" + `, and only the sections of the documents it needs (` + "`grep -n word .athanor/MAP.md`" + ` first). Never reread a whole document to be sure.
- **Short outputs:** never more than 40 lines printed at once (command outputs are also cut by the pilot in this mode); logs go to files, then ` + "`tail`" + ` or ` + "`grep`" + `.
- **Brief writing:** a ` + "`.athanor/LOG.md`" + ` entry fits in 3 lines, your final answer in 5 lines plus the last lines of the check.
`

// consignesEcoOuvrier: the eco mode for a parallel worker, which already works alone on one milestone: only
// what its session can spare (the reviews and the framing are the lead's).
const consignesEcoOuvrier = `
## Eco mode (active for this project)

The quota comes first in this project. Images: 4 reads at most, on a reduced contact sheet or a crop, never one identical to its reference. Read only your milestone's line and the sections it names (` + "`grep -n word .athanor/MAP.md`" + ` first), never a whole document to be sure. Never more than 40 lines printed at once (command outputs are also cut by the pilot in this mode): logs go to files, then ` + "`tail`" + ` or ` + "`grep`" + `. Your report fits in 5 lines.
`

// detteRapide: the file that says milestones were built in the fast mode and that the whole verification is
// still owed. The pilot writes it when a fast cycle starts; Claude deletes it once everything is verified.
const detteRapide = "FAST_DEBT"

// maxRefusRapide: deliveries one run of the pilot reopens for that debt before it stops and tells the user.
const maxRefusRapide = 3

// consignesRapidePilote: the fast mode's rules, added last to the instructions of every cycle but the framing:
// the long waits of a cycle (the full check, the reviews) move to one final verification.
const consignesRapidePilote = `

## Fast mode (active for this project)

The user switched on the **fast mode**: in this project speed comes first until the delivery, and the whole verification happens once, at the end. The user knows the project may be buggy or unpolished on the way. These rules come before "Start and end of each cycle", "Working fast and frugally", "Your team (sub-agents)" and the phases wherever they differ.

- **A light start.** "Where things stand" and the milestone's own line, with what it names under ` + "`Read`" + `, are enough to start. Do not read ` + "`.athanor/REQUEST.md`" + `, ` + "`.athanor/BUGS.md`" + ` nor more than the last entry of ` + "`.athanor/LOG.md`" + ` at the start of each cycle: open them only when the milestone needs them, ` + "`grep -n`" + ` first. What the pilot left for you to handle first (` + "`RESUME.md`" + `, ` + "`MERGE_NEEDED.md`" + `, ` + "`REQUEST_CHANGED`" + ` and the others of "Start and end of each cycle") is still handled first.
- **End of a milestone:** run only ` + "`bash .athanor/check.sh quick <pattern>`" + ` on what the milestone built and see its ` + "`CHECK: PASSED`" + `, then tick, log and commit. Never the full check on the way, not even for a stage line.
- **One quick check per milestone.** It runs once, when the milestone is built, with the narrowest pattern that covers it. While you build, run only the one test, or the build, of what you are changing: never the quick check after each change. If it fails, fix, run again the failing test alone and go on; a second quick check only when the fix reached something else.
- **No review on the way.** ` + "`tester`" + ` and ` + "`critic`" + ` do not run at the end of the complete slice, at the end of a stage nor in the polish: they run in the final verification.
- **Do not chase defects.** A defect that does not block the milestones to come gets one line in ` + "`.athanor/BUGS.md`" + ` (what, where, how to see it) and you move on. Fix at once only what breaks the build, the quick check or a milestone to come. Look only at the screenshots the milestone needs to be built right.
- **The final verification** starts when every milestone but the delivery is ticked (in a plan in stages: in the last stage). It is long: it is the price of the speed so far.
  1. The full ` + "`bash .athanor/check.sh`" + `, fixed until it passes.
  2. ` + "`tester`" + `, then ` + "`critic`" + `, on the whole project against ` + "`.athanor/REQUEST.md`" + `; their findings go to ` + "`.athanor/BUGS.md`" + `.
  3. Fix in one go every line of ` + "`.athanor/BUGS.md`" + ` that matters: what does not work, what the request asks and is missing, what loses data or is not safe, what a user sees at first glance. Then the full check again, and look yourself at what you fixed. One pass, no second review: the small lines left are listed in the final report.
  If it does not fit in one cycle, add the remaining fixes to ` + "`.athanor/PLAN.md`" + ` as milestones before the delivery and carry on at the next cycle.
- ` + "**`.athanor/" + detteRapide + "`**" + ` (written by the pilot) says that this verification is owed. Delete it only once the final verification is complete, right before you write ` + "`STATUS: DONE`" + `: the pilot reopens a delivery made while that file exists.
`

// consignesRapideEco: with the eco mode too, the final verification is the eco mode's single review.
const consignesRapideEco = "- **With the eco mode:** the final verification is the eco mode's single review: `tester` and `critic` once each, no second pass; you still fix every finding yourself.\n"

// consignesAutomatisationPilote: the automation kind (AUTOMATION=1 in .athanor/.env): the request's tasks carried
// out on what exists, every finding reported, nothing fixed. Added last to every serial cycle, the framing
// included (its plan is one of tasks), and to the parallel workers and their verification.
const consignesAutomatisationPilote = `

## Automation (the kind of this project)

The user chose **automation**: this project carries out the tasks of ` + "`.athanor/REQUEST.md`" + ` on what already exists (use a site or an application as its users would, test it, analyse, fill in or move data, run a routine…); it does not build a product. These rules come before every other rule of these instructions, the phases and the fast and eco modes included, wherever they differ.

- **Nothing is fixed.** Never change the code, the configuration or the data of what you work on to repair what you find, even an obvious bug, unless the request asks for that change by name. Everything that goes wrong, is buggy, does not work as it should or is hard to understand goes into the report.
- **The report is the deliverable**: the one the request names (its file, its place, its form); with none named, ` + "`REPORT.md`" + ` at the root of the project, in the request's language. Each finding says how serious it is, where, the steps to see it again, what was expected and what happened. Complete it after every task, never only at the end.
- **A milestone is a task.** The framing plans the request's tasks in the order they need (one task, or a few related ones a session can carry out, per milestone), not product phases: no skeleton, no complete slice, no polish, no ` + "`.athanor/deliverable/`" + `, no proof from a clone, no ` + "`TEST_GUIDE.md`" + `. ` + "`.athanor/docs/REQUIREMENTS.md`" + ` lists the tasks and what the report must say, ` + "`ARCHITECTURE.md`" + ` what exists and how the tasks reach it (addresses, accounts, tools). The last milestone rereads the whole report (complete, clear, nothing found left out), puts back what the request asks to put back, then writes ` + "`.athanor/FINAL_REPORT.md`" + ` with ` + "`STATUS: DONE`" + `.
- **The check** (` + "`.athanor/check.sh`" + `, with its ` + "`quick`" + ` mode) checks only what the tasks need: what you work on answers, the tools are there, the report exists. Never a build or a test suite of the project unless the request asks for one.
- **Each task ends with a commit** of the report and of what the request asked the task to change, nothing else: the pilot counts a task as done by its commit.
- **What you create or change to carry out the tasks** (test accounts, orders, data, settings) is noted in ` + "`.athanor/LOG.md`" + ` as you go. When the request asks to put things back as they were, take a backup before the first task changes anything (a database dump, a copy of the files, into ` + "`.athanor/`" + `), restore it in the last milestone, then check that nothing of the tasks is left.
- ` + "`tester`" + ` and ` + "`critic`" + ` run only if the request asks for them; a sub-agent may carry out tasks beside you (several users simulated at once).
- **With the fast mode,** its final verification fixes nothing either: the full check, then every open line of ` + "`.athanor/BUGS.md`" + ` moved into the report and the whole report reread; then ` + "`.athanor/FAST_DEBT`" + ` is deleted.
`

// consignesDetteRapide: the fast mode was switched off (or the project came from a fast run) while the whole
// verification is owed: it is done before anything else, or at the delivery in the eco mode (its single review).
func consignesDetteRapide(eco bool) string {
	quand := "Do it before any new milestone, even if the plan or the log leaves it to the delivery (a milestone already begun is finished first)"
	if eco {
		quand = "In the eco mode, do it at the delivery, as its single review (`tester` and `critic` once each)"
	}
	return "\n\n## Verification owed (the fast mode was switched off)\n\nMilestones of this project were built in the fast mode: quick checks only, no review, known defects left in `.athanor/BUGS.md`. `.athanor/" + detteRapide + "` says that the whole verification is still owed. " + quand + ": the full `bash .athanor/check.sh`, fixed until it passes; `tester`, then `critic`, on what exists against `.athanor/REQUEST.md`; every open line of `.athanor/BUGS.md` fixed, the small ones too; the full check again. Then delete `.athanor/" + detteRapide + "`, add the log entry and commit. If it does not fit in one cycle, carry on at the next one: the file stays until it is done, and the pilot reopens a delivery made while it exists.\n"
}

// butDette: the goal of a cycle that owes that verification. The goal of an ordinary cycle names the next milestone,
// and Claude followed it: the verification was put off to the delivery (seen on a real project, 2026-12-25).
func butDette(tours int, langue string) string {
	return fmt.Sprintf("/goal The verification owed since the fast mode (.athanor/%s) is done, according to \"Verification owed\" in your instructions, before any new milestone: tester, then critic, have run; no line of .athanor/BUGS.md is left open, but those that need the user or cannot be fixed here, each saying so; bash .athanor/check.sh has been run after the last fix and its output, showing success, is displayed in this conversation; .athanor/%s is deleted; .athanor/LOG.md has a new entry; git log shows the commit. If a milestone was already begun (.athanor/RESUME.md, .athanor/HANDOFF.md, a Relay section, uncommitted work), finish it first: once it is verified, ticked and committed the goal is reached, and the verification is left to the next cycle. If .athanor/FOR_YOU_ANSWERED exists, every answered task is handled first (athanor todo ok, missing or resolved). Or stop after %d turns. %s", detteRapide, detteRapide, tours, langue)
}

func trouverBashNatifPilote() string {
	existe := func(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
	if p := os.Getenv("CLAUDE_CODE_GIT_BASH_PATH"); p != "" && existe(p) {
		return p
	}
	var candidats []string
	for _, v := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
		if d := os.Getenv(v); d != "" {
			candidats = append(candidats, filepath.Join(d, "Git", "bin", "bash.exe"), filepath.Join(d, "Git", "usr", "bin", "bash.exe"))
		}
	}
	if d := os.Getenv("LocalAppData"); d != "" {
		candidats = append(candidats, filepath.Join(d, "Programs", "Git", "bin", "bash.exe"))
	}
	if g, err := exec.LookPath("git.exe"); err == nil {
		racine := filepath.Dir(filepath.Dir(g))
		candidats = append(candidats, filepath.Join(racine, "bin", "bash.exe"))
	}
	if b, err := exec.LookPath("bash.exe"); err == nil && !bashWSL(b) {
		candidats = append(candidats, b)
	}
	for _, c := range candidats {
		if existe(c) {
			return c
		}
	}
	return ""
}

// bashWSL: the bash.exe of WSL (WindowsApps alias, System32), which runs Linux, not Git Bash.
func bashWSL(chemin string) bool {
	d := strings.ToLower(strings.ReplaceAll(chemin, `\`, "/"))
	return strings.HasSuffix(d, "/windowsapps/bash.exe") || strings.HasSuffix(d, "/system32/bash.exe")
}

func cheminNatifPilote(s string) string {
	if runtime.GOOS == "linux" && len(s) >= 3 && estLettre(s[0]) && s[1] == ':' && (s[2] == '\\' || s[2] == '/') {
		// in WSL, a folder as Windows names it (the application gives it so): its WSL path
		if out, err := commande("wslpath", "-u", s).Output(); err == nil {
			if u := strings.TrimSpace(string(out)); strings.HasPrefix(u, "/") {
				return u
			}
		}
		return "/mnt/" + strings.ToLower(s[:1]) + strings.ReplaceAll(s[2:], `\`, "/")
	}
	if runtime.GOOS != "windows" || s == "" {
		return s
	}
	if len(s) >= 2 && s[0] == '/' && estLettre(s[1]) && (len(s) == 2 || s[2] == '/') {
		reste := ""
		if len(s) > 2 {
			reste = filepath.FromSlash(s[2:])
		} else {
			reste = `\`
		}
		return strings.ToUpper(s[1:2]) + ":" + reste
	}
	if strings.HasPrefix(s, "/") {
		if _, err := os.Stat(s); err != nil {
			if b := trouverBashNatifPilote(); b != "" {
				cyg := filepath.Join(filepath.Dir(b), "cygpath.exe")
				if !fichierRegulierPilote(cyg) {
					cyg = filepath.Join(filepath.Dir(filepath.Dir(b)), "usr", "bin", "cygpath.exe")
				}
				if fichierRegulierPilote(cyg) {
					if out, err := commande(cyg, "-w", s).Output(); err == nil {
						if w := strings.TrimSpace(string(out)); w != "" {
							return w
						}
					}
				}
			}
		}
	}
	return s
}

func migrerAtelierPilote(projet string) {
	a := filepath.Join(projet, ".autopilote")
	n := filepath.Join(projet, ".athanor")
	if st, err := os.Lstat(a); err != nil || !st.IsDir() {
		return
	}
	if st, err := os.Stat(filepath.Join(a, "pilot.pid")); err == nil && time.Since(st.ModTime()) < 90*time.Second {
		return
	}
	if st, err := os.Lstat(n); err == nil {
		if !st.IsDir() || estLien(filepath.Join(n, "REQUEST.md")) || fichierRegulierPilote(filepath.Join(n, "REQUEST.md")) ||
			estLien(filepath.Join(n, "PLAN.md")) || fichierRegulierPilote(filepath.Join(n, "PLAN.md")) {
			return
		}
		entrees, _ := os.ReadDir(n)
		for _, e := range entrees {
			src := filepath.Join(n, e.Name())
			dst := filepath.Join(a, e.Name())
			if !estLien(src) {
				if _, err := os.Lstat(dst); os.IsNotExist(err) {
					_ = os.Rename(src, dst)
				}
			}
		}
		_ = os.RemoveAll(n)
	}
	if os.Rename(a, n) != nil {
		return
	}
	excl := filepath.Join(projet, ".git", "info", "exclude")
	if !estLien(excl) && fichierRegulierPilote(excl) {
		if b, err := os.ReadFile(excl); err == nil {
			nb := regexp.MustCompile(`(?m)^\.autopilote/$`).ReplaceAll(b, []byte(".athanor/"))
			_ = os.WriteFile(excl, nb, 0o644)
		}
	}
	if dossierExistePilote(filepath.Join(n, "work")) {
		ws, _ := filepath.Glob(filepath.Join(n, "work", "*"))
		if len(ws) > 0 {
			_ = gitP(projet, nil, append([]string{"worktree", "repair"}, ws...)...).Run()
		}
		_ = gitP(projet, nil, "worktree", "prune").Run()
	}
}

func versionPlusRecenteOuEgale(v, minV string) bool {
	p1 := strings.Split(v, ".")
	p2 := strings.Split(minV, ".")
	for i := 0; i < 3; i++ {
		var a, b int
		if i < len(p1) {
			a, _ = strconv.Atoi(p1[i])
		}
		if i < len(p2) {
			b, _ = strconv.Atoi(p2[i])
		}
		if a != b {
			return a > b
		}
	}
	return true
}

func trouverClaudePilote(natif bool) string {
	if c := os.Getenv("CLAUDE_BIN"); c != "" {
		return cheminNatifPilote(c)
	}
	if c, err := exec.LookPath("claude"); err == nil {
		return c
	}
	if natif {
		if c, err := exec.LookPath("claude.exe"); err == nil {
			return c
		}
	}
	home := os.Getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if home != "" {
		for _, nom := range []string{"claude", "claude.exe"} {
			cand := filepath.Join(home, ".local", "bin", nom)
			if fichierRegulierPilote(cand) {
				return cand
			}
		}
	}
	return ""
}

func lancerPilote(args []string) int {
	ignorerSIGPIPE()
	natif := runtime.GOOS == "windows" || os.Getenv("ATHANOR_NATIF") == "1"
	kit := os.Getenv("KIT")
	if kit != "" {
		kit = cheminNatifPilote(kit)
	} else if exe, err := os.Executable(); err == nil {
		kit = filepath.Dir(exe)
		if !estDossierKit(kit) {
			if wd, err := os.Getwd(); err == nil && estDossierKit(wd) {
				kit = wd
			}
		}
	}
	kit = abspathOS(kit)
	systeme := filepath.Join(kit, "system")
	tools := filepath.Join(kit, "tools")

	projArg := ""
	if len(args) > 0 && args[0] != "" {
		projArg = args[0]
	} else if envP := os.Getenv("PROJECT"); envP != "" {
		projArg = envP
	} else {
		projArg = filepath.Join(kit, "projet")
	}
	projArg = cheminNatifPilote(projArg)
	_ = os.MkdirAll(projArg, 0o755)
	projet := abspathOS(projArg)
	etat := filepath.Join(projet, ".athanor")

	migrerAtelierPilote(projet)
	_ = os.Remove(filepath.Join(etat, "verification.json"))
	prive := priveDePilote(kit, projet, natif)
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"} {
		_ = os.Unsetenv(k)
	}
	_ = os.MkdirAll(prive, 0o755)
	reglages := filepath.Join(prive, "claude_settings.json")
	modeles := filepath.Join(prive, "template")
	_ = os.RemoveAll(modeles)
	copierDossierModeles(filepath.Join(kit, "template"), modeles)
	localTpl := filepath.Join(kit, "local", "template")
	if !estLien(localTpl) && dossierExistePilote(localTpl) {
		copierDossierModeles(localTpl, modeles)
	}
	assainirAtelier(etat)

	origineConn := origineConnexion() // before .env: what the environment gave (connexion_claude.go)
	// what the project replaces of Settings › AI (Manage): set first, so .env's own values do not take their place
	propres := envProjetPilote(projet)
	for k, v := range propres {
		if _, ok := os.LookupEnv(k); !ok {
			_ = os.Setenv(k, v)
		}
	}
	empreinteLue := empreinteReglages(texteEnvProjet(propres)) // the settings this pilot takes, from the very bytes read below
	if b, err := os.ReadFile(filepath.Join(kit, ".env")); err == nil {
		empreinteLue = empreinteReglages(string(b) + texteEnvProjet(propres))
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSuffix(l, "\r")
			if m := reCleEnvPilote.FindStringSubmatch(l); m != nil {
				if _, ok := os.LookupEnv(m[1]); !ok {
					_ = os.Setenv(m[1], m[2])
				}
			}
		}
	}
	for _, paire := range [][2]string{
		{"MODELE", "MODEL"}, {"MODELE_SECOURS", "FALLBACK_MODEL"}, {"MODELE_SOUS_AGENTS", "SUBAGENT_MODEL"},
		{"MODELE_TACHES_SIMPLES", "CHEAP_MODEL"}, {"LANGUE", "LANGUAGE"}, {"DUREE_MAX_HEURES", "MAX_HOURS"},
		{"PAUSE_QUOTA_MIN", "QUOTA_WAIT_MIN"}, {"INACTIVITE_MAX_MIN", "IDLE_MAX_MIN"}, {"CLORE_APRES_JALON", "CLOSE_AFTER_MILESTONE"},
	} {
		if v, ok := os.LookupEnv(paire[0]); ok {
			if _, okNew := os.LookupEnv(paire[1]); !okNew {
				_ = os.Setenv(paire[1], v)
			}
		}
	}
	_ = os.Setenv("TOOLS", tools)
	_ = os.Setenv("PROJECT", projet)
	_ = os.Setenv("KIT", kit)

	home := os.Getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	sep := string(os.PathListSeparator)
	pathActuel := os.Getenv("PATH")
	// Claude's commands (the gateways, athanor): links to this executable, made again at each start
	commandesClaude := dossierCommandesClaude(kit)
	if err := preparerCommandesClaude(kit); err != nil {
		fmt.Fprintf(os.Stderr, "Claude's commands (%s): %v\n", commandesClaude, err)
	}
	nouveauPath := commandesClaude + sep + filepath.Join(home, ".local", "bin") + sep + pathActuel
	if strings.HasPrefix(pathActuel, commandesClaude+sep) {
		nouveauPath = pathActuel // started by an older pilot.sh, which put them there already
	}
	_ = os.Setenv("PATH", nouveauPath)
	claudeBin := trouverClaudePilote(natif)
	cheminClaude := nouveauPath + sep + filepath.Join(tools, "bin")
	if natif {
		if os.Getenv("CLAUDE_CODE_GIT_BASH_PATH") == "" {
			if b := trouverBashNatifPilote(); b != "" {
				_ = os.Setenv("CLAUDE_CODE_GIT_BASH_PATH", b)
			}
		}
	}
	_ = os.MkdirAll(filepath.Join(etat, "logs"), 0o755)
	_ = os.MkdirAll(filepath.Join(tools, "bin"), 0o755)
	_ = os.MkdirAll(filepath.Join(tools, "cache"), 0o755)

	defEnv := func(cle, def string) string {
		if v := os.Getenv(cle); v != "" {
			return v
		}
		return def
	}
	defEnvVide := func(cle, def string) string {
		if v, ok := os.LookupEnv(cle); ok {
			return v
		}
		return def
	}
	keepAwake := defEnv("KEEP_AWAKE", "1")
	switch keepAwake {
	case "0", "1", "screen":
	default:
		fmt.Fprintf(os.Stderr, "Invalid setting KEEP_AWAKE (%q): using default 1.\n", keepAwake)
		keepAwake = "1"
	}
	// RELAY_CONTEXT_K=auto: the threshold is worked out for the project at each cycle, 200 until then
	relaisAuto := strings.EqualFold(strings.TrimSpace(os.Getenv("RELAY_CONTEXT_K")), "auto")
	if relaisAuto {
		_ = os.Setenv("RELAY_CONTEXT_K", "200")
	}
	entierReglage := func(cle string, def int) int {
		v := defEnv(cle, strconv.Itoa(def))
		if !reEntierPilote.MatchString(v) {
			fmt.Fprintf(os.Stderr, "Invalid setting %s (%q): using default %d.\n", cle, v, def)
			_ = os.Setenv(cle, strconv.Itoa(def))
			return def
		}
		n, _ := strconv.Atoi(v)
		return n
	}

	reporterBudgetAPI(kit)                         // connexions.go
	if err := migrerClesProjets(kit); err != nil { // cles_projet.go
		fmt.Fprintln(os.Stderr, "keys of the projects:", err)
	}
	p := &pilote{
		empreinteReglages:        empreinteLue,
		origineConn:              origineConn,
		connexion:                lireConnexionClaude(kit, origineConn),
		kit:                      kit,
		systeme:                  systeme,
		tools:                    tools,
		projet:                   projet,
		etat:                     etat,
		prive:                    prive,
		reglages:                 reglages,
		modeles:                  modeles,
		natif:                    natif,
		claudeBin:                claudeBin,
		cheminClaude:             cheminClaude,
		maxHours:                 entierReglage("MAX_HOURS", 0), // 0: unlimited (the pilot stops by itself at the delivery)
		quotaWaitMin:             entierReglage("QUOTA_WAIT_MIN", 20),
		errorWaitMin:             entierReglage("ERROR_WAIT_MIN", 2),
		errorWaitMaxMin:          entierReglage("ERROR_WAIT_MAX_MIN", 60),
		loginWaitMin:             entierReglage("LOGIN_WAIT_MIN", 30),
		maxCyclesWithoutProgress: entierReglage("MAX_CYCLES_WITHOUT_PROGRESS", 3),
		maxTurnsPerCycle:         entierReglage("MAX_TURNS_PER_CYCLE", 30),
		idleMaxMin:               entierReglage("IDLE_MAX_MIN", 30),
		cycleMaxMin:              entierReglage("CYCLE_MAX_MIN", 180),
		watchInterval:            entierReglage("WATCH_INTERVAL", 30),
		secondsPerMinute:         entierReglage("SECONDS_PER_MINUTE", 60),
		framingMaxMin:            entierReglage("FRAMING_MAX_MIN", 25),
		relayContextK:            entierReglage("RELAY_CONTEXT_K", 200),
		relaisBaseK:              entierReglage("RELAY_CONTEXT_K", 200),
		relaisAuto:               relaisAuto,
		closeAfterMilestone:      defEnv("CLOSE_AFTER_MILESTONE", "1"),
		stayAliveAtEnd:           defEnv("STAY_ALIVE_AT_END", "0"),
		keepAwake:                keepAwake,
		model:                    os.Getenv("MODEL"),
		fallbackModel:            os.Getenv("FALLBACK_MODEL"),
		effort:                   os.Getenv("EFFORT"),
		subagentModel:            os.Getenv("SUBAGENT_MODEL"),
		framingModel:             os.Getenv("FRAMING_MODEL"),
		workerModel:              defEnvVide("WORKER_MODEL", "sonnet"),
		cheapModel:               defEnvVide("CHEAP_MODEL", "haiku"),
		language:                 defEnv("LANGUAGE", "en"),
		ecranAvant:               map[string]string{},
		arretCh:                  make(chan struct{}),
		battementStop:            make(chan struct{}),
	}
	for _, v := range ecranVariablesPilote {
		if val, ok := os.LookupEnv(v); ok {
			p.ecranAvant[v] = val
		}
	}
	p.appliquerModelesProjet(false) // the project's own models from the start (the guide of SUBAGENT_MODEL=auto)
	p.fondDefaut = defEnv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", "1")
	_ = os.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", p.fondDefaut)
	_ = os.Setenv("ENABLE_CLAUDEAI_MCP_SERVERS", "false")
	p.bashMax = defEnv("BASH_MAX_OUTPUT_LENGTH", "20000")
	_ = os.Setenv("BASH_MAX_OUTPUT_LENGTH", p.bashMax)
	if p.effort != "" {
		_ = os.Setenv("CLAUDE_CODE_EFFORT_LEVEL", p.effort)
	}
	p.configClaude = os.Getenv("CLAUDE_CONFIG_DIR")
	if p.configClaude == "" {
		p.configClaude = filepath.Join(home, ".claude")
	}

	p.nettoyerWorktrees()

	if os.Chdir(p.projet) != nil {
		fmt.Fprintf(os.Stderr, "Folder %s not accessible\n", p.projet)
		return 1
	}
	if p.natif {
		ps := filepath.ToSlash(p.projet)
		okDrive := (len(ps) >= 2 && ps[1] == ':') || (len(ps) >= 2 && ps[0] == '/' && estLettre(ps[1]) && (len(ps) == 2 || ps[2] == '/'))
		if !okDrive {
			fmt.Printf("Native Windows mode: the project must be in a folder of a Windows drive (C:\\..., D:\\...), not %s. Move it, or use the WSL mode.\n", p.projet)
			return 1
		}
	}
	for _, d := range []string{filepath.Join(p.etat, "logs"), filepath.Join(p.etat, "queue"), filepath.Join(p.etat, "done")} {
		_ = os.MkdirAll(d, 0o755)
	}

	vf, ok := verrouPilote(filepath.Join(p.prive, "verrou"))
	if !ok {
		fmt.Println("The pilot is already running on this project.")
		return 0
	}
	p.verrouFichier = vf
	defer p.nettoyerSortie()
	// a Go error from here on: the sessions stopped, the report kept, and pilot.sh carries on in bash
	defer p.recupererPanique()
	if f, err := os.OpenFile(filepath.Join(p.prive, "pilote-go.crash"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		_ = debug.SetCrashOutput(f, debug.CrashOptions{}) // the fatal errors no recover catches (athanor start removes it empty)
		f.Close()
	}

	_ = os.Remove(filepath.Join(p.prive, "arreter"))
	pidBytes := []byte(strconv.Itoa(os.Getpid()) + "\n")
	_ = os.WriteFile(filepath.Join(p.prive, "pilot.pid"), pidBytes, 0o644)
	_ = publierFichier(filepath.Join(p.etat, "pilot.pid"), pidBytes)
	// the version this pilot runs: after an update, the app says it keeps it until it starts again
	_ = publierFichier(filepath.Join(p.etat, "pilot.version"), []byte(versionAthanor+"\n"))
	_ = os.Setenv("JOURNAL_ARRET", filepath.Join(p.prive, "arret.log"))

	sigCh := make(chan os.Signal, 2)
	if s := signauxArretPilote(); len(s) > 0 {
		signal.Notify(sigCh, s...)
	} else { // Windows: a Ctrl+C in the console it shares with Claude's programs is never a stop (outil_pilote_windows.go)
		signal.Ignore(os.Interrupt)
	}
	go func() {
		select {
		case <-sigCh:
			p.arretOnce.Do(func() { close(p.arretCh) })
			p.quitterSurSignal()
		case <-p.arretCh:
			p.quitterSurSignal()
		}
	}()

	go func() {
		defer p.recupererPanique()
		tBattement := time.NewTicker(20 * time.Second)
		tArret := time.NewTicker(200 * time.Millisecond)
		defer tBattement.Stop()
		defer tArret.Stop()
		eveil := p.fichierEveil()
		fArret := filepath.Join(p.prive, "arreter")
		for {
			select {
			case <-p.battementStop:
				return
			case <-tArret.C:
				if _, err := os.Stat(fArret); err == nil {
					_ = os.Remove(fArret)
					p.arretOnce.Do(func() { close(p.arretCh) })
					return
				}
				if estWindows { // what the cycle opens on purpose, out of its job (detache_pilote.go)
					for _, l := range servirDetaches(p.prive, lancerDetachePilote) {
						p.log("Opened on purpose by the cycle, out of it: " + l + ". It stays open after the cycle and the pilot.")
					}
				}
			case <-tBattement.C:
				if !fichierRegulierPilote(filepath.Join(p.prive, "pilot.pid")) {
					return
				}
				_ = publierFichier(filepath.Join(p.etat, "pilot.pid"), pidBytes)
				if fichierRegulierPilote(eveil) {
					now := time.Now()
					_ = os.Chtimes(eveil, now, now)
				}
			}
		}
	}()

	p.demarrerEveil()

	if p.claudeBin == "" || !fichierRegulierPilote(p.claudeBin) {
		p.log("Claude Code not found: Setup & health → Install everything first.")
		return 1
	}
	for _, f := range []string{"pilot.log", "stats.tsv"} {
		dst := filepath.Join(p.prive, f)
		src := filepath.Join(p.etat, f)
		if !fichierRegulierPilote(dst) && !estLien(src) && fichierRegulierPilote(src) {
			if b, err := os.ReadFile(src); err == nil {
				_ = os.WriteFile(dst, b, 0o644)
			}
		}
	}

	p.log("=== Athanor starting ===")
	// said at once: until its first cycle (seconds of preparation) the page read the state of the last stop
	p.attendre("demarrage", nil)
	p.statut("Starting: preparing the cycle")

	nomExe := "athanor"
	if exe, err := os.Executable(); err == nil {
		nomExe = filepath.Base(exe)
	}
	p.log(fmt.Sprintf("Helpers: Go (%s %s).", nomExe, versionAthanor))

	dejaSignale := false
	p.atelierLien() // the team's workshop through the direct link: this computer's given, the team's brought
	for !demandeRempliePilote(p.etat) {
		p.attendre("", nil) // waiting for the request (the state says which one)
		// the team's workshop through the direct link: the request comes from the master's
		if _, ok := equipeDirectePilote(p.prive); ok {
			p.atelierLien()
			if demandeRempliePilote(p.etat) {
				p.log("Several computers: the request came with the team's workshop (direct link).")
				break
			}
			if !dejaSignale {
				p.log("Several computers: no request here yet: it comes with the team's workshop, from the master (it shares it when its pilot starts or when it starts the team); looked for every minute.")
				p.statut("Waiting for the request from the master")
				dejaSignale = true
			}
			p.dormir(60)
			continue
		}
		// several computers: the request comes with the others' work (their shared workshop), maybe
		// pushed after this computer joined: brought in while it waits
		if fichierRegulierPilote(filepath.Join(p.projet, ".git", "HEAD")) {
			if e, _ := ouvrirEquipePC(p.projet); e != nil {
				if res, detail, err := e.recevoir(); err == nil && (res == recuFusion || res == recuRejoint) {
					p.log(fmt.Sprintf("Several computers: the other computers' work brought in (%s).", detail))
					continue
				}
				if !dejaSignale {
					p.log("Several computers: no request here yet: it comes with the other computers' work (their shared workshop), brought in every minute.")
					p.statut("Waiting for the request from the other computers")
					dejaSignale = true
				}
			}
		}
		if !dejaSignale {
			p.log("No request: write it in the application (or in .athanor/REQUEST.md), Claude will start on its own.")
			p.statut("Waiting for your request in REQUEST.md")
			dejaSignale = true
		}
		p.dormir(60)
	}

	p.consignes = filepath.Join(p.prive, "CLAUDE.md")
	var cb bytes.Buffer
	if b, err := os.ReadFile(filepath.Join(p.modeles, "CLAUDE.md")); err == nil {
		cb.Write(b)
	}
	if strings.EqualFold(p.subagentModel, "auto") {
		if b, err := os.ReadFile(filepath.Join(p.modeles, "guides", "SUBAGENT_MODELS.md")); err == nil {
			cb.Write(b)
		}
	}
	if p.natif {
		if b, err := os.ReadFile(filepath.Join(p.modeles, "guides", "NATIVE.md")); err == nil {
			cb.Write(b)
		}
	}
	enteteLangue := "\n## Language\n\n"
	switch p.language {
	case "fr":
		p.phraseLangue = "Écris tous tes messages en français (ils s'affichent dans le journal de l'application), ainsi que les documents, les fichiers .athanor et les consignes des sous-agents."
		enteteLangue = "\n## Langue\n\n"
	case "es":
		p.phraseLangue = "Escribe todos tus mensajes en español (se muestran en el registro de la aplicación), así como los documentos, los archivos .athanor y las instrucciones de los subagentes."
		enteteLangue = "\n## Idioma\n\n"
	case "de":
		p.phraseLangue = "Schreibe alle deine Nachrichten auf Deutsch (sie erscheinen im Protokoll der Anwendung), ebenso die Dokumente, die .athanor-Dateien und die Anweisungen an die Sub-Agenten."
		enteteLangue = "\n## Sprache\n\n"
	case "it":
		p.phraseLangue = "Scrivi tutti i tuoi messaggi in italiano (compaiono nel registro dell'applicazione), così come i documenti, i file .athanor e le istruzioni dei sub-agenti."
		enteteLangue = "\n## Lingua\n\n"
	case "pt":
		p.phraseLangue = "Escreve todas as tuas mensagens em português (aparecem no registo da aplicação), assim como os documentos, os ficheiros .athanor e as instruções dos subagentes."
		enteteLangue = "\n## Idioma\n\n"
	default:
		p.phraseLangue = "Write all your messages in English (they show in the application's log), as well as the documents, the .athanor files and the sub-agents' briefs."
	}
	cb.WriteString(enteteLangue + p.phraseLangue + "\n")
	if jalonsDansCommits("") {
		cb.WriteString(consigneCommitsJalon)
	}
	_ = os.WriteFile(p.consignes, cb.Bytes(), 0o644)
	groupe := ""

	if b, err := os.ReadFile(filepath.Join(p.modeles, "PC_TOOLS_GUIDE.md")); err == nil {
		_ = os.WriteFile(filepath.Join(p.etat, "PC_TOOLS_GUIDE.md"), b, 0o644)
	}
	_ = os.MkdirAll(filepath.Join(p.etat, "guides"), 0o755)
	if gs, err := filepath.Glob(filepath.Join(p.modeles, "guides", "*.md")); err == nil {
		for _, g := range gs {
			if b, err := os.ReadFile(g); err == nil {
				_ = os.WriteFile(filepath.Join(p.etat, "guides", filepath.Base(g)), b, 0o644)
			}
		}
	}
	for _, f := range []string{"CLAUDE.md", "CLAUDE.cycle.md", "mcp.json", "claude_settings.json"} {
		_ = os.RemoveAll(filepath.Join(p.etat, f))
	}
	dossierAgents := filepath.Join(p.prive, "agents")
	_ = os.RemoveAll(dossierAgents)
	_ = os.MkdirAll(dossierAgents, 0o755)
	if as, err := filepath.Glob(filepath.Join(p.modeles, ".claude", "agents", "*.md")); err == nil {
		for _, a := range as {
			if b, err := os.ReadFile(a); err == nil {
				_ = os.WriteFile(filepath.Join(dossierAgents, filepath.Base(a)), b, 0o644)
			}
		}
	}
	for _, f := range []string{"architect", "creator", "developer", "tester", "critic", "executor", "scout"} {
		_ = os.Remove(filepath.Join(p.etat, "agents", f+".md"))
	}
	p.preparerEquipe()

	cibles := p.ciblesClaude()
	cmdHelp := commande(cibles[0], append(cibles[1:], "--help")...)
	cacherFenetre(cmdHelp)
	aideClaudeBytes, _ := cmdHelp.Output()
	aideClaude := string(aideClaudeBytes)
	if strings.Contains(aideClaude, "--strict-mcp-config") {
		p.argsSurs = append(p.argsSurs, "--strict-mcp-config")
	}
	if strings.Contains(aideClaude, "--setting-sources") {
		p.argsSurs = append(p.argsSurs, "--setting-sources", "user")
	}
	if strings.Contains(aideClaude, "--append-system-prompt-file") {
		p.appendFichierOK = true
	}
	cmdVer := commande(cibles[0], append(cibles[1:], "--version")...)
	cacherFenetre(cmdVer)
	verBytes, _ := cmdVer.Output()
	vClaude := reVersionClaude.FindString(string(verBytes))
	if vClaude != "" && versionPlusRecenteOuEgale(vClaude, "2.1.281") {
		p.agentsFichierOK = true
		p.appendFichierOK = true
	}
	if p.natif && !p.appendFichierOK {
		vc := vClaude
		if vc == "" {
			vc = "?"
		}
		p.log(fmt.Sprintf("Native Windows mode: Claude Code %s cannot read its instructions from a file; update it (Setup & health -> Install everything), long instructions may not fit on a Windows command line.", vc))
	}
	if strings.Contains(aideClaude, "--agents") {
		p.agentsParJSON = true
	} else {
		// never written into the project (.claude/agents): nothing of Athanor's outside .athanor/
		p.agentsParJSON = false
		p.log("Claude Code is too old to receive Athanor's team (--agents): update it (Setup & health → Claude Code). The cycles run without the sub-agents meanwhile.")
	}
	if strings.Contains(aideClaude, "--plugin-dir") {
		p.pluginDirOK = true
	}
	p.synchroniserDemande()

	_ = lancerDetecter([]string{p.kit})

	_ = os.Setenv("ATHANOR_PLUGIN", filepath.Join(p.prive, "plugin"))
	_ = os.Setenv("ATHANOR_PLUGINS", filepath.Join(p.prive, "plugins"))
	if !p.ecrireReglages() {
		p.log("Cannot write Claude's settings.")
		return 1
	}
	// RTK keeps its measures (what it spared) in the project's workshop: the sandbox keeps it out of ~/
	if r := cheminRTK(p.kit); os.Getenv("RTK") != "0" && rtkUtilisable(r) {
		p.rtkBin = r
		_ = os.MkdirAll(dossierRTK(p.projet), 0o755)
		_ = os.Setenv("RTK_DB_PATH", filepath.Join(dossierRTK(p.projet), "history.db"))
		_ = os.Setenv("RTK_TELEMETRY_DISABLED", "1")
	}

	if p.natif { // the windows Claude Code's programs open on the user's screen: hidden, written down here
		demarrerGardeFenetres(uint32(os.Getpid()), p.log)
	}
	p.preparerExtensions()
	p.preparerEcran()

	if !p.natif {
		fPont, _ := os.OpenFile(filepath.Join(p.prive, "pont.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		var cmdPont *exec.Cmd

		if exe, err := os.Executable(); err == nil {
			cmdPont = commande(exe, "bridge", p.kit, p.projet)
		}
		if cmdPont != nil {
			if fPont != nil {
				cmdPont.Stdout = fPont
				cmdPont.Stderr = fPont
			}
			if cmdPont.Start() == nil {
				p.pontCmd = cmdPont
				go func() { _ = cmdPont.Wait() }()
			}
		}
		if fPont != nil {
			fPont.Close()
		}
	}

	if !dossierExistePilote(filepath.Join(p.projet, ".git")) {
		_ = gitP(p.projet, nil, "init", "-q", "-b", "main").Run()
	}
	if p.natif {
		_ = gitP(p.projet, nil, "config", "core.autocrlf", "false").Run()
		_ = gitP(p.projet, nil, "config", "core.fileMode", "false").Run()
	}
	exclPath := filepath.Join(p.projet, ".git", "info", "exclude")
	_ = os.MkdirAll(filepath.Dir(exclPath), 0o755)
	exclBytes, _ := os.ReadFile(exclPath)
	exclLignes := map[string]bool{}
	for _, l := range strings.Split(string(exclBytes), "\n") {
		exclLignes[strings.TrimSuffix(l, "\r")] = true
	}
	motifsSecrets := []string{".env", ".env.*", "!.env.example", "!.env.sample", "!.env.template", "!.env.dist"}
	tousExcl := append([]string{".claude/", "/.bashrc", "/.bash_profile", "/.profile", "/.zshrc", "/.zprofile", "/.gitconfig", "/.gitmodules", "/.ripgreprc", "/.idea", "/.vscode", "/.mcp.json"}, motifsSecrets...)
	var ajoutExcl strings.Builder
	if len(exclBytes) > 0 && exclBytes[len(exclBytes)-1] != '\n' {
		ajoutExcl.WriteByte('\n')
	}
	for _, m := range tousExcl {
		if !exclLignes[m] {
			ajoutExcl.WriteString(m + "\n")
			exclLignes[m] = true
		}
	}
	if ajoutExcl.Len() > 0 {
		if ef, err := os.OpenFile(exclPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			_, _ = ef.WriteString(ajoutExcl.String())
			ef.Close()
		}
	}

	// the workshop: out of git, or shared on GitHub without its files of this PC (the project's GitHub
	// link says), in Athanor's block of .git/info/exclude
	if err := ecrireExclusionAtelier(p.projet, atelierPartageGH(p.projet)); err != nil {
		p.log("The project's .git/info/exclude cannot be written: .athanor/ may end up in the commits (" + err.Error() + ").")
	} else if atelierPartageGH(p.projet) {
		p.log("Workshop shared on GitHub: the plan, the requests and the log go into the commits (never secrets.env, logs/, the pilot's state).")
	}
	// nothing of Athanor's in the project itself (its .gitignore included): .git/info/exclude, above, keeps
	// .athanor/ and the local secrets out of git; deleting .athanor/ leaves a clean project
	gi := filepath.Join(p.projet, ".gitignore")

	p.appliquerIdentite()

	if !fichierRegulierPilote(filepath.Join(p.prive, "rangement")) {
		var aRanger strings.Builder
		for _, f := range []string{"docs/REQUIREMENTS.md", "docs/DESIGN.md", "docs/ARCHITECTURE.md", "docs/DECISIONS.md"} {
			fp := filepath.Join(p.projet, filepath.FromSlash(f))
			if !estLien(fp) && fichierRegulierPilote(fp) {
				aRanger.WriteString("- `" + f + "`\n")
			}
		}
		if !estLien(gi) && fichierRegulierPilote(gi) {
			if giBytes, err := os.ReadFile(gi); err == nil && reGitignoreAtelier.Match(giBytes) {
				aRanger.WriteString("- the `.athanor/` or `.claude/` line of `.gitignore`\n")
			}
		}
		if aRanger.Len() > 0 {
			if publierFichier(filepath.Join(p.etat, "TIDY"), []byte("# Files of the piloting to take out of the project\n\n"+aRanger.String())) == nil {
				p.log("Files of the piloting found in the project: Claude moves them into the workshop first (.athanor/TIDY).")
			}
		}
		_ = os.WriteFile(filepath.Join(p.prive, "rangement"), []byte(time.Now().Format("2006-01-02 15:04")+"\n"), 0o644)
	}

	p.retirerSecretsSuivis()

	attenteEquipe := false
	if gitP(p.projet, nil, "rev-parse", "HEAD").Run() != nil {
		// a computer joining a team starts from the others' commits, not from its own (when the folder
		// cannot take them, no commit of its own either: the cycles wait, saying why)
		attenteEquipe = !p.rejoindrePC()
	}
	if !attenteEquipe && gitP(p.projet, nil, "rev-parse", "HEAD").Run() != nil {
		if gitP(p.projet, nil, "add", "-A").Run() != nil || gitP(p.projet, nil, "commit", "-qm", "Initial commit").Run() != nil {
			_ = gitP(p.projet, nil, "commit", "-q", "--allow-empty", "-m", "Initial commit").Run()
		}
	}

	lignes, _ := reprendreProjet(p.projet, p.prive)
	for _, l := range lignes {
		if l != "" {
			p.log(l)
		}
	}

	// the work time so far: from this start, only the time the pilot works counts (compterTravail)
	p.travail = time.Duration(entier64Pilote(lireTexteCourt(filepath.Join(p.prive, "temps_travail")), 0)) * time.Second
	p.ticTravail, p.sommeil = time.Now(), 0

	but := fmt.Sprintf("/goal The next unticked milestone of .athanor/PLAN.md is completed and verified according to your instructions: bash .athanor/check.sh has been run and its output, showing success, is displayed in this conversation; .athanor/PLAN.md ticks this milestone; .athanor/LOG.md has a new entry, which says who did what (the parts given to the team, or \"alone\" and why); git log shows the commit. If .athanor/PLAN.md does not exist yet, this milestone is the framing phase described in your instructions, with no check.sh required. If all milestones are already ticked, the goal is reached when .athanor/FINAL_REPORT.md exists and contains the line STATUS: DONE. A milestone that waits for a task of the user (athanor todo list) is passed over for the next one; if .athanor/FOR_YOU_ANSWERED exists, every answered task is handled first (athanor todo ok, missing or resolved); if every unticked milestone waits for the user, the goal is reached once athanor todo wait has run (athanor todo wait --until when it waits for a date). Or stop after %d turns. %s", p.maxTurnsPerCycle, p.phraseLangue)

	p.cycle = entierPilote(lireTexteCourt(filepath.Join(p.prive, "cycle")), 0)
	if p.cycle == 0 {
		if b, err := os.ReadFile(filepath.Join(p.prive, "stats.tsv")); err == nil && len(b) > 0 {
			for _, l := range strings.Split(string(b), "\n") {
				parts := strings.Split(l, "\t")
				if len(parts) >= 2 {
					cStr, _, _ := strings.Cut(parts[1], "·")
					if n := entierPilote(cStr, 0); n > p.cycle {
						p.cycle = n
					}
				}
			}
		}
	}
	erreurs := 0
	sansProgres := 0
	essaisDecision := map[string]int{}                  // decision cycles that wrote no task for the owner (decoupe_boucle.go)
	arrets := 0                                         // cycles in a row stopped by the watchdog
	_ = os.Remove(filepath.Join(p.prive, "images_gel")) // whether large images freeze Claude is seen again from this start
	publierSuiviGH(p.projet)                            // the Overview's GitHub line, from this start

	for {
		p.compterFileAttente()
		p.lireModele()
		// its group of linked projects as it is now, or left (groupe_fichiers.go), and what it does about versions
		if g := consigneGroupe(p.etat) + consigneTravail(p.etat) + consigneVersions(p.projet); g != groupe {
			groupe = g
			_ = os.WriteFile(p.consignes, []byte(cb.String()+g), 0o644)
		}
		if fichierRegulierPilote(filepath.Join(p.etat, "STOP")) {
			p.etatPhase = "arrete"
			p.terminer("Stop requested (STOP file). Delete it, then restart with start.")
		}
		p.compterTravail()
		p.suivreCI() // GitHub's CI on the last push: a failure is Claude's first task (never waited for here)
		p.versionDue(false)
		p.suivreVersion() // the version under way, never waited for here either
		if maxH, atteinte := p.dureeMaxAtteinte(); atteinte {
			p.arreterSurLimite("duree", &MessageMoteur{Cle: "Your limit: {0} h of work. Already worked on this project: {1} h.", Args: []any{strconv.Itoa(maxH), strconv.FormatFloat(p.travail.Hours(), 'f', 1, 64)}},
				fmt.Sprintf("Maximum duration reached (%d h of work). The work in progress is in the project folder.", maxH))
		}
		// a delivery made while the fast mode's whole verification is owed: reopened, the next cycle pays it
		if p.estTermine() && fichierRegulierPilote(filepath.Join(p.etat, detteRapide)) {
			fRep := filepath.Join(p.etat, "FINAL_REPORT.md")
			if b, err := os.ReadFile(fRep); err == nil {
				_ = os.WriteFile(fRep, reStatusDonePilote.ReplaceAll(b, []byte("STATUS: REOPENED (the final verification of the fast mode is owed: .athanor/FAST_DEBT)")), 0o644)
			}
			if p.refusRapide++; p.refusRapide > maxRefusRapide {
				p.etatPhase = "arrete"
				p.terminer("Delivery refused " + strconv.Itoa(maxRefusRapide) + " times: what was built in the fast mode was not verified as a whole (.athanor/FAST_DEBT). Start again to retry, or delete that file to accept the delivery as it is.")
			}
			p.log("Delivery reopened: what was built in the fast mode is verified as a whole first (full check, tester, critic, every fix), then .athanor/FAST_DEBT is deleted.")
		}
		// a delivery made while a test zone of the plan is open: reopened, the next cycle closes it
		if pl, err := lireBorne(filepath.Join(p.etat, "PLAN.md"), 4<<20); err == nil && p.estTermine() && p.zoneDue(pl) != nil {
			fRep := filepath.Join(p.etat, "FINAL_REPORT.md")
			if b, err := os.ReadFile(fRep); err == nil {
				_ = os.WriteFile(fRep, reStatusDonePilote.ReplaceAll(b, []byte("STATUS: REOPENED (a test zone of .athanor/PLAN.md is still open)")), 0o644)
			}
			if p.refusRapide++; p.refusRapide > maxRefusRapide {
				p.etatPhase = "arrete"
				p.terminer("Delivery refused " + strconv.Itoa(maxRefusRapide) + " times: a test zone of the plan is still open (.athanor/PLAN.md). Start again to retry, or tick its line to accept the delivery as it is.")
			}
			p.log("Delivery reopened: a test zone of the plan is still open, it is closed first.")
		}
		if p.estTermine() {
			if livraisonANoter(p.etat) {
				_ = os.WriteFile(filepath.Join(p.etat, "done", ".last-delivery"), []byte(time.Now().Format("20060102-150405")+"\n"), 0o644)
			}
			codeGH := p.githubPousser()
			if codeGH == 4 && fichierRegulierPilote(filepath.Join(p.etat, "SECRETS_FOUND.md")) {
				fRep := filepath.Join(p.etat, "FINAL_REPORT.md")
				if b, err := os.ReadFile(fRep); err == nil {
					nb := reStatusDonePilote.ReplaceAll(b, []byte("STATUS: REOPENED (a secret must leave the commits before the GitHub push)"))
					_ = os.WriteFile(fRep, nb, 0o644)
				}
				p.log("Delivery reopened: a secret must leave the commits before the GitHub push (.athanor/SECRETS_FOUND.md).")
			} else {
				// 3.3.7: kept before anything reopens it (the Delivery tab; the same report is kept once)
				if archiverLivraison(p.projet, int64(p.travail/time.Second), time.Now(), false) {
					p.log("Delivery kept: the Delivery tab shows it.")
					if l := citentAtelier(p.projet); len(l) > 0 {
						p.log("Files of the project that name .athanor/ (" + strconv.Itoa(len(l)) + "): " + strings.Join(l[:min(len(l), 5)], ", ") + ". Check that they work without that folder.")
					}
				}
				reprise := p.prochaineDemande() || p.rouvrirApresLivraison()
				// delivered (the Delivery tab, the phone); nothing else to do: its CI followed until it ends, a request
				// that comes meanwhile taken at once, a failure reopens it for Claude to fix and deliver again
				if !reprise && (codeGH == 0 || codeGH == 3) {
					if p.attendreCI() == "echec" && fichierRegulierPilote(filepath.Join(p.etat, "CI_FAILED.md")) {
						p.rouvrirSurCI()
						reprise = true
					} else if p.versionDue(true) {
						p.rouvrirSurVersion("its version is not prepared yet")
						reprise = true
					} else if p.attendreVersion() == "echec" && fichierRegulierPilote(filepath.Join(p.etat, fichierVersionKO)) {
						p.rouvrirSurVersion("its version was not published")
						reprise = true
					} else {
						reprise = p.prochaineDemande() || p.rouvrirApresLivraison()
					}
				}
				if !reprise {
					noterLivraison(p.projet) // what this delivery was made against: the next start compares with it
					_ = os.Remove(filepath.Join(p.etat, "auto"))
					p.etatPhase = "termine" // M275b: ended on its own after a cycle (not "entre_cycles"): the hub and the missions read it
					p.terminer("DONE: the project is ready in its folder, its report in .athanor/FINAL_REPORT.md. To go on: add a request or a note, then start again.")
				}
			}
		}

		p.sonderQuotas()       // the smart quota's keys known before the choice (none when this project does not use it)
		p.sonderPleines(false) // a key marked full whose quota came back before its date
		p.relireConnexion()    // a token or a key changed in Settings: this cycle runs with it
		if !p.connexionPresente() {
			if c := p.connexionActuelle(); c.ia() {
				pb := "no key"
				if c.IA != nil && c.IA.Probleme != "" {
					pb = c.IA.Probleme
				}
				p.log(fmt.Sprintf("NO CONNECTION: the %s cannot be used (%s). Fix its fiche (apis/ or local/apis/) or its key in Settings: the pilot resumes as soon as it can.", c.nom(), pb))
				p.attendre("connexion", &MessageMoteur{Cle: "The AI service {0} cannot be used: {1}", Args: []any{c.nomService(), pb}})
				p.statut("Waiting for connection (AI service unusable)")
			} else if p.connexionActuelle().api() {
				p.log("NO CONNECTION to Claude: API mode, and no API key in Settings (AI › AI connections). The pilot resumes as soon as one is saved.")
				p.attendre("connexion", &MessageMoteur{Cle: "No API key in Settings › AI."})
				p.statut("Waiting for connection (no API key in Settings)")
			} else {
				p.log("NO CONNECTION to Claude: put your token in Settings (AI › AI connections), or run configure. The pilot resumes as soon as one is saved.")
				p.attendre("connexion", &MessageMoteur{Cle: "No subscription token in Settings › AI."})
				p.statut("Waiting for connection (token missing in .env)")
			}
			p.dormir(p.loginWaitMin * 60)
			continue
		}
		if p.attendreConnexionLibre() { // the quota rules switch, and every connection allowed is at its limit
			continue
		}
		if p.attendreBudget() {
			continue
		}
		p.arreterSurDepense() // the automatic stop on the API spend: no new cycle past it

		p.appliquerSeuilQuota()
		if fichierRegulierPilote(filepath.Join(p.etat, "STOP")) {
			continue
		}
		p.synchroniserDemande()
		p.signalerReponses()
		p.rangerSolutions(filepath.Join(p.etat, "SOLUTIONS.md"), "this project")
		p.rangerSolutions(filepath.Join(p.tools, "SOLUTIONS.md"), "this PC and its tools, every project")
		p.preparerEcran()
		p.preparerExtensions()
		p.preparerCycle()
		p.appliquerIdentite()
		p.appliquerModelesProjet(true) // the project's own models, before the team and the cycle use them
		p.preparerEquipe()
		// several computers (pcs_pilote.go): the others' work merged, a milestone taken, or wait for one
		if attendre, raison := p.avantCyclePC(); attendre {
			p.etatPhase = "entre_cycles"
			p.logUneFois("pcs-attente:"+raison, "Several computers: nothing to take for now ("+raison+"): this computer looks again every minute.")
			p.statut("Waiting: " + raison)
			p.dormir(60)
			continue
		}
		for k := range p.logsUneFois {
			if strings.HasPrefix(k, "pcs-attente:") {
				p.oublierLogUneFois(k)
			}
		}

		p.cycle++
		_ = os.WriteFile(filepath.Join(p.prive, "cycle"), []byte(strconv.Itoa(p.cycle)+"\n"), 0o644)
		p.fichierLog = filepath.Join(p.etat, "logs", fmt.Sprintf("cycle-%s-%04d.jsonl", time.Now().Format("20060102-150405"), p.cycle))
		purgerJournauxCycle(filepath.Join(p.etat, "logs"))          // a pilot that runs for weeks does not fill the project's disk
		noterConnexionCycle(p.fichierLog, p.connexionActuelle().ID) // the quota this log reports is that connection's
		// before avant: never taken for the cycle's progress
		if n := normaliserFinsDeLigne(p.projet, p.plusieursPC()); n > 0 {
			p.log(fmt.Sprintf("Line endings: %d text files stored again with LF, a rule added to .gitattributes (a file rewritten with other line endings no longer looks entirely changed).", n))
		}
		_ = os.Remove(filepath.Join(p.etat, fichierAttenteHeure)) // asked by a cycle cut short: this one tries again
		avant := p.gitHead(p.projet)
		branchesAvant := tetesBranches(p.projet)
		cochesCycleDebut := p.cochesPlan()
		faitsCycleDebut := faitsPlan(p.projet) // the milestones this cycle ticks get their proofs (jalons_preuves.go)

		p.modeleCycle = p.model
		fSecours := filepath.Join(p.prive, "secours_jusqua")
		if p.fallbackModel != "" && fichierRegulierPilote(fSecours) {
			if time.Now().Unix() < entier64Pilote(lireTexteCourt(fSecours), 0) {
				p.modeleCycle = p.fallbackModel
			} else {
				_ = os.Remove(fSecours)
				mNom := p.model
				if mNom == "" {
					mNom = "default model"
				}
				p.log(fmt.Sprintf("Main model quota reopened: back to %s.", mNom))
			}
		}
		if p.modeleCycle == p.model { // the smart quota nearly spent on every key it plays with: a lighter model
			if m, pct := p.modeleLegerPilote(); m != "" {
				p.modeleCycle = m
				p.logUneFois("quota-leger", fmt.Sprintf("Smart quota: less than %d %% left on its keys, the cycles run with %s until there is more.", pct, m))
			} else if p.logsUneFois["quota-leger"] {
				p.oublierLogUneFois("quota-leger")
				p.log("Smart quota: quota back, the cycles run with the main model again.")
			}
		}

		cadrage := false
		cadrageFin := false
		limiteCycleMin := 0
		limiteStr := ""
		if !p.planPret() {
			cadrage = true
			cadrageFin = fichierRegulierPilote(filepath.Join(p.prive, "cadrage_fin"))
			if p.framingModel != "" && p.modeleCycle == p.model {
				p.modeleCycle = p.framingModel
			}
			maxCadrage := p.framingMaxMin
			if n := cadrageProjet(filepath.Join(p.etat, ".env")); n > 0 {
				maxCadrage = n // the project's own (Manage › Working mode)
			}
			if maxCadrage > 0 && entierPilote(lireTexteCourt(filepath.Join(p.prive, "cadrage_depasse")), 0) < 2 {
				if cadrageFin && maxCadrage > 15 {
					limiteCycleMin = 15
				} else {
					limiteCycleMin = maxCadrage
				}
				limiteStr = strconv.Itoa(limiteCycleMin)
			}
		}

		avecModele := ""
		if c := p.connexionActuelle(); c.modeleReel(p.kit, p.modeleChef(c)) != "" {
			avecModele = " with " + c.modeleReel(p.kit, p.modeleChef(c))
		}
		noteCadrage := ""
		if cadrage {
			noteCadrage = ", framing"
			if limiteStr != "" {
				noteCadrage += fmt.Sprintf(" (time box %s min)", limiteStr)
			}
		}
		p.log(fmt.Sprintf("Cycle %d: Claude is working%s%s (log: .athanor/logs/%s)", p.cycle, avecModele, noteCadrage, filepath.Base(p.fichierLog)))
		p.etatPhase = "travail"
		p.etatReprise = ""
		debutCycleTime := time.Now()
		p.etatDebutCycle = debutCycleTime.Format("2006-01-02T15:04:05")
		// the modes first: the state then tells the app which ones this cycle took (reglages_pris.go)
		p.lireModeParallele()
		p.statut(fmt.Sprintf("Claude is working (cycle %d)", p.cycle))

		if p.parallel {
			p.absorberFileParallele()
		}
		p.synchroniserDemande() // again: a note added while the cycle was being prepared is read by this one
		// what the cycle runs with (stats.tsv: the Overview compares the cycles with and without)
		var opts []string
		if ponytailActif() {
			opts = append(opts, "ponytail")
		}
		if p.eco {
			opts = append(opts, "eco")
		}
		if p.rapide && !cadrage {
			opts = append(opts, "fast")
		}
		if p.hybrideActif() && !cadrage {
			opts = append(opts, "hybrid")
		}
		if p.automatisation {
			opts = append(opts, "automation")
		}
		if p.rtkBin != "" {
			opts = append(opts, "rtk")
		}
		if cadrage {
			opts = append(opts, "cadrage")
		}
		p.optionsCycle = strings.Join(opts, ",")
		p.seuilCycleK, p.relayContextK = 0, p.relaisBaseK
		if p.relaisAuto {
			p.relayContextK = seuilRelaisAuto(filepath.Join(p.prive, "stats.tsv"))
		}
		cxSeuil := p.connexionActuelle()
		cxSeuil.Chef = p.modeleChef(cxSeuil)
		p.relayContextK = seuilRelaisConnexion(p.relayContextK, cxSeuil) // a small AI's window (Ollama: 64K), its model's
		p.relaisMaxK = 0
		if p.relaisAuto {
			p.seuilCycleK = p.relayContextK
			p.relaisMaxK = seuilRelaisConnexion(seuilRelaisMaxK, cxSeuil)
		}
		// the fast mode: what its cycles build is owed a whole verification (consignesRapidePilote); with the
		// mode off, the lead pays that debt first, alone
		fDette := filepath.Join(p.etat, detteRapide)
		if p.rapide && !cadrage && !fichierRegulierPilote(fDette) {
			_ = os.WriteFile(fDette, []byte(time.Now().Format("2006-01-02 15:04")+"\n"), 0o644)
		}
		detteDue := !p.rapide && !cadrage && fichierRegulierPilote(fDette)
		// the eco mode: shorter command outputs, for the lead and for the workers
		bashMax := p.bashMax
		if n, err := strconv.Atoi(bashMax); p.eco && (err != nil || n > bashMaxEco) {
			bashMax = strconv.Itoa(bashMaxEco)
		}
		_ = os.Setenv("BASH_MAX_OUTPUT_LENGTH", bashMax)
		if !cadrage && !detteDue && !p.eco && !p.automatisation && !p.parallel && p.jalonPC == nil && p.equipePC == nil &&
			tailleFichierPilote(filepath.Join(p.prive, "relais.md")) == 0 {
			p.accelerer() // the command that costs the most time: one milestone to make it faster (acceleration.go)
		}
		// a long full check is no longer asked at every milestone (check_cadence.go); the fast mode and its debt,
		// a team's milestones and the automation keep their own rules
		var cadence cadenceCheck
		if pl, err := lireBorne(filepath.Join(p.etat, "PLAN.md"), 4<<20); err == nil && !cadrage && !p.rapide && !detteDue && !p.automatisation && p.jalonPC == nil {
			cadence = cadenceCheckComplet(p.etat, time.Now()).pourPlan(pl)
		}
		// linked projects: another one may keep the computer; the milestones that need another project are aside
		lie, places, fini := !cadrage && !p.parallel && enProjetLie(p.etat), 0, cadence.fini.Unix()
		if pl, err := lireBorne(filepath.Join(p.etat, "PLAN.md"), 4<<20); err == nil && lie {
			places = placesCheckDu(p.etat, planLibre(p.etat, pl), cadence)
		}
		permettreReport(p.etat, places > 0)
		pris := ordinateurPris(p.etat)
		if places == 0 || !lie || len(serveursLibres(p.etat)) > 0 { // a compute server: this computer is not needed
			pris = nil
		}
		if pris != nil && cadence.du {
			cadence.du, cadence.pris = false, pris
		}
		// the test zones of the plan (mode_hybride.go): the one to close first, then a group's quick checks
		var zone *ZoneTest
		zoneSeule := false
		var groupe []string
		chMax, chContexte, _ := p.limitesChaine()
		if pl, err := lireBorne(filepath.Join(p.etat, "PLAN.md"), 4<<20); err == nil && !cadrage && !detteDue {
			zone = p.zoneDue(pl)
			if pris != nil {
				chMax = min(chMax, places)
			}
			if groupe = p.enGroupe(planLibre(p.etat, pl), tailleChaine(filepath.Join(p.prive, "stats.tsv"), p.relayContextK, chMax, chContexte)); groupe != nil {
				cadence = cadenceCheck{}
				if zone != nil && pris != nil && !zone.Sensible {
					p.log(fmt.Sprintf("Test zone: %s Left for later: the linked project %s keeps the computer, the next group is built meanwhile.", zone.Texte, pris.Projet))
					noterCheckDu(p.etat, fini, groupe...)
					zone = nil
				}
			}
		}
		mode := "serie"
		butCycle := but
		p.chaine = nil
		if j := p.jalonPC; j != nil && !cadrage && j.ID != jalonCadragePC && j.ID != jalonLivraisonPC {
			butCycle = butJalonPC(*j, p.equipePC.pcs, p.maxTurnsPerCycle, p.phraseLangue)
		} else if p.jalonPC == nil && !cadrage {
			if pl, err := lireBorne(filepath.Join(p.etat, "PLAN.md"), 4<<20); err == nil {
				pl = planLibre(p.etat, pl)
				ids, phrase := jalonsChaines(pl, tailleChaine(filepath.Join(p.prive, "stats.tsv"), p.relayContextK, chMax, chContexte)), cadence.phraseBut()
				if groupe != nil {
					phrase = phraseGroupe()
					if ids = groupe; len(ids) < 2 {
						ids = nil
					}
				}
				// the zone of several milestones has this cycle to itself (mode_hybride.go)
				zoneSeule = zone != nil && !p.eco && p.hybrideActif() && grandeZone(*zone) && reJalonOuvertPilote.Match(pl) && p.zoneVue != zone.Texte
				p.zoneVue = ""
				sansZone := groupe == nil && !zoneSeule && !detteDue && p.hybrideActif() && jalonsChaines(pl, 2) != nil
				if sansZone { // a plan written before the mode: its zones first and one milestone, the groups from the next cycle
					ids = nil
				}
				if ids != nil && !detteDue && p.peutEnchainer() {
					p.chaine = &chaineJalons{ids: ids, vus: faitsCycleDebut}
					butCycle = butChaine(ids, p.rapide || groupe != nil, cadence, p.maxTurnsPerCycle, p.phraseLangue)
				} else if b := butJalonSerie(pl, p.rapide, phrase, p.maxTurnsPerCycle, p.phraseLangue); b != "" {
					butCycle = b
					if detteDue && !p.eco && !p.automatisation { // these two verify at the delivery
						butCycle = butDette(p.maxTurnsPerCycle, p.phraseLangue)
					}
				}
				if sansZone {
					butCycle = butPoserZones(butCycle)
					p.log("This plan has no test zone ahead: Claude places them on the milestones left, then builds one milestone.")
				}
				if zoneSeule {
					ids, p.chaine, cadence = nil, nil, cadenceCheck{}
					p.zoneVue = zone.Texte // still open after that cycle: closed with the next milestone, never a loop
					butCycle = butZoneSeule(*zone, p.maxTurnsPerCycle, p.phraseLangue)
					p.log(fmt.Sprintf("Test zone: %s This cycle only closes it (full check, review): the next milestone starts with a fresh context.", zone.Texte))
				} else if zone != nil {
					butCycle = butAvecZone(butCycle, *zone, p.eco)
					p.log(fmt.Sprintf("Test zone: %s This cycle closes it first (full check, review).", zone.Texte))
				}
				if lie && !detteDue && butCycle != but {
					butCycle += phraseOrdinateur(places)
				}
				if cadence.pris != nil {
					if ids == nil {
						if m := reJalonOuvertPilote.FindSubmatch(pl); m != nil {
							ids = []string{idAvance(m[1])}
						}
					}
					noterCheckDu(p.etat, fini, ids...)
				}
			}
		}
		consignesCycle := p.consignes
		planSeul := false

		if fichierRegulierPilote(filepath.Join(p.etat, "FOR_YOU_ANSWERED")) && fichierRegulierPilote(filepath.Join(p.modeles, "guides", "FOR_YOU.md")) {
			b1, _ := os.ReadFile(consignesCycle)
			b2, _ := os.ReadFile(filepath.Join(p.modeles, "guides", "FOR_YOU.md"))
			consignesCycle = filepath.Join(p.prive, "CLAUDE.reponses.md")
			_ = os.WriteFile(consignesCycle, append(append(b1, '\n', '\n'), b2...), 0o644)
		}
		if os.Getenv("ATHANOR_SANS_COAUTEUR") == "1" {
			b1, _ := os.ReadFile(p.consignes)
			ajout := "\n## Commit messages\n\nNever add a `Co-Authored-By` line, a \"Generated with\" line or any mention of Claude or of an AI tool to a commit message: the commits are signed by the user alone.\n"
			consignesCycle = filepath.Join(p.prive, "CLAUDE.auteur.md")
			_ = os.WriteFile(consignesCycle, append(b1, []byte(ajout)...), 0o644)
		}
		if p.parallel {
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.cycle.md")
			_ = os.WriteFile(consignesCycle, append(b1, []byte(consignesParallelePilote)...), 0o644)
			if fichierRegulierPilote(filepath.Join(p.etat, "PLAN.md")) && fichierRegulierPilote(filepath.Join(p.etat, "REQUEST_CHANGED")) && p.planADesVagues() {
				butCycle = fmt.Sprintf("/goal The change of .athanor/REQUEST.md (flagged by .athanor/REQUEST_CHANGED) is folded into .athanor/PLAN.md as waves according to your parallel-mode instructions, the change is noted in .athanor/LOG.md, .athanor/REQUEST_CHANGED is deleted and the plan is committed, without writing any code. Or stop after 15 turns. %s", p.phraseLangue)
				planSeul = true
				p.log("Parallel mode: the request changed, the lead updates the plan first.")
			} else if fichierRegulierPilote(filepath.Join(p.etat, "PLAN.md")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "RECHECK")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "RESUME.md")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "REQUEST_CHANGED")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "REVERIFY")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "SECRETS_FOUND.md")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "SECRETS_PUBLISHED.md")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "CI_FAILED.md")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, fichierVersionKO)) &&
				!fichierRegulierPilote(filepath.Join(p.etat, fichierVersionDu)) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "TIDY")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "FOR_YOU_ANSWERED")) &&
				!fichierRegulierPilote(filepath.Join(p.etat, "SAVE_CHECK")) &&
				(!detteDue || p.eco) &&
				tailleFichierPilote(filepath.Join(p.prive, "relais.md")) == 0 {
				if p.planADesVagues() {
					raisonSerie := p.raisonSerieParallele()
					if raisonSerie == "" {
						mode = "parallele"
					} else if raisonSerie != lireTexteCourt(filepath.Join(p.prive, "raison_serie")) {
						p.log(fmt.Sprintf("Parallel mode: the lead works alone this cycle (%s).", raisonSerie))
					}
					_ = os.WriteFile(filepath.Join(p.prive, "raison_serie"), []byte(raisonSerie), 0o644)
				} else {
					butCycle = fmt.Sprintf("/goal .athanor/PLAN.md is reorganised into waves (## Wave 1, ## Wave 2…) according to your parallel-mode instructions, without writing any code. Or stop after 15 turns. %s", p.phraseLangue)
					p.log("Parallel mode: the plan has no waves yet, the lead reorganises it first.")
				}
			}
		}
		if cadrage {
			mode = "serie"
			butCycle = p.butCadrage(cadrageFin, limiteStr)
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.cadrage.md")
			_ = os.WriteFile(consignesCycle, append(b1, []byte(p.consignesCadrage(cadrageFin, limiteStr))...), 0o644)
		}
		// a milestone split again and again (decoupe_boucle.go): this cycle writes no code and asks the owner
		// shortcut: one computer only (with several, the milestone is the team's), until a team goes round in circles
		decision, decisionN := "", 0
		if !cadrage && !planSeul && p.jalonPC == nil {
			if pl, err := lireBorne(filepath.Join(p.etat, "PLAN.md"), 4<<20); err == nil {
				if id, racine, n := decoupeADecider(pl, lireDemandesDecoupe(p.prive)); racine != "" && tacheDecoupeOuverte(p.projet, racine) {
					noterDemandeDecoupe(p.prive, racine, n) // the owner is already asked about it
				} else if racine != "" {
					mode, decision, decisionN = "serie", racine, n
					p.chaine = nil
					butCycle = butDecisionDecoupe(id, racine, n, p.phraseLangue)
					p.log(fmt.Sprintf("Milestone %s split again and again (%s, %d levels): this cycle writes no code and asks you what to do with it (page For you).", racine, id, n))
				}
			}
		}
		if mode == "parallele" && time.Now().Unix() < entier64Pilote(lireTexteCourt(filepath.Join(p.prive, "serie_jusqua")), 0) {
			mode = "serie"
		} else if mode == "parallele" && fichierRegulierPilote(filepath.Join(p.prive, "sonde_quota")) {
			mode = "serie"
			p.log("After the quota stop: one milestone by the lead first, to check that the quota is back before starting workers.")
		}

		// the lead's long commands, and its sub-agents, run beside it (travail_fond.go); never the parallel workers'
		fond := p.fondDefaut
		if mode == "serie" && !cadrage && !p.automatisation {
			fond = "0"
			_ = os.Setenv("CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS", defEnv("CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS", "3600000")) // 1 h for the last ones (10 min by default)
		}
		_ = os.Setenv("CLAUDE_CODE_DISABLE_BACKGROUND_TASKS", fond)

		p.quotaOuvriers = false
		p.modeleVerif = ""
		code := 0
		if mode == "parallele" {
			code = p.cycleParallele(strings.TrimSuffix(p.fichierLog, ".jsonl"), p.modeleCycle)
			if code == 3 {
				mode = "serie"
			}
		}
		if mode == "serie" && !cadrage {
			var partiels []string
			for _, br := range p.branchesPartielles() {
				if len(partiels) >= 20 {
					break
				}
				partiels = append(partiels, "`auto/"+br+"`")
			}
			if len(partiels) > 0 {
				b1, _ := os.ReadFile(consignesCycle)
				ajout := fmt.Sprintf("\n\n## Partial work left by workers\n\nThese branches hold work on a milestone started by a parallel worker that was stopped: %s. When you take one of these milestones, merge its branch first (`git merge --no-ff auto/<milestone>`) and carry on from there, never redo it; once the milestone is ticked, delete the branch (`git branch -D auto/<milestone>`).\n", strings.Join(partiels, ", "))
				consignesCycle = filepath.Join(p.prive, "CLAUDE.serie.md")
				_ = os.WriteFile(consignesCycle, append(b1, []byte(ajout)...), 0o644)
			}
		}
		if decision != "" { // that milestone now waits for the owner: what its session left stays in .athanor/HANDOFF.md
			_ = os.Remove(filepath.Join(p.prive, "relais.md"))
		}
		if mode == "serie" && !cadrage && tailleFichierPilote(filepath.Join(p.prive, "relais.md")) > 0 {
			b1, _ := os.ReadFile(consignesCycle)
			b2, _ := os.ReadFile(filepath.Join(p.prive, "relais.md"))
			b2 = append(b2, consigneDecoupageRelais(p.relayContextK)...) // relais_auto.go
			consignesCycle = filepath.Join(p.prive, "CLAUDE.relais.md")
			_ = os.WriteFile(consignesCycle, append(append(b1, '\n', '\n'), b2...), 0o644)
			_ = os.Remove(filepath.Join(p.prive, "relais.md"))
		}
		if f := filepath.Join(p.prive, "fond.md"); mode == "serie" && !cadrage && tailleFichierPilote(f) > 0 { // fond_arret.go
			b1, _ := os.ReadFile(consignesCycle)
			b2, _ := os.ReadFile(f)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.fond.md")
			_ = os.WriteFile(consignesCycle, append(append(b1, '\n', '\n'), b2...), 0o644)
			_ = os.Remove(f)
		}
		if mode == "serie" && fichierRegulierPilote(filepath.Join(p.prive, "mcp.json")) && tailleFichierPilote(filepath.Join(p.prive, "mcp.json.sauvegarde.md")) > 0 {
			b1, _ := os.ReadFile(consignesCycle)
			b2, _ := os.ReadFile(filepath.Join(p.prive, "mcp.json.sauvegarde.md"))
			consignesCycle = filepath.Join(p.prive, "CLAUDE.mcp.md")
			_ = os.WriteFile(consignesCycle, append(append(b1, '\n', '\n'), b2...), 0o644)
		}
		// large images froze a session (athanor images): Claude keeps its images small meanwhile
		if mode == "serie" && tailleFichierPilote(filepath.Join(p.prive, "images_gel")) > 0 {
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.images.md")
			_ = os.WriteFile(consignesCycle, append(b1, consigneImages(entierPilote(lireTexteCourt(filepath.Join(p.prive, "images_gel")), 0))...), 0o644)
		}
		// several computers: who builds what, and how they work together
		if j := p.jalonPC; mode == "serie" && j != nil {
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.pcs.md")
			_ = os.WriteFile(consignesCycle, append(b1, consignePCs(p.equipePC.moi, p.equipePC.pcs, *j, lienAtelierPilote(p.prive))+notesEquipeConsigne(p.etat)...), 0o644)
		}
		// what the pilot already knows, and what cost the most time in the last cycle (point_cycle.go)
		if mode == "serie" && !cadrage {
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.point.md")
			lentes := p.lentesDernierCycle
			if decision != "" {
				lentes = nil // no code this cycle: nothing to make faster
			}
			point := pointDeDepart(p.projet, p.etat, lentes, cadence) + noteCleChangee(filepath.Dir(p.fichierLog), time.Now())
			if cadence.espace && cadence.du {
				p.log(fmt.Sprintf("Full check (about %d min): asked in this cycle, the last one ended at %s.", cadence.minutes(), cadence.fini.Format("15:04")))
			} else if cadence.pris != nil {
				p.log(fmt.Sprintf("Full check (about %d min): owed, the linked project %s keeps the computer until %s at the latest. The quick check closes the milestone meanwhile.", cadence.minutes(), cadence.pris.Projet, cadence.pris.Fin.Local().Format("15:04")))
			} else if cadence.espace {
				p.log(fmt.Sprintf("Full check (about %d min): not asked in this cycle, the quick check closes the milestone (the full one again from %s).", cadence.minutes(), cadence.prochain().Format("15:04")))
			}
			if pl, err := lireBorne(filepath.Join(p.etat, "PLAN.md"), 4<<20); err == nil && decision == "" {
				point += avertissementDecoupe(pl) // the next milestone split again and again: step back first
			}
			if decision == "" && !p.automatisation {
				point += consigneFond(lentes, p.outilsDernierCycle)
			}
			if decision == "" {
				point += consigneLecture(p.relayContextK) + p.lecturesCycle
				if !p.automatisation && p.jalonPC == nil && p.equipePC == nil {
					point += p.avanceDuCycle(p.agentsParJSON && !p.eco && !p.parallel && p.chaine == nil && !zoneSeule && p.longueAttente(cadence, lie))
				}
			}
			if p.chaine != nil {
				point += consigneChaine(p.chaine.ids, p.rapide || groupe != nil, p.agentsParJSON)
				p.log(fmt.Sprintf("Milestones of this cycle: %s, one after the other, each checked and committed on its own.", strings.Join(p.chaine.ids, ", ")))
			}
			_ = os.WriteFile(consignesCycle, append(b1, point...), 0o644)
		}
		// Ponytail (ponytail.go): the smallest complete change; the framing plans, so its lean work
		if ponytailActif() && mode == "serie" {
			ajout := consignesPonytail
			if cadrage {
				ajout = consignesPonytailLecture
			}
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.ponytail.md")
			_ = os.WriteFile(consignesCycle, append(b1, []byte(ajout)...), 0o644)
		}
		// the eco mode, then the fast mode: their rules last (they come before the others)
		if p.eco && mode == "serie" {
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.eco.md")
			_ = os.WriteFile(consignesCycle, append(b1, []byte(consignesEcoPilote)...), 0o644)
		}
		if mode == "serie" && !cadrage && (zone != nil || p.hybrideActif()) {
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.hybride.md")
			_ = os.WriteFile(consignesCycle, append(b1, consignesHybride(p.eco, zone != nil || groupe != nil, zoneSeule)...), 0o644)
		}
		if mode == "serie" && !cadrage && (p.rapide || detteDue) {
			ajout := consignesDetteRapide(p.eco)
			if p.rapide {
				ajout = consignesRapidePilote
				if p.eco {
					ajout += consignesRapideEco
				}
			}
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.rapide.md")
			_ = os.WriteFile(consignesCycle, append(b1, []byte(ajout)...), 0o644)
		}
		// automation: its rules last of all, the framing included (its plan is one of tasks)
		if p.automatisation && mode == "serie" {
			b1, _ := os.ReadFile(consignesCycle)
			consignesCycle = filepath.Join(p.prive, "CLAUDE.automatisation.md")
			_ = os.WriteFile(consignesCycle, append(b1, []byte(consignesAutomatisationPilote)...), 0o644)
		}
		if mode == "serie" {
			texteConsignes, _ := os.ReadFile(consignesCycle)
			cArgs := []string{"-p", butCycle, "--permission-mode", "bypassPermissions", "--settings", p.reglages, "--permission-prompts", "none", "--output-format", "stream-json", "--verbose"}
			cArgs = append(cArgs, p.argsSurs...)
			cArgs = append(cArgs, "--append-system-prompt", strings.TrimRight(string(texteConsignes), "\r\n"))
			cx := p.connexionActuelle() // an AI service: the models given for it, a web search of its own (ia_connexion.go)
			if p.agentsParJSON {
				cArgs = append(cArgs, "--agents", agentsPourConnexion(p.kit, cx, p.agentsJSON, p.subagentModel))
			}
			if fichierRegulierPilote(filepath.Join(p.prive, "mcp.json")) {
				cArgs = append(cArgs, "--mcp-config", filepath.Join(p.prive, "mcp.json"))
			}
			if p.pluginAthanor != "" {
				cArgs = append(cArgs, "--plugin-dir", p.pluginAthanor)
			}
			for _, dp := range p.pluginsDirs {
				cArgs = append(cArgs, "--plugin-dir", dp)
			}
			if m := p.modeleChef(cx); m != "" {
				cArgs = append(cArgs, "--model", modelePourConnexion(p.kit, cx, m))
			}
			if p.fallbackModel != "" && p.modeleCycle != p.fallbackModel {
				cArgs = append(cArgs, "--fallback-model", modelePourConnexion(p.kit, cx, p.fallbackModel))
			}
			if p.effort != "" {
				cArgs = append(cArgs, "--effort", p.effort)
			}
			cArgs = argsIA(cx, cArgs, filepath.Join(p.prive, "mcp.json"))
			p.commencerNotes(cadrage)
			code = p.lancerClaudeSurveille(p.fichierLog, cArgs, cadrage, limiteCycleMin, true)
			p.garderAvances()
			cmds := commandesDuCycle(p.fichierLog)
			p.lentesDernierCycle = commandesLentes(cmds)
			p.outilsDernierCycle = outilsLents(p.fichierLog)
			p.lecturesCycle = lecturesLourdes(p.fichierLog)
			if !cadrage {
				p.noterDurees(dureesCycle(p.cycle, p.fichierLog, cmds))
			}
			noterUsageOutils(filepath.Join(p.kit, "tools"), p.projet, cmds) // outils_usage.go
		}
		p.etatPhase = "entre_cycles"

		apres := p.gitHead(p.projet)
		ailleurs := avant == apres && tetesBranches(p.projet) != branchesAvant // committed on another branch only
		texteResultat, enErreur, repriseQuota, typeLimite, finLog, serveursMCP := analyserJournalCycle(p.fichierLog)
		p.souciMCP(p.fichierLog)
		motifArret := lireTexteCourt(filepath.Join(p.prive, "cycle_arrete"))
		_ = os.Remove(filepath.Join(p.prive, "cycle_arrete"))
		clos := fichierRegulierPilote(filepath.Join(p.prive, "cycle_clos"))
		_ = os.Remove(filepath.Join(p.prive, "cycle_clos"))
		relais := fichierRegulierPilote(filepath.Join(p.prive, "cycle_relais"))
		_ = os.Remove(filepath.Join(p.prive, "cycle_relais"))

		var etatCycle string
		// an AI service's refused key, no credit, too many requests: its own handling (Claude's words below are Claude's)
		cxCycle := p.connexionActuelle()
		erreurIA := ""
		if cxCycle.ia() && (code != 0 || enErreur) && !clos && !relais && motifArret == "" {
			erreurIA = classerErreurIA(cxCycle.IA, texteErreurIA(texteResultat, finLog))
		}
		switch {
		case erreurIA != "":
			etatCycle = "ia-" + erreurIA
		case reHitLimitPilote.MatchString(texteResultat):
			etatCycle = "quota"
		case repriseQuota != "" && (code != 0 || enErreur):
			etatCycle = "quota"
		case clos:
			etatCycle = "ok"
		case relais:
			etatCycle = "relais"
		case motifArret != "":
			etatCycle = "bloque"
		case code == 0 && !enErreur:
			etatCycle = "ok"
		case reCreditTextePilote.MatchString(texteResultat + "\n" + finLog):
			etatCycle = "credit"
		case reQuotaTextePilote.MatchString(texteResultat + "\n" + finLog):
			etatCycle = "quota"
		case reConnTextePilote.MatchString(texteResultat + "\n" + finLog):
			etatCycle = "connexion"
		default:
			etatCycle = "erreur"
		}
		if planSeul && etatCycle == "ok" { // cut by the quota or an error: the change is still to fold into the plan
			_ = os.Remove(filepath.Join(p.etat, "REQUEST_CHANGED"))
		}
		p.conclureNotes(true)

		issueCadrage := ""
		if cadrage && etatCycle != "quota" && etatCycle != "connexion" && etatCycle != "credit" && !strings.HasPrefix(etatCycle, "ia-") { // an AI service's refused key or wait: its own handling below, never a framing without a plan
			if p.planPret() {
				issueCadrage = "fait"
				etatCycle = "ok"
			} else {
				issueCadrage = "a_conclure"
				etatCycle = "bloque"
				if fichierRegulierPilote(filepath.Join(p.etat, "PLAN.md")) {
					p.log(`Framing: .athanor/PLAN.md has no milestone line the pilot can read (each one must start with "- [ ] M1 : ").`)
				}
			}
		}

		// the decision asked: not again before the milestone is split deeper; a cycle that wrote no task asks once more
		if decision != "" && etatCycle != "quota" && etatCycle != "connexion" && etatCycle != "credit" && !strings.HasPrefix(etatCycle, "ia-") {
			if tacheDecoupeOuverte(p.projet, decision) || essaisDecision[decision] > 0 {
				noterDemandeDecoupe(p.prive, decision, decisionN)
				delete(essaisDecision, decision)
			} else {
				essaisDecision[decision]++
				p.log(fmt.Sprintf("No task for you about %s after its cycle: the next cycle asks again.", decision))
			}
		}

		modStats := p.modeleCycle
		if p.modeleVerif != "" {
			modStats = p.modeleVerif
		}
		ancMod := p.modeleCycle
		p.modeleCycle = modStats
		cochesFin := p.cochesPlan()
		if n := cochesFin - cochesCycleDebut; p.chaine != nil && (n > 1 || n == 1 && etatCycle != "ok") {
			p.optionsCycle = optionChaine(p.optionsCycle, n)
		}
		p.enregistrerStats(p.fichierLog, etatCycle, strconv.Itoa(p.cycle), p.projet, p.connexionActuelle())
		p.modeleCycle = ancMod
		// a session that froze right after a large image: the next cycles ask Claude to keep its images
		// small, until an image as large goes through again

		fGel := filepath.Join(p.prive, "images_gel")
		if kb, ok := imageGelee(p.fichierLog); ok && motifArret != "" {
			if avantKB := entierPilote(lireTexteCourt(fGel), 0); avantKB == 0 {
				_ = os.WriteFile(fGel, []byte(strconv.Itoa(kb)+"\n"), 0o644)
				p.log(fmt.Sprintf("Claude froze right after an image of %d KB: the next cycles ask it to keep its images small.", kb))
			} else if kb < avantKB {
				_ = os.WriteFile(fGel, []byte(strconv.Itoa(kb)+"\n"), 0o644)
			}
		} else if tailleFichierPilote(fGel) > 0 && plusGrandeImagePassee(p.fichierLog) >= max(1, entierPilote(lireTexteCourt(fGel), 1)) {
			_ = os.Remove(fGel)
			p.log("Large images go through again: the cycles no longer ask Claude to shrink them.")
		}

		// the milestone the cycle ended on, alone: those before it in the cycle were looked at on the way (clotCycle)
		avantJ, faitsJ, cochesJ, posJ, debutJ := avant, faitsCycleDebut, cochesCycleDebut, int64(0), debutCycleTime.Unix()
		if ch := p.chaine; ch != nil && ch.faits > 0 {
			avantJ, faitsJ, cochesJ, posJ, debutJ = ch.tete, ch.vus, cochesCycleDebut+ch.faits, ch.pos, ch.depuis
		}
		if cochesFin > cochesJ {
			if p.chaine == nil || p.dossierPropre() { // else it tells of the next milestone, already begun
				_ = os.Remove(filepath.Join(p.etat, "HANDOFF.md"))
			}
			if len(serveursMCP) > 0 && !produitChangePilote(p.projet, avantJ, apres) {
				_ = os.WriteFile(filepath.Join(p.etat, "SAVE_CHECK"), []byte(strings.Join(serveursMCP, "\n")+"\n"), 0o644)
				p.log(fmt.Sprintf("The milestone used MCP servers (%s) but its commit changed no file: Claude first saves their work into the project on the next cycle.", strings.Join(serveursMCP, " ")))
			}
		}
		// linked projects: the full check was asked and did not run (put off by the project's own script, or forgotten)
		if lie && cadence.espace && cadence.du && cochesFin > cochesCycleDebut && cadenceCheckComplet(p.etat, time.Now()).fini.Unix() == fini {
			var ids []string
			for id := range faitsPlan(p.projet) {
				if !faitsCycleDebut[id] {
					ids = append(ids, id)
				}
			}
			noterCheckDu(p.etat, fini, ids...)
		}
		if produitChangePilote(p.projet, avantJ, apres) && cochesFin > cochesJ &&
			fichierRegulierPilote(filepath.Join(p.etat, "check.sh")) && !checkReussiDepuis(p.etat, p.fichierLog, posJ, debutJ) {
			_ = os.WriteFile(filepath.Join(p.etat, "RECHECK"), []byte(time.Now().Format("2006-01-02 15:04")+"\n"), 0o644)
			p.log("Warning: milestone ticked without a visible successful full check; Claude will recheck first on the next cycle.")
		}

		attenteVous := false
		if etatCycle == "ok" && fichierRegulierPilote(filepath.Join(p.etat, "WAITING_FOR_YOU")) {
			pv, at := p.tachesEtat()
			if pv > 0 && at == 0 {
				attenteVous = true
			} else {
				_ = os.Remove(filepath.Join(p.etat, "WAITING_FOR_YOU"))
			}
		}
		if etatCycle != "ok" {
			_ = os.Remove(filepath.Join(p.etat, "WAITING_FOR_YOU"))
		}
		if etatCycle != "quota" && etatCycle != "connexion" {
			_ = os.Remove(filepath.Join(p.prive, "sonde_quota"))
		}

		if issueCadrage == "fait" {
			erreurs = 0
			sansProgres = 0
			_ = os.Remove(filepath.Join(p.prive, "cadrage_fin"))
			_ = os.Remove(filepath.Join(p.etat, "ALERT.md"))
			jalons, etapes := p.planCadre()
			if strings.Contains(motifArret, "framing time box") {
				dep := entierPilote(lireTexteCourt(filepath.Join(p.prive, "cadrage_depasse")), 0) + 1
				_ = os.WriteFile(filepath.Join(p.prive, "cadrage_depasse"), []byte(strconv.Itoa(dep)+"\n"), 0o644)
				p.log(fmt.Sprintf("Framing time box reached: the plan as it stands goes ahead (%d milestones%s).", jalons, etapes))
			} else {
				_ = os.Remove(filepath.Join(p.prive, "cadrage_depasse"))
				p.log(fmt.Sprintf("Framing done in %d min: %d milestones%s.", (time.Now().Unix()-debutCycleTime.Unix())/60, jalons, firstNonEmpty(etapes, " in the plan")))
			}
			etatCycle = "cadre"
		} else if issueCadrage == "a_conclure" {
			erreurs = 0
			dep := entierPilote(lireTexteCourt(filepath.Join(p.prive, "cadrage_depasse")), 0) + 1
			_ = os.WriteFile(filepath.Join(p.prive, "cadrage_depasse"), []byte(strconv.Itoa(dep)+"\n"), 0o644)
			if cadrageFin {
				_ = os.Remove(filepath.Join(p.prive, "cadrage_fin"))
				p.log("The closing cycle wrote no plan either: the next framing runs without a time box.")
			} else {
				_ = os.WriteFile(filepath.Join(p.prive, "cadrage_fin"), nil, 0o644)
				raison := motifArret
				if raison == "" {
					raison = "the session stopped"
				}
				p.log(fmt.Sprintf("Framing ended with no plan yet (%s): a short cycle writes it now from the documents already there.", raison))
			}
			sansProgres++
			if sansProgres >= p.maxCyclesWithoutProgress {
				alerte := fmt.Sprintf("# Alert: no plan\n%s: %d framing cycles in a row without a plan.\nLook at .athanor/LOG.md and logs/. You can refine your request.\n", time.Now().Format("2006-01-02 15:04"), sansProgres)
				_ = os.WriteFile(filepath.Join(p.etat, "ALERT.md"), []byte(alerte), 0o644)
				p.log(fmt.Sprintf("ALERT: %d framing cycles without a plan, 30 min pause (see .athanor/ALERT.md).", sansProgres))
				p.attendre("erreur", &MessageMoteur{Cle: "{0} framing cycles in a row without a plan: 30 min pause (see .athanor/ALERT.md).", Args: []any{strconv.Itoa(sansProgres)}})
				p.statut(fmt.Sprintf("Paused after %d framing cycles without a plan", sansProgres))
				sansProgres = 0
				p.dormir(1800)
			}
			etatCycle = "cadre"
		}

		if etatCycle != "bloque" {
			arrets = 0
		}
		attenteHeure := int64(0)
		if etatCycle == "ok" && !attenteVous && !p.estTermine() {
			attenteHeure = p.prendreAttenteHeure()
		}
		// what this cycle (or an earlier one) committed and GitHub does not have yet, whatever way the cycle
		// ended (a cycle with a new commit that succeeded pushes after its line, below)
		if etatCycle != "cadre" && (etatCycle != "ok" || avant == apres) {
			p.githubPousserNouveau()
		}
		switch etatCycle {
		case "cadre":
			if p.equipePC != nil && issueCadrage == "fait" {
				p.githubPousser() // several computers: the others wait for this plan
			}
		case "ok":
			erreurs = 0
			if avant == apres && (attenteVous || attenteHeure > 0 || ailleurs) {
				sansProgres = 0
				if attenteHeure > 0 {
					_ = os.Remove(filepath.Join(p.etat, "ALERT.md"))
				}
				if ailleurs {
					_ = os.Remove(filepath.Join(p.etat, "ALERT.md"))
					sujet, _ := gitSortie(p.projet, "for-each-ref", "--sort=-committerdate", "--count=1", "--format=%(subject) (%(refname:short))", "refs/heads")
					p.log(fmt.Sprintf("Cycle %d succeeded: %s", p.cycle, sujet))
				}
			} else if avant == apres {
				sansProgres++
				p.log(fmt.Sprintf("Cycle %d finished without a new commit (%d/%d).", p.cycle, sansProgres, p.maxCyclesWithoutProgress))
				if sansProgres >= p.maxCyclesWithoutProgress {
					alerte := fmt.Sprintf("# Alert: no progress\n%s: %d cycles in a row without a commit.\nLook at .athanor/LOG.md, BLOCKERS.md and logs/. You can refine your request.\n", time.Now().Format("2006-01-02 15:04"), sansProgres)
					_ = os.WriteFile(filepath.Join(p.etat, "ALERT.md"), []byte(alerte), 0o644)
					p.log(fmt.Sprintf("ALERT: %d cycles without progress, 30 min pause (see .athanor/ALERT.md).", sansProgres))
					p.attendre("erreur", &MessageMoteur{Cle: "{0} cycles in a row without a new commit: 30 min pause (see .athanor/ALERT.md).", Args: []any{strconv.Itoa(sansProgres)}})
					p.statut(fmt.Sprintf("Paused after %d cycles without progress", sansProgres))
					sansProgres = 0
					p.dormir(1800)
				}
			} else {
				sansProgres = 0
				_ = os.Remove(filepath.Join(p.etat, "ALERT.md"))
				// the milestones ticked keep their proofs, before the screenshots become the reference
				garderPreuvesJalons(p.projet, faitsJ, avantJ, apres, p.cycle, texteResultat, time.Now())
				p.accepterCaptures()
				sujet, _ := gitP(p.projet, nil, "log", "-1", "--pretty=%s").Output()
				p.log(fmt.Sprintf("Cycle %d succeeded: %s", p.cycle, strings.TrimSpace(string(sujet))))
				if clos {
					p.log("(cycle closed by the pilot after the milestone: the next one starts with a fresh context)")
				}
				if p.plusieursPC() {
					p.githubPousser() // several computers: the others' work merged, then pushed
				} else {
					p.githubPousserNouveau()
				}
			}
		case "quota":
			var attente int
			if reEntierPilote.MatchString(repriseQuota) {
				rq := entier64Pilote(repriseQuota, 0)
				attente = int(rq - time.Now().Unix() + 120)
				if attente > 21600 {
					attente = 21600
				}
				if attente < 60 {
					attente = 60
				}
			} else {
				attente = attenteQuotaCalcul(texteResultat+" "+finLog, time.Now(), p.quotaWaitMin)
			}
			// Claude's own limit (the window full): what that window's limit says, else automatic: the next connection
			// at once when there are several, else the wait for the reset
			a := p.actionQuotaPlein(typeLimite)
			if a == "apres" || a == "maintenant" {
				p.arreterSurLimite("quota", raisonQuotaPlein(typeLimite, p.connexionActuelle()), fmt.Sprintf("Quota full (%s): the pilot stopped, as its limit says (Start to resume).", typeLimite))
			}
			if a != "pause" && p.basculeActive() {
				jusqua := time.Now().Unix() + int64(attente)
				if rq := entier64Pilote(repriseQuota, 0); rq > time.Now().Unix() {
					jusqua = rq
				}
				if p.basculer(jusqua, 0, typeLimite, strings.TrimSpace("Claude refused, quota full "+typeLimite)) {
					break
				}
			}
			reprise := time.Unix(time.Now().Unix()+int64(attente), 0).Format("2006-01-02 15:04")
			p.attendre("quota", raisonQuotaPlein(typeLimite, p.connexionActuelle()))
			p.etatReprise = reprise
			_ = os.Remove(filepath.Join(p.prive, "sonde_quota"))
			estCompte := typeLimite == "five_hour" || typeLimite == "seven_day"
			if p.quotaOuvriers && !estCompte && p.workerModel != "" && p.workerModel != p.modeleCycle {
				_ = os.WriteFile(filepath.Join(p.prive, "serie_jusqua"), []byte(strconv.FormatInt(time.Now().Unix()+int64(attente), 10)+"\n"), 0o644)
				p.log(fmt.Sprintf("Quota of the workers' model %s reached: the lead goes on alone, without workers, until about %s.", p.workerModel, reprise))
				p.statut("Workers paused until " + reprise)
				p.dormir(60)
			} else if p.fallbackModel != "" && p.modeleCycle != p.fallbackModel && estCompte {
				nomLim := "weekly limit"
				if typeLimite == "five_hour" {
					nomLim = "5-hour limit"
				}
				p.log(fmt.Sprintf("Quota of the account reached (%s): the fallback model shares it, pausing until about %s, then resuming automatically.", nomLim, reprise))
				p.statut("Quota reached, resuming around " + reprise)
				_ = os.WriteFile(filepath.Join(p.prive, "sonde_quota"), nil, 0o644)
				p.attendreReinit(attente, typeLimite)
			} else if p.fallbackModel != "" && p.modeleCycle != p.fallbackModel {
				_ = os.WriteFile(filepath.Join(p.prive, "secours_jusqua"), []byte(strconv.FormatInt(time.Now().Unix()+int64(attente), 10)+"\n"), 0o644)
				_ = os.WriteFile(filepath.Join(p.prive, "sonde_quota"), nil, 0o644)
				mNom := p.modeleCycle
				if mNom == "" {
					mNom = "default model"
				}
				p.log(fmt.Sprintf("Quota of %s reached: switching to %s until about %s.", mNom, p.fallbackModel, reprise))
				p.statut(fmt.Sprintf("Fallback model %s until %s", p.fallbackModel, reprise))
				p.dormir(60)
			} else {
				p.log(fmt.Sprintf("Quota reached: pausing until about %s, then resuming automatically.", reprise))
				p.statut("Quota reached, resuming around " + reprise)
				_ = os.WriteFile(filepath.Join(p.prive, "sonde_quota"), nil, 0o644)
				p.attendreReinit(attente, typeLimite)
			}
		case "relais":
			erreurs = 0
			p.log(fmt.Sprintf("Cycle %d: context full (%sk tokens). A fresh session takes over the milestone now, from the relay notes.", p.cycle, lireTexteCourt(filepath.Join(p.prive, "relais_k"))))
		case "connexion":
			p.attendre("connexion", raisonConnexion(p.connexionActuelle()))
			p.etatReprise = time.Now().Add(time.Duration(p.loginWaitMin) * time.Minute).Format("2006-01-02 15:04")
			p.log(fmt.Sprintf("Connection problem (the %s expired or is invalid?). Put a new one in Settings: the pilot resumes at once (else it tries again in %d min).", p.connexionActuelle().nom(), p.loginWaitMin))
			p.statut("Connection problem: check the token or the API key in Settings")
			p.dormir(p.loginWaitMin * 60)
		case "ia-refusee", "ia-vide":
			// an AI service refused the key or has no credit on it: shown in red in Settings until it answers again,
			// the project's next connection takes over (this one tried again at the next cycle), else the pilot waits
			raison, quoi := "refused", "refused the key"
			if etatCycle == "ia-vide" {
				raison, quoi = "empty", "has no credit left on the key"
			}
			noterPanne(p.kit, cxCycle.ID, raison, texteErreurIA(texteResultat, ""), cxCycle.Cle)
			if p.basculeActive() && p.basculer(time.Now().Unix()+int64(p.loginWaitMin*60), 0, "", cxCycle.nomService()+" "+quoi) {
				break
			}
			cleMsg := "{0} refused the key of {1}: change it in Settings."
			if raison == "empty" {
				cleMsg = "{0} has no credit left on the key of {1}: add credit or change the key in Settings."
			}
			p.attendre("connexion", &MessageMoteur{Cle: cleMsg, Args: []any{cxCycle.nomService(), nomConnexionMessage(cxCycle)}})
			p.etatReprise = time.Now().Add(time.Duration(p.loginWaitMin) * time.Minute).Format("2006-01-02 15:04")
			p.log(fmt.Sprintf("%s %s (the %s). Change it in Settings, or add credit: the pilot resumes at once (else it tries again in %d min).", cxCycle.nomService(), quoi, cxCycle.nom(), p.loginWaitMin))
			p.statut(cxCycle.nomService() + " " + quoi)
			p.dormir(p.loginWaitMin * 60)
		case "ia-attente":
			// too many requests, or the service overloaded: the next connection for a while, else a short wait
			if p.basculeActive() && p.basculer(time.Now().Unix()+300, 0, "", cxCycle.nomService()+" asks to wait") {
				break
			}
			p.attendre("quota", &MessageMoteur{Cle: "{0} asks to wait (too many requests or overloaded).", Args: []any{cxCycle.nomService()}})
			p.etatReprise = time.Now().Add(2 * time.Minute).Format("2006-01-02 15:04")
			p.log(fmt.Sprintf("%s asks to wait (too many requests, or overloaded): trying again in 2 min.", cxCycle.nomService()))
			p.statut(cxCycle.nomService() + " asks to wait, trying again in 2 min")
			p.dormir(120)
		case "credit":
			// the API account's credit is used up: the next connection when the rules switch (this key tried again
			// after the usual wait), else nothing to do but add credit or change the key
			if p.basculeActive() && p.basculer(time.Now().Unix()+int64(p.loginWaitMin*60), 0, "", "no API credit left") {
				break
			}
			if c := p.connexionActuelle(); c.Nom != "" {
				p.attendre("budget", &MessageMoteur{Cle: "No API credit left on {0}.", Args: []any{c.Nom}})
			} else {
				p.attendre("budget", &MessageMoteur{Cle: "No API credit left on the API account."})
			}
			p.etatReprise = ""
			p.log(fmt.Sprintf("The API account has no credit left (Claude Code: credit balance too low). Add credit, or put another API key in Settings: the pilot resumes at once (else it tries again in %d min).", p.loginWaitMin))
			p.statut("API credit used up: waiting for credit or another key")
			p.dormir(p.loginWaitMin * 60)
		case "bloque":
			erreurs++
			arrets++
			if arrets >= p.maxCyclesWithoutProgress {
				// the same stop again and again: said once, with a long pause, rather than a restart every few minutes
				_ = os.WriteFile(filepath.Join(p.etat, "ALERT.md"), []byte(fmt.Sprintf("# Alert: cycles stopped by the watchdog\n%s: %d cycles in a row stopped by the watchdog (the last one: %s).\nThe last lines of each cycle log (.athanor/logs/) show where Claude stopped. You can refine your request.\n", time.Now().Format("2006-01-02 15:04"), arrets, motifArret)), 0o644)
				p.log(fmt.Sprintf("ALERT: %d cycles in a row stopped by the watchdog (%s), 30 min pause (see .athanor/ALERT.md).", arrets, motifArret))
				p.attendre("erreur", &MessageMoteur{Cle: "{0} cycles in a row stopped by the watchdog (the last one: {1}): 30 min pause (see .athanor/ALERT.md).", Args: []any{strconv.Itoa(arrets), motifArret}})
				p.etatReprise = time.Now().Add(30 * time.Minute).Format("2006-01-02 15:04")
				p.statut(fmt.Sprintf("Paused after %d cycles stopped by the watchdog", arrets))
				arrets = 0
				p.dormir(1800)
			} else {
				p.log(fmt.Sprintf("Cycle %d stopped by the watchdog (%s). The work already done stays in the folder; resuming in %d min.", p.cycle, motifArret, p.errorWaitMin))
				p.attendre("erreur", &MessageMoteur{Cle: "Cycle {0} stopped by the watchdog: {1}.", Args: []any{strconv.Itoa(p.cycle), motifArret}})
				p.etatReprise = time.Now().Add(time.Duration(p.errorWaitMin) * time.Minute).Format("2006-01-02 15:04")
				p.statut(fmt.Sprintf("Cycle stopped (%s), resuming in %d min", motifArret, p.errorWaitMin))
				p.dormir(p.errorWaitMin * 60)
			}
		case "erreur":
			erreurs++
			pause := p.errorWaitMin
			for i := 1; i < erreurs && pause < p.errorWaitMaxMin; i++ {
				pause *= 2
			}
			if pause > p.errorWaitMaxMin {
				pause = p.errorWaitMaxMin
			}
			p.attendre("erreur", raisonErreur(p.cycle, code, texteResultat))
			p.etatReprise = time.Now().Add(time.Duration(pause) * time.Minute).Format("2006-01-02 15:04")
			p.log(fmt.Sprintf("Error on cycle %d (code %d, %d in a row). Retrying in %d min.", p.cycle, code, erreurs, pause))
			p.statut(fmt.Sprintf("Error, retrying in %d min", pause))
			if erreurReseau(texteResultat) {
				p.attendreReseau(hoteAPI(cxCycle), pause) // resumes as soon as the network is back (reseau_pilote.go)
			} else {
				p.dormir(pause * 60)
			}
		}
		if cxCycle.ia() && (etatCycle == "ok" || etatCycle == "relais") {
			effacerPanne(p.kit, cxCycle.ID) // it answers again: no longer red
		}
		if !strings.HasPrefix(etatCycle, "ia-") {
			retenterPannesIA(p.kit) // a cycle ran: the services in trouble are tried again at the next one
		}
		if attenteVous {
			p.attendreUtilisateur()
		} else if attenteHeure > 0 {
			p.attendreHeure(attenteHeure)
		}
	}
}

var (
	reEnvSuiviPilote   = regexp.MustCompile(`(^|/)\.env(\.[^/]+)?$`)
	reEnvExemplePilote = regexp.MustCompile(`(^|/)\.env\.(example|sample|template|dist)$`)
	reTypeBruitLog     = regexp.MustCompile(`"type":"(rate_limit_event|tool_progress)"`)
)

func (p *pilote) retirerSecretsSuivis() {
	out, err := gitP(p.projet, nil, "ls-files", "-z").Output()
	if err != nil || len(out) == 0 {
		return
	}
	var candidats []byte
	for _, f := range bytes.Split(out, []byte{0}) {
		s := string(f)
		if s != "" && reEnvSuiviPilote.MatchString(s) && !reEnvExemplePilote.MatchString(s) {
			candidats = append(candidats, f...)
			candidats = append(candidats, 0)
		}
	}
	if len(candidats) == 0 {
		return
	}
	cmdIgnore := gitP(p.projet, nil, "check-ignore", "-z", "--stdin", "--no-index")
	cmdIgnore.Stdin = bytes.NewReader(candidats)
	ignOut, _ := cmdIgnore.Output()
	var suivis []string
	for _, f := range bytes.Split(ignOut, []byte{0}) {
		if len(f) > 0 {
			suivis = append(suivis, string(f))
		}
	}
	if len(suivis) == 0 {
		return
	}
	var listeLignes []string
	for i, s := range suivis {
		if i >= 20 {
			break
		}
		listeLignes = append(listeLignes, "- `"+s+"`")
	}
	liste := strings.Join(listeLignes, "\n")
	envLit := []string{"GIT_LITERAL_PATHSPECS=1"}
	rmArgs := append([]string{"rm", "-q", "--cached", "--"}, suivis...)
	if gitP(p.projet, envLit, rmArgs...).Run() == nil {
		if ancienOut, err := gitP(p.projet, nil, "rev-parse", "-q", "--verify", "HEAD^{commit}").Output(); err == nil {
			ancien := strings.TrimSpace(string(ancienOut))
			idx := filepath.Join(p.prive, fmt.Sprintf("index.secrets.%d", os.Getpid()))
			_ = os.Remove(idx)
			envIdx := []string{"GIT_INDEX_FILE=" + idx, "GIT_LITERAL_PATHSPECS=1"}
			okCommit := false
			if gitP(p.projet, envIdx, "read-tree", ancien).Run() == nil &&
				gitP(p.projet, envIdx, rmArgs...).Run() == nil {
				if arbreOut, err := gitP(p.projet, envIdx, "write-tree").Output(); err == nil {
					arbre := strings.TrimSpace(string(arbreOut))
					if nouvOut, err := gitP(p.projet, nil, "commit-tree", arbre, "-p", ancien, "-m", "Stop tracking local secret files").Output(); err == nil {
						nouveau := strings.TrimSpace(string(nouvOut))
						if gitP(p.projet, nil, "update-ref", "-m", "athanor: stop tracking local secret files", "HEAD", nouveau, ancien).Run() == nil {
							okCommit = true
						}
					}
				}
			}
			_ = os.Remove(idx)
			if !okCommit {
				p.log("Local secret files: taken out of git, but the commit failed (Claude commits it with its next change).")
			}
		}
		p.log("Local secret files taken out of git (still on disk, now ignored): " + tronquerRunes(strings.Join(suivis, " ")+" ", 300))
		remArgs := append([]string{"log", "--remotes", "-1", "--format=%H", "--"}, suivis...)
		remOut, _ := gitP(p.projet, envLit, remArgs...).Output()
		publie := strings.TrimSpace(string(remOut)) != ""
		if !publie {
			publie = publieGH(append([]string{p.projet}, suivis...)) == 0
		}
		if publie {
			msg := fmt.Sprintf("# Secret files that were published\n\nThese files hold local secrets and were in commits already pushed (to GitHub or another remote):\n\n%s\n\nThe pilot took them out of git (they are still on disk, and now ignored), but their values stay readable in the published history: only changing them protects the project.\n\n1. Add one task for the user (`athanor todo add`): regenerate (revoke, then replace) each key, token or password these files hold, at the service that issued it, then put the new value back in the file. Name the files and the services or variable names concerned, never a value.\n2. Note it in `.athanor/LOG.md`, then delete this file.\n", liste)
			if publierFichier(filepath.Join(p.etat, "SECRETS_PUBLISHED.md"), []byte(msg)) == nil {
				p.log("These secret files were already pushed: Claude asks you to change their values (For you page).")
			}
		}
	} else {
		p.log("Local secret files followed by git could not be taken out of it: " + tronquerRunes(strings.Join(suivis, " ")+" ", 300))
	}
}

func analyserJournalCycle(chemin string) (texteResultat string, enErreur bool, repriseQuota string, typeLimite string, finLog string, serveursMCP []string) {
	b, err := os.ReadFile(chemin)
	if err != nil {
		return "", true, "", "", "", nil
	}
	var lignesPropres []string
	for _, l := range strings.Split(strings.TrimRight(string(b), "\r\n"), "\n") {
		if !reTypeBruitLog.MatchString(l) {
			lignesPropres = append(lignesPropres, l)
		}
	}
	if len(lignesPropres) > 15 {
		lignesPropres = lignesPropres[len(lignesPropres)-15:]
	}
	finLog = strings.Join(lignesPropres, "\n")

	var res map[string]any
	mcpSet := map[string]bool{}
	for _, o := range lignesJSON(chemin, 0) {
		switch o["type"] {
		case "result":
			res = o
		case "rate_limit_event":
			if info := dict(o["rate_limit_info"]); info != nil && info["status"] == "rejected" {
				if r := info["resetsAt"]; r != nil && r != false {
					repriseQuota = fmt.Sprint(r)
				}
				if t, ok := info["rateLimitType"].(string); ok {
					typeLimite = t
				}
			}
		case "assistant":
			if msg := dict(o["message"]); msg != nil {
				for _, raw := range liste(msg["content"]) {
					c := dict(raw)
					if c != nil && c["type"] == "tool_use" {
						if nom, ok := c["name"].(string); ok && strings.HasPrefix(nom, "mcp__") {
							parts := strings.Split(nom, "__")
							if len(parts) >= 2 && parts[1] != "" && parts[1] != nomMCPHub { // the hub keeps nothing to save
								mcpSet[parts[1]] = true
							}
						}
					}
				}
			}
		}
	}
	if res == nil {
		enErreur = true
	} else {
		if r, ok := res["result"].(string); ok {
			texteResultat = r
		}
		if e, ok := res["is_error"].(bool); ok && e {
			enErreur = true
		}
	}
	for s := range mcpSet {
		serveursMCP = append(serveursMCP, s)
	}
	sort.Strings(serveursMCP)
	if len(serveursMCP) > 10 {
		serveursMCP = serveursMCP[:10]
	}
	return
}

// maxJournauxCycle: the cycle logs a project keeps (the newest); each is a whole stream of Claude's (tool outputs,
// files read, images), and only the newest ones are read again (the current cycle, the quota).
const maxJournauxCycle = 200

// purgerJournauxCycle: the oldest cycle-*.jsonl of dossier beyond maxJournauxCycle removed.
func purgerJournauxCycle(dossier string) {
	fs, _ := filepath.Glob(filepath.Join(dossier, "cycle-*.jsonl"))
	if len(fs) <= maxJournauxCycle {
		return
	}
	sort.Strings(fs) // cycle-<date>-<n>: their names sort by date
	for _, f := range fs[:len(fs)-maxJournauxCycle] {
		_ = os.Remove(f)
	}
}
