package tabs

import (
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	corestate "singbox-launcher/core/state"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

func nrServer(id, tag string) corestate.Source {
	return corestate.Source{ID: id, Node: corestate.Node{Kind: corestate.SourceKindServer, Tag: tag, Enabled: true}}
}

func nrFolder(id string, tags ...string) corestate.Source {
	f := corestate.Source{ID: id, Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true}}
	for _, t := range tags {
		f.Nodes = append(f.Nodes, corestate.Node{Kind: corestate.SourceKindServer, Tag: t, Enabled: true})
	}
	return f
}

func nrModel(srcs ...corestate.Source) *wizardmodels.WizardModel {
	return &wizardmodels.WizardModel{Sources: srcs}
}

func nrKeySet(keys []rowKey) map[rowKey]bool {
	out := map[rowKey]bool{}
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// Что считается новой строкой, а что нет.
func TestNewRowKeys(t *testing.T) {
	base := func() *wizardmodels.WizardModel {
		return nrModel(nrServer("S1", "a"), nrServer("S2", "b"), nrFolder("F1", "x", "y"), nrFolder("F2", "z"))
	}
	cases := []struct {
		name   string
		mutate func(m *wizardmodels.WizardModel)
		want   []rowKey
	}{
		{"new root source", func(m *wizardmodels.WizardModel) {
			m.Sources = append(m.Sources, nrServer("S3", "c"))
		}, []rowKey{{id: "S3"}}},
		{"new folder node", func(m *wizardmodels.WizardModel) {
			m.Sources[2].Nodes = append(m.Sources[2].Nodes, corestate.Node{Kind: corestate.SourceKindServer, Tag: " w "})
		}, []rowKey{{scope: "F1", name: "w"}}},
		{"new folder with nodes", func(m *wizardmodels.WizardModel) {
			m.Sources = append(m.Sources, nrFolder("F3", "p", "q"))
		}, []rowKey{{id: "F3"}, {scope: "F3", name: "p"}, {scope: "F3", name: "q"}}},
		{"rename root", func(m *wizardmodels.WizardModel) { m.Sources[0].Tag = "a2" }, nil},
		{"rename folder node", func(m *wizardmodels.WizardModel) { m.Sources[2].Nodes[0].Tag = "x2" }, nil},
		{"reorder", func(m *wizardmodels.WizardModel) {
			m.Sources[0], m.Sources[1] = m.Sources[1], m.Sources[0]
			n := m.Sources[2].Nodes
			n[0], n[1] = n[1], n[0]
		}, nil},
		{"toggle", func(m *wizardmodels.WizardModel) {
			m.Sources[0].Enabled = false
			m.Sources[2].Nodes[0].Enabled = false
		}, nil},
		{"delete", func(m *wizardmodels.WizardModel) { m.Sources = m.Sources[1:] }, nil},
		{"move root to folder", func(m *wizardmodels.WizardModel) {
			m.Sources[2].Nodes = append(m.Sources[2].Nodes, m.Sources[0].Node)
			m.Sources = m.Sources[1:]
		}, nil},
		{"move folder to root", func(m *wizardmodels.WizardModel) {
			n := m.Sources[2].Nodes[0]
			m.Sources[2].Nodes = m.Sources[2].Nodes[1:]
			m.Sources = append(m.Sources, corestate.Source{ID: "S9", Node: n})
		}, nil},
		{"move folder to folder", func(m *wizardmodels.WizardModel) {
			n := m.Sources[2].Nodes[0]
			m.Sources[2].Nodes = m.Sources[2].Nodes[1:]
			m.Sources[3].Nodes = append(m.Sources[3].Nodes, n)
		}, nil},
		{"empty ID", func(m *wizardmodels.WizardModel) {
			m.Sources = append(m.Sources, nrServer("", "c"))
		}, nil},
		{"unsupported node", func(m *wizardmodels.WizardModel) {
			m.Sources[2].Nodes = append(m.Sources[2].Nodes, corestate.Node{Kind: corestate.SourceKindUnsupported, Tag: "bad"})
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := base()
			before := snapshotSourceRows(m)
			tc.mutate(m)
			got := nrKeySet(newRowKeys(before, snapshotSourceRows(m), m))
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for _, k := range tc.want {
				if !got[k] {
					t.Fatalf("missing %+v in %v", k, got)
				}
			}
		})
	}
}

// Когда событие есть и когда его нет.
func TestNoteSourceRows_Event(t *testing.T) {
	t.Cleanup(resetSourceRows)
	saved := newRowsHandlers
	t.Cleanup(func() { newRowsHandlers = saved })
	var events [][]rowKey
	newRowsHandlers = []func([]rowKey){func(k []rowKey) { events = append(events, k) }}

	resetSourceRows()
	sub := corestate.Source{ID: "SUB", URL: "https://example.com/s",
		Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true}}
	m := nrModel(nrServer("S1", "a"), sub)

	noteSourceRows(m, false)
	if len(events) != 0 {
		t.Fatal("first build fired an event")
	}

	m.Sources = append(m.Sources, nrServer("S2", "b"))
	noteSourceRows(m, true)
	if len(events) != 0 {
		t.Fatal("reload fired an event")
	}

	other := nrModel(nrServer("S1", "a"), nrServer("S2", "b"), nrServer("S3", "c"))
	noteSourceRows(other, false)
	if len(events) != 0 {
		t.Fatal("another model fired an event")
	}

	other.Sources = append(other.Sources, nrServer("S4", "d"))
	noteSourceRows(other, false)
	if len(events) != 1 || len(events[0]) != 1 || events[0][0] != (rowKey{id: "S4"}) {
		t.Fatalf("addition: got %v", events)
	}
	noteSourceRows(other, false)
	if len(events) != 1 {
		t.Fatal("a repeated build fired again")
	}

	// Обновление подписки: выросли её узлы — новых строк в списке нет.
	noteSourceRows(m, true)
	m.Sources[1].Nodes = append(m.Sources[1].Nodes,
		corestate.Node{Kind: corestate.SourceKindServer, Tag: "s1"},
		corestate.Node{Kind: corestate.SourceKindServer, Tag: "s2"})
	noteSourceRows(m, false)
	if len(events) != 1 {
		t.Fatalf("subscription refresh fired an event: %v", events)
	}
}

