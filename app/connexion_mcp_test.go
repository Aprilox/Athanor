package main

import (
	"encoding/base64"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// The remote servers signed in to, from Claude Code's credentials: never an expired sign-in, one of another
// address, nor a server the library does not hold.
func TestConnexionsMCP(t *testing.T) {
	kit := t.TempDir()
	ecrireFichier(t, filepath.Join(kit, "extensions", "bibliotheque.json"), `{"mcp":{
		"opaque":{"config":{"url":"https://a.example/mcp"}},
		"nomme":{"config":{"type":"http","url":"https://${HOTE}/mcp"}},
		"perime":{"config":{"url":"https://c.example/mcp"}},
		"renouvele":{"config":{"url":"https://d.example/mcp"}},
		"commence":{"config":{"url":"https://e.example/mcp"}},
		"ailleurs":{"config":{"url":"https://f.example/mcp"}}}}`, 0o644)
	ecrireFichier(t, filepath.Join(kit, "extensions", "secrets.json"), `{"nomme":{"HOTE":"b.example"}}`, 0o600)
	jwt := "e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"email":"moi@b.example"}`)) + ".s"
	id := `{"mcpOAuth":{
		"opaque|1":{"serverName":"opaque","serverUrl":"https://a.example/mcp","accessToken":"x"},
		"nomme|1":{"serverName":"nomme","serverUrl":"https://b.example/mcp","accessToken":"` + jwt + `","expiresAt":2000000},
		"perime|1":{"serverName":"perime","serverUrl":"https://c.example/mcp","accessToken":"x","expiresAt":999999},
		"renouvele|1":{"serverName":"renouvele","serverUrl":"https://d.example/mcp","accessToken":"x","refreshToken":"r","expiresAt":999999},
		"commence|1":{"serverName":"commence","serverUrl":"https://e.example/mcp","accessToken":""},
		"ailleurs|1":{"serverName":"ailleurs","serverUrl":"https://autre.example/mcp","accessToken":"x"},
		"inconnu|1":{"serverName":"inconnu","serverUrl":"https://g.example/mcp","accessToken":"x"}}}`
	r := connexionsMCP(kit, []byte(id), time.UnixMilli(1000000))
	if v := map[string]ConnexionMCP{"opaque": {}, "nomme": {Compte: "moi@b.example"}, "renouvele": {}}; !reflect.DeepEqual(r, v) {
		t.Errorf("%v, expected %v", r, v)
	}
	if r := connexionsMCP(kit, nil, time.Now()); len(r) != 0 {
		t.Errorf("no credentials: %v", r)
	}
}
