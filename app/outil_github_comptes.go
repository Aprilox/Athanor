package main

// The GitHub accounts connected on this computer and the organisations each one opens (5.0.0): what the app shows in
// Settings > Integrations > GitHub, and where a new repository can be created. An organisation decides itself whether
// Athanor's sign-in (the GitHub CLI's) may act in it: the owner grants it on GitHub, nothing here can.
//
//   athanor github accounts     {comptes: [{login, nom, acces_garde, …, organisations: [{login, acces}]}]} (JSON)

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
)

// OrganisationGH: acces "creer" (a repository can be created there), "membre" (its repositories only) or "refuse" (GitHub
// lets Athanor see nothing of it: to be granted on GitHub).
type OrganisationGH struct {
	Login string `json:"login"`
	Acces string `json:"acces"`
}

type CompteGH struct {
	ConnexionGH
	Organisations []OrganisationGH `json:"organisations"`
	Lu            bool             `json:"lu"` // GitHub answered: the list is the real one
}

type ComptesGH struct {
	Comptes []CompteGH `json:"comptes"`
}

// organisationsGH: the organisations of the signed-in account, one GitHub call for the names and one for the rights.
func organisationsGH(gh ghLier) ([]OrganisationGH, bool) {
	l := []OrganisationGH{}
	out, _, err := gh.api("user/orgs?per_page=100")
	var noms []struct {
		Login string `json:"login"`
	}
	if err != nil || json.Unmarshal(out, &noms) != nil {
		return l, false
	}
	var q strings.Builder
	for _, n := range noms {
		if reCompteGH.MatchString(n.Login) {
			fmt.Fprintf(&q, "o%d: organization(login: %q) { viewerCanCreateRepositories } ", len(l), n.Login)
			l = append(l, OrganisationGH{Login: n.Login, Acces: "refuse"})
		}
	}
	if len(l) == 0 {
		return l, true
	}
	// an organisation that refuses gives null and an error (gh then fails): the others are answered all the same
	out, _, _ = gh.api("graphql", "-f", "query=query { "+q.String()+"}")
	var r struct {
		Data map[string]*struct {
			Creer bool `json:"viewerCanCreateRepositories"`
		} `json:"data"`
	}
	if json.Unmarshal(out, &r) != nil || r.Data == nil {
		return l, false
	}
	for i := range l {
		if o := r.Data[fmt.Sprintf("o%d", i)]; o != nil {
			l[i].Acces = map[bool]string{true: "creer", false: "membre"}[o.Creer]
		}
	}
	slices.SortFunc(l, func(a, b OrganisationGH) int {
		return strings.Compare(strings.ToLower(a.Login), strings.ToLower(b.Login))
	})
	return l, true
}

// comptesGHCommande: athanor github accounts, for the app.
func comptesGHCommande(args []string, w io.Writer) int {
	l := []CompteGH{}
	for _, c := range comptesGH() {
		l = append(l, CompteGH{ConnexionGH: c, Organisations: []OrganisationGH{}})
	}
	var g sync.WaitGroup
	for i := range l {
		g.Add(1)
		go func(c *CompteGH) {
			defer g.Done()
			if ses := sessionGardeeGH(c.Login); ses != nil {
				c.Organisations, c.Lu = organisationsGH(ses.gh)
				ses.fermer()
			}
		}(&l[i])
	}
	g.Wait()
	b, _ := json.Marshal(ComptesGH{l})
	fmt.Fprintln(w, string(b))
	return 0
}

// sessionCreationGH: the kept sign-in that creates a repository for proprio, and GitHub's path for it: the account
// itself ("": the first one), or the first account that belongs to that organisation and may act in it.
func sessionCreationGH(proprio string) (*sessionGH, string) {
	if c := lireConnexionGH(proprio); proprio == "" || strings.EqualFold(c.Login, proprio) {
		return sessionGardeeGH(proprio), "user/repos"
	}
	for _, c := range comptesGH() {
		ses := sessionGardeeGH(c.Login)
		if ses == nil {
			continue
		}
		out, _, err := ses.gh.api("user/memberships/orgs/" + proprio)
		var m struct {
			State string `json:"state"`
		}
		if err == nil && json.Unmarshal(out, &m) == nil && m.State == "active" {
			return ses, "orgs/" + proprio + "/repos"
		}
		ses.fermer()
	}
	return nil, ""
}
