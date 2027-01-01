package main

// Compute servers: a server of the inventory given to projects, or to a whole mission, for their tests and heavy work, so
// that the memory and the processor of this computer stay free. The owner says in plain words what it is for (no
// graphics card, "do not touch that"); inside those words Claude has a free hand on it. Never a server in production.
// The commands go through Athanor (serveur_travail_moteur.go, `athanor remote` in outil_distant.go): a project never sees
// the server's key. When the server cannot be used, the same command runs on this computer and the reason is shown.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
)

// TravailServeur: what a compute server is for, and for whom.
type TravailServeur struct {
	Usage    string   `json:"usage"`
	Projets  []string `json:"projets"`
	Missions []string `json:"missions"`         // the multi-project missions (their id): every project linked to one
	Exclus   []string `json:"exclus,omitempty"` // the projects of these missions left on this computer
}

// pour: projet may use the server; mission: the one it is linked to, "" when alone.
func (t *TravailServeur) pour(projet, mission string) bool {
	la := func(x string) bool { return strings.EqualFold(x, projet) }
	return t != nil && (slices.ContainsFunc(t.Projets, la) ||
		mission != "" && slices.Contains(t.Missions, mission) && !slices.ContainsFunc(t.Exclus, la))
}

// etatTravail: what the last look at a compute server learnt.
type etatTravail struct {
	Vu      time.Time `json:"vu,omitzero"`
	Raison  string    `json:"raison"` // why it cannot be used; "" when it can
	Systeme string    `json:"systeme"`
	Coeurs  int       `json:"coeurs"`
	Memoire int       `json:"memoire_go"`
	Disque  int       `json:"disque_go"` // free
	Docker  bool      `json:"docker"`
	Sudo    bool      `json:"sudo"` // root, or sudo without a password
}

const (
	dossierDistant   = "remote"                  // in .athanor: the commands sent to a compute server
	fichierRepli     = dossierDistant + "/local" // the last command could not run there: this computer, for dureeRepli
	dureeRepli       = 15 * time.Minute
	fichierOfferts   = dossierDistant + "/servers.json" // the compute servers of this project, written by Athanor
	delaiSondeActive = 2 * time.Minute                  // a server whose projects work, or that is on the screen, is looked at this often
	delaiSondePanne  = 30 * time.Second                 // and one that cannot be used
	usageMax         = 4000
)

// serveurOffert: a compute server as the project's side sees it (the pilot's instructions, `athanor remote`).
type serveurOffert struct {
	ID    string `json:"id"`
	Nom   string `json:"nom"`
	Usage string `json:"usage"`
	etatTravail
	Occupe string `json:"occupe,omitempty"` // why a check cannot start there now: "Daemon has it to itself"
}

var (
	errTravailProd    = errors.New("A production server cannot be a compute server: on a compute server the AI may change or erase everything")
	errTravailDeploie = errors.New("A deployment uses this server: it cannot be a compute server, where the AI may change or erase everything")
	errDeploieTravail = errors.New("This is a compute server, where the AI may change or erase everything: it cannot serve a deployment")
	errTravailUsage   = errors.New("Say what this server is for (4000 characters at most)")
	errDisquePlein    = errors.New("Its disk is almost full (less than 1 GB free)")
)

// serveursDuProjet: the compute servers nom may use, in the inventory's order.
func serveursDuProjet(liste []ServeurInventaire, nom string) []ServeurInventaire {
	l, _ := groupeDe(nom)
	return slices.DeleteFunc(slices.Clone(liste), func(x ServeurInventaire) bool { return !x.Travail.pour(nom, l.Mission) })
}

