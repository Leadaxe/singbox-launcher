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
	"singbox-launcher/core/backup"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/services"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// presetBench — шаблон из репозитория, скачанные наборы его пресетов и сервисы
// сборки: превращение проверяется на конфиге, который собирает программа.
type presetBench struct {
	t       *testing.T
	td      *wizardtemplate.TemplateData
	layout  paths.Layout
	ac      *core.AppController
	address map[string]bool
}

func newPresetBench(t *testing.T) *presetBench {
	t.Helper()
	t.Cleanup(config.ResetBuildReport)
	tplRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	b := &presetBench{t: t, layout: paths.Layout{App: paths.AppDir(root), Data: paths.DataDir(root)}}
	write := func(file string, raw []byte) {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(b.layout.Data.Bin(), "wizard_template.json"), tplRaw)
	if b.td, err = wizardtemplate.LoadTemplateData(b.layout); err != nil {
		t.Fatal(err)
	}
	for _, p := range b.td.Presets {
		for _, rs := range p.RuleSet {
			if rs.URL != "" {
				write(platform.GetRuleSetPath(b.layout.Data, srstag.TagFromURL(rs.URL)), []byte("srs"))
			}
		}
	}
	b.ac = &core.AppController{
		FileService:  &services.FileService{Layout: b.layout, ConfigPath: filepath.Join(b.layout.Data.Bin(), "config.json")},
		StateService: services.NewStateService(),
	}
	b.ac.ConfigService = core.NewConfigService(b.ac)
	reg, err := registry.Get()
	if err != nil {
		t.Fatal(err)
	}
	b.address = reg.RuleSetKeys()
	return b
}

// open — Конфигуратор с состоянием s, прошедшим через файл.
func (b *presetBench) open(s *corestate.State) *wizardpresentation.WizardPresenter {
	b.t.Helper()
	file := platform.GetWizardStatePath(b.layout.Data)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		b.t.Fatal(err)
	}
	if err := s.Save(file); err != nil {
		b.t.Fatal(err)
	}
	loaded, err := corestate.Load(file)
	if err != nil {
		b.t.Fatal(err)
	}
	m := wizardmodels.NewWizardModel()
	m.TemplateData, m.DataDir, m.Target = b.td, b.layout.Data, wizardtemplate.LocalTarget()
	p := wizardpresentation.NewWizardPresenter(m, &wizardpresentation.GUIState{}, nil)
	if err := p.LoadState(loaded); err != nil {
		b.t.Fatal(err)
	}
	p.InitializeTemplateState()
	wizardbusiness.ApplyDNSVarsFromSettingsToModel(m)
	return p
}

// start — свой сервер и туннель, одни правила с портами 1 и 2 вокруг presets.
func (b *presetBench) start(presets ...corestate.Rule) *wizardpresentation.WizardPresenter {
	b.t.Helper()
	server := corestate.NewServerSource("OWN", json.RawMessage(`{"type":"vless","server":"a.example.com","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`))
	server.ID = "own"
	tunnel := corestate.NewServerSource("TUN", json.RawMessage(`{"type":"wireguard","address":["10.0.0.2/32"],"private_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","peers":[{"address":"b.example.com","port":51820,"public_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","allowed_ips":["0.0.0.0/0"]}]}`))
	tunnel.ID = "tun"
	port := func(n float64, num int) corestate.Rule {
		r := corestate.NewInlineRule(fmt.Sprintf("Port %v", n), map[string]interface{}{"port": []interface{}{n}}, "OWN")
		r.Enabled, r.Num = true, &num
		return r
	}
	s := corestate.New()
	s.Sources = []corestate.Source{server, tunnel}
	s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
	s.Rules = append(corestate.SeedRequiredRules(nil, wizardtemplate.RuleOrderSpecs(b.td.Presets)), port(1, 1400))
	for i := range presets {
		num := 1500 + i // пресет перетащили: правила встают на его место
		presets[i].Num = &num
		s.Rules = append(s.Rules, presets[i])
	}
	s.Rules = append(s.Rules, port(2, 1600))
	p := b.open(s)
	p.RefreshAfterPresetToggle()
	return p
}

