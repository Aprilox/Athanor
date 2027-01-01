package main

// Remote access (Settings › Remote): Athanor from a phone or another computer, anywhere, through a
// Cloudflare tunnel (distance_tunnel.go).
//
// A second server listens on 127.0.0.1 only; cloudflared alone reaches it and carries it to a public
// https address. Nothing goes through without a trusted device's key:
//   - pairing: Athanor's window shows a link and its QR code holding a single-use code (random, 2 minutes,
//     renewed by itself). The device that opens it is then asked for 6 digits the window shows under the
//     mouse only, renewed every 20 seconds (distance_appairage.go): a photo of the QR code is not enough,
//     one must be in front of the computer. Then the window asks its owner to allow it (its name, its access to
//     My Athanors: athanors.go), and only then does the device get its own key (a cookie); the configuration
//     only keeps a hash of it.
//   - every request: the key of a device still in the list (✕ in Settings removes it: its next request is
//     refused), the address of the tunnel in Host, and the interface's secret header as in the window.
//   - from a device: everything the window does, but the secrets, the remote access itself, the password
//     and the folders opened on the computer. With a password, each device unlocks on its own.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html"
	"net"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"
)

const (
	cookieAppareil  = "athanor_appareil"
	dureeCodeDist   = 2 * time.Minute
	enLigneDist     = 20 * time.Second // a device's page asks for the state every 1.5 s
	echecsMaxDist   = 20               // wrong pairing codes in 10 minutes before pairing pauses
	routeAppairer   = "/appairer"
	nomCleAppareil  = "appareil"
	ecritureVuDist  = time.Minute // a device's "last seen" is saved at most this often
	longueurCleDist = 32
)

// Appareil: a trusted device (its key is never saved, only its hash).
type Appareil struct {
	ID     string `json:"id"`
	Nom    string `json:"nom"`
	Hash   string `json:"hash"`
	Ajoute string `json:"ajoute"`
	VuLe   string `json:"vu_le,omitempty"`
	Lieu   string `json:"lieu,omitempty"` // the address it was last seen from (Cloudflare's CF-Connecting-IP)
	// its notifications, when it switched them on (distance_push.go)
	Push *AbonnementPush `json:"push,omitempty"`
	// another Athanor (athanors.go: My Athanors) rather than a browser
	Athanor bool `json:"athanor,omitempty"`
	// My Athanors from this device: the page and adding to it (MesAthanor), and the linked Athanors it may open
	// (Athanors, ids of Config.MesAthanor): none by default, an Athanor linked later is never given by itself
	MesAthanor bool     `json:"mes_athanor,omitempty"`
	Athanors   []string `json:"athanors,omitempty"`
}

type DistanceConfig struct {
	Actif     bool       `json:"actif,omitempty"`
	Port      int        `json:"port,omitempty"` // the local port cloudflared reaches (kept: the tunnel survives restarts)
	Appareils []Appareil `json:"appareils,omitempty"`
	// your own domain (distance_domaine.go): the host name and its Cloudflare tunnel ("" = quick tunnel)
	Domaine  string `json:"domaine,omitempty"`
	TunnelID string `json:"tunnel_id,omitempty"`
	// Athanor's key for the push services (distance_push.go: notifications on the devices)
	Vapid string `json:"vapid,omitempty"`
	// Terminal: the Servers terminal and SFTP allowed from a paired device (off by default: a shell is the strongest right)
	Terminal bool `json:"terminal,omitempty"`
	// Assistant: the home conversation written from a paired device (its powers, its folders, its cards); Missions:
	// a mission created, changed, launched or stopped from one. Off by default, as Terminal (Remote › Permissions)
	Assistant bool `json:"assistant,omitempty"`
	Missions  bool `json:"missions,omitempty"`
}

// permissionsDistance: what the owner allows from paired devices beyond reading (Remote › Permissions)
type PermissionsDistance struct {
	Terminal  bool `json:"terminal"`
	Assistant bool `json:"assistant"`
	Missions  bool `json:"missions"`
}

func (s *Serveur) permissionsDistance() PermissionsDistance {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.config.Distance
	return PermissionsDistance{Terminal: d.Terminal, Assistant: d.Assistant, Missions: d.Missions}
}

// permisDistance: a hub route refused to devices by default that the owner allowed in Remote › Permissions
func (s *Serveur) permisDistance(r *http.Request) bool {
	p, m := s.permissionsDistance(), r.URL.Path
	switch {
	case routeShellDistance(m):
		return p.Terminal
	case m == "/api/hub/chat", strings.HasPrefix(m, "/api/hub/chat/"):
		return p.Assistant
	case m == "/api/missions", strings.HasPrefix(m, "/api/missions/"):
		return p.Missions
	}
	return false
}

