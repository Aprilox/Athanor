package main

// api_ia.go: Settings' side of the AI services other than Claude (ia_fiches.go): the fiches to choose from, a key
// tried at once (Test), the models a service lists (to fill a custom fiche), a custom service saved as the person's
// own fiche (local/apis/), never with its key.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// apiFichesIA: GET /api/ia/fiches, every fiche of the kit (the unusable ones with their reason).
func (s *Serveur) apiFichesIA(w http.ResponseWriter, r *http.Request) {
	s.ecrireJSON(w, map[string]any{"fiches": fichesIA(s.kitCourant().Racine)})
}

// ResultatTestIA: what a service answered to a tiny request; for a whole key, Essais holds each model's answer.
type ResultatTestIA struct {
	OK      bool      `json:"ok"`
	Raison  string    `json:"raison,omitempty"` // refused, empty, wait, error
	Message string    `json:"message,omitempty"`
	Modele  string    `json:"modele,omitempty"`
	Essais  []EssaiIA `json:"essais,omitempty"`
}

// EssaiIA: one model's answer, with the levels that name it (opus, sonnet, haiku).
type EssaiIA struct {
	Niveaux []string `json:"niveaux"`
	ResultatTestIA
}

// apiTesterIA: POST /api/ia/tester {id} (a connection of the list) or {fiche, secret} or {url, format, secret} (a custom
// service not saved yet), with modeles: the levels as typed, not saved yet (an empty one: the fiche's): one tiny
// request ("Answer exactly: OK") to each model of the levels. A connection's trouble is cleared when one answers, noted
// when none does because of the key, as a cycle would; a model's name typed wrong is never the key's trouble.
func (s *Serveur) apiTesterIA(w http.ResponseWriter, r *http.Request) {
	var c struct {
		ID      string            `json:"id"`
		Fiche   string            `json:"fiche"`
		Secret  string            `json:"secret"`
		URL     string            `json:"url"`
		Format  string            `json:"format"`
		Modele  string            `json:"modele"` // before 4.0.0's levels: the fast one
		Modeles map[string]string `json:"modeles"`
	}
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	niveaux := c.Modeles
	if niveaux == nil && strings.TrimSpace(c.Modele) != "" {
		niveaux = map[string]string{"haiku": c.Modele}
	}
	if !modelesValides(niveaux) {
		s.erreur(w, http.StatusBadRequest, "Invalid setting")
		return
	}
	kit := s.kitCourant().Racine
	var f FicheIA
	cle := strings.TrimSpace(c.Secret)
	switch {
	case c.ID != "":
		l := lireListeConnexions(kit)
		i := slices.IndexFunc(l, func(x ConnexionClaude) bool { return x.ID == c.ID && x.Type == modeConnexionIA })
		if i < 0 {
			s.erreur(w, http.StatusNotFound, "Unknown connection")
			return
		}
		x := l[i]
		if niveaux != nil {
			x.Modeles = niveaux
		}
		f, cle = *ficheConnexion(kit, x), x.Secret
	case c.Fiche != "":
		x, ok := ficheIA(kit, c.Fiche)
		if !ok {
			s.erreur(w, http.StatusBadRequest, "Unknown AI service")
			return
		}
		f = x.avecModeles(niveaux)
	default:
		f = FicheIA{ID: "test", Nom: "test", Format: c.Format, URL: c.URL}.avecModeles(niveaux)
		if e := f.verifier(); e != "" {
			s.ecrireJSON(w, ResultatTestIA{Raison: "error", Message: e})
			return
		}
	}
	if !f.utilisable() {
		s.ecrireJSON(w, ResultatTestIA{Raison: "error", Message: f.Probleme})
		return
	}
	if cle == "" && c.ID == "" && (f.Heberge || f.Locale || c.Fiche == "") { // a server of yours with no key
		cle = f.ID
	}
	if cle == "" || len(cle) > 600 || strings.ContainsAny(cle, "\r\n\t ") {
		s.erreur(w, http.StatusBadRequest, "Invalid setting")
		return
	}
	res := testerModelesIA(r.Context(), f, cle)
	if c.ID != "" {
		switch {
		case slices.ContainsFunc(res.Essais, func(e EssaiIA) bool { return e.OK }):
			effacerPanne(kit, c.ID)
			marquerConnexion(kit, c.ID, 0, 0, "", "")
		case res.Raison == "refused" || res.Raison == "empty":
			noterPanne(kit, c.ID, res.Raison, res.Message, cle)
		}
	}
	s.ecrireJSON(w, res)
}

