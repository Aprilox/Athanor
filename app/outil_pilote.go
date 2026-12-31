package main

// athanor pilot [PROJECT]: the autonomous work loop, parallel workers
// included, started by athanor start (which starts it again after an internal error of its own). Its
// files: the workshop (.athanor/STATUS.txt, STATE.json, stats.tsv, pilot.log, pilot.pid, logs/cycle-*.jsonl)
// and the pilot's private folder (logs/pilotes/<id>/).

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	reCleEnvPilote      = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	reEntierPilote      = regexp.MustCompile(`^[0-9]{1,12}$`)
	rePidSurPilote      = regexp.MustCompile(`^[0-9]{2,9}$`)
	reJalonOuvertPilote = regexp.MustCompile(`(?m)^- \[ \] (.*)$`)
	reJalonCochePilote  = regexp.MustCompile(`(?m)^- \[[xX]\]`)
	reJalonToutPilote   = regexp.MustCompile(`(?m)^- \[[ xX]\] `)
	reStatusDonePilote  = regexp.MustCompile(`STATUS: *DONE[^*]*`)
	reVersionClaude     = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+`)
	reHitLimitPilote    = regexp.MustCompile(`(?i)hit your .*limit`)
	reQuotaTextePilote  = regexp.MustCompile(`(?i)hit your .*limit|usage limit|limit reached|rate[ _-]?limit|spend limit`)
	reCreditTextePilote = regexp.MustCompile(`(?i)credit balance is too low|insufficient credit|purchase credits|add (more )?credits`)
	reConnTextePilote   = regexp.MustCompile(`(?i)not logged in|/login|invalid api key|oauth token|authentication_failed|invalid authentication|login expired`)
	reResetsAtPilote    = regexp.MustCompile(`(?i)resets? (?:at )?([A-Za-z]{0,3}) ?([0-9]{1,2})(?::([0-9]{2}))? ?(am|pm)?`)
	reGitignoreEnv      = regexp.MustCompile(`(?m)^[[:space:]]*!?(\*\*/|/)?\*?\.env\*?[[:space:]]*$`)
	reGitignoreAtelier  = regexp.MustCompile(`(?m)^[[:space:]]*/?\.(athanor|claude)(/|/\*)?[[:space:]]*$`)
	reLigneDemande      = regexp.MustCompile(`^\s*(#|\(|$)`)
	reAlnumPilote       = regexp.MustCompile(`[[:alnum:]]`)
)

const formatJalonPilote = `each milestone one line starting with "- [ ] M1 : " (the pilot reads only those lines) and written as a self-contained sheet (Files, Depends on, Acceptance, Read)`

type pilote struct {
	kit, systeme, tools, projet, etat, prive, reglages, modeles, consignes string
	natif                                                                  bool
	claudeBin, cheminClaude, configClaude                                  string

	maxHours, quotaWaitMin, errorWaitMin, errorWaitMaxMin, loginWaitMin int
	maxCyclesWithoutProgress, maxTurnsPerCycle, framingMaxMin           int
	relayContextK, idleMaxMin, cycleMaxMin, watchInterval               int
	secondsPerMinute                                                    int
	reouvertures                                                        int      // a delivered project reopened by this run (livraison.go)
	versionRappels                                                      int      // deliveries reopened for a version nobody prepared (outil_github_version.go)
	versionDite                                                         string   // the version state last said in the log
	notesLues                                                           []string // the notes this cycle reads (remarques.go)
	notesPlan                                                           string   // the plan before it
	notesCadrage                                                        bool
	closeAfterMilestone, stayAliveAtEnd, keepAwake                      string
	model, fallbackModel, effort, subagentModel, framingModel           string
	workerModel, cheapModel, language, phraseLangue                     string

	argsSurs                                                     []string
	appendFichierOK, agentsFichierOK, agentsParJSON, pluginDirOK bool
	agentsJSON, pluginAthanor, extensionsAvant, ouvrirAvant      string
	pluginsDirs                                                  []string
	unrealMCP, robloxMCP, blenderMCP, mcpProgrammes              bool
	unrealURL, unrealPrecedent, blenderEchec, identitePrecedente string
	robloxSansPlace, syncAnnonce, paralleleRefusSignale          bool
	ecranImposs, ecranSignale                                    bool
	ecranAvant                                                   map[string]string

	cycle int
	// the work time limit (MAX_HOURS): the time the pilot worked, kept in prive/travail; its waits (dormir)
	// and the time it is stopped never count
	travail        time.Duration
	etatLimite     string // the limit it stops at (arreterSurLimite)
	ticTravail     time.Time
	sommeil        time.Duration
	etatPhase      string
	etatReprise    string
	etatDebutCycle string
	etatOuvriers   string
	modeleCycle    string
	fichierLog     string
	verrouVu       bool
	parallel       bool
	parallelMax    int
	eco            bool          // the eco mode (ECO=1 in .athanor/.env): every lever but the model and the effort set for the quota
	chaine         *chaineJalons // the milestones of the current cycle when it takes several (jalons_chaine.go)
	fondDefaut     string        // CLAUDE_CODE_DISABLE_BACKGROUND_TASKS outside those cycles
	optionsCycle   string        // what the current cycle runs with, for stats.tsv: "ponytail,eco,fast,rtk"
	relaisAuto     bool          // RELAY_CONTEXT_K=auto: the threshold worked out for the project at each cycle (seuilRelaisAuto)
	relaisBaseK    int           // RELAY_CONTEXT_K as set; relayContextK is it (or auto's) capped for the cycle's AI (seuilRelaisConnexion)
	relaisMaxK     int           // auto only: how far a session that has changed nothing yet may go (0: no further)
	seuilCycleK    int           // that threshold for the current cycle, for stats.tsv (0: a fixed setting)
	// the slowest commands of the last cycle, for the next one's "Where things stand" (point_cycle.go)
	lentesDernierCycle []commandeLente
	outilsDernierCycle []commandeLente // its MCP tools that held Claude up (outilsLents)
	lecturesCycle      string          // what filled the last session (point_cycle.go)
	zoneVue            string          // the zone the last cycle had to itself (mode_hybride.go)
	rtkBin             string          // RTK, when Claude's commands go through it (its measures: mesureRTK)
	ecoAnnonce         string          // "1"/"0": the eco state last logged
	rapide             bool            // the fast mode (FAST=1 in .athanor/.env): quick checks only, the whole verification at the end
	hybride            bool            // the hybrid mode (HYBRID=1): test zones placed by the plan (mode_hybride.go)
	hybrideAnnonce     string          // "1"/"0": the hybrid state last logged
	rapideAnnonce      string          // "1"/"0": the fast state last logged
	automatisation     bool            // the automation kind (AUTOMATION=1 in .athanor/.env): tasks and a report, nothing fixed
	automatisationVue  string          // "1"/"0": the kind last logged
	refusRapide        int             // deliveries reopened by this run because the fast mode's verification was owed
	// what this pilot read, told to the app in STATE.json (reglages_pris.go): the tool's settings at its start,
	// the project's working modes at the start of its cycle
	empreinteReglages string
	modesLus          string
	modelesGlobaux    map[string]string // the project's own models (modeles_projet.go): Settings' ones, read at the start
	modelesLus        string            // the project's own, as read at the start of this cycle (resumeModeles)
	modelesAnnonce    string            // the project's own last logged
	bashMax           string            // BASH_MAX_OUTPUT_LENGTH outside the eco mode
	quotaOuvriers     bool
	modeleVerif       string
	verrouFichier     *os.File
	pontCmd           *exec.Cmd
	syncCmd           *exec.Cmd
	ecranCmd          *exec.Cmd
	arretCh           chan struct{}
	arretOnce         sync.Once
	enArret           atomic.Bool
	battementStop     chan struct{}
	// several computers on the project (pcs_pilote.go): the milestone this computer took, its team
	jalonPC     *Jalon
	equipePC    *equipePC
	logsUneFois map[string]bool
	envoiGH     string // the last commit the automatic push was tried with (githubPousserNouveau)
	battementPC bool
	finiPC      atomic.Bool

	// the connection to Claude (connexion_claude.go): read again at each cycle and during the waits
	connexionMu     sync.Mutex
	connexion       connexionClaude
	origineConn     map[string]string
	connexionDepuis time.Time // the last change of connection: the quota of the logs before it is another account's
	connexionLue    bool      // relireConnexion has run once: what it finds then is the project's connection, not a change
	// the quota rules switch connections and every one allowed is at its limit: the first back, about then
	connexionsALimite bool
	repriseConnexions int64
	sondesQuota       map[string]time.Time // the smart quota's quick checks this pilot tried (quota_intelligent.go)

	// why it waits, for the phase raisonPhase (pourquoi_pilote.go); the troubles it goes on despite; the last
	// phase written in phases.tsv
	etatRaison  *MessageMoteur
	raisonPhase string
	soucis      map[string]*MessageMoteur
	phaseNotee  string
	souciGHLe   time.Time // when the automatic push failed (githubRepare)
	dernierEtat string    // the last state written, written again when a trouble is over
}