// outbound — группа tag в конфиге, который собирает программа; nil — её нет.
func (b *presetBench) outbound(p *wizardpresentation.WizardPresenter, tag string) map[string]interface{} {
	b.t.Helper()
	cfg, err := wizardbusiness.BuildRemoteConfig(p.Model())
	if err != nil {
		b.t.Fatal(err)
	}
	var c struct {
		Outbounds []map[string]interface{} `json:"outbounds"`
	}
	if err := json.Unmarshal(jsonc.ToJSON([]byte(cfg)), &c); err != nil {
		b.t.Fatal(err)
	}
	for _, ob := range c.Outbounds {
		if ob["tag"] == tag {
			return ob
		}
	}
	return nil
}

func presetRule(id string, enabled bool, vars map[string]string) corestate.Rule {
	r := corestate.NewPresetRule(id, vars)
	r.Enabled = enabled
	return r
}

func presetRefAt(m *wizardmodels.WizardModel, id string) int {
	for i, pr := range m.PresetRefs {
		if pr.Ref == id {
			return i
		}
	}
	return -1
}

// convert и remove — то, что делают кнопка превращения и корзина.
func (b *presetBench) convert(p *wizardpresentation.WizardPresenter, id string) int {
	b.t.Helper()
	m := p.Model()
	pr := m.PresetRefs[presetRefAt(m, id)]
	for i := range b.td.Presets {
		if b.td.Presets[i].ID == id {
			if n := convertPresetRefToUserRules(m, &b.td.Presets[i], pr, pr.Vars); n > 0 {
				b.remove(p, id)
				return n
			}
		}
	}
	return 0
}

func (b *presetBench) remove(p *wizardpresentation.WizardPresenter, id string) {
	m := p.Model()
	at := presetRefAt(m, id)
	m.PresetRefs = append(m.PresetRefs[:at], m.PresetRefs[at+1:]...)
	wizardmodels.CompactRuleOrderIndices(m, wizardmodels.SlotKindPresetRef, at)
	p.RefreshAfterPresetToggle()
}

func (b *presetBench) same(what string, want, got []string) {
	b.t.Helper()
	if !reflect.DeepEqual(got, want) {
		b.t.Errorf("%s: маршрут изменился\nбыло:\n%s\nстало:\n%s", what, strings.Join(want, "\n"), strings.Join(got, "\n"))
	}
}

