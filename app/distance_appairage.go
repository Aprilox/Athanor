package main

// Pairing in three steps (distance.go). The QR code, or its link, only opens a request: the device must
// then type 6 digits that Athanor's window shows under the mouse only, renewed every 20 seconds. A photo
// or a screenshot of the QR code is not enough: one must see the computer's screen at that moment. Three
// wrong codes end the request (scan again), and every wrong code counts towards the pause of pairing.
// Then the window asks its owner: allow or refuse this device, under which name, with which access to My
// Athanors (athanors.go). Only then does the device get its key; it waits on a page that asks again by itself.
// Another Athanor pairs the same way (athanors.go: lierAthanor), its answers in JSON (Accept: application/json).

import (
	"crypto/rand"
	"errors"
	"fmt"
	"html"
	"math/big"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	cookieAppairage = "athanor_appairage"
	dureeChiffres   = 20 * time.Second
	graceChiffres   = 10 * time.Second // the code that just changed is still accepted this long (typed at the change)
	essaisChiffres  = 3
	dureeDemande    = 5 * time.Minute // to type the digits, then for the owner to answer
	dureeRemise     = 2 * time.Minute // an allowed device collects its key within this time
	demandesMax     = 10
)

// demandeAppairage: a device that opened the pairing link, has to type the computer's code, then waits for the
// owner's answer (attente). Its cookie's value is the map's key; pub names it to the window.
type demandeAppairage struct {
	fin     time.Time
	essais  int
	attente bool   // the digits were right: the owner decides
	pub     string // its id for the window (never the cookie's value)
	nom     string // the name it proposes
	athanor bool   // another Athanor (athanors.go), not a browser
	lieu    string
	reponse string // "", "en_cours" (the owner allowed it, its device being made), "accepte", "refuse"
	cle     string // once allowed: the device's key, given once to the device that waits
}

func sixChiffres() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return aleatoire(3)[:6]
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// codeChiffres: the 6 digits the window shows now, and their end (new ones every 20 seconds).
func (s *Serveur) codeChiffres() (string, time.Time) {
	d := s.dist()
	d.mu.Lock()
	defer d.mu.Unlock()
	if maintenant := time.Now(); d.chiffres == "" || !maintenant.Before(d.chiffresFin) {
		d.chiffresAvant, d.chiffresAvantFin = d.chiffres, d.chiffresFin
		d.chiffres, d.chiffresFin = sixChiffres(), maintenant.Add(dureeChiffres)
	}
	return d.chiffres, d.chiffresFin
}

// chiffresValides: the digits typed are the window's (or the ones that changed a few seconds ago).
// d.mu held.
func (d *distance) chiffresValides(c string) bool {
	maintenant := time.Now()
	if len(c) != 6 {
		return false
	}
	if d.chiffres != "" && maintenant.Before(d.chiffresFin) && egal(c, d.chiffres) {
		return true
	}
	return d.chiffresAvant != "" && maintenant.Before(d.chiffresAvantFin.Add(graceChiffres)) && egal(c, d.chiffresAvant)
}

// ouvrirDemande: the QR code's code was right: the device now has to type the computer's digits.
func (s *Serveur) ouvrirDemande(w http.ResponseWriter, r *http.Request) {
	d := s.dist()
	d.mu.Lock()
	for k, x := range d.demandes {
		if time.Now().After(x.fin) {
			delete(d.demandes, k)
		}
	}
	if len(d.demandes) >= demandesMax { // the oldest one goes
		var vieille string
		for k, x := range d.demandes {
			if vieille == "" || x.fin.Before(d.demandes[vieille].fin) {
				vieille = k
			}
		}
		delete(d.demandes, vieille)
	}
	id := aleatoire(24)
	d.demandes[id] = &demandeAppairage{fin: time.Now().Add(dureeDemande)}
	d.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: cookieAppairage, Value: id, Path: routeAppairer, MaxAge: int(dureeDemande.Seconds()), HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	if clientJSON(r) {
		s.ecrireJSON(w, map[string]string{"etat": "chiffres"})
		return
	}
	s.pageChiffres(w, http.StatusOK, "", 0)
}

