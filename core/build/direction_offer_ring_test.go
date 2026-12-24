package build

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// TestServersThroughOfferingDirectionStay — `vpn ①` предлагает `proxy-out`, а тот
// берёт все серверы. Три сервера папки, пущенные через `vpn ①`, остаются в
// конфиге со своим detour и выходят из состава групп, которые замыкали бы круг;
// у серверов без detour состав прежний.
func TestServersThroughOfferingDirectionStay(t *testing.T) {
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	build := func(detour *state.NodeLink) (servers map[string]string, groups map[string][]string) {
		node := func(tag string) state.Node {
			return state.NewServerSource(tag, json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`)).Node
		}
		work := state.NewFolderSource("Work")
		work.ID, work.Detour = "F", detour
		work.Nodes = []state.Node{node("a"), node("b"), node("c")}
		st := &state.State{Sources: []state.Source{{ID: "D", Node: node("d")}, work}}
		for _, d := range td.GlobalOutbounds() {
			st.Directions = append(st.Directions, configtypes.Direction{Tag: d.Tag, Ref: configtypes.RefTemplate})
		}
		opts := config.NewDirectionBuildOptions(td, nil, template.LocalTarget())
		opts.DryRun = true
		gen, err := config.GenerateOutboundsFromParserConfig(generatorInput(st, td, template.LocalTarget(), false), map[string]int{}, nil, opts)
		if err != nil {
			t.Fatal(err)
		}
		cache := &ParsedCache{}
		for _, raw := range gen.OutboundsJSON {
			cache.Outbounds = append(cache.Outbounds, json.RawMessage(strings.TrimRight(strings.TrimSpace(raw), ",")))
		}
		res, err := BuildConfig(BuildContext{Template: td, Cache: cache, Target: template.LocalTarget()})
		if err != nil {
			t.Fatal(err)
		}
		var out struct {
			Outbounds []struct {
				Tag, Type, Detour string
				Outbounds         []string
			}
		}
		if err := json.Unmarshal(jsonc.ToJSON(res.ConfigJSON), &out); err != nil {
			t.Fatal(err)
		}
		servers, groups = map[string]string{}, map[string][]string{}
		for _, o := range out.Outbounds {
			switch o.Type {
			case "socks":
				servers[o.Tag] = o.Detour
			case "selector", "urltest":
				groups[o.Tag] = o.Outbounds
			}
		}
		return servers, groups
	}
	members := func(groups map[string][]string, tag string) string {
		var out []string
		for _, m := range groups[tag] {
			if len(m) == 1 {
				out = append(out, m)
			}
		}
		return strings.Join(out, "")
	}

	servers, groups := build(&state.NodeLink{Tag: "vpn ①"})
	for _, tag := range []string{"a", "b", "c"} {
		if via, in := servers[tag]; !in || via != "vpn ①" {
			t.Errorf("server %s: in the config %v, detour %q", tag, in, via)
		}
	}
	for _, g := range []string{"proxy-out", "proxy-out-auto", "vpn ①"} {
		if got := members(groups, g); got != "d" {
			t.Errorf("%s has %q, want only d: %v", g, got, groups[g])
		}
	}

	servers, groups = build(nil)
	if len(servers) != 4 || members(groups, "proxy-out") != "dabc" || members(groups, "vpn ①") != "dabc" {
		t.Errorf("without a detour: servers %v, groups %v", servers, groups)
	}
}