type cleContexte string

// distance: the remote access's live state (its own lock, never held with s.mu).
type distance struct {
	mu            sync.Mutex
	code          string
	codeFin       time.Time
	vu            map[string]time.Time
	lieu          map[string]string
	deverrouilles map[string]bool // devices unlocked with the password
	echecs        []time.Time
	ecritVu       time.Time
	ecoute        net.Listener
	srv           *http.Server
	tunnel        etatTunnel
	arretTunnel   chan struct{}
	// the second step of a pairing (distance_appairage.go): the 6 digits shown on the computer, the
	// previous ones, and the devices that scanned the QR code and still have to type them
	chiffres, chiffresAvant       string
	chiffresFin, chiffresAvantFin time.Time
	demandes                      map[string]*demandeAppairage
	essaisMdp                     map[string]int            // wrong passwords per device (serveur.go)
	sansCle                       map[string]*compteSansCle // requests without a key per address (distance_limite.go)
	domaine                       etatDomaine               // the setup of your own domain (distance_domaine.go)
}

func (s *Serveur) dist() *distance {
	s.distOnce.Do(func() {
		s.distEtat = &distance{vu: map[string]time.Time{}, lieu: map[string]string{}, deverrouilles: map[string]bool{}, demandes: map[string]*demandeAppairage{}, essaisMdp: map[string]int{}, sansCle: map[string]*compteSansCle{}}
	})
	return s.distEtat
}

func hacherCle(cle string) string {
	h := sha256.Sum256([]byte(cle))
	return hex.EncodeToString(h[:])
}

// appareilDe: the device a request comes from (its id, "" for Athanor's own window).
func appareilDe(r *http.Request) string {
	id, _ := r.Context().Value(cleContexte(nomCleAppareil)).(string)
	return id
}

// appareilValide: the device whose key the cookie holds, still trusted ("" otherwise).
func (s *Serveur) appareilValide(r *http.Request) string {
	c, err := r.Cookie(cookieAppareil)
	if err != nil {
		return ""
	}
	id, cle, ok := strings.Cut(c.Value, ".")
	if !ok || id == "" || len(cle) != 2*longueurCleDist {
		return ""
	}
	h := hacherCle(cle)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.config.Distance.Appareils {
		if a.ID == id && egal(a.Hash, h) {
			return id
		}
	}
	return ""
}

// codeAppairage: the current single-use pairing code and its end (a new one once used or past 2 minutes).
func (s *Serveur) codeAppairage() (string, time.Time) {
	d := s.dist()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.code == "" || time.Now().After(d.codeFin) {
		d.code, d.codeFin = aleatoire(24), time.Now().Add(dureeCodeDist)
	}
	return d.code, d.codeFin
}

// consommerCode: the code is right (once: the next pairing needs the new one).
func (s *Serveur) consommerCode(c string) bool {
	d := s.dist()
	d.mu.Lock()
	defer d.mu.Unlock()
	maintenant := time.Now()
	recents := d.echecs[:0]
	for _, t := range d.echecs {
		if maintenant.Sub(t) < 10*time.Minute {
			recents = append(recents, t)
		}
	}
	d.echecs = recents
	if len(d.echecs) >= echecsMaxDist {
		return false
	}
	if d.code != "" && maintenant.Before(d.codeFin) && c != "" && egal(c, d.code) {
		d.code = ""
		return true
	}
	d.echecs = append(d.echecs, maintenant)
	return false
}

// nomAppareil: "iPhone · Safari" from the browser's description.
func nomAppareil(ua string) string {
	sys := "Device"
	for _, x := range []struct{ motif, nom string }{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"CrOS", "Chromebook"},
		{"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"},
	} {
		if strings.Contains(ua, x.motif) {
			sys = x.nom
			break
		}
	}
	nav := ""
	for _, x := range []struct{ motif, nom string }{
		{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser", "Samsung Internet"}, {"Firefox", "Firefox"},
		{"FxiOS", "Firefox"}, {"CriOS", "Chrome"}, {"Chrome", "Chrome"}, {"Safari", "Safari"},
	} {
		if strings.Contains(ua, x.motif) {
			nav = x.nom
			break
		}
	}
	if nav == "" {
		return sys
	}
	return sys + " · " + nav
}

