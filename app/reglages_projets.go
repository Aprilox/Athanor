package main

// Per-project settings (owner's note of 2026-11-17 01h48, M280). One rule for all of them: reglageProjet is the
// project's own value when it has a valid one, else the global one (the kit's .env, the Overview's automatic stops,
// Settings › Permissions). hub/reglages_projets.json keeps {project: {key: value}}; no file, no key or "defaut" is
// the global value, so a project that never chose anything behaves as before.
// The working mode (parallel, eco, fast) is already the project's own (.athanor/.env, /api/mode) and has no global
// value: it stays there.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// clesReglagesProjet: the settings a project may replace, in the page's order. A quota_<window> value is
// "<percent>:<action>" (a rule of quota.go), "0" for no automatic stop; connexions: the ids of Settings › AI ›
// Connections it may use, in their order there ("": all of them, connexions.go); ouvriers: the AI of its parallel
// workers, "claude" or a fiche ("": the lead's, ia_roles.go); intelligent: the smart quota on ("1")
// or off ("0", "") for it, intelligent_cles: the ids that play it for it ("": its subscriptions, quota_intelligent.go; a
// choice of before 5.3.0), releve: the AI that takes over from the lead's when its keys are full, "wait" for none ("":
// the next key of the list, whatever its AI, cles_projet.go), modele:ROLE@SERVICE: cleModeleIA, leger: its lighter model's threshold (a percent left, "0": off for it).
// The project's own models are set in its Working mode (modeles_projet.go, 2.53.0), its one place.
var clesReglagesProjet = []string{"quota_five_hour", "quota_seven_day", "quota_modele", "connexions", "ouvriers", "releve", "intelligent", "intelligent_cles", "leger", "permission"}

var reglagesProjetsMu sync.Mutex

func fichierReglagesProjets() string {
	return filepath.Join(dossierModule("hub"), "reglages_projets.json")
}

func lireReglagesProjets() map[string]map[string]string {
	m := map[string]map[string]string{}
	lireJSONFichier(fichierReglagesProjets(), &m)
	return m
}

func ecrireReglagesProjets(m map[string]map[string]string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return ecrireAtomique(fichierReglagesProjets(), b, 0o600)
}

// reglageValide: v is a value setting cle accepts (a known mode, a quota rule).
func reglageValide(k Kit, cle, v string) bool {
	_, _, quota := cleQuotaProjet(cle)
	switch {
	case quota:
		seuil, action, _ := strings.Cut(v, ":")
		n, err := strconv.Atoi(seuil)
		return v == "0" || err == nil && n >= 1 && n <= 100 && actionsRegles[action] && v == fmt.Sprintf("%d:%s", n, action)
	case cle == "permission":
		return slices.Contains(modesAutorisation, v)
	case cle == "ouvriers" || cle == "releve":
		return reIDFiche.MatchString(v)
	case cle == "intelligent":
		return v == "1" || v == "0"
	case cle == "leger":
		n, err := strconv.Atoi(v)
		return err == nil && slices.Contains(seuilsLegers, n) && v == strconv.Itoa(n)
	case cle == "connexions" || cle == "intelligent_cles":
		return !slices.ContainsFunc(strings.Split(v, ","), func(id string) bool { return !reIDConnexion.MatchString(id) })
	}
	if _, _, ok := cleModeleIA(cle); ok {
		return slices.Contains(niveauxIA, v)
	}
	if k, ok := cleEnvProjet(cle); ok {
		return v != "" && len(v) <= 200 && !strings.ContainsAny(v, "\r\n") && valeurEnvValide(k, v)
	}
	return false
}

var reEntierReglage = regexp.MustCompile(`^[0-9]{1,6}$`)

// valeurEnvValide: v is a value the pilot reads for the setting k of the tool's .env. A project's own value comes
// before Settings': one the pilot cannot read would fall back to the built-in default, not to Settings' ("3 days"
// for MAX_HOURS: unlimited). The settings with no fixed form (TZ, LANGUAGE, EFFORT…) take any text.
func valeurEnvValide(k, v string) bool {
	switch {
	case k == "KEEP_AWAKE":
		return v == "0" || v == "1" || v == "screen"
	case k == "RTK" || k == "PONYTAIL" || k == "CLOSE_AFTER_MILESTONE" || k == "COMMIT_MILESTONE":
		return v == "0" || v == "1"
	case k == "RELAY_CONTEXT_K":
		return v == "auto" || reEntierReglage.MatchString(v)
	case k == "MAX_HOURS" || strings.HasSuffix(k, "_MIN"):
		return reEntierReglage.MatchString(v)
	}
	return true
}

