package main

// The deliveries of a project (3.3.7): each final report that says DONE is kept, with what it was delivered at, in
// .athanor/done/livraisons/ (N.md and N.json, never overwritten; .athanor stays out of the project's repository, and
// done/ is shared by the team's computers). The Delivery tab reads them: the report in its sections, the figures, why
// the project was reopened and what was done since the previous delivery. Nothing asks Claude: the report, the plan, git.

import (
	"cmp"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Reouverture: why a delivered project was reopened, until its next delivery takes it.
type Reouverture struct {
	Le       string   `json:"le"`                 // RFC 3339, the first reopening
	Demandes []string `json:"demandes,omitempty"` // queued requests taken, by their names
	Ajouts   []string `json:"ajouts,omitempty"`   // lines added to REQUEST.md
	Modifiee bool     `json:"modifiee,omitempty"` // REQUEST.md edited without a new line
	Plan     int      `json:"plan,omitempty"`     // unticked milestones added to the plan
	Reponses int      `json:"reponses,omitempty"` // answered tasks of For you
	CI       bool     `json:"ci,omitempty"`       // GitHub's CI failed on the delivered commit (3.5.2)
	Version  bool     `json:"version,omitempty"`  // its version failed, or was not prepared (5.1.0)
}

// DepuisLivraison: what was done between the previous delivery and this one (a list, not a diff).
type DepuisLivraison struct {
	Jalons     []string `json:"jalons,omitempty"`
	Commits    []string `json:"commits,omitempty"` // "abc1234 subject", the newest first, maxCommitsDepuis at most
	NbCommits  int      `json:"nb_commits"`
	Fichiers   []string `json:"fichiers,omitempty"` // maxFichiersDepuis at most
	NbFichiers int      `json:"nb_fichiers"`
}

type Livraison struct {
	N         int              `json:"n"`
	Le        string           `json:"le"` // RFC 3339
	Commit    string           `json:"commit,omitempty"`
	Commits   int              `json:"commits,omitempty"` // the repository's commits up to it
	Jalons    []string         `json:"jalons,omitempty"`  // the ticked milestones
	Travail   int64            `json:"travail,omitempty"` // seconds of work so far (0: unknown)
	Tests     string           `json:"tests,omitempty"`   // as the report's figures say ("48 / 48")
	Empreinte string           `json:"empreinte"`         // the report without its STATUS line
	Raison    *Reouverture     `json:"raison,omitempty"`
	Depuis    *DepuisLivraison `json:"depuis,omitempty"`
	Annoncee  bool             `json:"annoncee,omitempty"` // kept since 4.1.1: shown as new until it is seen (an older one only when it holds alerts)
}

const (
	maxCommitsDepuis  = 100
	maxFichiersDepuis = 300
	maxAjoutsRaison   = 30
)

func dossierLivraisons(dossier string) string {
	return filepath.Join(dossier, ".athanor", "done", "livraisons")
}
func fichierReouverture(dossier string) string {
	return filepath.Join(dossierLivraisons(dossier), "reouverture.json")
}

// dossierLivrable: the project's folder of built files to hand over (an executable, an archive): in the workshop,
// or at the project's root as before; "" when neither holds anything.
func dossierLivrable(dossier string) string {
	for _, d := range []string{filepath.Join(dossier, ".athanor", "deliverable"), filepath.Join(dossier, "deliverable")} {
		if es, err := os.ReadDir(d); err == nil && len(es) > 0 {
			return d
		}
	}
	return ""
}

// citentAtelier: the files git follows that name the workshop (the project must work without it); the workshop
// shared on GitHub and an old deliverable apart.
func citentAtelier(dossier string) []string {
	out := sortieGit(dossier, "-c", "core.quotepath=off", "grep", "-lIF", "-e", ".athanor/", "--", ".", ":!.athanor", ":!deliverable")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// lireLivraisons: the kept deliveries, the first first.
func lireLivraisons(dossier string) []Livraison {
	es, _ := os.ReadDir(dossierLivraisons(dossier))
	var l []Livraison
	for _, e := range es {
		n, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".json"))
		if err != nil || n < 1 || !strings.HasSuffix(e.Name(), ".json") || !e.Type().IsRegular() {
			continue
		}
		var x Livraison
		lireJSONFichier(filepath.Join(dossierLivraisons(dossier), e.Name()), &x)
		if x.N == n {
			l = append(l, x)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].N < l[j].N })
	return l
}

