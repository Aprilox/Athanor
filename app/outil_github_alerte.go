package main

// athanor github view: what held a push, shown to its owner so that they can tell a real secret from a false alarm.
// Read again from the commits; what looks like a key keeps its first 4 characters and its length, never more.

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// trouvailleGH: a finding of the scan, and its lines once read (lireAlerteGH).
type trouvailleGH struct {
	F       string    `json:"f"`
	Genre   string    `json:"genre"`
	Commit  string    `json:"commit"`
	Lignes  []ligneGH `json:"lignes"`
	Binaire bool      `json:"binaire,omitempty"`
	fichier string
	ligne   int
}

type ligneGH struct {
	N   int    `json:"n,omitempty"` // 0: a commit message
	T   string `json:"t"`
	Ici bool   `json:"ici,omitempty"`
}

const (
	maxAlertesVues  = 200
	contexteAlerte  = 3 // lines around the one found
	debutAlerte     = 8 // first lines of a file held for its name
	largeurAlerte   = 240
	marqueMasqueeGH = "••••••"
)

var (
	reLongueCle   = regexp.MustCompile(`[A-Za-z0-9+/_-]{32,}={0,2}`)
	reLigneCle    = regexp.MustCompile("^[\\s\"'`+,]*[A-Za-z0-9+/=]{4,}(?:\\\\n)?[\\s\"'`+,;]*$")
	reValeurEnvGH = regexp.MustCompile(`^(\s*(?:export\s+)?[A-Za-z_][A-Za-z0-9_.]*\s*=\s*)(\S.*)$`)
)

func masqueCle(v string) string {
	r := []rune(v)
	return fmt.Sprintf("%s%s(%d)", string(r[:min(4, len(r)/4)]), marqueMasqueeGH, len(r))
}

// masquerLignesGH: the lines with what looks like a key masked; env: a .env file, every value is.
func masquerLignesGH(lignes []string, env bool) []string {
	out, cle := make([]string, len(lignes)), false
	for i, l := range lignes {
		if m := reValeurEnvGH.FindStringSubmatch(l); env && m != nil {
			l = m[1] + masqueCle(m[2])
		}
		for _, r := range reglesSecrets {
			if r.genre == "private key" {
				continue // its header is what the owner needs to see; its body goes below
			}
			for range 2 { // a rule takes the characters around: two keys side by side need a second pass
				l = r.re.ReplaceAllStringFunc(l, func(x string) string {
					c := strings.TrimFunc(x, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '_' && c != '-' })
					avant, apres, _ := strings.Cut(x, c)
					return avant + masqueCle(c) + apres
				})
			}
		}
		l = reLongueCle.ReplaceAllStringFunc(l, func(x string) string {
			if !strings.ContainsAny(x, "0123456789") && !cle {
				return x // a long name
			}
			return masqueCle(x)
		})
		if brute := lignes[i]; strings.Contains(brute, "PRIVATE KEY") {
			cle = strings.LastIndex(brute, "-----BEGIN") > strings.LastIndex(brute, "-----END")
		} else if cle && reLigneCle.MatchString(brute) {
			l = marqueMasqueeGH
		} else if cle { // only a blank line or "Proc-Type: …" may stand inside a key: anything else is code again
			cle = strings.TrimSpace(brute) == "" || strings.Contains(brute, ": ")
		}
		out[i] = l
	}
	return out
}

// raccourcirLigneGH: a long line cut around what was found (after the mask: a key cut in two would no longer be seen).
func raccourcirLigneGH(l string) string {
	r := []rune(l)
	if len(r) <= largeurAlerte {
		return l
	}
	i := strings.Index(l, marqueMasqueeGH)
	if j := strings.Index(l, "-----BEGIN"); j >= 0 {
		i = j
	}
	de := max(0, utf8.RuneCountInString(l[:max(0, i)])-largeurAlerte/3)
	a := min(len(r), de+largeurAlerte)
	x := string(r[de:a])
	if de > 0 {
		x = "…" + x
	}
	if a < len(r) {
		x += "…"
	}
	return x
}