// apiServeurTravail: POST /api/serveurs/{id}/travail {actif, usage, projets, missions, exclus, mot_de_passe}: what it is for and who
// uses it, as a whole. Giving it to one more project or mission needs the owner's proof: Claude has a free hand on it.
func (s *Serveur) apiServeurTravail(w http.ResponseWriter, r *http.Request) {
	var c struct {
		TravailServeur
		Actif      bool   `json:"actif"`
		MotDePasse string `json:"mot_de_passe"`
	}
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	liste, err := lireServeurs()
	i := slices.IndexFunc(liste, func(x ServeurInventaire) bool { return x.ID == r.PathValue("id") })
	if err != nil || i < 0 {
		s.erreurServeurs(w, cmpOrErreur(err, errServeurInconnu))
		return
	}
	var neuf *TravailServeur
	if c.Actif {
		if neuf, err = s.travailValide(c.TravailServeur); err == nil {
			switch {
			case slices.Contains(liste[i].Roles, "prod"):
				err = errTravailProd
			case len(s.acces.UtilisationsServeurs()[liste[i].ID]) > 0:
				err = errTravailDeploie
			}
		}
		if err != nil {
			s.erreur(w, http.StatusBadRequest, err.Error())
			return
		}
		avant := liste[i].Travail
		gagne := func(x string) bool { l, _ := groupeDe(x); return neuf.pour(x, l.Mission) && !avant.pour(x, l.Mission) }
		donne := avant == nil || slices.ContainsFunc(append(slices.Clone(neuf.Projets), avant.Exclus...), gagne) ||
			slices.ContainsFunc(neuf.Missions, func(x string) bool { return !slices.Contains(avant.Missions, x) })
		if donne && !s.preuveServeur(w, r, c.MotDePasse, "serveur de calcul refusé", liste[i].Nom) {
			return
		}
	}
	var rendu ServeurInventaire
	err = modifierServeurs(func(l []ServeurInventaire) ([]ServeurInventaire, error) {
		i := slices.IndexFunc(l, func(x ServeurInventaire) bool { return x.ID == r.PathValue("id") })
		if i < 0 {
			return nil, errServeurInconnu
		}
		l[i].Travail = neuf
		rendu = l[i]
		return l, nil
	})
	if err != nil {
		s.erreurServeurs(w, err)
		return
	}
	res := rendu.Nom + ": arrêté"
	if neuf != nil {
		res = fmt.Sprintf("%s: %s", rendu.Nom, strings.Join(append(slices.Clone(neuf.Projets), neuf.Missions...), ", "))
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "servers", Action: "serveur de calcul", Resultat: res})
	s.arreterTravaux(func(t *travailDistant) bool { // what a project no longer linked still runs there
		l, _ := groupeDe(t.Projet)
		return t.Serveur == rendu.ID && !neuf.pour(t.Projet, l.Mission)
	})
	if neuf != nil {
		go s.sonderTravail(rendu)
	}
	s.ecrireJSON(w, map[string]any{"serveur": rendu})
}

