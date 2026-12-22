package main

// The smart quota (3.3.5, Settings › AI, and each project's own in Manage): instead of the list's order, the
// subscription whose week starts again the earliest is used first (what it has left would be lost at its reset), the
// list's order between equals; the quota cards forecast when a window is full; a lighter model when every key it plays
// with is nearly full; and a quick check of those keys' quota (a tiny session, as Refresh), only by the pilot of a
// project that uses it: when no running project uses it, no check at all.

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type QuotaIntelligent struct {
	Actif bool `json:"actif"`
	// a connection's own choice; none: a subscription plays, an API key (paid per use) does not
	Cles      map[string]bool `json:"cles"`
	Prevision bool            `json:"prevision"` // the forecast on the quota cards
	Leger     int             `json:"leger"`     // a lighter model under this percent left (0: never, the default)
	// LegerChoisi: Leger set in Settings (3.3.6: an untouched 15, 3.3.5's default, is off); LegerModele: "" for the
	// project's fallback else Sonnet, or "sonnet", "haiku"
	LegerChoisi bool   `json:"leger_choisi,omitempty"`
	LegerModele string `json:"leger_modele,omitempty"`
	SondeMin    int    `json:"sonde_min"` // the quick check, at most every N minutes for each key (0: never)
	// Continu: Always go on (3.6.3), see continuIntelligent
	Continu bool `json:"continu,omitempty"`
}

// modelesLegers: the lighter models Settings offers ("": the project's fallback, else Sonnet).
var modelesLegers = []string{"", "sonnet", "haiku"}

// seuilsLegers: the thresholds of the lighter model a project may choose in Manage (0: off for it).
var seuilsLegers = []int{0, 10, 15, 20, 25, 30}

func fichierQuotaIntelligent(kit string) string {
	return filepath.Join(kit, "logs", "quota-intelligent.json")
}

// lireQuotaIntelligent: Settings' smart quota (off until switched on; its options as the mockup chose them).
func lireQuotaIntelligent(kit string) QuotaIntelligent {
	q := QuotaIntelligent{Prevision: true, SondeMin: 30}
	lireJSONFichier(fichierQuotaIntelligent(kit), &q)
	if !q.LegerChoisi && q.Leger == 15 {
		q.Leger = 0
	}
	return q
}

// joue: the connection plays the smart quota in Settings: Claude's only, another AI has no week to use up.
func (q QuotaIntelligent) joue(c ConnexionClaude) bool {
	if c.Type == modeConnexionIA {
		return false
	}
	if v, ok := q.Cles[c.ID]; ok {
		return v
	}
	return c.Type == modeConnexionAbonnement
}

// clesIntelligentes: the connections of l that play the smart quota for the project of dossier ("": Settings'), its own
// switch and keys of Manage over Settings'; empty when it is off for it.
func clesIntelligentes(kit, dossier string, l []ConnexionClaude) map[string]bool {
	q := lireQuotaIntelligent(kit)
	actif, propres := intelligentActif(q, dossier)
	out := map[string]bool{}
	for _, c := range l {
		if actif && c.Type != modeConnexionIA && (propres == "" && q.joue(c) || propres != "" && slices.Contains(strings.Split(propres, ","), c.ID)) {
			out[c.ID] = true
		}
	}
	return out
}

// intelligentActif: the smart quota is on for the project of dossier ("": Settings'), its own switch of Manage over
// Settings'; propres, its own keys ("": Settings').
func intelligentActif(q QuotaIntelligent, dossier string) (actif bool, propres string) {
	actif = q.Actif
	if dossier != "" {
		cf := lireConfig()
		if nom := nomProjetDossier(cf, dossier); nom != "" {
			switch reglagePropre(cf, nom, "intelligent") {
			case "1":
				actif = true
			case "0":
				actif = false
			}
			propres = reglagePropre(cf, nom, "intelligent_cles")
		}
	}
	return actif, propres
}

