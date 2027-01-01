package main

// The commands of the projects on their compute servers (serveur_travail.go). `athanor remote` (outil_distant.go), on the
// project's side, writes a request in .athanor/remote; Athanor, which has the key, picks it up, copies the project to the
// server, runs the command and writes its output next to the request. Files, so that it works the same from Claude's
// sandbox, from WSL and in native Windows, and no token is given to the project.
//
//	ID.json       the request, touched every few seconds while `athanor remote` lives
//	ID.reply      where it stands (attente, pret, envoi, en_cours, fini), touched while Athanor follows it
//	ID.send       what to send, written once the reply said what the server already has; with ID.pack and ID.tgz
//	ID.log        the command's output; ID.back.tgz: the files brought back

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	codeIndisponible  = 75       // EX_TEMPFAIL: it did not run on the server
	travauxGardes     = 20       // the last commands shown for each server
	placesTravail     = 4        // commands at the same time on one server, a full check included
	journalMaxTravail = 50 << 20 // and max in scriptSuivreTravail
	reprisesTravail   = 20       // the connections made again for one command
	rameneMax         = 1 << 30
	dureeMaxTravail   = 4 * time.Hour
)

var (
	delaiAbandon      = 45 * time.Second // a request no longer touched: `athanor remote` was stopped
	delaiFileTravail  = 20 * time.Minute // a command that waited this long for its turn runs on this computer
	delaiReprise      = 5 * time.Minute  // a connection lost while a command runs there: tried again this long
	pasReprise        = 10 * time.Second
	delaiPaquet       = 20 * time.Minute // for `athanor remote` to make what is sent
	reIDTravail       = regexp.MustCompile(`^[0-9a-f]{12}$`)
	errTravailLiaison = errors.New("The connection was lost while a command ran")
	errTravailRelance = errors.New("Athanor was restarted while the command ran")
	errTravailOccupe  = errors.New("It stayed busy for 20 minutes")
	errTravailArrete  = errors.New("Stopped by you or by Athanor")
	errTravailCopie   = errors.New("The project could not be copied to it")
	errTravailGit     = errors.New("git is missing there and could not be installed (sudo asks for a password)")
)

// demandeTravail: ID.json.
type demandeTravail struct {
	T        time.Time `json:"t"`
	Commande string    `json:"commande"`
	Copie    string    `json:"copie,omitempty"` // a sub-agent's copy of the project (.athanor/work/M12)
	Sur      string    `json:"sur,omitempty"`
	Seul     bool      `json:"seul,omitempty"`
	Ramener  []string  `json:"ramener,omitempty"`
}

// reponseTravail: ID.reply.
type reponseTravail struct {
	Etat    string `json:"etat"`
	Serveur string `json:"serveur,omitempty"`
	Raison  string `json:"raison,omitempty"` // attente: what it waits for; fini: why it did not run there
	Code    int    `json:"code"`
	Tete    string `json:"tete,omitempty"`    // the commit already there
	Atelier string `json:"atelier,omitempty"` // the state of the workshop's tools already there
	Ramene  bool   `json:"ramene,omitempty"`
}

// envoiTravail: ID.send.
type envoiTravail struct {
	Commit  string `json:"commit"`
	Paquet  bool   `json:"paquet"`
	Atelier string `json:"atelier,omitempty"` // "" when the tools there are up to date
	Erreur  string `json:"erreur,omitempty"`
}

// travailDistant: a command under way on a server, or one of the last.
type travailDistant struct {
	ID       string    `json:"id"`
	Serveur  string    `json:"-"`
	Projet   string    `json:"projet"`
	Commande string    `json:"commande"`
	Etat     string    `json:"etat"` // pret | envoi | en_cours | fini
	Raison   string    `json:"raison,omitempty"`
	Code     int       `json:"code"`
	Debut    time.Time `json:"debut"`
	Fin      time.Time `json:"fin,omitzero"`
	seul     bool
	dossier  string // its folder in ~/athanor
	fin      string // the end of its output, once finished
	pr       Projet
	annuler  context.CancelFunc
}

type travauxServeurs struct {
	sync.Mutex
	etats   map[string]etatTravail
	sondes  map[string]time.Time
	liste   []*travailDistant
	faits   map[string]bool // the requests carried out: never taken again while their files go
	publies map[string]bool // the projects that had a compute server at the last look
	tours   int
}