// clientJSON: another Athanor pairs (athanors.go): its answers in JSON, never a page.
func clientJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

// appairer: GET with the QR code's code opens a request; POST with the computer's digits sends it to the owner;
// GET without a code is the waiting device asking for its answer (appairageStatut).
func (s *Serveur) appairer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		if r.URL.Query().Get("c") == "" {
			s.statutAppairage(w, r)
			return
		}
		if !s.consommerCode(r.URL.Query().Get("c")) {
			time.Sleep(400 * time.Millisecond)
			s.refusAppairage(w, r, http.StatusForbidden, "expire")
			return
		}
		s.ouvrirDemande(w, r)
		return
	}
	// a form of this page only (the browser names where it comes from)
	if o := r.Header.Get("Origin"); o != "" && !strings.EqualFold(o, "https://"+s.hoteTunnel()) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	c, err := r.Cookie(cookieAppairage)
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	_ = r.ParseForm()
	chiffres := strings.Map(func(x rune) rune {
		if x >= '0' && x <= '9' {
			return x
		}
		return -1
	}, r.PostFormValue("chiffres"))
	d := s.dist()
	d.mu.Lock()
	var dem *demandeAppairage
	if err == nil {
		dem = d.demandes[c.Value]
	}
	if dem == nil || time.Now().After(dem.fin) {
		if err == nil {
			delete(d.demandes, c.Value)
		}
		d.mu.Unlock()
		s.refusAppairage(w, r, http.StatusForbidden, "expire")
		return
	}
	if dem.attente { // the digits again (a page sent twice): it waits already
		d.mu.Unlock()
		s.statutAppairage(w, r)
		return
	}
	if d.chiffresValides(chiffres) {
		dem.attente, dem.fin, dem.pub, dem.lieu = true, time.Now().Add(dureeDemande), aleatoire(6), lieuRequete(r)
		dem.athanor = r.PostFormValue("sorte") == "athanor"
		if dem.nom = nomAppareilValide(r.PostFormValue("nom")); dem.nom == "" {
			dem.nom = nomAppareil(r.UserAgent())
		}
		nom := dem.nom
		d.mu.Unlock()
		s.mu.Lock()
		langue := s.config.Langue
		s.mu.Unlock()
		titre, texte := texteDemandeAppareil(langue, nom)
		go notifier(titre, texte)
		// and the paired devices that may answer it (those with My Athanors: athanors.go)
		s.notifierAppareilsSi(MessagePush{Titre: titre, Texte: texte, URL: "/#distance", Tag: "appairage"}, func(a Appareil) bool { return a.MesAthanor })
		s.statutAppairage(w, r)
		return
	}
	dem.essais++
	d.echecs = append(d.echecs, time.Now())
	reste := essaisChiffres - dem.essais
	if reste <= 0 {
		delete(d.demandes, c.Value)
	}
	d.mu.Unlock()
	time.Sleep(400 * time.Millisecond)
	if reste <= 0 {
		s.refusAppairage(w, r, http.StatusForbidden, "essais")
		return
	}
	if clientJSON(r) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprintf(w, `{"etat":"faux","reste":%d}`, reste)
		return
	}
	s.pageChiffres(w, http.StatusUnauthorized, "faux", reste)
}

