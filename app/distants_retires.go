package main

// Remote Athanors (Settings › Integrations, before 3.6.0) are gone: My Athanors links another Athanor, and brings its
// projects here when asked (athanors_integres.go). What they left is taken away once, after the update:
//   - here, the remote Athanors this one was linked to (hub/distants.json): each one's token is revoked on its side
//     when it still answers (an Athanor before 3.6.0), then removed from the vault;
//   - here too, the other Athanors that were linked to this one (MCP clients of the kind "athanor"): revoked.
// An Athanor updated to 3.6.0 does the same on its side.

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

// distantRetire: a remote Athanor as hub/distants.json kept it (its token in the vault, never in the file).
type distantRetire struct {
	ID       string `json:"id"`
	Nom      string `json:"nom"`
	URL      string `json:"url,omitempty"`
	Instance string `json:"instance,omitempty"`
	Coffre   string `json:"coffre,omitempty"`
}

func cheminDistantsRetires() string { return filepath.Join(dossierAthanor(), "hub", "distants.json") }

// pauseDistantsRetires: how often a token the locked vault holds is tried again (a variable for the tests).
var pauseDistantsRetires = time.Minute

// oublierDistants: the clients of the kind "athanor" revoked, then the remote links forgotten, each as soon as its
// token can be read (the vault may be locked at the start: tried again every minute while Athanor runs).
func (s *Serveur) oublierDistants() {
	m := s.cli()
	m.mu.Lock()
	ids := []string{}
	for _, c := range m.liste {
		if c.Sorte == "athanor" {
			ids = append(ids, c.ID)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = s.revoquerClient(id)
	}
	for {
		b, err := os.ReadFile(cheminDistantsRetires())
		var l []distantRetire
		if err != nil || json.Unmarshal(b, &l) != nil {
			_ = os.Remove(cheminDistantsRetires())
			return
		}
		reste := slices.DeleteFunc(l, s.oublierDistant)
		if len(reste) == 0 {
			_ = os.Remove(cheminDistantsRetires())
			return
		}
		if b, err := json.MarshalIndent(reste, "", "  "); err == nil {
			_ = ecrireAtomique(cheminDistantsRetires(), b, 0o600)
		}
		time.Sleep(pauseDistantsRetires)
	}
}

// oublierDistant: true once d is forgotten (its token revoked there when it answered, its vault entry removed);
// false while the locked vault keeps its token.
func (s *Serveur) oublierDistant(d distantRetire) bool {
	resultat := "retiré (Athanor distants n'existe plus)"
	if d.Coffre != "" && s.coffre != nil {
		jeton, err := s.coffre.Valeur(d.Coffre)
		if errors.Is(err, errCoffreVerrouille) {
			return false
		}
		if err == nil && revoquerChezDistant(d, jeton) {
			resultat = "jeton révoqué des deux côtés"
		}
		_ = s.coffre.Supprimer(d.Coffre)
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: "hub", Vers: "distant:" + d.Nom, Action: "retrait distant", Resultat: resultat})
	return true
}

// revoquerChezDistant: an Athanor before 3.6.0 revokes this one's token itself (its MCP's athanor/revoquer).
func revoquerChezDistant(d distantRetire, jeton string) bool {
	base := d.URL
	if d.Instance != "" { // an Athanor of this computer: its port in its announcement
		var a Annonce
		b, err := os.ReadFile(filepath.Join(dossierAnnonces(), d.Instance+".json"))
		if err != nil || json.Unmarshal(b, &a) != nil || a.Port <= 0 || a.Port > 65535 {
			return false
		}
		base = "http://127.0.0.1:" + strconv.Itoa(a.Port)
	}
	if base == "" {
		return false
	}
	corps, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "athanor/revoquer", "params": map[string]any{}})
	req, err := http.NewRequest("POST", base+"/api/mcp", bytes.NewReader(corps))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+jeton)
	r, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == http.StatusOK
}
