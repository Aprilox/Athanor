package main

// The keys are chosen project by project (5.3.0): Settings › AI is the list of keys and their limits, each project ticks
// its own, in its own order (the setting "connexions"). A project never takes a key it did not tick: with none it does
// not start and says so. Settings' switch of before ("actif") is the key Athanor uses outside the projects.

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	aucuneCle      = "none" // "connexions" of a project whose keys are still to be chosen (never an id: hexadecimal, or env-…)
	releveAttendre = "wait" // "releve": the lead waits for its own AI
)

// rolesModeleIA: the roles that can have a model of their own on each AI service; Claude's are MODEL, WORKER_MODEL and
// SUBAGENT_MODEL of the project's Working mode, as before.
var rolesModeleIA = []string{"MODEL", "WORKER_MODEL", "SUBAGENT_MODEL"}

// cleModeleIA: "modele:ROLE@SERVICE", the level of its models that service uses for that role in this project.
func cleModeleIA(cle string) (role, fiche string, ok bool) {
	reste, ok := strings.CutPrefix(cle, "modele:")
	role, fiche, avec := strings.Cut(reste, "@")
	return role, fiche, ok && avec && slices.Contains(rolesModeleIA, role) && reIDFiche.MatchString(fiche)
}

// estCleReglageProjet: a setting a project may have (the tool's .env ones apart).
func estCleReglageProjet(cle string) bool {
	_, _, modele := cleModeleIA(cle)
	return slices.Contains(clesReglagesProjet, cle) || estQuotaProjet(cle) || modele
}

// modelesRoles: the project's own levels on that service ({role: level}), nil for none.
func modelesRoles(dossier, fiche string) map[string]string {
	if dossier == "" || fiche == "" {
		return nil
	}
	cf := lireConfig()
	nom, m := nomProjetDossier(cf, dossier), map[string]string{}
	if nom == "" {
		return nil
	}
	for _, role := range rolesModeleIA {
		if v := reglagePropre(cf, nom, "modele:"+role+"@"+fiche); v != "" {
			m[role] = v
		}
	}
	return m
}

// duRole: the model m of that role on this connection: the project's own level for the service, else m.
func (c connexionClaude) duRole(role, m string) string {
	if n := c.Roles[role]; n != "" && c.ia() {
		return n
	}
	return m
}

// modeleChef: the model the lead's session takes on the connection c: the cycle's one (framing, fallback, lighter), or
// the lead's own on that AI.
func (p *pilote) modeleChef(c connexionClaude) string {
	if p.modeleCycle == p.model || p.modeleCycle == "" {
		return c.duRole("MODEL", cmp.Or(p.modeleCycle, p.model))
	}
	return p.modeleCycle
}

// clesProjet: the keys the project of this folder ticked, in its order; nil: a folder Athanor has no project for, or one
// that never chose (a single connection): Settings' key.
func clesProjet(dossier string) []string {
	if dossier == "" {
		return nil // Settings'
	}
	cf := lireConfig()
	nom := nomProjetDossier(cf, dossier)
	if nom == "" {
		return nil
	}
	if v := reglagePropre(cf, nom, "connexions"); v != "" {
		return strings.Split(v, ",")
	}
	return nil
}

// connexionsDuProjet: the keys its lead runs on: all of clesProjet one after the other, or, when "releve" says so, those
// of the first one's AI, then those of the AI that takes over ("wait": none).
func connexionsDuProjet(dossier string) []string {
	ids := clesProjet(dossier)
	if len(ids) < 2 {
		return ids
	}
	cf := lireConfig()
	releve := reglagePropre(cf, nomProjetDossier(cf, dossier), "releve")
	if releve == "" {
		return ids
	}
	var chef, suite []string
	ia := ""
	for _, c := range connexionsPermises(connexionsEffectives(cf.Kit, nil), ids) {
		if ia == "" {
			ia = iaDe(c)
		}
		if iaDe(c) == ia {
			chef = append(chef, c.ID)
		} else if iaDe(c) == releve {
			suite = append(suite, c.ID)
		}
	}
	if len(chef) == 0 {
		return ids
	}
	return append(chef, suite...)
}