func cmpOrErreur(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// travailValide: the names as the configuration writes them, the unknown ones refused.
func (s *Serveur) travailValide(t TravailServeur) (*TravailServeur, error) {
	v := &TravailServeur{Usage: strings.TrimSpace(t.Usage), Projets: []string{}, Missions: []string{}}
	if v.Usage == "" || utf8.RuneCountInString(v.Usage) > usageMax {
		return nil, errTravailUsage
	}
	for _, x := range t.Projets {
		p, ok := s.projetLocalChat(x)
		if !ok {
			return nil, errors.New("Unknown project")
		}
		if !slices.Contains(v.Projets, p.Nom) {
			v.Projets = append(v.Projets, p.Nom)
		}
	}
	for _, x := range t.Missions {
		if m, err := lireMission(x); err != nil || m.Groupe == nil {
			return nil, errMissionInconnue
		}
		if !slices.Contains(v.Missions, x) {
			v.Missions = append(v.Missions, x)
		}
	}
	for _, x := range t.Exclus { // kept only where it changes something
		if l, _ := groupeDe(x); v.pour(x, l.Mission) && !slices.ContainsFunc(v.Projets, func(y string) bool { return strings.EqualFold(x, y) }) {
			v.Exclus = append(v.Exclus, x)
		}
	}
	return v, nil
}

// connecterTravail: like connecterServeur, but a vault never opened since Athanor started is a reason, not a wait: the
// project goes on on this computer.
func (s *Serveur) connecterTravail(ctx context.Context, srv ServeurInventaire, pauses ...time.Duration) (*ssh.Client, error) {
	if _, err := s.coffre.Valeur(srv.Cle); err != nil {
		return nil, err
	}
	return s.connecterServeur(ctx, srv, pauses...)
}

const scriptSondeTravail = `[ -r /etc/os-release ] && . /etc/os-release; echo "systeme=${PRETTY_NAME:-$(uname -sr)}"
echo "coeurs=$(nproc 2>/dev/null)"; echo "memoire=$(awk '/^MemTotal/{printf "%d", ($2+524288)/1048576}' /proc/meminfo)"
echo "disque=$(df -Pm "$HOME" | awk 'NR==2{printf "%d", $4/1024}')"
docker info >/dev/null 2>&1 && echo docker=oui
command -v git >/dev/null 2>&1 && echo git=oui
[ "$(id -u)" = 0 ] || sudo -n true 2>/dev/null && echo sudo=oui
exit 0`

// sonderTravail: looks at the server now and keeps what it learnt.
func (s *Serveur) sonderTravail(srv ServeurInventaire) etatTravail {
	ctx, annuler := context.WithTimeout(context.Background(), 2*time.Minute)
	defer annuler()
	var pauses []time.Duration
	if s.etatTravailDe(srv.ID).Raison == "" { // the first contact, or a server that worked until now: one failure is not an outage
		pauses = pausesContact
	}
	c, err := s.connecterTravail(ctx, srv, pauses...)
	if err != nil {
		return s.noterEtatTravail(srv.ID, etatTravail{}, err)
	}
	defer c.Close()
	return s.sonderSur(ctx, c, srv)
}

func (s *Serveur) sonderSur(ctx context.Context, c *ssh.Client, srv ServeurInventaire) etatTravail {
	r, err := executerSSH(ctx, c, scriptShell(false, scriptSondeTravail), nil, 40*time.Second)
	if err != nil {
		return s.noterEtatTravail(srv.ID, etatTravail{}, errServeurInjoignable)
	}
	v := lignesCles(r.Sortie)
	n := func(k string) int { x, _ := strconv.Atoi(v[k]); return x }
	e := etatTravail{Systeme: v["systeme"], Coeurs: n("coeurs"), Memoire: n("memoire"), Disque: n("disque"), Docker: v["docker"] != "", Sudo: v["sudo"] != ""}
	switch {
	case v["disque"] == "0":
		err = errDisquePlein
	case v["git"] == "" && !e.Sudo:
		err = errTravailGit
	}
	return s.noterEtatTravail(srv.ID, e, err)
}

// lignesCles: the key=value lines of a script's output.
func lignesCles(b []byte) map[string]string {
	v := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if k, x, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			v[k] = x
		}
	}
	return v
}

// noterEtatTravail: a failure keeps what is known of the machine, with the reason.
func (s *Serveur) noterEtatTravail(id string, e etatTravail, err error) etatTravail {
	s.travaux.Lock()
	defer s.travaux.Unlock()
	if err != nil {
		if e.Systeme == "" {
			e = s.travaux.etats[id]
		}
		e.Raison = err.Error()
	}
	e.Vu = time.Now()
	if s.travaux.etats == nil {
		s.travaux.etats = map[string]etatTravail{}
	}
	s.travaux.etats[id] = e
	return e
}

func (s *Serveur) etatTravailDe(id string) etatTravail {
	s.travaux.Lock()
	defer s.travaux.Unlock()
	return s.travaux.etats[id]
}

// publierTravail: the project's compute servers written in its workshop, or taken away.
func (s *Serveur) publierTravail(pr Projet, l []ServeurInventaire) {
	r, err := ouvrirAtelier(pr)
	if err != nil {
		return
	}
	defer r.Close()
	if len(l) == 0 {
		_ = r.Remove(fichierOfferts)
		return
	}
	o := []serveurOffert{}
	for _, x := range l {
		e := s.etatTravailDe(x.ID)
		e.Vu = time.Time{} // not a change by itself
		o = append(o, serveurOffert{x.ID, x.Nom, x.Travail.Usage, e, s.serveurPris(x.ID, pr.Nom)})
	}
	b, _ := json.MarshalIndent(o, "", "  ")
	if err := r.MkdirAll(dossierDistant, 0o755); err == nil {
		_ = ecrireSiChange(r, fichierOfferts, string(b))
	}
}

// serveurPris: why a check of nom would wait there: another project keeps the server to itself, or every place is taken.
func (s *Serveur) serveurPris(id, nom string) string {
	s.travaux.Lock()
	defer s.travaux.Unlock()
	n := 0
	for _, t := range s.travaux.liste {
		if t.Serveur != id || !t.Fin.IsZero() {
			continue
		}
		if t.seul && t.Projet != nom {
			return t.Projet + " has it to itself"
		}
		n++
	}
	if n >= placesTravail {
		return fmt.Sprintf("%d commands already run there", n)
	}
	return ""
}

