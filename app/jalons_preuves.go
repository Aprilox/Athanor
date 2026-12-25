package main

// Each milestone's proofs (3.4.0), kept by the pilot when a cycle ticks one: the screens its check changed, before
// and after (.athanor/screenshots against screenshots_ref, the last successful cycle's, 8 at most), its figures and
// the first lines of Claude's report of the cycle. Nothing asks Claude: the screenshots are those check.sh already
// takes, so it costs no quota. Kept in .athanor/jalons/ (never shared, never in the project's repository).

import (
	"bufio"
	"encoding/base64"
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

const imagesParJalon, jalonsAvecImages = 8, 30

type ImageJalon struct {
	Nom       string  `json:"nom"`
	Avant     bool    `json:"avant"`     // the screen existed before the milestone (else a new screen)
	Telephone bool    `json:"telephone"` // taller than wide
	Ecart     float64 `json:"ecart"`     // % of difference, 100 for a new screen or a new size
}

type PreuveJalon struct {
	ID       string       `json:"id"`
	Titre    string       `json:"titre"`
	Le       string       `json:"le"`
	Cycle    int          `json:"cycle"`
	Cycles   int          `json:"cycles"` // the cycles it took, since the previous milestone kept
	Avant    string       `json:"avant"`  // the commit before its first cycle
	Commit   string       `json:"commit"`
	Fichiers int          `json:"fichiers"`
	Tests    string       `json:"tests,omitempty"`
	Minutes  float64      `json:"minutes"`
	Quota    float64      `json:"quota"` // % of the week's quota its cycles spent, -1 when the logs do not say
	Resume   []string     `json:"resume,omitempty"`
	Images   []ImageJalon `json:"images,omitempty"`
	Retirees int          `json:"retirees,omitempty"` // images removed, the milestone being older than the last jalonsAvecImages
}

var reNomPreuve = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

func dossierPreuves(dossier string) string { return filepath.Join(dossier, ".athanor", "jalons") }

// faitsPlan: the milestones ticked in the plan (archived ones included).
func faitsPlan(dossier string) map[string]bool {
	f := map[string]bool{}
	for _, j := range (Projet{Dossier: dossier}).lirePlanSansCache() {
		if j.Fait && j.ID != "" {
			f[j.ID] = true
		}
	}
	return f
}

// garderPreuvesJalons: called by the pilot after a successful cycle that ticked milestones, before the screenshots
// become the new reference. Several ticked in one cycle share the figures; the images go to the last one.
func garderPreuvesJalons(dossier string, faitsAvant map[string]bool, avant, apres string, cycle int, resultat string, le time.Time) {
	plan := (Projet{Dossier: dossier}).lirePlanSansCache()
	var ids []string
	titres := map[string]string{}
	for _, j := range plan {
		titres[j.ID] = j.Titre
		if j.Fait && j.ID != "" && !faitsAvant[j.ID] && reNomPreuve.MatchString(j.ID) {
			ids = append(ids, j.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	rep := dossierPreuves(dossier)
	deja := 0.0 // of this cycle, the time its earlier milestones took (jalons_chaine.go)
	prec := -1  // the cycle of the milestone kept just before: the cycles since then built this one
	for _, x := range lirePreuves(rep) {
		if x.Cycle < cycle && x.Cycle > prec {
			prec = x.Cycle
		}
		if x.Cycle == cycle {
			deja += x.Minutes
		}
	}
	if prec < 0 {
		prec = cycle - 1 // the first one kept: its last cycle only
	}
	base := PreuveJalon{Le: le.Format(time.RFC3339), Cycle: cycle, Commit: apres, Tests: testsRapport(resultat), Resume: resumeCycle(resultat), Quota: -1}
	for _, s := range (Projet{Dossier: dossier}).lireStats() {
		if n, err := strconv.Atoi(s.Cycle); err == nil && n > prec && n <= cycle {
			base.Minutes += s.Minutes
			base.Cycles++
		}
	}
	base.Minutes = max(0, base.Minutes-deja)
	base.Quota = quotaCycles(filepath.Join(dossier, ".athanor", "logs"), prec, cycle)
	base.Avant = avant
	if out, err := gitSortie(dossier, "diff", "--name-only", avant, apres); err == nil && out != "" {
		base.Fichiers = len(strings.Split(out, "\n"))
	}
	_ = os.MkdirAll(rep, 0o755)
	for i, id := range ids {
		x := base
		x.ID, x.Titre = id, titres[id]
		if i == len(ids)-1 {
			x.Images = garderImages(filepath.Join(dossier, ".athanor"), filepath.Join(rep, id))
		}
		if b, err := json.MarshalIndent(x, "", " "); err == nil {
			_ = os.WriteFile(filepath.Join(rep, id+".json"), b, 0o644)
		}
	}
	purgerImagesPreuves(rep)
}

// garderImages: the screens that changed since the reference (the most changed first, new screens counting as 100 %),
// 8 at most, copied to dest/avant and dest/apres. An almost uniform screen (black, empty) proves nothing.
func garderImages(etat, dest string) []ImageJalon {
	ref := filepath.Join(etat, "screenshots_ref")
	var l []ImageJalon
	for _, p := range pngsDe(filepath.Join(etat, "screenshots")) {
		s, err := signatureImage(p)
		if err != nil || ecartType(s.petit) < seuilUniforme {
			continue
		}
		x := ImageJalon{Nom: filepath.Base(p), Telephone: s.h > s.l, Ecart: 100}
		if sr, err := signatureImage(filepath.Join(ref, x.Nom)); err == nil {
			x.Avant = true
			if s.l == sr.l && s.h == sr.h {
				x.Ecart = ecartImages(s.petit, sr.petit)
			}
			if x.Ecart < seuilChangement {
				continue
			}
		}
		l = append(l, x)
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].Ecart > l[j].Ecart })
	l = l[:min(len(l), imagesParJalon)]
	_ = os.RemoveAll(dest)
	var gardees []ImageJalon
	for _, x := range l {
		if copierPNG(filepath.Join(etat, "screenshots", x.Nom), filepath.Join(dest, "apres", x.Nom)) != nil {
			continue
		}
		if x.Avant && copierPNG(filepath.Join(ref, x.Nom), filepath.Join(dest, "avant", x.Nom)) != nil {
			x.Avant = false
		}
		gardees = append(gardees, x)
	}
	return gardees
}

func copierPNG(de, vers string) error {
	b, err := os.ReadFile(de)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(vers), 0o755); err != nil {
		return err
	}
	return os.WriteFile(vers, b, 0o644)
}

// resumeCycle: what changed, in 3 lines: the first items of Claude's report of the cycle (or its first lines when it
// has no list), without its code blocks, headings and tables.
func resumeCycle(texte string) []string {
	var puces, lignes []string
	code := false
	for _, l := range strings.Split(texte, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "```") {
			code = !code
			continue
		}
		if code || l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "|") {
			continue
		}
		if m := rePuceRapport.FindStringSubmatch(l); m != nil {
			puces = append(puces, couperTexte(strings.TrimSpace(m[1]), 220))
		} else {
			lignes = append(lignes, couperTexte(l, 220))
		}
	}
	if len(puces) == 0 {
		puces = lignes
	}
	return puces[:min(len(puces), 3)]
}

