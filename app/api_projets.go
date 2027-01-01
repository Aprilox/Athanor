package main

// General state, projects, pilot, log, team.

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type ProjetVue struct {
	Nom     string `json:"nom"`
	Dossier string `json:"dossier"`
	Existe  bool   `json:"existe"`
	Actif   bool   `json:"actif"`
	Phase   string `json:"phase"`
	IA      string `json:"ia,omitempty"`    // Etat.IA
	Arret   string `json:"arret,omitempty"` // M315: stopped by the owner, and how (pause | arret | jalon)
	Jalon   string `json:"jalon"`
	// the title of the milestone in progress, when the plan has it (Jalon is what the pilot wrote)
	JalonTitre  string     `json:"jalon_titre,omitempty"`
	Attente     int        `json:"attente"`
	PourVous    int        `json:"pour_vous,omitempty"`     // tasks waiting for the user (api_pourvous.go)
	PourVousVus int        `json:"pour_vous_vus,omitempty"` // those marked as seen: they no longer ring (vus.go)
	version     *versionGH // the version that waits for the owner (outil_github_version.go), for the bell
	idsPourVous []string   // the others' ids, for the bell (hub_dev.go), and their fingerprints
	aVoir       map[string]string
	Courant     bool    `json:"courant"`
	Fin         *FinVue `json:"fin,omitempty"`
	// an action under way on it (Manage's, Claude changing its files from the chat: occuper), "" when none
	Occupe  string `json:"occupe,omitempty"`
	Archive bool   `json:"archive,omitempty"`
	// the projects it is linked with (groupe_store.go)
	Groupe *LienGroupe `json:"groupe,omitempty"`
	// milestones unticked by the folder check, waiting for their files
	AVerifier bool `json:"a_verifier,omitempty"`
	// the plan's progress (the All projects page): milestones done, out of all of them
	Faits  int `json:"faits,omitempty"`
	Jalons int `json:"jalons,omitempty"`
	// why the project needs the user, "" if it does not (besoinProjet, hub_dev.go)
	Besoin  string `json:"besoin,omitempty"`
	sansCle bool   // no key to run on (cles_projet.go)
	// the grants of its current environment (the badge next to Start), current project only
	Acces *ResumeAcces `json:"acces,omitempty"`
	// a large request cut into stages: the stage under way, out of how many (etapesPlan)
	Etape  int `json:"etape,omitempty"`
	Etapes int `json:"etapes,omitempty"`
	// what the pages show: the milestones done of that stage, out of its own (progresEtape)
	EtapeFaits  int `json:"etape_faits,omitempty"`
	EtapeJalons int `json:"etape_jalons,omitempty"`
	// why its running pilot waits and until when (pourquoi.go); a pilot gone without a stop, and its last words
	Raison        *MessageMoteur `json:"raison,omitempty"`
	Reprise       string         `json:"reprise,omitempty"`
	Imprevu       bool           `json:"imprevu,omitempty"`
	Finit         bool           `json:"finit,omitempty"`  // at work, and stops at the end of its milestone
	Limite        string         `json:"limite,omitempty"` // stopped at a limit of the owner's (arreterSurLimite)
	DerniereLigne string         `json:"derniere_ligne,omitempty"`
}

// FinVue: the pilot of a project stopped by itself (delivery, maximum duration…) and the user has not
// been told yet; the interface shows it in a dialog, then acknowledges it (POST /api/fin-vue).
type FinVue struct {
	Cle     string `json:"cle"`
	Livre   bool   `json:"livre"`
	Message string `json:"message"`
}

func (s *Serveur) vuesProjets(courant string) []ProjetVue {
	kitCles := s.kitCourant().Racine
	s.mu.Lock()
	projets := append([]Projet{}, s.config.Projets...)
	vues := map[string]string{}
	for k, x := range s.config.FinsVues {
		vues[k] = x
	}
	s.mu.Unlock()
	v, relais := []ProjetVue{}, lireRelais()
	for _, p := range projets {
		pv := ProjetVue{Nom: p.Nom, Dossier: p.Dossier, Existe: p.Existe(), Actif: p.PiloteActif(), Courant: p.Nom == courant, Archive: p.Archive, Occupe: s.occupation(p.Nom)}
		if p.Archive {
			v = append(v, pv) // archived: listed (archived projects page), nothing else
			continue
		}
		if g, ok := groupeDe(p.Nom); ok {
			pv.Groupe = &g
		}
		if pv.Courant {
			s.verifierEnFond(p)
		}
		pv.AVerifier = p.AVerifier()
		e, lu := p.LireEtat()
		if lu {
			pv.Phase, pv.Jalon, pv.IA = e.Phase, e.JalonEnCours, e.IA
			// "termine": the pilot ended on its own (a stop asked by the user is "arrete")
			limite := ""
			if e.Phase == "arrete" && relais[p.Nom].Arret == "" {
				limite = e.Limite
			}
			if (e.Phase == "termine" || limite != "") && e.Maj != "" && vues[p.Dossier] != e.Maj {
				pv.Fin = &FinVue{Cle: e.Maj, Livre: projetLivre(p), Message: e.Etat}
			}
			if pv.Actif {
				pv.Raison, pv.Reprise = e.Raison, e.ReprisePrevue
			} else if limite != "" {
				pv.Raison, pv.Limite = e.Raison, limite
			}
		}
		pv.Finit = pv.Actif && relais[p.Nom].Arret == "jalon"
		if !pv.Actif && pv.Phase != "termine" { // a project that ended on its own since is finished, not stopped
			pv.Arret = relais[p.Nom].Arret
		}
		if pv.Imprevu = arretImprevu(pv.Actif, e, lu, pv.Arret); pv.Imprevu {
			pv.DerniereLigne = derniereLignePilote(p)
		}
		pv.Attente = len(p.LireFileAttente())
		toutes, neuves := p.tachesAttendues()
		pv.PourVous, pv.PourVousVus, pv.aVoir = len(toutes), len(toutes)-len(neuves), map[string]string{}
		for _, t := range neuves {
			pv.idsPourVous = append(pv.idsPourVous, t.ID)
			pv.aVoir[t.ID] = empreinteTache(t)
		}
		plan := p.LirePlan()
		for _, j := range plan {
			pv.Jalons++
			if j.Fait {
				pv.Faits++
			}
			if pv.Jalon != "" && pv.JalonTitre == "" && (pv.Jalon == j.ID || strings.HasPrefix(pv.Jalon, j.ID+" ")) {
				pv.JalonTitre = j.Titre
			}
		}
		pv.Etape, pv.Etapes = etapesPlan(plan)
		pv.EtapeFaits, pv.EtapeJalons = progresEtape(plan)
		pv.sansCle = sansCle(kitCles, p.Dossier)
		pv.Besoin = besoinProjet(pv)
		if g := lireSuiviGH(p); g != nil {
			pv.version = g.Version
		}
		s.surveillerRelance(p, pv.Actif) // "restart after the cycle" works for every project
		s.changementsEnAttente(p, pv.Actif)
		v = append(v, pv)
	}
	return v
}

// lireSuiviGH: .athanor/github.json (publierSuiviGH), nil without it.
func lireSuiviGH(p Projet) *SuiviGitHub {
	var g SuiviGitHub
	if b, err := lireAtelier(p, "github.json", 64<<10); err != nil || json.Unmarshal(b, &g) != nil {
		return nil
	}
	return &g
}

