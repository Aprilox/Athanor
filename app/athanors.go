package main

// My Athanors (3.3.0): this Athanor opens other Athanors' whole interface. It pairs as a trusted *device* of each
// one, through its remote access (distance.go: its link or QR code, the 6 digits of its screen, then its owner's
// Allow there), keeps that device's key in its vault, and relays the other's interface under /athanors/<id>/ to its
// own window and to those of its own paired devices allowed to (Appareil.MesAthanor, Appareil.Athanors). The other
// one sees this Athanor as one of its devices: its rules for devices apply (no secrets, no remote access settings,
// no password), and it removes it with ✕. A relayed Athanor relays its own linked ones in turn
// (/athanors/<a>/athanors/<b>/): each one holds only the keys of the Athanors it links itself, and checks its own
// rules. The interface works under such a prefix because every path it asks is relative (app.js).

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	prefixeRelais   = "/athanors/"
	fraicheurCarte  = 8 * time.Second  // a card asked again after this long (the page asks every few seconds)
	attenteCarte    = 4 * time.Second  // a card never seen yet: the page waits this long for it
	dureeAttenteLie = 6 * time.Minute  // how long this Athanor asks the other one for its owner's answer
	versionRelais   = "3.3.0"          // the first version whose interface works relayed
	enLigneCarte    = 60 * time.Second // a linked Athanor of a card counts as online this long after it answered
)

var pasAttenteLie = 2 * time.Second // how often it asks (tests: shorter)

// AthanorLie: another Athanor this one is a trusted device of (Config.MesAthanor). Its key is in the vault (Coffre),
// never in the configuration.
type AthanorLie struct {
	ID     string `json:"id"`
	Nom    string `json:"nom"` // its own name, as its card said last
	URL    string `json:"url"` // its remote access address (https://…)
	Coffre string `json:"coffre,omitempty"`
	Ajoute string `json:"ajoute"`
	// its projects among this Athanor's (athanors_integres.go): My Athanors › its Settings
	Integre bool `json:"integre,omitempty"`
}

// AttenteLien: a pairing this Athanor started, waiting for the other one's owner to answer.
type AttenteLien struct {
	ID       string `json:"id"`
	Hote     string `json:"hote"`
	Etat     string `json:"etat"` // attente, refuse, erreur, fini
	Erreur   string `json:"erreur,omitempty"`
	Depuis   string `json:"depuis"`
	appareil string // the device of this Athanor that asked ("" the window): it may open the new one
	annule   bool
}

// CarteAthanor: what My Athanors shows of a linked Athanor.
type CarteAthanor struct {
	ID        string          `json:"id"`
	Nom       string          `json:"nom"`
	URL       string          `json:"url,omitempty"` // the window only
	EnLigne   bool            `json:"en_ligne"`
	Lu        int64           `json:"lu,omitempty"` // when it answered last (Unix seconds)
	Erreur    string          `json:"erreur,omitempty"`
	Version   string          `json:"version,omitempty"`
	Relayable bool            `json:"relayable"` // its interface works relayed (3.3.0 and later)
	Projets   int             `json:"projets"`
	Actifs    int             `json:"actifs"`
	Detail    []ProjetAthanor `json:"liste_projets,omitempty"` // its projects, from 3.3.1 on (the card's fold-out)
	Enfants   []EnfantAthanor `json:"enfants"`
	Appareils []AccesAppareil `json:"appareils,omitempty"` // the window only: this Athanor's devices, and which may open it
	Integre   bool            `json:"integre,omitempty"`   // its projects shown among this Athanor's (athanors_integres.go)
}

// ProjetAthanor: one project of a linked Athanor, as its card shows it (ProjetVue's names, no folder).
type ProjetAthanor struct {
	Nom        string `json:"nom"`
	Actif      bool   `json:"actif"`
	Phase      string `json:"phase,omitempty"`
	Arret      string `json:"arret,omitempty"`
	Jalon      string `json:"jalon,omitempty"`
	JalonTitre string `json:"jalon_titre,omitempty"`
	Faits      int    `json:"faits,omitempty"`
	Jalons     int    `json:"jalons,omitempty"`
	Besoin     string `json:"besoin,omitempty"`
	PourVous   int    `json:"pour_vous,omitempty"` // not marked as seen
	// its stage under way (none from an older Athanor)
	Etape       int `json:"etape,omitempty"`
	Etapes      int `json:"etapes,omitempty"`
	EtapeFaits  int `json:"etape_faits,omitempty"`
	EtapeJalons int `json:"etape_jalons,omitempty"`
}

// EnfantAthanor: an Athanor the linked one opens itself (and this one may open through it).
type EnfantAthanor struct {
	ID      string `json:"id"`
	Nom     string `json:"nom"`
	EnLigne bool   `json:"en_ligne"`
}

// AccesAppareil: one of this Athanor's paired devices, and whether it may open a linked Athanor.
type AccesAppareil struct {
	ID      string `json:"id"`
	Nom     string `json:"nom"`
	Athanor bool   `json:"athanor,omitempty"`
	Ok      bool   `json:"ok"`
}

