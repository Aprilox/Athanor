package main

import "testing"

func TestAttendreMemoire(t *testing.T) {
	const g = 1 << 30
	for _, c := range []struct {
		commande string
		libres   []uint64
		total    uint64
		pauses   int
	}{
		{"npm test", []uint64{9 * g}, 32 * g, 0},
		{"npm test", []uint64{g, g, 3 * g}, 32 * g, 2},   // the peak passes
		{"npm test", []uint64{g}, 32 * g, essaisMemoire}, // it does not: the command runs all the same
		{"docker stop base", []uint64{g}, 32 * g, 0},     // what gives memory back is never held
		{"npm test", []uint64{g}, 8 * g, 0},              // a small computer: a tenth
		{"npm test", []uint64{0}, 0, 0},                  // not known
	} {
		pauses := 0
		attendreMemoire(c.commande, func() (uint64, uint64) { return c.libres[min(pauses, len(c.libres)-1)], c.total }, func() { pauses++ })
		if pauses != c.pauses {
			t.Errorf("%s, %v of %d: %d pauses, want %d", c.commande, c.libres, c.total, pauses, c.pauses)
		}
	}
	if libre, total := memoireDispo(); libre > total {
		t.Errorf("%d free of %d", libre, total)
	}
}
