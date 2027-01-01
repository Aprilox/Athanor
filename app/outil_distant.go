package main

// athanor remote [--on NAME] [--alone] [--bring PATH]... 'COMMAND': Claude's command to run something on the project's
// compute server (serveur_travail.go). It gives Athanor what the server lacks (one git pack of the project as it is now, the
// workshop's tools), shows the output as it comes and ends with the command's exit code; 75 when it did not run there.

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	maxFichierDistant = 100 << 20 // a file changed and not committed, bigger: sent as it was at the last commit
	maxOutilDistant   = 20 << 20  // a file of .athanor, bigger: left here
	maxOutilsDistants = 300 << 20

	maxHistoriqueDistant = 1 << 30
)

var (
	delaiPriseEnCharge = 20 * time.Second // no reply: Athanor is not open
	delaiReponseMorte  = 90 * time.Second // a reply no longer touched: Athanor closed meanwhile
)

// horsDistant: what .athanor/ holds for the pilot and the owner, never a test.
var horsDistant = []string{"logs", ".verif", "rtk", dossierGroupe, "queue", "jalons", "screenshots", "done", "archives", "work", "next", dossierDistant,
	"for-you", "attachments", "deliverable", "notes.json", "STATE.json", "STATUS.txt", "stats.tsv", "github.json", "server.json"}

func lancerDistant(args []string) int {
	projet := projetAtelier()
	d, err := lireArgsDistant(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	offerts := lireOfferts(filepath.Join(projet, ".athanor"))
	if d.Commande == "" && len(offerts) > 0 {
		for _, x := range offerts {
			etat := "available"
			if x.Raison != "" {
				etat = "unavailable: " + x.Raison
			}
			fmt.Printf("%s: %s (%s)\n  what it is for: %s\n", x.Nom, etat, x.decrire(), strings.ReplaceAll(x.Usage, "\n", "\n  "))
		}
		return 0
	}
	nomme := slices.ContainsFunc(offerts, func(x serveurOffert) bool { return strings.EqualFold(x.Nom, d.Sur) })
	if !nomme && len(offerts) > 0 && (d.Sur != "" || len(offerts) > 1) {
		fmt.Fprintln(os.Stderr, "athanor remote: nothing was run. Name the compute server whose words fit this task, --on 'NAME':")
		for _, x := range offerts {
			fmt.Fprintf(os.Stderr, "- %s: %s\n", x.Nom, strings.ReplaceAll(x.Usage, "\n", "\n  "))
		}
		return 2
	}
	if len(offerts) == 0 {
		err = errors.New("this project has no compute server")
	} else {
		var code int
		repli := filepath.Join(projet, ".athanor", filepath.FromSlash(fichierRepli))
		if code, err = executerDistant(projet, d); err == nil {
			_ = os.Remove(repli)
			return code
		}
		_ = os.WriteFile(repli, []byte(err.Error()+"\n"), 0o644) // the checks are let through here meanwhile
	}
	fmt.Fprintf(os.Stderr, "athanor remote: it did not run on the compute server (%s). Run the same command on this computer and go on; the server is tried again the next time.\n", err)
	return codeIndisponible
}

func lireArgsDistant(args []string) (demandeTravail, error) {
	d := demandeTravail{T: time.Now()}
	usage := errors.New("usage: athanor remote [--on NAME] [--alone] [--bring PATH]... 'COMMAND' (alone: how the compute servers are)")
	for len(args) > 0 && strings.HasPrefix(args[0], "--") {
		o := args[0]
		args = args[1:]
		if o == "--" {
			break
		}
		if o == "--alone" {
			d.Seul = true
			continue
		}
		if len(args) == 0 {
			return d, usage
		}
		switch o {
		case "--on":
			d.Sur = args[0]
		case "--bring":
			p := path.Clean(filepath.ToSlash(args[0]))
			if !ramenable(p) {
				return d, fmt.Errorf("--bring takes a path inside the project (never .git): %s", args[0])
			}
			d.Ramener = append(d.Ramener, p)
		default:
			return d, usage
		}
		args = args[1:]
	}
	if len(args) == 1 { // a shell line as it is
		d.Commande = args[0]
	} else {
		for i, a := range args {
			args[i] = citerShell(a)
		}
		d.Commande = strings.Join(args, " ")
	}
	d.Seul = d.Seul || checkComplet(d.Commande)
	return d, nil
}

// ramenable: a path inside the project, outside git's folder.
func ramenable(p string) bool {
	return filepath.IsLocal(filepath.FromSlash(p)) && p != "." && !strings.HasPrefix(p, "-") &&
		!slices.ContainsFunc(strings.Split(p, "/"), func(x string) bool { return strings.EqualFold(x, ".git") })
}

// distantEnCours: a command of the project waits for the compute server or runs there (its request is touched every 5 s).
func distantEnCours(etat string) bool {
	l, _ := filepath.Glob(filepath.Join(echapperGlob(etat), dossierDistant, "*.json"))
	return slices.ContainsFunc(l, func(f string) bool {
		st, err := os.Stat(f)
		return err == nil && filepath.Base(f) != path.Base(fichierOfferts) && time.Since(st.ModTime()) < delaiReponseMorte
	})
}

// copieDistante: the project, or the sub-agent's copy of it the command is run from (.athanor/work/M12).
func copieDistante(projet string) (dossier, id string) {
	ici, _ := os.Getwd()
	rel, err := filepath.Rel(filepath.Join(projet, ".athanor", "work"), ici)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return projet, ""
	}
	id, _, _ = strings.Cut(filepath.ToSlash(rel), "/")
	if !reIDAvance.MatchString(id) {
		return projet, ""
	}
	return dossierAvance(projet, id), id
}

