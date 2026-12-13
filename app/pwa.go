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
	v := url.QueryEscape(theme + "-" + accent + "-" + dessinLogo)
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

// iconeApp: the logo of static/logo.svg (a rounded tile, the athanor's pointed tower, its fire) in a palette,
// taille pixels wide, smoothed by 4×4 samples per pixel. masque: the tile fills the square, for Android's adaptive
// icons (they crop it to their own shape), and the drawing shrinks into their safe circle.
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

// the athanor of logo.svg as polylines in its units: the tower (a stroke 18 wide) and the fire with its heart
var (
	archeLogo  = trace([2]float64{74, 192}, [2]float64{74, 192}, [2]float64{74, 146}, [2]float64{74, 146}, [2]float64{74, 108}, [2]float64{100, 80}, [2]float64{128, 58}, [2]float64{156, 80}, [2]float64{182, 108}, [2]float64{182, 146}, [2]float64{182, 146}, [2]float64{182, 192}, [2]float64{182, 192})
	flammeLogo = trace([2]float64{128, 180}, [2]float64{104, 180}, [2]float64{94, 162}, [2]float64{99, 145}, [2]float64{104, 129}, [2]float64{119, 121}, [2]float64{121, 96}, [2]float64{139, 109}, [2]float64{158, 129}, [2]float64{158, 153}, [2]float64{158, 170}, [2]float64{146, 180}, [2]float64{128, 180})
	coeurLogo  = trace([2]float64{128, 174}, [2]float64{118, 174}, [2]float64{112, 165}, [2]float64{115, 156}, [2]float64{118, 147}, [2]float64{126, 144}, [2]float64{127, 131}, [2]float64{136, 141}, [2]float64{142, 149}, [2]float64{142, 158}, [2]float64{142, 168}, [2]float64{136, 174}, [2]float64{128, 174})
)

// dessinLogo: in the icon's address, so that an installed app takes the new drawing when the logo changes
const dessinLogo = "fourneau"

// pointLogo: the color of the logo at (x, y), in logo.svg's units (0 to 256); false outside the tile.
func pointLogo(p paletteTUI, x, y float64, masque bool) (couleurT, bool) {
	if !masque && !dansTuile(x, y) {
		return 0, false
	}
	fond := melange(p.panneau, p.fond, entreZeroUn(((x-8)+(y-8))/480)) // the tile
	if masque {
		x, y = 128+(x-128)/.85, 128+(y-128)/.85
	}
	if x < 60 || x > 196 || y < 44 || y > 206 {
		return fond, true
	}
	switch {
	case dansPolygone(x, y, coeurLogo):
		return melange(p.accent, 0xffffff, .75), true // the fire's heart, almost white
	case dansPolygone(x, y, flammeLogo): // lighter at the top, as in logo.svg
		return melange(melange(p.accent, p.encre, .35), p.accent, entreZeroUn((y-96)/84)), true
	case distPolyligne(x, y, archeLogo) <= 9:
		return p.encre, true // the tower
	}
	return fond, true
}

func entreZeroUn(t float64) float64 { return min(1, max(0, t)) }

// dansTuile: the rounded square of 240 units at 8, corners of 56.
func dansTuile(x, y float64) bool {
	qx, qy := math.Max(math.Abs(x-128)-(120-56), 0), math.Max(math.Abs(y-128)-(120-56), 0)
	return math.Hypot(qx, qy) <= 56
}

// trace: a path of cubic curves as a polyline: its start, then three points per curve (two controls, the end; a
// straight line has its ends as controls), 16 segments a curve.
func trace(depart [2]float64, points ...[2]float64) [][2]float64 {
	l := [][2]float64{depart}
	for i := 0; i+2 < len(points); i += 3 {
		p0, p1, p2, p3 := l[len(l)-1], points[i], points[i+1], points[i+2]
		for j := 1; j <= 16; j++ {
			t := float64(j) / 16
			u := 1 - t
			a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
			l = append(l, [2]float64{a*p0[0] + b*p1[0] + c*p2[0] + d*p3[0], a*p0[1] + b*p1[1] + c*p2[1] + d*p3[1]})
		}
	}
	return l
}

func distPolyligne(x, y float64, l [][2]float64) float64 {
	m := math.Inf(1)
	for i := 1; i < len(l); i++ {
		m = min(m, distSegment(x, y, l[i-1][0], l[i-1][1], l[i][0], l[i][1]))
	}
	return m
}

// dansPolygone: (x, y) inside the closed polyline l (a ray to the right crosses it an odd number of times).
func dansPolygone(x, y float64, l [][2]float64) bool {
	dedans := false
	for i, j := 0, len(l)-1; i < len(l); j, i = i, i+1 {
		if (l[i][1] > y) != (l[j][1] > y) && x < l[j][0]+(y-l[j][1])*(l[i][0]-l[j][0])/(l[i][1]-l[j][1]) {
			dedans = !dedans
		}
	}
	return dedans
}

func distSegment(x, y, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	t := entreZeroUn(((x-x1)*dx + (y-y1)*dy) / (dx*dx + dy*dy))
	return math.Hypot(x-x1-t*dx, y-y1-t*dy)
}
