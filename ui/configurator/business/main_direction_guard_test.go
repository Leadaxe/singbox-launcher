package business

import (
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Главное Направление как цель detour (контракт 1.1.221, решение владельца
// 13.12.2026). Модель — с настоящим шаблоном (proxy-out у него required) и
// настоящей генерацией состава: отказ обязан совпадать с тем, что собралось
// бы в config.json.

const guardURIA = "vless://b831381d-6324-4d53-ad4f-8cda48b30811@a.example.com:443?encryption=none&security=tls&sni=a.example.com#a"
const guardURIB = "vless://c931381d-6324-4d53-ad4f-8cda48b30811@b.example.com:443?encryption=none&security=tls&sni=b.example.com#b"

func guardModel(t *testing.T, mainFilters map[string]interface{}, sources ...corestate.Source) *wizardmodels.WizardModel {
	t.Helper()
	execDir := findProjectRoot(t)
	td, err := wizardtemplate.LoadTemplateData(paths.Layout{App: paths.AppDir(execDir), Data: paths.DataDir(execDir)})
	if err != nil {
		t.Fatalf("load template: %v", err)
	}
	if !td.RequiredOutboundTags()["proxy-out"] {
		t.Fatal("в шаблоне proxy-out больше не required — тест судит не то Направление")
	}
	m := wizardmodels.NewWizardModel()
	m.TemplateData = td
	m.Target = wizardtemplate.LocalTarget()
	m.Sources = sources
	m.GlobalOutbounds = []configtypes.Direction{
		{Tag: "proxy-out", Type: "selector", AddOutbounds: []string{"direct-out"}, Filters: mainFilters,
			Auto: &configtypes.DirectionAuto{}},
		{Tag: "vpn ①", Type: "selector", AddOutbounds: []string{"direct-out", "proxy-out"}},
	}
	return m
}

func guardServer(t *testing.T, id, tag, uri string, detour *corestate.NodeLink) corestate.Source {
	t.Helper()
	return corestate.Source{ID: id, Node: renameNode(t, tag, uri, detour)}
}

// withEdit — модель после сохранения: копия записей с правкой на месте idx.
func withEdit(before *wizardmodels.WizardModel, idx int, edited corestate.Source) *wizardmodels.WizardModel {
	after := *before
	after.Sources = append([]corestate.Source(nil), before.Sources...)
	after.Sources[idx] = edited
	return &after
}

func TestLinkRefusalMainDirection(t *testing.T) {
	viaMain := &corestate.NodeLink{Tag: "proxy-out"}
	refusal := "This would leave proxy-out without servers: every server in it would go through it. " +
		"Keep at least one server in proxy-out that does not use it as detour."

	t.Run("second server stays — saved", func(t *testing.T) {
		before := guardModel(t, nil,
			guardServer(t, "01A", "a", guardURIA, nil),
			guardServer(t, "01B", "b", guardURIB, nil))
		edited := guardServer(t, "01A", "a", guardURIA, viaMain)
		after := withEdit(before, 0, edited)
		if got := LinkRefusal(before, after, true); got != "" {
			t.Fatalf("отказ при живом втором сервере: %q", got)
		}
		// Сборка: a выпал из состава proxy-out, b в нём; a ходит через proxy-out.
		if n, ok := build.DirectionServerCount(linkState(after), after.TemplateData, "proxy-out"); !ok || n != 1 {
			t.Fatalf("серверов в proxy-out после сохранения: %d (ok=%v), ждали 1", n, ok)
		}
		byTag := buildNodesByTag(t, after)
		if d, _ := byTag["a"]["detour"].(string); d != "proxy-out" {
			t.Fatalf("a потерял detour: %v", byTag["a"])
		}
		// Двойник генератор ещё отдаёт с a: кольцо proxy-out → proxy-out-auto →
		// a → detour proxy-out рвёт финальный рубеж — по нему и судит проверка.
		pc, err := generatorParserConfig(after)
		if err != nil {
			t.Fatal(err)
		}
		td := after.TemplateData
		res, err := config.GenerateOutboundsFromParserConfig(&pc, map[string]int{}, nil, config.DirectionBuildOptions{
			TwinOptions: td.DirectionTwinOptions(), BlockTag: td.DirectionMagicTag("block", ""),
			DirectTag: td.DirectionMagicTag("direct", ""), SystemTags: td.SystemOutboundTags(), DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		twin, ok := build.GroupMembersAfterSanitize(res.OutboundsJSON, res.EndpointsJSON, td.SystemOutboundTags(), "proxy-out-auto")
		if !ok || len(twin) != 1 || twin[0] != "b" {
			t.Fatalf("proxy-out-auto после рубежа: %v (ok=%v), ждали [b]", twin, ok)
		}
	})

	t.Run("main direction would be left without servers — refused", func(t *testing.T) {
		before := guardModel(t, nil, guardServer(t, "01A", "a", guardURIA, nil))
		edited := guardServer(t, "01A", "a", guardURIA, viaMain)
		after := withEdit(before, 0, edited)
		if got := LinkRefusal(before, after, true); got != refusal {
			t.Fatalf("отказ: %q\nждали: %q", got, refusal)
		}
	})

	t.Run("folder detour takes every server — refused", func(t *testing.T) {
		folder := corestate.Source{
			ID: "01F", Name: "Work",
			Node:  corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
			Nodes: []corestate.Node{renameNode(t, "a", guardURIA, nil), renameNode(t, "b", guardURIB, nil)},
		}
		before := guardModel(t, nil, folder)
		edited := folder
		edited.Detour = viaMain
		after := withEdit(before, 0, edited)
		if got := LinkRefusal(before, after, true); got != refusal {
			t.Fatalf("отказ папки: %q", got)
		}
	})

	t.Run("main direction already empty — saved", func(t *testing.T) {
		nothing := map[string]interface{}{"tag": "/^nothing-matches$/"}
		before := guardModel(t, nothing, guardServer(t, "01A", "a", guardURIA, nil))
		if n, ok := build.DirectionServerCount(linkState(before), before.TemplateData, "proxy-out"); !ok || n != 0 {
			t.Fatalf("фильтр должен ничего не отбирать: %d (ok=%v)", n, ok)
		}
		edited := guardServer(t, "01A", "a", guardURIA, viaMain)
		after := withEdit(before, 0, edited)
		if got := LinkRefusal(before, after, true); got != "" {
			t.Fatalf("отказ для уже пустого Направления: %q", got)
		}
	})

	t.Run("other direction", func(t *testing.T) {
		// vpn ① предлагает proxy-out: единственный сервер, пущенный через него,
		// уходит и из состава proxy-out. Есть второй — отказа нет.
		only := guardModel(t, nil, guardServer(t, "01A", "a", guardURIA, nil))
		edited := guardServer(t, "01A", "a", guardURIA, &corestate.NodeLink{Tag: "vpn ①"})
		if got := LinkRefusal(only, withEdit(only, 0, edited), true); got != refusal {
			t.Fatalf("отказ через предлагающее Направление: %q", got)
		}
		two := guardModel(t, nil, guardServer(t, "01A", "a", guardURIA, nil), guardServer(t, "01B", "b", guardURIB, nil))
		if got := LinkRefusal(two, withEdit(two, 0, edited), true); got != "" {
			t.Fatalf("отказ при живом втором сервере: %q", got)
		}
	})
}

// Опустевшее Направление в отчёте сборки: правдивый код вместо
// node_detour_through_group (контракт 1.1.221).
func TestDetourThroughEmptiedDirectionCodes(t *testing.T) {
	m := &wizardmodels.WizardModel{
		Sources: []corestate.Source{
			{ID: "01A", Label: "A", Node: renameNode(t, "a", guardURIA, &corestate.NodeLink{Tag: "proxy-out"})},
			{ID: "01B", Label: "B", Node: renameNode(t, "b", guardURIB, &corestate.NodeLink{Tag: "vpn ②"})},
		},
		GlobalOutbounds: []configtypes.Direction{
			// Только direct-out в опциях — опустев, ведёт напрямую.
			{Tag: "proxy-out", Type: "selector", AddOutbounds: []string{"direct-out"}, Filters: map[string]interface{}{"tag": "a"},
				Auto: &configtypes.DirectionAuto{}},
			// Без опций — опустев, получает запасной [block, direct] с default=block.
			{Tag: "vpn ②", Type: "selector", Filters: map[string]interface{}{"tag": "b"},
				Auto: &configtypes.DirectionAuto{}},
		},
	}
	res, err := config.GenerateOutboundsFromParserConfig(m.AsParserConfig(), map[string]int{}, nil,
		config.DirectionBuildOptions{BlockTag: "block-out", DirectTag: "direct-out", DryRun: true})
	if err != nil {
		t.Fatalf("сборка: %v", err)
	}
	got := map[string]config.EmissionWarning{}
	for _, w := range res.EmissionWarnings {
		got[w.DirectionTag] = w
	}
	cases := []struct{ dir, code, text string }{
		{"proxy-out", "node_detour_direction_now_direct", `a: now directly — direction "proxy-out" has no servers left.`},
		{"vpn ②", "node_detour_through_blocked_direction", `b: through direction "vpn ②", which is now blocked — the traffic is blocked too.`},
	}
	for _, c := range cases {
		w, ok := got[c.dir]
		if !ok {
			t.Fatalf("нет записи для %q: %+v", c.dir, res.EmissionWarnings)
		}
		if w.Code != c.code || w.Params["direction"] != c.dir || w.Params["tags"] == "" || w.Params["count"] != "1" {
			t.Errorf("%s: code=%q params=%v, ждали %q", c.dir, w.Code, w.Params, c.code)
		}
		if w.Text != c.text {
			t.Errorf("%s: текст %q\nждали %q", c.dir, w.Text, c.text)
		}
		if w.SourceID == "" {
			t.Errorf("%s: запись без адресата-источника", c.dir)
		}
	}
}

// Адресат кодов опустевшего Направления (контракт 1.1.222): запись получают
// ВСЕ узлы, чей detour ведёт в Направление, — вынутый из состава, узел, что
// в состав не входил, и узел через группу, в составе которой это
// Направление. Узел со снятым detour и Направление, пустое из-за фильтра,
// записей не дают.
func TestEmptiedDirectionCodesAddressAllRiders(t *testing.T) {
	uri := func(host, tag string) string {
		return "vless://b831381d-6324-4d53-ad4f-8cda48b30811@" + host +
			".example.com:443?encryption=none&security=tls&sni=" + host + ".example.com#" + tag
	}
	// viaGroup — ведёт ли G в D в собранном конфиге. Заблокированное D (запасной
	// состав) генератор опцией в G не берёт: G пустеет сам, и nC через D не
	// ходит — записи о D у него быть не должно.
	for _, c := range []struct {
		name, code string
		add        []string
		viaGroup   bool
	}{
		{"blocked", "node_detour_through_blocked_direction", nil, false},
		{"direct", "node_detour_direction_now_direct", []string{"direct-out"}, true},
		// Обе заглушки без default: трафик идёт по первой опции, как у ядра.
		{"direct then block", "node_detour_direction_now_direct", []string{"direct-out", "block-out"}, true},
		{"block only", "node_detour_through_blocked_direction", []string{"block-out"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := &wizardmodels.WizardModel{
				Sources: []corestate.Source{
					// nA — в фильтре D и ходит через D: вынут, D опустело.
					{ID: "01A", Label: "A", Node: renameNode(t, "nA", uri("a", "nA"), &corestate.NodeLink{Tag: "D"})},
					// nB — в D не входит, но ходит через него.
					{ID: "01B", Label: "B", Node: renameNode(t, "nB", uri("b", "nB"), &corestate.NodeLink{Tag: "D"})},
					// nC — через группу G, в составе которой D.
					{ID: "01C", Label: "C", Node: renameNode(t, "nC", uri("c", "nC"), &corestate.NodeLink{Tag: "G"})},
					// nX — detour на цель, которой нет: снят, узел идёт напрямую.
					{ID: "01X", Label: "X", Node: renameNode(t, "nX", uri("x", "nX"), &corestate.NodeLink{Tag: "missing"})},
					// nE — через E, пустое из-за фильтра (колец нет): с 1.1.224
					// тоже запись (E — запасной состав, трафик в block).
					{ID: "01E", Label: "E", Node: renameNode(t, "nE", uri("e", "nE"), &corestate.NodeLink{Tag: "E"})},
					// nF — через F, пустое из-за фильтра, в опциях один direct.
					{ID: "01F", Label: "F", Node: renameNode(t, "nF", uri("f", "nF"), &corestate.NodeLink{Tag: "F"})},
					// nS — сервер proxy-out, чтобы главное Направление было живым.
					{ID: "01S", Label: "S", Node: renameNode(t, "nS", uri("s", "nS"), nil)},
					// nM — через смешанную группу M (D и живой nS): трафик может
					// идти через nS, записи о D у него нет.
					{ID: "01M", Label: "M", Node: renameNode(t, "nM", uri("m", "nM"), &corestate.NodeLink{Tag: "M"})},
				},
				GlobalOutbounds: []configtypes.Direction{
					{Tag: "proxy-out", Type: "selector", Filters: map[string]interface{}{"tag": "nS"}},
					{Tag: "D", Type: "selector", AddOutbounds: c.add, Filters: map[string]interface{}{"tag": "nA"}},
					{Tag: "G", Type: "selector", AddOutbounds: []string{"D"}, Filters: map[string]interface{}{"tag": "nothing-matches"}},
					{Tag: "E", Type: "selector", Filters: map[string]interface{}{"tag": "nothing-matches"}},
					{Tag: "F", Type: "selector", AddOutbounds: []string{"direct-out"}, Filters: map[string]interface{}{"tag": "nothing-matches"}},
					// Z — пустое по фильтру, через него никто не ходит: записей нет.
					{Tag: "Z", Type: "selector", Filters: map[string]interface{}{"tag": "nothing-matches"}},
					{Tag: "M", Type: "selector", AddOutbounds: []string{"D"}, Filters: map[string]interface{}{"tag": "nS"}},
				},
			}
			res, err := config.GenerateOutboundsFromParserConfig(m.AsParserConfig(), map[string]int{}, nil,
				config.DirectionBuildOptions{BlockTag: "block-out", DirectTag: "direct-out", DryRun: true})
			if err != nil {
				t.Fatalf("сборка: %v", err)
			}
			bySource := map[string]config.EmissionWarning{}
			for _, w := range res.EmissionWarnings {
				switch w.Code {
				case "node_detour_through_blocked_direction", "node_detour_direction_now_direct", "node_detour_through_group":
					if _, dup := bySource[w.SourceID]; dup {
						t.Errorf("две записи у источника %s: %+v", w.SourceID, res.EmissionWarnings)
					}
					bySource[w.SourceID] = w
				}
			}
			type rec struct{ src, tags, dir, code string }
			want := []rec{{"01A", "nA", "D", c.code}, {"01B", "nB", "D", c.code},
				{"01E", "nE", "E", "node_detour_through_blocked_direction"},
				{"01F", "nF", "F", "node_detour_direction_now_direct"}}
			absent := []string{"01X", "01S", "01M"}
			if c.viaGroup {
				want = append(want, rec{"01C", "nC", "D", c.code})
			} else {
				// Заблокированное D опцией в G не берётся: G пусто само (фильтр
				// никого не отобрал) — nC ходит через пустое G.
				want = append(want, rec{"01C", "nC", "G", "node_detour_through_blocked_direction"})
			}
			for _, want := range want {
				w, ok := bySource[want.src]
				if !ok {
					t.Errorf("нет записи у %s: %+v", want.src, res.EmissionWarnings)
					continue
				}
				if w.Code != want.code || w.Params["direction"] != want.dir || w.Params["tags"] != want.tags || w.Params["count"] != "1" {
					t.Errorf("%s: code=%q params=%v, ждали %q по %s", want.src, w.Code, w.Params, want.code, want.dir)
				}
			}
			for _, w := range res.EmissionWarnings {
				if w.DirectionTag == "Z" {
					t.Errorf("запись о Z, через которое никто не ходит: %+v", w)
				}
			}
			for _, src := range absent {
				if w, ok := bySource[src]; ok {
					t.Errorf("лишняя запись у %s: %+v", src, w)
				}
			}
		})
	}
}