var (
	reLigneStatut = regexp.MustCompile(`(?m)^[\s*_]*STATUS:.*$`)
	// a delivery reopened by what came after it (rouvrirApresLivraison, prochaineDemande), not a delivery refused
	// before it counted (the fast mode's debt, a secret in the commits)
	reRouvertApresLivraison = regexp.MustCompile(`STATUS: *REOPENED \((since the delivery|next request)`)
	reDateRemarque          = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{1,2}h\d{2} : `)
)

func sansStatut(s string) string {
	return strings.TrimSpace(reLigneStatut.ReplaceAllString(strings.ReplaceAll(s, "\r", ""), ""))
}

// ligneAjoutee: a line added to REQUEST.md as the tab shows it (a note's dash and date left out, its help line too).
func ligneAjoutee(l string) string {
	l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- "))
	if strings.HasPrefix(l, "(") && strings.HasSuffix(l, ")") {
		return ""
	}
	return reDateRemarque.ReplaceAllString(l, "")
}

// noterReouverture: why the delivered project is reopened, added to what reopened it since its delivery.
func noterReouverture(dossier string, r Reouverture) {
	var a Reouverture
	lireJSONFichier(fichierReouverture(dossier), &a)
	if a.Le == "" {
		a.Le = time.Now().Format(time.RFC3339)
	}
	a.Demandes = append(a.Demandes, r.Demandes...)
	for _, x := range r.Ajouts {
		if x = ligneAjoutee(x); x != "" && len(a.Ajouts) < maxAjoutsRaison {
			a.Ajouts = append(a.Ajouts, x)
		}
	}
	a.Modifiee = a.Modifiee || r.Modifiee && len(r.Ajouts) == 0
	a.Plan += r.Plan
	a.Reponses += r.Reponses
	a.CI = a.CI || r.CI
	a.Version = a.Version || r.Version
	if os.MkdirAll(dossierLivraisons(dossier), 0o755) != nil {
		return
	}
	b, _ := json.Marshal(a)
	_ = ecrireAtomique(fichierReouverture(dossier), b, 0o644)
}

// archiverLivraison: the final report kept as the next delivery, with its date, its commit, its milestones and the
// work time; nothing when the last one kept is the same report and nothing reopened the project since. ancienne: a
// report delivered before 3.3.7 (DONE, or REOPENED since), kept as Livraison 1.
func archiverLivraison(dossier string, travail int64, le time.Time, ancienne bool) bool {
	texte := lireTexteLivraison(filepath.Join(dossier, ".athanor", "FINAL_REPORT.md"))
	if strings.TrimSpace(texte) == "" || !ancienne && !reStatusDonePilote.MatchString(texte) {
		return false
	}
	empreinte := hacherTexte(sansStatut(texte))
	l := lireLivraisons(dossier)
	var raison *Reouverture
	if !ancienne {
		var r Reouverture
		lireJSONFichier(fichierReouverture(dossier), &r)
		if r.Le != "" {
			raison = &r
		}
	}
	if len(l) > 0 && l[len(l)-1].Empreinte == empreinte && raison == nil {
		return false
	}
	x := Livraison{N: 1, Le: le.Format(time.RFC3339), Travail: travail, Empreinte: empreinte, Raison: raison, Annoncee: !ancienne, Tests: testsRapport(sectionsRapport(texte)["chiffres"])}
	if len(l) > 0 {
		x.N = l[len(l)-1].N + 1
	}
	for _, j := range (Projet{Dossier: dossier}).lirePlanSansCache() {
		if j.Fait {
			x.Jalons = append(x.Jalons, couperTexte(strings.TrimSpace(j.Titre), 160))
		}
	}
	// the commit delivered: the last one made by then (a report kept later, before 3.3.7, keeps its own)
	if c, err := gitSortie(dossier, "rev-list", "-1", "--before="+le.Add(time.Minute).Format("2006-01-02 15:04:05 -0700"), "HEAD"); err == nil && c != "" {
		x.Commit = c
		x.Commits, _ = strconv.Atoi(sortieGit(dossier, "rev-list", "--count", c))
	}
	if len(l) > 0 {
		x.Depuis = depuisLivraison(dossier, l[len(l)-1], x)
	}
	rep := dossierLivraisons(dossier)
	if os.MkdirAll(rep, 0o755) != nil || ecrireAtomique(filepath.Join(rep, strconv.Itoa(x.N)+".md"), []byte(texte), 0o644) != nil {
		return false
	}
	b, _ := json.MarshalIndent(x, "", " ")
	if ecrireAtomique(filepath.Join(rep, strconv.Itoa(x.N)+".json"), b, 0o644) != nil { // last: listed once both are there
		return false
	}
	if raison != nil {
		_ = os.Remove(fichierReouverture(dossier))
	}
	return true
}

// depuisLivraison: the milestones ticked, the commits and the files touched between two deliveries.
func depuisLivraison(dossier string, avant, apres Livraison) *DepuisLivraison {
	d := &DepuisLivraison{}
	vus := map[string]bool{}
	for _, j := range avant.Jalons {
		vus[j] = true
	}
	for _, j := range apres.Jalons {
		if !vus[j] {
			d.Jalons = append(d.Jalons, j)
		}
	}
	if avant.Commit == "" || apres.Commit == "" || avant.Commit == apres.Commit {
		return d
	}
	plage := avant.Commit + ".." + apres.Commit
	d.NbCommits, _ = strconv.Atoi(sortieGit(dossier, "rev-list", "--count", plage))
	if s := sortieGit(dossier, "log", "--no-merges", "-n", strconv.Itoa(maxCommitsDepuis), "--format=%h %s", plage); s != "" {
		d.Commits = strings.Split(s, "\n")
	}
	if s := sortieGit(dossier, "-c", "core.quotepath=false", "diff", "--name-only", avant.Commit, apres.Commit); s != "" {
		f := strings.Split(s, "\n")
		d.NbFichiers = len(f)
		d.Fichiers = f[:min(len(f), maxFichiersDepuis)]
	}
	return d
}

// The report's sections, by their heading in the languages a report is written in (the template is English, Claude may
// write the project's language); a heading recognised by none takes its place in the template, else it is shown apart.
var clesSections = []string{"bref", "lancer", "construit", "ecarts", "limites", "decisions", "chiffres", "idees"}

var motsSections = []struct {
	cle string
	re  *regexp.Regexp
}{ // the first that matches wins: the figures before launching and testing ("tests" is in both)
	{"chiffres", regexp.MustCompile(`(?i)figure|chiffre|cifra|zahlen|numeri|número|numero|metric|statisti`)},
	{"ecarts", regexp.MustCompile(`(?i)deviation|écart|ecart|desviac|abweich|scostament|desvio`)},
	{"limites", regexp.MustCompile(`(?i)limit|límite|bug|grenze|known issue|problème|problema`)},
	{"decisions", regexp.MustCompile(`(?i)decision|décision|decisi|entscheid|decisõ`)},
	{"idees", regexp.MustCompile(`(?i)idea|idée|idee|ideia|later|plus tard|später|futur`)},
	{"lancer", regexp.MustCompile(`(?i)launch|lancer|run|ejecut|start|avvi|execut|lanç|test|probar`)},
	{"bref", regexp.MustCompile(`(?i)short|bref|summary|résumé|resumen|kurz|breve|resumo|overview`)},
	{"construit", regexp.MustCompile(`(?i)built|constru|costru|gebaut|réalisé|features|fonctionnalit`)},
}

// SectionRapport: a section of the report that none of clesSections took.
type SectionRapport struct {
	Titre string `json:"titre"`
	Texte string `json:"texte"`
}

// decouperRapport: the report's level-2 sections (level 1 when it has none), the lines of a code block never taken
// for a heading; what comes before the first one (the title, the STATUS line) left out.
func decouperRapport(texte string) []SectionRapport {
	lignes := strings.Split(strings.ReplaceAll(texte, "\r", ""), "\n")
	niveau := "# "
	code := false
	for _, l := range lignes {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			code = !code
		} else if !code && strings.HasPrefix(l, "## ") {
			niveau = "## "
			break
		}
	}
	var s []SectionRapport
	code = false
	premier := true
	for _, l := range lignes {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			code = !code
		}
		if !code && strings.HasPrefix(l, niveau) {
			if niveau == "# " && premier && len(s) == 0 { // the report's own title
				premier = false
				continue
			}
			s = append(s, SectionRapport{Titre: strings.TrimSpace(strings.TrimPrefix(l, niveau))})
			continue
		}
		if len(s) > 0 && !reLigneStatut.MatchString(l) {
			s[len(s)-1].Texte += l + "\n"
		}
	}
	for i := range s {
		s[i].Texte = strings.TrimSpace(s[i].Texte)
	}
	return s
}

func sectionsRapportAutres(texte string) (map[string]string, []SectionRapport) {
	s := decouperRapport(texte)
	cles := make([]string, len(s))
	pris := map[string]bool{}
	for i, x := range s {
		for _, m := range motsSections {
			if m.re.MatchString(x.Titre) {
				if !pris[m.cle] {
					cles[i], pris[m.cle] = m.cle, true
				}
				break
			}
		}
	}
	for i := range s {
		if cles[i] == "" && i < len(clesSections) && !pris[clesSections[i]] && !motTrouve(s[i].Titre) {
			cles[i], pris[clesSections[i]] = clesSections[i], true
		}
	}
	m := map[string]string{}
	var autres []SectionRapport
	for i, x := range s {
		if cles[i] != "" {
			m[cles[i]] = x.Texte
		} else if x.Texte != "" {
			autres = append(autres, x)
		}
	}
	return m, autres
}

func motTrouve(titre string) bool {
	for _, m := range motsSections {
		if m.re.MatchString(titre) {
			return true
		}
	}
	return false
}

func sectionsRapport(texte string) map[string]string { m, _ := sectionsRapportAutres(texte); return m }

var reTestsRapport = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(\d+)\s*/\s*(\d+)\s+(?:\pL+\s+)?(?:tests?|essais?|pruebas?|testes?)\b`),       // 48/48 tests
	regexp.MustCompile(`(?i)\b(?:tests?|essais?|pruebas?|testes?)\b[^\n\d]{0,40}?(\d+)(?:\s*/\s*(\d+))?`), // Tests: 48 / 48
	regexp.MustCompile(`(?i)(\d+)\s+(?:\pL+\s+)?(?:tests?|essais?|pruebas?|testes?)\b`),                   // 120 passing tests
}