// executerDistant: the command's exit code, or why it did not run there.
func executerDistant(projet string, d demandeTravail) (int, error) {
	dossier, copie := copieDistante(projet)
	d.Copie = copie
	commit, err := instantane(dossier, maxFichierDistant)
	if err != nil || commit == "" {
		return 0, cmpOrErreur(err, errors.New("the project has no commit yet"))
	}
	r, err := os.OpenRoot(filepath.Join(projet, ".athanor"))
	if err != nil {
		return 0, err
	}
	defer r.Close()
	if err = r.MkdirAll(dossierDistant, 0o755); err != nil {
		return 0, err
	}
	id := aleatoire(6)
	f := dossierDistant + "/" + id
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	fini := false
	defer func() {
		_ = r.Remove(f + ".json") // the rest goes with it; stopped before the end, Athanor cuts the command and cleans
		for _, x := range []string{".reply", ".send", ".pack", ".tgz", ".log", ".back.tgz"} {
			if fini {
				_ = r.Remove(f + x)
			}
		}
	}()
	if err = ecrireJSONRacine(r, f+".json", d); err != nil {
		return 0, err
	}
	// the request is touched beside the rest: what is sent may take minutes to make
	vie, mort := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(mort)
		for {
			select {
			case <-vie:
				return
			case <-time.After(5 * time.Second):
				_ = r.Chtimes(f+".json", time.Now(), time.Now())
			}
		}
	}()
	defer func() { close(vie); <-mort }()
	var lu int64
	var dit string
	for debut := time.Now(); ; {
		select {
		case <-stop:
			return 0, errors.New("stopped")
		case <-time.After(250 * time.Millisecond):
		}
		var rep reponseTravail
		st, err := r.Lstat(f + ".reply")
		if err != nil {
			if time.Since(debut) > delaiPriseEnCharge {
				return 0, errors.New("Athanor is not open")
			}
			continue
		}
		if time.Since(st.ModTime()) > delaiReponseMorte {
			return 0, errors.New("Athanor was closed meanwhile")
		}
		if lireJSONRacine(r, f+".reply", &rep) != nil {
			continue
		}
		if x := rep.Etat + rep.Raison; x != dit && rep.Etat != "fini" {
			dit = x
			switch rep.Etat {
			case "attente":
				fmt.Fprintf(os.Stderr, "[athanor remote] waits for its turn: %s\n", rep.Raison)
			case "pret":
				e := preparerEnvoi(r, projet, dossier, commit, f, rep)
				if err := ecrireJSONRacine(r, f+".send", e); err != nil {
					return 0, err
				}
			case "en_cours":
				if rep.Raison != "" {
					fmt.Fprintf(os.Stderr, "[athanor remote] the connection to %s is lost; the command goes on there, its output comes back with the connection\n", rep.Serveur)
				} else {
					fmt.Fprintf(os.Stderr, "[athanor remote] runs on %s\n", rep.Serveur)
				}
			}
		}
		lu = afficherJournal(r, f+".log", lu)
		if rep.Etat != "fini" {
			continue
		}
		fini = true
		if rep.Raison != "" {
			return 0, errors.New(rep.Raison)
		}
		if len(d.Ramener) > 0 {
			if err := ramener(r, f+".back.tgz", dossier, d.Ramener, rep.Ramene); err != nil {
				fmt.Fprintln(os.Stderr, "[athanor remote] nothing was brought back:", err)
				return max(rep.Code, 1), nil
			}
		}
		return rep.Code, nil
	}
}

