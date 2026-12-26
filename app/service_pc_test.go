package main

import "testing"

// TestGardeServicePC: Docker Desktop is never started from inside a native Windows cycle, which would close it at its
// end; the pilot's own way and every other docker command go through.
func TestGardeServicePC(t *testing.T) {
	t.Setenv("JOURNAL_ARRET", "x/arret.log")
	for c, refuse := range map[string]bool{
		"docker desktop start":                                             true,
		"cd /tmp && docker desktop restart 2>&1 | tail -3":                 true,
		"timeout 100 docker.exe desktop restart":                           true,
		`"/c/Program Files/Docker/Docker/Docker Desktop.exe" &`:            true,
		`start "" "C:\\Program Files\\Docker\\Docker\\Docker Desktop.exe"`: true,
		"pc-exec --keep docker desktop start":                              false,
		"docker desktop status":                                            false,
		"docker start web":                                                 false,
		`grep -n "docker desktop start" notes.md`:                          false,
		`echo "Docker Desktop.exe is closed"`:                              false,
	} {
		if r := gardeServicePC(c); (r != "") != refuse {
			t.Errorf("%q: refused %v, want %v", c, r != "", refuse)
		}
	}
	t.Setenv("JOURNAL_ARRET", "")
	if gardeServicePC("docker desktop start") != "" {
		t.Error("refused out of a native Windows cycle")
	}
}
