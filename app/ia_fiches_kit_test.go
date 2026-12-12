package main

import (
	"path/filepath"
	"testing"
)

// The kit's fiches (apis/) can all be used: a broken one would leave its connections waiting.
func TestFichesIAKit(t *testing.T) {
	racine, _ := filepath.Abs("..")
	l := fichesIA(racine)
	if len(l) < 10 {
		t.Fatalf("%d fiches in apis/", len(l))
	}
	for _, f := range l {
		if f.Probleme != "" {
			t.Errorf("%s: %s", f.ID, f.Probleme)
		}
		if f.PageCle == "" || f.Doc == "" {
			t.Errorf("%s: no key_page or docs", f.ID)
		}
		for _, langue := range []string{"fr", "es", "de", "it", "pt"} { // the add form shows it in the user's language
			if f.Note != "" && dicoTUI(langue)[f.Note] == "" {
				t.Errorf("%s: its note has no %s translation in static/i18n.js", f.ID, langue)
			}
		}
	}
	if f, ok := ficheIA(racine, "deepseek"); !ok || f.Format != "anthropic" || f.modele("opus") != "deepseek-v4-pro[1m]" {
		t.Fatalf("deepseek: %+v", f)
	}
}
