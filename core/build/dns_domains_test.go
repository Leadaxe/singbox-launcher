package build

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// DNS-правила ядру 1.15 — по доменам, без strategy; ядру 1.14 и неизвестной версии
// конфиг байт в байт прежний. DNS_PROOF_DIR — куда сложить конфиги для запуска
// настоящим ядром (CI).
func TestDNSRulesByDomainsOnCore115(t *testing.T) {
	const core115 = "1.15.0-lx.1-rc.12"
	prevCore, prevSets := CoreVersionForTarget, nodeflow.RuleSetContentsOf
	defer func() { CoreVersionForTarget, nodeflow.RuleSetContentsOf = prevCore, prevSets }()
	nodeflow.RuleSetContentsOf = func(map[string]interface{}) (nodeflow.RuleSetContents, bool) {
		return nodeflow.RuleSetContents{}, false
	}
	const (
		sets = `"rule_set":[
 {"tag":"dom","type":"inline","rules":[{"domain_suffix":["example.org"]}]},
 {"tag":"mix","type":"inline","rules":[{"domain_suffix":["example.org"]},{"ip_cidr":["203.0.113.0/24"]}]},
 {"tag":"ips","type":"inline","rules":[{"ip_cidr":["203.0.113.0/24"]}]},
 {"tag":"far","type":"remote","format":"binary","url":"http://127.0.0.1:18999/far.srs","http_client":{"connect_timeout":"1s"}}]`
		mode = `{"action":"reject","domain":["dns-mode.invalid"],"query_type":["TXT"]}`
	)
	for _, c := range []struct {
		name, rules string
		want        string // правила на 1.15; пусто — прежние
		what        []string
	}{
		{"domains only", `{"rule_set":["dom"],"server":"a"}`, "", nil},
		{"mixed", `{"rule_set":["mix"],"server":"a"}`, `{"rule_set":["mix"],"server":"a"},` + mode, nil},
		{"mixed, the mode is new", `{"ip_version":6,"rule_set":["dom"],"action":"predefined","rcode":"NOERROR"},{"rule_set":["mix"],"server":"a"}`, "", nil},
		{"only IP", `{"rule_set":["ips"],"server":"a"}`, " ", []string{"only_ip"}},
		{"only IP beside domains", `{"rule_set":["ips","dom"],"server":"a"}`, `{"rule_set":["dom"],"server":"a"}`, []string{"ip_dropped"}},
		{"only IP by the source", `{"rule_set":["ips"],"rule_set_ip_cidr_match_source":true,"server":"a"}`, " ", []string{"only_ip"}},
		{"unknown list", `{"rule_set":["far"],"server":"a"}`, " ", []string{"unknown_set"}},
		{"strategy", `{"domain":["a.com"],"server":"a","strategy":"ipv4_only"}`, `{"domain":["a.com"],"server":"a"}`, []string{"strategy_gone"}},
		{"strategy and a mixed list", `{"rule_set":["mix"],"server":"a","strategy":"ipv4_only"}`, `{"rule_set":["mix"],"server":"a"},` + mode, []string{"strategy_gone"}},
		{"strategy is the only option", `{"domain":["a.com"],"action":"route-options","strategy":"ipv4_only"}`, " ", []string{"strategy_gone"}},
		{"addresses in the rule", `{"ip_cidr":["203.0.113.0/24"],"server":"a"}`, " ", []string{"only_ip"}},
		{"addresses beside a domain", `{"domain":["a.com"],"ip_is_private":true,"server":"a"}`, `{"domain":["a.com"],"server":"a"}`, []string{"ip_dropped"}},
		{"and held by a domain", `{"type":"logical","mode":"and","rules":[{"domain":["a.com"]},{"ip_cidr":["203.0.113.0/24"]}],"server":"a"}`,
			`{"type":"logical","mode":"and","rules":[{"domain":["a.com"]}],"server":"a"}`, []string{"ip_dropped"}},
		{"and without a domain", `{"type":"logical","mode":"and","rules":[{"network":["tcp"]},{"ip_cidr":["203.0.113.0/24"]}],"server":"a"}`, " ", []string{"only_ip"}},
		{"match_response is explicit", `{"domain":["a.com"],"action":"evaluate","server":"a"},{"match_response":true,"ip_cidr":["203.0.113.0/24"],"server":"b"}`, "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := `{"dns":{"servers":[{"type":"udp","tag":"a","server":"192.0.2.53"},{"type":"udp","tag":"b","server":"192.0.2.54"}],"rules":[],"final":"b"},
"outbounds":[{"type":"direct","tag":"direct-out"}],"route":{` + sets + `,"rules":[{"rule_set":["far"],"outbound":"direct-out"}],"final":"direct-out","default_domain_resolver":"a"}}`
			var user []state.DNSRule
			var bodies []map[string]interface{}
			if err := json.Unmarshal([]byte("["+c.rules+"]"), &bodies); err != nil {
				t.Fatal(err)
			}
			for _, b := range bodies {
				user = append(user, state.DNSRule{Kind: state.DNSRuleKindUser, Name: "Mine", Enabled: true, Body: b})
			}
			at := func(version string) Result {
				t.Helper()
				CoreVersionForTarget = func(template.TargetSpec) string { return version }
				td := minimalTemplateData(t, raw)
				td.ConfigOrder = []string{"dns", "outbounds", "route"} // иначе порядок случайный
				res, err := BuildConfig(BuildContext{Template: td, DNS: DNSConfig{Servers: []json.RawMessage{
					json.RawMessage(`{"type":"udp","tag":"a","server":"192.0.2.53"}`), json.RawMessage(`{"type":"udp","tag":"b","server":"192.0.2.54"}`)}}, Preset: PresetMergeContext{DNS: state.DNSOptions{Rules: user}}})
				if err != nil {
					t.Fatal(err)
				}
				return res
			}
			rulesOf := func(cfg []byte) []interface{} {
				t.Helper()
				var out struct {
					DNS struct {
						Rules []interface{} `json:"rules"`
					} `json:"dns"`
				}
				if err := json.Unmarshal(cfg, &out); err != nil {
					t.Fatal(err)
				}
				return out.DNS.Rules
			}
			list := func(s string) []interface{} {
				out := []interface{}{}
				if err := json.Unmarshal([]byte("["+s+"]"), &out); err != nil {
					t.Fatal(err)
				}
				return out
			}
			old, unknown, fresh := at("1.14.11-lx.61"), at(""), at(core115)
			if !reflect.DeepEqual(rulesOf(old.ConfigJSON), list(c.rules)) || len(old.DNSRuleChanges) != 0 || !bytes.Equal(old.ConfigJSON, unknown.ConfigJSON) {
				t.Fatalf("core 1.14: %v, same as unknown: %v, changes %v", rulesOf(old.ConfigJSON), bytes.Equal(old.ConfigJSON, unknown.ConfigJSON), old.DNSRuleChanges)
			}
			want := c.want
			if want == "" {
				want = c.rules
			}
			if got := rulesOf(fresh.ConfigJSON); len(got)+len(list(want)) > 0 && !reflect.DeepEqual(got, list(want)) {
				t.Fatalf("core 1.15: %v, want %s", got, want)
			}
			var what []string
			for _, d := range fresh.DNSRuleChanges {
				if what = append(what, d.What); d.Rule != "Mine" {
					t.Errorf("rule is named %q", d.Rule)
				}
			}
			if !reflect.DeepEqual(what, c.what) {
				t.Errorf("changes %v, want %v", what, c.what)
			}
			// Готовый конфиг, собранный для 1.14, перед отправкой ядру 1.15.
			sent, _ := config.ConfirmConfigForCore(old.ConfigJSON, core115)
			if !reflect.DeepEqual(rulesOf(sent), rulesOf(fresh.ConfigJSON)) {
				t.Errorf("sent to core 1.15: %s", sent)
			}
			if dir := os.Getenv("DNS_PROOF_DIR"); dir != "" {
				name := strings.NewReplacer(" ", "-", ",", "").Replace(c.name)
				for kind, body := range map[string][]byte{"built": fresh.ConfigJSON, "sent": sent, "before": old.ConfigJSON} {
					if err := os.WriteFile(filepath.Join(dir, name+"."+kind+".json"), body, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}