// travauxFond (main.go).
func (s *Serveur) travauxFond() {
	for range time.Tick(time.Second) {
		s.avancerTravaux()
	}
}

type attenteTravail struct {
	pr      Projet
	id      string
	d       demandeTravail
	offerts []ServeurInventaire
}

func (s *Serveur) avancerTravaux() {
	liste, err := lireServeurs()
	if err != nil {
		return
	}
	liste = slices.DeleteFunc(liste, func(x ServeurInventaire) bool { return x.Travail == nil })
	s.travaux.Lock()
	premier := s.travaux.tours == 0
	s.travaux.tours++
	rien := len(liste) == 0 && len(s.travaux.publies) == 0 && !premier
	s.travaux.Unlock()
	if rien {
		return
	}
	s.mu.Lock()
	projets := slices.Clone(s.config.Projets)
	s.mu.Unlock()
	var file []attenteTravail
	publies, actifs := map[string]bool{}, map[string]bool{}
	for _, pr := range projets {
		l := serveursDuProjet(liste, pr.Nom)
		if pr.Archive {
			l = nil
		}
		if len(l) > 0 || premier || s.travaux.publies[pr.Nom] { // publies: this goroutine's alone
			s.publierTravail(pr, l)
		}
		if len(l) == 0 {
			continue
		}
		publies[pr.Nom] = true
		file = append(file, s.demandesTravail(pr, l)...)
		if pr.PiloteActif() {
			for _, x := range l {
				actifs[x.ID] = true
			}
		}
	}
	s.travaux.publies = publies
	for _, x := range liste {
		if s.aSonder(x.ID, actifs[x.ID]) {
			go s.sonderTravail(x)
		}
	}
	slices.SortFunc(file, func(a, b attenteTravail) int { return cmp.Or(a.d.T.Compare(b.d.T), cmpTexte(a.id, b.id)) })
	for _, a := range file {
		s.placerTravail(a)
	}
}

// aSonder: a server whose projects work, or that is on the screen, is looked at every two minutes (30 s when it cannot be
// used), the others once.
func (s *Serveur) aSonder(id string, actif bool) bool {
	if !sondeAuto {
		return false
	}
	s.travaux.Lock()
	defer s.travaux.Unlock()
	d, vu := s.travaux.sondes[id]
	delai := delaiSondeActive
	if s.travaux.etats[id].Raison != "" {
		delai = delaiSondePanne
	}
	if vu && (!actif || time.Since(d) < delai) {
		return false
	}
	if s.travaux.sondes == nil {
		s.travaux.sondes = map[string]time.Time{}
	}
	s.travaux.sondes[id] = time.Now()
	return true
}

// resonderTravail: the vault has just opened: the compute servers that could not be used are looked at within a second,
// not at their next turn.
func (s *Serveur) resonderTravail() {
	s.travaux.Lock()
	defer s.travaux.Unlock()
	for id, e := range s.travaux.etats {
		if e.Raison != "" {
			delete(s.travaux.sondes, id)
		}
		if e.Raison == errCoffreVerrouille.Error() {
			delete(s.travaux.etats, id) // a first contact again
		}
	}
}

// demandesTravail: the project's requests that wait for a place; those abandoned are stopped or cleaned.
func (s *Serveur) demandesTravail(pr Projet, offerts []ServeurInventaire) (l []attenteTravail) {
	r, err := ouvrirAtelier(pr)
	if err != nil {
		return nil
	}
	defer r.Close()
	d, err := r.Open(dossierDistant)
	if err != nil {
		return nil
	}
	noms, _ := d.Readdirnames(500)
	d.Close()
	for _, n := range noms {
		id, ext, _ := strings.Cut(n, ".")
		if !reIDTravail.MatchString(id) {
			continue
		}
		f := dossierDistant + "/" + id
		st, err := r.Lstat(f + ".json")
		vivant := err == nil && time.Since(st.ModTime()) < delaiAbandon
		t := s.travailActif(id)
		if !vivant {
			if t != nil {
				t.annuler()
			} else if i, e := r.Lstat(dossierDistant + "/" + n); e == nil && time.Since(i.ModTime()) > delaiAbandon {
				_ = r.Remove(dossierDistant + "/" + n)
			}
			continue
		}
		if ext != "json" || s.travailFait(id) {
			continue
		}
		if t != nil {
			_ = r.Chtimes(f+".reply", time.Now(), time.Now()) // Athanor is still there
			continue
		}
		var x demandeTravail
		if lireJSONRacine(r, f+".json", &x) != nil || strings.TrimSpace(x.Commande) == "" {
			continue
		}
		var rep reponseTravail
		if lireJSONRacine(r, f+".reply", &rep) == nil && rep.Etat != "attente" {
			if rep.Etat != "fini" {
				_ = ecrireJSONRacine(r, f+".reply", reponseTravail{Etat: "fini", Code: codeIndisponible, Raison: errTravailRelance.Error()})
			}
			continue
		}
		l = append(l, attenteTravail{pr, id, x, offerts})
	}
	return l
}