// clesEnvAilleurs: settings a project has its own place for (its Working mode's time limits, which win over a value
// here; Integrations › GitHub's clean commits, which Settings › AI hides too): no longer offered in "Settings › AI
// for this project", and shown there only for a project that had set one, so that it can be emptied.
var clesEnvAilleurs = map[string]bool{"MAX_HOURS": true, "FRAMING_MAX_MIN": true, "COMMIT_MILESTONE": true}

// cleEnvProjet: "env:KEY", a setting of Settings › AI (the tool's .env) a project replaces for itself. Never the
// connection (its own list), the models (the project's Working mode), a secret nor a setting Settings hides (clesEnvCachees).
func cleEnvProjet(cle string) (string, bool) {
	k, ok := strings.CutPrefix(cle, "env:")
	return k, ok && reCle.MatchString(k) && !slices.Contains(clesConnexionClaude, k) && !estCleModeleProjet(k) && !EstSecret(k) && !clesEnvCachees[k]
}

// cleQuotaProjet: a project's own limit, "quota_WINDOW" for every connection (the only one before 3.2.3, and the one of
// a single connection outside a list) or "quota_WINDOW@ID" for one connection of Settings › AI › AI connections.
func cleQuotaProjet(cle string) (fenetre, id string, ok bool) {
	reste, quota := strings.CutPrefix(cle, "quota_")
	fenetre, id, avecID := strings.Cut(reste, "@")
	return fenetre, id, quota && fenetresRegles[fenetre] && (!avecID || reIDConnexion.MatchString(id))
}

func estQuotaProjet(cle string) bool { _, _, ok := cleQuotaProjet(cle); return ok }

// appliquerRegle: a limit given as "N:action" (or "0", no limit) put in place of the window's in r.
func appliquerRegle(r map[string]regleSeuil, fenetre, v string) {
	seuil, action, _ := strings.Cut(v, ":")
	if n, _ := strconv.Atoi(seuil); n > 0 {
		r[fenetre] = regleSeuil{float64(n), action}
	} else if seuil == "0" {
		delete(r, fenetre)
	}
}

// reglesConnexion: the quota limits that apply on the connection id, window by window, for the project of dossier (""
// for Settings alone): the project's own for that connection, else the project's own for every connection, else
// Settings' for that connection, else that connection's own limit (seuilPropre: switch at N %, any window, before
// 3.2.3), else Settings' for every connection (fichierRegles, quota-arret.json). "No limit" at a level leaves none.
func reglesConnexion(fichierRegles, dossier, id string, seuilPropre int) map[string]regleSeuil {
	r := reglesSeuils(fichierRegles)
	if seuilPropre > 0 {
		for f := range fenetresRegles {
			r[f] = regleSeuil{float64(seuilPropre), "bascule"}
		}
	}
	if id != "" {
		for f, x := range lireReglesConnexions(fichierRegles)[id] {
			appliquerRegle(r, f, fmt.Sprintf("%d:%s", x.Seuil, x.Action))
		}
	}
	if dossier == "" {
		return r
	}
	cf := lireConfig()
	nom := nomProjetDossier(cf, dossier)
	if nom == "" {
		return r
	}
	for f := range fenetresRegles {
		appliquerRegle(r, f, reglagePropre(cf, nom, "quota_"+f))
		if id != "" {
			appliquerRegle(r, f, reglagePropre(cf, nom, "quota_"+f+"@"+id))
		}
	}
	return r
}

