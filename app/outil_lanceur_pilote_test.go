package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

// A pilot killed without cleaning up (the PC restarted) leaves its pid; another program that got that pid
// since is no pilot: Start must start one, Stop must not kill that program.
func TestPiloteVivantPidRecycle(t *testing.T) {
	kit, projet := t.TempDir(), t.TempDir()
	autre := exec.Command("sleep", "30")
	if runtime.GOOS == "windows" {
		autre = exec.Command("ping", "-n", "30", "127.0.0.1")
	}
	if err := autre.Start(); err != nil {
		t.Skip(err)
	}
	defer func() { _ = autre.Process.Kill(); _ = autre.Wait() }()
	prive := priveDePilote(kit, projet, estWindows)
	for _, d := range []string{prive, filepath.Join(projet, ".athanor")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(d, "pilot.pid"), []byte(strconv.Itoa(autre.Process.Pid)+"\n"), 0o644)
	}
	if p := piloteVivant(kit, projet); p != 0 {
		t.Fatalf("another program's pid taken for the pilot: %d", p)
	}
}