// nouvelAppareil: the owner allowed a pairing (distance_appairage.go): the device is trusted, its key ("id.key", the
// device's cookie) is returned once and never kept.
func (s *Serveur) nouvelAppareil(dem *demandeAppairage, nom string, mesAthanor bool, athanors []string) (Appareil, string, error) {
	cle := aleatoire(longueurCleDist)
	a := Appareil{ID: aleatoire(6), Nom: nom, Hash: hacherCle(cle), Ajoute: time.Now().Format(time.RFC3339), VuLe: time.Now().Format(time.RFC3339), Lieu: dem.lieu,
		Athanor: dem.athanor, MesAthanor: mesAthanor}
	s.mu.Lock()
	a.Athanors = athanorsConnus(s.config, athanors)
	s.config.Distance.Appareils = append(s.config.Distance.Appareils, a)
	err := ecrireConfig(s.config)
	if err != nil {
		s.config.Distance.Appareils = s.config.Distance.Appareils[:len(s.config.Distance.Appareils)-1]
	}
	langue := s.config.Langue
	s.mu.Unlock()
	if err != nil {
		return Appareil{}, "", err
	}
	d := s.dist()
	d.mu.Lock()
	d.vu[a.ID], d.lieu[a.ID] = time.Now(), a.Lieu
	d.mu.Unlock()
	titre, texte := texteNouvelAppareil(langue, a.Nom)
	go notifier(titre, texte)
	return a, a.ID + "." + cle, nil
}

// nomAppareilValide: a device's name as typed (trimmed, 40 characters, no control character); "" when empty.
func nomAppareilValide(nom string) string {
	nom = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, nom))
	if len([]rune(nom)) > 40 {
		nom = strings.TrimSpace(string([]rune(nom)[:40]))
	}
	return nom
}

func lieuRequete(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get("Cf-Connecting-Ip")); ip != "" && len(ip) <= 64 {
		return ip
	}
	return ""
}

// vuDistance: the device asked something now (shown as connected; saved at most once a minute).
func (s *Serveur) vuDistance(id string, r *http.Request) {
	d := s.dist()
	d.mu.Lock()
	d.vu[id] = time.Now()
	if l := lieuRequete(r); l != "" {
		d.lieu[id] = l
	}
	ecrire := time.Since(d.ecritVu) >= ecritureVuDist
	if ecrire {
		d.ecritVu = time.Now()
	}
	vu, lieu := map[string]time.Time{}, map[string]string{}
	for k, v := range d.vu {
		vu[k] = v
	}
	for k, v := range d.lieu {
		lieu[k] = v
	}
	d.mu.Unlock()
	if ecrire {
		s.mu.Lock()
		for i, a := range s.config.Distance.Appareils {
			if t, ok := vu[a.ID]; ok {
				s.config.Distance.Appareils[i].VuLe = t.Format(time.RFC3339)
			}
			if l := lieu[a.ID]; l != "" {
				s.config.Distance.Appareils[i].Lieu = l
			}
		}
		_ = ecrireConfig(s.config)
		s.mu.Unlock()
	}
}

// fichiersPublicsDistance: what a browser fetches without its cookies (adding Athanor to the home screen)
var fichiersPublicsDistance = map[string]bool{"/manifest.webmanifest": true, "/icone-app.png": true, "/icone-180.png": true, "/icone-512.png": true, "/logo.svg": true, "/badge-96.png": true}

// interditDistance: what a device never does (Athanor's window only). Of the Remote page, a device reads
// the state and the trusted devices (never the pairing link, its QR code nor its digits: vueDistanceDe),
// renames and removes devices; the switch and the domain stay the window's.
func interditDistance(r *http.Request) bool {
	p := r.URL.Path
	switch {
	case p == "/api/distance" && r.Method == http.MethodGet, strings.HasPrefix(p, "/api/distance/appareils/"),
		strings.HasPrefix(p, "/api/distance/demandes/"): // a pairing answered by a device with My Athanors (apiDistanceDemande)
		return false
	case strings.HasPrefix(p, "/api/distance"), strings.HasPrefix(p, "/api/instance"),
		p == "/api/ouvrir", p == "/api/quitter", strings.HasPrefix(p, "/api/mcp"), // the hub's MCP and its pairing: local only
		p == "/api/clients", p == "/api/annonce", // MCP clients, this PC's announcement: the computer only
		strings.HasPrefix(p, "/api/athanors/") && (r.Method != http.MethodPost || strings.HasPrefix(p, "/api/athanors/attentes/")): // My Athanors: a linked one removed (who may open it: apiAthanorModifier)
		return true
	case p == "/api/secrets": // Show secrets: the window of the computer only
		return true
	case p == "/api/raccourci" && r.Method != http.MethodGet: // files of the computer: its window only
		return true
	case p == "/api/extensions/corrections/appliquer": // writes into a folder of the computer
		return true
	case p == "/api/options/rappels-natif": // native mode's reminders: the computer only (the password and the auto-lock: with the password retyped, mdpAppareil)
		return true
	case p == "/api/sante/agent-serveurs": // B63: Docker, the vault and a real session, forced without the password
		return true
	case strings.HasPrefix(p, "/api/projets/") && (strings.HasSuffix(p, "/environnements") || strings.HasSuffix(p, "/deploiement") || strings.HasSuffix(p, "/preparer-deploiement")) && r.Method != http.MethodGet:
		return true // a project's environments: read from a device, changed at the computer only
	case strings.HasPrefix(p, "/api/projets/") && strings.HasSuffix(p, "/cle-deploiement") && r.Method != http.MethodGet:
		return true // B68: a vault key registered on GitHub with this PC's connection
	}
	return false
}

