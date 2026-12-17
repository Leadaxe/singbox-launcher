package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// Issue #178: bin/wizard_states/state.json carried meta.target="remote" (a
// machine profile copied over the local one, or a 1.4.x leftover). The local
// profile was then built as a remote one: no experimental.clash_api in
// bin/config.json. The directory decides whose profile it is, not the mark.
func TestLocalProfileIgnoresRemoteMark(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.7-lx.1" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })

	tplRaw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(tplRaw)
	if err != nil {
		t.Fatalf("shipped template: %v", err)
	}
	var tplHead struct {
		ParserConfig struct {
			Outbounds []configtypes.Direction `json:"outbounds"`
		} `json:"parser_config"`
	}
	if err := json.Unmarshal(tplRaw, &tplHead); err != nil || len(tplHead.ParserConfig.Outbounds) == 0 {
		t.Fatalf("template directions: %v", err)
	}

	execDir := t.TempDir()
	binDir := filepath.Join(execDir, "bin")
	if err := os.MkdirAll(filepath.Join(binDir, "wizard_states"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "wizard_template.json"), tplRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	layout := paths.Layout{Data: paths.DataDir(execDir)}

	s := state.New()
	s.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
	s.Directions = append([]configtypes.Direction(nil), tplHead.ParserConfig.Outbounds...)
	s.Sources = []state.Source{state.NewServerSource("n1", json.RawMessage(
		`{"type":"vless","tag":"n1","server":"a.example.com","server_port":443,`+
			`"uuid":"11111111-2222-4333-8444-555555555555",`+
			`"tls":{"enabled":true,"server_name":"a.example.com"}}`))}
	s.Target, s.TargetPlatform, s.TargetArch = "remote", "linux", "amd64"
	statePath := platform.GetWizardStatePath(layout.Data)
	if err := s.Save(statePath); err != nil {
		t.Fatal(err)
	}

	loaded, err := state.Load(statePath)
	if err != nil {
		t.Fatalf("state.Load: %v", err)
	}
	if loaded.Target != "" {
		t.Errorf("local profile loaded with target %q, want local", loaded.Target)
	}

	ac := &AppController{FileService: &services.FileService{Layout: layout, ConfigPath: filepath.Join(binDir, "config.json")}}
	snap, _, err := buildSnapshotFromState(loaded, layout, nil, td)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	res, err := build.BuildConfig(ac.buildContextFromState(loaded, snap, td))
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	var cfg struct {
		Experimental map[string]json.RawMessage `json:"experimental"`
	}
	if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
		t.Fatalf("config.json: %v", err)
	}
	if _, ok := cfg.Experimental["clash_api"]; !ok {
		t.Errorf("experimental.clash_api missing from the local config")
	}

	// A machine profile keeps its mark: the directory is remote/<id>/.
	machinePath := platform.GetWizardStatePathFor(layout.Data, "remote", "m1")
	if err := os.MkdirAll(filepath.Dir(machinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(machinePath); err != nil {
		t.Fatal(err)
	}
	m, err := state.Load(machinePath)
	if err != nil {
		t.Fatalf("state.Load machine: %v", err)
	}
	if m.Target != "remote" {
		t.Errorf("machine profile target = %q, want remote", m.Target)
	}
}
