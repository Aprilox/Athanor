package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// pngEssai: a w×h PNG, a gradient shifted by decalage (0 for a plain black image).
func pngEssai(t *testing.T, chemin string, w, h, decalage int, noir bool) {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBA{uint8((x*255/w + decalage) % 256), uint8(y * 255 / h), 128, 255}
			if noir {
				c = color.NRGBA{0, 0, 0, 255}
			}
			im.Set(x, y, c)
		}
	}
	if err := os.MkdirAll(filepath.Dir(chemin), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(chemin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
}

// A ticked milestone keeps the screens its check changed (most changed first, a new one included, never a black one
// nor an unchanged one), its figures and its report's first items; the API lists it and serves only its own images.
func TestPreuvesJalon(t *testing.T) {
	p := depotLivraisonEssai(t)
	d, at := p.Dossier, p.Atelier()
	avant, _ := gitSortie(d, "rev-parse", "HEAD")
	ecrireEssai(t, filepath.Join(at, "PLAN.md"), "# Plan\n\n- [x] M1 : Core\n- [ ] M2 : Settings screen\n- [ ] M3 : Full screen\n")
	faits := faitsPlan(d)
	ecrireEssai(t, filepath.Join(at, "PLAN.md"), "# Plan\n\n- [x] M1 : Core\n- [x] M2 : Settings screen\n- [ ] M3 : Full screen\n")
	ecrireEssai(t, filepath.Join(d, "a.txt"), "a\n")
	ecrireEssai(t, filepath.Join(d, "b.txt"), "b\n")
	gitEssai(t, d, "add", "-A")
	gitEssai(t, d, "commit", "-qm", "M2: settings")
	apres, _ := gitSortie(d, "rev-parse", "HEAD")

	cap, ref := filepath.Join(at, "screenshots"), filepath.Join(at, "screenshots_ref")
	pngEssai(t, filepath.Join(ref, "reglages.png"), 320, 180, 0, false)
	pngEssai(t, filepath.Join(cap, "reglages.png"), 320, 180, 90, false) // changed
	pngEssai(t, filepath.Join(ref, "accueil.png"), 320, 180, 0, false)
	pngEssai(t, filepath.Join(cap, "accueil.png"), 320, 180, 0, false) // identical
	pngEssai(t, filepath.Join(cap, "mobile.png"), 180, 320, 30, false) // new, a phone's
	pngEssai(t, filepath.Join(cap, "noir.png"), 320, 180, 0, true)     // black: proves nothing

	ecrireEssai(t, filepath.Join(at, "stats.tsv"), "horodatage\tcycle\ttemplate\tetat\tminutes\n2026-12-01T10:00:00\t3\topus\tok\t50\n2026-12-01T11:00:00\t4\topus\tquota\t20\n2026-12-01T12:00:00\t5\topus\tok\t30\n")
	ev := func(u float64) string {
		return fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"seven_day":{"utilization":%g,"resetsAt":4102444800}}}}`+"\n", u)
	}
	ecrireEssai(t, filepath.Join(at, "logs", "cycle-20261201-110000-0004.jsonl"), ev(0.10)+`{"type":"assistant"}`+"\n"+ev(0.12))
	ecrireEssai(t, filepath.Join(at, "logs", "cycle-20261201-120000-0005.jsonl"), ev(0.12)+ev(0.16))
	ecrireEssai(t, filepath.Join(at, "logs", "cycle-20261201-100000-0003.jsonl"), ev(0.01)+ev(0.09)) // the previous milestone's
	ecrireEssai(t, filepath.Join(at, "jalons", "M1.json"), `{"id":"M1","titre":"Core","le":"2026-12-01T10:00:00Z","cycle":3}`)

	rapport := "M2 done.\n\n- Settings screen folds to its width\n- No limit has its action\n```\nTests: 48/48 tests\n```\n- Texts in 6 languages\n- A fourth item\n"
	garderPreuvesJalons(d, faits, avant, apres, 5, rapport, time.Date(2026, 12, 1, 12, 30, 0, 0, time.UTC))

	x, ok := lirePreuves(dossierPreuves(d))["M2"]
	if !ok {
		t.Fatal("M2's proofs not kept")
	}
	noms := []string{}
	for _, im := range x.Images {
		noms = append(noms, im.Nom)
	}
	if !reflect.DeepEqual(noms, []string{"mobile.png", "reglages.png"}) || x.Images[0].Avant || !x.Images[0].Telephone || !x.Images[1].Avant || x.Images[1].Telephone {
		t.Fatalf("images: %+v", x.Images)
	}
	for _, f := range []string{"apres/mobile.png", "apres/reglages.png", "avant/reglages.png"} {
		if _, err := os.Stat(filepath.Join(dossierPreuves(d), "M2", f)); err != nil {
			t.Fatalf("%s not copied", f)
		}
	}
	if _, err := os.Stat(filepath.Join(dossierPreuves(d), "M2", "avant", "mobile.png")); err == nil {
		t.Fatal("a new screen has no before")
	}
	if x.Cycles != 2 || x.Minutes != 50 || x.Fichiers != 2 || x.Tests != "48 / 48" || math.Abs(x.Quota-6) > 0.01 || x.Avant != avant || x.Commit != apres {
		t.Fatalf("figures: %+v", x)
	}
	if !reflect.DeepEqual(x.Resume, []string{"Settings screen folds to its width", "No limit has its action", "Texts in 6 languages"}) {
		t.Fatalf("summary: %q", x.Resume)
	}
	if out, _ := gitSortie(d, "status", "--porcelain"); out != "" {
		t.Fatalf("the project's repository changed: %s", out)
	}

	s := nouveauServeur(Config{Kit: t.TempDir()})
	s.mu.Lock()
	s.config.Projets = []Projet{p}
	s.mu.Unlock()
	lire := func(chemin string, image bool) (int, map[string]any) {
		r := httptest.NewRequest("GET", chemin, nil)
		r.SetPathValue("nom", p.Nom)
		w := httptest.NewRecorder()
		if image {
			s.apiImageJalon(w, r)
		} else {
			s.apiJalons(w, r)
		}
		var v map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	_, v := lire("/api/projets/x/jalons", false)
	det, _ := v["detail"].(map[string]any)
	if det["id"] != "M2" || det["preuve"] == nil || v["faits"] != 2.0 || v["total"] != 3.0 {
		t.Fatalf("the last milestone kept by default: %v", v)
	}
	if l, _ := det["liste_fichiers"].([]any); len(l) != 2 {
		t.Fatalf("files: %v", det["liste_fichiers"])
	}
	if _, v = lire("/api/projets/x/jalons?id=M3", false); v["detail"].(map[string]any)["preuve"] != nil {
		t.Fatalf("M3 has no proofs: %v", v["detail"])
	}
	if c, v := lire("/api/projets/x/jalons/image?id=M2&f=avant/reglages.png", true); c != 200 || !strings.HasPrefix(v["url"].(string), "data:image/png;base64,") {
		t.Fatalf("image: %d", c)
	}
	for _, q := range []string{"id=M2&f=avant/mobile.png", "id=M2&f=apres/../../../app.txt", "id=M2&f=apres/accueil.png", "id=../M2&f=apres/mobile.png", "id=M1&f=apres/mobile.png"} {
		if c, _ := lire("/api/projets/x/jalons/image?"+q, true); c != 404 {
			t.Fatalf("%s: %d", q, c)
		}
	}
}

// Only the images of the last jalonsAvecImages milestones are kept; the older ones keep their figures.
func TestPurgeImagesPreuves(t *testing.T) {
	rep := t.TempDir()
	for i := 0; i < jalonsAvecImages+2; i++ {
		id := "M" + string(rune('A'+i/26)) + string(rune('a'+i%26))
		x := PreuveJalon{ID: id, Le: time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC).Format(time.RFC3339), Images: []ImageJalon{{Nom: "a.png"}}}
		b, _ := json.Marshal(x)
		ecrireEssai(t, filepath.Join(rep, id+".json"), string(b))
		ecrireEssai(t, filepath.Join(rep, id, "apres", "a.png"), "png")
	}
	purgerImagesPreuves(rep)
	l := lirePreuves(rep)
	if len(l) != jalonsAvecImages+2 || len(l["MAa"].Images) != 0 || l["MAa"].Retirees != 1 || len(l["MBf"].Images) != 1 {
		t.Fatalf("%+v %+v", l["MAa"], l["MBf"])
	}
	if _, err := os.Stat(filepath.Join(rep, "MAb")); err == nil {
		t.Fatal("the older images are removed")
	}
}