// statutAppairage: where the request of this device stands: the digits still to type, the owner's answer still
// to come (a page that asks again by itself), refused, or allowed (its key: a cookie, or in JSON for an Athanor).
func (s *Serveur) statutAppairage(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(cookieAppairage)
	d := s.dist()
	d.mu.Lock()
	var dem *demandeAppairage
	if err == nil {
		dem = d.demandes[c.Value]
	}
	if dem == nil || time.Now().After(dem.fin) {
		if err == nil {
			delete(d.demandes, c.Value)
		}
		d.mu.Unlock()
		s.refusAppairage(w, r, http.StatusForbidden, "expire")
		return
	}
	attente, reponse, cle := dem.attente, dem.reponse, dem.cle
	if reponse == "accepte" || reponse == "refuse" {
		delete(d.demandes, c.Value) // answered: told once (en_cours: still waiting, below)
	}
	d.mu.Unlock()
	switch {
	case !attente:
		if clientJSON(r) {
			s.ecrireJSON(w, map[string]string{"etat": "chiffres"})
			return
		}
		s.pageChiffres(w, http.StatusOK, "", 0)
	case reponse == "refuse":
		s.refusAppairage(w, r, http.StatusForbidden, "refuse")
	case reponse == "accepte":
		http.SetCookie(w, &http.Cookie{Name: cookieAppairage, Value: "", Path: routeAppairer, MaxAge: -1})
		if clientJSON(r) {
			s.ecrireJSON(w, map[string]string{"etat": "accepte", "cle": cle})
			return
		}
		// Lax: the first visit comes from the camera or another app (a Strict cookie would not follow it)
		http.SetCookie(w, &http.Cookie{Name: cookieAppareil, Value: cle, Path: "/", MaxAge: 400 * 24 * 3600, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		if clientJSON(r) {
			s.ecrireJSON(w, map[string]string{"etat": "attente"})
			return
		}
		s.pageAttente(w)
	}
}

// refusAppairage: the request is over (expired, too many wrong codes, refused by the owner): a page, or JSON.
func (s *Serveur) refusAppairage(w http.ResponseWriter, r *http.Request, code int, quoi string) {
	if clientJSON(r) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(code)
		_, _ = fmt.Fprintf(w, `{"etat":%q}`, quoi)
		return
	}
	s.pageDistance(w, code, quoi)
}

// demandesEnAttente: the requests the owner has to answer, the oldest first (the window, and the devices with My
// Athanors: athanors.go).
func (s *Serveur) demandesEnAttente() []DemandeVue {
	d := s.dist()
	d.mu.Lock()
	defer d.mu.Unlock()
	l := []DemandeVue{}
	for _, x := range d.demandes {
		if x.attente && x.reponse == "" && time.Now().Before(x.fin) {
			l = append(l, DemandeVue{ID: x.pub, Nom: x.nom, Athanor: x.athanor, Lieu: x.lieu, Expire: max(1, int(time.Until(x.fin).Seconds()))})
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Expire < l[j].Expire })
	return l
}

// apiDistanceDemande: POST /api/distance/demandes/{id} {accepter, nom, mes_athanor, athanors}: the owner's answer to
// a pairing, from the computer or from a device with My Athanors (which gives at most the linked Athanors it has).
// Allowed: the device is trusted under that name and access.
func (s *Serveur) apiDistanceDemande(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Accepter   bool     `json:"accepter"`
		Nom        string   `json:"nom"`
		MesAthanor bool     `json:"mes_athanor"`
		Athanors   []string `json:"athanors"`
	}
	maitre, permis := s.accesMesAthanor(appareilDe(r))
	if !maitre {
		s.erreur(w, http.StatusForbidden, "Not available from a remote device")
		return
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	c.Athanors = slices.DeleteFunc(c.Athanors, func(id string) bool { return !permis(id) }) // never more than it has
	if err := s.repondreDemande(r.PathValue("id"), c.Accepter, c.Nom, c.MesAthanor, c.Athanors); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, errDemandeFinie) {
			code = http.StatusNotFound
		}
		s.erreur(w, code, err.Error())
		return
	}
	s.ecrireJSON(w, s.vueDistanceDe(""))
}

var errDemandeFinie = errors.New("This request is over: the device must scan the code again.")