// testerModelesIA: the tiny request to each model the three levels name (a model named by two levels once), at once
// on a service online, one after the other on a server of yours (it loads one model at a time). OK when every one
// answers; otherwise the first failure's reason, which is the key's when no model answers.
func testerModelesIA(ctx context.Context, f FicheIA, cle string) ResultatTestIA {
	var essais []EssaiIA
	for _, n := range niveauxIA {
		m := reSuffixeModele.ReplaceAllString(f.modele(n), "")
		if i := slices.IndexFunc(essais, func(e EssaiIA) bool { return e.Modele == m }); i >= 0 {
			essais[i].Niveaux = append(essais[i].Niveaux, n)
		} else if m != "" {
			essais = append(essais, EssaiIA{Niveaux: []string{n}, ResultatTestIA: ResultatTestIA{Modele: m}})
		}
	}
	var wg sync.WaitGroup
	for i := range essais {
		essayer := func() { essais[i].ResultatTestIA = testerServiceIA(ctx, f, cle, essais[i].Modele) }
		if f.Heberge {
			essayer()
			continue
		}
		wg.Add(1)
		go func() { defer wg.Done(); essayer() }()
	}
	wg.Wait()
	res := ResultatTestIA{OK: len(essais) > 0, Modele: reSuffixeModele.ReplaceAllString(f.modele("haiku"), ""), Essais: essais}
	for _, e := range essais {
		if !e.OK {
			res.OK, res.Raison, res.Message = false, e.Raison, e.Message
			break
		}
	}
	if len(essais) == 0 {
		res.Raison, res.Message = "error", "No model given"
	}
	return res
}

// testerServiceIA: the tiny request to one model, in the service's format.
func testerServiceIA(ctx context.Context, f FicheIA, cle, m string) ResultatTestIA {
	ctx, fin := context.WithTimeout(ctx, 90*time.Second)
	defer fin()
	session := "ses_" + aleatoire(12)
	essai := func(champMax string) (int, []byte, error) {
		corps := map[string]any{"model": reSuffixeModele.ReplaceAllString(m, ""), champMax: 32,
			"messages": []map[string]any{{"role": "user", "content": "Answer exactly: OK"}}}
		adr := f.URL + "/chat/completions"
		if f.Format == "anthropic" {
			adr = f.URL + "/v1/messages"
		}
		b, _ := json.Marshal(corps)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, adr, bytes.NewReader(b))
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+cle)
		if f.Format == "anthropic" {
			req.Header.Set("X-Api-Key", cle)
			req.Header.Set("Anthropic-Version", "2023-06-01")
		}
		enTetesOpenCode(req, session)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		brut, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return resp.StatusCode, brut, nil
	}
	code, brut, err := essai("max_tokens")
	if err == nil && code == 400 && f.Format == "openai" && strings.Contains(string(brut), "max_completion_tokens") {
		code, brut, err = essai("max_completion_tokens") // OpenAI's newer models
	}
	if err != nil {
		return ResultatTestIA{Raison: "error", Message: f.Nom + " cannot be reached: " + err.Error(), Modele: m}
	}
	if code < 300 {
		return ResultatTestIA{OK: true, Modele: m}
	}
	msg := fmt.Sprintf("HTTP %d: %s", code, messageErreurAmont(brut))
	r := map[string]string{"vide": "empty", "refusee": "refused", "attente": "wait"}[classerErreurIA(&f, msg)]
	if r == "" {
		r = "error"
	}
	return ResultatTestIA{Raison: r, Message: strings.ReplaceAll(msg, cle, "…"), Modele: m}
}