// continuIntelligent: the smart quota's Always go on plays for the project of dossier ("": Settings'): switched on for
// it (its own of Manage over Settings'), the smart quota on for it. Its limits are then each key's percents of Settings alone (Overview's quota
// cards, never the project's own of Manage), and every one of them takes the next key: never a stop, nor a pause while
// another key has some left (reglesConnexion).
func continuIntelligent(kit, dossier string) bool {
	q := lireQuotaIntelligent(kit)
	continu := q.Continu
	if dossier != "" {
		cf := lireConfig()
		if nom := nomProjetDossier(cf, dossier); nom != "" && reglagePropre(cf, nom, "continu") != "" {
			continu = reglagePropre(cf, nom, "continu") == "1"
		}
	}
	if !continu {
		return false
	}
	actif, _ := intelligentActif(q, dossier)
	return actif
}

// fenetreQuota: the window nom of a quota report (nil: not in it).
func fenetreQuota(q *EtatQuota, nom string) *FenetreQuota {
	if q != nil {
		for i := range q.Fenetres {
			if q.Fenetres[i].Nom == nom {
				return &q.Fenetres[i]
			}
		}
	}
	return nil
}

// ordreIntelligent: l in the smart quota's order: the connections of cles first, the one whose week starts again the
// earliest first; then theirs whose week is not known (or full: nothing left to lose), then the others; each group in
// l's order. The AIs keep l's order (ia_roles.go): it only sorts the keys of each.
func ordreIntelligent(l []ConnexionClaude, cles map[string]bool, quotas map[string]*EtatQuota, maintenant int64) []ConnexionClaude {
	rang := func(c ConnexionClaude) int64 {
		if !cles[c.ID] {
			return math.MaxInt64
		}
		if f := fenetreQuota(quotas[c.ID], "seven_day"); f != nil && f.Reinit > maintenant && (f.Utilisation == nil || *f.Utilisation < 1) {
			return f.Reinit
		}
		return math.MaxInt64 - 1
	}
	place := map[string]int{}
	for i, c := range l {
		if _, vue := place[iaDe(c)]; !vue {
			place[iaDe(c)] = i
		}
	}
	out := slices.Clone(l)
	slices.SortStableFunc(out, func(a, b ConnexionClaude) int {
		return cmp.Or(cmp.Compare(place[iaDe(a)], place[iaDe(b)]), cmp.Compare(rang(a), rang(b)))
	})
	return out
}

// projetsQuotas: where the quota reports of choisirConnexion are read: a pilot (dossier), its own cycles (the other
// projects' folders may be named another way on its side: WSL) with the quick checks; the app, every project's.
func projetsQuotas(dossier string) []Projet {
	if dossier != "" {
		return []Projet{{Dossier: dossier}}
	}
	return lireConfig().Projets
}

// resteQuota: the share left in the fullest window still open of a report (-1: none known).
func resteQuota(q *EtatQuota, maintenant int64) float64 {
	reste := -1.0
	if q != nil {
		for _, f := range q.Fenetres {
			if f.Utilisation != nil && f.Reinit > maintenant && (reste < 0 || 1-*f.Utilisation < reste) {
				reste = max(0, 1-*f.Utilisation)
			}
		}
	}
	return reste
}

// modeleLeger: the model of a cycle when every key that plays the smart quota for this project has less than Leger %
// left (main: the project's main model, secours: its fallback): LegerModele, else the fallback, else Sonnet; "" when
// not: off, room left, a key not known yet, or nothing lighter than the main model (already that one, or a Haiku).
func modeleLeger(q QuotaIntelligent, cles map[string]bool, quotas map[string]*EtatQuota, maintenant int64, main, secours string) string {
	if q.Leger <= 0 || len(cles) == 0 {
		return ""
	}
	plus := 0.0
	for id := range cles {
		r := resteQuota(quotas[id], maintenant)
		if r < 0 {
			return ""
		}
		plus = max(plus, r)
	}
	if plus*100 >= float64(q.Leger) {
		return ""
	}
	m := strings.ToLower(main)
	if q.LegerModele == "haiku" {
		if strings.Contains(m, "haiku") {
			return ""
		}
		return "haiku"
	}
	if q.LegerModele == "" && secours != "" && secours != main {
		return secours
	}
	if strings.Contains(m, "sonnet") || strings.Contains(m, "haiku") {
		return ""
	}
	return "sonnet"
}

