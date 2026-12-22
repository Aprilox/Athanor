package main

// The models the settings and the chat propose. Never a fixed list of versions: the aliases (which always
// mean the newest model of their family), then the full names this PC has really used (learned from the
// results of its cycles, logs/tarifs.json), so a new model shows up as soon as a cycle has run on it.

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

var aliasModeles = []string{"opus", "sonnet", "haiku", "fable"}

var reModele = regexp.MustCompile(`^claude-[a-z0-9.-]{2,60}$`)

func modelesConnus(k Kit) []string {
	vus := map[string]bool{}
	var noms []string
	b, err := os.ReadFile(filepath.Join(k.Journaux(), "tarifs.json"))
	if err == nil && len(b) < 4<<20 {
		var t struct {
			Modeles map[string]json.RawMessage `json:"modeles"`
		}
		if json.Unmarshal(b, &t) == nil {
			for nom := range t.Modeles {
				if reModele.MatchString(nom) && !vus[nom] {
					vus[nom] = true
					noms = append(noms, nom)
				}
			}
		}
	}
	sort.Slice(noms, func(a, b int) bool { return noms[a] > noms[b] }) // newest version numbers first, roughly
	// 4.0.0: never another AI service's models here: each key chooses its own for the levels (Settings › AI › AI
	// connections), which these settings name, whatever the AI
	return append(append([]string{}, aliasModeles...), noms...)
}

var reJournalChef = regexp.MustCompile(`^cycle-\d{8}-\d{6}-\d+\.jsonl$`)

// modeleDernierCycle: Claude's model in the init event of the lead's latest cycle, among the last ones ("" when they
// ran on another AI): what "account default" really gives.
func modeleDernierCycle(logs string) string {
	es, _ := os.ReadDir(logs) // sorted by name, so by date
	for i, vus := len(es)-1, 0; i >= 0 && vus < 5; i-- {
		if !reJournalChef.MatchString(es[i].Name()) {
			continue
		}
		vus++
		if m := modeleInit(filepath.Join(logs, es[i].Name())); reModele.MatchString(m) {
			return m
		}
	}
	return ""
}

func modeleInit(journal string) string {
	f, err := os.Open(journal)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for i := 0; i < 50 && sc.Scan(); i++ {
		var e struct{ Type, Subtype, Model string }
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Type == "system" && e.Subtype == "init" {
			return reSuffixeModele.ReplaceAllString(e.Model, "")
		}
	}
	return ""
}

func (s *Serveur) apiModeles(w http.ResponseWriter, r *http.Request) {
	s.ecrireJSON(w, map[string]any{"modeles": modelesConnus(s.kitCourant())})
}
