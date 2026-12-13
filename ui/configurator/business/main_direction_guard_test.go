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

func TestMainDirectionDetourRefusal(t *testing.T) {
	viaMain := &corestate.NodeLink{Tag: "proxy-out"}
	refusal := "This would leave proxy-out without servers: every server in it would go through it. " +
		"Keep at least one server in proxy-out that does not use it as detour."

	t.Run("second server stays — saved", func(t *testing.T) {
		before := guardModel(t, nil,
			guardServer(t, "01A", "a", guardURIA, nil),
			guardServer(t, "01B", "b", guardURIB, nil))
		edited := guardServer(t, "01A", "a", guardURIA, viaMain)
		after := withEdit(before, 0, edited)
		if got := MainDirectionDetourRefusal(before, after, &edited); got != "" {
			t.Fatalf("отказ при живом втором сервере: %q", got)
		}
		// Сборка: a выпал из состава proxy-out, b в нём; a ходит через proxy-out.
		if n, ok := mainDirectionServerCount(after, "proxy-out"); !ok || n != 1 {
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
		if got := MainDirectionDetourRefusal(before, after, &edited); got != refusal {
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
		if got := MainDirectionDetourRefusal(before, after, &edited); got != refusal {
			t.Fatalf("отказ папки: %q", got)
		}
	})

	t.Run("main direction already empty — saved", func(t *testing.T) {
		nothing := map[string]interface{}{"tag": "/^nothing-matches$/"}
		before := guardModel(t, nothing, guardServer(t, "01A", "a", guardURIA, nil))
		if n, ok := mainDirectionServerCount(before, "proxy-out"); !ok || n != 0 {
			t.Fatalf("фильтр должен ничего не отбирать: %d (ok=%v)", n, ok)
		}
		edited := guardServer(t, "01A", "a", guardURIA, viaMain)
		after := withEdit(before, 0, edited)
		if got := MainDirectionDetourRefusal(before, after, &edited); got != "" {
			t.Fatalf("отказ для уже пустого Направления: %q", got)
		}
	})

	t.Run("other direction — no refusal", func(t *testing.T) {
		before := guardModel(t, nil, guardServer(t, "01A", "a", guardURIA, nil))
		edited := guardServer(t, "01A", "a", guardURIA, &corestate.NodeLink{Tag: "vpn ①"})
		after := withEdit(before, 0, edited)
		if got := MainDirectionDetourRefusal(before, after, &edited); got != "" {
			t.Fatalf("отказ для не главного Направления: %q", got)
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
		{"proxy-out", "node_detour_direction_now_direct", `"a" now goes directly: direction "proxy-out" has no servers left.`},
		{"vpn ②", "node_detour_through_blocked_direction", `"b" still goes through direction "vpn ②", which is now blocked — its traffic is blocked too.`},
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
