//go:build windows

package main

// The screen switched off by Windows: SetThreadExecutionState keeps a screen on, it does not switch one back on, and
// Roblox Studio or Unreal draw nothing meanwhile (seen on 2026-12-27: 22 minutes lost, and the owner asked to move the
// mouse). The keep-awake program sees it and moves the mouse by one point and back, as a hand would.

import (
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pPowerSettingRegister = windows.NewLazySystemDLL("powrprof.dll").NewProc("PowerSettingRegisterNotification")
	pSendInput            = windows.NewLazySystemDLL("user32.dll").NewProc("SendInput")

	guidEcran  = windows.GUID{Data1: 0x6fe69556, Data2: 0x704a, Data3: 0x47a0, Data4: [8]byte{0x8f, 0x24, 0xc2, 0x8d, 0x93, 0x6f, 0xda, 0x47}} // GUID_CONSOLE_DISPLAY_STATE
	ecranUne   sync.Once
	ecranEtat  atomic.Int32 // 0 not known, else 1 + Windows' value: 1 off, 2 on, 3 dimmed
	ecranAbo   abonnementEnergie
	ecranPoign uintptr
)

// abonnementEnergie: DEVICE_NOTIFY_SUBSCRIBE_PARAMETERS; reglageEnergie: POWERBROADCAST_SETTING.
type abonnementEnergie struct{ rappel, contexte uintptr }
type reglageEnergie struct {
	guid   windows.GUID
	taille uint32
	valeur uint32
}

// entreeSouris: INPUT with its MOUSEINPUT.
type entreeSouris struct {
	genre           uint32
	_               uint32
	dx, dy          int32
	donnee, options uint32
	temps           uint32
	extra           uintptr
}

// ecranEteint: Windows switched the screen off (false when it does not say).
func ecranEteint() bool {
	ecranUne.Do(func() {
		ecranAbo.rappel = syscall.NewCallback(func(_, _ uintptr, r *reglageEnergie) uintptr {
			if r != nil && r.guid == guidEcran {
				ecranEtat.Store(int32(r.valeur) + 1)
			}
			return 0
		})
		if pPowerSettingRegister.Find() != nil {
			return
		}
		// DEVICE_NOTIFY_CALLBACK: Windows calls at once with the state now, then at each change
		pPowerSettingRegister.Call(uintptr(unsafe.Pointer(&guidEcran)), 2, uintptr(unsafe.Pointer(&ecranAbo)), uintptr(unsafe.Pointer(&ecranPoign)))
		for i := 0; i < 20 && ecranEtat.Load() == 0; i++ {
			time.Sleep(50 * time.Millisecond)
		}
	})
	return ecranEtat.Load() == 1
}

// rallumerEcran: one point to the right, then back.
func rallumerEcran() {
	const bouger = 0x0001 // MOUSEEVENTF_MOVE
	for _, dx := range []int32{1, -1} {
		e := entreeSouris{dx: dx, options: bouger}
		pSendInput.Call(1, uintptr(unsafe.Pointer(&e)), unsafe.Sizeof(e))
		time.Sleep(50 * time.Millisecond)
	}
}