func lireJSONRacine(r *os.Root, nom string, v any) error {
	st, err := r.Lstat(nom)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return errors.New("not a regular file")
	}
	b, err := r.ReadFile(nom)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// ecrireJSONRacine: written beside, then put in place, never read half written.
func ecrireJSONRacine(r *os.Root, nom string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err = r.WriteFile(nom+".tmp", b, 0o644); err != nil {
		return err
	}
	for i := 0; ; i++ { // Windows refuses it while the other side reads
		if err = r.Rename(nom+".tmp", nom); err == nil || i == 20 {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *Serveur) travailActif(id string) *travailDistant {
	s.travaux.Lock()
	defer s.travaux.Unlock()
	if i := slices.IndexFunc(s.travaux.liste, func(t *travailDistant) bool { return t.ID == id && t.Fin.IsZero() }); i >= 0 {
		return s.travaux.liste[i]
	}
	return nil
}

func (s *Serveur) travailFait(id string) bool {
	s.travaux.Lock()
	defer s.travaux.Unlock()
	return s.travaux.faits[id]
}

// arreterTravaux: those chosen are cut on their server (unlinked, the emergency stop).
func (s *Serveur) arreterTravaux(choisi func(*travailDistant) bool) {
	s.travaux.Lock()
	defer s.travaux.Unlock()
	for _, t := range s.travaux.liste {
		if t.Fin.IsZero() && choisi(t) {
			t.annuler()
		}
	}
}

// placerTravail: the server takes the command when it answers and has a place; otherwise its reply says what it waits
// for, or why it has to run on this computer.
func (s *Serveur) placerTravail(a attenteTravail) {
	r, err := ouvrirAtelier(a.pr)
	if err != nil {
		return
	}
	defer r.Close()
	repondre := func(x reponseTravail) {
		_ = ecrireJSONRacine(r, dossierDistant+"/"+a.id+".reply", x)
	}
	complet := a.d.Seul
	var raisons []string
	attend := ""
	s.travaux.Lock()
	for _, srv := range a.offerts {
		if a.d.Sur != "" && !strings.EqualFold(a.d.Sur, srv.Nom) {
			continue
		}
		e := s.travaux.etats[srv.ID]
		// a disk that is full is emptied by a command run there: only the checks are refused
		if e.Raison != "" && (e.Raison != errDisquePlein.Error() || complet) && time.Since(e.Vu) < delaiSondeActive/2 {
			raisons = append(raisons, srv.Nom+": "+e.Raison)
			continue
		}
		dossiers, n, pris := map[string]bool{}, 0, (*travailDistant)(nil)
		for _, t := range s.travaux.liste {
			if t.Serveur != srv.ID || !t.Fin.IsZero() {
				continue
			}
			n++
			dossiers[t.dossier] = true
			if t.seul {
				pris = t
			}
		}
		if complet && pris != nil {
			attend = fmt.Sprintf("%s runs a full check on %s since %s", pris.Projet, srv.Nom, pris.Debut.Local().Format("15:04"))
			continue
		}
		if n >= placesTravail {
			attend = fmt.Sprintf("%d commands already run on %s", n, srv.Nom)
			continue
		}
		base := dossierServeur(a.pr.Nom, a.d.Copie)
		dossier := base
		for i := 2; dossiers[dossier]; i++ { // a command under way keeps its copy as it is: this one has its own
			dossier = base + "--" + strconv.Itoa(i)
		}
		ctx, annuler := context.WithCancel(context.Background())
		t := &travailDistant{ID: a.id, Serveur: srv.ID, Projet: a.pr.Nom, Commande: a.d.Commande, Etat: "pret", Debut: time.Now(), seul: complet, dossier: dossier, pr: a.pr, annuler: annuler}
		s.travaux.liste = append(s.travaux.liste, t)
		s.travaux.Unlock()
		go s.executerTravail(ctx, srv, t, a.d)
		return
	}
	s.travaux.Unlock()
	switch {
	case attend != "" && time.Since(a.d.T) < delaiFileTravail:
		repondre(reponseTravail{Etat: "attente", Raison: attend})
	case attend != "":
		repondre(reponseTravail{Etat: "fini", Code: codeIndisponible, Raison: errTravailOccupe.Error()})
	case len(raisons) == 0:
		repondre(reponseTravail{Etat: "fini", Code: codeIndisponible, Raison: "no compute server named " + a.d.Sur})
	default:
		repondre(reponseTravail{Etat: "fini", Code: codeIndisponible, Raison: strings.Join(raisons, "; ")})
	}
}

var reHorsNom = regexp.MustCompile(`[^a-z0-9]+`)

// dossierServeur: the project's folder in ~/athanor, readable by the owner in a terminal.
func dossierServeur(projet, copie string) string {
	n := strings.Trim(reHorsNom.ReplaceAllString(strings.ToLower(projet), "-"), "-")
	if n == "" {
		n = "project-" + hex.EncodeToString([]byte(projet))[:min(12, 2*len(projet))]
	}
	if copie != "" {
		n += "--" + strings.ToLower(copie)
	}
	return n
}

// scriptPlaceTravail: what an earlier Athanor left running is stopped, git is installed when missing, and the project's folder
// says what it already has. A server that restarted may have given the same pid to something else: left alone. $1: the folder; $2: the commands under way.
const scriptPlaceTravail = `cd && mkdir -p athanor/.run && cd athanor || exit 1
for f in .run/*; do [ -f "$f" ] || continue; i=${f#.run/}; case " $2 " in *" ${i%%.*} "*) ;; *) case $i in *.*) rm -f "$f"; continue ;; esac; p=$(cat "$f"); [ "$(cat "/proc/$p/comm" 2>/dev/null)" = timeout ] && kill -TERM "$p" 2>/dev/null; rm -f "$f" ;; esac; done
if ! command -v git >/dev/null 2>&1; then
  S=; [ "$(id -u)" = 0 ] || S="sudo -n"
  { $S apt-get update && $S env DEBIAN_FRONTEND=noninteractive apt-get install -y git || $S dnf install -y git || $S apk add git bash; } >/dev/null 2>&1
fi
command -v git >/dev/null 2>&1 || exit 9
mkdir -p "$1" && cd "$1" || exit 1
[ -d .git ] || git init -q . 2>/dev/null || exit 1
echo '/.athanor/' > .git/info/exclude
echo "tete=$(git rev-parse -q --verify HEAD)"
echo "atelier=$(cat .git/athanor-workshop 2>/dev/null)"`

const scriptPaquetTravail = `cd ~/athanor/"$1" && git index-pack --stdin --fix-thin >/dev/null`

const scriptOutilsTravail = `cd ~/athanor/"$1" && mkdir -p .athanor && tar -xzf - -C .athanor --no-same-owner && echo "$2" > .git/athanor-workshop`

// scriptPoserTravail: the copy is the commit exactly, its ignored files kept; what a container wrote as root is taken back first.
const scriptPoserTravail = `cd ~/athanor/"$1" || exit 1
git reset -q --hard "$2" 2>/dev/null && git clean -fdq 2>/dev/null || {
  S=; [ "$(id -u)" = 0 ] || S="sudo -n"
  $S chown -R "$(id -u):$(id -g)" . 2>/dev/null; git reset -q --hard "$2" && git clean -fdq; } || exit 1
mkdir -p .athanor/.verif .athanor/logs; git gc --auto -q 2>/dev/null; exit 0`

// scriptLancerTravail: the command runs on its own, its output in a file there: a connection cut does not touch it, and
// scriptSuivreTravail comes back to it. Its pid is kept, to stop it; a stop reaches the whole group.
// Replaced commits are not followed: a project that grafted its history itself, before it was sent, would get a loop.
const scriptLancerTravail = `exec 2>/dev/null; cd ~/athanor/"$1" || exit 3
export PROJECT="$PWD" ATHANOR_REMOTE=1 GIT_NO_REPLACE_OBJECTS=1
r=~/athanor/.run/"$2"; rm -f "$r" "$r".*; : >"$r.log" || exit 3
( timeout -k 30 "$3" bash -lc 'cd "$PROJECT" && eval "$1"' _ "$4" & p=$!; echo $p >"$r"
wait $p; echo $? >"$r.tmp"; mv "$r.tmp" "$r.code"; rm -f "$r" ) >>"$r.log" 2>&1 </dev/null &
echo $! >"$r.pid"; cat /proc/sys/kernel/random/boot_id >"$r.boot"; set -- "$2" 0
` + scriptSuivreTravail

// scriptSuivreTravail: the output of the command $1 from the byte $2 on, until its end (0) or until nothing is left of it (3: the
// server restarted). Beyond what is kept here, its file is emptied: a command that never stops writing does not fill the disk.
const scriptSuivreTravail = `exec 2>/dev/null; r=~/athanor/.run/"$1"; n=$2; max=52428800
[ -f "$r.code" ] || [ "$(cat "$r.boot")" = "$(cat /proc/sys/kernel/random/boot_id)" ] || exit 3
while :; do
  fin=; [ -f "$r.code" ] && fin=1
  vif=; kill -0 "$(cat "$r.pid")" && vif=1
  [ -f "$r.log" ] || exit 3
  s=$(wc -c <"$r.log"); [ "$s" -le $max ] || s=$max
  if [ "$s" -gt "$n" ]; then tail -c +$((n+1)) "$r.log" | head -c $((s-n)); n=$s; fi
  [ "$n" -lt $max ] || : >"$r.log"
  [ -z "$fin" ] || exit 0
  [ -n "$vif" ] || [ -f "$r.code" ] || exit 3
  sleep 0.5
done`

const (
	scriptCodeTravail    = `cat ~/athanor/.run/"$1".code`
	scriptArreterTravail = `kill -TERM "$(cat ~/athanor/.run/"$1")"`
)

const scriptRamenerTravail = `cd ~/athanor/"$1" && shift && for f; do [ -e "$f" ] || { echo "missing: $f" >&2; exit 2; }; done && tar -czf - -- "$@"`

// executerTravail: the copy, the command, what is brought back; the reply always ends with fini.
func (s *Serveur) executerTravail(ctx context.Context, srv ServeurInventaire, t *travailDistant, d demandeTravail) {
	defer t.annuler()
	rep := reponseTravail{Etat: "fini", Serveur: srv.Nom, Code: codeIndisponible}
	err := s.derouleTravail(ctx, srv, t, d, &rep)
	if err != nil {
		rep.Raison, rep.Code = err.Error(), codeIndisponible
	}
	fin := ""
	if r, e := ouvrirAtelier(t.pr); e == nil {
		fin = finJournal(r, t.ID)
		_ = ecrireJSONRacine(r, dossierDistant+"/"+t.ID+".reply", rep)
		r.Close()
	}
	s.travaux.Lock()
	if s.travaux.faits == nil {
		s.travaux.faits = map[string]bool{}
	}
	s.travaux.faits[t.ID] = true
	t.Etat, t.Code, t.Raison, t.Fin, t.fin = "fini", rep.Code, rep.Raison, time.Now(), fin
	n := 0
	for i := len(s.travaux.liste) - 1; i >= 0; i-- { // the last ones of this server only
		if x := s.travaux.liste[i]; x.Serveur == t.Serveur && !x.Fin.IsZero() {
			if n++; n > travauxGardes {
				s.travaux.liste = slices.Delete(s.travaux.liste, i, i+1)
			}
		}
	}
	s.travaux.Unlock()
	res := "code " + strconv.Itoa(rep.Code)
	if rep.Raison != "" {
		res = rep.Raison
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: t.Projet, Vers: "servers", Projet: t.Projet, Action: "commande sur le serveur de calcul " + srv.Nom, Resultat: s.masquerSecrets(tronquerRunes(d.Commande, 300)) + " → " + res})
}

func (s *Serveur) derouleTravail(ctx context.Context, srv ServeurInventaire, t *travailDistant, d demandeTravail, rep *reponseTravail) error {
	r, err := ouvrirAtelier(t.pr)
	if err != nil {
		return err
	}
	defer r.Close()
	f := dossierDistant + "/" + t.ID
	etape := func(x reponseTravail) error {
		s.travaux.Lock()
		t.Etat = x.Etat
		s.travaux.Unlock()
		x.Serveur = srv.Nom
		return ecrireJSONRacine(r, f+".reply", x)
	}
	// said at once: on a new machine, connecting and installing git take longer than `athanor remote` waits for a first sign
	if err = ecrireJSONRacine(r, f+".reply", reponseTravail{Etat: "attente", Raison: srv.Nom + " gets ready", Serveur: srv.Nom}); err != nil {
		return err
	}
	c, err := s.connecterTravail(ctx, srv)
	if err != nil {
		s.noterEtatTravail(srv.ID, etatTravail{}, err)
		return err
	}
	defer func() { c.Close() }() // the last one
	perdu := surveillerLiaison(ctx, c)
	// echec: why a step failed: the server that no longer answers, or the step's own reason
	echec := func(err, raison error) error {
		if ctx.Err() == nil && (perdu() || err != nil) {
			s.noterEtatTravail(srv.ID, etatTravail{}, errTravailLiaison)
			return errTravailLiaison
		}
		return raison
	}
	e := s.etatTravailDe(srv.ID)
	if e.Raison != "" || e.Systeme == "" {
		if e = s.sonderSur(ctx, c, srv); e.Raison == errDisquePlein.Error() && t.seul {
			return errDisquePlein
		}
	}
	p, err := executerSSH(ctx, c, scriptShell(false, scriptPlaceTravail, t.dossier, s.idsTravaux(srv.ID)), nil, 10*time.Minute)
	if err != nil || p.Code != 0 {
		if err == nil && p.Code == 9 {
			s.noterEtatTravail(srv.ID, etatTravail{}, errTravailGit)
			return errTravailGit
		}
		return echec(err, errTravailCopie)
	}
	v := lignesCles(p.Sortie)
	if err = etape(reponseTravail{Etat: "pret", Tete: v["tete"], Atelier: v["atelier"]}); err != nil {
		return err
	}
	var env envoiTravail
	for debut := time.Now(); lireJSONRacine(r, f+".send", &env) != nil; time.Sleep(200 * time.Millisecond) {
		if ctx.Err() != nil || time.Since(debut) > delaiPaquet {
			return errTravailCopie
		}
	}
	if env.Erreur != "" {
		return errors.New(env.Erreur)
	}
	if !reEmpreinteGit.MatchString(env.Commit) || env.Atelier != "" && !reEmpreinteGit.MatchString(env.Atelier) {
		return errTravailCopie
	}
	_ = etape(reponseTravail{Etat: "envoi"})
	envoyer := func(nom, script string, args ...string) error {
		o, err := ouvrirRegulier(r, nom)
		if err != nil {
			return errTravailCopie
		}
		defer o.Close()
		x, err := executerSSH(ctx, c, scriptShell(false, script, args...), o, time.Hour)
		if err != nil || x.Code != 0 {
			return echec(err, fmt.Errorf("%w: %s", errTravailCopie, tronquerRunes(strings.TrimSpace(string(x.Sortie)), 300)))
		}
		return nil
	}
	if env.Paquet {
		if err = envoyer(f+".pack", scriptPaquetTravail, t.dossier); err != nil {
			return err
		}
	}
	if env.Atelier != "" {
		if err = envoyer(f+".tgz", scriptOutilsTravail, t.dossier, env.Atelier); err != nil {
			return err
		}
	}
	if p, err = executerSSH(ctx, c, scriptShell(false, scriptPoserTravail, t.dossier, env.Commit), nil, 30*time.Minute); err != nil || p.Code != 0 {
		return echec(err, fmt.Errorf("%w: %s", errTravailCopie, tronquerRunes(strings.TrimSpace(string(p.Sortie)), 300)))
	}
	journal, err := r.OpenFile(f+".log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer journal.Close()
	if err = etape(reponseTravail{Etat: "en_cours"}); err != nil {
		return err
	}
	// reprendre: the connection made again, the command going on there meanwhile; false when the server stays away
	reprendre := func() bool {
		s.noterEtatTravail(srv.ID, etatTravail{}, errTravailLiaison)
		_ = etape(reponseTravail{Etat: "en_cours", Raison: errTravailLiaison.Error()})
		c.Close()
		for fin := time.Now().Add(delaiReprise); ctx.Err() == nil && time.Now().Before(fin); {
			if n, err := s.connecterTravail(ctx, srv); err == nil {
				c, perdu = n, surveillerLiaison(ctx, n)
				s.sonderSur(ctx, c, srv)
				_ = etape(reponseTravail{Etat: "en_cours"})
				return true
			}
			select {
			case <-ctx.Done():
			case <-time.After(pasReprise):
			}
		}
		return false
	}
	flux := &limiteurFlux{w: journal, reste: journalMaxTravail}
	suite, code := scriptShell(false, scriptLancerTravail, t.dossier, t.ID, strconv.Itoa(int(dureeMaxTravail/time.Second)), d.Commande), -1
	for reprises := 0; code < 0; reprises++ {
		x, err := suivreSSH(ctx, c, suite, nil, flux, dureeMaxTravail+time.Minute)
		if err == nil && x == 0 {
			if p, err = executerSSH(ctx, c, scriptShell(false, scriptCodeTravail, t.ID), nil, 40*time.Second); err == nil {
				if n, err := strconv.Atoi(strings.TrimSpace(string(p.Sortie))); err == nil {
					code = n
					continue
				}
			}
		}
		if ctx.Err() != nil {
			arret, fin := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
			_, _ = executerSSH(arret, c, scriptShell(false, scriptArreterTravail, t.ID), nil, 20*time.Second)
			fin()
			return errTravailArrete
		}
		if err == nil && x == 3 || reprises == reprisesTravail || !reprendre() {
			if ctx.Err() != nil {
				return errTravailArrete
			}
			return errTravailLiaison
		}
		suite = scriptShell(false, scriptSuivreTravail, t.ID, strconv.Itoa(flux.ecrits()))
	}
	if len(d.Ramener) > 0 {
		if o, err := r.OpenFile(f+".back.tgz", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
			x, err := suivreSSH(ctx, c, scriptShell(false, scriptRamenerTravail, append([]string{t.dossier}, d.Ramener...)...)+" 2>/dev/null", nil, &limiteurFlux{w: o, reste: rameneMax, strict: true}, time.Hour)
			rep.Ramene = o.Close() == nil && err == nil && x == 0
		}
	}
	rep.Code = code
	s.sonderSur(ctx, c, srv) // its disk after the run
	return nil
}

// limiteurFlux: at most reste bytes; beyond, the rest is dropped, or refused (strict). Both outputs of a command write in it.
type limiteurFlux struct {
	sync.Mutex
	w      io.Writer
	reste  int
	strict bool
}

// ecrits: what went through, of journalMaxTravail.
func (l *limiteurFlux) ecrits() int {
	l.Lock()
	defer l.Unlock()
	return journalMaxTravail - l.reste
}

func (l *limiteurFlux) Write(p []byte) (int, error) {
	l.Lock()
	defer l.Unlock()
	n := min(len(p), l.reste)
	l.reste -= n
	if _, err := l.w.Write(p[:n]); err != nil {
		return 0, err
	}
	if n < len(p) && l.strict {
		return n, io.ErrShortWrite
	}
	return len(p), nil
}

var reEmpreinteGit = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

func ouvrirRegulier(r *os.Root, nom string) (*os.File, error) {
	if st, err := r.Lstat(nom); err != nil || !st.Mode().IsRegular() {
		return nil, cmpOrErreur(err, os.ErrPermission)
	}
	return r.Open(nom)
}

func (s *Serveur) idsTravaux(srv string) string {
	s.travaux.Lock()
	defer s.travaux.Unlock()
	var l []string
	for _, t := range s.travaux.liste {
		if t.Serveur == srv && t.Fin.IsZero() {
			l = append(l, t.ID)
		}
	}
	return strings.Join(l, " ")
}

// surveillerLiaison: a server gone without a word (switched off, network cut) has its connection closed, so that what runs
// on it ends here; perdu says it happened.
func surveillerLiaison(ctx context.Context, c *ssh.Client) (perdu func() bool) {
	fini := make(chan struct{})
	go func() { _ = c.Wait(); close(fini) }()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-fini:
				return
			case <-time.After(delaiKeepalive):
			}
			rep := make(chan error, 1)
			go func() { _, _, err := c.SendRequest("keepalive@openssh.com", true, nil); rep <- err }()
			select {
			case <-rep:
			case <-time.After(2 * delaiKeepalive): // a machine at full load answers late
				c.Close()
				return
			}
		}
	}()
	return func() bool {
		select {
		case <-fini:
			return true
		default:
			return false
		}
	}
}