// route — правила маршрута собранного конфига, где набор и его
// содержимое — одно: у пресета адреса лежат во встроенном наборе, у своего
// правила — в самом правиле или его наборе, а теги наборов разные.
func (b *presetBench) route(p *wizardpresentation.WizardPresenter) []string {
	t := b.t
	t.Helper()
	if err := wizardbusiness.ParseAndPreview(p, &wizardbusiness.ConfigServiceAdapter{CoreConfigService: b.ac.ConfigService}); err != nil {
		t.Fatal(err)
	}
	cfg, err := wizardbusiness.BuildRemoteConfig(p.Model())
	if err != nil {
		t.Fatal(err)
	}
	type list = []map[string]interface{}
	var c struct {
		Outbounds list `json:"outbounds"`
		Endpoints list `json:"endpoints"`
		DNS       struct {
			Servers list `json:"servers"`
		} `json:"dns"`
		Route struct {
			Rules   list `json:"rules"`
			RuleSet list `json:"rule_set"`
		} `json:"route"`
	}
	if err := json.Unmarshal(jsonc.ToJSON([]byte(cfg)), &c); err != nil {
		t.Fatal(err)
	}
	sets := map[string]map[string]interface{}{}
	for _, rs := range c.Route.RuleSet {
		sets[rs["tag"].(string)] = rs
	}
	tags := func(lists ...list) map[string]bool {
		out := map[string]bool{}
		for _, l := range lists {
			for _, m := range l {
				out[fmt.Sprint(m["tag"])] = true
			}
		}
		return out
	}
	outbounds, servers := tags(c.Outbounds, c.Endpoints), tags(c.DNS.Servers)
	var out []string
	for _, r := range c.Route.Rules {
		// Висячая ссылка — отказ ядра на старте.
		if x, ok := r["outbound"]; ok && !outbounds[fmt.Sprint(x)] {
			t.Errorf("выхода %v нет в конфиге: %v", x, r)
		}
		if x, ok := r["server"]; ok && !servers[fmt.Sprint(x)] {
			t.Errorf("DNS-сервера %v нет в конфиге: %v", x, r)
		}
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
			case b.address[k]:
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

// TestConvertPresetKeepsRoute — каждый пресет шаблона либо не превращается, либо
// его превращение не меняет маршрут и не оставляет ссылок в никуда: с каждым
// видом цели, со снятыми переключателями и выключенный.
func TestConvertPresetKeepsRoute(t *testing.T) {
	bench := newPresetBench(t)
	// Без правил маршрута, обязательный, по узлам.
	unavailable := map[string]bool{"block-https": true, "fakeip": true, "traffic-processing": true,
		"tailscale": true, "tunnel-routes": true, "tunnel-ingress": true}
	for i := range bench.td.Presets {
		tpl := &bench.td.Presets[i]
		if presetConvertible(tpl) == unavailable[tpl.ID] {
			t.Errorf("%s: превращение доступно — %v", tpl.ID, presetConvertible(tpl))
		}
		if !presetConvertible(tpl) {
			m := bench.start(presetRule(tpl.ID, true, nil)).Model()
			before := len(m.CustomRules)
			if n := convertPresetRefToUserRules(m, tpl, m.PresetRefs[presetRefAt(m, tpl.ID)], nil); n != 0 || len(m.CustomRules) != before {
				t.Errorf("%s: создано правил %d", tpl.ID, n)
			}
			continue
		}
		cases := []map[string]string{{}}
		for _, v := range tpl.Vars {
			switch v.Type {
			case "outbound":
				targets := []string{"proxy-out", "OWN", "reject", "drop"}
				for _, ob := range tpl.Outbounds {
					if ob.Mode != "update" {
						targets = append(targets, ob.Tag)
					}
				}
				for _, target := range targets {
					cases = append(cases, map[string]string{v.Name: target})
				}
			case "bool":
				cases = append(cases, map[string]string{v.Name: "false", "outbound": "OWN"})
			}
		}
		for _, vars := range cases {
			for _, enabled := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%v/%v", tpl.ID, vars, enabled), func(t *testing.T) {
					b := *bench
					b.t = t
					want := b.route(b.start(presetRule(tpl.ID, true, vars)))
					from, to := 0, 0
					for i, r := range want {
						if strings.Contains(r, `"port":[1]`) {
							from = i
						} else if strings.Contains(r, `"port":[2]`) {
							to = i
						}
					}
					p := b.start(presetRule(tpl.ID, enabled, vars))
					custom := len(p.Model().CustomRules)
					if n := b.convert(p, tpl.ID); n == 0 || n != to-from-1 {
						t.Fatalf("правил создано %d, в маршруте их %d", n, to-from-1)
					}
					// Правила выключенного пресета выключены; включённые, они
					// ведут туда же.
					for _, cr := range p.Model().CustomRules[custom:] {
						if cr.Enabled != enabled {
							t.Errorf("правило %q включено — %v", cr.Rule.Label, cr.Enabled)
						}
						cr.Enabled = true
					}
					b.same("превращение", want, b.route(p))
					b.same("сохранение", want, b.route(b.open(p.CreateStateFromModel("", ""))))
				})
			}
		}
	}
}