// logUneFois: a message said once while its cause lasts (oublierLogUneFois: it may be said again).
func (p *pilote) logUneFois(cle, msg string) {
	if p.logsUneFois == nil {
		p.logsUneFois = map[string]bool{}
	}
	if !p.logsUneFois[cle] {
		p.logsUneFois[cle] = true
		p.log(msg)
	}
}

func (p *pilote) oublierLogUneFois(cle string) { delete(p.logsUneFois, cle) }

func lireTexteCourt(chemin string) string {
	b, err := os.ReadFile(chemin)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func entierPilote(s string, defaut int) int {
	s = strings.TrimSpace(s)
	if !reEntierPilote.MatchString(s) {
		return defaut
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return defaut
	}
	return n
}

func entier64Pilote(s string, defaut int64) int64 {
	s = strings.TrimSpace(s)
	if !reEntierPilote.MatchString(s) {
		return defaut
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return defaut
	}
	return n
}

func pidSurPilote(s string) int {
	s = strings.TrimSpace(s)
	if !rePidSurPilote.MatchString(s) {
		return 0
	}
	n, _ := strconv.Atoi(s)
	return n
}

// priveDePilote: safety.sh's prive_de (same SHA-1 in WSL and native Windows for the same folder).
func priveDePilote(kit, projet string, natif bool) string {
	p := strings.TrimSuffix(strings.ReplaceAll(projet, `\`, "/"), "/")
	if natif {
		if len(p) >= 2 && p[1] == ':' {
			p = "/mnt/" + strings.ToLower(p[:1]) + p[2:]
		} else if m := reCheminGitBash.FindStringSubmatch(p); m != nil {
			p = "/mnt/" + strings.ToLower(m[1]) + m[2]
		}
	}
	h := sha1.Sum([]byte(p))
	return filepath.Join(kit, "logs", "pilotes", hex.EncodeToString(h[:])[:16])
}

func publierFichier(dest string, contenu []byte) error {
	dir := filepath.Dir(dest)
	if estLien(dir) {
		return os.ErrPermission
	}
	t, err := os.CreateTemp(dir, ".pub.*")
	if err != nil {
		return err
	}
	nom := t.Name()
	_, err = t.Write(contenu)
	_ = t.Chmod(0o644)
	if e := t.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(nom)
		return err
	}
	err = os.Rename(nom, dest)
	// Windows: dest open for an instant by a reader (the app reads STATE.json all the time) refuses the rename;
	// given up, the page kept the state before (a pilot just started still said "stopped")
	for i := 0; err != nil && estWindows && i < 40; i++ {
		time.Sleep(25 * time.Millisecond)
		err = os.Rename(nom, dest)
	}
	if err != nil {
		_ = os.Remove(nom)
		return err
	}
	return nil
}

// assainirAtelier: the links placed in the workshop etat (the project's .athanor) and on its .git removed.
func assainirAtelier(etat string) {
	projet := filepath.Dir(etat)
	if estLien(etat) {
		_ = os.Remove(etat)
	}
	_ = os.MkdirAll(etat, 0o755)
	_ = os.Remove(filepath.Join(etat, ".athanor")) // left empty by versions up to 3.1.5, which walked that folder instead
	// the workers' copies, and the project's own tools (a JDK, a venv hold links; Athanor never reads them)
	work, outils := filepath.Join(etat, "work"), filepath.Join(etat, "tools")
	_ = filepath.WalkDir(etat, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if (p == work || p == outils) && d.IsDir() {
			return filepath.SkipDir
		}
		if d.Type()&os.ModeSymlink != 0 {
			_ = os.Remove(p)
		}
		return nil
	})
	for _, rel := range []string{".git", filepath.Join(".git", "info"), filepath.Join(".git", "info", "exclude")} {
		p := filepath.Join(projet, rel)
		if estLien(p) {
			_ = os.Remove(p)
		}
	}
}

func copierDossierModeles(src, dst string) {
	_ = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return nil
		}
		cible := filepath.Join(dst, rel)
		if d.IsDir() {
			_ = os.MkdirAll(cible, 0o755)
			return nil
		}
		if d.Type().IsRegular() {
			if b, err := os.ReadFile(p); err == nil {
				_ = os.MkdirAll(filepath.Dir(cible), 0o755)
				perm := fs.FileMode(0o644)
				if info, e := d.Info(); e == nil {
					perm = info.Mode().Perm()
				}
				_ = os.WriteFile(cible, b, perm)
			}
		}
		return nil
	})
}

// maxJournalPilote: the private pilot.log turns over past this size (pilot.log.1 keeps the one before). Its published
// copy is the whole file: it only grows until it turns over, so the page's follower (journal.go, by position) reads
// each line once; a sliding window of the last lines, rewritten at each line, sent it lines twice or cut them.
var maxJournalPilote int64 = 512 << 10

func (p *pilote) log(msg string) {
	m := fmt.Sprintf("[%s] %s", time.Now().Format("2006-01-02 15:04:05"), msg)
	fmt.Println(m)
	jPrive := filepath.Join(p.prive, "pilot.log")
	if fi, err := os.Stat(jPrive); err == nil && fi.Size() > maxJournalPilote {
		_ = os.Remove(jPrive + ".1")
		_ = os.Rename(jPrive, jPrive+".1") // a program still writing to it (Unreal, rojo, an MCP) goes on in .1
	}
	if f, err := os.OpenFile(jPrive, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		_, _ = f.WriteString(m + "\n")
		f.Close()
	}
	if b, err := os.ReadFile(jPrive); err == nil {
		if int64(len(b)) > maxJournalPilote { // the rename refused (a program holds it on Windows): its end only
			b = b[int64(len(b))-maxJournalPilote:]
			if i := bytes.IndexByte(b, '\n'); i >= 0 {
				b = b[i+1:]
			}
		}
		_ = publierFichier(filepath.Join(p.etat, "pilot.log"), b)
	}
}

func (p *pilote) compterFileAttente() int {
	fs, _ := filepath.Glob(filepath.Join(p.etat, "queue", "*.md"))
	n := 0
	for _, f := range fs {
		if st, err := os.Stat(f); err == nil && !st.IsDir() {
			n++
		}
	}
	_ = os.Setenv("FILE_ATTENTE_N", strconv.Itoa(n))
	return n
}

func couperCaracteres(s string, max int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
}

func (p *pilote) statut(etat string) {
	now := time.Now()
	p.dernierEtat = etat
	p.githubRepare()
	txt := fmt.Sprintf("Updated : %s\nCycle   : %d\nState   : %s\n", now.Format("2006-01-02 15:04:05"), p.cycle, etat)
	_ = publierFichier(filepath.Join(p.etat, "STATUS.txt"), []byte(txt))
	phase := p.etatPhase
	if phase == "" {
		phase = "attente"
	}
	attente := p.compterFileAttente()
	jalon := ""
	if p.jalonPC != nil && p.jalonPC.Complet != "" { // several computers: the one this computer took
		jalon = couperCaracteres(p.jalonPC.Complet, 194)
	} else if b, err := os.ReadFile(filepath.Join(p.etat, "PLAN.md")); err == nil {
		if m := reJalonOuvertPilote.FindSubmatch(planLibre(p.etat, b)); m != nil {
			jalon = couperCaracteres(strings.TrimSuffix(string(m[1]), "\r"), 194)
		}
	}
	commit := ""
	if out, err := gitSortie(p.projet, "log", "-1", "--pretty=%h %s"); err == nil {
		commit = couperCaracteres(strings.TrimSpace(out), 160)
	}
	cx := p.connexionActuelle()
	modele := cx.modeleReel(p.kit, p.modeleChef(cx))
	var o objetJSON
	o.mettre("maj", now.Format("2006-01-02T15:04:05"))
	o.mettre("pid", os.Getpid())
	o.mettre("phase", phase)
	o.mettre("etat", etat)
	o.mettre("cycle", p.cycle)
	o.mettre("template", modele)
	if cx.ia() {
		o.mettre("ia", cx.nomService())
	}
	o.mettre("journal", p.fichierLog)
	o.mettre("jalon_en_cours", jalon)
	o.mettre("dernier_commit", commit)
	o.mettre("reprise_prevue", p.etatReprise)
	o.mettre("debut_cycle", p.etatDebutCycle)
	o.mettre("ouvriers", p.etatOuvriers)
	o.mettre("demandes_en_attente", attente)
	o.mettre("reglages", p.empreinteReglages)
	o.mettre("modes", p.modesLus)
	raison := p.raisonEcrite(phase)
	o.mettre("raison", raison)
	if phase == "arrete" && raison != nil {
		o.mettre("limite", p.etatLimite)
	}
	o.mettre("soucis", p.soucisEcrits())
	p.noterPhase(phase, raison, now)
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if enc.Encode(o) == nil {
		_ = publierFichier(filepath.Join(p.etat, "STATE.json"), b.Bytes())
	}
}

func (p *pilote) synchroniserDemande() {
	req := filepath.Join(p.etat, "REQUEST.md")
	b, err := os.ReadFile(req)
	if err != nil {
		return
	}
	sum := sha256.Sum256(b)
	nouveau := hex.EncodeToString(sum[:])
	shaFile := filepath.Join(p.prive, "demande.sha")
	ancien := lireTexteCourt(shaFile)
	attendues, retirees := p.suivreNotes(nouveau == ancien)
	fChange := filepath.Join(p.etat, "REQUEST_CHANGED")
	if nouveau != ancien {
		_ = os.WriteFile(shaFile, []byte(nouveau+"\n"), 0o644)
		// ancien "": the first time on this computer; a project with its plan still has its notes to read
		if ancien != "" || attendues && p.planPret() {
			if !fichierRegulierPilote(fChange) { // kept as it is otherwise: it may tell a withdrawn note
				_ = os.WriteFile(fChange, []byte(time.Now().Format("2006-01-02 15:04")+"\n"), 0o644)
			}
			p.log("REQUEST.md has changed: Claude will take it into account on the next cycle.")
		}
	}
	if len(retirees) > 0 {
		if f, err := os.OpenFile(fChange, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = fmt.Fprintf(f, "\nThe user withdrew these notes from .athanor/REQUEST.md:\n- %s\n", strings.Join(retirees, "\n- "))
			f.Close()
		}
	}
}

func (p *pilote) prochaineDemande() bool {
	fs, _ := filepath.Glob(filepath.Join(p.etat, "queue", "*.md"))
	var fichiers []string
	for _, f := range fs {
		if st, err := os.Lstat(f); err == nil && st.Mode().IsRegular() {
			fichiers = append(fichiers, f)
		}
	}
	sort.Strings(fichiers)
	if len(fichiers) == 0 {
		return false
	}
	f := fichiers[0]
	nom := strings.TrimSuffix(filepath.Base(f), ".md")
	faite := filepath.Join(p.etat, "done", fmt.Sprintf("%s-%s.md", time.Now().Format("20060102-150405"), nom))
	if os.MkdirAll(filepath.Join(p.etat, "done"), 0o755) != nil || os.Rename(f, faite) != nil {
		p.log(fmt.Sprintf("Queue: cannot remove %q (%s).", nom, f))
		return false
	}
	b, _ := os.ReadFile(faite)
	texte := strings.ReplaceAll(string(b), "\r", "")
	if req, err := os.OpenFile(filepath.Join(p.etat, "REQUEST.md"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		_, _ = fmt.Fprintf(req, "\n\n## Next request (%s, %s)\n\n%s\n", time.Now().Format("2006-01-02 15:04"), nom, texte)
		req.Close()
	}
	fr := filepath.Join(p.etat, "FINAL_REPORT.md")
	if fb, err := os.ReadFile(fr); err == nil {
		nf := reStatusDonePilote.ReplaceAllString(string(fb), "STATUS: REOPENED (next request in REQUEST.md)")
		_ = os.WriteFile(fr, []byte(nf), 0o644)
	}
	plan := filepath.Join(p.etat, "PLAN.md")
	if _, err := os.Stat(plan); err == nil {
		if pf, err := os.OpenFile(plan, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			_, _ = fmt.Fprintf(pf, "\n- [ ] Resume: new request %q\n  - Re-read this request (the \"Next request\" section of .athanor/REQUEST.md), turn it into verifiable milestones appended to this plan (cut into stages if it is too large for 25 milestones, as .athanor/guides/FRAMING.md says), the last one being a new delivery (.athanor/FINAL_REPORT.md with STATUS: DONE).\n", nom)
			pf.Close()
		}
	}
	p.synchroniserDemande()
	noterReouverture(p.projet, Reouverture{Demandes: []string{nom}}) // the Delivery tab's why
	noterLivraison(p.projet)                                         // taken in now: the delivery of this request must not be reopened by the request itself
	restants := p.compterFileAttente()
	p.log(fmt.Sprintf("Request done: moving on to %q (queue: %d remaining).", nom, restants))
	return true
}

func arrondirStat(v float64, mult float64) string {
	r := math.Round(v*mult) / mult
	if r == 0 {
		return "0"
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}

func (p *pilote) enregistrerStats(f, etat, etiquette, depot string, c connexionClaude) {
	if etiquette == "" {
		etiquette = strconv.Itoa(p.cycle)
	}
	if depot == "" {
		depot = p.projet
	}
	statsPrive := filepath.Join(p.prive, "stats.tsv")
	if st, err := os.Stat(statsPrive); err != nil || st.Size() == 0 {
		_ = os.WriteFile(statsPrive, []byte("horodatage\tcycle\tmodele\tetat\tminutes\tminutes_api\ttours\tcout_usd\tentree_tokens\tcache_lu\tcache_ecrit\tsortie_tokens\tcontexte_max\tcommit\testimation\toptions\trtk_entree\trtk_economise\tseuil_relais_k\n"), 0o644)
	}
	tarifs := filepath.Join(p.kit, "logs", "tarifs.json")
	var res map[string]any
	var pic int64
	var fins finsCycle // travail_fond.go
	for _, o := range lignesJSON(f, 0) {
		fins.ligne(o)
		switch o["type"] {
		case "result":
			res = o
		case "assistant":
			if o["parent_tool_use_id"] == nil {
				u := dict(dict(o["message"])["usage"])
				if u != nil {
					var tot int64
					for _, k := range []string{"input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens"} {
						if v, ok := entierJSON(u[k]); ok {
							tot += v
						}
					}
					if tot > pic {
						pic = tot
					}
				}
			}
		}
	}
	estime := 0
	if fins.apresLaFin {
		res = nil // what followed is not in its figures: counted from the turns
	}
	if res != nil {
		coutApprendre(tarifs, f)
	} else {
		debutS := time.Now().Unix()
		if t, err := time.ParseInLocation("2006-01-02T15:04:05", p.etatDebutCycle, time.Local); err == nil {
			debutS = t.Unix()
		}
		var brut string

		brut = strings.TrimSpace(coutEstimer(tarifs, f, p.configClaude))

		if brut != "" {
			dec := json.NewDecoder(strings.NewReader(brut))
			dec.UseNumber()
			if dec.Decode(&res) == nil && res != nil {
				d := time.Now().Unix() - debutS
				res["duration_ms"] = json.Number(strconv.FormatInt(d*1000, 10))
				estime = 1
			}
		}
	}
	var minutes, minutesAPI, tours, coutUSD, entree, cacheLu, cacheEcrit, sortie string
	if res != nil {
		dur, _ := nombreJSON(res["duration_ms"])
		durAPI, _ := nombreJSON(res["duration_api_ms"])
		nt, _ := entierJSON(res["num_turns"])
		cost, _ := nombreJSON(res["total_cost_usd"])
		u := dict(res["usage"])
		it, _ := entierJSON(u["input_tokens"])
		cr, _ := entierJSON(u["cache_read_input_tokens"])
		cw, _ := entierJSON(u["cache_creation_input_tokens"])
		ot, _ := entierJSON(u["output_tokens"])
		minutes = arrondirStat(dur/60000.0, 10)
		minutesAPI = arrondirStat(durAPI/60000.0, 10)
		tours = strconv.FormatInt(nt, 10)
		if c.ia() { // Claude Code counts with Claude's prices: the service's, from its fiche
			cost = coutIA(c.IA, res)
		}
		coutUSD = arrondirStat(cost, 100)
		noterDepense(p.kit, c.Mode, c.ID, cost, filepath.Base(p.projet), "cycle "+etiquette)
		entree = strconv.FormatInt(it, 10)
		cacheLu = strconv.FormatInt(cr, 10)
		cacheEcrit = strconv.FormatInt(cw, 10)
		sortie = strconv.FormatInt(ot, 10)
	}
	commit := ""
	if strings.HasPrefix(depot, "ref:") {
		commit, _ = gitSortie(p.projet, "log", "-1", "--pretty=%h", strings.TrimPrefix(depot, "ref:"))
	} else {
		commit, _ = gitSortie(depot, "log", "-1", "--pretty=%h")
	}
	commit = strings.TrimSpace(commit)
	modele := p.modeleCycle
	if !strings.HasPrefix(depot, "ref:") { // (a worker's: its own already)
		modele = p.modeleChef(c)
	}
	modele = c.modeleReel(p.kit, modele)
	if modele == "" {
		modele = "defaut"
	}
	// what this cycle ran with (ponytail, eco, rtk) and what RTK spared since the last line (its own measures)
	rtkEntree, rtkEconomise := p.mesureRTK()
	seuil := "" // RELAY_CONTEXT_K=auto only: the threshold the cycle ran with
	if p.seuilCycleK > 0 {
		seuil = strconv.Itoa(p.seuilCycleK)
	}
	ligne := fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\t%d\t%s\t%d\t%d\t%s\n",
		time.Now().Format("2006-01-02T15:04:05"), etiquette, modele, etat,
		minutes, minutesAPI, tours, coutUSD, entree, cacheLu, cacheEcrit, sortie,
		pic, commit, estime, p.optionsCycle, rtkEntree, rtkEconomise, seuil)
	if sf, err := os.OpenFile(statsPrive, os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		_, _ = sf.WriteString(ligne)
		sf.Close()
	}
	if b, err := os.ReadFile(statsPrive); err == nil {
		_ = publierFichier(filepath.Join(p.etat, "stats.tsv"), b)
	}
}

// dormir: the pilot waits; true when the wait was cut short by a new connection to Claude put in Settings
// (read every few seconds: the quota, the key or the budget it waited for may be another account's now).
func (p *pilote) dormir(secondes int) bool {
	debutSommeil := time.Now()
	defer func() { p.sommeil += time.Since(debutSommeil) }() // a wait is never work (compterTravail)
	s := secondes * p.secondsPerMinute / 60
	var d time.Duration
	if s > 0 {
		d = time.Duration(s) * time.Second
	} else if secondes > 0 && p.secondsPerMinute > 0 {
		d = 50 * time.Millisecond
	} else {
		return false
	}
	fin := time.Now().Add(d)
	for {
		reste := time.Until(fin)
		if reste <= 0 {
			return false
		}
		if reste > pasConnexion {
			reste = pasConnexion
		}
		t := time.NewTimer(reste)
		select {
		case <-t.C:
		case <-p.arretCh:
			t.Stop()
			p.quitterSurSignal()
		}
		if p.relireConnexion() {
			return true
		}
	}
}

// pasConnexion: how often a wait reads the connection again
var pasConnexion = 10 * time.Second

func (p *pilote) estTermine() bool {
	b, err := os.ReadFile(filepath.Join(p.etat, "FINAL_REPORT.md"))
	return err == nil && reStatusDonePilote.Match(b)
}

func (p *pilote) terminer(msg string) {
	p.finPC() // its milestone is free for the other computers
	p.log(msg)
	if p.etatPhase == "" {
		p.etatPhase = "termine"
	} else if p.etatPhase != "termine" {
		p.etatPhase = "arrete" // stopped by itself (maximum duration…): never read as an unexpected stop
	}
	p.statut(msg)
	if p.stayAliveAtEnd == "1" {
		p.log("The pilot stays on standby. To stop it: stop")
		for {
			if _, err := os.Stat(filepath.Join(p.etat, "STOP")); err == nil {
				break
			}
			t := time.NewTimer(60 * time.Second)
			select {
			case <-t.C:
			case <-p.arretCh:
				t.Stop()
				p.quitterSurSignal()
			}
		}
		p.log("Stop requested (STOP file).")
	}
	p.nettoyerSortie()
	os.Exit(0)
}

func (p *pilote) connexionPresente() bool {
	c := p.connexionActuelle()
	if c.presente() {
		return true
	}
	if c.api() || c.ia() {
		return false // API mode, an AI service: the key only (Claude Code's own sign-in is the subscription's)
	}
	_, err := os.Stat(filepath.Join(p.configClaude, ".credentials.json"))
	return err == nil
}

func (p *pilote) connexionActuelle() connexionClaude {
	p.connexionMu.Lock()
	defer p.connexionMu.Unlock()
	return p.connexion
}

// relireConnexion: the connection of .env read again; true when it changed (another token, another key,
// the other mode): it is used from the next run of Claude on, and what waited on the old one stops waiting.
func (p *pilote) relireConnexion() bool {
	// read once: on Windows .env cannot be opened for an instant while EcrireEnv renames over it
	lignes := LireEnv(filepath.Join(p.kit, ".env"))
	if lignes == nil {
		return false // no .env, empty, or caught mid-write: the connection as it was
	}
	p.connexionMu.Lock()
	actuel := p.connexion.ID
	p.connexionMu.Unlock()
	choix := choisirConnexion(lignes, p.kit, p.origineConn, connexionsDuProjet(p.projet), p.projet, p.basculeActive(), actuel)
	c := choix.Connexion
	p.connexionMu.Lock()
	avant, premiere := p.connexion, !p.connexionLue
	p.connexion, p.connexionLue = c, true
	p.connexionsALimite, p.repriseConnexions = choix.ALimite, choix.Reprise
	if c.empreinte() == avant.empreinte() {
		p.connexionMu.Unlock()
		return false
	}
	p.connexionDepuis = time.Now()
	p.connexionMu.Unlock()
	// the fallback model and the workers' pause were the old account's quota
	for _, f := range []string{"secours_jusqua", "serie_jusqua", "sonde_quota"} {
		_ = os.Remove(filepath.Join(p.prive, f))
	}
	cible := "Claude"
	if c.ia() || avant.ia() {
		cible = "the AI"
	}
	if premiere { // the project's own connection (Manage), read as the pilot starts: no change, but which one it is
		p.log("Connection to " + cible + ": the pilot works with the " + c.nom() + ".")
		return true
	}
	if avant.ID != "" && c.ID != "" { // one of the list for another: a switch, its reset, or the order changed
		p.log("Connection to " + cible + ": the pilot goes on with the " + c.nom() + ", at once.")
		return true
	}
	quoi := "a new " + c.nom()
	if c.Mode != avant.Mode {
		quoi = "the " + c.nom() + " (mode " + c.Mode + ")"
	}
	p.log("Connection to " + cible + " changed in Settings: the pilot goes on with " + quoi + ", at once.")
	return true
}

// basculeActive: the quota rules of this project (the kit's, or its own) switch connections at a limit, or a
// connection of Settings › AI has a limit of its own.
func (p *pilote) basculeActive() bool {
	return basculeConnexions(filepath.Join(p.kit, "logs", "quota-arret.json"), p.kit, p.projet) || limitesPropres(p.kit)
}

// actionQuotaPlein: what the limit of the window Claude refused (five_hour, seven_day, seven_day_<model>) says on the
// connection in use: its percent is passed, "no limit" with an action is 100 %; "" none (automatic).
func (p *pilote) actionQuotaPlein(typeLimite string) string {
	f := typeLimite
	if strings.HasPrefix(f, "seven_day_") {
		f = "modele"
	}
	c := p.connexionActuelle()
	return reglesConnexion(filepath.Join(p.kit, "logs", "quota-arret.json"), p.projet, c.ID, c.SeuilPropre)[f].action
}

// basculer: the connection in use is at its limit until jusqua (raison: which window, how full): marked for every
// pilot (seuil, fenetre: the percent of the window reached; 0, "" for Claude's refusal or a spent budget), then the next
// one allowed is taken.
// False when there is no other (a single connection, or every one at its limit: attendreConnexionLibre waits for the
// first one back).
func (p *pilote) basculer(jusqua int64, seuil int, fenetre, raison string) bool {
	c := p.connexionActuelle()
	if c.ID == "" {
		return false
	}
	marquerConnexion(p.kit, c.ID, jusqua, seuil, fenetre, raison)
	p.noterSonde(c.ID) // known full right now: checked again later (sonderPleines)
	p.relireConnexion()
	p.connexionMu.Lock()
	aLimite, suivante := p.connexionsALimite, p.connexion
	p.connexionMu.Unlock()
	if aLimite || suivante.ID == c.ID {
		return false
	}
	p.log(fmt.Sprintf("Quota of the %s at its limit (%s): switching to the %s.", c.nom(), raison, suivante.nom()))
	return true
}

// attendreConnexionLibre: every connection allowed is at its limit: the pilot pauses until the first one is back
// (read again every minute: a reset, a connection added or freed in Settings), true when it waited.
func (p *pilote) attendreConnexionLibre() bool {
	p.connexionMu.Lock()
	aLimite, reprise := p.connexionsALimite, p.repriseConnexions
	p.connexionMu.Unlock()
	if !aLimite {
		return false
	}
	quand := "a connection is freed in Settings"
	if reprise > 0 {
		quand = "about " + time.Unix(reprise+60, 0).Format("2006-01-02 15:04")
	}
	p.attendre("quota", &MessageMoteur{Cle: raisonToutesPleines})
	p.etatReprise = ""
	if reprise > 0 {
		p.etatReprise = time.Unix(reprise+60, 0).Format("2006-01-02 15:04")
	}
	p.log("Every connection to Claude allowed for this project is at its quota limit: pausing until " + quand + ", then resuming automatically.")
	p.statut("All connections at their limit, resuming around " + quand)
	for !fichierRegulierPilote(filepath.Join(p.etat, "STOP")) {
		p.dormir(60)
		p.sonderPleines(false)
		p.relireConnexion()
		p.connexionMu.Lock()
		aLimite = p.connexionsALimite
		p.connexionMu.Unlock()
		if !aLimite {
			p.log("A connection to Claude is back: resuming with the " + p.connexionActuelle().nom() + ".")
			break
		}
	}
	p.etatPhase, p.etatReprise = "", ""
	return true
}

// arreterSurDepense: API mode, the automatic stop of Overview › API spend reached: the pilot starts no new
// cycle and stops (the spend is known at the end of each cycle: it stops after the cycle that reached it).
func (p *pilote) arreterSurDepense() {
	c := p.connexionActuelle()
	if atteint, depense := arretDepenseAtteint(p.kit, c); atteint {
		p.arreterSurLimite("depense", &MessageMoteur{Cle: "Your limit: {0} $. Spent on this API key: {1} $.", Args: []any{fmt.Sprintf("%.2f", c.Arret), fmt.Sprintf("%.2f", depense)}},
			fmt.Sprintf("API spend at %.2f $, past the automatic stop at %.2f $: the pilot stops after this cycle (Overview › API spend: raise or switch off the stop, then Start).", depense, c.Arret))
	}
}

// attendreBudget: API mode, the budget spent: the pilot waits (true) until it is raised, counted again, or
// another connection is set; false when there is nothing to wait for.
func (p *pilote) attendreBudget() bool {
	atteint, depense := budgetAtteint(p.kit, p.connexionActuelle())
	if !atteint {
		return false
	}
	c := p.connexionActuelle()
	p.attendre("budget", &MessageMoteur{Cle: "API budget reached: {0} $ spent of {1} $.", Args: []any{fmt.Sprintf("%.2f", depense), fmt.Sprintf("%.2f", c.Budget)}})
	p.etatReprise = ""
	p.log(fmt.Sprintf("API budget reached: %.2f $ spent of %.2f $. The pilot waits: raise the budget, count again (Overview › API spend) or put another API key in Settings, and it resumes at once.", depense, c.Budget))
	p.statut(fmt.Sprintf("API budget reached (%.2f $ of %.2f $): waiting for Settings", depense, c.Budget))
	for {
		if fichierRegulierPilote(filepath.Join(p.etat, "STOP")) {
			break
		}
		p.dormir(60)
		if a, _ := budgetAtteint(p.kit, p.connexionActuelle()); !a {
			p.log("API budget: room again, resuming.")
			break
		}
	}
	p.etatPhase = ""
	return true
}

func (p *pilote) tachesEtat() (pourVous, aTraiter int) {
	return etatTachesCompte(p.projet)
}

func etatTachesCompte(projet string) (int, int) {
	f := lireTachesUtil(projet)
	r := lireReponsesUtil(projet)
	pv, at := 0, 0
	for _, t := range f.taches {
		if t.statut == "ok" || t.statut == "resolu" {
			continue
		}
		if int64(len(r[t.id])) > t.tour {
			at++
		} else {
			pv++
		}
	}
	return pv, at
}

func (p *pilote) signalerReponses() {
	pv, at := p.tachesEtat()
	fAns := filepath.Join(p.etat, "FOR_YOU_ANSWERED")
	if at > 0 {
		if _, err := os.Stat(fAns); err != nil {
			p.log(fmt.Sprintf("You answered %d task(s): Claude checks them first.", at))
		}
		_ = publierFichier(fAns, []byte(time.Now().Format("2006-01-02 15:04")+"\n"))
	} else {
		_ = os.Remove(fAns)
	}
	fWait := filepath.Join(p.etat, "WAITING_FOR_YOU")
	if _, err := os.Stat(fWait); err == nil && (pv == 0 || at > 0) {
		_ = os.Remove(fWait)
	}
}

func (p *pilote) attendreUtilisateur() {
	pv, at := p.tachesEtat()
	fWait := filepath.Join(p.etat, "WAITING_FOR_YOU")
	fStop := filepath.Join(p.etat, "STOP")
	if pv == 0 || at > 0 {
		_ = os.Remove(fWait)
		return
	}
	p.log(fmt.Sprintf("Waiting for you: %d task(s) on the For you page. The pilot resumes as soon as you answer one.", pv))
	p.etatPhase = "attente_vous"
	p.statut(fmt.Sprintf("Waiting for you (%d task(s))", pv))
	shaDemande := func() string {
		b, err := os.ReadFile(filepath.Join(p.etat, "REQUEST.md"))
		if err != nil {
			return ""
		}
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:])
	}
	sha := shaDemande()
	n := 0
	for {
		if _, err := os.Stat(fWait); err != nil {
			break
		}
		if _, err := os.Stat(fStop); err == nil {
			break
		}
		p.dormir(10)
		pv, at = p.tachesEtat()
		if at > 0 || pv == 0 {
			break
		}
		if shaDemande() != sha {
			break
		}
		n++
		if n%30 == 0 {
			p.statut(fmt.Sprintf("Waiting for you (%d task(s))", pv))
		}
	}
	_ = os.Remove(fWait) // the wait went through dormir: it is not counted as work
	if _, err := os.Stat(fStop); err != nil {
		p.log("Resuming: an answer arrived (or the request changed).")
	}
	p.etatPhase = "entre_cycles"
}

func (p *pilote) cochesPlan() int {
	b, err := os.ReadFile(filepath.Join(p.etat, "PLAN.md"))
	if err != nil {
		return 0
	}
	return len(reJalonCochePilote.FindAll(b, -1))
}

func (p *pilote) planPret() bool {
	b, err := os.ReadFile(filepath.Join(p.etat, "PLAN.md"))
	return err == nil && reJalonToutPilote.Match(b)
}

// planCadre: what the framing wrote, for the log: its milestones or, when the request is cut into stages, those of
// the first one, and when the others are planned.
func (p *pilote) planCadre() (jalons int, etapes string) {
	b, _ := os.ReadFile(filepath.Join(p.etat, "PLAN.md"))
	plan := analyserPlan(string(b))
	_, jalons = progresEtape(plan)
	if e, n := etapesPlan(plan); n > 0 {
		etapes = fmt.Sprintf(" for stage %d of %d, each next stage planned in detail when the previous one is done", e, n)
	}
	return jalons, etapes
}

func journalQuotaPilote(chemin string) bool {
	objs := lignesJSON(chemin, 0)
	var res map[string]any
	rejected := false
	for _, o := range objs {
		switch o["type"] {
		case "result":
			res = o
		case "rate_limit_event":
			if info := dict(o["rate_limit_info"]); info != nil && info["status"] == "rejected" {
				rejected = true
			}
		}
	}
	if res != nil {
		if isErr, _ := res["is_error"].(bool); !isErr {
			return false
		}
	}
	if rejected {
		return true
	}
	if res != nil {
		if r, ok := texte(res["result"]); ok && reQuotaTextePilote.MatchString(r) {
			return true
		}
	}
	return false
}

// cheminsProjetsPilote: a project folder as the app writes it (logs/projects.txt) → as this pilot reaches it (WSL:
// wslpath once, not at every check)
var cheminsProjetsPilote sync.Map

// journauxQuotaCompte: the cycle logs of the app's other projects (logs/projects.txt) run on the connection id: with a list of connections, only the cycles noted on it (their logs/connexions.json); with a single
// connection, all of them.
func (p *pilote) journauxQuotaCompte(id string) []string {
	b, err := os.ReadFile(filepath.Join(p.kit, "logs", "projects.txt"))
	if err != nil {
		return nil
	}
	propres := filepath.Clean(filepath.Join(p.etat, "logs"))
	var out []string
	for _, d := range strings.Split(string(b), "\n") {
		if d = strings.TrimSpace(d); d == "" {
			continue
		}
		natif, ok := cheminsProjetsPilote.Load(d)
		if !ok {
			natif = cheminNatifPilote(d)
			cheminsProjetsPilote.Store(d, natif)
		}
		logs := filepath.Join(natif.(string), ".athanor", "logs")
		if filepath.Clean(logs) == propres {
			continue
		}
		cycles := map[string]string{}
		if id != "" {
			lireJSONFichier(fichierConnexionsCycles(logs), &cycles)
		}
		fs, _ := filepath.Glob(filepath.Join(logs, "cycle-*.jsonl"))
		for _, f := range fs {
			if id == "" || connexionDuJournal(cycles, f) == id {
				out = append(out, f)
			}
		}
	}
	if id == "" { // no list: .env's subscription, under the id its quota is asked with
		id = p.connexionSondee()
	}
	if id != "" && fichierRegulierPilote(fichierSondeQuota(p.kit, id)) { // Settings › AI › Refresh, sonderPleines: its quota now
		out = append(out, fichierSondeQuota(p.kit, id))
	}
	return out
}

func (p *pilote) seuilQuota() string {
	if d := p.depassementQuota(); d != nil {
		return fmt.Sprintf("%s\t%d\t%s", d.action, d.reinit, d.message)
	}
	return ""
}

// depassementQuota: the limit of the connection in use (this project's, else Settings', reglesConnexion) its quota
// now meets, nil when none.
func (p *pilote) depassementQuota() *depassementQuota {
	p.connexionMu.Lock()
	c, depuis := p.connexion, p.connexionDepuis
	p.connexionMu.Unlock()
	return p.depassementQuotaDe(c, depuis)
}

// depassementQuotaDe: depassementQuota of the connection c, from the logs written after depuis.
func (p *pilote) depassementQuotaDe(c connexionClaude, depuis time.Time) *depassementQuota {
	regles := reglesConnexion(filepath.Join(p.kit, "logs", "quota-arret.json"), p.projet, c.ID, c.SeuilPropre)
	if len(regles) == 0 {
		return nil
	}
	logs := filepath.Join(p.etat, "logs")
	fs, _ := filepath.Glob(filepath.Join(logs, "*.jsonl"))
	if c.ID != "" { // its own cycles on another key of the list report that key's quota (a pilot started again on a key moved first)
		cycles := map[string]string{}
		lireJSONFichier(fichierConnexionsCycles(logs), &cycles)
		fs = slices.DeleteFunc(fs, func(f string) bool { return connexionDuJournal(cycles, f) != c.ID })
	}
	// the account's quota now: the newest report of any project on this connection, not this project's last one
	// (stopped at 80 %, the window started again since: another project saw 2 %, this one must not stay blocked)
	fs = append(fs, p.journauxQuotaCompte(c.ID)...)
	type j struct {
		f string
		t time.Time
	}
	var js []j
	for _, f := range fs {
		if st, err := os.Stat(f); err == nil && st.ModTime().After(depuis) { // another account's quota before
			js = append(js, j{f, st.ModTime()})
		}
	}
	sort.Slice(js, func(i, k int) bool { return js[i].t.After(js[k].t) })
	if len(js) == 0 {
		return nil
	}
	if len(js) > 6 {
		js = js[:6]
	}
	var noms []string
	for _, x := range js {
		noms = append(noms, x.f)
	}
	return verifierReglesQuota(regles, noms)
}

func (p *pilote) appliquerSeuilQuota() {
	if p.connexionActuelle().api() {
		return // the subscription's quota: an API key has none (its budget: attendreBudget)
	}
	d := p.depassementQuota()
	if d == nil {
		return
	}
	action, reinit, message := d.action, d.reinit, d.message
	fStop := filepath.Join(p.etat, "STOP")
	if action == "bascule" { // the threshold met between two cycles: this cycle starts on the next connection
		if p.basculer(reinit, d.seuil, d.fenetre, message) || p.attendreConnexionLibre() {
			return
		}
		action = "pause" // a single connection: nothing to switch to, it waits for its reset
	}
	if action == "pause" && reinit > 0 {
		reprise := time.Unix(reinit+60, 0).Format("2006-01-02 15:04")
		p.attendre("quota", raisonSeuil(d))
		p.etatReprise = reprise
		p.log(fmt.Sprintf("Quota threshold reached: %s. Pausing until about %s, then resuming automatically.", message, reprise))
		p.statut(fmt.Sprintf("Quota threshold reached (%s), resuming around %s", message, reprise))
		for time.Now().Unix() < reinit+60 {
			if _, err := os.Stat(fStop); err == nil {
				break
			}
			p.dormir(300)
			p.sonderPleines(true)
			if p.seuilQuota() == "" {
				break
			}
		}
		p.etatPhase = ""
		p.etatReprise = ""
		if _, err := os.Stat(fStop); err != nil {
			p.log("Quota threshold: resuming.")
		}
		return
	}
	p.arreterSurLimite("quota", raisonArretSeuil(d, p.connexionActuelle()), fmt.Sprintf("Quota threshold reached: %s. The pilot stopped (Start to resume).", message))
}

var joursSemaineQuota = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

func attenteQuotaCalcul(texte string, maintenant time.Time, quotaWaitMin int) int {
	m := reResetsAtPilote.FindStringSubmatch(texte)
	if m != nil {
		jourStr := strings.ToLower(m[1])
		h, errH := strconv.Atoi(m[2])
		min := 0
		var errM error
		if m[3] != "" {
			min, errM = strconv.Atoi(m[3])
		}
		ampm := strings.ToLower(m[4])
		jourValide := jourStr == ""
		var jourCible time.Weekday
		if jourStr != "" {
			jourCible, jourValide = joursSemaineQuota[jourStr]
		}
		heureValide := errH == nil && errM == nil && min >= 0 && min <= 59
		if ampm != "" {
			if h < 1 || h > 12 {
				heureValide = false
			} else {
				if h == 12 {
					h = 0
				}
				if ampm == "pm" {
					h += 12
				}
			}
		} else if h < 0 || h > 23 {
			heureValide = false
		}
		if jourValide && heureValide {
			cible := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), h, min, 0, 0, maintenant.Location())
			if jourStr != "" {
				ecartJours := (int(jourCible) - int(maintenant.Weekday()) + 7) % 7
				cible = cible.AddDate(0, 0, ecartJours)
			}
			nowS, cibleS := maintenant.Unix(), cible.Unix()
			if cibleS <= nowS {
				if nowS-cibleS < 21600 {
					return 120
				}
				if jourStr != "" {
					cibleS += 7 * 86400
				} else {
					cibleS += 86400
				}
			}
			attente := int(cibleS - nowS + 120)
			if attente > 21600 {
				attente = 21600
			}
			if attente < 60 {
				attente = 60
			}
			return attente
		}
	}
	return quotaWaitMin * 60
}

func (p *pilote) nettoyerWorktrees() {
	p.garderAvances() // avance.go: a copy still there holds work nobody has kept yet
	ws, _ := filepath.Glob(filepath.Join(p.etat, "work", "*"))
	for _, w := range ws {
		if st, err := os.Stat(w); err == nil && st.IsDir() {
			if gitP(p.projet, nil, "worktree", "remove", "--force", w).Run() != nil {
				_ = os.RemoveAll(w)
			}
		}
	}
	_ = gitP(p.projet, nil, "worktree", "prune").Run()
}

func (p *pilote) nettoyerSortie() {
	if p.battementStop != nil {
		close(p.battementStop)
		p.battementStop = nil
	}
	if p.pontCmd != nil && p.pontCmd.Process != nil {
		_ = p.pontCmd.Process.Kill()
	}
	if p.syncCmd != nil && p.syncCmd.Process != nil {
		_ = p.syncCmd.Process.Kill()
	}
	if p.ecranCmd != nil && p.ecranCmd.Process != nil {
		_ = p.ecranCmd.Process.Kill()
	}
	_ = os.Remove(filepath.Join(p.prive, "pilot.pid"))
	_ = os.Remove(filepath.Join(p.etat, "pilot.pid"))
	_ = os.Remove(filepath.Join(p.etat, "pilot.version"))
	_ = os.Remove(filepath.Join(p.prive, "ecran"))
	_ = os.Remove(p.fichierEveil())
	_ = os.Remove(filepath.Join(p.prive, "arreter"))
	if p.verrouFichier != nil {
		p.verrouFichier.Close()
		p.verrouFichier = nil
	}
}

// codeRepliPilote: the Go pilot's exit after an internal error (a panic): pilot.sh carries on in bash.
const codeRepliPilote = 70

// recupererPanique: deferred at the top of the pilot and of its goroutines.
func (p *pilote) recupererPanique() {
	if r := recover(); r != nil {
		p.planter(r, debug.Stack())
	}
}

// planter: a Go error in the pilot. Its report first (logs/pilotes/…/pilote-go.crash), then everything it
// started is stopped (Claude, the workers, their worktrees, the bridge, the Rojo sync, the screen), the lock
// and pilot.pid are released, and the exit code tells pilot.sh to carry on with the bash pilot.
func (p *pilote) planter(r any, pile []byte) {
	if !p.enArret.CompareAndSwap(false, true) {
		select {}
	}
	f := filepath.Join(p.prive, "pilote-go.crash")
	if o, err := os.OpenFile(f, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		fmt.Fprintf(o, "%s Athanor %s, cycle %d\npanic: %v\n\n%s\n", time.Now().Format("2006-01-02 15:04:05"), versionAthanor, p.cycle, r, pile)
		o.Close()
	}
	sur := func(f func()) {
		defer func() { _ = recover() }()
		f()
	}
	sur(func() {
		p.log(fmt.Sprintf("The Go pilot hit an internal error (%v); its report: %s. The bash pilot takes over.", r, f))
	})
	journalArret := filepath.Join(p.prive, "arret.log")
	sur(func() {
		arreterSessionClaude(true, filepath.Join(p.prive, "claude_sid"), filepath.Join(p.prive, "claude_winpid"), journalArret)
	})
	sids, _ := filepath.Glob(filepath.Join(p.prive, "ouvrier_*.sid"))
	for _, s := range sids {
		sur(func() { arreterSessionClaude(true, s, strings.TrimSuffix(s, ".sid")+".winpid", journalArret) })
	}
	sur(p.nettoyerWorktrees)
	sur(p.nettoyerSortie)
	os.Exit(codeRepliPilote)
}

func (p *pilote) quitterSurSignal() {
	if !p.enArret.CompareAndSwap(false, true) {
		select {}
	}
	journalArret := filepath.Join(p.prive, "arret.log")
	arreterSessionClaude(false, filepath.Join(p.prive, "claude_sid"), filepath.Join(p.prive, "claude_winpid"), journalArret)
	_ = os.WriteFile(filepath.Join(p.prive, "claude_fin"), nil, 0o644) // a live display reading the log ends
	sids, _ := filepath.Glob(filepath.Join(p.prive, "ouvrier_*.sid"))
	for _, f := range sids {
		arreterSessionClaude(true, f, strings.TrimSuffix(f, ".sid")+".winpid", journalArret)
	}
	p.nettoyerWorktrees()
	p.log("Pilot stopped.")
	p.etatPhase = "arrete"
	p.statut("Stopped (restart with start)")
	p.nettoyerSortie()
	os.Exit(0)
}

func demandeRempliePilote(etat string) bool {
	b, err := os.ReadFile(filepath.Join(etat, "REQUEST.md"))
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSuffix(l, "\r")
		if !reLigneDemande.MatchString(l) && reAlnumPilote.MatchString(l) {
			return true
		}
	}
	return false
}

func (p *pilote) butCadrage(fermeture bool, limiteMin string) string {
	if fermeture {
		return fmt.Sprintf("/goal The framing is closed now: .athanor/PLAN.md is written from .athanor/REQUEST.md and the documents already in .athanor/docs (no more reading of attachments, no sub-agent, no code), %s, and .athanor/LOG.md has a new entry. Or stop after 12 turns. %s", formatJalonPilote, p.phraseLangue)
	}
	tb := ""
	if limiteMin != "" {
		tb = fmt.Sprintf(" The pilot gives this cycle %s minutes: write the plan well before that.", limiteMin)
	}
	return fmt.Sprintf("/goal The framing is done according to the framing steps of your instructions: .athanor/PLAN.md exists, %s; .athanor/docs/REQUIREMENTS.md and .athanor/docs/ARCHITECTURE.md exist; .athanor/LOG.md has a new entry. No code, no installation, no demo content in this cycle.%s Or stop after %d turns. %s", formatJalonPilote, tb, p.maxTurnsPerCycle, p.phraseLangue)
}

// butJalonSerie: a serial cycle's goal, pinned to the milestone that is next when the cycle starts. "The next
// unticked milestone" moved on as soon as Claude ticked one, and kept the session on the following one until
// the pilot killed it. "" when the plan has no unticked milestone with an identifier (the generic goal then).
func butJalonSerie(plan []byte, rapide bool, cadence string, tours int, langue string) string {
	m := reJalonOuvertPilote.FindSubmatch(plan)
	if m == nil {
		return ""
	}
	idm := reIdentJalon.FindStringSubmatch(string(m[1]))
	if idm == nil {
		return ""
	}
	id := idm[1] // as written in the plan ("M4.1", not identJalon's "M4_1"): Claude and the evaluator read it there
	check := "bash .athanor/check.sh has been run"
	if cadence != "" { // a long full check, not asked at every milestone (check_cadence.go)
		check = cadence
	}
	if rapide {
		check = "bash .athanor/check.sh has been run (its quick mode during the milestones, the full one in the final verification, as your fast-mode instructions say)"
	}
	return fmt.Sprintf("/goal Milestone %s of .athanor/PLAN.md is completed and verified according to your instructions: %s and its output, showing success, is displayed in this conversation; .athanor/PLAN.md ticks this milestone; .athanor/LOG.md has a new entry, which says who did what (the parts given to the team, or \"alone\" and why); git log shows the commit. If %s waits for a task of the user (athanor todo list), the first unticked milestone after it that does not wait takes its place; if %s is split into smaller milestones, the first one left takes its place; if every unticked milestone waits for the user, the goal is reached once athanor todo wait has run (athanor todo wait --until when it waits for a date). If .athanor/FOR_YOU_ANSWERED exists, every answered task is handled first (athanor todo ok, missing or resolved). One milestone only: once it is ticked and committed the goal is reached, and the next one is left to the next cycle. Or stop after %d turns. %s", id, check, id, id, tours, langue)
}

func (p *pilote) consignesCadrage(fermeture bool, limiteMin string) string {
	if fermeture {
		return "\n## This cycle: closing the framing\n\nThe framing cycle ended before the plan was written. Write `.athanor/PLAN.md` now, yourself, from `.athanor/REQUEST.md` and what is already in `.athanor/docs/`: each milestone one line starting with `- [ ] M1 : `. Do not read the attachments again, do not call any sub-agent, write no code. The missing details become milestones of the plan.\n"
	}
	guide, _ := os.ReadFile(filepath.Join(p.modeles, "guides", "FRAMING.md"))
	guide = append(guide, consigneTailleJalons(p.relayContextK)...) // relais_auto.go
	if p.hybrideActif() {
		guide = append(guide, consignesCadrageHybride...)
	}
	if limiteMin != "" {
		return fmt.Sprintf("\n## This cycle: the framing (time box of %s min)\n\nThis cycle only writes the plan, with the steps below: no code, no installation, no test of a tool, no demo content. The pilot stops it after %s minutes and starts the plan as it stands then: have `.athanor/PLAN.md` written within the first half of that time, refine after.\n\n%s", limiteMin, limiteMin, string(guide))
	}
	return fmt.Sprintf("\n## This cycle: the framing\n\nThis cycle only writes the plan, with the steps below: no code, no installation, no test of a tool, no demo content.\n\n%s", string(guide))
}