var reNumeroCycle = regexp.MustCompile(`-(\d+)\.jsonl$`)

// quotaCycles: the % of the week's quota spent by the cycles (prec, cycle], from the rate_limit_event lines Claude Code
// writes in each cycle's log (the first and last of a log, in the same week); -1 when no log says.
// shortcut: a sum over the cycles' connections, approximate when they ran on several keys.
func quotaCycles(logs string, prec, cycle int) float64 {
	fs, _ := filepath.Glob(filepath.Join(logs, "cycle-*.jsonl"))
	total, vu := 0.0, false
	for _, f := range fs {
		m := reNumeroCycle.FindStringSubmatch(f)
		if m == nil {
			continue
		}
		if n, _ := strconv.Atoi(m[1]); n <= prec || n > cycle {
			continue
		}
		if d, ok := quotaJournal(f); ok {
			total += d
			vu = true
		}
	}
	if !vu {
		return -1
	}
	return total
}

func quotaJournal(f string) (float64, bool) {
	fh, err := os.Open(f)
	if err != nil {
		return 0, false
	}
	defer fh.Close()
	type fenetre struct {
		Utilization float64 `json:"utilization"`
		ResetsAt    float64 `json:"resetsAt"`
	}
	var premier, dernier *fenetre
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		if !strings.Contains(sc.Text(), `"rate_limit_event"`) {
			continue
		}
		var ev struct {
			Info struct {
				Fenetres map[string]*fenetre `json:"unifiedWindows"`
			} `json:"rate_limit_info"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Info.Fenetres["seven_day"] == nil {
			continue
		}
		w := ev.Info.Fenetres["seven_day"]
		if premier == nil || premier.ResetsAt != w.ResetsAt { // a new week: counted from its start
			premier = w
		}
		dernier = w
	}
	if premier == nil {
		return 0, false
	}
	return max(0, dernier.Utilization-premier.Utilization) * 100, true
}

func lirePreuves(rep string) map[string]PreuveJalon {
	l := map[string]PreuveJalon{}
	fs, _ := filepath.Glob(filepath.Join(rep, "*.json"))
	for _, f := range fs {
		var x PreuveJalon
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &x) == nil && x.ID != "" {
			l[x.ID] = x
		}
	}
	return l
}

// purgerImagesPreuves: the images of the last jalonsAvecImages milestones are kept, the older ones removed (their
// figures stay).
func purgerImagesPreuves(rep string) {
	var l []PreuveJalon
	for _, x := range lirePreuves(rep) {
		if len(x.Images) > 0 {
			l = append(l, x)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Le > l[j].Le })
	for _, x := range l[min(len(l), jalonsAvecImages):] {
		_ = os.RemoveAll(filepath.Join(rep, x.ID))
		x.Retirees, x.Images = len(x.Images), nil
		if b, err := json.MarshalIndent(x, "", " "); err == nil {
			_ = os.WriteFile(filepath.Join(rep, x.ID+".json"), b, 0o644)
		}
	}
}

// apiJalons: the plan's milestones with the proofs kept, and the one asked (?id=), else the last one kept.
func (s *Serveur) apiJalons(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetNomme(r.PathValue("nom"))
	if !ok {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	preuves := lirePreuves(dossierPreuves(p.Dossier))
	plan := p.LirePlan()
	liste := []map[string]any{}
	faits, choisi, dernier := 0, -1, ""
	for i, j := range plan {
		if j.Etape && !j.Fait {
			continue
		}
		x, garde := preuves[j.ID]
		enCours := !j.Fait && j.ID != "" && p.enCours(j.ID)
		if j.Fait {
			faits++
		}
		liste = append(liste, map[string]any{"id": j.ID, "titre": j.Titre, "fait": j.Fait, "en_cours": enCours, "le": x.Le, "images": len(x.Images)})
		if j.ID != "" && j.ID == r.URL.Query().Get("id") {
			choisi = i
		}
		if garde && x.Le > dernier {
			dernier = x.Le
			if r.URL.Query().Get("id") == "" {
				choisi = i
			}
		}
	}
	rep := map[string]any{"projet": p.Nom, "jalons": liste, "faits": faits, "total": len(liste)}
	if choisi < 0 {
		for i, j := range plan { // nothing kept yet: the milestone being built, else the first to do
			if !j.Fait && !j.Etape {
				choisi = i
				break
			}
		}
	}
	if choisi >= 0 {
		j := plan[choisi]
		d := map[string]any{"id": j.ID, "titre": j.Titre, "detail": j.Detail, "acceptation": j.Acceptation, "fait": j.Fait, "en_cours": !j.Fait && j.ID != "" && p.enCours(j.ID)}
		if x, ok := preuves[j.ID]; ok {
			d["preuve"] = x
			if out, err := gitSortie(p.Dossier, "log", "--no-merges", "-n", "50", "--format=%h %s", x.Avant+".."+x.Commit); err == nil && out != "" {
				d["commits"] = strings.Split(out, "\n")
			}
			if out, err := gitSortie(p.Dossier, "-c", "core.quotepath=false", "diff", "--name-only", x.Avant, x.Commit); err == nil && out != "" {
				l := strings.Split(out, "\n")
				d["liste_fichiers"] = l[:min(len(l), 200)]
			}
		}
		rep["detail"] = d
	}
	s.ecrireJSON(w, rep)
}

// apiImageJalon: one kept image (?id=M12&f=apres/screen.png) as a data: address, only one the milestone's proofs list.
func (s *Serveur) apiImageJalon(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetNomme(r.PathValue("nom"))
	if !ok {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	id, f := r.URL.Query().Get("id"), r.URL.Query().Get("f")
	quoi, nom, _ := strings.Cut(f, "/")
	x, garde := lirePreuves(dossierPreuves(p.Dossier))[id]
	permis := false
	for _, im := range x.Images {
		permis = permis || (im.Nom == nom && (quoi == "apres" || (quoi == "avant" && im.Avant)))
	}
	if !garde || !reNomPreuve.MatchString(id) || !permis {
		s.erreur(w, http.StatusNotFound, "Unknown")
		return
	}
	b, err := os.ReadFile(filepath.Join(dossierPreuves(p.Dossier), id, quoi, nom))
	if err != nil {
		s.erreur(w, http.StatusNotFound, "Unknown")
		return
	}
	s.ecrireJSON(w, map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)})
}
