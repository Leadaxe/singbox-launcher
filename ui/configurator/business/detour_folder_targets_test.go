package business

import (
	"testing"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Detour из папки (решение владельца 11.12.2026, паритет с L×Box §239):
// пикер предлагает узлы включённых папок по ветке на папку, хранит пару
// «папка + тег», и эта пара разрешается сборкой в detour на финальный тег
// члена. Узел, путь от которого возвращается к носителю, помечен Loop — и
// сборка такое кольцо действительно рвёт.
func TestDetourFolderTargets(t *testing.T) {
	model := func() *wizardmodels.WizardModel {
		return &wizardmodels.WizardModel{Sources: []corestate.Source{
			{ID: "01HOP", Label: "hop", Node: renameNode(t, "hop", renameHopURI, nil)},
			{ID: "01DEP", Label: "dep", Node: renameNode(t, "dep", renameDependentURI, nil)},
			{ID: "01F1", Name: "Work", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
				Nodes: []corestate.Node{
					renameNode(t, "a", renameDependentURI, nil),
					renameNode(t, "b", renameDependentURI, &corestate.NodeLink{Tag: "hop"}),
					func() corestate.Node {
						n := renameNode(t, "off", renameDependentURI, nil)
						n.Enabled = false
						return n
					}(),
				}},
			{ID: "01F2", Name: "Home", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
				Nodes: []corestate.Node{
					renameNode(t, "c", renameDependentURI, &corestate.NodeLink{FolderID: "01F1", Tag: "a"}),
					renameNode(t, "d", renameDependentURI, &corestate.NodeLink{FolderID: "01F1", Tag: "b"}),
				}},
			{ID: "01F3", Name: "Off", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: false},
				Nodes: []corestate.Node{renameNode(t, "x", renameDependentURI, nil)}},
		}}
	}
	type want struct {
		present, loop bool
	}
	folderChoices := func(choices map[string]DetourChoice) map[string]DetourChoice {
		out := map[string]DetourChoice{}
		for _, c := range choices {
			if c.Kind == DetourKindFolder {
				out[c.Link.FolderID+"/"+c.Link.Tag] = c
			}
		}
		return out
	}
	check := func(name string, choices map[string]DetourChoice, wants map[string]want) {
		t.Helper()
		got := folderChoices(choices)
		for key, w := range wants {
			c, ok := got[key]
			if ok != w.present {
				t.Errorf("%s: %s в списке %v, ждали %v", name, key, ok, w.present)
				continue
			}
			if ok && c.Loop != w.loop {
				t.Errorf("%s: %s leads back here %v, ждали %v", name, key, c.Loop, w.loop)
			}
		}
		for key := range got {
			if _, listed := wants[key]; !listed {
				t.Errorf("%s: лишняя цель %s", name, key)
			}
		}
	}

	m := model()
	// Одиночный сервер dep: все включённые узлы папок, колец нет;
	// выключенный узел и выключенная папка не предлагаются.
	_, _, ch := DetourOptionsWithNodes(m, &m.Sources[1], "none")
	check("dep", ch, map[string]want{"01F1/a": {true, false}, "01F1/b": {true, false},
		"01F2/c": {true, false}, "01F2/d": {true, false}})
	// Одиночный сервер hop: b ходит через hop, d — через b.
	_, _, ch = DetourOptionsWithNodes(m, &m.Sources[0], "none")
	check("hop", ch, map[string]want{"01F1/a": {true, false}, "01F1/b": {true, true},
		"01F2/c": {true, false}, "01F2/d": {true, true}})
	// Папка Work (общий detour): своей ветки нет; c ведёт в a, a без
	// личного detour получит общий — кольцо; d ведёт в b, у b личный — нет.
	_, _, ch = DetourOptionsWithNodes(m, &m.Sources[2], "none")
	check("Work", ch, map[string]want{"01F2/c": {true, true}, "01F2/d": {true, false}})
	// Член a папки Work: себя не видит, c ведёт в него.
	_, _, ch = DetourOptionsForNode(m, &m.Sources[2].Nodes[0], "01F1", "a", "none")
	check("Work/a", ch, map[string]want{"01F1/b": {true, false}, "01F2/c": {true, true},
		"01F2/d": {true, false}})

	// Выбор → пара → detour в конфиге: dep через d из Home.
	opts, _, ch := DetourOptionsWithNodes(m, &m.Sources[1], "none")
	var pick string
	for _, o := range opts {
		if c := ch[o]; c.Kind == DetourKindFolder && c.Link.FolderID == "01F2" && c.Link.Tag == "d" {
			pick = o
		}
	}
	if pick == "" {
		t.Fatal("Home / d не предложен")
	}
	link := *ch[pick].Link
	m.Sources[1].Detour = &link
	nodes := buildNodesByTag(t, m)
	if got := nodes["dep"]; got == nil || got["detour"] != "d" {
		t.Fatalf("dep → Home/d: detour в конфиге %v, ждали d", got)
	}
	// Действующий выбор — та же строка, а не повтор «папка / тег».
	_, sel, _ := DetourOptionsWithNodes(m, &m.Sources[1], "none")
	if sel != pick {
		t.Errorf("выбранная строка %q, ждали %q", sel, pick)
	}

	// Цель с пометкой кольца сборка действительно рвёт: hop через b из Work.
	m = model()
	m.Sources[0].Detour = &corestate.NodeLink{FolderID: "01F1", Tag: "b"}
	nodes = buildNodesByTag(t, m)
	if nodes["hop"]["detour"] == "b" && nodes["b"]["detour"] == "hop" {
		t.Error("кольцо hop → b → hop ушло в конфиг целиком")
	}
}