// TestPresetGroupOutlivesPreset — группа «ru VPN 🇷🇺» одна на два пресета: пока
// она нужна правилу, она есть, кто бы из пресетов ни ушёл и ни вернулся.
func TestPresetGroupOutlivesPreset(t *testing.T) {
	const group = "ru VPN 🇷🇺"
	bench := newPresetBench(t)
	check := func(t *testing.T, p *wizardpresentation.WizardPresenter, step string, present bool) {
		t.Helper()
		b := *bench
		b.t = t
		held := false
		for _, r := range b.route(p) {
			held = held || strings.Contains(r, `"outbound":"`+group+`"`)
		}
		body := wizardbusiness.ResolveMergedOutbound(p.Model(), group)
		if (body != nil) != present || held != present {
			t.Fatalf("%s: группа есть — %v, правило на неё — %v", step, body != nil, held)
		}
		if present && (body.Type != "selector" || len(body.Filters) == 0 || len(body.AddOutbounds) == 0) {
			t.Errorf("%s: тело группы потеряно: %+v", step, *body)
		}
	}
	add := func(p *wizardpresentation.WizardPresenter, id string) {
		wizardpresentation.PresetRefForUI{Ref: id, Enabled: true, Vars: map[string]string{}}.AppendTo(p.Model())
	}
	t.Run("two presets", func(t *testing.T) {
		p := bench.start(presetRule("ru-inside", true, nil), presetRule("russian", true, nil))
		bench.convert(p, "ru-inside")
		check(t, p, "превращён первый", true)
		bench.remove(p, "russian")
		check(t, p, "удалён второй", true)
	})
	t.Run("switched off", func(t *testing.T) {
		p := bench.start(presetRule("ru-inside", true, nil), presetRule("russian", true, nil))
		bench.convert(p, "ru-inside")
		m := p.Model()
		m.PresetRefs[presetRefAt(m, "russian")].Enabled = false
		p.RefreshAfterPresetToggle()
		check(t, p, "снята галка второго", true)
	})
	t.Run("added again", func(t *testing.T) {
		p := bench.start(presetRule("ru-inside", true, nil))
		bench.convert(p, "ru-inside")
		add(p, "ru-inside")
		p.RefreshAfterPresetToggle()
		check(t, p, "пресет вернули", true)
		bench.remove(p, "ru-inside")
		check(t, p, "и удалили", true)
	})
	t.Run("rule made by hand", func(t *testing.T) {
		p := bench.start(presetRule("russian", true, nil))
		p.Model().CustomRules[0].SelectedOutbound = group
		bench.remove(p, "russian")
		check(t, p, "удалён пресет", true)
	})
	// Ссылается не правило, а другое Направление или выключенный пресет.
	switchOff := func(change func(m *wizardmodels.WizardModel), presets ...corestate.Rule) *config.Direction {
		p := bench.start(presets...)
		m := p.Model()
		change(m)
		m.PresetRefs[presetRefAt(m, "russian")].Enabled = false
		p.RefreshAfterPresetToggle()
		for i := range m.GlobalOutbounds {
			if m.GlobalOutbounds[i].Tag == group {
				return &m.GlobalOutbounds[i]
			}
		}
		return nil
	}
	t.Run("member of a direction", func(t *testing.T) {
		own := switchOff(func(m *wizardmodels.WizardModel) {
			m.GlobalOutbounds = append(m.GlobalOutbounds, config.Direction{Tag: "mine", Type: "selector", AddOutbounds: []string{group}})
		}, presetRule("russian", true, nil))
		if own == nil || own.Ref != "" || own.Type != "selector" || own.Comment != "" {
			t.Errorf("член своего Направления: %+v", own)
		}
	})
	t.Run("target of another preset that is off", func(t *testing.T) {
		if switchOff(func(*wizardmodels.WizardModel) {}, presetRule("russian", true, nil), presetRule("games", false, map[string]string{"outbound": group})) == nil {
			t.Error("цель выключенного пресета пропала")
		}
	})
	t.Run("only its own preset points to it", func(t *testing.T) {
		if own := switchOff(func(*wizardmodels.WizardModel) {}, presetRule("russian", true, map[string]string{"outbound": group})); own != nil {
			t.Errorf("группа никому не нужна, но осталась: %+v", own)
		}
	})
	t.Run("nobody needs it", func(t *testing.T) {
		p := bench.start(presetRule("ru-inside", true, nil))
		check(t, p, "пресет включён", true)
		bench.remove(p, "ru-inside")
		check(t, p, "пресет удалён", false)
	})
}

