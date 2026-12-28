package config

import (
	"encoding/json"
	"testing"
)

// A config built for core rc.13 and run by an older one: the WARP server on IPv6
// behind a jump server is blocked, it never goes directly; the AmneziaWG line the
// core cannot read and the format of WARP it does not know are left out.
func TestGateConfigForOlderCore(t *testing.T) {
	const cfg = `{"outbounds":[{"type":"direct","tag":"de"}],"endpoints":[
		{"type":"masque-client","tag":"warp","server":"2001:db8::2","server_port":443,"profile":"cloudflare","private_key":"a","public_key":"b","address":["172.16.0.2/32","2001:db8:1::2/128"],"handshake_detour":"de"},
		{"type":"wireguard","tag":"awg","private_key":"a","address":["10.0.0.2/32"],"i1":"<r 8>","i3":"<c>","profile":"cloudflare","peers":[{"address":"192.0.2.1","port":1,"public_key":"b","allowed_ips":["10.0.0.0/8"]}]}]}`
	for version, want := range map[string]struct {
		warp    string
		counter bool
	}{
		"1.15.0-lx.1-rc.13": {"masque-client", true}, "1.15.0-lx.1": {"masque-client", true},
		"1.15.0-lx.1-rc.12": {"block", false}, "1.14.11-lx.61": {"block", false}, "": {"block", false},
		"1.14.11-lx.62": {"block", true}, "1.15.0-lx.1-rc.15": {"masque-client", true},
	} {
		var out struct{ Outbounds, Endpoints []map[string]interface{} }
		if err := json.Unmarshal(GateConfigJSONForCore([]byte(cfg), version), &out); err != nil {
			t.Fatal(err)
		}
		nodes := map[string]map[string]interface{}{}
		for _, e := range append(out.Outbounds, out.Endpoints...) {
			nodes[e["tag"].(string)] = e
		}
		if nodes["warp"]["type"] != want.warp {
			t.Errorf("core %q: warp is %v", version, nodes["warp"])
		}
		if profile := nodes["awg"]["profile"]; (profile != nil) != (version == "1.15.0-lx.1" || version == "1.15.0-lx.1-rc.15") {
			t.Errorf("core %q: profile is %v", version, profile)
		}
		if awg := nodes["awg"]; awg["i1"] != "<r 8>" || (awg["i3"] != nil) != want.counter {
			t.Errorf("core %q: awg is %v", version, awg)
		}
	}
}
