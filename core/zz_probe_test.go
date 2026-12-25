package core

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Temporary: the words of the two cores about broken nodes.
func TestZZProbeCoreWords(t *testing.T) {
	requireRealCoreTest(t)
	const k = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAE="
	wg := func(extra string) string {
		return `{"type":"wireguard","tag":"bad]: x","address":["10.0.0.2/32"],"peers":[{"address":"127.0.0.1","port":9,"public_key":"` + k + `","allowed_ips":["0.0.0.0/0"]}]` + extra + `}`
	}
	out := func(s string) string { return `"outbounds":[{"type":"direct","tag":"d"},` + s + `]` }
	end := func(s string) string { return `"outbounds":[{"type":"direct","tag":"d"}],"endpoints":[` + s + `]` }
	warp := func(extra string) string {
		return `{"type":"masque-client","tag":"bad]: x","server":"162.159.198.2","server_port":443,"address":["172.16.0.2/32"],"profile":"cloudflare"` + extra + `}`
	}
	cases := []struct{ name, body string }{
		{"masque outbound without keys", out(`{"type":"masque","tag":"bad]: x","server":"162.159.198.2","server_port":443,"ip":"172.16.0.2/32","profile":"cloudflare"}`)},
		{"masque-client without key", end(warp(""))},
		{"masque-client bad key", end(warp(`,"private_key":"zz","public_key":"zz"`))},
		{"masque-client handshake_detour unknown", end(warp(`,"private_key":"zz","public_key":"zz","handshake_detour":"nope"`))},
		{"masque-client standard with private_key", end(`{"type":"masque-client","tag":"bad","server":"1.2.3.4","server_port":443,"private_key":"x"}`)},
		{"wireguard without key", end(wg(""))},
		{"wireguard bad i3", end(wg(`,"private_key":"` + k + `","jc":4,"jmin":10,"jmax":20,"i1":"<b 0x01>","i3":"<c>"`))},
		{"wireguard bad i1", end(wg(`,"private_key":"` + k + `","i1":"<q>"`))},
		{"wireguard h1=h2", end(wg(`,"private_key":"` + k + `","h1":"5","h2":"5"`))},
		{"wireguard s1", end(wg(`,"private_key":"` + k + `","s1":70000`))},
		{"wireguard address of the peer is a word", end(`{"type":"wireguard","tag":"bad","private_key":"` + k + `","address":["10.0.0.2/32"],"peers":[{"address":"127.0.0.1","port":9,"public_key":"zz","allowed_ips":["0.0.0.0/0"]}]}`)},
		{"detour unknown", out(`{"type":"http","tag":"bad","server":"127.0.0.1","server_port":9,"detour":"nope"}`)},
		{"detour unknown of an endpoint", end(`{"type":"wireguard","tag":"bad","private_key":"` + k + `","address":["10.0.0.2/32"],"detour":"nope","peers":[{"address":"127.0.0.1","port":9,"public_key":"` + k + `","allowed_ips":["0.0.0.0/0"]}]}`)},
		{"detour ring", out(`{"type":"http","tag":"a","server":"127.0.0.1","server_port":9,"detour":"b"},{"type":"http","tag":"b","server":"127.0.0.1","server_port":9,"detour":"a"}`)},
		{"selector member unknown", out(`{"type":"selector","tag":"s","outbounds":["nope"]}`)},
		{"urltest member unknown", out(`{"type":"urltest","tag":"s","outbounds":["nope"]}`)},
		{"chain member unknown", out(`{"type":"chain","tag":"c","outbounds":["d","nope"]}`)},
		{"chain of one", out(`{"type":"chain","tag":"c","outbounds":["d"]}`)},
		{"chain hop by hand", out(`{"type":"chain-hop","tag":"bad","outbound":"d"}`)},
		{"duplicate tag", out(`{"type":"direct","tag":"d"}`)},
		{"unknown type", out(`{"type":"nope","tag":"bad"}`)},
		{"unknown field", out(`{"type":"http","tag":"bad","server":"1.1.1.1","server_port":9,"nope":1}`)},
		{"trojan without tls", out(`{"type":"vless","tag":"bad","server":"1.1.1.1","server_port":9,"uuid":"zz"}`)},
		{"openvpn-client empty", end(`{"type":"openvpn-client","tag":"bad"}`)},
		{"openconnect empty", end(`{"type":"openconnect","tag":"bad"}`)},
		{"ssh bad key", out(`{"type":"ssh","tag":"bad","server":"127.0.0.1","private_key":"zz"}`)},
	}
	for _, version := range []string{"1.14.11-lx.61", "1.15.0-lx.1-rc.12"} {
		ac := newRealCoreLauncher(t).ac
		installRealCore(t, ac, version)
		for _, c := range cases {
			path := filepath.Join(t.TempDir(), "config.json")
			body := `{"log":{"level":"error"},` + c.body + `}`
			if !json.Valid([]byte(body)) {
				t.Fatalf("%s: %s", c.name, body)
			}
			_ = os.WriteFile(path, []byte(body), 0o600)
			raw, err := exec.Command(ac.FileService.SingboxPath, "check", "-c", path).CombinedOutput()
			if err != nil {
				t.Logf("%s | check | %s | %s", version, c.name, stripANSI(string(raw)))
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			raw, _ = exec.CommandContext(ctx, ac.FileService.SingboxPath, "run", "-c", path).CombinedOutput()
			t.Logf("%s | check accepts; run (ended by itself %v) | %s | %s", version, ctx.Err() == nil, c.name, stripANSI(string(raw)))
			cancel()
		}
	}
}
