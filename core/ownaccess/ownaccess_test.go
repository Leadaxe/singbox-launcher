package ownaccess

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
)

// The settings that open the computer are found in whatever way a server comes,
// and an ordinary server is not taken for one.
func TestFind(t *testing.T) {
	ssh := `{"type":"tailscale","tag":"t","ssh_server":{"enabled":true}}`
	quoted, _ := json.Marshal(map[string]any{"text": ssh})
	for name, c := range map[string]struct{ text, want string }{
		"document":      {ssh, "[remote_sign_in]"},
		"another case":  {`{"type":"tailscale","SSH_Server":{"enabled":true}}`, "[remote_sign_in]"},
		"escaped name":  {`{"type":"tailscale","\u0073sh_server":{"enabled":true}}`, "[remote_sign_in]"},
		"a text inside": {string(quoted), "[remote_sign_in]"},
		"among links":   {"ss://x@a.example:1\n" + ssh, "[remote_sign_in]"},
		"base64":        {base64.StdEncoding.EncodeToString([]byte(ssh)), "[remote_sign_in]"},
		"comments":      {"{ // mine\n\"csd\": {\"wrapper_path\": \"/x\"}}", "[runs_program]"},
		"all":           {`[{"hip":{"wrapper_path":"/x"},"state_directory":"/y"},` + ssh + `]`, "[runs_program remote_sign_in own_folder]"},
		"switched off":  {`{"type":"tailscale","ssh_server":{"enabled":false},"state_directory":""}`, "[]"},
		"ordinary":      {`{"type":"vless","server":"ssh_server.example","tag":"hip"}`, "[]"},
		"a link":        {"vless://11111111-2222-4333-8444-555555555555@a.example:443?type=tcp#csd", "[]"},
	} {
		if got := fmt.Sprint(Find(c.text)); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}