// TestPresetGroupKeepsEdits — группа пережила пресет, человек её изменил и снова
// включил пресет: группа привязана к пресету, правки действуют поверх и
// переживают файл; нетронутая группа привязана без правок. Правка на вкладке
// JSON — такая же: удалённый ключ options и сменённый type не возвращаются.
func TestPresetGroupKeepsEdits(t *testing.T) {
	const group = "ru VPN 🇷🇺"
	bench := newPresetBench(t)
	// editJSON — Save с вкладки JSON после правки текста.
	editJSON := func(d *config.Direction, change func(text map[string]interface{})) {
		t.Helper()
		raw, _ := json.Marshal(d)
		var text map[string]interface{}
		if err := json.Unmarshal(raw, &text); err != nil {
			t.Fatal(err)
		}
		change(text)
		raw, _ = json.Marshal(text)
		cfg, err := build.DirectionFromJSON(raw, d, bench.td, wizardtemplate.LocalTarget())
		if err != nil {
			t.Fatal(err)
		}
		build.EditDirection(&cfg, *d, bench.td, wizardtemplate.LocalTarget())
		*d = cfg
	}
	onJSON := func(change func(text map[string]interface{})) func(d *config.Direction) {
		return func(d *config.Direction) { editJSON(d, change) }
	}
	cases := map[string]struct {
		edit   func(d *config.Direction)
		edited bool
	}{
		"untouched": {func(*config.Direction) {}, false},
		"changed": {func(d *config.Direction) {
			d.Filters = map[string]interface{}{"tag": "/(OWN)/i"}
			d.AddOutbounds = []string{"direct-out", "proxy-out"}
		}, true},
		"option": {func(d *config.Direction) {
			d.Options = map[string]interface{}{"default": "proxy-out", "interrupt_exist_connections": true}
		}, true},
		"cleared":       {func(d *config.Direction) { d.Filters, d.AddOutbounds = nil, nil }, true},
		"JSON, no edit": {onJSON(func(map[string]interface{}) {}), false},
		"JSON, no options": {onJSON(func(text map[string]interface{}) {
			delete(text, "options")
		}), true},
		"JSON, one option less, another type": {onJSON(func(text map[string]interface{}) {
			delete(text["options"].(map[string]interface{}), "default")
			text["type"] = "urltest"
		}), true},
		"JSON, another type only": {onJSON(func(text map[string]interface{}) { text["type"] = "urltest" }), true},
		// Ключа нет, но человек его не удалял: так группу приносит бэкап.
		"imported": {func(d *config.Direction) { d.Options = nil }, false},
		// Выключение живёт в записи, а не в правках: переключатель в списке
		// должен включить группу обратно.
		"disabled": {func(d *config.Direction) { d.Disabled = true }, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			b := *bench
			b.t = t
			p := b.start(presetRule("russian", true, map[string]string{"outbound": group}))
			m := p.Model()
			m.CustomRules[0].SelectedOutbound = group
			toggle := func(on bool) {
				m.PresetRefs[presetRefAt(m, "russian")].Enabled = on
				p.RefreshAfterPresetToggle()
			}
			record := func(m *wizardmodels.WizardModel) *config.Direction {
				for i := range m.GlobalOutbounds {
					if m.GlobalOutbounds[i].Tag == group {
						return &m.GlobalOutbounds[i]
					}
				}
				t.Fatal("группы нет")
				return nil
			}
			if _, err := wizardbusiness.RebuildNodePool(m); err != nil || m.NodePool == nil {
				t.Fatalf("пул узлов: %v", err)
			}
			toggle(false)
			if m.NodePool != nil {
				t.Error("пул узлов пережил переключение пресета: имена в нём прежние")
			}
			if own := record(m); own.Ref != "" {
				t.Fatalf("группа не стала собственной: %+v", own)
			}
			source := *wizardbusiness.ResolveMergedOutbound(m, group)
			c.edit(record(m))
			want := *record(m)
			// Save с Settings без правок: форма не сбрасывает того, чего не
			// показывает.
			form := build.DirectionFormBase(wizardbusiness.ResolveMergedOutbound(m, group))
			if form.Type != want.Type || (name != "imported" && fmt.Sprint(form.Options) != fmt.Sprint(want.Options)) {
				t.Errorf("форма: %+v, в записи %+v", form, want)
			}
			if name == "imported" {
				want.Options = source.Options
			}
			// Между выключением и включением состояние прошло через файл.
			p = b.open(p.CreateStateFromModel("", ""))
			m = p.Model()
			toggle(true)
			check := func(step string, m *wizardmodels.WizardModel) {
				t.Helper()
				d := record(m)
				if d.Ref != "russian" || (len(d.Updates) > 0) != c.edited {
					t.Errorf("%s: привязка %q, правки %+v", step, d.Ref, d.Updates)
				}
				got := wizardbusiness.ResolveMergedOutbound(m, group)
				if got.Type != want.Type || fmt.Sprint(got.Filters) != fmt.Sprint(want.Filters) || fmt.Sprint(got.AddOutbounds) != fmt.Sprint(want.AddOutbounds) ||
					fmt.Sprint(got.Options) != fmt.Sprint(want.Options) || got.Disabled != want.Disabled {
					t.Errorf("%s: тело\nбыло:  %+v\nстало: %+v", step, want, *got)
				}
			}
			check("включение", m)
			if !want.Disabled {
				held := 0
				for _, r := range b.route(p) {
					if strings.Contains(r, `"outbound":"`+group+`"`) {
						held++
					}
				}
				if held < 2 {
					t.Errorf("на группу ведут правил: %d, нужны своё и пресета", held)
				}
				// Умолчание есть только у selector: с ним urltest ядро не примет.
				_, hasDefault := b.outbound(p, group)["default"]
				member := false
				for _, tag := range want.AddOutbounds {
					member = member || tag == want.Options["default"]
				}
				if hasDefault != (member && want.Type == "selector") {
					t.Errorf("default в конфиге — %v, тип %s, options %v", hasDefault, want.Type, want.Options)
				}
			}
			reopened := b.open(p.CreateStateFromModel("", "")).Model()
			check("сохранение", reopened)
			// Вкладка JSON привязанной группы показывает ссылку и правки, а не
			// тело: Save с неё без изменений ничего не теряет.
			editJSON(record(reopened), func(map[string]interface{}) {})
			check("JSON привязанной группы", reopened)
			// Preview показывает набранное, а не сохранённую правку.
			typed := *wizardbusiness.ResolveMergedOutbound(reopened, group)
			typed.Filters = map[string]interface{}{"tag": "/typed/i"}
			if got := build.EditedDirection(typed, record(reopened), b.td, wizardtemplate.LocalTarget()); fmt.Sprint(got.Filters) != fmt.Sprint(typed.Filters) || got.Type != want.Type {
				t.Errorf("Preview: %+v, набрано %+v", got, typed)
			}
			// Умолчание в Preview — только там, где его выпустит сборка.
			typed.Filters, typed.PreferredDefault = nil, map[string]interface{}{"tag": "/OWN/"}
			if _, def := config.PreviewSelectorNodes([]*config.ParsedNode{{Tag: "OWN"}}, typed); (def == "OWN") != (want.Type == "selector") {
				t.Errorf("Preview: умолчание %q у типа %s", def, want.Type)
			}
			// Debug API выключает и включает пресет — то же самое.
			st := p.CreateStateFromModel("", "")
			for _, on := range []bool{false, true} {
				rules := append([]corestate.Rule(nil), st.Rules...)
				for i := range rules {
					if rules[i].Ref == "russian" {
						rules[i].Enabled = on
					}
				}
				stateedit.SetRules(st, b.td, rules)
			}
			check("Debug API", b.open(st).Model())
			// Reset в списке Направлений: правок нет, тело — пресета.
			back := record(reopened)
			back.Updates = build.UpsertUserPatch(back.Updates, nil, false)
			if got := wizardbusiness.ResolveMergedOutbound(reopened, group); fmt.Sprint(got.Type, got.Filters, got.AddOutbounds, got.Options) != fmt.Sprint(source.Type, source.Filters, source.AddOutbounds, source.Options) {
				t.Errorf("Reset: %+v, у пресета %+v", *got, source)
			}
			if want.Disabled {
				record(reopened).Disabled = false
				if wizardbusiness.ResolveMergedOutbound(reopened, group).Disabled {
					t.Error("переключатель не включает группу обратно")
				}
			}
		})
	}
}

