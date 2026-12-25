//go:build cgo

package presentation

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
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

// buildReportLines — отчёт последней сборки строками, без порядка записей.
func buildReportLines(t *testing.T) []string {
	t.Helper()
	entries, ready, _ := config.BuildReport()
	if !ready {
		t.Fatal("отчёт сборки не готов")
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, fmt.Sprintf("%s|%s|%s|%s", e.Kind, e.Code, e.Subject, e.Reason))
	}
	sort.Strings(out)
	return out
}

// urltestInterval — интервал проверки группы tag в конфиге.
func urltestInterval(t *testing.T, cfg []byte, tag string) string {
	t.Helper()
	var parsed struct {
		Outbounds []struct{ Tag, Interval string } `json:"outbounds"`
	}
	if err := json.Unmarshal(jsonc.ToJSON(cfg), &parsed); err != nil {
		t.Fatal(err)
	}
	for _, o := range parsed.Outbounds {
		if o.Tag == tag {
			return o.Interval
		}
	}
	return ""
}

// TestBothBuildPathsAgree — одно состояние через боевую сборку (Save, Start) и
// через сборку Конфигуратора («Итог», конфиг машины) даёт один конфиг и один
// отчёт. В состоянии всё, на чём пути расходились: правило на узел подписки,
// detour на выключенное Направление, правило с нескачанным набором; и подписка
// без узлов рядом со своим сервером — собирать её отсутствие не мешает.
func TestBothBuildPathsAgree(t *testing.T) {
	t.Cleanup(config.ResetBuildReport)
	tplRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := wizardtemplate.ParseTemplateData(tplRaw)
	if err != nil {
		t.Fatal(err)
	}
	vless := json.RawMessage(`{"type":"vless","server":"a.example.com","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`)
	subscription := func(id string, nodes ...corestate.Node) corestate.Source {
		return corestate.Source{ID: id, Name: id, URL: "https://example.com/" + id, Nodes: nodes,
			Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true}}
	}
	own := corestate.NewServerSource("OWN", vless)
	own.ID = "own"
	own.Detour = &corestate.NodeLink{Tag: "vpn-off"}
	off := corestate.NewServerSource("OFF", vless)
	off.ID, off.Enabled = "off", false
	subNode := corestate.Node{Kind: corestate.SourceKindServer, Tag: "SUB-NODE", Enabled: true, Body: vless}
	rule := func(name, domain, target string) corestate.Rule {
		r := corestate.NewInlineRule(name, map[string]interface{}{"domain_suffix": []interface{}{domain}}, target)
		r.Enabled = true
		return r
	}
	uncached := corestate.NewSrsRule("Uncached", []string{"https://example.com/uncached.srs"}, "direct-out")
	uncached.Enabled = true

	for _, c := range []struct {
		name    string
		sources []corestate.Source
		// noDirections — в файле нет ни одного Направления.
		noDirections bool
		// badSettings — допуск и адрес проверки, которые ядро не примет.
		badSettings bool
	}{
		{"subscription with nodes", []corestate.Source{subscription("full", subNode), own}, false, false},
		{"only an empty subscription", []corestate.Source{subscription("empty"), own}, false, false},
		{"no Directions in the state", []corestate.Source{subscription("full", subNode), own}, true, false},
		{"unusable URL test settings", []corestate.Source{subscription("full", subNode), own}, false, true},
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
			s := corestate.New()
			s.Sources = append(append([]corestate.Source(nil), c.sources...), off)
			s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate, Updates: []config.OutboundUpdate{
				{Ref: config.RefUser, Patch: map[string]interface{}{"type": "urltest", "options": map[string]interface{}{"interval": "@urltest_interval"}}}}},
				{Tag: "vpn-off", Type: "selector", AddOutbounds: []string{"direct-out"}, Disabled: true}}
			if c.noDirections {
				s.Directions = nil
			}
			s.Rules = append(corestate.SeedRequiredRules(nil, wizardtemplate.RuleOrderSpecs(td.Presets)),
				rule("To subscription node", "sub.example", "SUB-NODE"), rule("To own server", "own.example", "OWN"), rule("To nowhere", "gone.example", "GONE-TARGET"), rule("To switched off", "off.example", "OFF"), uncached)
			s.LatePresetsSeeded = nil
			// Секреты заданы: пустые каждая сборка придумала бы заново.
			s.Vars = []corestate.SettingVar{{Name: "clash_secret", Value: "s"}, {Name: "proxy_in_password", Value: "p"}, {Name: "urltest_interval", Value: "7m"}}
			if c.badSettings {
				s.Vars = append(s.Vars, corestate.SettingVar{Name: "urltest_tolerance", Value: "33.5"}, corestate.SettingVar{Name: "urltest_url", Value: "cp.example/204"})
			}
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
			liveReport := buildReportLines(t)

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
			// Резолвер в окне снят: в конфиге — умолчание шаблона, как у Save.
			model.DefaultDomainResolver = ""
			if err := wizardbusiness.ParseAndPreview(p, &wizardbusiness.ConfigServiceAdapter{CoreConfigService: ac.ConfigService}); err != nil {
				t.Fatalf("разбор Конфигуратора: %v", err)
			}
			wizard, _, err := wizardbusiness.BuildFinalReportConfig(model)
			if err != nil {
				t.Fatalf("сборка Конфигуратора: %v", err)
			}
			wizardReport := buildReportLines(t)

			var a, b interface{}
			if err := json.Unmarshal(jsonc.ToJSON(live), &a); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(jsonc.ToJSON([]byte(wizard)), &b); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(a, b) {
				t.Errorf("конфиги разошлись\nбоевой:\n%s\nКонфигуратор:\n%s", live, wizard)
			}
			if !reflect.DeepEqual(liveReport, wizardReport) {
				t.Errorf("отчёты разошлись\nбоевой:\n%s\nКонфигуратор:\n%s", strings.Join(liveReport, "\n"), strings.Join(wizardReport, "\n"))
			}

			// Конфиг машины собирается тем же путём и отдаёт те же потери.
			if err := wizardbusiness.ParseAndPreview(p, &wizardbusiness.ConfigServiceAdapter{CoreConfigService: ac.ConfigService}); err != nil {
				t.Fatal(err)
			}
			if remote, err := wizardbusiness.BuildRemoteConfig(model); err != nil || remote != wizard {
				t.Errorf("конфиг машины разошёлся с «Итогом»: %v", err)
			}
			if got := buildReportLines(t); !reflect.DeepEqual(got, wizardReport) {
				t.Errorf("отчёт машины разошёлся с «Итогом»:\n%s", strings.Join(got, "\n"))
			}

			// Предмет проверки на месте, а не совпал пустым.
			cfg, report := string(live), strings.Join(liveReport, "\n")
			for _, want := range []string{"own.example", `"OWN"`} {
				if !strings.Contains(cfg, want) {
					t.Errorf("в конфиге нет %s", want)
				}
			}
			if want := wizardbusiness.TemplateDefaultDomainResolver(model); want == "" || !strings.Contains(cfg, `"server": "`+want+`"`) {
				t.Errorf("в конфиге нет резолвера шаблона %q", want)
			}
			for _, want := range []string{`Setting "URLTest tolerance (ms)": the value "33.5" cannot be used — 100 is used instead`,
				`Setting "URLTest URL": the value "cp.example/204" cannot be used — https://cp.cloudflare.com/generate_204 is used instead`} {
				if strings.Contains(report, want) != c.badSettings {
					t.Errorf("негодные настройки: %v, отчёт:\n%s", c.badSettings, report)
				}
			}
			if strings.Contains(cfg, "33.5") || strings.Contains(cfg, "cp.example") {
				t.Error("негодное значение ушло в конфиг")
			}
			// Интервал из Settings — у Направления с правкой и у его автогруппы.
			edited := []string{"proxy-out", "proxy-out-auto"}
			if c.noDirections {
				edited = edited[1:]
			}
			for _, tag := range edited {
				if got := urltestInterval(t, live, tag); got != "7m" {
					t.Errorf("%s: interval %q, в Settings 7m", tag, got)
				}
			}
			for _, gone := range []string{"sub.example", "gone.example", "off.example", "uncached", "vpn-off"} {
				if strings.Contains(cfg, gone) {
					t.Errorf("в конфиге осталось %s", gone)
				}
			}
			if !strings.Contains(report, "detour_unavailable") {
				t.Errorf("в отчёте нет записи о снятом detour:\n%s", report)
			}
			if len(c.sources[0].Nodes) == 0 {
				if !strings.Contains(report, "never been updated") {
					t.Errorf("в отчёте нет записи о пустой подписке:\n%s", report)
				}
			} else if !strings.Contains(report, "rule_target_not_root") {
				t.Errorf("в отчёте нет записи о правиле на узел подписки:\n%s", report)
			}

			// Окно цель правила не меняет, и Save пишет её как была. Пометка
			// цели — ровно у снятых правил, и они же доходят до записи машины
			// вместе с sha её конфига.
			saved := map[string]string{}
			for _, r := range p.CreateStateFromModel("", "").CustomRules {
				saved[r.Label] = r.SelectedOutbound
			}
			want := []services.LeftOutRule{{Code: "rule_target_missing", Rule: "To nowhere", Target: "GONE-TARGET"},
				{Code: "rule_target_missing", Rule: "To switched off", Target: "OFF"}}
			subCode := "rule_target_missing" // подписка пуста — узла нет вовсе
			if len(c.sources[0].Nodes) > 0 {
				subCode = "rule_target_not_root"
			}
			want = append(want, services.LeftOutRule{Code: subCode, Rule: "To subscription node", Target: "SUB-NODE"})
			dropped := map[string]bool{}
			for _, r := range want {
				dropped[r.Target] = true
				if saved[r.Rule] != r.Target {
					t.Errorf("Save записал правилу %q цель %q", r.Rule, saved[r.Rule])
				}
			}
			options := wizardbusiness.GetRuleTargetOptions(model)
			dropped["vpn-off"] = true
			// Второй заход — разбор устарел: ответ тот же, по модели.
			for _, stale := range []bool{false, true} {
				model.PreviewNeedsParse = stale
				for _, target := range []string{"SUB-NODE", "GONE-TARGET", "OFF", "vpn-off", "OWN", "direct-out", "block-out", "reject", "proxy-out", "proxy-out-auto"} {
					if got := wizardbusiness.MarkLostRuleTarget(model, options, target, false, nil)[target].Missing; got != dropped[target] {
						t.Errorf("разбор устарел: %v, пометка у цели %s: %v, сборка снимает: %v", stale, target, got, dropped[target])
					}
				}
			}
			model.PreviewNeedsParse = false
			if err := os.WriteFile(filepath.Join(layout.Data.Bin(), "remote-daemons.json"), []byte(`[{"id":"m1","name":"M","addr":"127.0.0.1:1"}]`), 0o600); err != nil {
				t.Fatal(err)
			}
			registry := services.NewRemoteRegistry(layout.Data)
			p.recordMachineBuild(registry, "m1", ac.FileService.ConfigPath, wizardbusiness.LeftOutRules(config.BuildReportOf(model.BuildReportGen)), nil)
			d, _, err := registry.Get("m1")
			if err != nil {
				t.Fatal(err)
			}
			if d.LeftOut == nil || len(d.LeftOut.ConfigSHA) != 64 {
				t.Fatalf("запись машины: %+v", d.LeftOut)
			}
			sort.Slice(d.LeftOut.Rules, func(i, j int) bool { return d.LeftOut.Rules[i].Rule < d.LeftOut.Rules[j].Rule })
			sort.Slice(want, func(i, j int) bool { return want[i].Rule < want[j].Rule })
			if !reflect.DeepEqual(d.LeftOut.Rules, want) {
				t.Errorf("снятые правила машины:\n%+v\nнужно:\n%+v", d.LeftOut.Rules, want)
			}

			// Цель выбрали заново — правило в конфиге, в отчёте его нет.
			for i, want := range []bool{true, false} {
				if i == 0 {
					if err := p.LoadState(loaded); err != nil {
						t.Fatal(err)
					}
				} else {
					for _, rs := range model.CustomRules {
						if rs.SelectedOutbound == "SUB-NODE" {
							rs.SelectedOutbound = "OWN"
						}
					}
				}
				if err := wizardbusiness.ParseAndPreview(p, &wizardbusiness.ConfigServiceAdapter{CoreConfigService: ac.ConfigService}); err != nil {
					t.Fatal(err)
				}
				text, _, err := wizardbusiness.BuildFinalReportConfig(model)
				if err != nil {
					t.Fatal(err)
				}
				if got := strings.Contains(text, "sub.example"); got == want {
					t.Errorf("шаг %d: правило в конфиге: %v", i, got)
				}
				if got := strings.Contains(strings.Join(buildReportLines(t), "\n"), "SUB-NODE"); got != want {
					t.Errorf("шаг %d: цель в отчёте: %v, нужно %v", i, got, want)
				}
			}
		})
	}
}
