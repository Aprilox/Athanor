package main

// Acting from the phone (3.3.6): the buttons of a notification (two at most; Android shows them, an iPhone none and a
// tap opens the page), the notification when every connection of a project is full with the API key it may then use
// until the subscriptions are back (confirmed in the app: it costs money), and what the phone's My projects page adds
// to the hub's elements. Every button goes through the device's pairing and is written in the audit log.

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// ActionPush: a button of a notification. URL: the page it opens; Fermer: it only closes the notification; neither:
// the device asks Athanor to do it (apiPushAction) with the notification's single-use token.
type ActionPush struct {
	Action string `json:"action"`
	Titre  string `json:"titre"`
	URL    string `json:"url,omitempty"`
	Fermer bool   `json:"fermer,omitempty"`
}

// cibleAction: what a notification's buttons act on: a task of For you (pv) or an approval (appr).
type cibleAction struct{ Genre, Projet, ID string }

type jetonAction struct {
	appareil string
	cible    cibleAction
	actions  []string
	fin      time.Time
}

// jetonsActions: the tokens of the buttons sent, in memory only: Athanor restarted, a button opens its page instead.
var jetonsActions = struct {
	sync.Mutex
	m map[string]jetonAction
}{m: map[string]jetonAction{}}

const dureeJetonAction = 24 * time.Hour // the push service keeps a notification a day (TTL 86400)

// retenirJetonAction: a new token for m's buttons on device appareil ("" when none of them asks Athanor).
func retenirJetonAction(appareil string, m MessagePush, maintenant time.Time) string {
	var actions []string
	for _, a := range m.Actions {
		if a.URL == "" && !a.Fermer {
			actions = append(actions, a.Action)
		}
	}
	if m.cible.Genre == "" || len(actions) == 0 {
		return ""
	}
	jetonsActions.Lock()
	defer jetonsActions.Unlock()
	for k, x := range jetonsActions.m {
		if maintenant.After(x.fin) {
			delete(jetonsActions.m, k)
		}
	}
	if len(jetonsActions.m) >= 1000 {
		return "" // shortcut: past 1000 buttons waiting, the newest ones open their page, when that ever matters
	}
	j := aleatoire(24)
	jetonsActions.m[j] = jetonAction{appareil, m.cible, actions, maintenant.Add(dureeJetonAction)}
	return j
}

// prendreJetonAction: the token's target, once (pressed, it is gone, whichever button), for its own device only.
func prendreJetonAction(jeton, appareil, action string, maintenant time.Time) (cibleAction, bool) {
	jetonsActions.Lock()
	defer jetonsActions.Unlock()
	x, ok := jetonsActions.m[jeton]
	if !ok || x.appareil != appareil {
		return cibleAction{}, false
	}
	delete(jetonsActions.m, jeton)
	return x.cible, maintenant.Before(x.fin) && slices.Contains(x.actions, action)
}

// accordSimple: an approval its notification may accept: a deployment outside production and stronger caution. An
// access (a vault entry to choose), a server's plan (to read), an action on prod or that destroys data: in the app.
func (s *Serveur) accordSimple(x Approbation) bool {
	return x.Etat == "attente" && x.Action == actionDeploiement && !x.Production && !s.prudenceRenforcee(x.Projet, x.Env) && x.Details["seule_cle"] != "oui"
}

// boutonsApprobation: Accept and Refuse for an ordinary approval; Refuse and See (its page) for the others.
func (s *Serveur) boutonsApprobation(x Approbation, m MessagePush) MessagePush {
	m.cible = cibleAction{"appr", x.Projet, x.ID}
	refuser := ActionPush{Action: "refuser", Titre: s.textePush("b_refuser")}
	if s.accordSimple(x) {
		m.Actions = []ActionPush{{Action: "accepter", Titre: s.textePush("b_accepter")}, refuser}
	} else {
		m.Actions = []ActionPush{refuser, {Action: "voir", Titre: s.textePush("b_voir"), URL: m.URL}}
	}
	return m
}

// tacheSimple: a task Done fits: it asks for no secret and nothing to give back.
func tacheSimple(t TacheUtilisateur) bool {
	return len(t.Secrets) == 0 && strings.TrimSpace(t.Attendu) == ""
}

// boutonsTache: Done and Skip for a task with nothing to give; else Answer (its page) and Skip.
func (s *Serveur) boutonsTache(p Projet, t TacheUtilisateur, m MessagePush) MessagePush {
	m.cible = cibleAction{"pv", p.Nom, t.ID}
	passer := ActionPush{Action: "passer", Titre: s.textePush("b_passer")}
	if tacheSimple(t) {
		m.Actions = []ActionPush{{Action: "fait", Titre: s.textePush("b_fait")}, passer}
	} else {
		m.Actions = []ActionPush{{Action: "repondre", Titre: s.textePush("b_repondre"), URL: m.URL}, passer}
	}
	return m
}

