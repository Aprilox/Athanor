package main

// A cycle the network failed. The pilot spaced its retries as for any error (2, 4, 8… up to 60 min), each one a
// cycle started for nothing while the network was still down, and the last waits long after it was back (seen on
// a real project: 7 cycles lost in a morning). During that wait it now looks every minute whether the service
// answers, and resumes as soon as it does.

import (
	"net"
	"net/url"
	"regexp"
	"time"
)

var reErreurReseau = regexp.MustCompile(`(?i)\b(ENOTFOUND|EAI_AGAIN|ECONNREFUSED|ECONNRESET|ENETUNREACH|EHOSTUNREACH|ETIMEDOUT)\b|can't reach the API server|check your internet`)

// erreurReseau: the cycle's error says the service could not be reached.
func erreurReseau(texte string) bool {
	return reErreurReseau.MatchString(texte)
}

// hoteAPI: the host and port the connection's cycles talk to (Claude's API, or the AI service's own address).
func hoteAPI(c connexionClaude) string {
	if c.ia() && c.IA != nil {
		if u, err := url.Parse(c.IA.URL); err == nil && u.Hostname() != "" {
			port := u.Port()
			if port == "" {
				port = map[bool]string{true: "80", false: "443"}[u.Scheme == "http"]
			}
			return net.JoinHostPort(u.Hostname(), port)
		}
	}
	return "api.anthropic.com:443"
}

// sondeReseau: the host answers (its name resolves and its port opens). Replaced in the tests.
var sondeReseau = func(hote string) bool {
	c, err := net.DialTimeout("tcp", hote, 5*time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// attendreReseau: the pause after a cycle the network failed, cut short as soon as the host answers again. Only
// once it was seen out of reach during this wait: behind a proxy the probe may never pass, and an error that was
// not a real cut keeps its whole pause.
func (p *pilote) attendreReseau(hote string, pauseMin int) {
	coupe := false
	for m := 0; m < pauseMin; m++ {
		if !sondeReseau(hote) {
			if !coupe {
				p.log("No network (" + hote + " out of reach): the pilot looks every minute and resumes as soon as it is back.")
			}
			coupe = true
		} else if coupe {
			p.log("The network is back: the pilot resumes.")
			return
		}
		if p.dormir(60) {
			return
		}
	}
}