func lireAlerteGH(miroir string, x *trouvailleGH) error {
	x.Lignes = []ligneGH{}
	args := []string{"show", "--no-textconv", x.Commit + ":" + x.fichier}
	if x.fichier == "" {
		args = []string{"log", "-1", "--format=%B", x.Commit}
	}
	out, err := gmGH(miroir, nil, args...).Output()
	if err != nil {
		return err
	}
	texte := string(out)
	if strings.Contains(texte, "\x00") || !utf8.ValidString(texte) {
		x.Binaire = true
		return nil
	}
	brutes := strings.Split(strings.TrimRight(strings.ReplaceAll(texte, "\r", ""), "\n"), "\n")
	masquees := masquerLignesGH(brutes, x.Genre == ".env file" || reFichierEnv.MatchString(x.fichier))
	de, a := 1, min(debutAlerte, len(brutes))
	if x.ligne > 0 {
		de, a = max(1, x.ligne-contexteAlerte), min(len(brutes), x.ligne+contexteAlerte)
	} else if x.fichier == "" {
		a = len(brutes)
	}
	for n := de; n <= a; n++ {
		l := ligneGH{N: n, T: raccourcirLigneGH(masquees[n-1]), Ici: n == x.ligne}
		if x.fichier == "" { // a commit message: only the lines found
			if genreSecret(brutes[n-1]) != x.Genre {
				continue
			}
			l.N, l.Ici = 0, true
		}
		x.Lignes = append(x.Lignes, l)
	}
	return nil
}

func empreinteAlertesGH(trouves []string) string {
	h := sha1.Sum([]byte(strings.Join(trouves, "\n")))
	return hex.EncodeToString(h[:])[:16]
}

// avisAlertesGH: what Claude made of the findings of the push held now: "attente" (asked, not looked at yet), "fausse"
// (it took SECRETS_FOUND.md away and left the commits as they are: no real secret, as it was told), "" (not asked).
func avisAlertesGH(projet, d string) string {
	var v struct {
		Resultat string         `json:"resultat"`
		Sha      string         `json:"sha"`
		Fichiers []trouvailleGH `json:"fichiers"`
	}
	b, err := os.ReadFile(d + "/dernier.json")
	if err != nil || json.Unmarshal(b, &v) != nil || v.Resultat != "bloque" || !reShaGH.MatchString(v.Sha) {
		return ""
	}
	var trouves []string
	for _, x := range v.Fichiers {
		trouves = append(trouves, x.F+"\t"+x.Genre)
	}
	signale, _ := os.ReadFile(d + "/signale")
	if strings.TrimSpace(string(signale)) != empreinteAlertesGH(trouves) {
		return ""
	}
	if existeGH(projet + "/.athanor/SECRETS_FOUND.md") {
		return "attente"
	}
	// commits rewritten: a real secret was taken out, the next push says it
	if _, err := gProjetGH(projet+"/.git", "merge-base", "--is-ancestor", v.Sha, "HEAD"); err != nil {
		return ""
	}
	return "fausse"
}

// voirAlertesGH: PROJECT SHA, the commit whose push is held (no other: the page showed that one).
func voirAlertesGH(args []string, w io.Writer) int {
	projet, ok := cheminProjetGH(argGH(args, 0))
	d := dossierGH(projet)
	r, lie := lireReglagesGH(d)
	if !ok || !lie {
		fmt.Fprintln(w, "Not linked to GitHub.")
		return 3
	}
	sha := argGH(args, 1)
	bloque, _ := os.ReadFile(d + "/bloque")
	if !reShaGH.MatchString(sha) || sha != strings.TrimSpace(string(bloque)) {
		fmt.Fprintln(w, "This push is no longer the one that was blocked: refresh.")
		return 1
	}
	miroir, alertes := d+"/miroir.git", []trouvailleGH{}
	_, ok = analyserGH(miroir, sha, r.Atelier, func(x trouvailleGH) {
		if x.Genre != "GitHub Actions workflow" && len(alertes) < maxAlertesVues {
			alertes = append(alertes, x)
		}
	})
	for i := range alertes {
		ok = ok && lireAlerteGH(miroir, &alertes[i]) == nil
	}
	if !ok {
		fmt.Fprintln(w, "The project's commits cannot be read.")
		return 1
	}
	b, err := json.Marshal(map[string]any{"alertes": alertes})
	if err != nil {
		fmt.Fprintln(w, err)
		return 1
	}
	fmt.Fprintln(w, string(b))
	return 0
}