type EtatVue struct {
	KitValide   bool            `json:"kit_valide"`
	KitInstalle bool            `json:"kit_installe"`
	Kit         string          `json:"kit"`
	Verrouille  bool            `json:"verrouille"`
	VerrouDans  int             `json:"verrou_dans"` // seconds before the window locks itself, -1 = no timer
	MotDePasse  bool            `json:"mot_de_passe"`
	ChangerMdp  bool            `json:"changer_mdp,omitempty"` // unlocked with a password shorter than longueurMinMdp
	Projets     []ProjetVue     `json:"projets"`
	Projet      *ProjetVue      `json:"projet"`
	Actif       bool            `json:"actif"`
	TacheActive bool            `json:"tache_active"` // a Servers task runs: the lock screen says the work goes on
	Etat        *Etat           `json:"etat"`
	Contexte    int64           `json:"contexte"`
	Plan        []Jalon         `json:"plan"`
	Remarques   []Remarque      `json:"remarques,omitempty"` // the notes the plan shows (remarques.go)
	Attente     int             `json:"attente"`
	PourVous    int             `json:"pour_vous"`
	PourVousVus int             `json:"pour_vous_vus,omitempty"`     // those marked as seen (vus.go)
	Livraisons  int             `json:"livraisons"`                  // the deliveries kept (livraisons.go): the Delivery tab's count
	LivAlertes  int             `json:"livraison_alertes,omitempty"` // the alerts of the last one (3.4.0), until it is seen: its badge turns orange
	LivNeuve    bool            `json:"livraison_neuve,omitempty"`   // the last one was not marked as seen (vus.go): orange too
	Livrable    bool            `json:"livrable,omitempty"`          // something to open in its deliverable folder (dossierLivrable)
	Stats       []LigneStat     `json:"stats"`
	Bureau      EtatBureau      `json:"bureau"`
	Maintenant  string          `json:"maintenant"`
	DemandeVide bool            `json:"demande_vide"`
	Langue      string          `json:"langue"`
	Theme       string          `json:"theme"`
	Accent      string          `json:"accent"`
	NomApp      string          `json:"nom_app"` // the app's name on the phones ("" = the default, pwa.go)
	Bienvenue   bool            `json:"bienvenue"`
	HubVu       bool            `json:"hub_vu"`
	Tours       map[string]bool `json:"tours"`   // the modules whose tour was shown (config)
	Version     string          `json:"version"` // Athanor's version (the sidebar, Settings › Options)
	Natif       bool            `json:"natif"`   // native Windows mode: no Linux screen
	Windows     bool            `json:"windows"` // the app runs on Windows: WSL or native mode to choose
	Systeme     string          `json:"systeme"` // runtime.GOOS: windows, linux, darwin (the Setup page's tabs)
	Quota       *EtatQuota      `json:"quota,omitempty"`
	// several subscriptions in Settings › AI › AI connections: each one's own quota (connexions.go)
	QuotasConnexions []QuotaConnexion      `json:"quotas_connexions,omitempty"`
	QuotaArret       map[string]RegleQuota `json:"quota_arret"`               // this project's limits of the connection in use
	QuotaArretCx     string                `json:"quota_arret_cx,omitempty"`  // its id ("": every connection's limits, no list)
	PrevisionQuota   bool                  `json:"prevision_quota,omitempty"` // the quota cards forecast when a window is full (quota_intelligent.go)
	Maj              *EtatMaj              `json:"maj,omitempty"`             // updates of Athanor (maj.go)
	GitHub           *SuiviGitHub          `json:"github,omitempty"`          // the Overview's GitHub line (.athanor/github.json)
	Relais           *RelaisJalon          `json:"relais,omitempty"`          // the dev deployment after the last milestone (M136)
	// its work on its servers, step by step, beside its code milestones (nil without a server)
	JalonsDeploiement []JalonDeploiement `json:"jalons_deploiement,omitempty"`
	Eco               bool               `json:"eco,omitempty"`            // the project's eco mode (.athanor/.env ECO=1)
	Hybride           bool               `json:"hybride,omitempty"`        // its hybrid mode (HYBRID=1)
	Rapide            bool               `json:"rapide,omitempty"`         // the project's fast mode (.athanor/.env FAST=1)
	Automatisation    bool               `json:"automatisation,omitempty"` // the automation kind (.athanor/.env AUTOMATION=1)
	Gains             *GainsVue          `json:"gains,omitempty"`          // the savings measured on the project's cycles (gains.go)
	// a stop asked for the end of the current cycle: "arret" (Stop after cycle), "relance" (restart to
	// apply settings); "maintenant": a stop now under way; the buttons say so
	ArretDemande string `json:"arret_demande,omitempty"`
	// what the user changed that the running pilot has not taken yet (reglages_pris.go): "modes" (taken at
	// its next cycle), "reglages" (taken when it restarts, asked by itself for the end of its cycle)
	EnAttente []string `json:"en_attente,omitempty"`
	// the running pilot is on an older version than the app (an update while it ran): it keeps it until it
	// starts again; VersionPilote is empty for a pilot started before 2.39.1 (which did not say)
	PiloteAncien  bool   `json:"pilote_ancien,omitempty"`
	VersionPilote string `json:"version_pilote,omitempty"`
	// the page is shown on a remote device (distance.go): what only the computer does is hidden
	Distant bool `json:"distant,omitempty"`
	// remote access on, and how many trusted devices are connected now (the sidebar's badge)
	DistanceActive bool `json:"distance_active,omitempty"`
	Connectes      int  `json:"connectes,omitempty"`
	// on a paired device: what Remote › Permissions allows it beyond reading
	PermisDistance *PermissionsDistance `json:"permis_distance,omitempty"`
	// the device paired last ("id|name"): the window says so when it changes (Athanor's window only)
	DernierAppareil string `json:"dernier_appareil,omitempty"`
	// the pairings waiting for an Allow or a Refuse (the window, or a device with My Athanors, unlocked)
	Appairages []DemandeVue `json:"appairages,omitempty"`
	// the one that asks may use My Athanors (athanors.go; the window always)
	MesAthanor bool `json:"mes_athanor,omitempty"`
	// API mode: the spend, in place of the quota (connexion_claude.go)
	Depense *EtatDepense `json:"depense,omitempty"`
	// the project's pilot today, phase after phase (the Overview's Today, pourquoi.go)
	Journee []PhaseJour `json:"journee,omitempty"`
	// the pilot's waits for the quota reset (the Progress chart, pourquoi.go)
	AttentesQuota []AttenteQuota `json:"attentes_quota,omitempty"`
	// its compute servers and what it runs there now (serveur_travail.go)
	Travail []SuiviTravail `json:"serveurs_travail,omitempty"`
	// 4.0.0: the AI connections in trouble (a key refused, no credit, a fiche that cannot be used): red on Settings
	PannesIA int `json:"pannes_ia,omitempty"`
}