// ----------------------------------------------------------------------------- the pilot's side

// aSonder: the keys of l a quick check asks now: the subscriptions that play (cles: none when the project does not use
// the smart quota), whose latest report and last check (tentees) are both older than limite.
func aSonder(l []ConnexionClaude, cles map[string]bool, quotas map[string]*EtatQuota, tentees map[string]time.Time, limite time.Time) []ConnexionClaude {
	var out []ConnexionClaude
	for _, c := range l {
		if cles[c.ID] && c.Type == modeConnexionAbonnement && !tentees[c.ID].After(limite) && (quotas[c.ID] == nil || !time.Unix(quotas[c.ID].Lu, 0).After(limite)) {
			out = append(out, c)
		}
	}
	return out
}

// modeleLegerPilote: modeleLeger for this pilot's project, from its own cycles and the quick checks.
func (p *pilote) modeleLegerPilote() (string, int) {
	q := lireQuotaIntelligent(p.kit)
	cf := lireConfig()
	if nom := nomProjetDossier(cf, p.projet); nom != "" { // Manage: the project's own threshold, or off for it
		if v, err := strconv.Atoi(reglagePropre(cf, nom, "leger")); err == nil {
			q.Leger = v
		}
	}
	if q.Leger <= 0 {
		return "", 0
	}
	l := connexionsPermises(connexionsEffectives(p.kit, p.origineConn), connexionsDuProjet(p.projet))
	cles := clesIntelligentes(p.kit, p.projet, l)
	for _, c := range l {
		if c.Type != modeConnexionAbonnement {
			delete(cles, c.ID) // an API key has no quota to spare: it would hold the lighter model off for ever
		}
	}
	if id := p.connexionActuelle().ID; len(cles) == 0 || id != "" && !cles[id] { // the cycle runs on something else
		return "", 0
	}
	return modeleLeger(q, cles, quotasParConnexion(p.kit, projetsQuotas(p.projet)), time.Now().Unix(), p.model, p.fallbackModel), q.Leger
}

// sonderQuotas: the smart quota's quick check, before a cycle's connection is chosen: each subscription that plays it
// for this project whose latest report is older than the setting's minutes, asked by a tiny session (athanor quota
// sonde, as Refresh), all at once. Nothing when the project does not use it. Never blocks a cycle: a check that fails
// is tried again at the next interval.
// shortcut: two pilots starting a cycle in the same minute may both check a key; a shared lock if it is ever seen.
func (p *pilote) sonderQuotas() {
	q := lireQuotaIntelligent(p.kit)
	if q.SondeMin <= 0 {
		return
	}
	l := p.connexionsSuivies()
	cles := clesIntelligentes(p.kit, p.projet, l)
	if len(cles) == 0 {
		return
	}
	quotas, limite := quotasParConnexion(p.kit, projetsQuotas(p.projet)), time.Now().Add(-time.Duration(q.SondeMin)*time.Minute)
	faits, echecs := p.sonder(aSonder(l, cles, quotas, p.sondesQuota, limite))
	if len(faits) > 0 {
		p.log("Smart quota: quota checked on " + strings.Join(faits, ", ") + ".")
	}
	if len(echecs) > 0 {
		p.log("Smart quota: could not check " + strings.Join(echecs, ", ") + "; the pilot goes on with what it knows.")
	}
}

// sondeQuota: athanor quota probe on the connection id, what it printed and its code (a variable for the tests).
var sondeQuota = func(id string) (string, int) {
	exe, err := os.Executable()
	if err != nil {
		return err.Error(), 1
	}
	return sortieDe(2*time.Minute, exe, "quota", "probe", id)
}

// noterSonde: the quota of the connection id is known now: not asked again before the next interval.
func (p *pilote) noterSonde(id string) {
	if p.sondesQuota == nil {
		p.sondesQuota = map[string]time.Time{}
	}
	p.sondesQuota[id] = time.Now()
}