// repondreDemande: the owner's answer to the pairing request id (the window, a device with My Athanors, or the terminal
// of a module without a window): allowed, the device is trusted under that name (its own when empty) and access.
func (s *Serveur) repondreDemande(id string, accepter bool, nom string, mesAthanor bool, athanors []string) error {
	d := s.dist()
	d.mu.Lock()
	var dem *demandeAppairage
	for _, x := range d.demandes {
		if x.pub != "" && egal(x.pub, id) {
			dem = x
		}
	}
	if dem == nil || !dem.attente || dem.reponse != "" || time.Now().After(dem.fin) {
		d.mu.Unlock()
		return errDemandeFinie
	}
	// held while the device is made: a second answer finds it answered, the device asking meanwhile still waits (a
	// "refuse" here was read by an Athanor that asked at that instant: it gave up, and the request was gone)
	dem.reponse = "en_cours"
	if !accepter {
		dem.reponse = "refuse"
	}
	d.mu.Unlock()
	if accepter {
		if nom = nomAppareilValide(nom); nom == "" {
			nom = dem.nom
		}
		_, cle, err := s.nouvelAppareil(dem, nom, mesAthanor, athanors)
		if err != nil {
			d.mu.Lock()
			dem.reponse = ""
			d.mu.Unlock()
			return err
		}
		d.mu.Lock()
		dem.reponse, dem.cle, dem.fin = "accepte", cle, time.Now().Add(dureeRemise)
		d.mu.Unlock()
	}
	return nil
}

// textesChiffres: the page that asks for the computer's digits, in Athanor's language.
var textesChiffres = map[string][6]string{
	// title, explanation, button, wrong code ({0}: attempts left), too many wrong codes, label
	"en": {"Code of the computer", "On your computer, in Athanor › Remote, move the mouse over the code to show it, then type it here. It changes every 20 seconds.", "Pair this device", "Wrong code: %d attempt(s) left.", "Too many wrong codes. On your computer, show the QR code again and scan it.", "6-digit code"},
	"fr": {"Code de l'ordinateur", "Sur votre ordinateur, dans Athanor › À distance, passez la souris sur le code pour l'afficher, puis tapez-le ici. Il change toutes les 20 secondes.", "Appairer cet appareil", "Code faux : encore %d essai(s).", "Trop de codes faux. Sur votre ordinateur, affichez à nouveau le QR code et scannez-le.", "Code à 6 chiffres"},
	"es": {"Código del ordenador", "En su ordenador, en Athanor › A distancia, pase el ratón por el código para verlo y escríbalo aquí. Cambia cada 20 segundos.", "Vincular este dispositivo", "Código incorrecto: quedan %d intento(s).", "Demasiados códigos incorrectos. En su ordenador, vuelva a mostrar el código QR y escanéelo.", "Código de 6 cifras"},
	"de": {"Code des Computers", "Fahren Sie auf Ihrem Computer in Athanor › Fernzugriff mit der Maus über den Code, um ihn zu sehen, und geben Sie ihn hier ein. Er ändert sich alle 20 Sekunden.", "Dieses Gerät koppeln", "Falscher Code: noch %d Versuch(e).", "Zu viele falsche Codes. Zeigen Sie den QR-Code auf Ihrem Computer erneut an und scannen Sie ihn.", "6-stelliger Code"},
	"it": {"Codice del computer", "Sul computer, in Athanor › A distanza, passa il mouse sul codice per vederlo, poi scrivilo qui. Cambia ogni 20 secondi.", "Associa questo dispositivo", "Codice errato: ancora %d tentativo/i.", "Troppi codici errati. Sul computer mostra di nuovo il codice QR e scansionalo.", "Codice a 6 cifre"},
	"pt": {"Código do computador", "No computador, no Athanor › À distância, passe o rato sobre o código para o ver e escreva-o aqui. Muda a cada 20 segundos.", "Associar este dispositivo", "Código errado: restam %d tentativa(s).", "Demasiados códigos errados. No computador, volte a mostrar o código QR e leia-o.", "Código de 6 dígitos"},
}

