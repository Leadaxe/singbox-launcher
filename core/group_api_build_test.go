package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/ui/configurator/autogroupform"
)

// TestGroupFromAPIIsGroupFromWindow — группа, созданная Debug API, — та же запись,
// что новая группа окна с нетронутой формой, и даёт тот же фрагмент конфига.
func TestGroupFromAPIIsGroupFromWindow(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.10-lx.60" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })
	test.NewTempApp(t)

	raw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatal(err)
	}
	setting := func(name string) autogroupform.VarChoices {
		return autogroupform.VarChoices{Labels: []string{"@" + name}, LabelToValue: map[string]string{"@" + name: "@" + name}}
	}
	members := []state.NodeLink{{Type: configtypes.LinkTypeNode, Tag: "n2"}, {Type: configtypes.LinkTypeNode, Tag: "n1"}}

	for _, mode := range []string{"", configtypes.AutoModeBalancer} {
		blank := func() *state.State {
			st := state.New()
			st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
			st.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
			for _, tag := range []string{"n1", "n2"} {
				st.Sources = append(st.Sources, state.NewServerSource(tag, json.RawMessage(
					`{"type":"vless","server":"a.example.com","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`)))
			}
			return st
		}
		byAPI, byWindow := blank(), blank()

		tag := "G"
		req := stateedit.GroupRequest{Tag: &tag, Members: &members}
		form := autogroupform.New(autogroupform.Choices{Interval: setting("urltest_interval"), Tolerance: setting("urltest_tolerance"), URL: setting("urltest_url")})
		form.Content("", "Mode")
		form.Load(&configtypes.DirectionAuto{Mode: stateedit.NewGroupMode})
		if mode != "" {
			req.Strategy = &stateedit.GroupStrategyRequest{Mode: json.RawMessage(`"` + mode + `"`)}
			form.ModeSelect.SetSelectedIndex(1) // «load balance pool»
		}
		if _, err := stateedit.AddGroup(byAPI, td, req); err != nil {
			t.Fatal(err)
		}
		byWindow.Sources = append(byWindow.Sources, state.Source{ID: byAPI.Sources[2].ID, Node: state.Node{
			Kind: state.SourceKindAuto, Tag: "G", Enabled: true,
			Group: &state.AutoGroup{GroupType: "urltest", Members: members, Strategy: *form.Collect()},
		}})
		a, _ := json.Marshal(byAPI.Sources[2])
		w, _ := json.Marshal(byWindow.Sources[2])
		if string(a) != string(w) {
			t.Errorf("record of the API:\n%s\nof the window:\n%s", a, w)
		}

		fragment := func(st *state.State) string {
			t.Helper()
			path := filepath.Join(t.TempDir(), "state.json")
			if err := st.Save(path); err != nil {
				t.Fatal(err)
			}
			st, err := state.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
			snap, _, err := buildSnapshotFromState(st, layout, nil, td)
			if err != nil {
				t.Fatal(err)
			}
			res, err := build.Build(stateBuildInputs(st, snap, td, layout.Data))
			if err != nil {
				t.Fatal(err)
			}
			var cfg struct {
				Outbounds []map[string]any `json:"outbounds"`
			}
			if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
				t.Fatal(err)
			}
			for _, o := range cfg.Outbounds {
				if o["tag"] == "G" {
					out, _ := json.Marshal(o)
					return string(out)
				}
			}
			return ""
		}
		got, want := fragment(byAPI), fragment(byWindow)
		if got == "" || got != want {
			t.Errorf("config of the API group:\n%s\nof the window group:\n%s", got, want)
		}
		t.Log(got)
	}
}