func (s *Serveur) apiEtat(w http.ResponseWriter, r *http.Request) {
	verrou := s.verrouillePour(r)
	s.mu.Lock()
	kit, mdp, courant := s.kitCourant(), s.config.MotDePasseHash != "", s.config.ProjetActif
	changerMdp := s.mdpCourt && mdp && !verrou
	langue, bienvenue, hubVu := s.config.Langue, !s.config.BienvenueVue, s.config.HubVu
	theme, accent, nomApp := s.config.Theme, s.config.Accent, s.config.NomApp
	verrouDans := secondesReste(s.resteVerrouAuto(horlogeVerrou()))
	tours := map[string]bool{}
	for id, vu := range s.config.Tours {
		tours[id] = vu
	}
	if !languesConnues[langue] {
		langue = "en"
	}
	s.mu.Unlock()
	if nom := r.URL.Query().Get("p"); nom != "" {
		courant = nom
	}
	vue := EtatVue{KitValide: kit.Valide(), KitInstalle: kit.Installe(), Verrouille: verrou, MotDePasse: mdp, ChangerMdp: changerMdp, Maintenant: time.Now().Format("15:04"), DemandeVide: true, Langue: langue, Theme: theme, Accent: accent, NomApp: nomApp, Bienvenue: bienvenue, HubVu: hubVu, Tours: tours, Version: versionAthanor}
	vue.Distant = appareilDe(r) != ""
	if !verrou {
		vue.PannesIA = compterPannesIA(kit.Racine)
	}
	if vue.VerrouDans = -1; !vue.Distant && !verrou {
		vue.VerrouDans = verrouDans
	}
	tachesEnCours.Lock()
	vue.TacheActive = len(tachesEnCours.m) > 0
	tachesEnCours.Unlock()
	vue.DistanceActive, vue.Connectes = s.connectesDistance()
	if vue.Distant {
		p := s.permissionsDistance()
		vue.PermisDistance = &p
	}
	if !vue.Distant {
		vue.DernierAppareil = s.dernierAppareil()
	}
	vue.MesAthanor, _ = s.accesMesAthanor(appareilDe(r))
	if vue.MesAthanor && !verrou { // the window, or a device with My Athanors: it answers the pairings too
		vue.Appairages = s.demandesEnAttente()
	}
	p, ok := s.projet(r)
	if ok {
		vue.Actif = p.PiloteActif()
		if e, ok := p.LireEtat(); ok {
			vue.Etat = &e
		}
		s.surveillerRelance(p, vue.Actif)
		vue.EnAttente = s.changementsEnAttente(p, vue.Actif)
		if vue.Actif {
			vue.PiloteAncien, vue.VersionPilote = versionPiloteAncienne(p)
		}
		if vue.Actif && fichierExiste(filepath.Join(p.Atelier(), "STOP")) {
			vue.ArretDemande = "arret"
			pause := chatAttendCycle(p) // (chatMu before s.mu, as in api_chat.go)
			s.mu.Lock()
			if s.relancer[p.Nom] || pause {
				vue.ArretDemande = "relance"
			}
			s.mu.Unlock()
		}
		s.mu.Lock()
		if vue.Actif && s.arrets[p.Nom] > 0 {
			vue.ArretDemande = "maintenant"
		}
		s.mu.Unlock()
	}
	if verrou {
		// locked: only "running / phase / cycle", no text from the project
		if vue.Etat != nil {
			vue.Etat = &Etat{Phase: vue.Etat.Phase, Cycle: vue.Etat.Cycle}
		}
		s.ecrireJSON(w, vue)
		return
	}
	vue.Kit = kit.Racine
	vue.Projets = s.vuesProjets(courant)
	vue.Bureau = s.bureau.Etat()
	vue.Natif = modeNatif.Load()
	vue.Windows = runtime.GOOS == "windows"
	vue.Systeme = runtime.GOOS
	s.mu.Lock()
	tous := append([]Projet{}, s.config.Projets...)
	s.mu.Unlock()
	vue.Quota = quotaActuel(tous)
	// 3.5.10: the key in use is the project's (its pilot's own choice), never one it left out
	dossier := ""
	if ok {
		dossier = p.Dossier
	}
	cx := connexionCourante(kit.Racine, dossier)
	enService := cx.ID
	if ok && vue.Actif {
		enService = cmp.Or(connexionDuCycle(p), enService)
	}
	vue.QuotasConnexions = s.quotasConnexions(tous, dossier, enService)
	vue.PrevisionQuota = previsionQuota(kit.Racine)
	vue.QuotaArret = versRegles(reglesConnexion(fichierReglesQuota(kit), dossier, cx.ID, cx.SeuilPropre))
	if len(lireListeConnexions(kit.Racine)) > 0 {
		vue.QuotaArretCx = cx.ID
		// a single quota block: that key's, even none yet, never the newest of any (3.5.11: the key a project left out)
		vue.Quota = quotasParConnexion(kit.Racine, tous)[enService]
	}
	vue.Depense = etatDepense(kit.Racine, cx)
	m := etatMajCourant(kit)
	vue.Maj = &m
	if ok {
		for i := range vue.Projets {
			if vue.Projets[i].Nom == p.Nom {
				pv := vue.Projets[i]
				pv.Acces = s.resumeAccesProjet(p)
				vue.Projet = &pv
			}
		}
		_, vue.Contexte, _ = s.journalDe(p).Lire(1 << 62)
		vue.Plan = p.LirePlan()
		vue.Attente = len(p.LireFileAttente())
		toutes, neuves := p.tachesAttendues()
		vue.PourVous, vue.PourVousVus = len(toutes), len(toutes)-len(neuves)
		vue.Livraisons, vue.LivAlertes, vue.LivNeuve = livraisonsAVoir(p)
		vue.Livrable = dossierLivrable(p.Dossier) != ""
		vue.Relais = s.etatRelais(p.Nom)
		vue.JalonsDeploiement = s.jalonsDeploiement(p.Nom)
		vue.Stats = p.LireStats()
		vue.Journee = journeeProjet(p, time.Now())
		vue.AttentesQuota = attentesQuota(p)
		vue.Gains = calculerGains(vue.Stats, ponytailDuProjet(kit, p.Nom))
		vue.Eco = p.EcoActif()
		vue.Rapide = p.modeActif("FAST")
		vue.Hybride = p.modeActif("HYBRID")
		vue.Automatisation = p.modeActif("AUTOMATION")
		vue.GitHub = lireSuiviGH(p)
		vue.Travail = s.suiviTravail(p.Nom)
		b, err := os.ReadFile(p.Demande())
		vue.DemandeVide = err != nil || demandeVide(string(b))
		vue.Remarques = remarquesDuPlan(p.remarquesDe(string(b)), vue.Plan)
	}
	s.ecrireJSON(w, vue)
}

func (s *Serveur) apiJournal(w http.ResponseWriter, r *http.Request) {
	var apres int64
	_, _ = fmt.Sscan(r.URL.Query().Get("apres"), &apres)
	p, ok := s.projet(r)
	if !ok {
		s.ecrireJSON(w, map[string]any{"evenements": []Evenement{}, "contexte": 0, "fichier": ""})
		return
	}
	ev, contexte, fichier := s.journalDe(p).Lire(apres)
	if ev == nil {
		ev = []Evenement{}
	}
	// a vault value a command or its output showed stays masked, here as in the chat and the audit log (to the phone too)
	s.ecrireJSONMasque(w, map[string]any{"evenements": ev, "contexte": contexte, "fichier": filepath.Base(fichier)})
}

// MembreVue: a member of the team that can be called, with its model and who may call it.
type MembreVue struct {
	Nom       string `json:"nom"`
	Mission   string `json:"mission"`
	Modele    string `json:"modele"`     // "" = the lead's model
	AppelePar string `json:"appele_par"` // chef, chef_ouvriers
	// the project's own sub-agents (Team page, or proposed by the lead): their definition, to edit it
	Perso *AgentPerso `json:"perso,omitempty"`
}

