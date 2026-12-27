package main

import (
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestEcranEtat(t *testing.T) {
	if n := unsafe.Sizeof(entreeSouris{}); n != 40 {
		t.Errorf("INPUT is 40 bytes, not %d", n)
	}
	ecranEteint()
	t.Log("state:", ecranEtat.Load())
}

// TestRallumerEcran switches this computer's screen off for a few seconds: ATHANOR_TEST_ECRAN=1 only.
func TestRallumerEcran(t *testing.T) {
	if os.Getenv("ATHANOR_TEST_ECRAN") == "" {
		t.Skip("ATHANOR_TEST_ECRAN not set")
	}
	attendre := func(eteint bool, d time.Duration) bool {
		for fin := time.Now().Add(d); time.Now().Before(fin); time.Sleep(100 * time.Millisecond) {
			if ecranEteint() == eteint {
				return true
			}
		}
		return false
	}
	if ecranEteint() {
		t.Log("off already: switched on first")
	} else {
		const commandeSysteme, ecranVeille = 0x0112, 0xF170 // WM_SYSCOMMAND, SC_MONITORPOWER
		h, _, _ := user32.NewProc("GetShellWindow").Call()  // a single window: a broadcast asks again and again
		user32.NewProc("PostMessageW").Call(h, commandeSysteme, ecranVeille, 2)
		if !attendre(true, 5*time.Second) {
			t.Fatal("the screen did not go off")
		}
		time.Sleep(2 * time.Second)
		if !ecranEteint() {
			t.Skip("somebody switched it back on meanwhile")
		}
	}
	for essai := 1; essai <= 5; essai++ {
		rallumerEcran()
		if attendre(false, 3*time.Second) {
			time.Sleep(3 * time.Second)
			if ecranEteint() {
				t.Fatal("on, then off again")
			}
			t.Log("on again, try", essai)
			return
		}
	}
	t.Fatal("still off after 5 tries")
}