const finJournalMax = 32 << 10

// finJournal: the end of the command's output.
func finJournal(r *os.Root, id string) string {
	o, err := ouvrirRegulier(r, dossierDistant+"/"+id+".log")
	if err != nil {
		return ""
	}
	defer o.Close()
	if st, err := o.Stat(); err == nil && st.Size() > finJournalMax {
		_, _ = o.Seek(-finJournalMax, io.SeekEnd)
	}
	b, _ := io.ReadAll(io.LimitReader(o, finJournalMax))
	return strings.ToValidUTF8(string(b), "")
}

// VueTravail: a compute server on the page.
type VueTravail struct {
	etatTravail
	Contact bool             `json:"contact,omitempty"` // the first contact is under way: neither available nor unavailable yet
	Travaux []travailDistant `json:"travaux"`           // newest first
}

func (s *Serveur) vueTravaux(liste []ServeurInventaire) map[string]VueTravail {
	v := map[string]VueTravail{}
	for _, x := range liste {
		if x.Travail == nil {
			continue
		}
		s.travaux.Lock()
		w := VueTravail{etatTravail: s.travaux.etats[x.ID], Travaux: []travailDistant{}}
		w.Contact = w.Vu.IsZero()
		for _, t := range slices.Backward(s.travaux.liste) {
			if t.Serveur == x.ID {
				w.Travaux = append(w.Travaux, *t)
			}
		}
		s.travaux.Unlock()
		for i := range w.Travaux {
			w.Travaux[i].Commande = s.masquerSecrets(tronquerRunes(w.Travaux[i].Commande, 500))
		}
		v[x.ID] = w
	}
	return v
}

