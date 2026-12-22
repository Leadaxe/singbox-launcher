package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// SPEC 205 §13: правило и DNS-сервер на сервер папки попадают в конфиг под
// его финальным тегом. Снимаются (rule_target_not_root), когда тег носит ещё
// один свой сервер или его занял узел подписки выше.
func TestRuleTargetFolderServer(t *testing.T) {
	tplRaw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(tplRaw)
	if err != nil {
		t.Fatal(err)
	}
	server := func(tag string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(
			`{"type":"vless","server":"a.example.com","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`)}
	}
	folder := func(id, prefix string, nodes ...state.Node) state.Source {
		return state.Source{ID: id, Name: id, Node: state.Node{Kind: state.SourceKindFolder, Enabled: true},
			TagPolicy: &state.TagPolicy{Prefix: prefix}, Nodes: nodes}
	}
	off := server("W-DE")
	off.Enabled = false

	cases := []struct {
		name    string
		sources []state.Source
		kept    bool
	}{
		{"one owner", []state.Source{folder("work", "W-", server("DE"))}, true},
		{"a disabled copy in another folder", []state.Source{folder("work", "W-", server("DE")), folder("copy", "", off)}, true},
		{"a namesake in another folder", []state.Source{folder("work", "W-", server("DE")), folder("home", "", server("W-DE"))}, false},
		{"a disabled standalone namesake", []state.Source{folder("work", "W-", server("DE")), {ID: "root", Node: off}}, false},
		{"captured by a subscription above", []state.Source{
			{ID: "sub", URL: "https://example.com/s", Nodes: []state.Node{server("W-DE")},
				Node: state.Node{Kind: state.SourceKindSubscription, Enabled: true}},
			folder("work", "W-", server("DE"))}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := state.New()
			s.Sources = c.sources
			s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
			s.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
			rule := state.NewInlineRule("Corp", map[string]interface{}{"domain_suffix": []interface{}{"corp.example"}}, "W-DE")
			rule.Enabled = true
			s.Rules = append(s.Rules, rule)
			s.DNS.Servers = append(s.DNS.Servers, state.DNSServer{Kind: state.DNSServerKindUser, Tag: "corp_dns", Enabled: true,
				Body: map[string]interface{}{"type": "udp", "server": "1.1.1.1", "detour": "W-DE"}})

			statePath := filepath.Join(t.TempDir(), "state.json")
			if err := s.Save(statePath); err != nil {
				t.Fatal(err)
			}
			s, err := state.Load(statePath)
			if err != nil {
				t.Fatal(err)
			}
			snap, _, err := buildSnapshotFromState(s, paths.Layout{Data: paths.DataDir(t.TempDir())}, nil, td)
			if err != nil {
				t.Fatalf("snapshot: %v", err)
			}
			res, err := build.BuildConfig(build.BuildContext{Template: td, Cache: snap,
				Preset: build.PresetMergeContext{Rules: s.Rules, DNS: s.DNS}})
			if err != nil {
				t.Fatalf("BuildConfig: %v", err)
			}
			cfg := string(res.ConfigJSON)
			if got := strings.Contains(cfg, "corp.example"); got != c.kept {
				t.Errorf("rule in config = %v, want %v", got, c.kept)
			}
			if got := strings.Contains(cfg, `"corp_dns"`); got != c.kept {
				t.Errorf("DNS server in config = %v, want %v", got, c.kept)
			}
			if want := map[bool]int{true: 0, false: 2}[c.kept]; len(res.TargetsNotRoot) != want {
				t.Errorf("TargetsNotRoot = %+v, want %d", res.TargetsNotRoot, want)
			}
		})
	}
}