// sansCle: the project has no key to run on: there are keys in Settings, none of its own is one of them.
func sansCle(kit, dossier string) bool {
	return len(lireListeConnexions(kit)) > 0 && len(connexionsPermises(connexionsEffectives(kit, nil), clesProjet(dossier))) == 0
}

// clesDepart: "connexions" of a project just created: the only key there is, else none yet (chosen by the owner); "" when
// Settings has no list.
func clesDepart(kit string) string {
	l := connexionsEffectives(kit, nil)
	switch {
	case len(lireListeConnexions(kit)) == 0:
		return ""
	case len(l) == 1:
		return l[0].ID
	}
	return aucuneCle
}

// idsActifs: Settings' keys on, in its order: what a project that never chose runs on.
func idsActifs(l []ConnexionClaude) string {
	var ids []string
	for _, c := range l {
		if c.Actif {
			ids = append(ids, c.ID)
		}
	}
	return cmp.Or(strings.Join(ids, ","), aucuneCle)
}

// figerCles: every project that never chose keeps, as its own choice, the keys it runs on now (l: the list before it
// changes): a key added, or another one chosen for Athanor, changes nothing for it.
func figerCles(l []ConnexionClaude) error {
	if len(l) == 0 {
		return nil
	}
	reglagesProjetsMu.Lock()
	defer reglagesProjetsMu.Unlock()
	m, change := lireReglagesProjets(), false
	for _, p := range lireConfig().Projets {
		if m[p.Nom]["connexions"] == "" {
			if m[p.Nom] == nil {
				m[p.Nom] = map[string]string{}
			}
			m[p.Nom]["connexions"], change = idsActifs(l), true
		}
	}
	if !change {
		return nil
	}
	return ecrireReglagesProjets(m)
}

// oublierCle: the key id leaves the projects that used it, with its limits there: their names, and those left with none.
func oublierCle(id string) (touches, vides []string, err error) {
	reglagesProjetsMu.Lock()
	defer reglagesProjetsMu.Unlock()
	m, change := lireReglagesProjets(), false
	for nom, r := range m {
		for _, cle := range []string{"connexions", "intelligent_cles"} {
			ids := strings.Split(r[cle], ",")
			i := slices.Index(ids, id)
			if i < 0 {
				continue
			}
			change = true
			reste := strings.Join(slices.Delete(ids, i, i+1), ",")
			if cle == "connexions" {
				if touches = append(touches, nom); reste == "" {
					reste, vides = aucuneCle, append(vides, nom)
				}
			}
			if r[cle] = reste; reste == "" {
				delete(r, cle)
			}
		}
		for cle := range r {
			if _, x, ok := cleQuotaProjet(cle); ok && x == id {
				delete(r, cle)
				change = true
			}
		}
	}
	slices.Sort(touches)
	slices.Sort(vides)
	if !change {
		return nil, nil, nil
	}
	return touches, vides, ecrireReglagesProjets(m)
}

// donnerCle: the key id added at the end of those of these projects.
func donnerCle(id string, projets []string) error {
	for _, nom := range projets {
		ids := lireReglagesProjets()[nom]["connexions"]
		if slices.Contains(strings.Split(ids, ","), id) {
			continue
		}
		if ids == "" || ids == aucuneCle {
			ids = id
		} else {
			ids += "," + id
		}
		if _, err := definirReglageProjet(nom, "connexions", ids); err != nil {
			return err
		}
	}
	return nil
}