// SuiviTravail: a compute server on the project's Overview: its state, and the project's own commands under way.
type SuiviTravail struct {
	ID      string           `json:"id"`
	Nom     string           `json:"nom"`
	Raison  string           `json:"raison,omitempty"`
	Contact bool             `json:"contact,omitempty"`
	Travaux []travailDistant `json:"travaux,omitempty"`
}

func (s *Serveur) suiviTravail(projet string) (l []SuiviTravail) {
	liste, err := lireServeurs()
	if err != nil || !slices.ContainsFunc(liste, func(x ServeurInventaire) bool { return x.Travail != nil }) {
		return nil
	}
	pris := serveursDuProjet(liste, projet)
	v := s.vueTravaux(pris)
	for _, x := range pris {
		l = append(l, SuiviTravail{x.ID, x.Nom, v[x.ID].Raison, v[x.ID].Contact, slices.DeleteFunc(v[x.ID].Travaux, func(t travailDistant) bool { return t.Projet != projet || !t.Fin.IsZero() })})
	}
	return l
}

// apiTravailSortie: GET /api/serveurs/{id}/travaux/{travail}: the end of its output, live.
func (s *Serveur) apiTravailSortie(w http.ResponseWriter, r *http.Request) {
	s.travaux.Lock()
	i := slices.IndexFunc(s.travaux.liste, func(t *travailDistant) bool { return t.ID == r.PathValue("travail") && t.Serveur == r.PathValue("id") })
	if i < 0 {
		s.travaux.Unlock()
		s.erreur(w, http.StatusNotFound, "This command is no longer kept")
		return
	}
	t := *s.travaux.liste[i]
	s.travaux.Unlock()
	if t.Fin.IsZero() {
		if a, err := ouvrirAtelier(t.pr); err == nil {
			t.fin = finJournal(a, t.ID)
			a.Close()
		}
	}
	s.ecrireJSON(w, map[string]any{"travail": t, "sortie": s.masquerSecrets(t.fin)})
}
