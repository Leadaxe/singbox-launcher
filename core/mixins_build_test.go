package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/mixin"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// Миксины сквозь файл состояния, сборку по поставляемому шаблону и бэкап.
//
// MIXINS_DUMP=<файл> пишет собранный конфиг для `sing-box check`.
func TestMixinsStateBuildBackup(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.10-lx.60" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })

	tplRaw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(tplRaw)
	if err != nil {
		t.Fatal(err)
	}
	var head struct {
		ParserConfig struct {
			Outbounds []configtypes.Direction `json:"outbounds"`
		} `json:"parser_config"`
	}
	if err := json.Unmarshal(tplRaw, &head); err != nil {
		t.Fatal(err)
	}
	mx := func(target, op, value string) mixin.Mixin {
		return mixin.Mixin{Name: target, Enabled: true, Target: target, Op: op, Value: json.RawMessage(value)}
	}
	s := state.New()
	s.Directions = head.ParserConfig.Outbounds
	s.Rules = append(state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets)),
		state.Rule{Kind: state.RuleKindInline, Name: "to mixin", Enabled: true,
			Body: json.RawMessage(`{"domain_suffix":["x.example"],"outbound":"added"}`)},
		state.Rule{Kind: state.RuleKindInline, Name: "to nowhere", Enabled: true,
			Body: json.RawMessage(`{"domain_suffix":["y.example"],"outbound":"gone"}`)})
	s.Sources = []state.Source{state.NewServerSource("n1", json.RawMessage(
		`{"type":"vless","tag":"n1","server":"a.example.com","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`))}
	s.Mixins = []mixin.Mixin{
		mx("inbounds", "append", `{"type":"direct","tag":"dns-in","listen":"127.0.0.1","listen_port":5354}`),
		mx("route.rules[action=hijack-dns]", "before", `{"inbound":["dns-in"],"action":"hijack-dns"}`),
		mx("outbounds", "append", `{"type":"socks","tag":"added","server":"127.0.0.1","server_port":1080}`),
		mx("outbounds[tag=n1]", "merge", `{"tcp_fast_open":true}`),
	}

	path := filepath.Join(t.TempDir(), "state.json")
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Mixins) != 4 || loaded.Mixins[0].ID == "" || !loaded.Mixins[3].SameBody(s.Mixins[3]) {
		t.Fatalf("mixins after save and load: %+v", loaded.Mixins)
	}

	layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
	run := func() (build.Result, error) {
		snap, _, err := buildSnapshotFromState(loaded, layout, nil, td)
		if err != nil {
			t.Fatal(err)
		}
		return build.Build(stateBuildInputs(loaded, snap, td, layout.Data))
	}
	res, err := run()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var cfg struct {
		Inbounds, Outbounds []map[string]any
		Route               struct{ Rules []map[string]any }
	}
	if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
		t.Fatal(err)
	}
	text := string(res.ConfigJSON)
	if !strings.Contains(text, "x.example") || strings.Contains(text, "y.example") {
		t.Error("a rule to an outbound of a mixin must stay, a rule to nowhere must go")
	}
	if len(res.RuleTargetsMissing) != 1 || res.RuleTargetsMissing[0].Target != "gone" {
		t.Errorf("missing targets: %+v", res.RuleTargetsMissing)
	}
	if cfg.Inbounds[len(cfg.Inbounds)-1]["tag"] != "dns-in" || !strings.Contains(text, `"tcp_fast_open": true`) {
		t.Error("mixins did not reach the config")
	}
	links := build.WithoutMixinChanged(map[string]state.NodeLink{"n1": {Tag: "n1"}, "n2": {Tag: "n2"}}, res.MixinChangedTags)
	if len(links) != 1 || links["n2"].Tag != "n2" {
		t.Errorf("a server changed by a mixin must not be switched off by a rejection: %v", links)
	}
	if p := os.Getenv("MIXINS_DUMP"); p != "" {
		if err := os.WriteFile(p, res.ConfigJSON, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Бэкап: id не едут, повторный импорт ничего не добавляет, предупреждений нет.
	file, _, err := backup.Export10(loaded, backup.ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(file)
	parsed, warns, err := backup.Parse(raw)
	if err != nil || len(warns) != 0 || strings.Contains(string(raw), loaded.Mixins[0].ID) {
		t.Fatalf("backup: %v %v", err, warns)
	}
	fresh := state.New()
	for i, want := range []int{4, 0} {
		got, err := backup.ImportFile(fresh, parsed, backup.ImportOptions{})
		if err != nil || got.AddedMixins != want || len(fresh.Mixins) != 4 {
			t.Fatalf("import %d: %+v, %v", i, got, err)
		}
	}

	// Файл без миксинов миксины приёмника не трогает.
	file.Mixins = nil
	raw, _ = json.Marshal(file)
	if parsed, _, err = backup.Parse(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.ImportFile(fresh, parsed, backup.ImportOptions{}); err != nil || len(fresh.Mixins) != 4 {
		t.Fatalf("a file without mixins: %d left, %v", len(fresh.Mixins), err)
	}

	// Отказ миксина — конфига нет, причина названа.
	loaded.Mixins = append(loaded.Mixins, mx("nowhere", "set", "1"))
	_, err = run()
	var failed *mixin.Error
	if !errors.As(err, &failed) || !stoppedByBuild(err) || !strings.Contains(UserError(err).Error(), "nowhere: no match") {
		t.Fatalf("failed mixin: %v", err)
	}
}