// apiAgents: the team of the current cycle (sessions and the sub-agents each one called) and the
// members that can be called.
func (s *Serveur) apiAgents(w http.ResponseWriter, r *http.Request) {
	reponse := map[string]any{"agents": []Agent{}, "equipe": []MembreVue{}}
	p, ok := s.projet(r)
	if !ok {
		s.ecrireJSON(w, reponse)
		return
	}
	agents := s.journalDe(p).Agents()
	if agents == nil {
		agents = []Agent{}
	}
	titres := map[string]string{}
	for _, jl := range p.LirePlan() {
		titres[jl.ID] = jl.Titre
	}
	for i := range agents {
		if agents[i].Genre == "ouvrier" {
			if t := titres[agents[i].Jalon]; t != "" {
				agents[i].Mission = t
			}
		}
	}
	// models as the pilot gives them (system/pilot.sh): CHEAP_MODEL for executor (absent = haiku,
	// empty = like the others), SUBAGENT_MODEL for the others (empty = the lead's, or sonnet for scout); never the token.
	reglages := map[string]string{}
	presents := map[string]bool{}
	for _, l := range LireEnv(s.kitCourant().Env()) {
		if l.Cle == "MODEL" || l.Cle == "SUBAGENT_MODEL" || l.Cle == "CHEAP_MODEL" {
			reglages[l.Cle], presents[l.Cle] = strings.TrimSpace(l.Valeur), true
		}
	}
	for cle, v := range modelesProjet(p.envProjet()) { // the project's own (Manage › Working mode) first
		if cle == "MODEL" || cle == "SUBAGENT_MODEL" || cle == "CHEAP_MODEL" {
			reglages[cle], presents[cle] = v, true
		}
	}
	simple := "haiku"
	if presents["CHEAP_MODEL"] {
		simple = reglages["CHEAP_MODEL"]
	}
	equipe := []MembreVue{}
	for _, x := range s.kitCourant().Equipe() {
		m := MembreVue{Nom: x.Nom, Mission: x.Mission, Modele: x.Modele, AppelePar: "chef"}
		if m.Modele == "" && x.Nom == "executor" {
			m.Modele = simple
		}
		if m.Modele == "" {
			m.Modele = reglages["SUBAGENT_MODEL"]
		}
		if strings.EqualFold(m.Modele, "auto") && (x.Nom == "executor" || x.Nom == "scout") {
			m.Modele = map[string]string{"executor": simple, "scout": "sonnet"}[x.Nom] // their default when the lead sets none
		}
		if m.Modele == "" && x.Nom == "scout" {
			m.Modele = "sonnet" // reading is execution work: Sonnet unless SUBAGENT_MODEL says otherwise
		}
		if x.Nom == "executor" {
			m.AppelePar = "chef_ouvriers"
		}
		equipe = append(equipe, m)
	}
	perso, refus := s.agentsDuProjet(p)
	for i := range perso {
		a := perso[i]
		m := MembreVue{Nom: a.Nom, Mission: a.Description, Modele: reglages["SUBAGENT_MODEL"], AppelePar: "chef_ouvriers", Perso: &a}
		switch a.Modele {
		case "eco":
			if simple != "" {
				m.Modele = simple
			}
		case "fort":
			m.Modele = "opus"
		}
		equipe = append(equipe, m)
	}
	reponse["agents"], reponse["equipe"], reponse["modele_chef"], reponse["refuses"] = agents, equipe, reglages["MODEL"], refus
	reponse["bibliotheque"] = s.bibliothequeAgents(p)
	s.ecrireJSON(w, reponse)
}

func (s *Serveur) apiPilote(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	var sortie string
	var err error
	switch r.PathValue("action") {
	case "demarrer":
		cle, err := s.demarrerPiloteAuto(p)
		if err == nil || err.Error() == texteLivreRienDeNeuf { // delivered or not: a first deployment that failed goes again
			s.reprendreDeploiement(p)
		}
		if err != nil {
			code := http.StatusInternalServerError
			if m := err.Error(); m == texteSansClaude || m == texteSansCle || m == texteLivreRienDeNeuf { // a refusal the page explains, not a failure
				code = http.StatusConflict
			}
			s.erreur(w, code, err.Error())
			return
		}
		s.msg(w, cle)
		return
	case "arreter", "pause": // M250: a project's pilot paused is stopped now; Start picks it up where it stopped
		err = s.arreterProjet(p, r.PathValue("action"))
	case "arreter-apres-cycle": // M250: "finish the milestone in progress" (a cycle ends with its milestone)
		marqueAuto(p, false)
		if sortie, err = s.demanderArretApresCycle(p); err == nil {
			noterArret(p.Nom, "jalon")
		}
	case "redemarrer-apres-cycle":
		s.mu.Lock()
		s.relancer[p.Nom] = true
		s.mu.Unlock()
		sortie, err = s.arreterApresCycle(p)
	case "annuler-arret": // the stop asked for the end of the cycle is withdrawn: the pilot goes on
		s.mu.Lock()
		delete(s.relancer, p.Nom)
		s.mu.Unlock()
		err = retirerStop(p)
		noterArret(p.Nom, "")
		if err == nil && p.PiloteActif() {
			marqueAuto(p, true)
		}
		sortie = "Stop cancelled: the pilot goes on after this cycle."
	default:
		s.erreur(w, http.StatusNotFound, "Unknown action")
		return
	}
	if err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	// the interface's language rather than the command's English
	switch r.PathValue("action") {
	case "arreter":
		s.msg(w, "The pilot is stopped.")
	case "pause":
		s.msg(w, "The pilot is paused: Start picks it up where it stopped.")
	case "arreter-apres-cycle":
		s.msg(w, "The pilot will stop at the end of this cycle: nothing is lost.")
	case "redemarrer-apres-cycle":
		s.msg(w, "The pilot will restart with the new settings at the end of this cycle.")
	default:
		s.msg(w, sortie)
	}
}

// ----------------------------------------------------------------------------- projects

var reNomProjet = regexp.MustCompile(`^[\p{L}\p{N} _.-]{1,60}$`)

func (s *Serveur) apiProjets(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	courant := s.config.ProjetActif
	s.mu.Unlock()
	s.ecrireJSON(w, s.vuesProjets(courant))
}

func (s *Serveur) apiAjouterProjet(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Nom     string `json:"nom"`
		Dossier string `json:"dossier"`
		Demande string `json:"demande"`
		// joining the computers of a project (pcs.go): its files come from GitHub, into a new or empty folder
		Rejoindre bool `json:"rejoindre"`
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	p, code, err := s.ajouterProjet(c.Nom, c.Dossier, c.Demande, c.Rejoindre)
	if err != nil {
		s.erreur(w, code, err.Error())
		return
	}
	s.ecrireJSON(w, map[string]any{"message_key": "Project “{0}” added.", "args": []string{p.Nom}, "nom": p.Nom})
}

// ajouterProjet: a new project nom in folder brut (checked: absolute, not a system or kit folder, not another
// project's), with demande as its first request when its workshop has none; it becomes the active project.
// code: the HTTP answer of err. rejoindre: joining the computers of a project (a new or empty folder).
func (s *Serveur) ajouterProjet(nom, brut, demande string, rejoindre bool) (Projet, int, error) {
	nom = strings.TrimSpace(nom)
	dossier, err := s.controlerProjetNeuf(nom, brut)
	if err != nil {
		return Projet{}, http.StatusBadRequest, err
	}
	if rejoindre {
		if dossierAvecFichiers(dossier) {
			return Projet{}, http.StatusBadRequest, errors.New("To join a project, choose a new or empty folder: the team's files arrive in it.")
		}
		demande = ""
	}
	p := Projet{Nom: nom, Dossier: dossier}
	if err := os.MkdirAll(p.Atelier(), 0o755); err != nil {
		return Projet{}, http.StatusInternalServerError, errors.New("Cannot create the folder: " + err.Error())
	}
	if strings.TrimSpace(demande) != "" {
		if b, _ := os.ReadFile(p.Demande()); demandeVide(string(b)) {
			_ = os.WriteFile(p.Demande(), []byte(s.texteDemande(nom, demande)), 0o644)
		}
	}
	s.mu.Lock()
	p.MigrerAtelier()
	s.config.Projets = append(s.config.Projets, p)
	s.config.ProjetActif = p.Nom
	err = ecrireConfig(s.config)
	s.mu.Unlock()
	if err != nil {
		return Projet{}, http.StatusInternalServerError, err
	}
	if v := clesDepart(s.kitCourant().Racine); v != "" && lireReglagesProjets()[p.Nom]["connexions"] == "" {
		if _, err := definirReglageProjet(p.Nom, "connexions", v); err != nil {
			fmt.Fprintln(os.Stderr, "keys of the project:", p.Nom+":", err)
		}
	}
	s.apresChangementProjets()
	return p, 0, nil
}