// TestPresetGroupOwnRecordOnLoad — в файле пресет включён, а его группа записана
// собственной: очищенные отбор и состав остаются очищенными. Оболочка из старого
// бэкапа (до v1.6.0 ссылочное Направление писалось одним тегом) — не очистка: всё
// берётся из пресета, включён он при импорте или позже.
func TestPresetGroupOwnRecordOnLoad(t *testing.T) {
	const group = "ru VPN 🇷🇺"
	b := newPresetBench(t)
	for name, c := range map[string]struct {
		own     config.Direction
		cleared bool
	}{
		"cleared": {config.Direction{Tag: group, Type: "selector", Options: map[string]interface{}{"default": "direct-out", "interrupt_exist_connections": true}}, true},
		"no body": {config.Direction{Tag: group, Type: "selector"}, false},
	} {
		st := b.start(presetRule("russian", true, nil)).CreateStateFromModel("", "")
		for i := range st.Directions {
			if st.Directions[i].Tag == group {
				st.Directions[i] = c.own
			}
		}
		p := b.open(st)
		for _, step := range []string{"загрузка", "сохранение и открытие"} {
			got := wizardbusiness.ResolveMergedOutbound(p.Model(), group)
			if got == nil || got.Ref != "russian" || got.Options["default"] != "direct-out" ||
				(len(got.Filters) == 0) != c.cleared || (len(got.AddOutbounds) == 0) != c.cleared {
				t.Errorf("%s, %s: %+v", name, step, got)
			}
			p = b.open(p.CreateStateFromModel("", ""))
		}
	}
	// Группа одним тегом, а пресет включён при импорте или позже. Старый файл
	// лаунчера писал так всё ссылочное, остальные — «все узлы, без включений».
	for _, c := range []struct {
		format  int
		app     string
		fields  string
		cleared bool
	}{
		{1, "launcher", "", false}, {1, "lxbox", "", true}, {backup.FormatVersion12, "launcher", "", true},
		// Включение, которого здесь нет, импорт отбрасывает — запись пустеет.
		{1, "launcher", `,"include":["nope"]`, true}, {backup.FormatVersion12, "launcher", `,"include":["nope"]`, true},
	} {
		for _, on := range []bool{true, false} {
			file, _, err := backup.Parse([]byte(fmt.Sprintf(`{"lx_backup":%d,"exported_by":{"app":%q,"version":"0"},"exported_at":"2026-09-01T00:00:00Z","directions":[{"tag":%q%s}]}`, c.format, c.app, group, c.fields)))
			if err != nil {
				t.Fatal(err)
			}
			st := b.start(presetRule("russian", false, nil)).CreateStateFromModel("", "")
			if _, err := backup.ImportFile(st, file, backup.ImportOptions{}); err != nil {
				t.Fatal(err)
			}
			for i := range st.Rules {
				if st.Rules[i].Ref == "russian" {
					st.Rules[i].Enabled = on
				}
			}
			p := b.open(st)
			p.Model().PresetRefs[presetRefAt(p.Model(), "russian")].Enabled = true
			p.RefreshAfterPresetToggle()
			got := wizardbusiness.ResolveMergedOutbound(p.Model(), group)
			if got == nil || got.Ref != "russian" || (len(got.Filters) == 0) != c.cleared || (len(got.AddOutbounds) == 0) != c.cleared || (len(got.Options) == 0) != c.cleared {
				t.Errorf("бэкап %d от %s %s, пресет при импорте включён — %v: %+v", c.format, c.app, c.fields, on, got)
			}
			for _, d := range p.Model().GlobalOutbounds {
				if d.Tag == group && (len(d.Updates) > 0) != c.cleared {
					t.Errorf("бэкап %d от %s: правки %+v", c.format, c.app, d.Updates)
				}
			}
		}
	}
}

