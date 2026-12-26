package main

// Why the pilot is not working (3.3.4): what it waits for and why, in words the page translates (STATE.json's
// raison), the troubles it goes on despite (soucis: never a reason to stop), and the day's phases one after the
// other (.athanor/logs/phases.tsv: the Overview's Today).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// attendre: the phase the pilot enters and why (nil: the phase says it all). STATE.json carries the reason as
// long as the phase stays that one.
func (p *pilote) attendre(phase string, raison *MessageMoteur) {
	p.etatPhase, p.etatRaison, p.raisonPhase = phase, raison, phase
}

// raisonEcrite: the reason of the phase written now, nil once the pilot is in another one.
func (p *pilote) raisonEcrite(phase string) *MessageMoteur {
	if phase == "travail" {
		p.etatRaison, p.raisonPhase = nil, ""
	}
	if p.raisonPhase != phase {
		return nil
	}
	return p.etatRaison
}

// noterSouci, oublierSouci: a trouble the pilot goes on despite (an MCP server, the GitHub push), by its key.
func (p *pilote) noterSouci(cle string, m *MessageMoteur) {
	if p.soucis == nil {
		p.soucis = map[string]*MessageMoteur{}
	}
	p.soucis[cle] = m
}

func (p *pilote) oublierSouci(cle string) { delete(p.soucis, cle) }

// soucisEcrits: the troubles in the order of their keys (nil without any).
func (p *pilote) soucisEcrits() []*MessageMoteur {
	var out []*MessageMoteur
	for _, k := range slices.Sorted(maps.Keys(p.soucis)) {
		out = append(out, p.soucis[k])
	}
	return out
}

// fichierPhases: the phases of the pilot, one line per change: when, the phase, its reason (JSON, empty without).
func fichierPhases(atelier string) string { return filepath.Join(atelier, "logs", "phases.tsv") }