// textesAttente: the page of a device that waits for the owner's answer, and the one it gets when refused.
var textesAttente = map[string][3]string{
	// title, explanation, refused
	"en": {"Waiting for the computer", "On your computer, Athanor asks whether to allow this device: check its name, then choose Allow. This page goes on by itself.", "The computer refused this device. To try again, scan the QR code again."},
	"fr": {"En attente de l'ordinateur", "Sur votre ordinateur, Athanor demande s'il faut autoriser cet appareil : vérifiez son nom, puis choisissez Autoriser. Cette page continue toute seule.", "L'ordinateur a refusé cet appareil. Pour réessayer, scannez à nouveau le QR code."},
	"es": {"Esperando al ordenador", "En su ordenador, Athanor pregunta si autoriza este dispositivo: compruebe su nombre y elija Autorizar. Esta página sigue sola.", "El ordenador rechazó este dispositivo. Para volver a intentarlo, escanee de nuevo el código QR."},
	"de": {"Warten auf den Computer", "Auf Ihrem Computer fragt Athanor, ob dieses Gerät erlaubt werden soll: Prüfen Sie seinen Namen und wählen Sie dann Erlauben. Diese Seite geht von selbst weiter.", "Der Computer hat dieses Gerät abgelehnt. Um es erneut zu versuchen, scannen Sie den QR-Code noch einmal."},
	"it": {"In attesa del computer", "Sul computer, Athanor chiede se autorizzare questo dispositivo: controlla il suo nome, poi scegli Autorizza. Questa pagina prosegue da sola.", "Il computer ha rifiutato questo dispositivo. Per riprovare, scansiona di nuovo il codice QR."},
	"pt": {"À espera do computador", "No computador, o Athanor pergunta se autoriza este dispositivo: confirme o nome e escolha Autorizar. Esta página continua sozinha.", "O computador recusou este dispositivo. Para tentar de novo, volte a ler o código QR."},
}

func (s *Serveur) pageChiffres(w http.ResponseWriter, code int, erreur string, reste int) {
	s.mu.Lock()
	langue := s.config.Langue
	s.mu.Unlock()
	t, ok := textesChiffres[langue]
	if !ok {
		langue, t = "en", textesChiffres["en"]
	}
	msg := ""
	if erreur == "faux" {
		msg = `<p style="color:#ff8a80;margin:0 0 12px">` + html.EscapeString(fmt.Sprintf(t[3], reste)) + `</p>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	w.WriteHeader(code)
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="%s"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Athanor</title>
<body style="margin:0;font:17px/1.5 system-ui,sans-serif;background:#14181f;color:#e6e8eb;display:flex;min-height:100vh;align-items:center;justify-content:center">
<form method="post" action="%s" style="max-width:420px;width:100%%;padding:28px;box-sizing:border-box"><div style="font-size:40px">🔐</div><h1 style="font-size:22px;margin:8px 0 12px">%s</h1>
<p style="color:#9aa4b1;margin:0 0 18px">%s</p>%s
<label style="display:block;font-size:14px;color:#9aa4b1;margin-bottom:6px" for="chiffres">%s</label>
<input id="chiffres" name="chiffres" inputmode="numeric" pattern="[0-9 ]*" autocomplete="one-time-code" maxlength="7" required autofocus
 style="box-sizing:border-box;width:100%%;font:600 30px/1.2 ui-monospace,monospace;letter-spacing:.3em;text-align:center;padding:12px;border-radius:10px;border:1px solid #2d3a49;background:#0e131a;color:#e6e8eb">
<button style="margin-top:16px;width:100%%;padding:14px;border:0;border-radius:10px;background:#3fc6a5;color:#08221b;font:600 17px system-ui,sans-serif">%s</button></form>`,
		html.EscapeString(langue), routeAppairer, html.EscapeString(t[0]), html.EscapeString(t[1]), msg, html.EscapeString(t[5]), html.EscapeString(t[2]))
}