// TestPresetGroupClearedToNothing — у группы очищено всё, и в записи остаётся
// одно имя: на вкладке JSON собственной или привязанной записи. Включённый через
// Debug API пресет не возвращает ничего, options тоже — и у пресета шаблона, и у
// своего, который options не задаёт.
func TestPresetGroupClearedToNothing(t *testing.T) {
	bare := &wizardtemplate.TemplateData{Presets: []wizardtemplate.Preset{{ID: "p", Outbounds: []wizardtemplate.PresetOutbound{
		{Tag: "bare", Type: "selector", Filters: map[string]interface{}{"tag": "/x/i"}, AddOutbounds: []string{"direct-out"}},
	}}}}
	for _, c := range []struct {
		td          *wizardtemplate.TemplateData
		preset, tag string
		bound, wide bool // wide — ключей options нет и у записи до правки
	}{
		{bare, "p", "bare", false, false}, {bare, "p", "bare", true, false},
		{newPresetBench(t).td, "russian", "ru VPN 🇷🇺", false, false},
		{newPresetBench(t).td, "russian", "ru VPN 🇷🇺", false, true},
		{newPresetBench(t).td, "russian", "ru VPN 🇷🇺", true, false},
	} {
		st := corestate.New()
		st.Rules = []corestate.Rule{presetRule(c.preset, false, nil), corestate.NewInlineRule("to group", map[string]interface{}{"port": []interface{}{1.0}}, c.tag)}
		toggle := func(on bool) *config.Direction {
			rules := append([]corestate.Rule(nil), st.Rules...)
			rules[0].Enabled = on
			stateedit.SetRules(st, c.td, rules)
			for i := range st.Directions {
				if st.Directions[i].Tag == c.tag {
					return &st.Directions[i]
				}
			}
			t.Fatalf("%+v: группы нет", c)
			return nil
		}
		d, text := toggle(true), fmt.Sprintf(`{"tag":%q,"ref":%q,"options":{},"filters":{},"addOutbounds":[]}`, c.tag, c.preset)
		if !c.bound {
			d, text = toggle(false), fmt.Sprintf(`{"tag":%q,"type":"selector"}`, c.tag)
		}
		if c.wide {
			d.Options = nil
		}
		cfg, err := build.DirectionFromJSON([]byte(text), d, c.td, wizardtemplate.LocalTarget())
		if err != nil {
			t.Fatal(err)
		}
		build.EditDirection(&cfg, *d, c.td, wizardtemplate.LocalTarget())
		*d = cfg
		if own := toggle(false); own.Ref != "" || len(own.Filters)+len(own.AddOutbounds)+len(own.Options) > 0 {
			t.Fatalf("%+v: %+v", c, own)
		}
		file := filepath.Join(t.TempDir(), "state.json")
		if err := st.Save(file); err != nil {
			t.Fatal(err)
		}
		if st, err = corestate.Load(file); err != nil {
			t.Fatal(err)
		}
		got := build.MergeOutboundUpdates(*toggle(true), c.td, wizardtemplate.LocalTarget())
		if got.Ref != c.preset || got.Type != "selector" || len(got.Filters)+len(got.AddOutbounds)+len(got.Options) > 0 {
			t.Errorf("%s %+v: %+v", c.tag, c.bound, got)
		}
	}
}