// ResumeAthanor: this Athanor, as another one's card shows it.
type ResumeAthanor struct {
	Nom     string          `json:"nom"`
	Version string          `json:"version"`
	Projets int             `json:"projets"`
	Actifs  int             `json:"actifs"`
	Liste   []ProjetAthanor `json:"liste_projets"`
}

// VueMesAthanor: GET /api/athanors.
type VueMesAthanor struct {
	Moi      ResumeAthanor  `json:"moi"`
	Acces    bool           `json:"acces"`    // the one that asks may use My Athanors
	Gerer    bool           `json:"gerer"`    // the window: remove, the address
	Partager bool           `json:"partager"` // who may open each one: the window, or a device with My Athanors (those it has)
	Liste    []CarteAthanor `json:"liste"`
	Attentes []AttenteLien  `json:"attentes"`
}

// etatMesAthanor: what lives in memory only.
type etatMesAthanor struct {
	mu       sync.Mutex
	cles     map[string]string // keys that found no vault (no system keystore): lost when Athanor stops
	attentes map[string]*AttenteLien
	cartes   map[string]*CarteAthanor
	csrf     map[string]string // each linked Athanor's secret header (read from its page, new at each of its starts)
	enCours  map[string]bool   // cards being asked
	fond     sync.WaitGroup    // those asked in the background (the tests wait for them before removing their folder)
}

func (s *Serveur) mesA() *etatMesAthanor {
	s.mesAOnce.Do(func() {
		s.mesAEtat = &etatMesAthanor{cles: map[string]string{}, attentes: map[string]*AttenteLien{}, cartes: map[string]*CarteAthanor{}, csrf: map[string]string{}, enCours: map[string]bool{}}
	})
	return s.mesAEtat
}

// clientMesAthanor: the requests to the other Athanors (never following a redirect: a pairing reads it);
// transportMesAthanor carries the relay too (tests replace both).
var (
	transportMesAthanor http.RoundTripper = &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 90 * time.Second, MaxIdleConnsPerHost: 8}
	clientMesAthanor = &http.Client{Transport: transportMesAthanor, Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
)

// nomAthanor: this Athanor's name for the others: the app's name (Settings › Appearance), else its computer's.
func (s *Serveur) nomAthanor() string {
	s.mu.Lock()
	nom := strings.TrimSpace(s.config.NomApp)
	s.mu.Unlock()
	if nom != "" {
		return nom
	}
	h, _ := os.Hostname()
	return strings.TrimSpace("Athanor " + h)
}

// athanorsConnus: the ids of linked Athanors among these (each once, those still linked). cf held.
func athanorsConnus(cf Config, ids []string) []string {
	out := []string{}
	for _, l := range cf.MesAthanor {
		if slices.Contains(ids, l.ID) {
			out = append(out, l.ID)
		}
	}
	return out
}

// athanorsDonnes: a device's linked Athanors after a change made by one that holds permis: only those it holds
// change, the others stay as they were (one never gives nor takes back what it does not have). cf held.
func athanorsDonnes(cf Config, avant, voulus []string, permis func(string) bool) []string {
	garde := slices.DeleteFunc(slices.Clone(avant), permis)
	for _, id := range voulus {
		if permis(id) {
			garde = append(garde, id)
		}
	}
	return athanorsConnus(cf, garde)
}

// accesMesAthanor: the one that asks may use My Athanors, and the linked Athanors it may open (the window: all).
// The same right lets it in pairings: it allows new devices, and gives them at most what it has (a device with
// every linked Athanor is a master: no need of the computer any more).
func (s *Serveur) accesMesAthanor(appareil string) (bool, func(string) bool) {
	if appareil == "" {
		return true, func(string) bool { return true }
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.config.Distance.Appareils {
		if a.ID == appareil {
			ids := append([]string{}, a.Athanors...)
			return a.MesAthanor, func(id string) bool { return a.MesAthanor && slices.Contains(ids, id) }
		}
	}
	return false, func(string) bool { return false }
}

func (s *Serveur) athanorLie(id string) (AthanorLie, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.config.MesAthanor {
		if l.ID == id {
			return l, true
		}
	}
	return AthanorLie{}, false
}

// cleLien: this Athanor's device key on a linked one (the vault, locked = error; or memory).
func (s *Serveur) cleLien(l AthanorLie) (string, error) {
	if l.Coffre != "" && s.coffre != nil {
		return s.coffre.Valeur(l.Coffre)
	}
	m := s.mesA()
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.cles[l.ID]; c != "" {
		return c, nil
	}
	return "", errCoffreVerrouille
}

// resumeMoi: this Athanor for the others' cards.
func (s *Serveur) resumeMoi() ResumeAthanor {
	r := ResumeAthanor{Nom: s.nomAthanor(), Version: versionAthanor, Liste: []ProjetAthanor{}}
	for _, p := range s.vuesProjets("") {
		if p.Archive {
			continue
		}
		r.Projets++
		if p.Actif {
			r.Actifs++
		}
		r.Liste = append(r.Liste, ProjetAthanor{Nom: p.Nom, Actif: p.Actif, Phase: p.Phase, Arret: p.Arret, Jalon: p.Jalon, JalonTitre: p.JalonTitre,
			Faits: p.Faits, Jalons: p.Jalons, Besoin: p.Besoin, PourVous: p.PourVous - p.PourVousVus,
			Etape: p.Etape, Etapes: p.Etapes, EtapeFaits: p.EtapeFaits, EtapeJalons: p.EtapeJalons})
	}
	return r
}

// ----------------------------------------------------------------------------- pairing with another Athanor

var reChiffresLien = regexp.MustCompile(`\D`)

// lienAppairage: the pairing link of another Athanor (its QR code): its https address and single-use code.
func lienAppairage(brut string) (base, code string, err error) {
	u, e := url.Parse(strings.TrimSpace(brut))
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != routeAppairer || u.Query().Get("c") == "" {
		return "", "", erreurEntree("Paste the pairing link of the other Athanor (Remote › Pair a device), or scan its QR code.")
	}
	return "https://" + u.Host, u.Query().Get("c"), nil
}

// adresseAthanor: an address typed for a linked Athanor (its new one): https, its host only.
func adresseAthanor(brut string) (string, error) {
	u, e := url.Parse(strings.TrimSpace(brut))
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", erreurEntree("Paste the other Athanor's address (https://…), or its pairing link.")
	}
	return "https://" + u.Host, nil
}

