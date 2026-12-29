package main

// Notifications on the paired devices (Web Push): a phone that switched them on in Athanor (Remote, on the
// phone) gets a notification even with Athanor closed on it, through its browser's push service (Google's,
// Apple's, Mozilla's, Microsoft's). The message is encrypted for that device alone (RFC 8291, aes128gcm):
// the push service only relays bytes it cannot read. Athanor signs its requests with a key of its own
// (VAPID, RFC 8292), made once and kept in its settings.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// AbonnementPush: where a device's browser receives its notifications (PushSubscription), and its keys.
type AbonnementPush struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"` // the device's public key (base64url, 65 bytes)
	Auth     string `json:"auth"`   // its authentication secret (base64url, 16 bytes)
}

var b64 = base64.RawURLEncoding

// hotesPush: the push services browsers use. A device's endpoint elsewhere is refused: Athanor never
// posts to an address a device would choose (a computer of the local network, for instance).
var hotesPush = []string{"fcm.googleapis.com", "android.googleapis.com", "push.services.mozilla.com", "push.apple.com", "notify.windows.com"}

func endpointPushValide(e string) bool {
	u, err := url.Parse(e)
	if err != nil || u.Scheme != "https" || u.User != nil || len(e) > 1024 || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, x := range hotesPush {
		if h == x || strings.HasSuffix(h, "."+x) {
			return true
		}
	}
	return false
}

func (a AbonnementPush) valide() bool {
	p, err1 := b64.DecodeString(strings.TrimRight(a.P256dh, "="))
	k, err2 := b64.DecodeString(strings.TrimRight(a.Auth, "="))
	return endpointPushValide(a.Endpoint) && err1 == nil && len(p) == 65 && p[0] == 4 && err2 == nil && len(k) == 16
}

// hkdfPush: HKDF-SHA-256 (RFC 5869), extract then expand to n ≤ 32 bytes.
func hkdfPush(sel, ikm, info []byte, n int) []byte {
	m := hmac.New(sha256.New, sel)
	m.Write(ikm)
	prk := m.Sum(nil)
	m = hmac.New(sha256.New, prk)
	m.Write(info)
	m.Write([]byte{1})
	return m.Sum(nil)[:n]
}

// chiffrerPush: the body of a push message for one device (RFC 8291, aes128gcm, one record).
func chiffrerPush(uaPub, auth, message []byte, asPriv *ecdh.PrivateKey, sel []byte) ([]byte, error) {
	cleUA, err := ecdh.P256().NewPublicKey(uaPub)
	if err != nil {
		return nil, err
	}
	secret, err := asPriv.ECDH(cleUA)
	if err != nil {
		return nil, err
	}
	asPub := asPriv.PublicKey().Bytes()
	info := append(append([]byte("WebPush: info\x00"), uaPub...), asPub...)
	ikm := hkdfPush(auth, secret, info, 32)
	cek := hkdfPush(sel, ikm, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce := hkdfPush(sel, ikm, []byte("Content-Encoding: nonce\x00"), 12)
	bloc, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloc)
	if err != nil {
		return nil, err
	}
	chiffre := gcm.Seal(nil, nonce, append(append([]byte{}, message...), 2), nil) // 2: the last record
	var tete bytes.Buffer
	tete.Write(sel)
	_ = binary.Write(&tete, binary.BigEndian, uint32(4096))
	tete.WriteByte(byte(len(asPub)))
	tete.Write(asPub)
	return append(tete.Bytes(), chiffre...), nil
}

