//go:build cgo

package tabs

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
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/services"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// routeRulesByMeaning — правила маршрута собранного конфига, где набор и его
// содержимое — одно: у пресета адреса лежат во встроенном наборе, у своего
// правила — в самом правиле или его наборе, а теги наборов разные.
func routeRulesByMeaning(t *testing.T, cfg string, address map[string]bool) []string {
	t.Helper()
	var c struct {
		Route struct {
			Rules   []map[string]interface{} `json:"rules"`
			RuleSet []map[string]interface{} `json:"rule_set"`
		} `json:"route"`
	}
	if err := json.Unmarshal(jsonc.ToJSON([]byte(cfg)), &c); err != nil {
		t.Fatal(err)
	}
	sets := map[string]map[string]interface{}{}
	for _, rs := range c.Route.RuleSet {
		sets[rs["tag"].(string)] = rs
	}
	var out []string
	for _, r := range c.Route.Rules {
		var where []string
		// Условия, связанные «или»: один ключ — по значению, несколько — вместе.
		add := func(m map[string]interface{}) {
			if len(m) > 1 {
				raw, _ := json.Marshal(m)
				where = append(where, string(raw))
				return
			}
			for k, v := range m {
				for _, x := range anyList(v) {
					where = append(where, fmt.Sprintf("%s=%v", k, x))
				}
			}
		}
		// Дерево «прочие условия и (любой из наборов)» — то же простое правило.
		if subs := anyList(r["rules"]); r["mode"] == "and" && len(subs) == 2 {
			either := subs[1].(map[string]interface{})
			for k, v := range subs[0].(map[string]interface{}) {
				r[k] = v
			}
			for _, sub := range anyList(either["rules"]) {
				add(sub.(map[string]interface{}))
			}
			for _, k := range []string{"type", "mode", "rules"} {
				delete(r, k)
			}
		}
		for _, tag := range anyList(r["rule_set"]) {
			set := sets[tag.(string)]
			if set == nil {
				t.Fatalf("набора %v нет в конфиге", tag)
			}
			if set["type"] != "inline" {
				add(map[string]interface{}{"path": set["path"]})
			}
			for _, rule := range anyList(set["rules"]) {
				add(rule.(map[string]interface{}))
			}
		}
		rest := map[string]interface{}{}
		for k, v := range r {
			switch {
			case k == "rule_set":
			case address[k]:
				add(map[string]interface{}{k: v})
			default:
				rest[k] = v
			}
		}
		sort.Strings(where)
		raw, _ := json.Marshal(rest)
		out = append(out, string(raw)+" "+strings.Join(where, ","))
	}
	return out
}