// pageAttente: the device waits for the owner's answer; the page asks again every 3 seconds (no script).
func (s *Serveur) pageAttente(w http.ResponseWriter) {
	s.mu.Lock()
	langue := s.config.Langue
	s.mu.Unlock()
	t, ok := textesAttente[langue]
	if !ok {
		langue, t = "en", textesAttente["en"]
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="%s"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="refresh" content="3"><title>Athanor</title>
<body style="margin:0;font:17px/1.5 system-ui,sans-serif;background:#14181f;color:#e6e8eb;display:flex;min-height:100vh;align-items:center;justify-content:center">
<div style="max-width:420px;padding:28px"><div style="font-size:40px">⏳</div><h1 style="font-size:22px;margin:8px 0 12px">%s</h1><p style="color:#9aa4b1">%s</p></div>`,
		html.EscapeString(langue), html.EscapeString(t[0]), html.EscapeString(t[1]))
}

// texteNouvelAppareil: the system notification of the computer when a device is paired.
func texteNouvelAppareil(langue, nom string) (string, string) {
	switch langue {
	case "fr":
		return "Athanor : nouvel appareil appairé", nom + " peut maintenant piloter Athanor. Si ce n'est pas vous, retirez-le dans Athanor › À distance."
	case "es":
		return "Athanor: nuevo dispositivo vinculado", nom + " ya puede controlar Athanor. Si no es usted, quítelo en Athanor › A distancia."
	case "de":
		return "Athanor: neues Gerät gekoppelt", nom + " kann Athanor jetzt steuern. Wenn Sie das nicht sind, entfernen Sie es in Athanor › Fernzugriff."
	case "it":
		return "Athanor: nuovo dispositivo associato", nom + " ora può guidare Athanor. Se non sei tu, toglilo in Athanor › A distanza."
	case "pt":
		return "Athanor: novo dispositivo associado", nom + " já pode controlar o Athanor. Se não foi você, retire-o em Athanor › À distância."
	}
	return "Athanor: new device paired", nom + " can now drive Athanor. If it is not you, remove it in Athanor › Remote."
}

// texteDemandeAppareil: the notification of the computer and of the devices with My Athanors when a device typed the
// right digits and waits for an answer.
func texteDemandeAppareil(langue, nom string) (string, string) {
	switch langue {
	case "fr":
		return "Athanor : un appareil demande l'accès", nom + " a tapé le bon code. Autorisez-le ou refusez-le dans Athanor (sa fenêtre, ou un appareil qui a Mes Athanor)."
	case "es":
		return "Athanor: un dispositivo pide acceso", nom + " escribió el código correcto. Autorícelo o rechácelo en Athanor (su ventana, o un dispositivo con Mis Athanor)."
	case "de":
		return "Athanor: ein Gerät bittet um Zugang", nom + " hat den richtigen Code eingegeben. Erlauben oder verweigern Sie es in Athanor (sein Fenster oder ein Gerät mit Meine Athanors)."
	case "it":
		return "Athanor: un dispositivo chiede l'accesso", nom + " ha scritto il codice giusto. Autorizzalo o rifiutalo in Athanor (la sua finestra, o un dispositivo con I miei Athanor)."
	case "pt":
		return "Athanor: um dispositivo pede acesso", nom + " escreveu o código certo. Autorize-o ou recuse-o no Athanor (a janela dele, ou um dispositivo com Os meus Athanor)."
	}
	return "Athanor: a device asks for access", nom + " typed the right code. Allow or refuse it in Athanor (its window, or a device with My Athanors)."
}

// texteAppareilRetireMdp: the computer's notification when a device typed too many wrong passwords.
func texteAppareilRetireMdp(langue, nom string) (string, string) {
	switch langue {
	case "fr":
		return "Athanor : appareil retiré", nom + " a tapé 5 mots de passe faux : il n'est plus appairé. Si c'était vous, scannez à nouveau le QR code."
	case "es":
		return "Athanor: dispositivo quitado", nom + " escribió 5 contraseñas incorrectas: ya no está vinculado. Si era usted, vuelva a escanear el código QR."
	case "de":
		return "Athanor: Gerät entfernt", nom + " hat 5 falsche Passwörter eingegeben: Es ist nicht mehr gekoppelt. Wenn Sie es waren, scannen Sie den QR-Code erneut."
	case "it":
		return "Athanor: dispositivo tolto", nom + " ha scritto 5 password errate: non è più associato. Se eri tu, scansiona di nuovo il codice QR."
	case "pt":
		return "Athanor: dispositivo retirado", nom + " escreveu 5 palavras-passe erradas: já não está associado. Se foi você, volte a ler o código QR."
	}
	return "Athanor: device removed", nom + " typed 5 wrong passwords: it is no longer paired. If it was you, scan the QR code again."
}