func nrPresenter() (*wizardpresentation.WizardPresenter, *wizardmodels.WizardModel) {
	m := wizardmodels.NewWizardModel()
	gs := &wizardpresentation.GUIState{SourceURLEntry: widget.NewMultiLineEntry()}
	return wizardpresentation.NewWizardPresenter(m, gs, nil), m
}

// Сквозной: реальные Add по ссылке и Duplicate дают ключ, который строка
// корня (rowKey{id}) и строка папки (rowKey{scope, name}) построят сами.
func TestNoteSourceRows_RealMutations(t *testing.T) {
	test.NewTempApp(t)
	t.Cleanup(resetSourceRows)
	saved := newRowsHandlers
	t.Cleanup(func() { newRowsHandlers = saved })
	var got []rowKey
	newRowsHandlers = []func([]rowKey){func(k []rowKey) { got = append(got, k...) }}

	p, m := nrPresenter()
	const link = "vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?security=tls#"
	if _, err := wizardbusiness.AppendURLsToSources(p, link+"Old"); err != nil {
		t.Fatal(err)
	}
	resetSourceRows()
	noteSourceRows(m, false)

	// Add по ссылке.
	if _, err := wizardbusiness.AppendURLsToSources(p, link+"New"); err != nil {
		t.Fatal(err)
	}
	noteSourceRows(m, false)
	last := m.Sources[len(m.Sources)-1]
	if len(got) != 1 || got[0] != (rowKey{id: last.ID}) || last.ID == "" {
		t.Fatalf("add: got %v, want id %q", got, last.ID)
	}

	// Duplicate корневого узла: копия — новый источник под оригиналом.
	got = nil
	if _, err := wizardbusiness.DuplicateNode(m, 0, m.Sources[0].Tag); err != nil {
		t.Fatal(err)
	}
	noteSourceRows(m, false)
	if len(got) != 1 || got[0] != (rowKey{id: m.Sources[1].ID}) {
		t.Fatalf("duplicate root: got %v, want id %q", got, m.Sources[1].ID)
	}

	// Duplicate узла папки: ключ — {папка, сырой тег копии}, как у строки.
	folder := corestate.NewFolderSource("F")
	m.Sources = append(m.Sources, folder)
	fi := len(m.Sources) - 1
	if _, err := wizardbusiness.AppendNodesToFolder(m, folder.ID, link+"InFolder", ""); err != nil {
		t.Fatal(err)
	}
	noteSourceRows(m, false)
	got = nil
	name, err := wizardbusiness.DuplicateNode(m, fi, m.Sources[fi].Nodes[0].Tag)
	if err != nil {
		t.Fatal(err)
	}
	noteSourceRows(m, false)
	if len(got) != 1 || got[0] != (rowKey{scope: folder.ID, name: name}) {
		t.Fatalf("duplicate in folder: got %v, want %q", got, name)
	}
}

// Второе добавление объединяется с ещё живой подсветкой; поиск первой
// подсвеченной строки для виртуального списка.
func TestCopyHighlight_UnionAndFirstIndex(t *testing.T) {
	test.NewTempApp(t)
	resetCopyHighlightForTest(t)

	a, b := rowKey{id: "A"}, rowKey{id: "B"}
	startCopyHighlight(a)
	startCopyHighlight(b)
	if !copyHighlightActive(a) || !copyHighlightActive(b) {
		t.Fatal("keys not merged")
	}
	keys := []rowKey{{id: "X"}, b, {id: "Y"}, a}
	if i := firstCopyHighlightIndex(len(keys), func(i int) rowKey { return keys[i] }); i != 1 {
		t.Fatalf("first index = %d, want 1", i)
	}
	none := []rowKey{{id: "X"}, {id: "Y"}}
	if i := firstCopyHighlightIndex(len(none), func(i int) rowKey { return none[i] }); i != -1 {
		t.Fatalf("first index = %d, want -1", i)
	}

	// После полного угасания объединения нет.
	endCopyHighlight(copyHL.gen)
	copyHL.started = copyHL.started.Add(-copyHighlightShrink - copyHighlightFade)
	startCopyHighlight(rowKey{id: "C"})
	if copyHighlightActive(a) {
		t.Fatal("an expired highlight was merged")
	}
}
