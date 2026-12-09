package main

import (
	"testing"
	"time"
)

// TestVeille: the watchdog takes a gap far longer than its interval for the computer's sleep (Start › Sleep in
// the middle of a cycle, Polycore 2026-12-09), never an ordinary look or a late one.
func TestVeille(t *testing.T) {
	for _, c := range []struct {
		precedent, maintenant int64
		attendu               int64
	}{
		{0, 1000, 0},              // the first look
		{1000, 1005, 0},           // an ordinary look
		{1000, 1100, 0},           // late, a busy computer
		{1000, 1000 + 2512, 2512}, // asleep 42 min
	} {
		if g := veille(c.precedent, c.maintenant, 5*time.Second); g != c.attendu {
			t.Errorf("veille(%d, %d) = %d, want %d", c.precedent, c.maintenant, g, c.attendu)
		}
	}
}