// sonder: the quota of these subscriptions asked now, all at once: the names of those that answered, and the others
// with why.
func (p *pilote) sonder(l []ConnexionClaude) (faits, echecs []string) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, c := range l {
		p.noterSonde(c.ID)
		wg.Add(1)
		go func() {
			defer wg.Done()
			sortie, code := sondeQuota(c.ID)
			mu.Lock()
			defer mu.Unlock()
			if code == 0 {
				faits = append(faits, cmp.Or(c.Nom, c.ID))
			} else {
				echecs = append(echecs, fmt.Sprintf("%s (%s)", cmp.Or(c.Nom, c.ID), couperCaracteres(strings.TrimSpace(sortie), 160)))
			}
		}()
	}
	wg.Wait()
	if len(l) > 0 {
		oublierQuotasConnexions()
	}
	return faits, echecs
}

// ----------------------------------------------------------------------------- a quota back before its date

// pasSondePleine: how often the quota of a subscription at its limit is asked again: Claude may give it back before
// the date it announced (a reset, a larger plan).
const pasSondePleine = 15 * time.Minute

// quotaRevenu: a fresh report q says there is room again where the connection was at its limit: fenetre, the window
// (five_hour, seven_day, seven_day_<model>, "modele" for every model's; "": not known, all of them), seuil its percent
// (0: Claude's refusal).
func quotaRevenu(q *EtatQuota, fenetre string, seuil int, maintenant int64) bool {
	if q == nil || q.Statut == "rejected" {
		return false
	}
	plein := float64(cmp.Or(seuil, 100)) / 100
	// the account's own window left out of the report: Claude answered, so it is open
	vue := seuil == 0 && (fenetre == "five_hour" || fenetre == "seven_day")
	for _, f := range q.Fenetres {
		if fenetre != "" && f.Nom != fenetre && !(fenetre == "modele" && strings.HasPrefix(f.Nom, "seven_day_")) {
			continue
		}
		if f.Reinit > maintenant && (f.Utilisation == nil || *f.Utilisation >= plein) {
			return false
		}
		vue = true
	}
	return vue
}

// connexionSondee: the id the quota of the connection in use is asked with ("" when it cannot be: an API key, Claude
// Code's own sign-in). No list: .env's own, which the pilot runs on without an id.
func (p *pilote) connexionSondee() string {
	id := p.connexionActuelle().ID
	for _, c := range connexionsEffectives(p.kit, p.origineConn) {
		if c.Type == modeConnexionAbonnement && (id == "" || c.ID == id) {
			return c.ID
		}
	}
	return ""
}

// sonderPleines: the project's subscriptions marked at their limit, with attend the one in use too (the pilot waits for
// it), asked again every pasSondePleine whatever the smart quota's settings; the probe lifts the mark (quotaSonde). A
// refused session costs nothing. Several pilots share the reports: one asks for all.
func (p *pilote) sonderPleines(attend bool) {
	marques, enService, maintenant := lireEtatsConnexions(p.kit), "", time.Now()
	if attend {
		enService = p.connexionSondee()
	}
	var l []ConnexionClaude
	for _, c := range p.connexionsSuivies() {
		if c.Type != modeConnexionAbonnement || marques[c.ID].Jusqua <= maintenant.Unix() && c.ID != enService || maintenant.Sub(p.sondesQuota[c.ID]) < pasSondePleine {
			continue
		}
		if st, err := os.Stat(fichierSondeQuota(p.kit, c.ID)); err == nil && maintenant.Sub(st.ModTime()) < pasSondePleine {
			continue
		}
		l = append(l, c)
	}
	p.sonder(l)
	apres := lireEtatsConnexions(p.kit)
	for _, c := range l {
		if marques[c.ID].Jusqua > maintenant.Unix() && apres[c.ID].Jusqua == 0 {
			p.log("Quota of " + cmp.Or(c.Nom, c.ID) + " checked again: it has room before its announced reset, the pilot may use it again.")
		}
	}
}