// TestConvertPresetKeepsRoute — превращение пресета в свои правила не меняет
// маршрут: каждый пресет шаблона, у которого выбирают цель, с умолчанием, с
// Направлением, группой и отказом, собран до и после, сразу и после
// сохранения с загрузкой.
func TestConvertPresetKeepsRoute(t *testing.T) {
	t.Cleanup(config.ResetBuildReport)
	tplRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	layout := paths.Layout{App: paths.AppDir(root), Data: paths.DataDir(root)}
	if err := os.MkdirAll(filepath.Dir(platform.GetWizardStatePath(layout.Data)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layout.Data.Bin(), "wizard_template.json"), tplRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	td, err := wizardtemplate.LoadTemplateData(layout)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range td.Presets {
		for _, rs := range p.RuleSet {
			if rs.URL == "" {
				continue
			}
			file := platform.GetRuleSetPath(layout.Data, srstag.TagFromURL(rs.URL))
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("srs"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	ac := &core.AppController{
		FileService:  &services.FileService{Layout: layout, ConfigPath: filepath.Join(layout.Data.Bin(), "config.json")},
		StateService: services.NewStateService(),
	}
	ac.ConfigService = core.NewConfigService(ac)
	reg, err := registry.Get()
	if err != nil {
		t.Fatal(err)
	}
	address := reg.RuleSetKeys()

	server := corestate.NewServerSource("OWN", json.RawMessage(`{"type":"vless","server":"a.example.com","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`))
	server.ID = "own"
	tunnel := corestate.NewServerSource("TUN", json.RawMessage(`{"type":"wireguard","address":["10.0.0.2/32"],"private_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","peers":[{"address":"b.example.com","port":51820,"public_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","allowed_ips":["0.0.0.0/0"]}]}`))
	tunnel.ID = "tun"
	tunnel.AllowLocal, tunnel.AllowLan, tunnel.AllowGateway = true, true, true
	build := func(p *wizardpresentation.WizardPresenter) []string {
		t.Helper()
		if err := wizardbusiness.ParseAndPreview(p, &wizardbusiness.ConfigServiceAdapter{CoreConfigService: ac.ConfigService}); err != nil {
			t.Fatal(err)
		}
		cfg, err := wizardbusiness.BuildRemoteConfig(p.Model())
		if err != nil {
			t.Fatal(err)
		}
		return routeRulesByMeaning(t, cfg, address)
	}
	open := func(s *corestate.State) *wizardpresentation.WizardPresenter {
		t.Helper()
		m := wizardmodels.NewWizardModel()
		m.TemplateData, m.DataDir, m.Target = td, layout.Data, wizardtemplate.LocalTarget()
		p := wizardpresentation.NewWizardPresenter(m, &wizardpresentation.GUIState{}, nil)
		file := platform.GetWizardStatePath(layout.Data)
		if err := s.Save(file); err != nil {
			t.Fatal(err)
		}
		loaded, err := corestate.Load(file)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.LoadStateForBuild(loaded); err != nil {
			t.Fatal(err)
		}
		p.InitializeTemplateState()
		wizardbusiness.ApplyDNSVarsFromSettingsToModel(m)
		return p
	}

	checked := 0
	for i := range td.Presets {
		tpl := &td.Presets[i]
		var outVars []string
		for _, v := range tpl.Vars {
			if v.Type == "outbound" {
				outVars = append(outVars, v.Name)
			}
		}
		if len(outVars) == 0 {
			continue
		}
		checked++
		targets := []string{"", "proxy-out", "OWN", "reject", "drop"}
		for _, ob := range tpl.Outbounds {
			if ob.Mode != "update" {
				targets = append(targets, ob.Tag)
			}
		}
		for _, target := range targets {
			t.Run(tpl.ID+"/"+target, func(t *testing.T) {
				picked := map[string]string{}
				for _, name := range outVars {
					if target != "" {
						picked[name] = target
					}
				}
				s := corestate.New()
				s.Sources = []corestate.Source{server, tunnel}
				s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
				rule := corestate.NewPresetRule(tpl.ID, picked)
				rule.Enabled = true
				num := 1500 // пресет перетащили: правила встают на его место
				rule.Num = &num
				before, after := corestate.NewInlineRule("Before", map[string]interface{}{"port": []interface{}{1.0}}, "OWN"), corestate.NewInlineRule("After", map[string]interface{}{"port": []interface{}{2.0}}, "OWN")
				first, last := 1400, 1600
				before.Enabled, before.Num, after.Enabled, after.Num = true, &first, true, &last
				s.Rules = append(corestate.SeedRequiredRules(nil, wizardtemplate.RuleOrderSpecs(td.Presets)), before, rule, after)
				p := open(s)
				p.RefreshAfterPresetToggle()
				m := p.Model()
				want := build(p)

				at := -1
				for i, pr := range m.PresetRefs {
					if pr.Ref == tpl.ID {
						at = i
					}
				}
				custom := len(m.CustomRules)
				n := convertPresetRefToUserRules(m, tpl, m.PresetRefs[at], m.PresetRefs[at].Vars)
				if n == 0 || len(m.CustomRules) != custom+n {
					t.Fatalf("правил создано %d", n)
				}
				from, to := 0, 0
				for i, r := range want {
					if strings.Contains(r, `"port":[1]`) {
						from = i
					} else if strings.Contains(r, `"port":[2]`) {
						to = i
					}
				}
				if to-from-1 != n {
					t.Fatalf("в маршруте до превращения не все правила пресета (%d):\n%s", n, strings.Join(want, "\n"))
				}
				m.PresetRefs = append(m.PresetRefs[:at], m.PresetRefs[at+1:]...)
				wizardmodels.CompactRuleOrderIndices(m, wizardmodels.SlotKindPresetRef, at)
				p.RefreshAfterPresetToggle()
				if got := build(p); !reflect.DeepEqual(got, want) {
					t.Errorf("маршрут изменился\nбыло:\n%s\nстало:\n%s", strings.Join(want, "\n"), strings.Join(got, "\n"))
				}
				saved := p.CreateStateFromModel("", "")
				if got := build(open(saved)); !reflect.DeepEqual(got, want) {
					t.Errorf("маршрут изменился после сохранения\nбыло:\n%s\nстало:\n%s", strings.Join(want, "\n"), strings.Join(got, "\n"))
				}
			})
		}
	}
	if checked < 10 {
		t.Fatalf("пресетов с выбором цели: %d", checked)
	}
}

// TestPresetRuleBodyMixedSets — встроенный набор из нескольких условий в одно
// простое правило не складывается: тело становится деревом, цель — на корне.
func TestPresetRuleBodyMixedSets(t *testing.T) {
	obj := func(s string) map[string]interface{} {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	c := presetRuleConverter{
		sets: map[string]map[string]interface{}{
			"p:srs": obj(`{"type":"remote","url":"https://example.com/a.srs"}`),
			"p:mix": obj(`{"type":"inline","rules":[{"domain":["a"],"port":[443]}]}`),
		},
		setKeys:  map[string]bool{"domain": true},
		condKeys: map[string]bool{"domain": true, "port": true, "network": true},
	}
	got := c.body(obj(`{"rule_set":["p:srs","p:mix"],"network":["tcp"],"action":"resolve","strategy":"ipv4_only"}`))
	raw, _ := json.Marshal(got)
	want := obj(`{"type":"logical","mode":"and","action":"resolve","strategy":"ipv4_only","rules":[
		{"network":["tcp"]},
		{"type":"logical","mode":"or","rules":[{"refs":["https://example.com/a.srs"]},{"domain":["a"],"port":[443]}]}]}`)
	if !reflect.DeepEqual(obj(string(raw)), want) {
		t.Errorf("тело: %s", raw)
	}
}