// controlerProjetNeuf: the checks of a new project before anything is written (B88: a mission makes them before
// it is launched); the cleaned folder.
func (s *Serveur) controlerProjetNeuf(nom, brut string) (string, error) {
	brut = strings.TrimSpace(brut)
	if !reNomProjet.MatchString(nom) {
		return "", errors.New("Invalid project name (letters, digits, spaces, dashes, 60 characters at most)")
	}
	if !filepath.IsAbs(brut) {
		return "", errors.New("Give the full path of the development folder (e.g. D:\\Dev\\my-site)")
	}
	dossier := cheminWindowsPropre(filepath.Clean(brut))
	if cle := dossierInterdit(dossier, s.kitCourant().Racine); cle != "" {
		return "", errors.New(cle)
	}
	s.mu.Lock()
	for _, p := range s.config.Projets {
		if strings.EqualFold(p.Nom, nom) {
			s.mu.Unlock()
			return "", errors.New("A project already has this name: choose another name")
		}
		if strings.EqualFold(filepath.Clean(p.Dossier), dossier) {
			s.mu.Unlock()
			return "", errors.New("A project already uses this folder: choose another folder")
		}
	}
	s.mu.Unlock()
	return dossier, s.conflitProjets(dossier, "")
}

// texteDemande composes the first request of a project (title, date, text, notes section).
func (s *Serveur) texteDemande(titre, texte string) string {
	l := s.langue()
	return "# " + strings.TrimSpace(titre) + "\n\n" + libelle(l, "demande_le") + " " + DateCourte() + ".\n\n" + strings.TrimSpace(texte) +
		"\n\n" + libelle(l, "remarques") + "\n" + libelle(l, "remarques_aide") + "\n\n"
}

func (s *Serveur) langue() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if languesConnues[s.config.Langue] {
		return s.config.Langue
	}
	return "en"
}

// apiPreferences saves the language, the theme, the accent, the state of the welcome wizard and of the hub tour.
// The language is also written into the tool's .env (LANGUAGE) so that Claude works in that language.
func (s *Serveur) apiPreferences(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Langue       *string         `json:"langue"`
		Theme        *string         `json:"theme"`
		Accent       *string         `json:"accent"`
		NomApp       *string         `json:"nom_app"` // "" = the default name (pwa.go)
		BienvenueVue *bool           `json:"bienvenue_vue"`
		HubVu        *bool           `json:"hub_vu"`
		Tours        map[string]bool `json:"tours"` // {"hub": true}: that module's tour was shown
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	if c.Langue != nil && !languesConnues[*c.Langue] {
		s.erreur(w, http.StatusBadRequest, "Unknown language")
		return
	}
	if c.Theme != nil && !themesConnus[*c.Theme] || c.Accent != nil && !accentsConnus[*c.Accent] {
		s.erreur(w, http.StatusBadRequest, "Unknown theme")
		return
	}
	if c.NomApp != nil && *c.NomApp != "" && !nomAppValide(*c.NomApp) {
		s.erreur(w, http.StatusBadRequest, "Invalid name")
		return
	}
	for id := range c.Tours {
		if !tutorielConnu(id) {
			s.erreur(w, http.StatusBadRequest, "Unknown tour")
			return
		}
	}
	s.mu.Lock()
	if c.Langue != nil {
		s.config.Langue = *c.Langue
	}
	if c.Theme != nil {
		s.config.Theme = *c.Theme
	}
	if c.Accent != nil {
		s.config.Accent = *c.Accent
	}
	if c.NomApp != nil {
		s.config.NomApp = *c.NomApp
	}
	if c.BienvenueVue != nil {
		s.config.BienvenueVue = *c.BienvenueVue
	}
	if c.HubVu != nil {
		s.config.HubVu = *c.HubVu
	}
	for id, vu := range c.Tours {
		if s.config.Tours == nil {
			s.config.Tours = map[string]bool{}
		}
		s.config.Tours[id] = vu
	}
	langue := s.config.Langue
	err := ecrireConfig(s.config)
	s.mu.Unlock()
	if err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	if c.Langue != nil {
		if _, err := os.Stat(s.kitCourant().Env()); err == nil {
			_ = EcrireEnv(s.kitCourant().Env(), map[string]string{"LANGUAGE": langue})
		}
	}
	s.ecrireJSON(w, map[string]bool{"ok": true})
}

func (s *Serveur) apiChoisirProjet(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Nom string `json:"nom"`
	}
	_ = lireCorps(r, &c)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.config.Projets {
		if p.Nom == c.Nom && !p.Archive {
			s.config.ProjetActif = p.Nom
			_ = ecrireConfig(s.config)
			s.ecrireJSON(w, map[string]bool{"ok": true})
			return
		}
	}
	s.erreur(w, http.StatusNotFound, "Unknown project")
}

// apiRetirerProjet: DELETE /api/projets/{nom} {dossier}. The project leaves the list; its folder goes to the
// recycle bin only when dossier is set.
func (s *Serveur) apiRetirerProjet(w http.ResponseWriter, r *http.Request) {
	nom := r.PathValue("nom")
	var c struct {
		Dossier bool `json:"dossier"`
	}
	_ = lireCorps(r, &c) // no body: the list only
	s.mu.Lock()
	var p Projet
	trouve := false
	for _, x := range s.config.Projets {
		if x.Nom == nom {
			p, trouve = x, true
		}
	}
	s.mu.Unlock()
	if !trouve {
		s.erreur(w, http.StatusNotFound, "Unknown project")
		return
	}
	if p.PiloteActif() {
		s.erreur(w, http.StatusBadRequest, "Stop its pilot first")
		return
	}
	if !s.occuper(nom, "supprimer") {
		s.erreur(w, http.StatusBadRequest, "Another action is under way on this project.")
		return
	}
	defer s.liberer(nom)
	mode := "liste"
	if c.Dossier {
		mode = "dossier"
	}
	s.supprimerProjet(w, p, mode, nil)
}

// Small folder browser to pick a project's folder.
func (s *Serveur) apiDossiers(w http.ResponseWriter, r *http.Request) {
	type entree struct {
		Nom    string `json:"nom"`
		Chemin string `json:"chemin"`
	}
	if r.URL.Query().Get("neuf") != "" { // S2 (M317): the folder New project proposes its projects in
		s.mu.Lock()
		projets := append([]Projet{}, s.config.Projets...)
		s.mu.Unlock()
		s.ecrireJSON(w, map[string]string{"chemin": dossierProjetNeuf("", projets)})
		return
	}
	chemin := r.URL.Query().Get("chemin")
	if chemin == "" {
		chemin, _ = os.UserHomeDir()
	}
	chemin = filepath.Clean(chemin)
	dossiers := []entree{}
	vide := true // nothing in it but a workshop (joining a project needs one)
	if entrees, err := os.ReadDir(chemin); err == nil {
		for _, e := range entrees {
			vide = vide && e.Name() == ".athanor"
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(e.Name(), "$") {
				dossiers = append(dossiers, entree{e.Name(), filepath.Join(chemin, e.Name())})
			}
		}
	}
	parent := filepath.Dir(chemin)
	if parent == chemin {
		parent = ""
	}
	racines := []entree{}
	for _, l := range "CDEFGH" {
		d := string(l) + ":\\"
		if _, err := os.Stat(d); err == nil {
			racines = append(racines, entree{string(l) + ":", d})
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		racines = append(racines, entree{"~", home})
	}
	s.ecrireJSON(w, map[string]any{"chemin": chemin, "parent": parent, "dossiers": dossiers, "racines": racines, "vide": vide})
}

// apiCreerDossier: POST /api/dossiers {dans, nom}: a new folder in the one the folder picker shows (from a phone
// too), with the checks of the local panel's new folder (apiLocalAgir); its path back, for the picker to open it.
func (s *Serveur) apiCreerDossier(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Dans string `json:"dans"`
		Nom  string `json:"nom"`
	}
	if lireCorps(r, &a) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	dans := cheminLocal(a.Dans)
	if dans == "" || !nomLocal(a.Nom) {
		s.erreur(w, http.StatusBadRequest, errSFTPChemin)
		return
	}
	if dansProtege(dans, dossiersProteges()) {
		s.erreur(w, http.StatusForbidden, errLocalProtege)
		return
	}
	cible := filepath.Join(dans, a.Nom)
	if err := os.Mkdir(cible, 0o755); err != nil {
		s.erreurLocale(w, err)
		return
	}
	s.auditLocal(r, "dossiers.mkdir", cible)
	s.ecrireJSON(w, map[string]string{"chemin": cible})
}