// attendreReinit: Claude refused, the window typeLimite full: waits secondes for its reset, less when a check says it
// has room again (or another connection is set: dormir).
func (p *pilote) attendreReinit(secondes int, typeLimite string) {
	id, debut := p.connexionSondee(), time.Now()
	p.noterSonde(id)
	fin := debut.Add(time.Duration(secondes*p.secondsPerMinute/60) * time.Second)
	for time.Now().Before(fin) {
		if p.dormir(60) {
			return
		}
		p.sonderPleines(true)
		f := fichierSondeQuota(p.kit, id)
		if st, err := os.Stat(f); id != "" && err == nil && st.ModTime().After(debut) && quotaRevenu(quotaDuJournal(f), typeLimite, 0, time.Now().Unix()) {
			p.log("Quota checked again: it has room before its announced reset, resuming.")
			return
		}
	}
}

// ----------------------------------------------------------------------------- Settings › AI

var quotaIntelligentMu sync.Mutex

// vueQuotaIntelligent: Settings' smart quota as the page shows it: every connection's choice, its default given.
func vueQuotaIntelligent(kit string) QuotaIntelligent {
	q := lireQuotaIntelligent(kit)
	cles := map[string]bool{}
	for _, c := range connexionsEffectives(kit, nil) {
		cles[c.ID] = q.joue(c)
	}
	q.Cles = cles
	return q
}

// previsionQuota: the quota cards forecast when a window is full: its option on, and the smart quota on in Settings or
// in a project.
func previsionQuota(kit string) bool {
	q := lireQuotaIntelligent(kit)
	if !q.Prevision || q.Actif {
		return q.Prevision
	}
	for _, r := range lireReglagesProjets() {
		if r["intelligent"] == "1" {
			return true
		}
	}
	return false
}

// apiQuotaIntelligent: POST /api/quota/intelligent {actif?, cle + joue?, prevision?, leger?, leger_modele?, sonde_min?, continu?}: Settings' smart
// quota, the pilots read it at their next cycle.
func (s *Serveur) apiQuotaIntelligent(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Actif     *bool   `json:"actif"`
		Cle       string  `json:"cle"`
		Joue      *bool   `json:"joue"`
		Prevision *bool   `json:"prevision"`
		Leger     *int    `json:"leger"`
		Modele    *string `json:"leger_modele"`
		SondeMin  *int    `json:"sonde_min"`
		Continu   *bool   `json:"continu"`
	}
	if lireCorps(r, &c) != nil || c.Joue != nil && !reIDConnexion.MatchString(c.Cle) || c.Leger != nil && (*c.Leger < 0 || *c.Leger > 50) ||
		c.Modele != nil && !slices.Contains(modelesLegers, *c.Modele) ||
		c.SondeMin != nil && (*c.SondeMin < 0 || *c.SondeMin > 1440) {
		s.erreur(w, http.StatusBadRequest, "Invalid setting")
		return
	}
	kit := s.kitCourant().Racine
	quotaIntelligentMu.Lock()
	defer quotaIntelligentMu.Unlock()
	q := lireQuotaIntelligent(kit)
	if c.Actif != nil {
		q.Actif = *c.Actif
	}
	if c.Joue != nil {
		if q.Cles == nil {
			q.Cles = map[string]bool{}
		}
		q.Cles[c.Cle] = *c.Joue
	}
	if c.Prevision != nil {
		q.Prevision = *c.Prevision
	}
	if c.Leger != nil {
		q.Leger, q.LegerChoisi = *c.Leger, true
	}
	if c.Modele != nil {
		q.LegerModele = *c.Modele
	}
	if c.SondeMin != nil {
		q.SondeMin = *c.SondeMin
	}
	if c.Continu != nil {
		q.Continu = *c.Continu
	}
	if err := ecrireJSONFichier(fichierQuotaIntelligent(kit), q, 0o644); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "hub", Action: "quota intelligent", Resultat: fmt.Sprintf("actif=%v continu=%v leger=%d %s sonde=%d", q.Actif, q.Continu, q.Leger, cmp.Or(q.LegerModele, "secours"), q.SondeMin)})
	s.ecrireJSON(w, map[string]any{"message_key": "Smart quota saved: the pilots take it at their next cycle.", "args": []string{}, "intelligent": vueQuotaIntelligent(kit)})
}
