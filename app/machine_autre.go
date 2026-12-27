//go:build !windows && !linux && !darwin

package main

import (
	"runtime"
	"time"
)

func systemeMachine() string { return runtime.GOOS }

// lireMachine: no reader for this system: the processors' count only.
func lireMachine() lectureMachine { return lectureMachine{t: time.Now(), coeurs: runtime.NumCPU()} }

// shortcut: not read on this system, a command is never held there; read it (vm_stat) if macOS ever runs short.
func memoireDispo() (libre, total uint64) { return 0, 0 }