// demarrerPilote starts a project's pilot. On Windows, WSL stops the distribution a few seconds after
// the last wsl.exe ends, which would kill a backgrounded pilot: the pilot therefore runs in the
// foreground of a hidden, detached wsl.exe that survives the application being closed.
func (s *Serveur) demarrerPilote(p Projet) (string, error) {
	if s.occupation(p.Nom) != "" {
		return "", errors.New("Another action is under way on this project.")
	}
	if p.Archive {
		return "", errors.New("This project is archived: bring it back first.")
	}
	if p.PiloteActif() {
		return "The pilot is already running on this project.", nil // message key
	}
	pauserProjet(p.Nom, false) // M298: Start lets the project's deployment go again, even when the pilot has nothing left to do
	noterArret(p.Nom, "")
	// delivered, and nothing new since (livraison.go): the pilot would end at once
	if projetLivre(p) && len(p.LireFileAttente()) == 0 && nouveauDepuisLivraison(p.Dossier).Vide() {
		return "", errors.New(texteLivreRienDeNeuf)
	}
	if sansCle(s.kitCourant().Racine, p.Dossier) {
		return "", errors.New(texteSansCle)
	}
	if estRoot() && os.Getenv("CLAUDE_BIN") == "" { // (a stand-in Claude for the tests and the bench may run as root)
		return "", errors.New(texteRoot)
	}
	finirMiseAJour(s.kitCourant().Racine) // what an update left while pilots ran (embarque.go)
	// the grants of its environment, in .athanor/secrets.env
	if _, err := s.injecterAcces(p, nil); err != nil {
		fmt.Fprintln(os.Stderr, "access injection:", p.Nom+":", err)
	}
	if !s.kitCourant().Valide() { // nothing to launch (no WSL started, never this very executable in the kit's place)
		return "", errors.New("Tool folder not found")
	}
	if !fichierRegulierPilote(filepath.Join(s.kitCourant().Racine, ".env")) { // the launcher refuses the same way, but detached nobody reads it
		return "", errors.New(texteSansClaude)
	}
	// its hub token for this launch (without it the pilot still runs, its hub tools answer an error)
	if err := s.creerJetonPilote(p); err != nil {
		fmt.Fprintln(os.Stderr, "hub token:", p.Nom+":", err)
	}
	if err := demarrerKitDetache(s.kitCourant(), "start", optionFond(), p.Dossier); err != nil {
		s.revoquerJetonProjet(p, "démarrage échoué")
		return "", err
	}
	if len(p.LirePlan()) > 0 { // started again: no framing, the plan goes on
		return "Pilot started: it goes on with the plan.", nil
	}
	return "Pilot started: the first cycle (framing) takes a few minutes.", nil
}

// demarrerPiloteAuto: Start as the button does: the pilot also restarts with the application.
func (s *Serveur) demarrerPiloteAuto(p Projet) (string, error) {
	marqueAuto(p, true)
	cle, err := s.demarrerPilote(p)
	if err != nil && err.Error() == texteLivreRienDeNeuf {
		marqueAuto(p, false) // nothing to restart when the application starts
	}
	return cle, err
}

// arreterPiloteProjet: stops the project's pilot now (the current cycle is interrupted).
func (s *Serveur) arreterPiloteProjet(p Projet) (string, error) {
	m, err := executerKitArgs(s.kitCourant(), 2*time.Minute, "stop", p.Dossier)
	s.revoquerJetonProjet(p, "pilote arrêté")
	return m, err
}

// retirerStop: the stop asked for the end of the cycle is withdrawn (the pilot goes on).
func retirerStop(p Projet) error {
	var err error
	for _, f := range []string{filepath.Join(p.Atelier(), "STOP"), filepath.Join(p.Dossier, ".autopilote", "STOP")} {
		if e := os.Remove(f); e != nil && !os.IsNotExist(e) {
			err = e
		}
	}
	return err
}

// demanderArretApresCycle: arreterApresCycle, or what a test puts in its place.
func (s *Serveur) demanderArretApresCycle(p Projet) (string, error) {
	if s.arretTest != nil {
		return s.arretTest(p)
	}
	return s.arreterApresCycle(p)
}

// arreterApresCycle: the pilot stops at the end of its current cycle.
func (s *Serveur) arreterApresCycle(p Projet) (string, error) {
	return executerKitArgs(s.kitCourant(), time.Minute, "stop", "--after-cycle", p.Dossier)
}

// ----------------------------------------------------------------------------- working mode of the project

// ModeVue: project-specific settings, in PROJECT/.athanor/.env (read by the pilot at every cycle).
type ModeVue struct {
	Parallele    bool `json:"parallele"`
	ParalleleMax int  `json:"parallele_max"`
	Eco          bool `json:"eco"`     // the eco mode: the quota first
	Rapide       bool `json:"rapide"`  // the fast mode: quick checks only, the whole verification at the end
	Hybride      bool `json:"hybride"` // the hybrid mode (beta): test zones placed by the plan; never with the fast or parallel mode
	// the kind: automation (tasks carried out on what exists, findings reported, nothing fixed), else development
	Automatisation bool `json:"automatisation"`
	// the project's own framing time box in minutes (nil, or 0 when written: the global FRAMING_MAX_MIN);
	// absent from a POST, it is left as it is (the terminal interface does not send it)
	CadrageMax    *int `json:"cadrage_max,omitempty"`
	CadrageGlobal int  `json:"cadrage_global"` // the global FRAMING_MAX_MIN, for the page (0: no limit)
	// the project's own work time limit in hours (0: unlimited; nil: the global MAX_HOURS); in a POST, -1 goes
	// back to the global value and nil leaves it as it is
	DureeMax       *int `json:"duree_max,omitempty"`
	DureeMaxGlobal int  `json:"duree_max_global"` // the global MAX_HOURS, for the page (0: unlimited)
	// the project's own models (modeles_projet.go), key → model; a key left out follows Settings. In a POST,
	// only the keys sent change ("": back to Settings), and nil leaves them all as they are
	Modeles map[string]string `json:"modeles,omitempty"`
	// for the page: the models of Settings (a key absent from the file is not sent: the pilot's default
	// applies) and the names to propose
	ModelesGlobaux  map[string]string `json:"modeles_globaux,omitempty"`
	ModelesProposes []string          `json:"modeles_proposes,omitempty"`
	ModeleDernier   string            `json:"modele_dernier,omitempty"` // Claude's model the lead last ran on (modeleDernierCycle)
}

// dureeMaxProjet: the work time limit a project set for itself, in hours (0: unlimited), and whether it set one.
// The file is in the workshop, which Claude can write, like the eco and parallel modes beside it.
func dureeMaxProjet(env string) (int, bool) {
	for _, l := range LireEnv(env) {
		if l.Cle == "MAX_HOURS" {
			if n, err := strconv.Atoi(strings.TrimSpace(l.Valeur)); err == nil && n >= 0 && n <= 87600 {
				return n, true
			}
		}
	}
	return 0, false
}