// testsRapport: the tests the report's figures give ("48 / 48", "120"), "" when they give none.
func testsRapport(chiffres string) string {
	for _, re := range reTestsRapport {
		if m := re.FindStringSubmatch(chiffres); m != nil {
			if len(m) > 2 && m[2] != "" {
				return m[1] + " / " + m[2]
			}
			return m[1]
		}
	}
	return ""
}

var rePuceRapport = regexp.MustCompile(`^\s*(?:[-*]|\d+[.)]) (.*)$`) // as app.js's notesHtml reads a list

// pucesNouvelles: the items of what was built absent from the previous delivery's (as the tab's list shows them).
func pucesNouvelles(avant, apres string) []string {
	vus := map[string]bool{}
	for _, l := range strings.Split(avant, "\n") {
		if m := rePuceRapport.FindStringSubmatch(l); m != nil {
			vus[normaliserPuce(m[1])] = true
		}
	}
	var n []string
	for _, l := range strings.Split(apres, "\n") {
		if m := rePuceRapport.FindStringSubmatch(l); m != nil && !vus[normaliserPuce(m[1])] {
			n = append(n, strings.TrimSpace(m[1]))
		}
	}
	return n
}

func normaliserPuce(s string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(s), ".;: "))
}

// archiverAncienne: a project delivered before 3.3.7 (its report says DONE, or REOPENED after its delivery) and no
// delivery kept yet: its report becomes Livraison 1, dated by the delivery's mark.
func archiverAncienne(p Projet, prive string) {
	if len(lireLivraisons(p.Dossier)) > 0 {
		return
	}
	b, err := os.ReadFile(filepath.Join(p.Atelier(), "FINAL_REPORT.md"))
	rouvert := err == nil && reRouvertApresLivraison.Match(b)
	if err != nil || !rouvert && !reStatusDonePilote.Match(b) {
		return
	}
	le := time.Time{}
	if m, err := os.ReadFile(filepath.Join(p.DemandesFaites(), ".last-delivery")); err == nil {
		le, _ = time.ParseInLocation("20060102-150405", strings.TrimSpace(string(m)), time.Local)
	}
	if st, err := os.Stat(filepath.Join(p.Atelier(), "FINAL_REPORT.md")); le.IsZero() && err == nil {
		le = st.ModTime()
	}
	var travail int64
	if !rouvert { // reopened: the work time counts what was done since
		travail, _ = strconv.ParseInt(strings.TrimSpace(lireTexteCourt(filepath.Join(prive, "temps_travail"))), 10, 64)
	}
	archiverLivraison(p.Dossier, travail, le, true)
}