// lireOfferts: the compute servers of the project whose workshop is etat.
func lireOfferts(etat string) []serveurOffert {
	var l []serveurOffert
	b, err := lireBorne(filepath.Join(etat, filepath.FromSlash(fichierOfferts)), 256<<10)
	if err != nil || json.Unmarshal(b, &l) != nil {
		return nil
	}
	return l
}

// optionServeur: what `athanor remote` needs when the project has several servers.
func optionServeur(etat string) string {
	if len(lireOfferts(etat)) > 1 {
		return "--on 'NAME' "
	}
	return ""
}

// serveursLibres: the compute servers this project can use now. After `athanor remote` could not run
// there, this computer takes over for a while.
func serveursLibres(etat string) (l []string) {
	if st, err := os.Lstat(filepath.Join(etat, filepath.FromSlash(fichierRepli))); err == nil && time.Since(st.ModTime()) < dureeRepli {
		if o, err := os.Lstat(filepath.Join(etat, filepath.FromSlash(fichierOfferts))); err != nil || !o.ModTime().After(st.ModTime()) {
			return nil
		} // its state changed since (the vault unlocked, the server back): no need to wait
	}
	for _, x := range lireOfferts(etat) {
		if x.Raison == "" && x.Systeme != "" && x.Occupe == "" {
			l = append(l, x.Nom)
		}
	}
	return l
}

// reCheckIci: a check launched on this computer (never its name searched for, or read).
var reCheckIci = regexp.MustCompile(`(?m)(?:^|[;&|({]|\b(?:do|then|else))\s*(?:(?:\w+=\S*|timeout(?:\s+-\S+)*\s+\S+|time|nohup)\s+)*bash\s+["']?(?:[^\s"';&|]*/)?\.athanor/check\.sh\b`)

// reVersServeur: athanor remote and its arguments: what they name runs there, never here.
var reVersServeur = regexp.MustCompile(`\bathanor(?:\.exe)?["']?[ \t]+remote\b(?:[ \t]+(?:'[^']*'|"(?:[^"\\]|\\.)*"|[^\s'"|;&<>()])+)*`)

// gardeServeurCalcul: a check about to run on this computer while the compute server is free. Seen on the first real
// project: the server was in its instructions, and the checks went on here.
func gardeServeurCalcul(commande string) string {
	projet := os.Getenv("PROJECT")
	if projet == "" || !reCheckIci.MatchString(reVersServeur.ReplaceAllString(commande, "athanor")) || strings.Contains(commande, "ATHANOR_LOCAL=1") {
		return ""
	}
	etat := filepath.Join(projet, ".athanor")
	libres := serveursLibres(etat)
	if len(libres) == 0 {
		return ""
	}
	return "Refused by the pilot: free compute server: " + strings.Join(libres, ", ") + ". Run this check there and keep this computer free: athanor remote " + optionServeur(etat) + "'bash .athanor/check.sh …' (same pattern, same redirection, outside the quotes). " +
		"What is missing there (Docker, a language) you install there. Only if the user's words keep this check here (or for none of the free servers), or if it needs this computer (Windows, a screen, a secret): ATHANOR_LOCAL=1 bash .athanor/check.sh …"
}

// decrire: "Debian GNU/Linux 13, 8 cores, 16 GB of memory, 88 GB of disk free, Docker installed".
func (e etatTravail) decrire() string {
	if e.Systeme == "" {
		return "not looked at yet"
	}
	s := fmt.Sprintf("%s, %d cores, %d GB of memory, %d GB of disk free", e.Systeme, e.Coeurs, e.Memoire, e.Disque)
	if e.Docker {
		s += ", Docker ready"
	} else {
		s += ", no Docker that this user can run yet"
	}
	if !e.Sudo {
		s += ", sudo asks for a password (nothing can be installed as root)"
	}
	return s
}