func (p Projet) envProjet() string { return filepath.Join(p.Atelier(), ".env") }

// cadrageProjet: the framing time box a project set for itself (Manage › Working mode), 0 when it follows
// the global FRAMING_MAX_MIN. Bounded: the file is in the workshop, which Claude can write.
func cadrageProjet(env string) int {
	for _, l := range LireEnv(env) {
		if l.Cle == "FRAMING_MAX_MIN" {
			if n, err := strconv.Atoi(strings.TrimSpace(l.Valeur)); err == nil && n >= 10 && n <= 240 {
				return n
			}
		}
	}
	return 0
}

func (p Projet) LireMode() ModeVue {
	m := ModeVue{ParalleleMax: 3}
	MigrerEnv(p.envProjet())
	for _, l := range LireEnv(p.envProjet()) {
		switch l.Cle {
		case "PARALLEL":
			m.Parallele = l.Valeur == "1"
		case "ECO":
			m.Eco = l.Valeur == "1"
		case "FAST":
			m.Rapide = l.Valeur == "1"
		case "HYBRID":
			m.Hybride = l.Valeur == "1"
		case "AUTOMATION":
			m.Automatisation = l.Valeur == "1"
		case "PARALLEL_MAX":
			if n, err := strconv.Atoi(l.Valeur); err == nil && n >= 2 && n <= 10 {
				m.ParalleleMax = n
			}
		}
	}
	if n := cadrageProjet(p.envProjet()); n > 0 {
		m.CadrageMax = &n
	}
	if n, ok := dureeMaxProjet(p.envProjet()); ok {
		m.DureeMax = &n
	}
	if mp := modelesProjet(p.envProjet()); len(mp) > 0 {
		m.Modeles = mp
	}
	return m
}

// EcoActif: the project's eco mode, read without touching the file (the Overview asks every few seconds).
func (p Projet) EcoActif() bool { return p.modeActif("ECO") }

// modeActif: a mode of the project (ECO, FAST) as its .athanor/.env says, read without touching the file.
func (p Projet) modeActif(cle string) bool {
	for _, l := range LireEnv(p.envProjet()) {
		if l.Cle == cle {
			return l.Valeur == "1"
		}
	}
	return false
}

func (s *Serveur) apiMode(w http.ResponseWriter, r *http.Request) {
	// ?defaut=1: the settings of a project not created yet (the New project page shows them beside its form)
	m, projetMode := ModeVue{ParalleleMax: 3}, ""
	if r.URL.Query().Get("defaut") == "" {
		p, ok := s.projetRequis(w, r)
		if !ok {
			return
		}
		m, projetMode = p.LireMode(), p.Nom
		m.ModeleDernier = modeleDernierCycle(filepath.Join(p.Atelier(), "logs"))
	}
	m.CadrageGlobal, m.DureeMaxGlobal = 25, 0
	m.ModelesGlobaux, m.ModelesProposes = map[string]string{}, modelesConnus(s.kitCourant())
	for _, l := range LireEnv(s.kitCourant().Env()) {
		if estCleModeleProjet(l.Cle) {
			m.ModelesGlobaux[l.Cle] = strings.TrimSpace(l.Valeur)
		}
		if n, err := strconv.Atoi(strings.TrimSpace(l.Valeur)); l.Cle == "FRAMING_MAX_MIN" && err == nil && n >= 0 {
			m.CadrageGlobal = n
		} else if l.Cle == "MAX_HOURS" && err == nil && n >= 0 {
			m.DureeMaxGlobal = n
		}
	}
	// a value the project set in "Settings › AI for this project" (before 4.0.2) is what applies when its Working
	// mode sets none: the card says that one, not Settings'
	if cf := lireConfig(); projetMode != "" {
		if n, err := strconv.Atoi(reglagePropre(cf, projetMode, "env:FRAMING_MAX_MIN")); err == nil {
			m.CadrageGlobal = n
		}
		if n, err := strconv.Atoi(reglagePropre(cf, projetMode, "env:MAX_HOURS")); err == nil {
			m.DureeMaxGlobal = n
		}
	}
	s.ecrireJSON(w, m)
}

// ecrireMode: the project's working modes and time settings into its .athanor/.env, the one way they are written
// (POST /api/mode and a mission's new project); a value out of bounds is an erreurEntree. A running pilot reads
// the modes at its next cycle (changementsEnAttente says so meanwhile).
func (p Projet) ecrireMode(m ModeVue) error {
	if m.ParalleleMax < 2 || m.ParalleleMax > 10 {
		m.ParalleleMax = 3
	}
	v := map[string]string{"PARALLEL": "0", "PARALLEL_MAX": strconv.Itoa(m.ParalleleMax), "ECO": "0", "FAST": "0", "AUTOMATION": "0"}
	if m.Parallele {
		v["PARALLEL"] = "1"
	}
	if m.Eco {
		v["ECO"] = "1"
	}
	if m.Rapide {
		v["FAST"] = "1"
	}
	if m.Automatisation {
		v["AUTOMATION"] = "1"
	}
	if v["HYBRID"] = "0"; m.Hybride && !m.Rapide && !m.Parallele && !m.Automatisation {
		v["HYBRID"] = "1"
	}
	if m.CadrageMax != nil {
		v["FRAMING_MAX_MIN"] = "" // 0: back to the global value
		if *m.CadrageMax != 0 {
			if *m.CadrageMax < 10 || *m.CadrageMax > 240 {
				return erreurEntree("The framing time box is between 10 and 240 minutes.")
			}
			v["FRAMING_MAX_MIN"] = strconv.Itoa(*m.CadrageMax)
		}
	}
	if m.DureeMax != nil {
		switch n := *m.DureeMax; {
		case n == -1:
			v["MAX_HOURS"] = "" // back to the global value
		case n >= 0 && n <= 87600:
			v["MAX_HOURS"] = strconv.Itoa(n)
		default:
			return erreurEntree("The work time limit is between 1 and 87600 hours, or unlimited.")
		}
	}
	for cle, val := range m.Modeles { // the project's own models (modeles_projet.go), "": back to Settings
		val = strings.TrimSpace(val)
		if !estCleModeleProjet(cle) || (val != "" && !modeleProjetValide(cle, val)) {
			return erreurEntree("Unknown model name: letters, digits and . _ - : / @ [ ] only.")
		}
		v[cle] = val
	}
	if err := os.MkdirAll(p.Atelier(), 0o755); err != nil {
		return err
	}
	return EcrireEnv(p.envProjet(), v)
}