// etatLivraisons: the tab's count, and the alerts of the last delivery (3.4.0: the tab's badge turns orange); a project
// delivered before 3.3.7 counts its report before the tab keeps it.
func etatLivraisons(p Projet) (n, alertes int) {
	es, _ := os.ReadDir(dossierLivraisons(p.Dossier))
	derniere := 0
	for _, e := range es {
		if k, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".json")); err == nil && strings.HasSuffix(e.Name(), ".json") {
			n, derniere = n+1, max(derniere, k)
		}
	}
	rapport := filepath.Join(dossierLivraisons(p.Dossier), strconv.Itoa(derniere)+".md")
	if n == 0 {
		b, err := os.ReadFile(filepath.Join(p.Atelier(), "FINAL_REPORT.md"))
		if err != nil || !reStatusDonePilote.Match(b) && !reRouvertApresLivraison.Match(b) {
			return 0, 0
		}
		n, rapport = 1, filepath.Join(p.Atelier(), "FINAL_REPORT.md")
	}
	return n, alertesAVoir(alertesRapport(lireTexteLivraison(rapport)))
}

// livraisonsAVoir: etatLivraisons, without what was marked as seen (vus.go); neuve: a delivery not seen yet.
func livraisonsAVoir(p Projet) (n, alertes int, neuve bool) {
	n, alertes = etatLivraisons(p)
	l := lireLivraisons(p.Dossier)
	if len(l) == 0 {
		return n, alertes, false
	}
	x := l[len(l)-1]
	if x.Le != "" && vusDe(p).Livraison == x.Le {
		return n, 0, false
	}
	return n, alertes, x.Annoncee
}