// urlProjet: a page of one project, chosen when the app opens (app.js reads ?projet=).
func urlProjet(nom, page string) string { return "/?projet=" + url.QueryEscape(nom) + "#" + page }

var (
	errTachePlusAttente = errors.New("This task is no longer waiting for you: refresh.")
	errTacheARemplir    = errors.New("This task asks for something to give: answer it on its card.")
	errAccordDansAppli  = errors.New("This approval is decided in the app, after its details.")
)

// repondreTacheSimple: Done (a task with nothing to give) or Skip, as the For you page answers it.
func repondreTacheSimple(p Projet, id, action string) error {
	if !reIDTache.MatchString(id) || action != "fait" && action != "passer" {
		return errors.New("Invalid request")
	}
	verrouReponses.Lock()
	defer verrouReponses.Unlock()
	taches := lireTaches(p)
	i := slices.IndexFunc(taches, func(t TacheUtilisateur) bool { return t.ID == id })
	rep := lireReponsesSansVerrou(p)
	if i < 0 || etatTache(taches[i], rep[id]) != "pour_vous" {
		return errTachePlusAttente
	}
	if action == "fait" && !tacheSimple(taches[i]) {
		return errTacheARemplir
	}
	rep[id] = append(rep[id], ReponseTache{Tour: len(rep[id]) + 1, Action: action, Fichiers: []string{}, Secrets: []string{}, Le: time.Now().Format("2006-01-02T15:04:05")})
	b, _ := json.MarshalIndent(rep, "", "  ")
	return ecrireAtelier(p, "for-you", "replies.json", b)
}

// apiPushAction: POST /api/push/action {jeton, action}: a notification's button pressed on the paired device it was
// sent to. Not behind garde: a service worker cannot know the page's secret header; the token, sent encrypted to that
// device alone and good once, stands for it, with the device's own key (its cookie), its unlock and the origin.
func (s *Serveur) apiPushAction(w http.ResponseWriter, r *http.Request) {
	id := appareilDe(r)
	if id == "" || !memeOrigine(r) {
		s.erreur(w, http.StatusForbidden, "Only from a paired device")
		return
	}
	if s.verrouillePour(r) {
		s.erreur(w, http.StatusUnauthorized, "Locked")
		return
	}
	var c struct{ Jeton, Action string }
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	cible, ok := prendreJetonAction(c.Jeton, id, c.Action, time.Now())
	if !ok {
		s.erreur(w, http.StatusGone, "This button is no longer valid: the notification opens its page instead.")
		return
	}
	err := s.agirDepuisNotification(id, cible, c.Action)
	res := "ok"
	if err != nil {
		res = err.Error()
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: "appareil:" + id, Vers: "hub", Projet: cible.Projet,
		Action: "notification du téléphone: " + c.Action, Resultat: cible.Genre + " " + cible.ID + ", " + res})
	if err != nil {
		s.erreur(w, http.StatusConflict, err.Error())
		return
	}
	s.ecrireJSON(w, map[string]any{"texte": s.textePush("ok_" + c.Action)})
}

func (s *Serveur) agirDepuisNotification(appareil string, c cibleAction, action string) error {
	switch c.Genre {
	case "pv":
		p, ok := s.projetNomme(c.Projet)
		if !ok {
			return errors.New("Unknown project")
		}
		return repondreTacheSimple(p, c.ID, action)
	case "appr":
		x, ok := s.approbations.Lire(c.ID)
		if !ok {
			return errApprobationInconnue
		}
		if action == "accepter" && !s.accordSimple(x) { // read again: a prod rule or stronger caution since the notification
			return errAccordDansAppli
		}
		_, _, err := s.deciderApprobation("appareil:"+appareil, c.ID, action, "", "", "")
		return err
	}
	return errors.New("Invalid request")
}

// raisonToutesPleines: the pilot's reason while every connection of its project is full (outil_pilote.go).
const raisonToutesPleines = "Every connection of this project is at its limit."

