package main

// The computer short of memory: past the last free gigabytes, programs no longer start at all, for every project at once
// (2026-12-27: 10 Roblox Studios, 0.6 GB free for half a minute; git itself failed to start). Such a peak is short: a new
// command of Claude waits for its end instead of adding to it, then runs whatever happens.

import "regexp"

const essaisMemoire = 20 // 2 s each: 40 s at most, under the hook's own time limit

var reLibere = regexp.MustCompile(`(?i)\b(kill|taskkill|stop|down|rm|prune|close|clean)`) // it may give memory back: never held

// attendreMemoire: dispo, the memory free and in all (0: not known, never held).
func attendreMemoire(commande string, dispo func() (libre, total uint64), pause func()) {
	for range essaisMemoire {
		libre, total := dispo()
		if libre >= min(2<<30, total/10) || reLibere.MatchString(commande) {
			return
		}
		pause()
	}
}
