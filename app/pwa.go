package main

// The app a phone installs from Athanor (Add to Home screen): its manifest and its icon, made by this Athanor so
// that two Athanors on one phone can be told apart. The name is the owner's (Remote access page, NomApp; "Athanor
// Hub" when none), the icon is the logo (static/logo.svg) drawn in the theme and the accent chosen in Athanor (the
// terminal's palette, paletteDe). Both are public (fichiersPublicsDistance): a browser fetches them without its
// cookies, before any pairing.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const nomAppDefaut = "Athanor Hub"

// nomAppValide: a home screen name: 1 to 30 characters, none of them a control character.
func nomAppValide(n string) bool {
	return n != "" && n == strings.TrimSpace(n) && utf8.ValidString(n) && utf8.RuneCountInString(n) <= 30 &&
		!strings.ContainsFunc(n, unicode.IsControl)
}

// themeApp: this Athanor's name for the home screen, its theme and its accent.
func (s *Serveur) themeApp() (nom, theme, accent string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	nom = s.config.NomApp
	if nom == "" {
		nom = nomAppDefaut
	}
	return nom, s.config.Theme, s.config.Accent
}

// apiManifeste: GET /manifest.webmanifest, the app as Android and Chrome install it. Its icons' addresses change
// with the theme: an installed app takes the new icon (and a new name) when it opens again.
func (s *Serveur) apiManifeste(w http.ResponseWriter, r *http.Request) {
	nom, theme, accent := s.themeApp()
	fond := fmt.Sprintf("#%06x", int32(paletteDe(theme, accent).fond))
	v := url.QueryEscape(theme + "-" + accent)
	icone := func(taille int, but string) map[string]string {
		masque := ""
		if but == "maskable" {
			masque = "&masque=1"
		}
		return map[string]string{"src": fmt.Sprintf("/icone-app.png?taille=%d%s&v=%s", taille, masque, v), "sizes": fmt.Sprintf("%dx%d", taille, taille), "type": "image/png", "purpose": but}
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"name": nom, "short_name": nom, "start_url": "/", "scope": "/", "display": "standalone",
		"background_color": fond, "theme_color": fond,
		"icons": []map[string]string{icone(192, "any"), icone(512, "any"), icone(512, "maskable")},
	})
}

var iconesApp sync.Map // "theme-accent-size-mask" → PNG

// apiIconeApp: GET /icone-app.png?taille=180|192|512[&masque=1]: the logo in this Athanor's theme.
func (s *Serveur) apiIconeApp(w http.ResponseWriter, r *http.Request) {
	taille, _ := strconv.Atoi(r.URL.Query().Get("taille"))
	if taille != 180 && taille != 192 && taille != 512 {
		taille = 512
	}
	masque := r.URL.Query().Get("masque") == "1"
	_, theme, accent := s.themeApp()
	cle := fmt.Sprintf("%s-%s-%d-%t", theme, accent, taille, masque)
	b, ok := iconesApp.Load(cle)
	if !ok {
		var buf bytes.Buffer
		_ = png.Encode(&buf, iconeApp(paletteDe(theme, accent), taille, masque))
		b, _ = iconesApp.LoadOrStore(cle, buf.Bytes())
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b.([]byte))
}

// iconeApp: the logo of static/logo.svg (a rounded tile, an open ring with its arrow head, an A) in a palette,
// taille pixels wide, smoothed by 4×4 samples per pixel. masque: the tile fills the square, for Android's adaptive
// icons (they crop it to their own shape; the drawing stays within their safe circle).
func iconeApp(p paletteTUI, taille int, masque bool) *image.NRGBA {
	const n = 4
	img := image.NewNRGBA(image.Rect(0, 0, taille, taille))
	k := 256 / float64(taille) // logo units per pixel
	for py := 0; py < taille; py++ {
		for px := 0; px < taille; px++ {
			var r, g, b, a float64
			for sy := 0; sy < n; sy++ {
				for sx := 0; sx < n; sx++ {
					x, y := (float64(px)+(float64(sx)+.5)/n)*k, (float64(py)+(float64(sy)+.5)/n)*k
					if c, ok := pointLogo(p, x, y, masque); ok {
						r, g, b, a = r+float64(c>>16&0xff), g+float64(c>>8&0xff), b+float64(c&0xff), a+1
					}
				}
			}
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r/a + .5), uint8(g/a + .5), uint8(b/a + .5), uint8(255*a/(n*n) + .5)})
			}
		}
	}
	return img
}

// pointLogo: the color of the logo at (x, y), in logo.svg's units (0 to 256); false outside the tile.
func pointLogo(p paletteTUI, x, y float64, masque bool) (couleurT, bool) {
	if !masque && !dansTuile(x, y) {
		return 0, false
	}
	switch {
	case distSegment(x, y, 92, 168, 128, 86) <= 9, distSegment(x, y, 128, 86, 164, 168) <= 9, distSegment(x, y, 109, 138, 147, 138) <= 8:
		return p.encre, true // the A
	case dansTriangle(x, y, 184, 136, 224, 136, 204, 104):
		return p.accent, true // the arrow head
	case dansAnneau(x, y): // lighter at the top left, as in logo.svg
		return melange(melange(p.accent, p.encre, .25), p.accent, entreZeroUn(((x-52)+(y-52))/304)), true
	}
	return melange(p.panneau, p.fond, entreZeroUn(((x-8)+(y-8))/480)), true // the tile
}

func entreZeroUn(t float64) float64 { return min(1, max(0, t)) }

// dansTuile: the rounded square of 240 units at 8, corners of 56.
func dansTuile(x, y float64) bool {
	qx, qy := math.Max(math.Abs(x-128)-(120-56), 0), math.Max(math.Abs(y-128)-(120-56), 0)
	return math.Hypot(qx, qy) <= 56
}

// dansAnneau: the ring of radius 76 around (128, 128), 18 wide with round ends, open at the top right between
// (186, 79) and (204, 128), where the arrow head goes.
func dansAnneau(x, y float64) bool {
	if math.Hypot(x-186, y-79) <= 9 || math.Hypot(x-204, y-128) <= 9 {
		return true
	}
	if math.Abs(math.Hypot(x-128, y-128)-76) > 9 {
		return false
	}
	a := math.Atan2(y-128, x-128)
	return !(a > math.Atan2(79-128, 186-128) && a < 0)
}

func distSegment(x, y, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	t := entreZeroUn(((x-x1)*dx + (y-y1)*dy) / (dx*dx + dy*dy))
	return math.Hypot(x-x1-t*dx, y-y1-t*dy)
}

func dansTriangle(x, y, x1, y1, x2, y2, x3, y3 float64) bool {
	c := func(ax, ay, bx, by float64) float64 { return (bx-ax)*(y-ay) - (by-ay)*(x-ax) }
	d1, d2, d3 := c(x1, y1, x2, y2), c(x2, y2, x3, y3), c(x3, y3, x1, y1)
	return !((d1 < 0 || d2 < 0 || d3 < 0) && (d1 > 0 || d2 > 0 || d3 > 0))
}
