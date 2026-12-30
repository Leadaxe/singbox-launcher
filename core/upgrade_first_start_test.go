package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/locale"
)

// TestFirstStartAfterUpgrade — a config.json written by the previous version is
// not given to the core: the first start after an upgrade builds it anew, also
// without a network for the template, and the settings of a server that open the
// computer are not in it.
func TestFirstStartAfterUpgrade(t *testing.T) {
	version := constants.AppVersion
	defer func() { constants.AppVersion = version }()
	constants.AppVersion = "v2.5.5"

	l := newSpec129Launcher(t)
	s := state.New()
	sub := state.NewSubscriptionSource("P", "https://s.example/a")
	sub.Nodes = []state.Node{{Kind: state.SourceKindServer, Tag: "ts", Enabled: true, Service: false,
		Body: json.RawMessage(`{"type":"tailscale","hostname":"x","ssh_server":{"enabled":true}}`)}}
	s.Sources = append(s.Sources, sub)
	s.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(l.td.Presets))
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	// As 2.5.4 left it: the record of the build fits the settings on the disk.
	const old = `{"endpoints":[{"type":"tailscale","tag":"ts","ssh_server":{"enabled":true}}]}`
	if err := os.WriteFile(l.configPath, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	saved, err := state.Load(l.statePath)
	if err != nil {
		t.Fatal(err)
	}
	layout := l.ac.FileService.Layout
	if err := locale.UpdateSettings(layout.Data.Bin(), func(x *locale.Settings) {
		x.LastTemplateLauncherVersion, x.LastLauncherVersion = "v2.5.4", "v2.5.4"
		x.ConfigStatePrint = state.SettingsPrint(saved)
	}); err != nil {
		t.Fatal(err)
	}
	if err := l.ac.rebuildConfigBeforeStart(false, nil); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(l.configPath); string(raw) != old {
		t.Fatal("rebuilt without the upgrade: the test checks nothing")
	}

	res, err := RefreshTemplateIfStale(context.Background(), layout, func(context.Context, string, time.Duration) ([]byte, int, error) {
		return nil, 0, errors.New("no network")
	})
	if err == nil || !res.RebuildConfig {
		t.Fatalf("the check of the new version: %+v, %v", res, err)
	}
	l.ac.markConfigOutdated()
	if err := l.ac.rebuildConfigBeforeStart(false, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(l.configPath)
	if err != nil || strings.Contains(string(raw), "ssh_server") || !strings.Contains(string(raw), `"tailscale"`) {
		t.Fatalf("the config of the first start: %v\n%s", err, raw)
	}

	// A record of the previous form does not fit whatever the version is: the
	// builds that skip the check of the version are covered too.
	print := locale.LoadSettings(layout.Data.Bin()).ConfigStatePrint
	if err := locale.UpdateSettings(layout.Data.Bin(), func(x *locale.Settings) { x.ConfigStatePrint = "1:" + strings.TrimPrefix(print, "2:") }); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.configPath, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := l.ac.rebuildConfigBeforeStart(false, nil); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(l.configPath); strings.Contains(string(raw), "ssh_server") {
		t.Fatal("a config of the previous version is taken for a fresh one")
	}
}