// AlerteRapport (3.4.0): a part of the report that must be seen, never folded away: a GitHub alert block
// ("> [!WARNING]"…) or a line that starts with an alert word ("ALERTE :", "**Important** :", "⚠ Attention :").
type AlerteRapport struct {
	Niveau  string `json:"niveau"`  // danger | attention | important | note
	Texte   string `json:"texte"`   // what it says
	Ligne   string `json:"ligne"`   // its first line as written: the tab marks it where it is
	Section string `json:"section"` // the title of the section it is in ("" before the first one)
}

// motsAlerte: an alert's word and its level; the strong ones count in any case, the others in capitals, in bold or
// after ⚠ ("Security: HTTPS only" among the decisions is no alert, "**SECURITY**: the key is in the repository" is)
var motsAlerte = map[string]struct {
	niveau string
	fort   bool
}{
	"alerte": {"danger", true}, "alert": {"danger", true}, "danger": {"danger", true}, "caution": {"danger", false}, "critical": {"danger", false},
	"critique": {"danger", false}, "security": {"danger", false}, "sécurité": {"danger", false}, "urgent": {"danger", false}, "peligro": {"danger", true},
	"gefahr": {"danger", true}, "pericolo": {"danger", true}, "perigo": {"danger", true},
	"warning": {"attention", true}, "attention": {"attention", true}, "avertissement": {"attention", true}, "achtung": {"attention", true},
	"warnung": {"attention", true}, "attenzione": {"attention", true}, "atenção": {"attention", true}, "advertencia": {"attention", true}, "aviso": {"attention", false},
	"avviso": {"attention", false}, "important": {"important", false}, "importante": {"important", false}, "wichtig": {"important", false},
	"note": {"note", false}, "tip": {"note", false}, "nota": {"note", false}, "remarque": {"note", false}, "astuce": {"note", false}, "hinweis": {"note", false},
}

