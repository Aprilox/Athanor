package main

import (
	"strings"
	"testing"
	"time"
)

// TestMachineServeur: two readings of a server (as a real Debian answers) give its load: neither a container's link nor a
// bind mount of the same disk counts; what is not a Linux is refused.
func TestMachineServeur(t *testing.T) {
	lu := func(cpu, disque, net string) string {
		return "@@stat\ncpu  " + cpu + "\n@@memoire\nMemTotal: 1000 kB\nMemFree: 1 kB\nMemAvailable: 750 kB\n@@coeurs\n12\n@@activite\n 254 2 vda2 1 0 " + disque + " 0 0 0 0 0 0 300 0 0\n" +
			"@@disques\nFilesystem 1024-blocks Used Available Capacity Mounted on\n/dev/vda2 200 40 150 21% /\n/dev/vda2 200 40 150 21% /srv\n@@cartes\nens3\n" +
			"@@reseaux\n face |bytes\n ens3: " + net + " 0 0 0 0 0 0 0 0 0\n veth1: 9 0 0 0 0 0 0 0 9 0\n tailscale0: 9 0 0 0 0 0 0 0 9 0\n@@fin\n"
	}
	t0 := time.Now()
	a, ok1 := analyserMachine(lu("100 0 0 900 0 0 0 0", "0", "1000"), t0)
	b, ok2 := analyserMachine(strings.ReplaceAll(lu("150 0 0 950 0 0 0 0", "4", "3000"), "\n", "\r\n"), t0.Add(2*time.Second))
	if !ok1 || !ok2 {
		t.Fatal("not read")
	}
	v := vueMachine(&a, &b)
	if v.CPU != 50 || v.Coeurs != 12 || v.RAMTotal != 1000*1024 || v.RAMUtil != 250*1024 {
		t.Errorf("processors, memory: %+v", v)
	}
	if len(v.Disques) != 1 || v.Disques[0].Nom != "/" || v.Disques[0].Libre != 150*1024 || v.Disques[0].Lecture != 1024 {
		t.Errorf("disks: %+v", v.Disques)
	}
	if len(v.Reseaux) != 1 || v.Reseaux[0].Nom != "ens3" || v.Reseaux[0].Entree != 1000 {
		t.Errorf("network: %+v", v.Reseaux)
	}
	for _, x := range []string{"", "This account is currently not available.", "@@stat\n@@fin\n", strings.TrimSuffix(lu("1 0 0 1 0 0 0 0", "0", "0"), "@@fin\n")} {
		if _, ok := analyserMachine(x, t0); ok {
			t.Errorf("accepted: %q", x)
		}
	}
}
