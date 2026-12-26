package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The home's cards that act on an existing project: stop its pilot, give it vault entries (Athanor's password, as its
// Access page), add servers to its deployment (its other servers and keys kept), archive it (its pilot stopped first).
func TestHubChatCartesProjet(t *testing.T) {
	b := nouveauBancCarteProjet(t,
		`{"type":"arreter","projet":"site"}`,                           // 1
		`{"type":"cle","projet":"site","apis":["@clé stripe"]}`,        // 2
		`{"type":"cle","projet":"site","apis":["nulle-part"]}`,         // 3
		`{"type":"serveur_projet","projet":"site","serveurs":["vps"]}`, // 4
		`{"type":"archiver","projet":"site"}`,                          // 5
		`{"type":"cle","projet":"site","apis":["Clé Stripe"]}`,         // 6: given already, once 2 is launched
		`{"type":"serveur_projet","projet":"site","serveurs":["vps"]}`, // 7: in the deployment already, once 4 is launched
	)
	s := b.s
	var arrets []string
	ancien := arreterProjetChat
	arreterProjetChat = func(_ *Serveur, p Projet, _ string) error {
		arrets = append(arrets, p.Nom)
		return os.Remove(filepath.Join(p.Atelier(), "pilot.pid"))
	}
	t.Cleanup(func() { arreterProjetChat = ancien })
	pid := filepath.Join(b.site.Atelier(), "pilot.pid")
	_ = os.MkdirAll(filepath.Dir(pid), 0o755)

	for i, v := range map[int][3]string{
		1: {"Stop the project's pilot", "site", "This project's pilot is not running."},
		2: {"Give vault entries to the project", "Clé Stripe → site", ""},
		3: {"Give vault entries to the project", "nulle-part → site", "Unknown vault entry"},
		4: {"Add servers to the project's deployment", "vps → site", ""},
		5: {"Archive the project", "site", ""},
	} {
		if c := b.carte(i); c.Quoi != v[0] || c.Sur != v[1] || c.Erreur != v[2] || len(c.Acces) == 0 || c.Texte != "" {
			t.Fatalf("card %d: %q %q %q %v", i, c.Quoi, c.Sur, c.Erreur, c.Acces)
		}
	}

	// stop: only a running pilot, as the Stop button
	_ = os.WriteFile(pid, []byte("1"), 0o644)
	if c := b.carte(5); c.Erreur != "Stop its pilot first" {
		t.Fatalf("archived while its pilot runs: %q", c.Erreur)
	}
	if c, r := b.lancer(t, 1, "", nil); c != 200 || !slices.Equal(arrets, []string{"site"}) || b.site.PiloteActif() {
		t.Fatalf("stop: %d %s %v", c, r, arrets)
	}

	// a vault entry: never without the password, then in the project's access
	if c, r := b.lancer(t, 2, "", nil); c != 403 {
		t.Fatalf("given with no password for Athanor: %d %s", c, r)
	}
	s.mu.Lock()
	s.config.MotDePasseHash = hacherMotDePasse("le-bon")
	s.mu.Unlock()
	if c, r := b.lancer(t, 2, "", map[string]any{"mot_de_passe": "faux"}); c != 401 {
		t.Fatalf("wrong password: %d %s", c, r)
	}
	donnee := func() bool {
		return slices.ContainsFunc(s.acces.Projet("site").Acces, func(x AccesProjet) bool { return x.Entree == b.api })
	}
	if donnee() {
		t.Fatal("given before the right password")
	}
	if c, r := b.lancer(t, 2, "", map[string]any{"mot_de_passe": "le-bon"}); c != 200 || !donnee() || !strings.Contains(r, "Clé Stripe") {
		t.Fatalf("give: %d %s", c, r)
	}
	if c := b.carte(6); c.Erreur != errAccesDeja.Error() {
		t.Fatalf("given twice: %q", c.Erreur)
	}

	// a server added to the deployment, its keys kept
	if err := s.definirDeploiementProjet("site", DeploiementDemande{APIs: []string{b.api}, Moment: "livraison"}, "test"); err != nil {
		t.Fatal(err)
	}
	if c, r := b.lancer(t, 4, "", nil); c != 200 {
		t.Fatalf("server: %d %s", c, r)
	}
	if e := s.acces.Environnements("site")[s.deploiementProjet("site")]; !slices.Equal(e.Serveurs, []string{b.vps}) || !slices.Equal(e.APIs, []string{b.api}) {
		t.Fatalf("deployment: %+v", e)
	}
	if c := b.carte(7); c.Erreur != "These servers are already in this project's deployment." {
		t.Fatalf("added twice: %q", c.Erreur)
	}

	// archived: out of the projects, its folder kept
	if c, r := b.lancer(t, 5, "", nil); c != 200 {
		t.Fatalf("archive: %d %s", c, r)
	}
	if _, ok := s.projetLocalChat("site"); ok || !existeP(b.site.Dossier) {
		t.Fatal("not archived, or its folder gone")
	}

	// every word of these cards is translated
	cles := []string{"This project's pilot is not running.", "Choose at least one entry of your vault.", "These servers are already in this project's deployment.",
		"Pilot of “{0}” stopped: Start picks it up where it stopped.", "Given to {0}: {1}."}
	for _, ty := range []string{"arreter", "archiver", "cle", "serveur_projet"} {
		c := s.carteActionChat(ActionChat{Type: ty})
		cles = append(append(cles, c.Quoi), c.Acces...)
	}
	for _, l := range []string{"fr", "es", "de", "it", "pt"} {
		dico := dicoTUI(l)
		for _, c := range cles {
			if _, ok := dico[c]; !ok {
				t.Errorf("%s: no translation of %q", l, c)
			}
		}
	}
}