var (
	reBlocAlerte = regexp.MustCompile(`^\s*>\s*\[!(\pL+)\]\s*(.*)$`)
	reMotAlerte  = regexp.MustCompile(`^\s*(?:>\s*)?(?:[-*]\s+)?(⚠\x{FE0F}?\s*)?(\*\*|__)?\s*(\pL+)\s*(?:\*\*|__)?\s*[:：!]\s*(?:\*\*|__)?\s*(.*)$`)
)

// alertesRapport: the report's alerts in their order, the lines of a code block left out.
func alertesRapport(texte string) []AlerteRapport {
	var l []AlerteRapport
	section, code := "", false
	lignes := strings.Split(strings.ReplaceAll(texte, "\r", ""), "\n")
	for i := 0; i < len(lignes); i++ {
		x := lignes[i]
		if strings.HasPrefix(strings.TrimSpace(x), "```") {
			code = !code
		}
		if code {
			continue
		}
		if t := strings.TrimLeft(x, "#"); t != x && strings.HasPrefix(t, " ") { // a heading: the level-2 ones name the sections
			if strings.HasPrefix(x, "## ") {
				section = strings.TrimSpace(t)
			}
			continue
		}
		if m := reBlocAlerte.FindStringSubmatch(x); m != nil {
			mot := motsAlerte[strings.ToLower(m[1])]
			a := AlerteRapport{Niveau: cmp.Or(mot.niveau, "note"), Texte: m[2], Ligne: strings.TrimSpace(x), Section: section}
			for ; i+1 < len(lignes) && strings.HasPrefix(strings.TrimSpace(lignes[i+1]), ">"); i++ {
				a.Texte += " " + strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lignes[i+1]), ">"))
			}
			a.Texte = couperTexte(strings.TrimSpace(a.Texte), 400)
			l = append(l, a)
			continue
		}
		m := reMotAlerte.FindStringSubmatch(x)
		if m == nil || strings.TrimSpace(m[4]) == "" {
			continue
		}
		mot, ok := motsAlerte[strings.ToLower(m[3])]
		if !ok || mot.niveau == "note" || !mot.fort && m[1] == "" && m[2] == "" && m[3] != strings.ToUpper(m[3]) {
			continue
		}
		l = append(l, AlerteRapport{Niveau: mot.niveau, Texte: couperTexte(strings.TrimSpace(strings.Trim(m[4], "*_ ")), 400), Ligne: strings.TrimSpace(x), Section: section})
	}
	return l
}

// alertesAVoir: the alerts the tab and the notification put forward (a note stays where it is).
func alertesAVoir(l []AlerteRapport) int {
	n := 0
	for _, a := range l {
		if a.Niveau != "note" {
			n++
		}
	}
	return n
}