// migrerClesProjets: once, when a 5.3.0 starts: what every project did with the settings of before becomes its own: its
// keys, the smart quota with its keys and its lighter model when they played for it, and Always go on's limits (Settings'
// alone, each one taking the next key). The file of before is kept beside. Nothing changes in what a project runs on.
func migrerClesProjets(kit string) error {
	q := lireQuotaIntelligent(kit)
	if q.ParProjet || kit == "" || !existeP(filepath.Join(kit, "logs")) {
		return nil
	}
	liberer, err := verrouillerFichier(filepath.Join(kit, "logs", "cles-projets.lock")) // the application and the pilots start together
	if err != nil {
		return err
	}
	defer liberer()
	if q = lireQuotaIntelligent(kit); q.ParProjet {
		return nil
	}
	cf, l := lireConfig(), connexionsEffectives(kit, nil)
	reglagesProjetsMu.Lock()
	defer reglagesProjetsMu.Unlock()
	if b, err := os.ReadFile(fichierReglagesProjets()); err == nil {
		if err := ecrireAtomique(strings.TrimSuffix(fichierReglagesProjets(), ".json")+"-avant-5.3.0.json", b, 0o600); err != nil {
			return err
		}
	}
	m := lireReglagesProjets()
	regles := filepath.Join(kit, "logs", "quota-arret.json")
	for _, p := range cf.Projets {
		r := m[p.Nom]
		if r == nil {
			r = map[string]string{}
		}
		var permises []string
		if v := r["connexions"]; v != "" {
			permises = strings.Split(v, ",")
		}
		siennes := connexionsPermises(l, permises)
		if permises == nil || len(siennes) == 0 { // none ticked, or only keys gone: those on in Settings
			siennes = connexionsPermises(l, nil)
			if len(lireListeConnexions(kit)) > 0 {
				r["connexions"] = idsActifs(l)
			}
		}
		actif := cmp.Or(r["intelligent"], map[bool]string{true: "1", false: "0"}[q.Actif]) == "1"
		continu := actif && cmp.Or(r["continu"], map[bool]string{true: "1", false: "0"}[q.Continu]) == "1"
		delete(r, "continu")
		if actif {
			joue := func(c ConnexionClaude) bool {
				if v := r["intelligent_cles"]; v != "" {
					return c.Type != modeConnexionIA && slices.Contains(strings.Split(v, ","), c.ID)
				}
				return q.joue(c)
			}
			var cles []string
			toutes := true // the subscriptions and them alone: what the smart quota does by itself
			for _, c := range siennes {
				if joue(c) {
					cles = append(cles, c.ID)
				}
				toutes = toutes && joue(c) == (c.Type == modeConnexionAbonnement)
			}
			r["intelligent"] = "1"
			delete(r, "intelligent_cles")
			if len(cles) == 0 {
				delete(r, "intelligent")
			} else if !toutes {
				r["intelligent_cles"] = strings.Join(cles, ",")
			}
			if r["leger"] == "" && q.Leger > 0 && slices.Contains(seuilsLegers, q.Leger) {
				r["leger"] = strconv.Itoa(q.Leger)
			}
		} else {
			delete(r, "intelligent")
			delete(r, "intelligent_cles")
			delete(r, "leger")
		}
		if continu { // its own limits did not play: Settings' did, each one taking the next key
			for cle := range r {
				if estQuotaProjet(cle) {
					delete(r, cle)
				}
			}
			for _, c := range siennes {
				if c.Type != modeConnexionAbonnement {
					continue
				}
				for f, x := range reglesConnexion(regles, "", c.ID, c.Seuil) {
					if x.action != "bascule" {
						r["quota_"+f+"@"+c.ID] = fmt.Sprintf("%d:bascule", int(x.seuil))
					}
				}
			}
		}
		if len(r) > 0 {
			m[p.Nom] = r
		} else {
			delete(m, p.Nom)
		}
	}
	if err := ecrireReglagesProjets(m); err != nil {
		return err
	}
	q.Actif, q.Continu, q.Leger, q.LegerChoisi, q.ParProjet = false, false, 0, true, true
	return ecrireJSONFichier(fichierQuotaIntelligent(kit), q, 0o644)
}

// notifierCleRetiree: the projects that lost a removed key, said on the devices: those left with none, then the others.
func (s *Serveur) notifierCleRetiree(touches, vides []string) {
	for _, nom := range touches {
		texte, page := "cle_t", "suivi"
		if slices.Contains(vides, nom) {
			texte, page = "cle_vide_t", "projet"
		}
		s.notifierAppareils(MessagePush{Titre: s.textePush("cle") + " · " + nom, Texte: strings.Replace(s.textePush(texte), "%k", nom, 1), URL: urlProjet(nom, page), Tag: "cle-" + nom})
	}
}
