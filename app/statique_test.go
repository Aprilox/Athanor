package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestStatiqueVersionne: index.html names each file with the hash of its content; the files are checked
// again at each load, a 304 when unchanged.
func TestStatiqueVersionne(t *testing.T) {
	sous, _ := fs.Sub(statique, "static")
	b, _ := fs.ReadFile(sous, "index.html")
	page := pageVersionnee(sous, string(b))
	for _, f := range []string{"app.css", "i18n.js", "app.js"} {
		e := empreinteStatique(sous, f)
		if len(e) != 12 || !strings.Contains(page, `"`+f+`?v=`+e+`"`) || strings.Contains(page, `"`+f+`"`) {
			t.Fatalf("%s not versioned in index.html (%q)", f, e)
		}
	}
	h := servirStatique(sous, http.FileServer(http.FS(sous)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/app.css?v=x", nil))
	etag := w.Header().Get("ETag")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-cache" || etag == "" {
		t.Fatalf("app.css: %d %q %q", w.Code, w.Header().Get("Cache-Control"), etag)
	}
	r := httptest.NewRequest("GET", "/app.css", nil)
	r.Header.Set("If-None-Match", etag)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusNotModified {
		t.Fatalf("unchanged app.css: %d", w.Code)
	}
}

// TestPageLancement: the page carries this launch's id (the animation plays once per id, splash.js),
// on by default; empty once turned off in Settings; splash.js versioned like the other files.
func TestPageLancement(t *testing.T) {
	s := &Serveur{csrf: "jeton"}
	mux := http.NewServeMux()
	s.routesInterface(mux)
	page := func() string {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		return w.Body.String()
	}
	p := page()
	if idLancement == "" || !strings.Contains(p, `<meta name="lancement" content="`+idLancement+`">`) || !strings.Contains(p, `"splash.js?v=`) || !strings.Contains(p, `id="splash"`) {
		t.Fatalf("launch id or splash missing:\n%.600s", p)
	}
	s.config.PasAnimation = true
	if !strings.Contains(page(), `<meta name="lancement" content="">`) {
		t.Fatal("animation turned off but the page still carries the launch id")
	}
}

// TestFonctionsUniques: a function declared twice in a page's script silently replaces the first. In 3.5.11 the
// drop-down lists' choisir(i) replaced the choice window's choisir(message, boutons): every confirmation of the
// app (Stop the pilot? among them) failed without a word.
func TestFonctionsUniques(t *testing.T) {
	fichiers, _ := filepath.Glob("static/*.js")
	re := regexp.MustCompile(`(?m)^(?:async )?function\s+([A-Za-z0-9_$]+)\s*\(`)
	for _, f := range fichiers {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		vus := map[string]int{}
		for _, m := range re.FindAllSubmatch(b, -1) {
			if vus[string(m[1])]++; vus[string(m[1])] == 2 {
				t.Errorf("%s: function %s declared twice", f, m[1])
			}
		}
	}
}