// basculeConnexions: the pilots skip a connection at its limit: this project ("": Settings') uses several (Claude's
// refusal, a quota full, takes the next one: "no limit" is the whole quota, then the next), or a limit that switches
// applies to the one it uses.
func basculeConnexions(fichierRegles, kit, dossier string) bool {
	if len(connexionsSession) > 1 {
		return true
	}
	l := connexionsPermises(connexionsEffectives(kit, nil), connexionsDuProjet(dossier))
	if len(l) > 1 {
		return true
	}
	for _, c := range l {
		if c.Type == modeConnexionAbonnement && basculeDesRegles(reglesConnexion(fichierRegles, dossier, c.ID, c.Seuil)) {
			return true
		}
	}
	return basculeDesRegles(reglesConnexion(fichierRegles, dossier, "", 0))
}

// envProjetNom: the settings of Settings › AI the project replaces ({KEY: value}).
func envProjetNom(cf Config, nom string) map[string]string {
	out := map[string]string{}
	for cle := range lireReglagesProjets()[nom] {
		if k, ok := cleEnvProjet(cle); ok {
			if v := reglagePropre(cf, nom, cle); v != "" {
				out[k] = v
			}
		}
	}
	return out
}

// envProjetPilote: envProjetNom of the project of this folder (a pilot's, when it starts: they win over .env).
func envProjetPilote(dossier string) map[string]string {
	cf := lireConfig()
	return envProjetNom(cf, nomProjetDossier(cf, dossier))
}

// texteEnvProjet: those settings as .env lines added after the tool's own (empreinteReglages: a change of them is a
// change of the settings the pilot runs with, so it restarts at the end of its cycle as for Settings).
func texteEnvProjet(m map[string]string) string {
	var l []string
	for k, v := range m {
		l = append(l, "\n"+k+"="+v)
	}
	sort.Strings(l)
	return strings.Join(l, "")
}

// vueEnvProjet: Manage › Settings › Pilots for this project: each setting of the tool's .env a project may replace,
// in the order of the file, with the value of Settings and the project's own.
func vueEnvProjet(k Kit, projet string) []ReglageVue {
	cf, l, vus := lireConfig(), []ReglageVue{}, map[string]bool{}
	for _, f := range []string{k.Env(), k.EnvExemple()} { // .env first: its values; the example adds what it lacks
		for _, x := range LireEnv(f) {
			if _, ok := cleEnvProjet("env:" + x.Cle); ok && !vus[x.Cle] {
				vus[x.Cle] = true
				propre := reglagePropre(cf, projet, "env:"+x.Cle)
				if clesEnvAilleurs[x.Cle] && propre == "" {
					continue
				}
				l = append(l, ReglageVue{Cle: x.Cle, Valeur: cmp.Or(propre, x.Valeur), Propre: propre, Defaut: x.Valeur})
			}
		}
	}
	return l
}

// reglageGlobal: the value every project follows by default ("" for an unknown setting).
func reglageGlobal(cf Config, cle string) string {
	k := Kit{Racine: cf.Kit}
	fenetre, quota := strings.CutPrefix(cle, "quota_")
	switch {
	case quota && fenetresRegles[fenetre]:
		if r, ok := lireReglesQuota(k)[fenetre]; ok {
			return fmt.Sprintf("%d:%s", r.Seuil, r.Action)
		}
		return "0"
	case cle == "intelligent":
		if lireQuotaIntelligent(cf.Kit).Actif {
			return "1"
		}
		return "0"
	case cle == "leger":
		return strconv.Itoa(lireQuotaIntelligent(cf.Kit).Leger)
	case cle == "permission":
		if m := cf.PermissionsUsage["missions"]; slices.Contains(modesAutorisation, m) {
			return m
		}
		return "manuel"
	}
	return ""
}

// reglagePropre: the project's own value of cle, "" when it follows the default (never chosen, or a value no
// longer valid).
func reglagePropre(cf Config, projet, cle string) string {
	v := lireReglagesProjets()[projet][cle]
	if v == "" || !reglageValide(Kit{Racine: cf.Kit}, cle, v) {
		return ""
	}
	return v
}

// reglageProjet: the one resolution rule, the project's own value, else the global one.
func reglageProjet(projet, cle string) string {
	cf := lireConfig()
	return cmp.Or(reglagePropre(cf, projet, cle), reglageGlobal(cf, cle))
}