// requeteLien: a request to another Athanor's remote access.
func requeteLien(methode, adresse string, corps io.Reader, cookie string, entetes ...string) (*http.Response, error) {
	req, err := http.NewRequest(methode, adresse, corps)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Athanor/"+versionAthanor)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	for i := 0; i+1 < len(entetes); i += 2 {
		req.Header.Set(entetes[i], entetes[i+1])
	}
	return clientMesAthanor.Do(req)
}

var errLienInjoignable = erreurEntree("The other Athanor does not answer at this address.")

// lierAthanor: pair with another Athanor as one of its devices: its link opens a request, the 6 digits of its screen
// send it to its owner; then this Athanor asks for the answer in the background (attendreLien). appareil: the
// device of this Athanor that asked ("" the window).
func (s *Serveur) lierAthanor(lien, chiffres, appareil string) (AttenteLien, error) {
	base, code, err := lienAppairage(lien)
	if err != nil {
		return AttenteLien{}, err
	}
	if chiffres = reChiffresLien.ReplaceAllString(chiffres, ""); len(chiffres) != 6 {
		return AttenteLien{}, erreurEntree("Type the 6 digits the other Athanor shows under its QR code.")
	}
	s.mu.Lock()
	deja := slices.ContainsFunc(s.config.MesAthanor, func(l AthanorLie) bool { return strings.EqualFold(l.URL, base) })
	s.mu.Unlock()
	if deja {
		return AttenteLien{}, erreurEntree("This Athanor is already in My Athanors.")
	}
	r, err := requeteLien("GET", base+routeAppairer+"?c="+url.QueryEscape(code), nil, "")
	if err != nil {
		return AttenteLien{}, errLienInjoignable
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
	r.Body.Close()
	dem := ""
	for _, c := range r.Cookies() {
		if c.Name == cookieAppairage {
			dem = c.Value
		}
	}
	if r.StatusCode != http.StatusOK || dem == "" {
		return AttenteLien{}, erreurRefusLien(r.StatusCode)
	}
	cookie := cookieAppairage + "=" + dem
	form := url.Values{"chiffres": {chiffres}, "nom": {s.nomAthanor()}, "sorte": {"athanor"}}
	r, err = requeteLien("POST", base+routeAppairer, strings.NewReader(form.Encode()), cookie, "Content-Type", "application/x-www-form-urlencoded", "Origin", base)
	if err != nil {
		return AttenteLien{}, errLienInjoignable
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	r.Body.Close()
	var rep struct {
		Etat  string `json:"etat"`
		Reste int    `json:"reste"`
	}
	_ = json.Unmarshal(b, &rep)
	a := &AttenteLien{ID: aleatoire(8), Hote: strings.TrimPrefix(base, "https://"), Etat: "attente", Depuis: time.Now().Format(time.RFC3339), appareil: appareil}
	switch {
	case r.StatusCode == http.StatusSeeOther: // an Athanor before 3.3.0: no owner's answer, the key at once
		for _, c := range r.Cookies() {
			if c.Name == cookieAppareil && c.Value != "" {
				if _, err := s.enregistrerLien(base, c.Value, appareil); err != nil {
					return AttenteLien{}, err
				}
				a.Etat = "fini"
				return *a, nil
			}
		}
		return AttenteLien{}, erreurRefusLien(r.StatusCode)
	case r.StatusCode == http.StatusUnauthorized:
		if rep.Reste > 0 {
			return AttenteLien{}, erreurEntreeArgs{"Wrong code: {0} attempt(s) left. The code changes every 20 seconds.", []string{strconv.Itoa(rep.Reste)}}
		}
		return AttenteLien{}, erreurEntree("Wrong code: type the 6 digits the other Athanor shows now.")
	case r.StatusCode != http.StatusOK || rep.Etat != "attente":
		return AttenteLien{}, erreurRefusLien(r.StatusCode)
	}
	m := s.mesA()
	m.mu.Lock()
	m.attentes[a.ID] = a
	m.mu.Unlock()
	go s.attendreLien(a, base, cookie)
	return *a, nil
}

func erreurRefusLien(code int) error {
	if code == http.StatusTooManyRequests {
		return erreurEntree("The other Athanor paused its pairing after too many tries: wait a few minutes.")
	}
	return erreurEntree("This link has expired or was already used: show a new QR code on the other Athanor.")
}

// attendreLien: ask the other Athanor every 2 seconds whether its owner allowed this one.
func (s *Serveur) attendreLien(a *AttenteLien, base, cookie string) {
	m := s.mesA()
	fin := func(etat, erreur string) {
		m.mu.Lock()
		a.Etat, a.Erreur = etat, erreur
		m.mu.Unlock()
	}
	limite := time.Now().Add(dureeAttenteLie)
	for time.Now().Before(limite) {
		time.Sleep(pasAttenteLie)
		m.mu.Lock()
		annule := a.annule
		m.mu.Unlock()
		if annule {
			return
		}
		r, err := requeteLien("GET", base+routeAppairer, nil, cookie)
		if err != nil {
			continue // a moment out of reach: asked again
		}
		var rep struct {
			Etat string `json:"etat"`
			Cle  string `json:"cle"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&rep)
		r.Body.Close()
		switch {
		case rep.Etat == "accepte" && rep.Cle != "":
			if _, err := s.enregistrerLien(base, rep.Cle, a.appareil); err != nil {
				fin("erreur", err.Error())
				return
			}
			fin("fini", "")
			return
		case rep.Etat == "refuse":
			fin("refuse", "")
			return
		case rep.Etat == "attente":
			continue
		default:
			fin("erreur", "This link has expired or was already used: show a new QR code on the other Athanor.")
			return
		}
	}
	fin("erreur", "No answer from the other Athanor's owner in time: scan its QR code again.")
}

// enregistrerLien: the other Athanor allowed this one: its key to the vault (or memory without a keystore), the link
// to the configuration. The device of this Athanor that asked may open it (it proved it stood at the other screen).
func (s *Serveur) enregistrerLien(base, cle, appareil string) (AthanorLie, error) {
	l := AthanorLie{ID: aleatoire(8), Nom: strings.TrimPrefix(base, "https://"), URL: base, Ajoute: time.Now().Format(time.RFC3339)}
	if s.coffre != nil {
		if e, err := s.coffre.Ajouter(EntreeCoffre{Nom: "athanor-lie-" + l.ID, Famille: "secret", Type: "jeton", Portee: "code",
			Note: "Key of this Athanor on " + l.Nom + " (My Athanors)"}, cle); err == nil {
			l.Coffre = e.ID
		}
	}
	m := s.mesA()
	if l.Coffre == "" {
		m.mu.Lock()
		m.cles[l.ID] = cle
		m.mu.Unlock()
	}
	s.mu.Lock()
	s.config.MesAthanor = append(s.config.MesAthanor, l)
	if appareil != "" {
		for i, x := range s.config.Distance.Appareils {
			if x.ID == appareil && !slices.Contains(x.Athanors, l.ID) {
				s.config.Distance.Appareils[i].Athanors = append(x.Athanors, l.ID)
			}
		}
	}
	err := ecrireConfig(s.config)
	if err != nil {
		s.config.MesAthanor = s.config.MesAthanor[:len(s.config.MesAthanor)-1]
	}
	s.mu.Unlock()
	if err != nil {
		if l.Coffre != "" {
			_ = s.coffre.Supprimer(l.Coffre)
		}
		return AthanorLie{}, err
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: "hub", Vers: "athanor:" + l.Nom, Action: "mes athanor: lien", Resultat: "accepté par l'autre ; clé " + map[bool]string{true: "au coffre", false: "en mémoire"}[l.Coffre != ""]})
	s.rafraichirCarteFond(l)
	return l, nil
}

// ----------------------------------------------------------------------------- the cards

var reMetaCSRF = regexp.MustCompile(`<meta name="csrf" content="([0-9a-f]+)">`)

// appelLien: a call to a linked Athanor's API as its device, with its secret header (read from its page, read again
// once when refused: it changes at each of its starts).
func (s *Serveur) appelLien(l AthanorLie, methode, chemin string) (*http.Response, error) {
	cle, err := s.cleLien(l)
	if err != nil {
		return nil, err
	}
	cookie := cookieAppareil + "=" + cle
	m := s.mesA()
	for essai := 0; essai < 2; essai++ {
		m.mu.Lock()
		csrf := m.csrf[l.ID]
		m.mu.Unlock()
		if csrf == "" {
			r, err := requeteLien("GET", l.URL+"/", nil, cookie)
			if err != nil {
				return nil, errLienInjoignable
			}
			b, _ := io.ReadAll(io.LimitReader(r.Body, 256<<10))
			r.Body.Close()
			if r.StatusCode == http.StatusUnauthorized || r.StatusCode == http.StatusForbidden {
				return nil, errLienRetire
			}
			if x := reMetaCSRF.FindSubmatch(b); x != nil {
				csrf = string(x[1])
				m.mu.Lock()
				m.csrf[l.ID] = csrf
				m.mu.Unlock()
			}
		}
		r, err := requeteLien(methode, l.URL+chemin, nil, cookie, "X-Athanor", csrf)
		if err != nil {
			return nil, errLienInjoignable
		}
		if r.StatusCode == http.StatusForbidden && essai == 0 {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 4<<10))
			r.Body.Close()
			if bytes.Contains(b, []byte("Request refused (origin)")) {
				m.mu.Lock()
				delete(m.csrf, l.ID)
				m.mu.Unlock()
				continue
			}
			r.Body = io.NopCloser(bytes.NewReader(b))
		}
		return r, nil
	}
	return nil, errLienRetire
}

var errLienRetire = erreurEntree("The other Athanor removed this one from its devices: remove it here, then pair it again.")

// rafraichirCarte: ask a linked Athanor for its card (its name, version, projects, and the Athanors it lets this one
// open), without making it ask its own (cartes=0: no chain of requests, no loop between two Athanors).
func (s *Serveur) rafraichirCarteFond(l AthanorLie) {
	m := s.mesA()
	m.fond.Add(1)
	go func() { defer m.fond.Done(); s.rafraichirCarte(l) }()
}

func (s *Serveur) rafraichirCarte(l AthanorLie) {
	m := s.mesA()
	m.mu.Lock()
	if m.enCours[l.ID] {
		m.mu.Unlock()
		return
	}
	m.enCours[l.ID] = true
	m.mu.Unlock()
	c := CarteAthanor{ID: l.ID, Nom: l.Nom, Enfants: []EnfantAthanor{}}
	verrouille := false
	r, err := s.appelLien(l, "GET", "/api/athanors?cartes=0")
	if err == nil {
		var v VueMesAthanor
		switch {
		case r.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&v) == nil:
			c.EnLigne, c.Lu, c.Version, c.Projets, c.Actifs, c.Detail = true, time.Now().Unix(), v.Moi.Version, v.Moi.Projets, v.Moi.Actifs, v.Moi.Liste
			if v.Moi.Nom != "" {
				c.Nom = v.Moi.Nom
			}
			for _, e := range v.Liste {
				c.Enfants = append(c.Enfants, EnfantAthanor{ID: e.ID, Nom: e.Nom, EnLigne: e.EnLigne})
			}
		case r.StatusCode == http.StatusNotFound: // an Athanor before 3.3.0: it answers, nothing more
			c.EnLigne, c.Lu = true, time.Now().Unix()
		case r.StatusCode == http.StatusUnauthorized && strings.Contains(lireCourt(r.Body), "Locked"):
			// opened all the same: its own screen asks for its password (paired, so 3.3.0 or later: relayable)
			c.EnLigne, c.Lu, c.Erreur, verrouille = true, time.Now().Unix(), "Locked: open it and type its password.", true
		case r.StatusCode == http.StatusUnauthorized:
			c.Erreur = errLienRetire.Error()
		default:
			c.Erreur = errLienInjoignable.Error()
		}
		r.Body.Close()
	} else if errors.Is(err, errCoffreVerrouille) {
		c.Erreur = "The vault is locked: unlock Athanor to open this one."
	} else {
		c.Erreur = err.Error()
	}
	c.Relayable = verrouille || c.Version != "" && !versionPlusRecente(versionRelais, c.Version)
	m.mu.Lock()
	if avant := m.cartes[l.ID]; avant != nil && !c.EnLigne && c.Erreur == errLienInjoignable.Error() {
		c.Version, c.Projets, c.Actifs, c.Detail, c.Enfants, c.Relayable, c.Lu = avant.Version, avant.Projets, avant.Actifs, avant.Detail, avant.Enfants, avant.Relayable, avant.Lu
	}
	m.cartes[l.ID] = &c
	delete(m.enCours, l.ID)
	m.mu.Unlock()
	if c.EnLigne && c.Nom != l.Nom { // its name, kept for when it is out of reach
		s.mu.Lock()
		for i := range s.config.MesAthanor {
			if s.config.MesAthanor[i].ID == l.ID {
				s.config.MesAthanor[i].Nom = c.Nom
			}
		}
		_ = ecrireConfig(s.config)
		s.mu.Unlock()
	}
}

func lireCourt(r io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(r, 4<<10))
	return string(b)
}

// cartesAthanor: the linked Athanors this one may open (permis), from their last answer; frais: those too old are
// asked again (in the background, or waited for a moment the first time).
func (s *Serveur) cartesAthanor(appareil string, permis func(string) bool, frais bool) []CarteAthanor {
	s.mu.Lock()
	liens := append([]AthanorLie{}, s.config.MesAthanor...)
	appareils := append([]Appareil{}, s.config.Distance.Appareils...)
	s.mu.Unlock()
	m := s.mesA()
	if frais {
		var premieres []string // never seen yet: waited for a moment (a refresh may be under way already)
		for _, l := range liens {
			if !permis(l.ID) {
				continue
			}
			m.mu.Lock()
			c := m.cartes[l.ID]
			m.mu.Unlock()
			if c == nil || time.Since(time.Unix(c.Lu, 0)) > fraicheurCarte {
				s.rafraichirCarteFond(l)
			}
			if c == nil {
				premieres = append(premieres, l.ID)
			}
		}
		for limite := time.Now().Add(attenteCarte); len(premieres) > 0 && time.Now().Before(limite); {
			time.Sleep(40 * time.Millisecond)
			m.mu.Lock()
			premieres = slices.DeleteFunc(premieres, func(id string) bool { return m.cartes[id] != nil })
			m.mu.Unlock()
		}
	}
	out := []CarteAthanor{}
	for _, l := range liens {
		if !permis(l.ID) {
			continue
		}
		m.mu.Lock()
		c := CarteAthanor{ID: l.ID, Nom: l.Nom, Enfants: []EnfantAthanor{}}
		if x := m.cartes[l.ID]; x != nil {
			c = *x
			c.Enfants = append([]EnfantAthanor{}, x.Enfants...)
		}
		m.mu.Unlock()
		c.EnLigne = c.EnLigne && time.Since(time.Unix(c.Lu, 0)) < enLigneCarte
		c.Integre = l.Integre
		if appareil == "" {
			c.URL = l.URL
		}
		if acces, _ := s.accesMesAthanor(appareil); acces { // who may open it: the window, or a device that has it
			for _, a := range appareils {
				c.Appareils = append(c.Appareils, AccesAppareil{ID: a.ID, Nom: a.Nom, Athanor: a.Athanor, Ok: a.MesAthanor && slices.Contains(a.Athanors, l.ID)})
			}
		}
		out = append(out, c)
	}
	return out
}

// ----------------------------------------------------------------------------- API

// apiAthanors: GET /api/athanors: this Athanor (for another one's card), and what My Athanors shows the one that
// asks: the window everything, a device the linked Athanors it may open (and none without access to My Athanors).
// cartes=0: from the cards already known only (another Athanor asks: never a chain of requests).
func (s *Serveur) apiAthanors(w http.ResponseWriter, r *http.Request) {
	appareil := appareilDe(r)
	acces, permis := s.accesMesAthanor(appareil)
	v := VueMesAthanor{Moi: s.resumeMoi(), Acces: acces, Gerer: appareil == "", Partager: acces, Liste: []CarteAthanor{}, Attentes: []AttenteLien{}}
	if acces {
		v.Liste = s.cartesAthanor(appareil, permis, r.URL.Query().Get("cartes") != "0")
		m := s.mesA()
		m.mu.Lock()
		for id, a := range m.attentes {
			if a.Etat == "fini" || a.annule {
				delete(m.attentes, id)
				continue
			}
			if appareil == "" || a.appareil == appareil {
				v.Attentes = append(v.Attentes, *a)
			}
		}
		m.mu.Unlock()
		slices.SortFunc(v.Attentes, func(a, b AttenteLien) int { return strings.Compare(a.Depuis, b.Depuis) })
	}
	s.ecrireJSON(w, v)
}

// apiAthanorsLier: POST /api/athanors {lien, chiffres}: pair with another Athanor (the window, or a device allowed
// to use My Athanors).
func (s *Serveur) apiAthanorsLier(w http.ResponseWriter, r *http.Request) {
	appareil := appareilDe(r)
	if acces, _ := s.accesMesAthanor(appareil); !acces {
		s.erreur(w, http.StatusForbidden, "Not available from a remote device")
		return
	}
	var c struct {
		Lien     string `json:"lien"`
		Chiffres string `json:"chiffres"`
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	a, err := s.lierAthanor(c.Lien, c.Chiffres, appareil)
	if err != nil {
		var ea erreurEntreeArgs
		if errors.As(err, &ea) {
			s.erreurArgs(w, http.StatusBadRequest, ea.cle, ea.args...)
			return
		}
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	s.ecrireJSON(w, a)
}

// apiAthanorModifier: POST /api/athanors/{id} {url?, appareils?}: its new address (a quick tunnel changes at each
// start of its computer: the key stays good), which of this Athanor's devices may open it; DELETE: removed (its key
// too, and this Athanor asks it to forget its device). The window; a device with My Athanors only who may open the
// linked Athanors it has (interditDistance refuses it the rest).
func (s *Serveur) apiAthanorModifier(w http.ResponseWriter, r *http.Request) {
	l, ok := s.athanorLie(r.PathValue("id"))
	if !ok {
		s.erreur(w, http.StatusNotFound, "Unknown")
		return
	}
	if appareil := appareilDe(r); appareil != "" {
		if _, permis := s.accesMesAthanor(appareil); r.Method != http.MethodPost || !permis(l.ID) {
			s.erreur(w, http.StatusForbidden, "Not available from a remote device")
			return
		}
	}
	m := s.mesA()
	if r.Method == http.MethodDelete {
		if cle, err := s.cleLien(l); err == nil { // the other one forgets this device (best effort: it may be out of reach)
			id, _, _ := strings.Cut(cle, ".")
			if r, err := s.appelLien(l, "DELETE", "/api/distance/appareils/"+url.PathEscape(id)); err == nil {
				r.Body.Close()
			}
		}
		s.mu.Lock()
		s.config.MesAthanor = slices.DeleteFunc(s.config.MesAthanor, func(x AthanorLie) bool { return x.ID == l.ID })
		for i, a := range s.config.Distance.Appareils {
			s.config.Distance.Appareils[i].Athanors = slices.DeleteFunc(slices.Clone(a.Athanors), func(x string) bool { return x == l.ID })
		}
		err := ecrireConfig(s.config)
		s.mu.Unlock()
		if err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		if l.Coffre != "" && s.coffre != nil {
			_ = s.coffre.Supprimer(l.Coffre)
		}
		m.mu.Lock()
		delete(m.cles, l.ID)
		delete(m.cartes, l.ID)
		delete(m.csrf, l.ID)
		m.mu.Unlock()
		s.ecrireAudit(LigneAudit{Type: "evenement", De: "hub", Vers: "athanor:" + l.Nom, Action: "mes athanor: retiré", Resultat: "ok"})
		s.apiAthanors(w, r)
		return
	}
	var c struct {
		URL       *string   `json:"url"`
		Appareils *[]string `json:"appareils"`
		Integre   *bool     `json:"integre"`
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	if c.URL != nil && appareilDe(r) != "" { // its address: the computer only
		s.erreur(w, http.StatusForbidden, "Not available from a remote device")
		return
	}
	var adresse string
	if c.URL != nil {
		a, err := adresseAthanor(*c.URL)
		if err != nil {
			s.erreur(w, http.StatusBadRequest, err.Error())
			return
		}
		adresse = a
	}
	s.mu.Lock()
	for i := range s.config.MesAthanor {
		if s.config.MesAthanor[i].ID == l.ID && adresse != "" {
			s.config.MesAthanor[i].URL = adresse
		}
		if s.config.MesAthanor[i].ID == l.ID && c.Integre != nil {
			s.config.MesAthanor[i].Integre = *c.Integre
		}
	}
	if c.Appareils != nil {
		for i, a := range s.config.Distance.Appareils {
			ok, avant := slices.Contains(*c.Appareils, a.ID), slices.Contains(a.Athanors, l.ID)
			switch {
			case ok && !avant:
				s.config.Distance.Appareils[i].Athanors = append(slices.Clone(a.Athanors), l.ID)
				s.config.Distance.Appareils[i].MesAthanor = true // ticked here: My Athanors opens for it
			case !ok && avant:
				s.config.Distance.Appareils[i].Athanors = slices.DeleteFunc(slices.Clone(a.Athanors), func(x string) bool { return x == l.ID })
			}
		}
	}
	err := ecrireConfig(s.config)
	s.mu.Unlock()
	if err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	if adresse != "" {
		m.mu.Lock()
		delete(m.csrf, l.ID)
		delete(m.cartes, l.ID)
		m.mu.Unlock()
	}
	s.apiAthanors(w, r)
}

// apiAthanorAttente: DELETE /api/athanors/attentes/{id}: a pairing under way given up (the window only).
func (s *Serveur) apiAthanorAttente(w http.ResponseWriter, r *http.Request) {
	m := s.mesA()
	m.mu.Lock()
	if a := m.attentes[r.PathValue("id")]; a != nil {
		a.annule = true
		delete(m.attentes, a.ID)
	}
	m.mu.Unlock()
	s.apiAthanors(w, r)
}

// ----------------------------------------------------------------------------- the relay

// relaisAthanor: /athanors/<id>/… : the linked Athanor's interface and API, asked as its device with this Athanor's
// key, for this Athanor's window or one of its devices allowed to open it. Its cookies never reach the browser; its
// redirects keep the prefix.
func (s *Serveur) relaisAthanor(w http.ResponseWriter, r *http.Request) {
	reste := strings.TrimPrefix(r.URL.EscapedPath(), prefixeRelais)
	id, chemin, avecChemin := strings.Cut(reste, "/")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	if !avecChemin {
		http.Redirect(w, r, prefixeRelais+id+"/", http.StatusSeeOther)
		return
	}
	appareil := appareilDe(r)
	_, permis := s.accesMesAthanor(appareil)
	l, connu := s.athanorLie(id)
	if !s.accesValide(r) || !memeOrigine(r) || s.verrouillePour(r) || !permis(id) || !connu {
		s.refusRelais(w, r)
		return
	}
	cle, err := s.cleLien(l)
	if err != nil {
		s.pageRelais(w, r, "The vault is locked: unlock Athanor to open this one.")
		return
	}
	cible, err := url.Parse(l.URL)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	brut, _ := url.PathUnescape("/" + chemin)
	p := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(cible)
			pr.Out.URL.Path, pr.Out.URL.RawPath = brut, "/"+chemin
			pr.Out.Host = cible.Host
			for k := range pr.Out.Header {
				if strings.HasPrefix(strings.ToLower(k), "cf-") || k == "Cookie" || k == "Referer" || k == "Forwarded" || strings.HasPrefix(k, "X-Forwarded") {
					pr.Out.Header.Del(k)
				}
			}
			pr.Out.Header.Set("Cookie", cookieAppareil+"="+cle)
			if pr.In.Header.Get("Origin") != "" {
				pr.Out.Header.Set("Origin", "https://"+cible.Host)
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			resp.Header.Del("Strict-Transport-Security")
			if loc := resp.Header.Get("Location"); strings.HasPrefix(loc, "/") && !strings.HasPrefix(loc, "//") {
				resp.Header.Set("Location", prefixeRelais+id+loc)
			}
			return nil
		},
		Transport:     transportMesAthanor,
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if navigation(r) {
				s.pageRelais(w, r, errLienInjoignable.Error())
				return
			}
			panic(http.ErrAbortHandler) // the page's request fails as when Athanor itself is out of reach (its notice)
		},
	}
	p.ServeHTTP(w, r)
}

// navigation: the browser opens a page (not the interface's own request).
func navigation(r *http.Request) bool {
	if m := r.Header.Get("Sec-Fetch-Mode"); m != "" {
		return m == "navigate"
	}
	return r.Method == http.MethodGet && r.Header.Get("X-Athanor") == "" && strings.Contains(r.Header.Get("Accept"), "text/html")
}

// refusRelais: not (or no longer) allowed: a page goes back to this Athanor's own interface; the interface's request
// is refused as a stale page's, which reloads itself and lands there (app.js: rechargerApresRedemarrage).
func (s *Serveur) refusRelais(w http.ResponseWriter, r *http.Request) {
	if navigation(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.erreur(w, http.StatusForbidden, "Request refused (origin)")
}

// pageRelais: a linked Athanor cannot be opened now: a page that says why, with a way back.
func (s *Serveur) pageRelais(w http.ResponseWriter, r *http.Request, cle string) {
	if !navigation(r) {
		s.erreur(w, http.StatusFailedDependency, cle)
		return
	}
	s.mu.Lock()
	langue := s.config.Langue
	s.mu.Unlock()
	t := textesRelaisAthanor[langue]
	if t[0] == "" {
		langue, t = "en", textesRelaisAthanor["en"]
	}
	texte := t[2]
	if strings.HasPrefix(cle, "The vault") {
		texte = t[3]
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	w.WriteHeader(http.StatusFailedDependency) // under 502: the paired device's service worker shows it as it is
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="%s"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Athanor</title>
<body style="margin:0;font:17px/1.5 system-ui,sans-serif;background:#14181f;color:#e6e8eb;display:flex;min-height:100vh;align-items:center;justify-content:center">
<div style="max-width:440px;padding:28px"><div style="font-size:40px">🛰️</div><h1 style="font-size:22px;margin:8px 0 12px">%s</h1><p style="color:#9aa4b1">%s</p>
<p style="display:flex;gap:10px;flex-wrap:wrap;margin-top:20px"><a href="../../#athanors" style="padding:12px 16px;border-radius:10px;background:#3fc6a5;color:#08221b;text-decoration:none;font-weight:600">%s</a>
<a href="" style="padding:12px 16px;border-radius:10px;border:1px solid #2d3a49;color:#e6e8eb;text-decoration:none">%s</a></p></div>`,
		html.EscapeString(langue), html.EscapeString(t[0]), html.EscapeString(texte), html.EscapeString(t[1]), html.EscapeString(t[4]))
}

// textesRelaisAthanor: title, back, out of reach, vault locked, try again.
var textesRelaisAthanor = map[string][5]string{
	"en": {"This Athanor cannot be opened", "Back to My Athanors", "It does not answer: its computer is off or asleep, Athanor is stopped there, or its address changed (a quick tunnel changes at each start of its computer: set its new address in My Athanors).", "This Athanor's vault is locked: unlock it, then open this one again.", "Try again"},
	"fr": {"Cet Athanor ne peut pas être ouvert", "Retour à Mes Athanor", "Il ne répond pas : son ordinateur est éteint ou en veille, Athanor y est arrêté, ou son adresse a changé (un tunnel rapide change à chaque démarrage de son ordinateur : indiquez sa nouvelle adresse dans Mes Athanor).", "Le coffre de cet Athanor est verrouillé : déverrouillez-le, puis ouvrez de nouveau celui-ci.", "Réessayer"},
	"es": {"Este Athanor no se puede abrir", "Volver a Mis Athanor", "No responde: su ordenador está apagado o en reposo, Athanor está detenido allí, o su dirección cambió (un túnel rápido cambia en cada arranque de su ordenador: indique su nueva dirección en Mis Athanor).", "El cofre de este Athanor está bloqueado: desbloquéelo y vuelva a abrir este.", "Reintentar"},
	"de": {"Dieser Athanor lässt sich nicht öffnen", "Zurück zu Meine Athanors", "Er antwortet nicht: Sein Computer ist aus oder im Ruhezustand, Athanor ist dort beendet, oder seine Adresse hat sich geändert (ein Schnelltunnel ändert sich bei jedem Start seines Computers: Geben Sie seine neue Adresse unter Meine Athanors an).", "Der Tresor dieses Athanor ist gesperrt: Entsperren Sie ihn und öffnen Sie diesen dann erneut.", "Erneut versuchen"},
	"it": {"Questo Athanor non si può aprire", "Torna a I miei Athanor", "Non risponde: il suo computer è spento o in sospensione, Athanor è fermo lì, o il suo indirizzo è cambiato (un tunnel rapido cambia a ogni avvio del suo computer: indica il nuovo indirizzo in I miei Athanor).", "La cassaforte di questo Athanor è bloccata: sbloccala, poi apri di nuovo questo.", "Riprova"},
	"pt": {"Este Athanor não pode ser aberto", "Voltar a Os meus Athanor", "Não responde: o computador dele está desligado ou em suspensão, o Athanor está parado lá, ou o endereço mudou (um túnel rápido muda a cada arranque do computador: indique o novo endereço em Os meus Athanor).", "O cofre deste Athanor está bloqueado: desbloqueie-o e volte a abrir este.", "Tentar de novo"},
}
