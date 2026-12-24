//go:build cgo

package presentation

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// blockMagicNode — объявление блокировки в magic_nodes шаблона, с запятой перед ним.
var blockMagicNode = regexp.MustCompile(`,\s*"block": \{"title": "Block"[^}]*\}`)

// TestRouteFinalSameOnEveryPath — конечное направление с годной и негодной
// целью: боевая сборка, окно и конфиг машины дают один конфиг и одну строку
// отчёта, а Save пишет значение, как было. Негодное (тега нет, Направление
// выключено, узел подписки) уходит на основное Направление шаблона, proxy-out,
// reject, drop и block — на block-out, direct — на direct-out; не годится и замена — все три сборки останавливаются, прежний config.json цел.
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
		// mainOff — proxy-out выключен; on — выключенное Направление включено обратно.
		mainOff, on bool
		// noBlock — шаблон без блокировки.
		noBlock bool
		fails   bool
		// note — пометка в окне; пусто — её нет. ownName — имя своего сервера.
		note, ownName string
	}{
		{name: "subscription node", final: "SUB-NODE", want: "proxy-out", line: "is a subscription node", note: "not used, traffic goes to proxy-out"},
		{name: "missing tag", final: "GONE", want: "proxy-out", line: "does not exist", note: "not used, traffic goes to proxy-out"},
		{name: "switched-off Direction", final: "off", want: "proxy-out", line: "is switched off", note: "not used, traffic goes to proxy-out"},
		{name: "Direction switched back on", final: "off", want: "off", on: true},
		{name: "Direction without servers", final: "empty", want: "proxy-out", line: "does not exist", note: "not used, traffic goes to proxy-out"},
		{name: "saved reject", final: "reject", want: "block-out", line: "traffic is blocked via block-out", note: "not used, traffic is blocked"},
		{name: "saved block", final: "block", want: "block-out", line: "traffic is blocked via block-out", note: "not used, traffic is blocked"},
		{name: "saved direct", final: "direct", want: "direct-out", line: "traffic goes directly via direct-out", note: "not used, traffic goes directly"},
		{name: "direct-out", final: "direct-out", want: "direct-out"},
		{name: "block-out", final: "block-out", want: "block-out"},
		{name: "own server named block", final: "block", want: "block", ownName: "block"},
		{name: "saved drop, proxy-out switched off", final: "drop", want: "block-out", line: "traffic is blocked via block-out", mainOff: true, note: "not used, traffic is blocked"},
		{name: "saved reject, no block-out in the template", final: "reject", noBlock: true, note: "not available, choose another", fails: true},
		{name: "own server", final: "OWN", want: "OWN"},
		{name: "folder server", final: "FOLDER-NODE", want: "FOLDER-NODE"},
		{name: "server named like the auto tag of a switched-off Direction", final: "off-auto", want: "off-auto"},
		{name: "proxy-out switched off, not used", final: "OWN", want: "OWN", mainOff: true},
		{name: "proxy-out is the choice and is switched off", final: "proxy-out", mainOff: true, note: "not available, choose another", fails: true},
		{name: "switched-off Direction, proxy-out switched off", final: "off", mainOff: true, note: "not available, choose another", fails: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			layout := paths.Layout{App: paths.AppDir(root), Data: paths.DataDir(root)}
			statePath := platform.GetWizardStatePath(layout.Data)
			if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
				t.Fatal(err)
			}
			tpl := string(tplRaw)
			if c.noBlock {
				for _, cut := range []string{`, {"type": "block", "tag": "block-out"}`, blockMagicNode.FindString(tpl)} {
					if cut == "" || !strings.Contains(tpl, cut) {
						t.Fatalf("в шаблоне нет %q", cut)
					}
					tpl = strings.Replace(tpl, cut, "", 1)
				}
			}
			if err := os.WriteFile(filepath.Join(layout.Data.Bin(), "wizard_template.json"), []byte(tpl), 0o644); err != nil {
				t.Fatal(err)
			}
			ownName := "OWN"
			if c.ownName != "" {
				ownName = c.ownName
			}
			own := corestate.NewServerSource(ownName, vless)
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
			s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate, Disabled: c.mainOff},
				{Tag: "off", Type: "selector", AddOutbounds: []string{"direct-out"}, Disabled: !c.on},
				{Tag: "empty", Type: "urltest", Filters: map[string]interface{}{"tag": "nothing-matches"}}}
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
			const previous = `{"previous":true}`
			if err := os.WriteFile(ac.FileService.ConfigPath, []byte(previous), 0o644); err != nil {
				t.Fatal(err)
			}
			stopped := func(err error) bool {
				var e *build.RouteFinalUnavailableError
				return errors.As(err, &e)
			}
			if err := ac.RebuildConfigIfDirty(true); stopped(err) != c.fails || err != nil && !c.fails {
				t.Fatalf("боевая сборка: %v", err)
			}
			live, err := os.ReadFile(ac.FileService.ConfigPath)
			if err != nil {
				t.Fatal(err)
			}
			if c.fails && string(live) != previous {
				t.Errorf("прежний config.json заменён:\n%s", live)
			}
			if entries, ready, _ := config.BuildReport(); c.fails && (ready || len(entries) == 0 || entries[len(entries)-1].Kind != config.BuildReportFailed) {
				t.Errorf("в отчёте остановленной сборки нет причины: готов=%v %+v", ready, entries)
			}
			liveReport := ""
			if !c.fails {
				liveReport = strings.Join(buildReportLines(t), "\n")
			}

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
			for name, run := range map[string]func() (string, error){
				"окно": func() (string, error) {
					text, _, err := wizardbusiness.BuildFinalReportConfig(model)
					return text, err
				},
				"машина": func() (string, error) { return wizardbusiness.BuildRemoteConfig(model) },
			} {
				if err := wizardbusiness.ParseAndPreview(p, gen); err != nil {
					t.Fatal(err)
				}
				text, err := run()
				if c.fails {
					if !stopped(err) || text != "" {
						t.Errorf("%s: сборка не остановлена: %v", name, err)
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if compact(text) != compact(string(live)) {
					t.Errorf("%s: конфиг не совпал с боевым\n%s\n---\n%s", name, text, live)
				}
				if report := strings.Join(buildReportLines(t), "\n"); report != liveReport {
					t.Errorf("%s: отчёт\n%s\nбоевой\n%s", name, report, liveReport)
				}
			}

			if got := finalOf(string(live)); !c.fails && got != c.want {
				t.Errorf("route.final = %q, нужно %q", got, c.want)
			}
			if c.line == "" && strings.Contains(liveReport, "Default route") || !strings.Contains(liveReport, c.line) {
				t.Errorf("отчёт:\n%s\nнужна строка %q", liveReport, c.line)
			}
			// Пометка одна и по разбору, и по модели.
			for _, stale := range []bool{false, true} {
				model.PreviewNeedsParse = stale
				got := wizardbusiness.FinalTargetChoices(model)[model.SelectedFinalOutbound]
				if got.MissingNote != c.note || got.Missing != (c.note != "") {
					t.Errorf("разбор устарел: %v, пометка: %q", stale, got.MissingNote)
				}
			}
			offered := func(list []string, tag string) bool {
				for _, t := range list {
					if t == tag {
						return true
					}
				}
				return false
			}
			for _, tag := range []string{"reject", "drop"} {
				if offered(wizardbusiness.FinalTargetOptions(model), tag) || !offered(wizardbusiness.GetRuleTargetOptions(model), tag) {
					t.Errorf("%s: нужен в целях правила и лишний в Default direction", tag)
				}
			}
			saved := ""
			for _, v := range p.CreateStateFromModel("", "").Vars {
				if v.Name == "route_final" {
					saved = v.Value
				}
			}
			if saved != c.final {
				t.Errorf("Save записал %q вместо %q", saved, c.final)
			}
		})
	}
}