// clesApiHorsListe: the API keys a project does not use now (off in Settings, or not ticked in its Manage).
func (s *Serveur) clesApiHorsListe(dossier string) []ConnexionClaude {
	kit := s.kitCourant().Racine
	tous := connexionsEffectivesLignes(LireEnv(filepath.Join(kit, ".env")), kit, nil)
	l := connexionsPermises(tous, connexionsDuProjet(dossier))
	var out []ConnexionClaude
	for _, c := range tous {
		if c.Type == modeConnexionAPI && !slices.ContainsFunc(l, func(x ConnexionClaude) bool { return x.ID == c.ID }) {
			out = append(out, c)
		}
	}
	return out
}

// notifierQuotaPlein: a running project whose every connection is full, said once per wait; with Use the API key
// (its page asks first) when one is left out of the project's list, and Wait.
func (s *Serveur) notifierQuotaPlein(pv ProjetVue, vus map[string]string, premier bool) {
	if !pv.Actif || pv.Phase != "quota" || pv.Raison == nil || pv.Raison.Cle != raisonToutesPleines {
		delete(vus, pv.Nom)
		return
	}
	if v, ok := vus[pv.Nom]; ok && v == pv.Reprise {
		return
	}
	vus[pv.Nom] = pv.Reprise
	if premier { // the first look only learns what is already there
		return
	}
	texte := s.textePush("plein_sans")
	if _, heure, ok := strings.Cut(pv.Reprise, " "); ok {
		texte = strings.Replace(s.textePush("plein_t"), "%s", heure, 1)
	}
	m := MessagePush{Titre: s.textePush("plein") + " · " + pv.Nom, Texte: texte, URL: urlProjet(pv.Nom, "suivi"), Tag: "plein-" + pv.Nom}
	if len(s.clesApiHorsListe(pv.Dossier)) > 0 {
		m.Actions = []ActionPush{{Action: "cle_api", Titre: s.textePush("b_cle_api"), URL: urlProjet(pv.Nom, "cle-api")}, {Action: "attendre", Titre: s.textePush("b_attendre"), Fermer: true}}
	}
	s.notifierAppareils(m)
}

// notifierVersion: a project's version came out on GitHub (outil_github_version.go), said once; one that waits for the
// owner rings like the other requests (attenteVersion).
func (s *Serveur) notifierVersion(pv ProjetVue, vus map[string]string, premier bool) {
	cle := ""
	if pv.version != nil && pv.version.Etat == "publiee" {
		cle = pv.version.Sha + pv.version.Version
	}
	if cle == "" || vus[pv.Nom] == cle {
		return
	}
	vus[pv.Nom] = cle
	if premier {
		return
	}
	s.notifierAppareils(MessagePush{Titre: s.textePush("version") + " " + pv.version.Version + " · " + pv.Nom, Texte: s.textePush("version_t"), URL: urlProjet(pv.Nom, "livraison"), Tag: "version-" + pv.Nom})
}

// CleApiTemporaire: an API key a project may use until a time (Unix), given from its page once confirmed.
type CleApiTemporaire struct {
	ID     string `json:"id"`
	Jusqua int64  `json:"jusqua"`
}

var clesApiTemporairesMu sync.Mutex

func fichierClesApiTemporaires(kit string) string {
	return filepath.Join(kit, "logs", "cles-api-temporaires.json")
}

// cleApiTemporaire: the API key the project in dossier may use now ("" for none, or past its time).
func cleApiTemporaire(kit, dossier string, maintenant int64) string {
	m := map[string]CleApiTemporaire{}
	lireJSONFichier(fichierClesApiTemporaires(kit), &m)
	if g := m[dossier]; g.Jusqua > maintenant {
		return g.ID
	}
	return ""
}

// finAbonnements: when the first subscription of the project's list is back (its mark's end, as choisirConnexion reads
// it); 0 while one of them still has quota, or the list has none. Its API keys do not count: they have no window.
func finAbonnements(kit, dossier string, maintenant int64) int64 {
	tous := connexionsEffectivesLignes(LireEnv(filepath.Join(kit, ".env")), kit, nil)
	marques, fin := lireEtatsConnexions(kit), int64(0)
	for _, c := range connexionsPermises(tous, connexionsDuProjet(dossier)) {
		if c.Type == modeConnexionAPI {
			continue
		}
		e := marques[c.ID]
		if e.Jusqua <= maintenant || !marqueApplique(e, reglesConnexion(filepath.Join(kit, "logs", "quota-arret.json"), dossier, c.ID, c.Seuil)) {
			return 0
		}
		if fin == 0 || e.Jusqua < fin {
			fin = e.Jusqua
		}
	}
	return fin
}

