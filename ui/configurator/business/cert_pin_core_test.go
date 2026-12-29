package business

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/template"
)

// TestCertPinByCore — the fingerprint of a certificate reaches only a core that
// knows it, by a build and by a change of the core; with an older one the server
// says why it may not connect (contract 1.1.292). `insecure` goes with the
// fingerprint, or nothing would check the server; alone it stays (1.1.293).
func TestCertPinByCore(t *testing.T) {
	const link = "hysteria2://pw@h.example:443?sni=h.example&insecure=1&pinSHA256=AA:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa#pinned"
	node, err := subscription.ParseNode(link, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(node.Outbound)
	if err != nil || !strings.Contains(string(body), `"certificate_sha256":["qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqo="]`) {
		t.Fatalf("%v %s", err, body)
	}
	alone := `{"type":"hysteria2","tag":"a","server":"h.example","server_port":443,"password":"pw","tls":{"enabled":true,"insecure":true}}`
	if out, dropped, err := nodeflow.GateForCore("hysteria2", []byte(alone), nodeflow.CoreInfo{Version: "1.14.12-lx.64"}); err != nil || len(dropped) != 0 || string(out) != alone {
		t.Errorf("insecure without a fingerprint: %v %v %s", err, dropped, out)
	}
	root := map[string]json.RawMessage{"outbounds": json.RawMessage("[" + alone + "]")}
	if notes := nodeflow.StripNewFormFields(root, "1.14.12-lx.64"); len(notes) != 0 {
		t.Errorf("insecure without a fingerprint, a change of the core: %v", notes)
	}
	path := filepath.Join(t.TempDir(), "state.json")
	state := `{"meta":{"version":10},"sources":[{"kind":"server","tag":"pinned","enabled":true,"origin":{"kind":"uri","raw":"` + link + `"},"body":` + string(body) + `}]}`
	if err := os.WriteFile(path, []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	prev := build.CoreVersionForTarget
	defer func() { build.CoreVersionForTarget = prev }()
	for version, knows := range map[string]bool{"1.14.12-lx.64": false, "": false, "1.15.0-lx.1-rc.17": true} {
		out, _, err := nodeflow.GateForCore("hysteria2", body, nodeflow.CoreInfo{Version: version})
		if err != nil || strings.Contains(string(out), "certificate_sha256") != knows || strings.Contains(string(out), "insecure") != knows {
			t.Errorf("%q, a build: %v %s", version, err, out)
		}
		root := map[string]json.RawMessage{"outbounds": json.RawMessage("[" + string(body) + "]")}
		nodeflow.StripNewFormFields(root, version)
		if s := string(root["outbounds"]); strings.Contains(s, "certificate_sha256") != knows || strings.Contains(s, "insecure") != knows {
			t.Errorf("%q, a change of the core: %s", version, root["outbounds"])
		}
		build.CoreVersionForTarget = func(template.TargetSpec) string { return version }
		warned := false
		for _, w := range LoadNodeWarnings(path).Lookup("pinned") {
			warned = warned || w.Code == certPinCoreCode
		}
		if warned == knows {
			t.Errorf("%q, the warning of the server: %v", version, warned)
		}
	}
}