// consigneTravail: what a cycle reads about the project's compute servers ("" without one).
func consigneTravail(etat string) string {
	l := lireOfferts(etat)
	if len(l) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n## Compute server\n\nThe user gave this project a server to work on, so that the memory and the processor of this computer stay free:\n")
	for _, x := range l {
		fmt.Fprintf(&b, "\n- **%s** (%s).", x.Nom, x.decrire())
		if x.Raison != "" {
			fmt.Fprintf(&b, " **Unavailable at the last look: %s.** Work on this computer meanwhile; `athanor remote` tries it again.", strings.TrimSuffix(x.Raison, "."))
		}
		if x.Occupe != "" {
			fmt.Fprintf(&b, " **When this cycle started, %s:** a check may run on this computer meanwhile.", x.Occupe)
		}
		fmt.Fprintf(&b, " What it is for, in the user's own words, which you follow to the letter (what they forbid is never done):\n\n  > %s\n", strings.ReplaceAll(x.Usage, "\n", "\n  > "))
	}
	if len(l) > 1 {
		b.WriteString("\n**This project has several servers: every command names its own**, `athanor remote --on 'NAME' '…'`, the one whose words above fit the task. When that one cannot take it (exit code 75), another one only if its words allow it, otherwise this computer.\n")
	}
	b.WriteString(`
**Run there every test, build and heavy command that can run on Linux without a screen**, Docker first:

    athanor remote 'bash .athanor/check.sh' > .athanor/.verif/full.log 2>&1

It copies the project there as it is now (committed or not, with the tools of .athanor/), runs the command in that copy, shows its output and ends with its exit code. Always the command in single quotes, always with run_in_background: true when it lasts more than a minute, and a timeout long enough: a full check, a quick one, a build, ` + "`docker …`" + `, anything. It costs no quota and leaves this computer free, so go on with something else meanwhile. A full check there counts as the full check; another project that keeps this computer does not stop it.

- **What stays on this computer:** what needs Windows, a screen, a graphics card the server lacks, a program installed here or a secret of the project (never copied there), and what the user's words above say. A check with both kinds of steps: let check.sh skip the steps that need this computer when ATHANOR_REMOTE=1, and run those here.
- **You have a free hand on it:** install, configure, restart, delete, without asking (Docker, languages, browsers…), except what the user's words forbid. What is missing for a test is installed there, not worked around. Preparing it, repairing it or a long task on it goes to a sub-agent in the background, one for the server, while you go on with the milestone.
- **This computer is given back.** Once your checks run there, stop on this computer what this project started for its tests and no longer needs here (its containers, a test server or database): look first (` + "`docker ps`" + `, its name, image and mounted folder), and never touch what belongs to another project or to the user, nor a volume that holds data. Done once, in the cycle that moves to the server, then after each check that had to run here.
- **Exit code 75: it did not run there** (off, unreachable, full, busy, gone in the middle); the reason is written. A short cut of the connection loses nothing: the command goes on there and its output comes back, no ` + "`setsid`" + ` nor log file of your own needed. Run the same command on this computer and go on, without asking the user: Athanor shows them the reason. Use the server again as soon as it answers.
- **Everything is tested on the server itself** (localhost, containers): from outside only its SSH port may answer. A test that really cannot do without another port open from outside is the user's to allow: ask with ` + "`athanor todo add`" + ` (which port, TCP or UDP, towards which one, what for and how to check it; not a word on SSH, a key or user@address, which Athanor already has: such a request is refused), and go on with the rest.
- **Files made there stay there**, except those asked for: ` + "`--bring dist --bring coverage/report.html`" + ` before the command brings them back into the project. ` + "`--on NAME`" + ` chooses the server, ` + "`--alone`" + ` keeps the others' checks away (a full check already does). ` + "`athanor remote`" + ` alone says how the servers are.
- **A long measure never keeps the others out:** ` + "`--alone`" + ` is for what the others would falsify, in parts of 20 minutes at most (one call each), so that their checks go in between.
- The copy there has the project's commits (` + "`git log`" + `, an earlier version), under the files as they are now: a workaround that brought the history there is removed. When only one commit is there (a repository too big, cut, or that once held a secret file), a test that needs the history runs here.
- The ignored files made there (node_modules, caches) are kept from one run to the next. Other projects may use the same server: names, ports and containers of your own, and never touch the others' folders in ~/athanor. Its address and its key are Athanor's: never ask for them. Nothing is deployed there for the public.
`)
	return b.String()
}