func (s *Serveur) apiEcrireMode(w http.ResponseWriter, r *http.Request) {
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	// "rapide", "hybride" or "automatisation" absent (a page loaded before that mode existed, still open): it stays as it is
	var c struct {
		ModeVue
		Rapide         *bool `json:"rapide"`
		Hybride        *bool `json:"hybride"`
		Automatisation *bool `json:"automatisation"`
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	avant := p.LireMode()
	m := c.ModeVue
	m.Rapide = avant.Rapide
	if c.Rapide != nil {
		m.Rapide = *c.Rapide
	}
	m.Automatisation = avant.Automatisation
	if c.Automatisation != nil {
		m.Automatisation = *c.Automatisation
	}
	// the hybrid mode replaces the fast and parallel modes (and has no sense in automation): the last one chosen wins
	if m.Hybride = avant.Hybride; c.Hybride != nil {
		m.Hybride = *c.Hybride
	}
	if m.Hybride && !avant.Hybride {
		m.Rapide, m.Parallele, m.Automatisation = false, false, false
	} else if m.Rapide || m.Parallele || m.Automatisation {
		m.Hybride = false
	}
	if err := p.ecrireMode(m); err != nil {
		code := http.StatusInternalServerError
		if _, ok := err.(erreurEntree); ok {
			code = http.StatusBadRequest
		}
		s.erreur(w, code, err.Error())
		return
	}
	// the message tells what this call changed (the modes are independent switches)
	memesModes := m.Parallele == avant.Parallele && m.Eco == avant.Eco && m.Rapide == avant.Rapide && m.Hybride == avant.Hybride && m.Automatisation == avant.Automatisation
	switch {
	case len(m.Modeles) > 0 && memesModes:
		s.msg(w, "Models saved for this project: a running pilot uses them from its next cycle.")
	case m.DureeMax != nil && memesModes:
		s.msg(w, "Work time limit saved for this project: a running pilot applies it before its next cycle.")
	case m.CadrageMax != nil && memesModes:
		s.msg(w, "Framing time box saved: it applies to this project's next framing.")
	case m.Hybride && !avant.Hybride:
		s.msg(w, "Hybrid mode on (beta): it applies from the next cycle. Claude places the test zones in the plan, and Progress shows them.")
	case m.Automatisation && !avant.Automatisation:
		s.msg(w, "Automation: from the next cycle, Claude carries out the request's tasks and writes what it finds in a report. It fixes nothing.")
	case avant.Automatisation && !m.Automatisation:
		s.msg(w, "Development: from the next cycle, Claude builds the project and fixes what it finds, as usual.")
	case m.Rapide && !avant.Rapide:
		s.msg(w, "Fast mode on: it applies from the next cycle. The project may be buggy or unpolished on the way; everything is verified and fixed before the delivery.")
	case avant.Rapide && !m.Rapide:
		s.msg(w, "Fast mode off: from the next cycle, what was built in the fast mode is verified as a whole first.")
	case m.Eco && !avant.Eco:
		s.msg(w, "Eco mode on: it applies from the next cycle.")
	case avant.Eco && !m.Eco:
		s.msg(w, "Eco mode off: it applies from the next cycle.")
	case avant.Hybride && !m.Hybride && !m.Rapide && !m.Parallele:
		s.msg(w, "Hybrid mode off: it applies from the next cycle. A test zone still due is closed first.")
	case m.Parallele && !avant.Parallele:
		s.msg(w, "Parallel mode on: it applies from the next cycle (the plan is first organized in waves).")
	case avant.Parallele && !m.Parallele:
		s.msg(w, "Parallel mode off: from the next cycle, the lead works milestone by milestone.")
	default:
		s.msg(w, "Working mode saved: it applies from the next cycle.")
	}
}

// dossierInterdit refuses a project folder that would contain the tool (Claude could rewrite the pilot
// and the gateways that run outside the sandbox), that would be inside the tool, or that would be a drive
// root or the home folder (git and Claude would see everything). Returns the message key, or "".
func dossierInterdit(dossier, kit string) string {
	const lettre = "Give the full path of the development folder (e.g. D:\\Dev\\my-site)"
	if runtimeWindows() && strings.HasPrefix(filepath.Clean(dossier), `\\`) {
		return lettre // UNC, \\?\, \\.\: a drive letter only (and never wait for a network host)
	}
	if reste := filepath.Clean(dossier); runtimeWindows() {
		if len(reste) >= 2 && reste[1] == ':' {
			reste = reste[2:]
		}
		if strings.ContainsAny(reste, `:*?"<>|`) {
			return "This path holds a character Windows refuses in a folder name: : * ? \" < > |" // a data stream (dossier::$DATA) or a refused character (M258: said as such)
		}
	}
	reel := cheminReel(dossier)
	if runtimeWindows() && strings.HasPrefix(reel, `\\`) {
		return lettre
	}
	// as typed and as the system opens it (a junction, a link or an 8.3 short name leads elsewhere)
	if cle := dossierInterditTel(dossier, kit); cle != "" {
		return cle
	}
	return dossierInterditTel(reel, cheminReel(kit))
}

// cheminReel: the path as the system opens it: its deepest existing part resolved (cheminFinal), the rest appended.
func cheminReel(c string) string {
	if c == "" {
		return ""
	}
	c = filepath.Clean(c)
	reste := ""
	for d := c; ; d = filepath.Dir(d) {
		if r, err := cheminFinal(d); err == nil {
			return filepath.Join(r, reste)
		}
		if filepath.Dir(d) == d {
			return c
		}
		reste = filepath.Join(filepath.Base(d), reste)
	}
}

func dossierInterditTel(dossier, kit string) string {
	norm := func(p string) string {
		p = strings.ToLower(filepath.Clean(p))
		return strings.TrimRight(p, `\/`) + string(filepath.Separator)
	}
	d := norm(dossier)
	if kit != "" {
		k := norm(kit)
		if strings.HasPrefix(d, k) {
			return "The project must be outside the tool folder"
		}
		if strings.HasPrefix(k, d) {
			return "The project folder must not contain the tool folder"
		}
	}
	if filepath.Dir(filepath.Clean(dossier)) == filepath.Clean(dossier) || len(strings.Trim(filepath.Clean(dossier), `\/:.`)) <= 1 {
		return "Choose a folder for the project, not a whole drive"
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(norm(home), d) {
		return "Choose a folder for the project, not your whole personal folder"
	}
	// system folders: never a project there (deleting a project can send its folder to the recycle bin)
	for _, sys := range dossiersSysteme() {
		if sys != "" && strings.HasPrefix(d, norm(sys)) {
			return "Choose a folder for the project, not a system folder"
		}
	}
	return ""
}

// dossiersSysteme: folders a project can never be in.
func dossiersSysteme() []string {
	if runtime.GOOS == "windows" {
		return []string{os.Getenv("WINDIR"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramData"),
			os.Getenv("ProgramW6432"), os.Getenv("LocalAppData") + `\Programs`}
	}
	return []string{"/usr", "/etc", "/bin", "/sbin", "/lib", "/lib32", "/lib64", "/boot", "/proc", "/sys", "/dev", "/run", "/var/lib", "/var/log", "/snap", "/root"}
}

// apiFinVue: the user has seen the end of this project's pilot; it is not announced again.
func (s *Serveur) apiFinVue(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Cle string `json:"cle"`
	}
	if err := lireCorps(r, &c); err != nil || c.Cle == "" {
		s.erreur(w, http.StatusBadRequest, "Missing text")
		return
	}
	p, ok := s.projetRequis(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.config.FinsVues == nil {
		s.config.FinsVues = map[string]string{}
	}
	s.config.FinsVues[p.Dossier] = c.Cle
	if err := ecrireConfig(s.config); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireJSON(w, map[string]bool{"ok": true})
}

// dossierAvecFichiers: d holds something other than a workshop and the system's own files.
func dossierAvecFichiers(d string) bool {
	e, _ := os.ReadDir(d)
	return slices.ContainsFunc(e, func(x os.DirEntry) bool {
		n := x.Name()
		return n != ".athanor" && n != ".DS_Store" && !strings.EqualFold(n, "desktop.ini") && !strings.EqualFold(n, "Thumbs.db")
	})
}

// dossierProjetNeuf: where a card's new project goes, next to the most recent project of this PC (in the home
// folder without one).
func dossierProjetNeuf(nom string, projets []Projet) string {
	parent, _ := os.UserHomeDir()
	for i := len(projets) - 1; i >= 0; i-- {
		if !projets[i].Archive && filepath.IsAbs(projets[i].Dossier) {
			parent = filepath.Dir(filepath.Clean(projets[i].Dossier))
			break
		}
	}
	return filepath.Join(parent, nom)
}
