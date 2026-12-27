package stateedit

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// TestEmptyDirectionIssues — о Направлении без серверов говорится, когда оно
// включено и на него ведёт включённое правило; с сервером и без правила — молчим.
func TestEmptyDirectionIssues(t *testing.T) {
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	dir := func(tag, nodes string, include ...string) configtypes.Direction {
		return configtypes.Direction{Tag: tag, Type: "selector", AddOutbounds: include,
			Filters: map[string]interface{}{"tag": "/^" + nodes + "$/i"}}
	}
	rule := func(to string, on bool) state.Rule {
		r := state.NewInlineRule("to "+to, map[string]interface{}{"domain_suffix": []interface{}{to + ".com"}}, to)
		r.Enabled = on
		return r
	}
	st := &state.State{
		Sources: []state.Source{state.NewServerSource("A", json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`))},
		Directions: []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate},
			dir("Full", "A"), dir("Direct", "none", "direct-out"), dir("Blocked", "none"), dir("Unused", "none"), dir("RuleOff", "none")},
		Rules: []state.Rule{rule("Full", true), rule("Direct", true), rule("Blocked", true), rule("RuleOff", false)},
	}
	got := map[string]string{}
	for tag, issue := range EmptyDirectionIssues(st, td) {
		got[tag] = issue.Traffic
	}
	want := map[string]string{"Direct": config.DirectionTrafficDirect, "Blocked": config.DirectionTrafficBlocked}
	if len(got) != len(want) || got["Direct"] != want["Direct"] || got["Blocked"] != want["Blocked"] {
		t.Errorf("got %v, want %v", got, want)
	}
}