// noterPhase: phase and its reason added to phases.tsv when they changed. The file keeps its last 128 KB (weeks
// of changes); never through a link put in the workshop.
func (p *pilote) noterPhase(phase string, raison *MessageMoteur, maintenant time.Time) {
	r := ""
	if raison != nil {
		b, _ := json.Marshal(raison) // no tab nor newline in it: JSON escapes them
		r = string(b)
	}
	cle := phase + "\t" + r
	if cle == p.phaseNotee {
		return
	}
	p.phaseNotee = cle
	f := fichierPhases(p.etat)
	if estLien(filepath.Dir(f)) || estLien(f) {
		return
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	if st, err := os.Stat(f); err == nil && st.Size() > 256<<10 {
		if b, err := os.ReadFile(f); err == nil && len(b) > 128<<10 {
			b = b[len(b)-128<<10:]
			if i := bytes.IndexByte(b, '\n'); i >= 0 {
				b = b[i+1:]
			}
			_ = publierFichier(f, b)
		}
	}
	if o, err := os.OpenFile(f, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		fmt.Fprintf(o, "%s\t%s\n", maintenant.Format(time.RFC3339), cle) // with its offset: a WSL pilot's clock may not be Windows' zone
		o.Close()
	}
}

// fenetreMessage: a quota window as the page says it (Claude Code's rateLimitType: five_hour, seven_day,
// seven_day_<model>; "" when it did not say).
func fenetreMessage(nom string) *MessageMoteur {
	switch nom {
	case "five_hour":
		return &MessageMoteur{Cle: "the 5-hour session"}
	case "seven_day":
		return &MessageMoteur{Cle: "the week, all models"}
	case "":
		return &MessageMoteur{Cle: "the quota"}
	}
	if m, ok := strings.CutPrefix(nom, "seven_day_"); ok {
		return &MessageMoteur{Cle: "the week of {0}", Args: []any{titrePython(strings.ReplaceAll(m, "_", " "))}}
	}
	return &MessageMoteur{Cle: nom}
}

// raisonQuotaPlein: Claude refused the cycle, that window full on the connection c.
func raisonQuotaPlein(typeLimite string, c connexionClaude) *MessageMoteur {
	if c.Nom != "" {
		return &MessageMoteur{Cle: "Claude refused: {0} is full on {1}.", Args: []any{fenetreMessage(typeLimite), c.Nom}}
	}
	return &MessageMoteur{Cle: "Claude refused: {0} is full.", Args: []any{fenetreMessage(typeLimite)}}
}

// raisonSeuil: a limit of the quota rules met (its window, how full, the limit).
func raisonSeuil(d *depassementQuota) *MessageMoteur {
	return &MessageMoteur{Cle: "Quota limit reached: {0} at {1} % (limit set: {2} %).", Args: []any{fenetreMessage(d.nom), strconv.Itoa(d.pct), strconv.Itoa(d.seuil)}}
}

// raisonArretSeuil: the pilot stops at that limit (its action says so): the same, on which connection, and when the
// window starts again.
func raisonArretSeuil(d *depassementQuota, c connexionClaude) *MessageMoteur {
	if d.reinit == 0 {
		return raisonSeuil(d)
	}
	return &MessageMoteur{Cle: "Your limit: {0} %. Quota used now: {1} % ({2}, {3}). It starts again on {4}.", Args: []any{strconv.Itoa(d.seuil), strconv.Itoa(d.pct),
		fenetreMessage(d.nom), &MessageMoteur{Cle: cmpOr(c.Nom, "Your connection to Claude")}, time.Unix(d.reinit, 0).Format("2006-01-02 15:04")}}
}

// arreterSurLimite: the pilot stops at a limit of the owner's (genre: quota, duree, depense): the page says which one
// and leads to it (LIMITES_ARRET, app.js).
func (p *pilote) arreterSurLimite(genre string, raison *MessageMoteur, msg string) {
	p.attendre("arrete", raison)
	p.etatLimite = genre
	p.terminer(msg)
}

// raisonConnexion: Claude did not accept the connection c (its name when it has one).
func raisonConnexion(c connexionClaude) *MessageMoteur {
	if c.Nom != "" {
		return &MessageMoteur{Cle: "Claude did not accept {0}: expired or invalid?", Args: []any{c.Nom}}
	}
	return nil
}

// raisonErreur: the cycle n ended with an error (Claude Code's exit code, its last words when it said any).
func raisonErreur(n, code int, texte string) *MessageMoteur {
	if t := limiter(strings.Join(strings.Fields(texte), " "), 200); t != "" {
		return &MessageMoteur{Cle: "Cycle {0} ended with an error (code {1}): {2}", Args: []any{strconv.Itoa(n), strconv.Itoa(code), t}}
	}
	return &MessageMoteur{Cle: "Cycle {0} ended with an error (code {1}).", Args: []any{strconv.Itoa(n), strconv.Itoa(code)}}
}

// mcpNonConnectes: the MCP servers the session's init event says did not connect (failed, or waiting for a
// sign-in); ok: the log has that event (its first lines).
func mcpNonConnectes(journal string) (noms []string, ok bool) {
	f, err := os.Open(journal)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for i := 0; i < 50 && sc.Scan(); i++ {
		var e struct {
			Type, Subtype string
			MCPServers    []struct{ Name, Status string } `json:"mcp_servers"`
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Type != "system" || e.Subtype != "init" {
			continue
		}
		for _, m := range e.MCPServers {
			if m.Status == "failed" || m.Status == "needs-auth" {
				noms = append(noms, m.Name)
			}
		}
		return noms, true
	}
	return nil, false
}

// souciMCP: the cycle's MCP servers that did not connect, a trouble until a cycle connects them all.
func (p *pilote) souciMCP(journal string) {
	noms, ok := mcpNonConnectes(journal)
	switch {
	case !ok:
	case len(noms) == 0:
		p.oublierSouci("mcp")
	default:
		p.noterSouci("mcp", &MessageMoteur{Cle: "MCP server {0} did not connect: Claude went on without it.", Args: []any{strings.Join(noms, ", ")}})
	}
}

// souciGitHub: the automatic push's exit code (githubPousser): failed or refused, a trouble until one goes through.
func (p *pilote) souciGitHub(code int) {
	switch code {
	case 0:
		p.oublierSouci("github")
	case 1, 5:
		p.noterSouci("github", &MessageMoteur{Cle: "The GitHub push failed: the commits stay on this computer, pushed again after the next milestone."})
		p.souciGHLe = time.Now()
	}
}

// githubRepare: a push recorded after the failed one went through (the GitHub page's Push now): the trouble is over
// at once, not at the next milestone. True when it cleared it.
func (p *pilote) githubRepare() bool {
	if p.soucis["github"] == nil {
		return false
	}
	projet, ok := cheminProjetGH(p.projet)
	if !ok {
		return false
	}
	f := dossierGH(projet) + "/dernier.json"
	st, err := os.Stat(f)
	if err != nil || !st.ModTime().After(p.souciGHLe) {
		return false
	}
	var d struct {
		Resultat string `json:"resultat"`
	}
	if b, err := os.ReadFile(f); err != nil || json.Unmarshal(b, &d) != nil || d.Resultat != "ok" {
		return false
	}
	p.oublierSouci("github")
	return true
}