// prefixesHub: the hub's routes, closed to devices by default (an allowlist, unlike interditDistance):
// a new route under these prefixes stays refused from a device until it is added to autorisesDistance.
var prefixesHub = []string{"/api/hub", "/api/machine", "/api/coffre", "/api/acces", "/api/serveurs", "/api/missions", "/api/mentions"}

// autorisesDistance: "METHOD path" of the hub a device may call (reading only, never a secret value).
var autorisesDistance = map[string]bool{"GET /api/hub": true, "GET /api/machine": true, "GET /api/coffre": true, "GET /api/acces": true,
	"GET /api/coffre/categories": true,                                       // M287: the names of the owner's categories (made, renamed, removed on the PC)
	"GET /api/hub/audit":         true, "POST /api/hub/audit/verifier": true, // the audit log: read and checked, never written
	"GET /api/hub/approbations": true, "POST /api/hub/approbations": true, // P7: the owner decides from the phone
	"POST /api/hub/urgence": true,                                 // the emergency stop, from the phone too
	"GET /api/hub/chat":     true,                                 // M199: the home conversation, read only (sent, powers, folders, cards: the computer only)
	"GET /api/serveurs":     true, "GET /api/serveurs/{id}": true, // the inventory and a server's sheet, read only
	"GET /api/serveurs/{id}/machine":           true,                                                                                                         // its load, live
	"GET /api/serveurs/{id}/taches":            true,                                                                                                         // a server's tasks, read only (plans are decided by the approval card)
	"GET /api/serveurs/{id}/travaux/{travail}": true,                                                                                                         // what runs on a compute server, live
	"GET /api/missions":                        true, "GET /api/missions/{id}": true, "GET /api/missions/{id}/chat": true, "DELETE /api/missions/{id}": true, // the old missions: read, deleted as an approval is decided (an unlocked device)
	"GET /api/mentions": true} // the @ list of the home bar: names and types, never a value

var reTravailDistance = regexp.MustCompile(`^/api/serveurs/[0-9a-f]{1,32}/travaux/[0-9a-f]{12}$`)

// refuseHubDistance: a hub route that is not in autorisesDistance (plain prefix: "/api/hubx" is refused too).
func refuseHubDistance(r *http.Request) bool {
	for _, p := range prefixesHub {
		if strings.HasPrefix(r.URL.Path, p) {
			chemin := r.URL.Path
			if id, ok := strings.CutPrefix(chemin, "/api/missions/"); ok && id != "" && !strings.Contains(id, "/") {
				chemin = "/api/missions/{id}"
			} else if id, ok := strings.CutPrefix(chemin, "/api/serveurs/"); ok && id != "" && !strings.Contains(id, "/") {
				chemin = "/api/serveurs/{id}"
			} else if id, ok := strings.CutSuffix(id, "/taches"); ok && id != "" && !strings.Contains(id, "/") {
				chemin = "/api/serveurs/{id}/taches"
			} else if id, ok := strings.CutSuffix(id, "/machine"); ok && id != "" && !strings.Contains(id, "/") {
				chemin = "/api/serveurs/{id}/machine"
			} else if reTravailDistance.MatchString(chemin) {
				chemin = "/api/serveurs/{id}/travaux/{travail}"
			}
			return !autorisesDistance[r.Method+" "+chemin]
		}
	}
	return false
}

