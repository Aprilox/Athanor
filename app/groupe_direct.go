package main

// What the principal lead is doing right now, for the owner who watches: read from its session's stream as it comes,
// kept in memory only. Athanor closed in the middle: the session ends by itself (nobody reads it any more) and the same
// step starts again at the next opening.

import (
	"bytes"
	"encoding/json"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// LigneDirect: one thing it did or said.
type LigneDirect struct {
	Genre string `json:"genre"` // pense | lit | cherche | dit | contrat | demande
	Texte string `json:"texte,omitempty"`
}

type DirectPrincipal struct {
	Depuis string        `json:"depuis"`
	Lignes []LigneDirect `json:"lignes"`
}

// directPrincipal: one session under way: what it did (faits), what it is writing (texte), and how to stop it.
type directPrincipal struct {
	sync.Mutex
	depuis   time.Time
	dossiers []string // the projects' folders, by their last name
	faits    []LigneDirect
	texte    string
	arreter  func()
	arrete   bool // asked to stop, before its program was even started
}

var directsPrincipal struct {
	sync.Mutex
	m map[string]*directPrincipal // group mission → its session
}

// suivreDirect: the session of group id begins; fin ends its follow-up.
func suivreDirect(id string, dossiers []string) (d *directPrincipal, fin func()) {
	d = &directPrincipal{depuis: time.Now()}
	for _, x := range dossiers {
		d.dossiers = append(d.dossiers, filepath.Base(x))
	}
	directsPrincipal.Lock()
	defer directsPrincipal.Unlock()
	if directsPrincipal.m == nil {
		directsPrincipal.m = map[string]*directPrincipal{}
	}
	directsPrincipal.m[id] = d
	return d, func() {
		directsPrincipal.Lock()
		defer directsPrincipal.Unlock()
		delete(directsPrincipal.m, id)
	}
}

func directDe(id string) *directPrincipal {
	directsPrincipal.Lock()
	defer directsPrincipal.Unlock()
	return directsPrincipal.m[id]
}

// arreterPrincipal: the session of group id stopped, when one runs.
func arreterPrincipal(id string) {
	d := directDe(id)
	if d == nil {
		return
	}
	d.Lock()
	f := d.arreter
	d.arrete = true
	d.Unlock()
	if f != nil {
		f()
	}
}

// partir: the session's program runs; f stops it.
func (d *directPrincipal) partir(f func()) {
	d.Lock()
	d.arreter = f
	arrete := d.arrete
	d.Unlock()
	if arrete {
		f()
	}
}

// arreterPrincipaux: every session stopped (the emergency stop); their steps start again with Athanor.
func arreterPrincipaux() {
	directsPrincipal.Lock()
	ids := slices.Collect(maps.Keys(directsPrincipal.m))
	directsPrincipal.Unlock()
	for _, id := range ids {
		_, _ = modifierGroupe(id, func(m *Mission) error { m.Groupe.Tour++; return nil }) // its end is not a failure
		arreterPrincipal(id)
	}
}

// lire: one line of the session's stream (stream-json, its partial messages included).
func (d *directPrincipal) lire(ligne []byte) {
	var v struct {
		Type  string `json:"type"`
		Event struct {
			Type  string                `json:"type"`
			Bloc  struct{ Type string } `json:"content_block"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
		} `json:"event"`
		Message struct {
			Content []struct {
				Type  string `json:"type"`
				Name  string `json:"name"`
				Input struct {
					Fichier string `json:"file_path"`
					Chemin  string `json:"path"`
					Motif   string `json:"pattern"`
				} `json:"input"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(ligne, &v) != nil {
		return
	}
	d.Lock()
	defer d.Unlock()
	switch {
	case v.Type == "stream_event" && v.Event.Type == "content_block_start":
		d.clore()
		if strings.Contains(v.Event.Bloc.Type, "thinking") {
			d.noter(LigneDirect{Genre: "pense"})
		}
	case v.Type == "stream_event" && v.Event.Delta.Type == "text_delta":
		d.texte += v.Event.Delta.Text
	case v.Type == "assistant":
		for _, c := range v.Message.Content {
			switch {
			case c.Type != "tool_use":
			case c.Name == "Read":
				d.noter(LigneDirect{Genre: "lit", Texte: d.court(c.Input.Fichier)})
			default:
				d.noter(LigneDirect{Genre: "cherche", Texte: couper(strings.TrimSpace(c.Input.Motif+" "+d.court(c.Input.Chemin)), 120)})
			}
		}
	}
}

func (d *directPrincipal) noter(l LigneDirect) {
	if d.texte != "" && l.Genre != "dit" {
		d.clore() // said before it
	}
	if n := len(d.faits); n == 0 || d.faits[n-1] != l {
		d.faits = append(d.faits, l)
	}
}

// clore: what it was writing is said; the next words are another message.
func (d *directPrincipal) clore() {
	texte := d.texte
	d.texte = ""
	for _, l := range lignesEcrites(texte) {
		d.noter(l)
	}
}

// court: a file as "project/its/path", its folder on this computer left out.
func (d *directPrincipal) court(f string) string {
	f = filepath.ToSlash(strings.ReplaceAll(f, `\`, "/"))
	for _, b := range d.dossiers {
		if i := strings.LastIndex(f, "/"+b+"/"); i >= 0 {
			return couper(f[i+1:], 120)
		}
	}
	return couper(f[strings.LastIndex(f, "/")+1:], 120)
}

var reNomEcrit = regexp.MustCompile(`"nom"\s*:\s*"((?:[^"\\]|\\.)*)"`)

// lignesEcrites: a text still being written, in the owner's words: its sentences, then where the decision (JSON) is.
func lignesEcrites(texte string) []LigneDirect {
	var l []LigneDirect
	dit, decision, _ := strings.Cut(texte, "<decision>")
	if i := strings.LastIndex(dit, "<"); i >= 0 && strings.HasPrefix("<decision>", dit[i:]) {
		dit = dit[:i] // the frame itself, half written
	}
	for _, x := range strings.Split(dit, "\n") {
		if x = strings.TrimSpace(x); x != "" {
			l = append(l, LigneDirect{Genre: "dit", Texte: couper(x, 400)})
		}
	}
	if strings.Contains(decision, `"contrat"`) || strings.Contains(decision, `"sections"`) {
		l = append(l, LigneDirect{Genre: "contrat"})
	}
	if _, projets, ok := strings.Cut(decision, `"projets"`); ok {
		for _, m := range reNomEcrit.FindAllStringSubmatch(projets, -1) {
			l = append(l, LigneDirect{Genre: "demande", Texte: couper(m[1], 80)})
		}
	}
	return l
}

const lignesDirectMax = 12

// vueDirect: what the page shows of group id's session; nil when none runs.
func (s *Serveur) vueDirect(id string) *DirectPrincipal {
	d := directDe(id)
	if d == nil {
		return nil
	}
	d.Lock()
	defer d.Unlock()
	l := append(slices.Clone(d.faits), lignesEcrites(d.texte)...)
	l = append([]LigneDirect{}, l[max(0, len(l)-lignesDirectMax):]...) // never null: the page reads its length
	for i := range l {
		l[i].Texte = s.masquerSecrets(l[i].Texte)
	}
	return &DirectPrincipal{Depuis: d.depuis.UTC().Format(time.RFC3339), Lignes: l}
}

// fluxLignes: a stream cut in lines, each given to lire as it comes; the last one that holds the result is kept.
type fluxLignes struct {
	lire     func([]byte) error
	reste    []byte
	resultat string
}

func (f *fluxLignes) Write(b []byte) (int, error) {
	f.reste = append(f.reste, b...)
	for {
		i := bytes.IndexByte(f.reste, '\n')
		if i < 0 {
			return len(b), nil
		}
		l := f.reste[:i+1]
		if bytes.Contains(l, []byte(`"type":"result"`)) {
			f.resultat = string(l)
		}
		if err := f.lire(l); err != nil {
			return 0, err
		}
		f.reste = f.reste[i+1:]
	}
}