// apiLivraisons: GET /api/projets/{nom}/livraisons?n=K, the deliveries kept and the detail of K (the last by default).
func (s *Serveur) apiLivraisons(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetNomme(r.PathValue("nom"))
	if !ok {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	archiverAncienne(p, s.priveProjet(p))
	l := lireLivraisons(p.Dossier)
	rapport := lireTexteLivraison(filepath.Join(p.Atelier(), "FINAL_REPORT.md"))
	livre := reStatusDonePilote.MatchString(rapport)
	resume := []map[string]any{}
	for i := len(l) - 1; i >= 0; i-- {
		x := l[i]
		alertes := alertesAVoir(alertesRapport(lireTexteLivraison(filepath.Join(dossierLivraisons(p.Dossier), strconv.Itoa(x.N)+".md"))))
		resume = append(resume, map[string]any{"n": x.N, "le": x.Le, "commit": x.Commit, "commits": x.Commits, "jalons": len(x.Jalons), "tests": x.Tests, "travail": x.Travail, "alertes": alertes})
	}
	rep := map[string]any{"projet": p.Nom, "livraisons": resume, "livre": livre}
	if len(l) == 0 {
		s.ecrireJSON(w, rep)
		return
	}
	k := len(l) - 1
	if n, err := strconv.Atoi(r.URL.Query().Get("n")); err == nil {
		for i, x := range l {
			if x.N == n {
				k = i
			}
		}
	}
	x := l[k]
	texte := lireTexteLivraison(filepath.Join(dossierLivraisons(p.Dossier), strconv.Itoa(x.N)+".md"))
	sections, autres := sectionsRapportAutres(texte)
	detail := map[string]any{"n": x.N, "le": x.Le, "commit": x.Commit, "commits": x.Commits, "jalons": len(x.Jalons), "tests": x.Tests, "travail": x.Travail,
		"raison": x.Raison, "depuis": x.Depuis, "sections": sections, "autres": autres, "rapport": sansStatut(texte), "derniere": k == len(l)-1, "alertes": alertesRapport(texte)}
	if k > 0 {
		avant := sectionsRapport(lireTexteLivraison(filepath.Join(dossierLivraisons(p.Dossier), strconv.Itoa(l[k-1].N)+".md")))
		detail["nouveaux"] = pucesNouvelles(avant["construit"], sections["construit"])
	}
	rep["detail"] = detail
	// a redelivery under way: the report no longer says DONE since the last one kept
	if dernier := l[len(l)-1]; !livre && strings.TrimSpace(rapport) != "" {
		var raison *Reouverture
		var ro Reouverture
		if lireJSONFichier(fichierReouverture(p.Dossier), &ro); ro.Le != "" {
			raison = &ro
		}
		livres := map[string]bool{}
		for _, j := range dernier.Jalons {
			livres[j] = true
		}
		faits, total, jalon := 0, 0, ""
		for _, j := range p.LirePlan() {
			t := couperTexte(strings.TrimSpace(j.Titre), 160)
			if j.Fait && livres[t] {
				continue
			}
			total++
			if j.Fait {
				faits++
			} else if jalon == "" {
				jalon = t
			}
		}
		rep["en_cours"] = map[string]any{"n": dernier.N + 1, "raison": raison, "faits": faits, "total": total, "jalon": jalon, "actif": p.PiloteActif()}
	}
	// online: the project's deployment with an address, and its last version served
	if s.acces != nil {
		env := s.deploiementProjet(p.Nom)
		if e := s.acces.Environnements(p.Nom)[env]; e.URL != "" {
			h := historiqueDeploiements(p.Nom, env)
			for i := len(h) - 1; i >= 0; i-- {
				if h[i].Etat == "ok" {
					c := h[i].Commit
					rep["en_ligne"] = map[string]any{"url": e.URL, "env": env, "commit": c, "a_la_livraison": c != "" && x.Commit != "" && (strings.HasPrefix(x.Commit, c) || strings.HasPrefix(c, x.Commit))}
					break
				}
			}
		}
	}
	s.ecrireJSON(w, rep)
}
