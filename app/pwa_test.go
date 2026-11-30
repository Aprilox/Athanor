package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestPaletteCommeAppCSS: the Go palette (the terminal's, and the phone's icon) has app.css's background, panel,
// ink and accent for every theme and accent the app offers, dark and light.
func TestPaletteCommeAppCSS(t *testing.T) {
	css, err := os.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	valeur := func(selecteur, nom string) string {
		t.Helper()
		m := regexp.MustCompile(`(?s)` + regexp.QuoteMeta(selecteur) + `[^{]*\{([^}]*)\}`).FindSubmatch(css)
		if m == nil {
			t.Fatalf("app.css: no rule %s", selecteur)
		}
		v := regexp.MustCompile(`--` + nom + `:\s*(#[0-9a-f]{6})`).FindSubmatch(m[1])
		if v == nil {
			t.Fatalf("app.css: %s has no --%s", selecteur, nom)
		}
		return string(v[1])
	}
	hex := func(c couleurT) string { return fmt.Sprintf("#%06x", int32(c)) }
	for theme := range themesConnus {
		sel := `:root[data-theme="` + theme + `"]`
		if theme == "" || theme == "ardoise" {
			sel = ":root "
		}
		p := paletteDe(theme, "")
		for nom, c := range map[string]couleurT{"bg": p.fond, "panel": p.panneau, "ink": p.encre} {
			if hex(c) != valeur(sel, nom) {
				t.Errorf("theme %q --%s: Go %s, app.css %s", theme, nom, hex(c), valeur(sel, nom))
			}
		}
		for accent := range accentsConnus {
			var css string
			switch {
			case theme != "clair" && theme != "sable" && (accent == "" || accent == "sarcelle"):
				css = valeur(":root ", "accent")
			case theme != "clair" && theme != "sable":
				css = valeur(`:root[data-accent="`+accent+`"]`, "accent")
			case accent == "" || accent == "sarcelle":
				css = valeur(`:root[data-theme="clair"]:not([data-accent])`, "accent")
			default:
				css = valeur(`:root[data-theme="clair"][data-accent="`+accent+`"]`, "accent")
			}
			if go_ := hex(paletteDe(theme, accent).accent); go_ != css {
				t.Errorf("theme %q accent %q: Go %s, app.css %s", theme, accent, go_, css)
			}
		}
	}
}

// TestMinuitDevientOLED: Midnight, removed in 3.3.1, comes back as OLED black, its accent kept.
func TestMinuitDevientOLED(t *testing.T) {
	isolerDonnees(t)
	if err := ecrireConfig(Config{Theme: "minuit", Accent: "rose"}); err != nil {
		t.Fatal(err)
	}
	if c := lireConfig(); c.Theme != "oled" || c.Accent != "rose" {
		t.Fatalf("read back: %q %q", c.Theme, c.Accent)
	}
}

// TestAppTelephone: the manifest carries this Athanor's name (the default without one) and its theme's colors, with
// icons whose address follows the theme; the icon is the logo in that theme (transparent corners, or a full
// square for Android's adaptive icons); a name too long or with a control character is refused, "" is the default.
func TestAppTelephone(t *testing.T) {
	s := serveurCoffreTest(t)
	s.csrf, s.cleAcces = "jeton", "cle"
	mux := http.NewServeMux()
	s.routes(mux)
	s.routesInterface(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()
	type manifeste struct {
		Name, ShortName, BackgroundColor, ThemeColor string
		Icons                                        []struct{ Src, Sizes, Purpose string }
	}
	lire := func() manifeste {
		t.Helper()
		c, b := requeteSFTPTest(t, s, ts, "GET", "/manifest.webmanifest", "")
		var m manifeste
		b = bytes.ReplaceAll(bytes.ReplaceAll(b, []byte(`"short_name"`), []byte(`"shortname"`)), []byte(`_color"`), []byte(`color"`))
		if c != http.StatusOK || json.Unmarshal(b, &m) != nil {
			t.Fatalf("manifest: %d %s", c, b)
		}
		return m
	}
	if m := lire(); m.Name != "Athanor Hub" || m.ShortName != "Athanor Hub" || m.BackgroundColor != "#141b24" || len(m.Icons) != 3 || m.Icons[2].Purpose != "maskable" {
		t.Fatalf("default manifest: %+v", m)
	}
	preferences := func(corps string, code int) {
		t.Helper()
		if c, b := requeteSFTPTest(t, s, ts, "POST", "/api/preferences", corps); c != code {
			t.Fatalf("%s: %d %s, want %d", corps, c, b, code)
		}
	}
	preferences(`{"nom_app": "Athanor · Bureau", "theme": "clair", "accent": "rose"}`, http.StatusOK)
	m := lire()
	if m.Name != "Athanor · Bureau" || m.ThemeColor != "#f3f5f8" || !strings.Contains(m.Icons[0].Src, "v=clair-rose") {
		t.Fatalf("named manifest: %+v", m)
	}
	preferences(`{"nom_app": "`+strings.Repeat("a", 31)+`"}`, http.StatusBadRequest)
	preferences(`{"nom_app": "a\u0007b"}`, http.StatusBadRequest)
	preferences(`{"nom_app": " espace"}`, http.StatusBadRequest)
	icone := func(adresse string) image.Image {
		t.Helper()
		c, b := requeteSFTPTest(t, s, ts, "GET", adresse, "")
		img, err := png.Decode(bytes.NewReader(b))
		if c != http.StatusOK || err != nil {
			t.Fatalf("%s: %d %v", adresse, c, err)
		}
		return img
	}
	p := paletteDe("clair", "rose")
	rgb := func(img image.Image, x, y int) string {
		r, g, b, a := img.At(x, y).RGBA()
		return fmt.Sprintf("#%02x%02x%02x/%d", r>>8, g>>8, b>>8, a>>8)
	}
	attendu := func(c couleurT) string { return fmt.Sprintf("#%06x/255", int32(c)) }
	img := icone(m.Icons[1].Src)
	if img.Bounds().Dx() != 512 || rgb(img, 2, 2)[8:] != "0" {
		t.Fatalf("icon: %v, corner %s", img.Bounds(), rgb(img, 2, 2))
	}
	if got := rgb(img, 256, 276); got != attendu(p.encre) { // the A's bar (128, 138 in logo units)
		t.Errorf("A: %s, want %s", got, attendu(p.encre))
	}
	if got := rgb(img, 408, 250); got != attendu(p.accent) { // inside the arrow head (204, 125)
		t.Errorf("arrow: %s, want %s", got, attendu(p.accent))
	}
	if masque := icone(m.Icons[2].Src); rgb(masque, 2, 2)[8:] != "255" {
		t.Fatalf("maskable icon: corner %s", rgb(masque, 2, 2))
	}
	if petite := icone("/icone-app.png?taille=180"); petite.Bounds().Dx() != 180 {
		t.Fatalf("iPhone icon: %v", petite.Bounds())
	}
	preferences(`{"nom_app": ""}`, http.StatusOK)
	if m := lire(); m.Name != "Athanor Hub" {
		t.Fatalf("back to the default: %q", m.Name)
	}
}
