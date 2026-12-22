//go:build cgo

package presentation

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// TestRouteFinalSameOnEveryPath — конечное направление на узел подписки, на
// несуществующий тег и на свой сервер: боевая сборка, окно и конфиг машины
// дают один конфиг и одну строку отчёта, а Save пишет значение, как было.
// Направление vpn-1 есть — потерянная цель уходит на него; нет — остаётся.
// Исключение — выключенное Направление: окно переводит его на умолчание
// шаблона и так сохраняет, сборка без окна — на vpn-1.
func TestRouteFinalSameOnEveryPath(t *testing.T) {
	t.Cleanup(config.ResetBuildReport)
	tplRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	vless := json.RawMessage(`{"type":"vless","server":"a.example.com","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`)

	// Файл этого компьютера пишется без комментариев; порядок ключей сверяется.
	compact := func(text string) string {
		var out bytes.Buffer
		if err := json.Compact(&out, jsonc.ToJSON([]byte(text))); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	finalOf := func(text string) string {
		var cfg struct {
			Route struct {
				Final string `json:"final"`
			} `json:"route"`
		}
		if err := json.Unmarshal(jsonc.ToJSON([]byte(text)), &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg.Route.Final
	}
	for _, c := range []struct {
		name, final, want, line string
		noVPN1, lost            bool
		// window — во что окно переводит значение; пусто — не меняет.
		window string
	}{
		{name: "subscription node", final: "SUB-NODE", want: "vpn-1", line: "is a subscription node", lost: true},
		{name: "missing tag", final: "GONE", want: "vpn-1", line: "does not exist", lost: true},
		{name: "missing tag, no vpn-1", final: "GONE", want: "GONE", noVPN1: true, lost: true},
		{name: "subscription node, no vpn-1", final: "SUB-NODE", want: "SUB-NODE", noVPN1: true, lost: true},
		{name: "own server", final: "OWN", want: "OWN"},
		{name: "folder server", final: "FOLDER-NODE", want: "FOLDER-NODE"},
		{name: "server named like the auto tag of a disabled Direction", final: "off-auto", want: "off-auto"},
		{name: "disabled Direction", final: "off", want: "vpn-1", line: "does not exist", window: "proxy-out"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			layout := paths.Layout{App: paths.AppDir(root), Data: paths.DataDir(root)}
			statePath := platform.GetWizardStatePath(layout.Data)
			if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(layout.Data.Bin(), "wizard_template.json"), tplRaw, 0o644); err != nil {
				t.Fatal(err)
			}
			own := corestate.NewServerSource("OWN", vless)
			own.ID = "own"
			offAuto := corestate.NewServerSource("off-auto", vless)
			offAuto.ID = "off-auto"
			node := func(tag string) []corestate.Node {
				return []corestate.Node{{Kind: corestate.SourceKindServer, Tag: tag, Enabled: true, Body: vless}}
			}
			s := corestate.New()
			s.Sources = []corestate.Source{{ID: "sub", Name: "sub", URL: "https://example.com/sub",
				Nodes: node("SUB-NODE"), Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true}},
				{ID: "folder", Name: "folder", Nodes: node("FOLDER-NODE"),
					Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true}}, own, offAuto}
			s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate},
				{Tag: "off", Type: "selector", AddOutbounds: []string{"direct-out"}, Disabled: true}}
			if !c.noVPN1 {
				s.Directions = append(s.Directions, config.Direction{Tag: "vpn-1", Type: "selector", AddOutbounds: []string{"direct-out"}})
			}
			s.Vars = []corestate.SettingVar{{Name: "clash_secret", Value: "s"}, {Name: "proxy_in_password", Value: "p"},
				{Name: "route_final", Value: c.final}}
			if err := s.Save(statePath); err != nil {
				t.Fatal(err)
			}

			ac := &core.AppController{
				FileService:  &services.FileService{Layout: layout, ConfigPath: filepath.Join(layout.Data.Bin(), "config.json")},
				StateService: services.NewStateService(),
			}
			ac.ConfigService = core.NewConfigService(ac)
			if err := ac.RebuildConfigIfDirty(true); err != nil {
				t.Fatalf("боевая сборка: %v", err)
			}
			live, err := os.ReadFile(ac.FileService.ConfigPath)
			if err != nil {
				t.Fatal(err)
			}
			liveReport := strings.Join(buildReportLines(t), "\n")

			model := wizardmodels.NewWizardModel()
			if model.TemplateData, err = wizardtemplate.LoadTemplateData(layout); err != nil {
				t.Fatal(err)
			}
			model.DataDir = layout.Data
			model.Target = wizardtemplate.LocalTarget()
			p := NewWizardPresenter(model, &GUIState{}, nil)
			loaded, err := corestate.Load(statePath)
			if err != nil {
				t.Fatal(err)
			}
			if err := p.LoadState(loaded); err != nil {
				t.Fatal(err)
			}
			p.InitializeTemplateState()
			wizardbusiness.ApplyDNSVarsFromSettingsToModel(model)
			gen := &wizardbusiness.ConfigServiceAdapter{CoreConfigService: ac.ConfigService}
			for name, build := range map[string]func() (string, error){
				"окно": func() (string, error) {
					text, _, err := wizardbusiness.BuildFinalReportConfig(model)
					return text, err
				},
				"машина": func() (string, error) { return wizardbusiness.BuildRemoteConfig(model) },
			} {
				if err := wizardbusiness.ParseAndPreview(p, gen); err != nil {
					t.Fatal(err)
				}
				text, err := build()
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if c.window != "" {
					if got := finalOf(text); got != c.window {
						t.Errorf("%s: route.final = %q, нужно %q", name, got, c.window)
					}
					continue
				}
				if compact(text) != compact(string(live)) {
					t.Errorf("%s: конфиг не совпал с боевым\n%s\n---\n%s", name, text, live)
				}
				if report := strings.Join(buildReportLines(t), "\n"); report != liveReport {
					t.Errorf("%s: отчёт\n%s\nбоевой\n%s", name, report, liveReport)
				}
			}

			if got := finalOf(string(live)); got != c.want {
				t.Errorf("route.final = %q, нужно %q", got, c.want)
			}
			if c.line == "" && strings.Contains(liveReport, "Default route") || !strings.Contains(liveReport, c.line) {
				t.Errorf("отчёт:\n%s\nнужна строка %q", liveReport, c.line)
			}
			// Пометка одна и по разбору, и по модели.
			for _, stale := range []bool{false, true} {
				model.PreviewNeedsParse = stale
				if got := wizardbusiness.FinalTargetChoices(model)[model.SelectedFinalOutbound].Missing; got != c.lost {
					t.Errorf("разбор устарел: %v, пометка: %v", stale, got)
				}
			}
			saved := ""
			for _, v := range p.CreateStateFromModel("", "").Vars {
				if v.Name == "route_final" {
					saved = v.Value
				}
			}
			want := c.final
			if c.window != "" {
				want = c.window
			}
			if saved != want {
				t.Errorf("Save записал %q вместо %q", saved, want)
			}
		})
	}
}