// apiCleApi: GET /api/projets/{nom}/cle-api, the API keys the project could use until its subscriptions are back;
// POST {cle, confirme: true} gives one until then (60 s after, as the pilot resumes), {retirer: true} takes it back.
func (s *Serveur) apiCleApi(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetNomme(r.PathValue("nom"))
	if !ok || p.Archive {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	kit, maintenant := s.kitCourant().Racine, time.Now().Unix()
	fin := finAbonnements(kit, p.Dossier, maintenant)
	if fin > 0 {
		fin += 60
	}
	if r.Method == http.MethodGet {
		cles := []map[string]any{}
		for _, c := range s.clesApiHorsListe(p.Dossier) {
			cles = append(cles, map[string]any{"id": c.ID, "nom": cmp.Or(c.Nom, c.ID), "budget": c.Budget})
		}
		var active any
		m := map[string]CleApiTemporaire{}
		lireJSONFichier(fichierClesApiTemporaires(kit), &m)
		if g := m[p.Dossier]; g.Jusqua > maintenant {
			active = g
		}
		s.ecrireJSON(w, map[string]any{"projet": p.Nom, "cles": cles, "jusqua": fin, "active": active})
		return
	}
	var c struct {
		Cle      string `json:"cle"`
		Confirme bool   `json:"confirme"`
		Retirer  bool   `json:"retirer"`
	}
	if lireCorps(r, &c) != nil || !c.Retirer && (!c.Confirme || !slices.ContainsFunc(s.clesApiHorsListe(p.Dossier), func(x ConnexionClaude) bool { return x.ID == c.Cle })) {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	if !c.Retirer && fin == 0 {
		s.erreur(w, http.StatusConflict, "Not every subscription of this project is full: nothing to replace.")
		return
	}
	clesApiTemporairesMu.Lock()
	defer clesApiTemporairesMu.Unlock()
	m := map[string]CleApiTemporaire{}
	lireJSONFichier(fichierClesApiTemporaires(kit), &m)
	for k, g := range m {
		if g.Jusqua <= maintenant {
			delete(m, k)
		}
	}
	res := "retirée"
	if c.Retirer {
		delete(m, p.Dossier)
	} else {
		m[p.Dossier] = CleApiTemporaire{c.Cle, fin}
		res = c.Cle + " jusqu'à " + time.Unix(fin, 0).Format("2006-01-02 15:04")
	}
	if err := ecrireJSONFichier(fichierClesApiTemporaires(kit), m, 0o644); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "hub", Projet: p.Nom, Action: "clé API jusqu'au retour des abonnements", Resultat: res})
	if c.Retirer {
		s.msg(w, "The API key is no longer used by this project.")
		return
	}
	s.msg(w, "The pilot goes on with the API key within a minute, until {0}.", time.Unix(fin, 0).Format("15:04"))
}

// apiTelephone: GET /api/telephone, what the phone's My projects page adds to the hub's elements, by project: the
// first task of For you waiting (whether Done fits it) and how many wait, and the approvals waiting.
func (s *Serveur) apiTelephone(w http.ResponseWriter, r *http.Request) {
	type tacheTel struct {
		ID     string `json:"id"`
		Titre  string `json:"titre"`
		Simple bool   `json:"simple"`
	}
	type accordTel struct {
		ID     string `json:"id"`
		Titre  string `json:"titre"`
		Texte  string `json:"texte"`
		Simple bool   `json:"simple"`
	}
	type projetTel struct {
		Tache   *tacheTel   `json:"tache,omitempty"`
		Taches  int         `json:"taches"`
		Accords []accordTel `json:"accords"`
	}
	out := map[string]*projetTel{}
	de := func(nom string) *projetTel {
		if out[nom] == nil {
			out[nom] = &projetTel{Accords: []accordTel{}}
		}
		return out[nom]
	}
	s.mu.Lock()
	projets := append([]Projet{}, s.config.Projets...)
	s.mu.Unlock()
	for _, p := range projets {
		if p.Archive || !p.Existe() {
			continue
		}
		for _, t := range p.TachesVues() {
			if t.Etat != "pour_vous" || t.Vu {
				continue
			}
			x := de(p.Nom)
			if x.Taches++; x.Tache == nil {
				x.Tache = &tacheTel{t.ID, t.Titre, tacheSimple(t.TacheUtilisateur)}
			}
		}
	}
	l, _ := s.approbations.Liste()
	for _, x := range l {
		if x.Etat == "attente" {
			m := s.messageApprobation(x)
			de(x.Projet).Accords = append(de(x.Projet).Accords, accordTel{x.ID, m.Titre, m.Texte, s.accordSimple(x)})
		}
	}
	s.ecrireJSON(w, map[string]any{"projets": out})
}