// nomProjetDossier: the name of the project that works in this folder ("" when the application knows none).
func nomProjetDossier(cf Config, dossier string) string {
	for _, p := range cf.Projets {
		if memeFichier(p.Dossier, dossier) {
			return p.Nom
		}
	}
	return ""
}

// variablesReglagesProjet: the variables of the kit's .env the project of this folder replaced by a model of its
// own ({"MODEL": "opus"}, its Working mode's Models); empty when it follows the defaults or is no project of the
// application. The chat reads it when a session starts; the pilot reads the same file each cycle itself.
func variablesReglagesProjet(dossier string) map[string]string {
	cf := lireConfig()
	for _, p := range cf.Projets {
		if memeFichier(p.Dossier, dossier) {
			return modelesProjet(p.envProjet()) // its Working mode's Models (modeles_projet.go), the pilot's one source
		}
	}
	return map[string]string{}
}

// reglesQuotaProjet: the automatic stops of the kit (fichierRegles, quota-arret.json) with the project's own rule
// for every connection in their place, window by window ("0": no stop for this project).
func reglesQuotaProjet(dossier, fichierRegles string) map[string]regleSeuil {
	return reglesConnexion(fichierRegles, dossier, "", 0)
}

// definirReglageProjet: the project's own value of cle ("" or "defaut": back to the global one); returns the own
// value it had before. An unknown setting or value is an erreurEntree.
func definirReglageProjet(projet, cle, valeur string) (string, error) {
	if valeur == "defaut" {
		valeur = ""
	}
	_, env := cleEnvProjet(cle)
	fenetre, id, quota := cleQuotaProjet(cle)
	if !estCleReglageProjet(cle) && !env {
		return "", erreurEntree("Unknown project setting")
	}
	if valeur != "" && !reglageValide(Kit{Racine: lireConfig().Kit}, cle, valeur) {
		return "", erreurEntree("This value is not allowed for this project setting")
	}
	reglagesProjetsMu.Lock()
	defer reglagesProjetsMu.Unlock()
	m := lireReglagesProjets()
	avant := m[projet][cle]
	if avant == valeur {
		return avant, nil // nothing to write: a project that never chose anything leaves no file
	}
	// a limit for one connection where the project had one for all of them (before 3.2.3): that one becomes each
	// connection's own, so that the others keep it and this one can go back to Settings'
	if ancien := m[projet]["quota_"+fenetre]; quota && id != "" && ancien != "" {
		for _, c := range lireListeConnexions(lireConfig().Kit) {
			if _, deja := m[projet]["quota_"+fenetre+"@"+c.ID]; !deja {
				m[projet]["quota_"+fenetre+"@"+c.ID] = ancien
			}
		}
		delete(m[projet], "quota_"+fenetre)
		avant = m[projet][cle]
	}
	if valeur != "" {
		if m[projet] == nil {
			m[projet] = map[string]string{}
		}
		m[projet][cle] = valeur
	} else if delete(m[projet], cle); len(m[projet]) == 0 {
		delete(m, projet)
	}
	return avant, ecrireReglagesProjets(m)
}

// deplacerReglagesProjet: a renamed project keeps its own settings; nouveau "": the project is removed, they go.
func deplacerReglagesProjet(ancien, nouveau string) {
	reglagesProjetsMu.Lock()
	defer reglagesProjetsMu.Unlock()
	m := lireReglagesProjets()
	v, ok := m[ancien]
	if !ok {
		return
	}
	delete(m, ancien)
	if nouveau != "" {
		m[nouveau] = v
	}
	_ = ecrireReglagesProjets(m)
}

// ReglageVue: a setting as the page shows it: the value that applies, the project's own ("": by default) and the
// global one.
type ReglageVue struct {
	Cle    string `json:"cle"`
	Valeur string `json:"valeur"`
	Propre string `json:"propre"`
	Defaut string `json:"defaut"`
}