// gestionDistance: the server the tunnel reaches (the same interface and API, for trusted devices only).
func (s *Serveur) gestionDistance(mux http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hote := s.hoteTunnel()
		if hote == "" || !strings.EqualFold(r.Host, hote) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		id := s.appareilValide(r)
		if id == "" { // without a key: counted per address (distance_limite.go)
			if ok, attente := s.autoriserSansCle(r); !ok {
				refuserTrop(w, attente)
				return
			}
		}
		if r.URL.Path == routeAppairer {
			// its form names where it comes from (with "no-referrer", browsers send "Origin: null")
			w.Header().Set("Referrer-Policy", "same-origin")
			s.appairer(w, r)
			return
		}
		if id == "" && fichiersPublicsDistance[r.URL.Path] {
			mux.ServeHTTP(w, r) // the icon and the description of the app to add to the home screen: no secret
			return
		}
		if id == "" {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				s.erreur(w, http.StatusUnauthorized, "Not paired")
				return
			}
			s.pageDistance(w, http.StatusUnauthorized, "inconnu")
			return
		}
		if interditDistance(r) || refuseHubDistance(r) && !s.permisDistance(r) {
			s.erreur(w, http.StatusForbidden, "Not available from a remote device")
			return
		}
		s.vuDistance(id, r)
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), cleContexte(nomCleAppareil), id)))
	})
}