func afficherJournal(r *os.Root, nom string, lu int64) int64 {
	o, err := ouvrirRegulier(r, nom)
	if err != nil {
		return lu
	}
	defer o.Close()
	n, _ := io.Copy(os.Stdout, io.NewSectionReader(o, lu, 1<<62))
	return lu + n
}

// preparerEnvoi: the pack of what the server lacks and the workshop's tools when they changed, beside the request.
func preparerEnvoi(r *os.Root, projet, dossier, commit, f string, rep reponseTravail) envoiTravail {
	e, err := faireEnvoi(r, projet, dossier, commit, f, rep)
	if err != nil {
		e.Erreur = errTravailCopie.Error() + ": " + err.Error()
	}
	return e
}

func faireEnvoi(r *os.Root, projet, dossier, commit, f string, rep reponseTravail) (e envoiTravail, err error) {
	arbre, err := gitAvance(dossier, nil, "rev-parse", commit+"^{tree}")
	if err != nil {
		return e, err
	}
	// the server's commit is known here (never pruned): only what changed since is sent, and nothing when it is the same
	la := reEmpreinteGit.MatchString(rep.Tete) && sortieGit(dossier, "rev-parse", "-q", "--verify", rep.Tete+"^{tree}") != ""
	voulu, parent := "", ""
	if la {
		voulu, parent = "^"+rep.Tete+"\n", rep.Tete
	}
	// the project's own history goes with it, once: a test may install an earlier version, or read the log
	tete := historiqueEnvoye(dossier, voulu)
	if tete != "" {
		parent = tete
	}
	memeArbre := la && sortieGit(dossier, "rev-parse", rep.Tete+"^{tree}") == arbre
	switch {
	case memeArbre && (tete == "" || rep.Tete == tete || sortieGit(dossier, "rev-parse", "-q", "--verify", rep.Tete+"^") == tete):
		e.Commit = rep.Tete
	case tete != "" && sortieGit(dossier, "rev-parse", tete+"^{tree}") == arbre: // nothing changed since the last commit: it is that one
		e.Commit = tete
	default:
		args := []string{"commit-tree", arbre, "-m", "Athanor: the project as sent to the compute server"}
		if parent != "" {
			args = append(args, "-p", parent)
		}
		if e.Commit, err = gitAvance(dossier, nil, args...); err != nil {
			return e, err
		}
	}
	if e.Commit != rep.Tete {
		o, err := r.OpenFile(f+".pack", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return e, err
		}
		c := gitP(dossier, nil, "pack-objects", "--revs", "--thin", "--stdout", "--delta-base-offset", "-q")
		c.Stdin, c.Stdout = strings.NewReader(e.Commit+"\n"+voulu), o
		if err = errors.Join(c.Run(), o.Close()); err != nil {
			return e, err
		}
		e.Paquet = true
	}
	outils, empreinte, laisses := outilsDistants(filepath.Join(projet, ".athanor"))
	if empreinte == rep.Atelier {
		return e, nil
	}
	if len(laisses) > 0 {
		fmt.Fprintf(os.Stderr, "[athanor remote] too big, not copied from .athanor/: %s\n", strings.Join(laisses, ", "))
	}
	e.Atelier = empreinte
	o, err := r.OpenFile(f+".tgz", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return e, err
	}
	return e, errors.Join(archiverOutils(o, r, outils), o.Close())
}