// cleVapid: Athanor's signing key for the push services (made once, kept in the settings).
func (s *Serveur) cleVapid() (*ecdsa.PrivateKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, err := b64.DecodeString(s.config.Distance.Vapid); err == nil && len(d) == 32 {
		return cleECDSA(d), nil
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	d := k.D.FillBytes(make([]byte, 32))
	s.config.Distance.Vapid = b64.EncodeToString(d)
	_ = ecrireConfig(s.config)
	return k, nil
}

func cleECDSA(d []byte) *ecdsa.PrivateKey {
	k := new(ecdsa.PrivateKey)
	k.Curve = elliptic.P256()
	k.D = new(big.Int).SetBytes(d)
	k.X, k.Y = k.Curve.ScalarBaseMult(d)
	return k
}

func publiqueVapid(k *ecdsa.PrivateKey) []byte {
	b := make([]byte, 65)
	b[0] = 4
	k.X.FillBytes(b[1:33])
	k.Y.FillBytes(b[33:])
	return b
}

// jetonVapid: the signed token (JWT, ES256) that says to the push service who sends (RFC 8292).
func jetonVapid(k *ecdsa.PrivateKey, endpoint string, expire time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	tete := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	corps, _ := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": expire.Unix(), "sub": "mailto:athanor@users.noreply.github.com"})
	signe := tete + "." + b64.EncodeToString(corps)
	h := sha256.Sum256([]byte(signe))
	r, ss, err := ecdsa.Sign(rand.Reader, k, h[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	ss.FillBytes(sig[32:])
	return signe + "." + b64.EncodeToString(sig), nil
}

// MessagePush: what the device shows (its service worker reads it, static/sw.js).
type MessagePush struct {
	Titre string `json:"titre"`
	Texte string `json:"texte"`
	URL   string `json:"url,omitempty"` // the page opened by a tap ("/#pourvous")
	Tag   string `json:"tag,omitempty"` // a newer message with the same tag replaces the older one
	// Actions: its buttons (telephone.go), two at most; Jeton: what they show Athanor, this device's own
	Actions []ActionPush `json:"actions,omitempty"`
	Jeton   string       `json:"jeton,omitempty"`
	cible   cibleAction  // what the buttons act on, never sent
}

// clientPush: never follows a redirect (only the push service the device named is ever reached).
var clientPush = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// errPushPerime: the push service forgot this device (the browser unsubscribed, the app was removed).
var errPushPerime = errors.New("subscription gone")

func (s *Serveur) envoyerPush(a AbonnementPush, m MessagePush) error {
	if !a.valide() {
		return errors.New("invalid subscription")
	}
	k, err := s.cleVapid()
	if err != nil {
		return err
	}
	ua, _ := b64.DecodeString(strings.TrimRight(a.P256dh, "="))
	auth, _ := b64.DecodeString(strings.TrimRight(a.Auth, "="))
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	sel := make([]byte, 16)
	if _, err := rand.Read(sel); err != nil {
		return err
	}
	// one record of 4096 bytes holds it all (RFC 8291): the texts cut well below
	m.Titre, m.Texte, m.Tag = coupeValide(m.Titre, 200), coupeValide(m.Texte, 1500), coupeValide(m.Tag, 100)
	urlValide := func(u string) bool { return len(u) <= 200 && strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//") }
	if !urlValide(m.URL) {
		m.URL = "/#suivi" // the page a bare "/" opened before the hub (it opens Home now)
	}
	m.Actions = slices.Clone(m.Actions[:min(len(m.Actions), 2)])
	for i, a := range m.Actions {
		m.Actions[i].Action, m.Actions[i].Titre = coupeValide(a.Action, 40), coupeValide(a.Titre, 60)
		if a.URL != "" && !urlValide(a.URL) {
			m.Actions[i].URL = m.URL
		}
	}
	texte, _ := json.Marshal(m)
	corps, err := chiffrerPush(ua, auth, texte, eph, sel)
	if err != nil {
		return err
	}
	jeton, err := jetonVapid(k, a.Endpoint, time.Now().Add(12*time.Hour))
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, a.Endpoint, bytes.NewReader(corps))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "high")
	if m.Tag != "" {
		// a topic is at most 32 base64url characters (RFC 8030): the tag's hash
		h := sha256.Sum256([]byte(m.Tag))
		req.Header.Set("Topic", b64.EncodeToString(h[:])[:32])
	}
	req.Header.Set("Authorization", "vapid t="+jeton+", k="+b64.EncodeToString(publiqueVapid(k)))
	rep, err := clientPush.Do(req)
	if err != nil {
		return err
	}
	defer rep.Body.Close()
	switch {
	case rep.StatusCode == http.StatusNotFound || rep.StatusCode == http.StatusGone || rep.StatusCode == http.StatusForbidden:
		// forgotten, or subscribed with another key of Athanor's: the device switches them on again
		return errPushPerime
	case rep.StatusCode >= 300:
		return fmt.Errorf("push service: %s", rep.Status)
	}
	return nil
}

var pushMu sync.Mutex // one round of notifications at a time

// notifierAppareils: a notification on every paired device that switched them on (best effort, in the
// background; a device the push service forgot loses its subscription).
func (s *Serveur) notifierAppareils(m MessagePush) {
	s.notifierAppareilsSi(m, func(Appareil) bool { return true })
}

// notifierAppareilsSi: the same, on the devices garder keeps only (a pairing waiting: those that may answer it).
func (s *Serveur) notifierAppareilsSi(m MessagePush, garder func(Appareil) bool) {
	s.mu.Lock()
	var cibles []Appareil
	for _, a := range s.config.Distance.Appareils {
		if a.Push != nil && garder(a) {
			cibles = append(cibles, a)
		}
	}
	s.mu.Unlock()
	if len(cibles) == 0 {
		return
	}
	go func() {
		pushMu.Lock()
		defer pushMu.Unlock()
		for _, a := range cibles {
			m := m
			m.Jeton = retenirJetonAction(a.ID, m, time.Now()) // telephone.go: its buttons, for this device only
			if err := s.envoyerPush(*a.Push, m); errors.Is(err, errPushPerime) {
				s.oublierPushAppareil(a.ID, a.Push.Endpoint)
			}
		}
	}()
}

// oublierPushAppareil: the subscription goes, if it is still that one (the device may have subscribed again).
func (s *Serveur) oublierPushAppareil(id, endpoint string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.config.Distance.Appareils {
		if a := s.config.Distance.Appareils[i]; a.ID == id && a.Push != nil && a.Push.Endpoint == endpoint {
			s.config.Distance.Appareils[i].Push = nil
			_ = ecrireConfig(s.config)
		}
	}
}

func (s *Serveur) majPushAppareil(id string, ab *AbonnementPush) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.config.Distance.Appareils {
		if s.config.Distance.Appareils[i].ID == id {
			s.config.Distance.Appareils[i].Push = ab
			_ = ecrireConfig(s.config)
			return true
		}
	}
	return false
}

// apiPush: GET (the device's state, Athanor's public key); POST {action: "abonner", endpoint, p256dh, auth}
// | "desabonner" | "essai". Paired devices only: Athanor's window has the computer's own notifications.
func (s *Serveur) apiPush(w http.ResponseWriter, r *http.Request) {
	id := appareilDe(r)
	if id == "" {
		s.erreur(w, http.StatusForbidden, "Only from a paired device")
		return
	}
	k, err := s.cleVapid()
	if err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	abonne := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, a := range s.config.Distance.Appareils {
			if a.ID == id {
				return a.Push != nil
			}
		}
		return false
	}
	if r.Method == http.MethodGet {
		s.ecrireJSON(w, map[string]any{"cle": b64.EncodeToString(publiqueVapid(k)), "abonne": abonne()})
		return
	}
	var c struct {
		Action string `json:"action"`
		AbonnementPush
	}
	if err := lireCorps(r, &c); err != nil {
		s.erreur(w, http.StatusBadRequest, err.Error())
		return
	}
	switch c.Action {
	case "abonner":
		if !c.AbonnementPush.valide() {
			s.erreur(w, http.StatusBadRequest, "This browser's push service is not one Athanor knows.")
			return
		}
		ab := c.AbonnementPush
		s.majPushAppareil(id, &ab)
		_ = s.envoyerPushEssai(ab)
	case "desabonner":
		s.majPushAppareil(id, nil)
	case "essai":
		s.mu.Lock()
		var ab *AbonnementPush
		for _, a := range s.config.Distance.Appareils {
			if a.ID == id {
				ab = a.Push
			}
		}
		s.mu.Unlock()
		if ab == nil {
			s.erreur(w, http.StatusBadRequest, "Notifications are off on this device.")
			return
		}
		if err := s.envoyerPushEssai(*ab); err != nil {
			s.erreur(w, http.StatusBadGateway, err.Error())
			return
		}
	default:
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	s.ecrireJSON(w, map[string]any{"abonne": abonne()})
}

// textesPush: the texts of the notifications, in Athanor's language.
var textesPush = map[string]map[string]string{
	"en": {"cle": "Key removed", "cle_t": "%k no longer has the key it used: it goes on with its other keys.", "cle_vide_t": "%k has no key left: it waits for you to choose one.", "version": "Version", "version_t": "It is published on GitHub.", "groupe": "Group", "groupe_t": "Every project of the group is delivered, and they work together.", "groupe_muet_t": "Every project of the group is delivered, but the test of them together gave no result: open the mission.", "groupe_accord_t": "The cut of the projects is ready: read it and accept it.", "groupe_question_t": "The principal lead asks for your answer.", "b_fait": "Done", "b_passer": "Skip", "b_repondre": "Answer", "b_accepter": "Accept", "b_refuser": "Refuse", "b_voir": "See", "b_cle_api": "Use the API key", "b_attendre": "Wait", "plein": "Every key is full", "plein_t": "Resumes around %s.", "plein_sans": "Resumes when a connection is freed in Settings.", "ok_fait": "Sent: Claude checks it at the start of its next cycle.", "ok_passer": "Skipped: Claude looks for another way.", "ok_accepter": "Accepted.", "ok_refuser": "Refused.", "appr_prod_t": "%s · commit %s → %s · %s new commit(s): %s", "durcir": "Harden this server: Athanor's fixed plan, each step skipped when it is already in place.", "s_verif": "the site does not pass the check made from this PC", "s_certificat": "its certificate expires in %v days", "s_disque": "the disk of %v is %v%% full", "s_memoire": "the memory of %v is %v%% used", "t_retour": "going back to the previous version, then a visit of the site from this PC", "t_verif": "the deployment of commit %[2]s (%[1]s), then a visit of the site from this PC", "t_deploi": "the deployment of commit %[2]s (%[1]s); the version served before stays online", "m_statique": "static site", "t_sante": "%d checks in a row, %d minutes apart", "incident": "Incident: %s, %s", "incident_t": "What failed: %s. What was tried: %s.", "relais_ok": "Deployed", "relais_echec": "Deployment failed", "appr_prod": "Deploy %s to production?", "appr_deploi": "Deploy %s?", "appr_plan": "Plan for %s", "essai": "Notifications are on", "essai_t": "Athanor will tell this device when Claude needs you, a milestone is done or a computer is stuck.", "jalon": "Milestone done", "livre": "Project delivered", "livre_t": "The final report is ready.", "livre_alertes": "The final report is ready, with %d alert(s) to read.", "livre_ci": "GitHub's CI is checking it: if it fails, Claude fixes it and delivers again.", "rouvert_ci": "Project reopened", "rouvert_ci_t": "GitHub's CI failed on the delivered commit: Claude fixes it, then delivers again.", "besoin": "Claude needs you", "appr_titre": "%s, %s: %s", "appr_acces": "access requested", "appr": "approval requested", "mdp_titre": "Athanor's password", "mdp_cree_t": "%s set Athanor's password.", "mdp_change_t": "%s changed Athanor's password.", "mdp_retire_t": "%s removed Athanor's password."},
	"fr": {"cle": "Clé retirée", "cle_t": "%k n’a plus la clé retirée : il continue avec ses autres clés.", "cle_vide_t": "%k n’a plus aucune clé : il attend que vous en choisissiez une.", "version": "Version", "version_t": "Elle est publiée sur GitHub.", "groupe": "Groupe", "groupe_t": "Tous les projets du groupe sont livrés, et ils fonctionnent ensemble.", "groupe_muet_t": "Tous les projets du groupe sont livrés, mais leur essai ensemble n'a donné aucun résultat : ouvrez la mission.", "groupe_accord_t": "Le découpage des projets est prêt : lisez-le et acceptez-le.", "groupe_question_t": "Le chef principal attend votre réponse.", "b_fait": "Fait", "b_passer": "Passer", "b_repondre": "Répondre", "b_accepter": "Accepter", "b_refuser": "Refuser", "b_voir": "Voir", "b_cle_api": "Utiliser la clé API", "b_attendre": "Attendre", "plein": "Toutes les clés sont pleines", "plein_t": "Reprise prévue vers %s.", "plein_sans": "Reprise quand une connexion se libère dans les Réglages.", "ok_fait": "Envoyé : Claude le vérifie au début de son prochain cycle.", "ok_passer": "Passée : Claude cherche une autre voie.", "ok_accepter": "Accepté.", "ok_refuser": "Refusé.", "appr_prod_t": "%s · commit %s → %s · %s nouveau(x) commit(s) : %s", "durcir": "Durcir ce serveur : le plan fixe d'Athanor, chaque étape sautée si elle est déjà en place.", "s_verif": "le site ne répond pas correctement au contrôle fait depuis ce PC", "s_certificat": "son certificat expire dans %v jours", "s_disque": "le disque de %v est plein à %v %%", "s_memoire": "la mémoire de %v est utilisée à %v %%", "t_retour": "le retour à la version d'avant, puis une visite du site depuis ce PC", "t_verif": "le déploiement du commit %[2]s (%[1]s), puis une visite du site depuis ce PC", "t_deploi": "le déploiement du commit %[2]s (%[1]s) ; la version servie avant reste en ligne", "m_statique": "site statique", "t_sante": "%d contrôles de suite, à %d minutes d'intervalle", "incident": "Incident : %s, %s", "incident_t": "Ce qui a échoué : %s. Ce qui a été tenté : %s.", "relais_ok": "Déployé", "relais_echec": "Échec du déploiement", "appr_prod": "Mise en prod de %s ?", "appr_deploi": "Déployer %s ?", "appr_plan": "Plan pour %s", "essai": "Notifications activées", "essai_t": "Athanor préviendra cet appareil quand Claude a besoin de vous, qu'un jalon est fini ou qu'un ordinateur bloque.", "jalon": "Jalon terminé", "livre": "Projet livré", "livre_t": "Le rapport final est prêt.", "livre_alertes": "Le rapport final est prêt, avec %d alerte(s) à lire.", "livre_ci": "La CI de GitHub le vérifie : si elle échoue, Claude la corrige et relivre.", "rouvert_ci": "Projet rouvert", "rouvert_ci_t": "La CI de GitHub a échoué sur le commit livré : Claude la corrige, puis relivre.", "besoin": "Claude a besoin de vous", "appr_titre": "%s, %s : %s", "appr_acces": "accès demandé", "appr": "accord demandé", "mdp_titre": "Mot de passe d'Athanor", "mdp_cree_t": "%s a défini le mot de passe d'Athanor.", "mdp_change_t": "%s a changé le mot de passe d'Athanor.", "mdp_retire_t": "%s a retiré le mot de passe d'Athanor."},
	"es": {"cle": "Clave quitada", "cle_t": "%k ya no tiene la clave quitada: sigue con sus otras claves.", "cle_vide_t": "%k ya no tiene ninguna clave: espera a que elija una.", "version": "Versión", "version_t": "Está publicada en GitHub.", "groupe": "Grupo", "groupe_t": "Todos los proyectos del grupo están entregados y funcionan juntos.", "groupe_muet_t": "Todos los proyectos del grupo están entregados, pero la prueba conjunta no dio ningún resultado: abra la misión.", "groupe_accord_t": "El reparto de los proyectos está listo: léalo y acéptelo.", "groupe_question_t": "El jefe principal espera su respuesta.", "b_fait": "Hecho", "b_passer": "Omitir", "b_repondre": "Responder", "b_accepter": "Aceptar", "b_refuser": "Rechazar", "b_voir": "Ver", "b_cle_api": "Usar la clave API", "b_attendre": "Esperar", "plein": "Todas las claves están llenas", "plein_t": "Reanudación prevista hacia las %s.", "plein_sans": "Se reanuda cuando se libere una conexión en Ajustes.", "ok_fait": "Enviado: Claude lo comprueba al inicio de su próximo ciclo.", "ok_passer": "Omitida: Claude busca otra forma.", "ok_accepter": "Aceptado.", "ok_refuser": "Rechazado.", "appr_prod_t": "%s · commit %s → %s · %s commit(s) nuevo(s): %s", "durcir": "Reforzar este servidor: el plan fijo de Athanor, cada paso omitido si ya está aplicado.", "s_verif": "el sitio no supera su comprobación desde este PC", "s_certificat": "su certificado caduca en %v días", "s_disque": "el disco de %v está al %v %%", "s_memoire": "la memoria de %v está usada al %v %%", "t_retour": "volver a la versión anterior y luego una visita al sitio desde este PC", "t_verif": "el despliegue del commit %[2]s (%[1]s) y luego una visita al sitio desde este PC", "t_deploi": "el despliegue del commit %[2]s (%[1]s); la versión servida antes sigue en línea", "m_statique": "sitio estático", "t_sante": "%d comprobaciones seguidas, cada %d minutos", "incident": "Incidente: %s, %s", "incident_t": "Qué falló: %s. Qué se intentó: %s.", "relais_ok": "Desplegado", "relais_echec": "Falló el despliegue", "appr_prod": "¿Poner %s en producción?", "appr_deploi": "¿Desplegar %s?", "appr_plan": "Plan para %s", "essai": "Notificaciones activadas", "essai_t": "Athanor avisará a este dispositivo cuando Claude le necesite, se termine un hito o un ordenador se bloquee.", "jalon": "Hito terminado", "livre": "Proyecto entregado", "livre_t": "El informe final está listo.", "livre_alertes": "El informe final está listo, con %d alerta(s) que leer.", "livre_ci": "La CI de GitHub lo está comprobando: si falla, Claude la corrige y vuelve a entregar.", "rouvert_ci": "Proyecto reabierto", "rouvert_ci_t": "La CI de GitHub falló en el commit entregado: Claude la corrige y luego vuelve a entregar.", "besoin": "Claude le necesita", "appr_titre": "%s, %s: %s", "appr_acces": "acceso solicitado", "appr": "aprobación solicitada", "mdp_titre": "Contraseña de Athanor", "mdp_cree_t": "%s definió la contraseña de Athanor.", "mdp_change_t": "%s cambió la contraseña de Athanor.", "mdp_retire_t": "%s quitó la contraseña de Athanor."},
	"de": {"cle": "Schlüssel entfernt", "cle_t": "%k hat den entfernten Schlüssel nicht mehr: Es arbeitet mit seinen anderen weiter.", "cle_vide_t": "%k hat keinen Schlüssel mehr: Es wartet, bis Sie einen auswählen.", "version": "Version", "version_t": "Sie ist auf GitHub veröffentlicht.", "groupe": "Gruppe", "groupe_t": "Alle Projekte der Gruppe sind geliefert und arbeiten zusammen.", "groupe_muet_t": "Alle Projekte der Gruppe sind geliefert, aber ihr gemeinsamer Test ergab kein Ergebnis: Öffnen Sie die Mission.", "groupe_accord_t": "Die Aufteilung der Projekte ist bereit: Lesen Sie sie und nehmen Sie sie an.", "groupe_question_t": "Der Hauptleiter wartet auf Ihre Antwort.", "b_fait": "Erledigt", "b_passer": "Überspringen", "b_repondre": "Antworten", "b_accepter": "Annehmen", "b_refuser": "Ablehnen", "b_voir": "Ansehen", "b_cle_api": "API-Schlüssel nutzen", "b_attendre": "Warten", "plein": "Alle Schlüssel sind voll", "plein_t": "Weiter gegen %s.", "plein_sans": "Geht weiter, sobald in den Einstellungen eine Verbindung frei wird.", "ok_fait": "Gesendet: Claude prüft es zu Beginn seines nächsten Zyklus.", "ok_passer": "Übersprungen: Claude sucht einen anderen Weg.", "ok_accepter": "Angenommen.", "ok_refuser": "Abgelehnt.", "appr_prod_t": "%s · Commit %s → %s · %s neue(r) Commit(s): %s", "durcir": "Diesen Server härten: der feste Plan von Athanor, jeder bereits umgesetzte Schritt wird übersprungen.", "s_verif": "die Seite besteht ihre Prüfung von diesem PC aus nicht", "s_certificat": "ihr Zertifikat läuft in %v Tagen ab", "s_disque": "die Festplatte von %v ist zu %v %% voll", "s_memoire": "der Arbeitsspeicher von %v ist zu %v %% belegt", "t_retour": "die Rückkehr zur vorherigen Version, dann ein Besuch der Seite von diesem PC aus", "t_verif": "das Ausrollen von Commit %[2]s (%[1]s), dann ein Besuch der Seite von diesem PC aus", "t_deploi": "das Ausrollen von Commit %[2]s (%[1]s); die vorher ausgelieferte Version bleibt online", "m_statique": "statische Website", "t_sante": "%d Prüfungen in Folge, im Abstand von %d Minuten", "incident": "Störung: %s, %s", "incident_t": "Was fehlschlug: %s. Was versucht wurde: %s.", "relais_ok": "Bereitgestellt", "relais_echec": "Bereitstellung fehlgeschlagen", "appr_prod": "%s in Produktion bringen?", "appr_deploi": "%s ausrollen?", "appr_plan": "Plan für %s", "essai": "Benachrichtigungen an", "essai_t": "Athanor meldet sich auf diesem Gerät, wenn Claude Sie braucht, ein Meilenstein fertig ist oder ein Computer hängt.", "jalon": "Meilenstein fertig", "livre": "Projekt ausgeliefert", "livre_t": "Der Abschlussbericht ist fertig.", "livre_alertes": "Der Abschlussbericht ist fertig, mit %d Warnung(en) zum Lesen.", "livre_ci": "Die CI von GitHub prüft es: Schlägt sie fehl, behebt Claude das und liefert erneut aus.", "rouvert_ci": "Projekt wieder geöffnet", "rouvert_ci_t": "Die CI von GitHub ist beim ausgelieferten Commit fehlgeschlagen: Claude behebt das und liefert dann erneut aus.", "besoin": "Claude braucht Sie", "appr_titre": "%s, %s: %s", "appr_acces": "Zugriff angefragt", "appr": "Freigabe angefragt", "mdp_titre": "Passwort von Athanor", "mdp_cree_t": "%s hat das Passwort von Athanor festgelegt.", "mdp_change_t": "%s hat das Passwort von Athanor geändert.", "mdp_retire_t": "%s hat das Passwort von Athanor entfernt."},
	"it": {"cle": "Chiave rimossa", "cle_t": "%k non ha più la chiave rimossa: continua con le altre sue chiavi.", "cle_vide_t": "%k non ha più nessuna chiave: aspetta che tu ne scelga una.", "version": "Versione", "version_t": "È pubblicata su GitHub.", "groupe": "Gruppo", "groupe_t": "Tutti i progetti del gruppo sono consegnati e funzionano insieme.", "groupe_muet_t": "Tutti i progetti del gruppo sono consegnati, ma la loro prova insieme non ha dato risultati: apri la missione.", "groupe_accord_t": "La suddivisione dei progetti è pronta: leggila e accettala.", "groupe_question_t": "Il capo principale aspetta la tua risposta.", "b_fait": "Fatto", "b_passer": "Salta", "b_repondre": "Rispondi", "b_accepter": "Accetta", "b_refuser": "Rifiuta", "b_voir": "Vedi", "b_cle_api": "Usa la chiave API", "b_attendre": "Aspetta", "plein": "Tutte le chiavi sono piene", "plein_t": "Ripresa prevista verso le %s.", "plein_sans": "Riprende quando si libera una connessione nelle Impostazioni.", "ok_fait": "Inviato: Claude lo verifica all'inizio del suo prossimo ciclo.", "ok_passer": "Saltata: Claude cerca un'altra strada.", "ok_accepter": "Accettato.", "ok_refuser": "Rifiutato.", "appr_prod_t": "%s · commit %s → %s · %s nuovo/i commit: %s", "durcir": "Rafforza questo server: il piano fisso di Athanor, ogni passo saltato se già in atto.", "s_verif": "il sito non supera la verifica da questo PC", "s_certificat": "il suo certificato scade tra %v giorni", "s_disque": "il disco di %v è pieno al %v %%", "s_memoire": "la memoria di %v è usata al %v %%", "t_retour": "il ritorno alla versione precedente, poi una visita del sito da questo PC", "t_verif": "la distribuzione del commit %[2]s (%[1]s), poi una visita del sito da questo PC", "t_deploi": "la distribuzione del commit %[2]s (%[1]s); la versione servita prima resta online", "m_statique": "sito statico", "t_sante": "%d controlli di fila, a %d minuti di distanza", "incident": "Incidente: %s, %s", "incident_t": "Cosa non ha funzionato: %s. Cosa è stato tentato: %s.", "relais_ok": "Distribuito", "relais_echec": "Distribuzione non riuscita", "appr_prod": "Mettere %s in produzione?", "appr_deploi": "Distribuire %s?", "appr_plan": "Piano per %s", "essai": "Notifiche attive", "essai_t": "Athanor avviserà questo dispositivo quando Claude ha bisogno di te, un traguardo è finito o un computer è bloccato.", "jalon": "Traguardo completato", "livre": "Progetto consegnato", "livre_t": "Il rapporto finale è pronto.", "livre_alertes": "Il rapporto finale è pronto, con %d avviso/i da leggere.", "livre_ci": "La CI di GitHub lo sta verificando: se fallisce, Claude la corregge e riconsegna.", "rouvert_ci": "Progetto riaperto", "rouvert_ci_t": "La CI di GitHub è fallita sul commit consegnato: Claude la corregge, poi riconsegna.", "besoin": "Claude ha bisogno di te", "appr_titre": "%s, %s: %s", "appr_acces": "accesso richiesto", "appr": "approvazione richiesta", "mdp_titre": "Password di Athanor", "mdp_cree_t": "%s ha impostato la password di Athanor.", "mdp_change_t": "%s ha cambiato la password di Athanor.", "mdp_retire_t": "%s ha rimosso la password di Athanor."},
	"pt": {"cle": "Chave removida", "cle_t": "%k já não tem a chave removida: continua com as suas outras chaves.", "cle_vide_t": "%k já não tem nenhuma chave: espera que escolha uma.", "version": "Versão", "version_t": "Está publicada no GitHub.", "groupe": "Grupo", "groupe_t": "Todos os projetos do grupo estão entregues e funcionam em conjunto.", "groupe_muet_t": "Todos os projetos do grupo estão entregues, mas o teste em conjunto não deu resultado: abra a missão.", "groupe_accord_t": "A divisão dos projetos está pronta: leia-a e aceite-a.", "groupe_question_t": "O chefe principal espera a sua resposta.", "b_fait": "Feito", "b_passer": "Saltar", "b_repondre": "Responder", "b_accepter": "Aceitar", "b_refuser": "Recusar", "b_voir": "Ver", "b_cle_api": "Usar a chave API", "b_attendre": "Esperar", "plein": "Todas as chaves estão cheias", "plein_t": "Retoma prevista por volta das %s.", "plein_sans": "Retoma quando uma ligação ficar livre nas Definições.", "ok_fait": "Enviado: o Claude verifica-o no início do próximo ciclo.", "ok_passer": "Saltada: o Claude procura outro caminho.", "ok_accepter": "Aceite.", "ok_refuser": "Recusado.", "appr_prod_t": "%s · commit %s → %s · %s commit(s) novo(s): %s", "durcir": "Reforçar este servidor: o plano fixo do Athanor, cada passo saltado se já estiver aplicado.", "s_verif": "o site falha a verificação a partir deste PC", "s_certificat": "o certificado expira dentro de %v dias", "s_disque": "o disco de %v está a %v %%", "s_memoire": "a memória de %v está usada a %v %%", "t_retour": "o regresso à versão anterior, depois uma visita ao site a partir deste PC", "t_verif": "a implementação do commit %[2]s (%[1]s), depois uma visita ao site a partir deste PC", "t_deploi": "a implementação do commit %[2]s (%[1]s); a versão servida antes continua online", "m_statique": "site estático", "t_sante": "%d verificações seguidas, com %d minutos de intervalo", "incident": "Incidente: %s, %s", "incident_t": "O que falhou: %s. O que foi tentado: %s.", "relais_ok": "Implementado", "relais_echec": "Falha na implementação", "appr_prod": "Pôr %s em produção?", "appr_deploi": "Implementar %s?", "appr_plan": "Plano para %s", "essai": "Notificações ativadas", "essai_t": "O Athanor avisará este dispositivo quando o Claude precisar de si, um marco estiver terminado ou um computador estiver bloqueado.", "jalon": "Marco concluído", "livre": "Projeto entregue", "livre_t": "O relatório final está pronto.", "livre_alertes": "O relatório final está pronto, com %d alerta(s) para ler.", "livre_ci": "A CI do GitHub está a verificá-lo: se falhar, o Claude corrige-a e volta a entregar.", "rouvert_ci": "Projeto reaberto", "rouvert_ci_t": "A CI do GitHub falhou no commit entregue: o Claude corrige-a e depois volta a entregar.", "besoin": "O Claude precisa de si", "appr_titre": "%s, %s: %s", "appr_acces": "acesso pedido", "appr": "aprovação pedida", "mdp_titre": "Palavra-passe do Athanor", "mdp_cree_t": "%s definiu a palavra-passe do Athanor.", "mdp_change_t": "%s alterou a palavra-passe do Athanor.", "mdp_retire_t": "%s retirou a palavra-passe do Athanor."},
}

// methodeLisible (B79): a deployment method as the owner reads it ("static site", Compose, k3s).
func (s *Serveur) methodeLisible(m string) string {
	if m == "statique" {
		return s.textePush("m_statique")
	}
	if m == "compose" {
		return "Compose"
	}
	return m
}

func (s *Serveur) textePush(cle string) string {
	l, ok := textesPush[s.langue()]
	if !ok {
		l = textesPush["en"]
	}
	return l[cle]
}

func (s *Serveur) envoyerPushEssai(a AbonnementPush) error {
	return s.envoyerPush(a, MessagePush{Titre: s.textePush("essai"), Texte: s.textePush("essai_t"), URL: "/#suivi", Tag: "essai"})
}

// surveillerJalonsPush: a milestone ticked, a project delivered: said on the devices with notifications on
// (the first look at each project only learns what is already there).
func (s *Serveur) surveillerJalonsPush() {
	faits := map[string]map[string]bool{}
	livres := map[string]bool{}
	pleins, premier := map[string]string{}, true
	versions := map[string]string{} // the last version said, per project
	for {
		time.Sleep(20 * time.Second)
		s.mu.Lock()
		projets := append([]Projet{}, s.config.Projets...)
		avecPush := false
		for _, a := range s.config.Distance.Appareils {
			avecPush = avecPush || a.Push != nil
		}
		s.mu.Unlock()
		for _, p := range projets {
			if p.Archive || !p.Existe() {
				continue
			}
			// also dates them for the hub's "milestones done today" (hub_stats.go)
			nouveaux := observerPlan(p, faits, fichierJalonsFaits(), time.Now())
			for _, j := range nouveaux {
				if avecPush {
					s.notifierAppareils(MessagePush{Titre: s.textePush("jalon") + " · " + p.Nom, Texte: j.Titre, URL: urlProjet(p.Nom, "suivi"), Tag: "jalon-" + p.Nom})
				}
			}
			if len(nouveaux) > 0 { // M136: the last one only, HEAD holds the others
				s.noterJalonRelais(p, nouveaux[len(nouveaux)-1].Titre, time.Now())
			}
			s.preparerProjet(p)             // M283: its servers, as soon as the plan is known
			s.noterLivraison(p, time.Now()) // M282: read from the pilot's file, livres below only rings
			s.avancerRelais(p, time.Now())
			r, _ := os.ReadFile(filepath.Join(p.Atelier(), "FINAL_REPORT.md"))
			livre := reStatusDonePilote.Match(r)
			if v, vu := livres[p.Dossier]; vu && livre && !v && avecPush {
				texte := s.textePush("livre_t")
				if n := alertesAVoir(alertesRapport(string(r))); n > 0 { // 3.4.0: an alert of the report is said at once
					texte = fmt.Sprintf(s.textePush("livre_alertes"), n)
				}
				if ciALivraison(p.Dossier) { // 3.5.2: delivered now, its CI still to come
					texte += " " + s.textePush("livre_ci")
				}
				s.notifierAppareils(MessagePush{Titre: s.textePush("livre") + " · " + p.Nom, Texte: texte, URL: urlProjet(p.Nom, "livraison"), Tag: "livre-" + p.Nom})
			} else if vu && !livre && v && avecPush && strings.Contains(string(r), ciRouverte) {
				s.notifierAppareils(MessagePush{Titre: s.textePush("rouvert_ci") + " · " + p.Nom, Texte: s.textePush("rouvert_ci_t"), URL: urlProjet(p.Nom, "livraison"), Tag: "livre-" + p.Nom})
			}
			livres[p.Dossier] = livre
		}
		if avecPush { // telephone.go: a running project whose every connection is full
			for _, pv := range s.vuesProjets("") {
				if !pv.Archive {
					s.notifierQuotaPlein(pv, pleins, premier)
					s.notifierVersion(pv, versions, premier)
				}
			}
			premier = false
		}
	}
}