// pageDistance: what a device sees without its key (link expired, device removed), in Athanor's language.
func (s *Serveur) pageDistance(w http.ResponseWriter, code int, quoi string) {
	s.mu.Lock()
	langue := s.config.Langue
	s.mu.Unlock()
	textes := map[string][2]string{
		"en": {"This link has expired or was already used. On your computer, open Athanor › Remote and scan the QR code again.", "This device is not paired with Athanor (or no longer is). On your computer, open Athanor › Remote and scan the QR code."},
		"fr": {"Ce lien a expiré ou a déjà servi. Sur votre ordinateur, ouvrez Athanor › À distance et scannez à nouveau le QR code.", "Cet appareil n'est pas (ou plus) appairé avec Athanor. Sur votre ordinateur, ouvrez Athanor › À distance et scannez le QR code."},
		"es": {"Este enlace ha caducado o ya se usó. En su ordenador, abra Athanor › A distancia y vuelva a escanear el código QR.", "Este dispositivo no está (o ya no está) vinculado con Athanor. En su ordenador, abra Athanor › A distancia y escanee el código QR."},
		"de": {"Dieser Link ist abgelaufen oder wurde schon benutzt. Öffnen Sie auf Ihrem Computer Athanor › Fernzugriff und scannen Sie den QR-Code erneut.", "Dieses Gerät ist nicht (mehr) mit Athanor gekoppelt. Öffnen Sie auf Ihrem Computer Athanor › Fernzugriff und scannen Sie den QR-Code."},
		"it": {"Questo link è scaduto o è già stato usato. Sul computer apri Athanor › A distanza e scansiona di nuovo il codice QR.", "Questo dispositivo non è (più) associato ad Athanor. Sul computer apri Athanor › A distanza e scansiona il codice QR."},
		"pt": {"Esta ligação expirou ou já foi usada. No computador, abra o Athanor › À distância e volte a ler o código QR.", "Este dispositivo não está (ou já não está) associado ao Athanor. No computador, abra o Athanor › À distância e leia o código QR."},
	}
	t, ok := textes[langue]
	if !ok {
		t = textes["en"]
	}
	texte := t[1]
	switch quoi {
	case "expire":
		texte = t[0]
	case "essais": // three wrong codes of the computer (distance_appairage.go)
		if c, ok := textesChiffres[langue]; ok {
			texte = c[4]
		} else {
			texte = textesChiffres["en"][4]
		}
	case "refuse": // the owner refused it (distance_appairage.go)
		if c, ok := textesAttente[langue]; ok {
			texte = c[2]
		} else {
			texte = textesAttente["en"][2]
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	w.WriteHeader(code)
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="%s"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Athanor</title>
<body style="margin:0;font:17px/1.5 system-ui,sans-serif;background:#14181f;color:#e6e8eb;display:flex;min-height:100vh;align-items:center;justify-content:center">
<div style="max-width:420px;padding:28px"><div style="font-size:40px">🔒</div><h1 style="font-size:22px;margin:8px 0 12px">Athanor</h1><p>%s</p></div>`, html.EscapeString(langue), html.EscapeString(texte))
}

// ----------------------------------------------------------------------------- the local server

// ouvrirEcouteDistance: the port cloudflared reaches (the saved one when free: a tunnel kept since the
// previous start of Athanor still points to it).
func (s *Serveur) ouvrirEcouteDistance(mux http.Handler) error {
	d := s.dist()
	d.mu.Lock()
	deja := d.ecoute != nil
	d.mu.Unlock()
	if deja {
		return nil
	}
	s.mu.Lock()
	port := s.config.Distance.Port
	s.mu.Unlock()
	var e net.Listener
	var err error
	// right after an update the previous Athanor may still hold it a moment: the tunnel kept since then points there
	for i := 0; i < 20; i++ {
		if e, err = ecouterLocal(port); err != nil {
			return err
		}
		if port <= 0 || e.Addr().(*net.TCPAddr).Port == port || i == 19 {
			break
		}
		_ = e.Close() // another free port: the kept tunnel's one may be released in a moment
		time.Sleep(500 * time.Millisecond)
	}
	nouveau := e.Addr().(*net.TCPAddr).Port
	if nouveau != port {
		s.mu.Lock()
		s.config.Distance.Port = nouveau
		_ = ecrireConfig(s.config)
		s.mu.Unlock()
	}
	srv := &http.Server{Handler: s.gestionDistance(mux), ReadHeaderTimeout: 10 * time.Second}
	d.mu.Lock()
	d.ecoute, d.srv = e, srv
	d.mu.Unlock()
	go func() { _ = srv.Serve(e) }()
	return nil
}

func (s *Serveur) fermerEcouteDistance() {
	d := s.dist()
	d.mu.Lock()
	srv := d.srv
	d.ecoute, d.srv = nil, nil
	d.deverrouilles = map[string]bool{}
	d.code = ""
	d.mu.Unlock()
	s.finSessionsCoffre()
	if srv != nil {
		_ = srv.Close()
	}
}

// demarrerDistance: at Athanor's start, the remote access as it was left.
func (s *Serveur) demarrerDistance(mux http.Handler) {
	s.mux = mux
	s.mu.Lock()
	actif := s.config.Distance.Actif
	s.mu.Unlock()
	if !actif {
		s.arreterTunnelLaisse() // a tunnel left by a previous start while remote access is off
		return
	}
	go func() { // its port may take a few seconds to free (an update): the window does not wait for it
		if err := s.ouvrirEcouteDistance(mux); err == nil {
			eveilDistance(true)
			s.lancerTunnel()
		}
	}()
}

// ----------------------------------------------------------------------------- API (Athanor's window only)

type AppareilVue struct {
	ID      string `json:"id"`
	Nom     string `json:"nom"`
	Ajoute  string `json:"ajoute"`
	VuLe    string `json:"vu_le,omitempty"`
	EnLigne bool   `json:"en_ligne"`
	Moi     bool   `json:"moi,omitempty"` // the device that asks
	Lieu    string `json:"lieu,omitempty"`
	Notifs  bool   `json:"notifs,omitempty"` // it gets the notifications (distance_push.go)
	// another Athanor, and its access to My Athanors (Appareil)
	Athanor    bool     `json:"athanor,omitempty"`
	MesAthanor bool     `json:"mes_athanor,omitempty"`
	Athanors   []string `json:"athanors"`
}

// DemandeVue: a device that typed the computer's digits and waits for the owner's answer (the window only).
type DemandeVue struct {
	ID      string `json:"id"`
	Nom     string `json:"nom"` // the name it proposes (its browser, or the other Athanor's own name)
	Athanor bool   `json:"athanor,omitempty"`
	Lieu    string `json:"lieu,omitempty"`
	Expire  int    `json:"expire"` // seconds left to answer
}

type DistanceVue struct {
	Actif   bool   `json:"actif"`
	Etat    string `json:"etat"` // arret, installation, demarrage, pret, erreur
	Message string `json:"message,omitempty"`
	Adresse string `json:"adresse,omitempty"`
	Lien    string `json:"lien,omitempty"`
	QR      string `json:"qr,omitempty"` // an SVG image (data: address)
	Expire  int    `json:"expire,omitempty"`
	// the 6 digits the device then types (distance_appairage.go), shown under the mouse, and their end in ms
	Chiffres       string `json:"chiffres,omitempty"`
	ChiffresExpire int    `json:"chiffres_expire,omitempty"`
	// your own domain: in use, and its setup (connexion, creation, pret, erreur)
	Domaine        string              `json:"domaine,omitempty"`
	DomaineEtape   string              `json:"domaine_etape,omitempty"`
	DomaineMessage string              `json:"domaine_message,omitempty"`
	DomaineLien    string              `json:"domaine_lien,omitempty"`
	Appareils      []AppareilVue       `json:"appareils"`
	Permissions    PermissionsDistance `json:"permissions"`
	// the pairings waiting for the owner's answer (the window only: a device never lets another one in)
	Demandes []DemandeVue `json:"demandes"`
}

func (s *Serveur) vueDistance() DistanceVue { return s.vueDistanceDe("") }

// vueDistanceDe: the Remote page for Athanor's window (appareil ""), or for a trusted device: never the domain's
// sign-in, and what pairs a device (the link, its QR code, the digits, the requests) only to a device with My
// Athanors (athanors.go: it lets others in, with at most the linked Athanors it has); any other one never lets
// another device in.
func (s *Serveur) vueDistanceDe(appareil string) DistanceVue {
	s.mu.Lock()
	v := DistanceVue{Actif: s.config.Distance.Actif, Appareils: []AppareilVue{}, Demandes: []DemandeVue{}}
	appareils := append([]Appareil{}, s.config.Distance.Appareils...)
	s.mu.Unlock()
	v.Permissions = s.permissionsDistance()
	d := s.dist()
	d.mu.Lock()
	t := d.tunnel
	vu, lieu := map[string]time.Time{}, map[string]string{}
	for k, x := range d.vu {
		vu[k] = x
	}
	for k, x := range d.lieu {
		lieu[k] = x
	}
	dom := d.domaine
	d.mu.Unlock()
	v.Etat, v.Message = t.etat, t.message
	v.Domaine, _ = s.tunnelNomme()
	if dom.etape != "pret" && appareil == "" {
		v.DomaineEtape, v.DomaineMessage, v.DomaineLien = dom.etape, dom.message, dom.lien
	}
	if !v.Actif {
		v.Etat = "arret"
	} else if v.Etat == "" {
		v.Etat = "demarrage"
	}
	if v.Actif && v.Etat == "pret" && t.adresse != "" {
		v.Adresse = t.adresse
	}
	// a device with My Athanors pairs new devices too (athanors.go): the link, its QR code, the digits and the requests
	maitre, _ := s.accesMesAthanor(appareil)
	if v.Actif && v.Etat == "pret" && t.adresse != "" && maitre {
		code, fin := s.codeAppairage()
		v.Lien = t.adresse + routeAppairer + "?c=" + code
		v.QR = imageQR(v.Lien)
		v.Expire = max(1, int(time.Until(fin).Seconds()))
		ch, finCh := s.codeChiffres()
		v.Chiffres, v.ChiffresExpire = ch, max(1, int(time.Until(finCh).Milliseconds()))
	}
	if maitre {
		v.Demandes = s.demandesEnAttente()
	}
	for _, a := range appareils {
		av := AppareilVue{ID: a.ID, Nom: a.Nom, Ajoute: a.Ajoute, VuLe: a.VuLe, Lieu: a.Lieu, Notifs: a.Push != nil, Moi: appareil != "" && a.ID == appareil,
			Athanor: a.Athanor, MesAthanor: a.MesAthanor, Athanors: append([]string{}, a.Athanors...)}
		if x, ok := vu[a.ID]; ok {
			av.VuLe = x.Format(time.RFC3339)
			av.EnLigne = v.Actif && time.Since(x) < enLigneDist
		}
		if l := lieu[a.ID]; l != "" {
			av.Lieu = l
		}
		v.Appareils = append(v.Appareils, av)
	}
	sort.SliceStable(v.Appareils, func(i, j int) bool { return v.Appareils[i].VuLe > v.Appareils[j].VuLe })
	return v
}

func (s *Serveur) apiDistance(w http.ResponseWriter, r *http.Request) {
	s.ecrireJSON(w, s.vueDistanceDe(appareilDe(r)))
}

// apiDistanceActif: the switch (on: the local server, then the tunnel; off: both stop, every device with them).
func (s *Serveur) apiDistanceActif(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Actif bool `json:"actif"`
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	s.config.Distance.Actif = c.Actif
	err := ecrireConfig(s.config)
	s.mu.Unlock()
	if err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	if c.Actif {
		if err := s.ouvrirEcouteDistance(s.mux); err != nil {
			s.erreur(w, http.StatusInternalServerError, err.Error())
			return
		}
		eveilDistance(true)
		go s.lancerTunnel()
	} else {
		s.arreterTunnel()
		s.fermerEcouteDistance()
		eveilDistance(false)
	}
	s.ecrireJSON(w, s.vueDistanceDe(appareilDe(r)))
}

// apiDistanceAppareil: rename a device and set its access to My Athanors (POST {nom?, mes_athanor?, athanors?}),
// or remove it from the trusted ones (DELETE). The access: the window, or a device with My Athanors within the linked
// Athanors it has (athanorsDonnes); a device without it never gives itself, nor any other, more.
func (s *Serveur) apiDistanceAppareil(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var c struct {
		Nom        *string   `json:"nom"`
		MesAthanor *bool     `json:"mes_athanor"`
		Athanors   *[]string `json:"athanors"`
	}
	maitre, permis := s.accesMesAthanor(appareilDe(r))
	if r.Method == http.MethodPost {
		if err := lireCorps(r, &c); err != nil || c.Nom != nil && nomAppareilValide(*c.Nom) == "" || c.Nom == nil && c.MesAthanor == nil && c.Athanors == nil {
			s.erreur(w, http.StatusBadRequest, "A name")
			return
		}
		if (c.MesAthanor != nil || c.Athanors != nil) && !maitre {
			s.erreur(w, http.StatusForbidden, "Not available from a remote device")
			return
		}
	}
	var trouve, refus bool
	var err error
	if r.Method == http.MethodDelete {
		trouve, err = s.retirerAppareilDistance(id, "")
	} else {
		s.mu.Lock()
		for i, a := range s.config.Distance.Appareils {
			if a.ID != id {
				continue
			}
			trouve = true
			// My Athanors taken back: only by one that has every linked Athanor this device opens
			if refus = c.MesAthanor != nil && !*c.MesAthanor && slices.ContainsFunc(a.Athanors, func(x string) bool { return !permis(x) }); refus {
				break
			}
			if c.Nom != nil {
				s.config.Distance.Appareils[i].Nom = nomAppareilValide(*c.Nom)
			}
			if c.MesAthanor != nil {
				s.config.Distance.Appareils[i].MesAthanor = *c.MesAthanor
			}
			if c.Athanors != nil {
				s.config.Distance.Appareils[i].Athanors = athanorsDonnes(s.config, a.Athanors, *c.Athanors, permis)
			}
		}
		if !refus {
			err = ecrireConfig(s.config)
		}
		s.mu.Unlock()
	}
	if refus {
		s.erreur(w, http.StatusForbidden, "It opens linked Athanors this device does not have: only the computer, or a device that has them, takes them back.")
		return
	}
	if !trouve {
		s.erreur(w, http.StatusNotFound, "Unknown")
		return
	}
	if err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireJSON(w, s.vueDistanceDe(appareilDe(r)))
}

// imageQR: the QR code of a text, as an SVG image (a data: address the page shows as is).
func imageQR(texte string) string {
	c, err := qr.Encode(texte, qr.M)
	if err != nil {
		return ""
	}
	const marge = 4
	n := c.Size + 2*marge
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, n, n)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+marge, y+marge)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(b.String()))
}

// connectesDistance: remote access on, and the trusted devices connected now.
func (s *Serveur) connectesDistance() (bool, int) {
	s.mu.Lock()
	actif := s.config.Distance.Actif
	ids := map[string]bool{}
	for _, a := range s.config.Distance.Appareils {
		ids[a.ID] = true
	}
	s.mu.Unlock()
	if !actif {
		return false, 0
	}
	d := s.dist()
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for id, t := range d.vu {
		if ids[id] && time.Since(t) < enLigneDist {
			n++
		}
	}
	return true, n
}

// dernierAppareil: the device paired last ("id|name"), for the window's message when a new one arrives.
func (s *Serveur) dernierAppareil() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.config.Distance.Appareils
	if len(l) == 0 {
		return ""
	}
	return l[len(l)-1].ID + "|" + l[len(l)-1].Nom
}

// retirerAppareilDistance: a device leaves the trusted ones (✕, or too many wrong passwords: pourquoi "mdp",
// and the computer says so); its next request is refused.
func (s *Serveur) retirerAppareilDistance(id, pourquoi string) (bool, error) {
	s.mu.Lock()
	l := s.config.Distance.Appareils
	trouve, nom := false, ""
	for i, a := range l {
		if a.ID == id {
			trouve, nom = true, a.Nom
			s.config.Distance.Appareils = append(append([]Appareil{}, l[:i]...), l[i+1:]...)
			break
		}
	}
	var err error
	if trouve {
		err = ecrireConfig(s.config)
	}
	langue := s.config.Langue
	s.mu.Unlock()
	d := s.dist()
	d.mu.Lock()
	delete(d.vu, id)
	delete(d.lieu, id)
	delete(d.deverrouilles, id)
	delete(d.essaisMdp, id)
	d.mu.Unlock()
	s.finSessionsCoffre()
	if trouve && pourquoi == "mdp" {
		titre, texte := texteAppareilRetireMdp(langue, nom)
		go notifier(titre, texte)
	}
	return trouve, err
}
