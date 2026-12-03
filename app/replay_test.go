package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// git log's two listings of a commit become one entry per file: its status from --raw, its lines from --numstat
// (a binary file's "-" counted as 0); a subject with tabs kept whole.
func TestLireLogReplay(t *testing.T) {
	log := "@@abc1234\t1700000000\tM1: core\tand more\n\n:000000 100644 0000000 1111111 A\tsrc/a.go\n:000000 100644 0000000 2222222 A\timg/logo.png\n" +
		"12\t0\tsrc/a.go\n-\t-\timg/logo.png\n" +
		"@@def5678\t1700000600\tM2: remove\n\n:100644 000000 1111111 0000000 D\tsrc/a.go\n0\t12\tsrc/a.go\n"
	l := lireLogReplay(log)
	if len(l) != 2 || l[0].H != "abc1234" || l[0].T != 1700000000 || l[0].M != "M1: core\tand more" || len(l[0].F) != 2 {
		t.Fatalf("%+v", l)
	}
	if f := l[0].F[0]; f[0] != "src/a.go" || f[1] != 12 || f[2] != 0 || f[3] != "A" {
		t.Fatalf("first file: %v", f)
	}
	if f := l[0].F[1]; f[1] != 0 || f[3] != "A" {
		t.Fatalf("binary file: %v", f)
	}
	if f := l[1].F[0]; f[2] != 12 || f[3] != "D" {
		t.Fatalf("deleted file: %v", f)
	}
}

// The API: every commit at first, then only the new ones after the last known; a delivery and the reopening that
// followed it given with their commit and reason.
func TestApiReplay(t *testing.T) {
	p := depotLivraisonEssai(t)
	s := nouveauServeur(Config{Kit: t.TempDir()})
	s.mu.Lock()
	s.config.Projets = []Projet{p}
	s.mu.Unlock()
	lire := func(depuis string) map[string]any {
		r := httptest.NewRequest("GET", "/api/projets/"+p.Nom+"/replay?depuis="+depuis, nil)
		r.SetPathValue("nom", p.Nom)
		w := httptest.NewRecorder()
		s.apiReplay(w, r)
		var v map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatalf("%v %s", err, w.Body.String())
		}
		return v
	}
	if !archiverLivraison(p.Dossier, 60, time.Now(), false) {
		t.Fatal("delivery not kept")
	}
	tete1 := lire("")["tete"].(string)
	noterReouverture(p.Dossier, Reouverture{Ajouts: []string{"- Work offline"}})
	ecrireEssai(t, filepath.Join(p.Dossier, "src", "b.ts"), "x\ny\n")
	gitEssai(t, p.Dossier, "add", "-A")
	gitEssai(t, p.Dossier, "commit", "-qm", "M2: offline")
	v := lire("")
	c, _ := v["commits"].([]any)
	if len(c) != 2 || v["suite"] != false || v["rouvert"] != true || v["reouverture"] != "Work offline" {
		t.Fatalf("all: %v", v)
	}
	premier := c[0].(map[string]any)
	l := v["livraisons"].([]any)[0].(map[string]any)
	if premier["m"] != "M1: core" || l["n"] != 1.0 || len(l["commit"].(string)) < len(premier["h"].(string)) || l["commit"].(string)[:len(premier["h"].(string))] != premier["h"] {
		t.Fatalf("first commit %v, delivery %v", premier, l)
	}
	v = lire(tete1)
	c, _ = v["commits"].([]any)
	if v["suite"] != true || len(c) != 1 || c[0].(map[string]any)["m"] != "M2: offline" {
		t.Fatalf("after the first: %v", v)
	}
	if v = lire(v["tete"].(string)); v["suite"] != true || len(v["commits"].([]any)) != 0 {
		t.Fatalf("nothing new: %v", v)
	}
	for _, d := range []string{"0000000", strings.Repeat("0", 40), premier["h"].(string), "--output=x"} { // unknown, short, or not a hash
		if v = lire(d); v["suite"] != false || len(v["commits"].([]any)) != 2 {
			t.Fatalf("%q: everything again: %v", d, v)
		}
	}
	if _, err := os.Stat(filepath.Join(p.Dossier, ".athanor", "replay")); err == nil {
		t.Fatal("nothing is written for the replay")
	}
}

// A parallel worker's branch (or another computer's work) merged after the live view read the project: its commits
// are dated before the last one seen, and come all the same, once each.
func TestApiReplayTravailFusionne(t *testing.T) {
	p := depotLivraisonEssai(t) // M1: core
	s := nouveauServeur(Config{Kit: t.TempDir()})
	s.mu.Lock()
	s.config.Projets = []Projet{p}
	s.mu.Unlock()
	lire := func(depuis string) (string, []string, bool) {
		r := httptest.NewRequest("GET", "/api/projets/"+p.Nom+"/replay?depuis="+depuis, nil)
		r.SetPathValue("nom", p.Nom)
		w := httptest.NewRecorder()
		s.apiReplay(w, r)
		var v struct {
			Tete    string         `json:"tete"`
			Suite   bool           `json:"suite"`
			Commits []CommitReplay `json:"commits"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatalf("%v %s", err, w.Body.String())
		}
		var m []string
		for _, c := range v.Commits {
			m = append(m, c.M)
		}
		return v.Tete, m, v.Suite
	}
	commit := func(quand int, msg string) {
		t.Setenv("GIT_AUTHOR_DATE", fmt.Sprintf("@%d +0000", quand))
		t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("@%d +0000", quand))
		gitEssai(t, p.Dossier, "commit", "-q", "--allow-empty", "-m", msg)
	}
	maintenant := int(time.Now().Unix())
	gitEssai(t, p.Dossier, "branch", "auto/M2")
	gitEssai(t, p.Dossier, "checkout", "-q", "auto/M2")
	commit(maintenant+100, "M2: worker")
	gitEssai(t, p.Dossier, "checkout", "-q", "main")
	commit(maintenant+200, "M3: lead")
	tete, m, _ := lire("")
	if strings.Join(m, ",") != "M1: core,M3: lead" {
		t.Fatalf("before the merge: %v", m)
	}
	t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("@%d +0000", maintenant+300))
	gitEssai(t, p.Dossier, "merge", "-q", "--no-ff", "--no-edit", "auto/M2")
	tete2, m, suite := lire(tete)
	if !suite || strings.Join(m, ",") != "M2: worker" {
		t.Fatalf("after the merge, from %s: suite %v, %v", tete, suite, m)
	}
	if _, m, suite = lire(tete2); !suite || len(m) != 0 {
		t.Fatalf("nothing new: suite %v, %v", suite, m)
	}
}
