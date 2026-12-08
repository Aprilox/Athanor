package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArgsGitHub(t *testing.T) {
	// no shell anywhere: each argument goes as it is, a quote or a $ included
	a := argsGitHub(Projet{Dossier: `C:\Users\R&D\jeu`}, "link", "create", "x'; rm -rf ~; '")
	if strings.Join(a, "|") != `github|link|C:\Users\R&D\jeu|create|x'; rm -rf ~; '` {
		t.Errorf("%q", a)
	}
}

func TestLierGitHubRefuse(t *testing.T) {
	p := Projet{Nom: "a", Dossier: t.TempDir()}
	for _, c := range [][3]string{{"creer", "..", ""}, {"creer", "a b", ""}, {"creer", "x;y", ""}, {"existant", "seul", ""},
		{"existant", "a/b/c", ""}, {"existant", "-a/b", ""}, {"creer", "ok", "../x"}, {"creer", "ok", "a b"}, {"autre", "ok", ""}} {
		_, err := argsLierGitHub(p, c[0], c[1], true, c[2], false, false)
		if err == nil || !strings.Contains(err.Error(), "Invalid") && err.Error() != "Unknown" {
			t.Errorf("%v accepted (%v)", c, err)
		}
	}
	// an existing repository can be pasted as its address
	a, err := argsLierGitHub(p, "existant", "https://github.com/octocat/hello.git", true, "", false, false)
	if err != nil || strings.Join(a[3:5], " ") != "existing octocat/hello" {
		t.Errorf("address refused: %q %v", a, err)
	}
}

func TestNomDepotPropose(t *testing.T) {
	for in, want := range map[string]string{"Mon Jeu été!": "Mon-Jeu-t", "...": "athanor-project", "watch-store": "watch-store", ".x.": "x"} {
		if got := nomDepotPropose(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestCheminWindowsPropre(t *testing.T) {
	for in, want := range map[string]string{`C:\Users\W\Desktop\montre3.`: `C:\Users\W\Desktop\montre3`, `D:\Dev\site. \x..`: `D:\Dev\site\x`,
		`C:\a\..\b`: `C:\a\..\b`, `/home/x/site.`: `/home/x/site.`, `C:\`: `C:\`, `E:/a/b `: `E:\a\b`} {
		if got := cheminWindowsPropre(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

// Replacing GitHub's branch takes exactly the commit the user saw (never anything else).
func TestRemplacerGitHubRefuse(t *testing.T) {
	p := Projet{Nom: "a", Dossier: t.TempDir()}
	s := nouveauServeur(Config{Kit: t.TempDir(), Projets: []Projet{p}, ProjetActif: "a"})
	s.csrf = "jeton"
	mux := http.NewServeMux()
	s.routes(mux)
	for _, v := range []string{"", "HEAD", "main", "abc", strings.Repeat("g", 40), "--force"} {
		r := httptest.NewRequest("POST", "/api/github?p=a", strings.NewReader(`{"action":"remplacer","valeur":"`+v+`"}`))
		r.Header.Set("X-Athanor", "jeton")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Errorf("%q: %d", v, w.Code)
		}
	}
}