// TestJSONFieldBesideLink — поле рядом со ссылкой на вкладке JSON заменяет поле
// пресета целиком, пустое и null очищают его, не названное остаётся.
func TestJSONFieldBesideLink(t *testing.T) {
	b := newPresetBench(t)
	link := config.Direction{Tag: "ru VPN 🇷🇺", Ref: "russian"}
	for text, want := range map[string]string{
		`"options":{}`:                       `map[] map[tag:/(🇷🇺)/i] [direct-out]`,
		`"options":null`:                     `map[] map[tag:/(🇷🇺)/i] [direct-out]`,
		`"options":{"default":"direct-out"}`: `map[default:direct-out] map[tag:/(🇷🇺)/i] [direct-out]`,
		`"filters":null`:                     `map[default:direct-out interrupt_exist_connections:true] map[] [direct-out]`,
		`"filters":{}`:                       `map[default:direct-out interrupt_exist_connections:true] map[] [direct-out]`,
		`"addOutbounds":null`:                `map[default:direct-out interrupt_exist_connections:true] map[tag:/(🇷🇺)/i] []`,
		`"addOutbounds":[]`:                  `map[default:direct-out interrupt_exist_connections:true] map[tag:/(🇷🇺)/i] []`,
	} {
		cfg, err := build.DirectionFromJSON([]byte(`{"tag":"ru VPN 🇷🇺","ref":"russian",`+text+`}`), &link, b.td, wizardtemplate.LocalTarget())
		if err != nil {
			t.Fatal(err)
		}
		got := build.EditedDirection(cfg, &link, b.td, wizardtemplate.LocalTarget())
		if s := fmt.Sprint(got.Options, got.Filters, got.AddOutbounds); s != want {
			t.Errorf("%s: %s, нужно %s", text, s, want)
		}
	}
}

// TestPresetConvertLosses — вопрос называет то, что пресет даёт кроме правил
// маршрута, и молчит, когда такого нет.
func TestPresetConvertLosses(t *testing.T) {
	b := newPresetBench(t)
	m := b.start().Model()
	for id, want := range map[string]int{"russian": 3, "ru-inside": 2, "ru-blocked": 1, "games": 1, "private-ips": 0} {
		for i := range b.td.Presets {
			if b.td.Presets[i].ID == id {
				if got := presetConvertLosses(m, &b.td.Presets[i], nil); len(got) != want {
					t.Errorf("%s: %q", id, got)
				}
			}
		}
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