func vueReglagesProjet(projet string) []ReglageVue {
	cf := lireConfig()
	var l []ReglageVue
	for _, cle := range clesReglagesProjet {
		propre, defaut := reglagePropre(cf, projet, cle), reglageGlobal(cf, cle)
		l = append(l, ReglageVue{Cle: cle, Valeur: cmp.Or(propre, defaut), Propre: propre, Defaut: defaut})
	}
	var ias []string
	for _, c := range connexionsEffectives(cf.Kit, nil) { // its models on each AI service
		if c.Type != modeConnexionIA || slices.Contains(ias, c.Fiche) {
			continue
		}
		ias = append(ias, c.Fiche)
		for _, role := range rolesModeleIA {
			cle := "modele:" + role + "@" + c.Fiche
			propre := reglagePropre(cf, projet, cle)
			l = append(l, ReglageVue{Cle: cle, Valeur: propre, Propre: propre})
		}
	}
	return l
}

// apiReglagesProjet: GET /api/projets/{nom}/reglages.
func (s *Serveur) apiReglagesProjet(w http.ResponseWriter, r *http.Request) {
	nom := r.PathValue("nom")
	if _, ok := s.projetNomme(nom); !ok {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	s.ecrireJSON(w, map[string]any{"projet": nom, "reglages": vueReglagesProjet(nom), "env": vueEnvProjet(s.kitCourant(), nom), "limites": s.limitesConnexions(nom)})
}

// apiReglagesProjetNeuf: GET /api/projets/reglages: what New project shows before the project exists, as Manage would
// for a project that chose nothing: Settings' values, and Settings' limits of every subscription, on or not (the page
// keeps the cards of those the project will use). The choices are sent to /api/projets/{nom}/reglages once it exists.
func (s *Serveur) apiReglagesProjetNeuf(w http.ResponseWriter, r *http.Request) {
	k := s.kitCourant()
	f := fichierReglesQuota(k)
	cartes := []LimitesConnexionVue{}
	if len(lireListeConnexions(k.Racine)) == 0 {
		cartes = append(cartes, LimitesConnexionVue{Defaut: versRegles(reglesConnexion(f, "", "", 0))})
	} else {
		for _, c := range connexionsEffectives(k.Racine, nil) {
			if c.Type == modeConnexionAbonnement {
				cartes = append(cartes, LimitesConnexionVue{ID: c.ID, Nom: c.Nom, Defaut: versRegles(reglesConnexion(f, "", c.ID, c.Seuil))})
			}
		}
	}
	s.ecrireJSON(w, map[string]any{"reglages": vueReglagesProjet(""), "env": vueEnvProjet(k, ""), "limites": cartes})
}

// apiReglageProjetModifier: POST /api/projets/{nom}/reglages {cle, valeur, confirmer, mot_de_passe}: valeur "" or
// "defaut" goes back to the global value. The Ignore permissions mode as everywhere (choixIgnorer): Athanor's
// window, confirmed, with the password. Every change is in the audit log, with the value before and after.
func (s *Serveur) apiReglageProjetModifier(w http.ResponseWriter, r *http.Request) {
	nom := r.PathValue("nom")
	if _, ok := s.projetNomme(nom); !ok {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	var c struct {
		Cle        string `json:"cle"`
		Valeur     string `json:"valeur"`
		Confirmer  bool   `json:"confirmer"`
		MotDePasse string `json:"mot_de_passe"`
	}
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	if c.Cle == "permission" && c.Valeur == "ignorer" {
		if code, err := s.choixIgnorer(r, c.Valeur, c.Confirmer, c.MotDePasse); err != nil {
			s.erreur(w, code, err.Error())
			return
		}
	}
	avant, err := definirReglageProjet(nom, c.Cle, c.Valeur)
	if err != nil {
		code := http.StatusInternalServerError
		if _, ok := err.(erreurEntree); ok {
			code = http.StatusBadRequest
		}
		s.erreur(w, code, err.Error())
		return
	}
	if apres := lireReglagesProjets()[nom][c.Cle]; apres != avant {
		s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "hub", Projet: nom, Action: "reglage du projet: " + c.Cle,
			Resultat: cmp.Or(avant, "defaut") + " → " + cmp.Or(apres, "defaut")})
	}
	s.ecrireJSON(w, map[string]any{"message_key": "Project setting saved.", "args": []string{}, "reglages": vueReglagesProjet(nom), "env": vueEnvProjet(s.kitCourant(), nom), "limites": s.limitesConnexions(nom)})
}