// apiModelesIA: POST /api/ia/modeles {url, format, secret}: the models the service lists (GET /models), to fill a
// custom fiche; an empty list when it lists none.
func (s *Serveur) apiModelesIA(w http.ResponseWriter, r *http.Request) {
	var c struct {
		ID     string `json:"id"`    // a connection of the list: its service, with its key
		Fiche  string `json:"fiche"` // a service known by its fiche, with the key typed
		URL    string `json:"url"`
		Format string `json:"format"`
		Secret string `json:"secret"`
	}
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	var connus []string // the fiche's own, offered too (a service that lists none, or not at this address)
	if c.ID != "" || c.Fiche != "" {
		kit := s.kitCourant().Racine
		f, ok := ficheIA(kit, c.Fiche)
		if c.ID != "" {
			l := lireListeConnexions(kit)
			i := slices.IndexFunc(l, func(x ConnexionClaude) bool { return x.ID == c.ID && x.Type == modeConnexionIA })
			if i < 0 {
				s.erreur(w, http.StatusNotFound, "Unknown connection")
				return
			}
			f, ok, c.Secret = *ficheConnexion(kit, l[i]), true, l[i].Secret
		}
		if !ok || !f.utilisable() {
			s.erreur(w, http.StatusBadRequest, "Unknown AI service")
			return
		}
		c.URL, c.Format, connus = f.URL, f.Format, f.modelesProposes()
	}
	base, e := urlFiche(c.URL, c.Format)
	if e != "" || (c.Format != "anthropic" && c.Format != "openai") {
		s.erreur(w, http.StatusBadRequest, "Invalid setting")
		return
	}
	adr := base + "/models"
	if c.Format == "anthropic" {
		adr = base + "/v1/models"
	}
	ctx, fin := context.WithTimeout(r.Context(), 30*time.Second)
	defer fin()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adr, nil)
	if err != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid setting")
		return
	}
	if k := strings.TrimSpace(c.Secret); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
		if c.Format == "anthropic" {
			req.Header.Set("X-Api-Key", k)
			req.Header.Set("Anthropic-Version", "2023-06-01")
		}
	}
	modeles := []string{}
	if resp, err := http.DefaultClient.Do(req); err == nil {
		defer resp.Body.Close()
		var d struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
			Models []struct { // some services (Ollama's /api/tags style) list "models"
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"models"`
		}
		if resp.StatusCode < 300 && json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&d) == nil {
			for _, x := range d.Data {
				modeles = append(modeles, x.ID)
			}
			for _, x := range d.Models {
				modeles = append(modeles, cmpOr(x.ID, x.Name))
			}
		}
	}
	modeles = slices.DeleteFunc(modeles, func(m string) bool { return !reModeleFiche.MatchString(m) })
	sort.Strings(modeles)
	if len(modeles) > 1000 {
		modeles = modeles[:1000]
	}
	// the fiche's first (its levels, then its list), then what the service lists besides
	for _, m := range slices.Compact(modeles) {
		if !contient(connus, m) {
			connus = append(connus, m)
		}
	}
	if connus == nil {
		connus = []string{}
	}
	s.ecrireJSON(w, map[string]any{"modeles": connus})
}

var reNonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// apiFicheIA: POST /api/ia/fiche {nom, format, url, modeles: {opus, sonnet, haiku}, liste, web_search, base}: a custom
// service saved as local/apis/<id>.json (the id from its name, a number added when the kit has that name already).
// With base, a self-hosted service's fiche (Ollama, LM Studio): a copy of it (prices, variables, errors…) at the
// address and with the models chosen, one per server. Its connection is added next, with its key (apiConnexionsModifier).
func (s *Serveur) apiFicheIA(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Nom          string            `json:"nom"`
		Format       string            `json:"format"`
		URL          string            `json:"url"`
		Modeles      map[string]string `json:"modeles"`
		Liste        []string          `json:"liste"`
		RechercheWeb bool              `json:"web_search"`
		Base         string            `json:"base"`
	}
	if lireCorps(r, &c) != nil {
		s.erreur(w, http.StatusBadRequest, "Invalid request")
		return
	}
	kit := s.kitCourant().Racine
	modele, avecBase := ficheIA(kit, c.Base)
	if c.Base != "" && (!avecBase || !modele.Heberge) {
		s.erreur(w, http.StatusBadRequest, "Unknown AI service")
		return
	}
	base := strings.Trim(reNonSlug.ReplaceAllString(strings.ToLower(strings.TrimSpace(c.Nom)), "-"), "-")
	if len(base) > 30 {
		base = strings.Trim(base[:30], "-")
	}
	if base == "" {
		base = "custom"
	}
	id := base
	// never over a fiche of the kit (its own name stays its own); a custom one of the same name is replaced only at
	// the same address (the same service, its models chosen again): another address is another service, whose
	// connection would otherwise send its key there
	for n := 2; ; n++ {
		if x, ok := ficheIA(kit, id); !ok || x.URL == c.URL && estFichier(filepath.Join(kit, "local", "apis", id+".json")) && !estFichier(filepath.Join(kit, "apis", id+".json")) {
			break
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
	modeles := map[string]string{}
	for k, v := range c.Modeles {
		if v = strings.TrimSpace(v); v != "" {
			modeles[k] = v
		}
	}
	f := FicheIA{ID: id, Nom: strings.TrimSpace(c.Nom), Format: c.Format, URL: c.URL, Modeles: modeles, Liste: c.Liste,
		Caprices: "custom", RechercheWeb: c.RechercheWeb}
	if f.Format == "anthropic" {
		f.Caprices = ""
	}
	if avecBase { // the service's own settings kept, its server and models chosen
		f, f.ID, f.Nom, f.URL, f.Modeles, f.Liste = modele, id, strings.TrimSpace(c.Nom), c.URL, modeles, c.Liste
	}
	if e := f.verifier(); e != "" {
		s.ecrireJSON(w, map[string]any{"erreur": e})
		return
	}
	f.Locale, f.Probleme = false, ""
	var erreurs *ErreursFiche
	if len(f.Erreurs.Refusee)+len(f.Erreurs.Vide)+len(f.Erreurs.Attente) > 0 {
		erreurs = &f.Erreurs
	}
	b, err := json.MarshalIndent(struct {
		Nom          string                `json:"name"`
		Format       string                `json:"format"`
		URL          string                `json:"url"`
		Modeles      map[string]string     `json:"models"`
		Liste        []string              `json:"model_list,omitempty"`
		Caprices     string                `json:"quirks,omitempty"`
		Prix         map[string]PrixModele `json:"prices,omitempty"`
		Erreurs      *ErreursFiche         `json:"errors,omitempty"`
		RechercheWeb bool                  `json:"web_search,omitempty"`
		Env          map[string]string     `json:"env,omitempty"`
		PageCle      string                `json:"key_page,omitempty"`
		Doc          string                `json:"docs,omitempty"`
		Note         string                `json:"note,omitempty"`
		Heberge      bool                  `json:"self_hosted,omitempty"`
	}{f.Nom, f.Format, f.URL, f.Modeles, f.Liste, f.Caprices, f.Prix, erreurs, f.RechercheWeb, f.Env, f.PageCle, f.Doc, f.Note, f.Heberge}, "", "  ")
	if err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	d := filepath.Join(kit, "local", "apis")
	if err := os.MkdirAll(d, 0o755); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := ecrireAtomique(filepath.Join(d, id+".json"), append(b, '\n'), 0o644); err != nil {
		s.erreur(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.ecrireAudit(LigneAudit{Type: "evenement", De: deQui(r), Vers: "hub", Action: "AI service saved", Resultat: id})
	s.ecrireJSON(w, map[string]any{"fiche": id})
}
