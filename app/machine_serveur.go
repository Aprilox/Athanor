package main

// A server's load, live, as the home page shows this computer's (machine.go): the same counters read over SSH every 3 s,
// on one connection kept only while its card or its sheet is looked at. It reads, and never changes anything there.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// scriptMachine: only local disks are given to df (a network one that no longer answers would hang it).
const scriptMachine = `export LC_ALL=C
echo "@@stat"; grep "^cpu " /proc/stat
echo "@@memoire"; grep -E "^(MemTotal|MemAvailable|MemFree):" /proc/meminfo
echo "@@coeurs"; nproc 2>/dev/null || grep -c ^processor /proc/cpuinfo
echo "@@activite"; cat /proc/diskstats 2>/dev/null
echo "@@disques"; df -Pk / $(awk '$1 ~ "^/dev/" && $1 !~ "^/dev/loop" && $2 !~ "^/(boot|snap|etc)" {print $2}' /proc/mounts) 2>/dev/null
echo "@@cartes"; for n in /sys/class/net/*; do [ -e "$n/device" ] && echo "${n##*/}"; done
echo "@@reseaux"; cat /proc/net/dev
echo "@@fin"`

const (
	pasMachine     = 3 * time.Second
	oubliMachine   = 20 * time.Second // nobody looks any more: the connection is closed
	reposMachine   = time.Minute      // after a failure (a refused key tried again and again gets this computer banned)
	lectureMaximum = 15 * time.Second
)

type suiviMachine struct {
	avant, apres *lectureMachine
	vu, echec    time.Time
	err          error
	marche       bool
}

var machinesServeurs = struct {
	sync.Mutex
	l map[string]*suiviMachine
}{l: map[string]*suiviMachine{}}

// analyserMachine: the script's output as a reading of machine.go; false when it is not a Linux that could be read.
func analyserMachine(sortie string, t time.Time) (lectureMachine, bool) {
	sec := sectionsFiche(sortie)
	texte := func(n string) string { return strings.Join(sec[n], "\n") }
	l := lectureMachine{t: t}
	l.cpuOccupe, l.cpuTotal = cpuProcStat(texte("stat"))
	l.ramTotal, l.ramUtil = memProc(texte("memoire"))
	l.coeurs, _ = strconv.Atoi(premier(sec["coeurs"]))
	activite, vus := disquesProc(texte("activite")), map[string]bool{}
	for _, x := range sec["disques"] {
		f := strings.Fields(x)
		if len(f) < 6 || f[0] == "Filesystem" || vus[f[0]] {
			continue
		}
		total, _ := strconv.ParseUint(f[1], 10, 64)
		libre, _ := strconv.ParseUint(f[3], 10, 64)
		if total == 0 {
			continue
		}
		vus[f[0]] = true
		d := disqueBrut{nom: strings.Join(f[5:], " "), total: total * 1024, libre: min(libre, total) * 1024}
		if a, ok := activite[f[0][strings.LastIndex(f[0], "/")+1:]]; ok {
			d.occupe, d.lus, d.ecrits, d.activiteConnue = a[0], a[1], a[2], true
		}
		l.disques = append(l.disques, d)
	}
	for _, r := range reseauxProc(texte("reseaux")) {
		if slices.Contains(sec["cartes"], r.nom) || strings.HasPrefix(r.nom, "e") { // never a bridge nor a container's link
			l.reseaux = append(l.reseaux, r)
		}
	}
	return l, sec["fin"] != nil && l.ramTotal > 0 && l.cpuTotal > 0
}

// suivreMachine reads the server until nobody has asked for a while, or it fails.
func (s *Serveur) suivreMachine(srv ServeurInventaire, m *suiviMachine) {
	var c *ssh.Client
	lire := func() (l lectureMachine, err error) {
		if c == nil {
			ctx, fin := context.WithTimeout(context.Background(), 2*time.Minute)
			c, err = s.connecterServeur(ctx, srv, pausesContact...)
			fin()
			if err != nil {
				c = nil
				return l, err
			}
		}
		ctx, fin := context.WithTimeout(context.Background(), lectureMaximum)
		defer fin()
		r, err := executerSSH(ctx, c, scriptShell(false, scriptMachine), nil, lectureMaximum)
		if err != nil {
			return l, errServeurInjoignable
		}
		l, ok := analyserMachine(string(r.Sortie), time.Now())
		if !ok {
			return l, errFicheIllisible
		}
		return l, nil
	}
	for {
		l, err := lire()
		machinesServeurs.Lock()
		if err != nil {
			m.avant, m.apres, m.err, m.echec = nil, nil, err, time.Now()
		} else {
			m.avant, m.apres, m.err = m.apres, &l, nil
		}
		fini := err != nil || time.Since(m.vu) > oubliMachine
		if fini {
			m.marche = false
			if err == nil {
				m.avant, m.apres = nil, nil // too old for whoever looks next
			}
		}
		machinesServeurs.Unlock()
		if fini {
			if c != nil {
				c.Close()
			}
			return
		}
		time.Sleep(pasMachine)
	}
}

// apiMachineServeur: GET /api/serveurs/{id}/machine: {machine: as GET /api/machine, or null until it is read, raison}.
func (s *Serveur) apiMachineServeur(w http.ResponseWriter, r *http.Request) {
	liste, err := lireServeurs()
	if err != nil {
		s.erreurServeurs(w, err)
		return
	}
	i := slices.IndexFunc(liste, func(x ServeurInventaire) bool { return x.ID == r.PathValue("id") })
	if i < 0 {
		s.erreurServeurs(w, errServeurInconnu)
		return
	}
	srv := liste[i]
	if srv.Etat == "inconnu" || !sondeAuto { // its key is not there yet; the tests' invented servers
		s.ecrireJSON(w, map[string]any{"machine": nil, "raison": ""})
		return
	}
	if s.coffre != nil {
		if _, err := s.coffre.Valeur(srv.Cle); errors.Is(err, errCoffreVerrouille) {
			s.ecrireJSON(w, map[string]any{"machine": nil, "raison": err.Error()})
			return
		}
	}
	machinesServeurs.Lock()
	m := machinesServeurs.l[srv.ID]
	if m == nil {
		m = &suiviMachine{}
		machinesServeurs.l[srv.ID] = m
	}
	m.vu = time.Now()
	if !m.marche && time.Since(m.echec) > reposMachine {
		m.marche, m.err = true, nil
		go s.suivreMachine(srv, m)
	}
	a, b, err := m.avant, m.apres, m.err
	machinesServeurs.Unlock()
	rep := map[string]any{"machine": nil, "raison": ""}
	if err != nil {
		rep["raison"] = err.Error()
	}
	if b != nil {
		v := vueMachine(a, b)
		v.Systeme = "linux"
		rep["machine"] = v
	}
	s.ecrireJSON(w, rep)
}