// historiqueEnvoye: the project's last commit when its history can go to the server; "" when it is cut here (a shallow
// clone), what the server lacks of it is too big, or a secret file was removed from it: it is still in the old commits.
func historiqueEnvoye(dossier, voulu string) string {
	tete := sortieGit(dossier, "rev-parse", "-q", "--verify", "HEAD^{commit}")
	if tete == "" || sortieGit(dossier, "rev-parse", "--is-shallow-repository") != "false" {
		return ""
	}
	plage := strings.Fields(tete + " " + voulu)
	if n, err := strconv.ParseInt(sortieGit(dossier, append([]string{"rev-list", "--objects", "--disk-usage"}, plage...)...), 10, 64); err != nil || n > maxHistoriqueDistant {
		return ""
	}
	retires, err := gitAvance(dossier, nil, append([]string{"-c", "core.quotePath=false", "log", "-m", "--no-renames", "--diff-filter=D", "--name-only", "--format="}, plage...)...)
	if err != nil || slices.ContainsFunc(strings.Split(retires, "\n"), func(f string) bool {
		return secretDistant(path.Base(f)) && !reSecretAnodin.MatchString(f)
	}) {
		return ""
	}
	return tete
}

// reSecretAnodin: .env.example, or a program about secrets (secrets.go): nothing to hide.
var reSecretAnodin = regexp.MustCompile(`(?i)(?:example|sample|template|dist|\.(?:go|[cm]?[jt]sx?|py|rs|md|css|html|sh|vue|svelte|java|kt|rb|php))$`)

// secretDistant: a file whose name says it holds a secret never leaves this computer.
func secretDistant(nom string) bool {
	nom = strings.ToLower(nom)
	return strings.HasPrefix(nom, ".env") || strings.HasPrefix(nom, "secret") || strings.HasPrefix(nom, "id_") ||
		slices.Contains([]string{".pem", ".key", ".p12", ".pfx", ".kdbx"}, path.Ext(nom))
}

// outilsDistants: the files of the workshop a test may need (check.sh, its scripts, the reference images), their state,
// and those too big to be sent.
func outilsDistants(etat string) (l []string, empreinte string, laisses []string) {
	h := sha256.New()
	var total int64
	_ = filepath.WalkDir(etat, func(p string, e fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(etat, p)
		rel = filepath.ToSlash(rel)
		if err != nil || rel == "." {
			return nil
		}
		if e.IsDir() {
			if slices.Contains(horsDistant, rel) || e.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		st, err := e.Info()
		if err != nil || !st.Mode().IsRegular() || slices.Contains(horsDistant, rel) || secretDistant(e.Name()) ||
			!strings.Contains(rel, "/") && (strings.HasPrefix(rel, "pilot.") || strings.HasSuffix(rel, ".lock") || strings.HasSuffix(rel, ".log")) {
			return nil
		}
		if st.Size() > maxOutilDistant || total+st.Size() > maxOutilsDistants {
			laisses = append(laisses, rel)
			return nil
		}
		total += st.Size()
		l = append(l, rel)
		fmt.Fprintf(h, "%s %d %d\n", rel, st.Size(), st.ModTime().UnixNano())
		return nil
	})
	return l, hex.EncodeToString(h.Sum(nil)), laisses
}

func archiverOutils(w io.Writer, r *os.Root, l []string) error {
	z := gzip.NewWriter(w)
	t := tar.NewWriter(z)
	for _, nom := range l {
		b, err := r.ReadFile(nom)
		if err != nil {
			continue // removed meanwhile
		}
		// Windows keeps no executable bit: every file may be run there
		if err = t.WriteHeader(&tar.Header{Name: nom, Mode: 0o755, Size: int64(len(b)), ModTime: time.Now(), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err = t.Write(b); err != nil {
			return err
		}
	}
	return errors.Join(t.Close(), z.Close())
}

// ramener: the files asked for, and only those, put in the project; never a link, never git's folder.
func ramener(r *os.Root, archive, dossier string, voulus []string, la bool) error {
	if !la {
		return fmt.Errorf("%s: not found on the server, or too big", strings.Join(voulus, ", "))
	}
	o, err := ouvrirRegulier(r, archive)
	if err != nil {
		return err
	}
	defer o.Close()
	z, err := gzip.NewReader(o)
	if err != nil {
		return err
	}
	dest, err := os.OpenRoot(dossier)
	if err != nil {
		return err
	}
	defer dest.Close()
	return extraireDans(dest, ".", z, func(nom string) bool {
		return ramenable(nom) && slices.ContainsFunc(voulus, func(v string) bool { return nom == v || strings.HasPrefix(nom, v+"/") })
	})
}
