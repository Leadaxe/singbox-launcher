package business

import (
	"reflect"
	"strings"
	"testing"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Имя сервера одно на всех своих: корень, папки с префиксом, выключенные.
// Узлы подписок не считаются, своё имя сервер не занимает.
func TestServerNamesAcrossContainers(t *testing.T) {
	srv := func(tag string, on bool) corestate.Node {
		return corestate.Node{Kind: corestate.SourceKindServer, Tag: tag, Enabled: on}
	}
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{ID: "r", Node: srv("W-DE", true)},
		{ID: "w", Name: "Work", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
			TagPolicy: &corestate.TagPolicy{Prefix: "W-"}, Nodes: []corestate.Node{srv("NL", true), srv("FR", false)}},
		{ID: "h", Name: "Home", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
			Nodes: []corestate.Node{srv("DE", false)}},
		{ID: "s", URL: "https://example.com/s", Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true},
			Nodes: []corestate.Node{srv("JP", true)}},
	}}
	for _, c := range []struct {
		what         string
		source, node int
		raw, want    string
		holder       NameHolder
	}{
		{"folder server against a root one", 1, 0, "DE", "DE #2", NameHolder{Name: "W-DE", Server: true}},
		{"root against a disabled folder server", 0, -1, "DE", "DE #2", NameHolder{Name: "DE", Folder: "Home", InFolder: true}},
		{"root against a prefixed disabled one", 0, -1, "W-FR", "W-FR #2", NameHolder{Name: "W-FR", Folder: "Work", InFolder: true}},
		{"neighbour in the same folder", 1, 0, "FR", "FR #2", NameHolder{Name: "FR", Folder: "Work", InFolder: true}},
		{"its own name", 1, 0, "NL", "NL", NameHolder{}},
		{"its own root name", 0, -1, "W-DE", "W-DE", NameHolder{}},
		{"a subscription node", 0, -1, "JP", "JP", NameHolder{}},
		{"a new root server", -1, -1, "W-DE", "W-DE #2", NameHolder{Name: "W-DE", Server: true}},
	} {
		names := NamesForServer(m, c.source, c.node)
		if h, _ := names.Holder(c.raw); h != c.holder {
			t.Errorf("%s: holder = %+v, want %+v", c.what, h, c.holder)
		}
		if got := names.Free(c.raw); got != c.want {
			t.Errorf("%s: free = %q, want %q", c.what, got, c.want)
		}
		if got := names.Free(c.raw); got == c.want {
			t.Errorf("%s: %q was given out twice", c.what, got)
		}
	}
}

// Копия и перенос дают серверу свободное имя среди всех своих; правило идёт за
// перенесённым. На прежнем месте сервер имени не занимает.
func TestCopiedAndMovedServersGetFreeNames(t *testing.T) {
	srv := func(tag string) corestate.Node {
		return corestate.Node{Kind: corestate.SourceKindServer, Tag: tag, Enabled: true}
	}
	folder := func(id, prefix string, nodes ...corestate.Node) corestate.Source {
		return corestate.Source{ID: id, Name: id, Nodes: nodes, TagPolicy: &corestate.TagPolicy{Prefix: prefix},
			Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true}}
	}
	off := srv("W-FR")
	off.Enabled = false
	for _, c := range []struct {
		what string
		op   func(m *wizardmodels.WizardModel) error
		want string // финальные имена своих серверов по порядку
	}{
		{"copy to a folder", func(m *wizardmodels.WizardModel) error {
			_, err := CopyNodeToFolder(m, 0, "DE", "W")
			return err
		}, "DE W-FR W-NL W-DE H-DE H-W-FR"},
		{"copy to a folder under a name of a disabled root server", func(m *wizardmodels.WizardModel) error {
			m.Sources[0].Tag = "FR"
			_, err := CopyNodeToFolder(m, 0, "FR", "W")
			return err
		}, "FR W-FR W-NL W-FR #2 H-DE H-W-FR"},
		{"copy to the root", func(m *wizardmodels.WizardModel) error {
			_, err := CopyNodeToRoot(m, 3, "W-FR")
			return err
		}, "DE W-FR W-NL H-DE H-W-FR W-FR #2"},
		{"move to a folder", func(m *wizardmodels.WizardModel) error {
			m.Sources[0].Tag = "FR"
			_, err := MoveNodeToFolder(m, 0, "FR", "W")
			return err
		}, "W-FR W-NL W-FR #2 H-DE H-W-FR"},
		{"move keeps a name only the server itself had", func(m *wizardmodels.WizardModel) error {
			m.Sources[2].TagPolicy = nil
			m.Sources[0].Tag = "NL"
			m.Sources[2].Nodes = nil
			_, err := MoveNodeToFolder(m, 0, "NL", "W")
			return err
		}, "W-FR NL H-DE H-W-FR"},
		{"move to the root", func(m *wizardmodels.WizardModel) error {
			_, err := MoveNodeToRoot(m, 3, "DE")
			return err
		}, "DE W-FR W-NL H-W-FR DE #2"},
		{"ungroup", func(m *wizardmodels.WizardModel) error {
			ExtractFolderNodesToRoot(m, 3)
			return nil
		}, "DE W-FR W-NL DE #2 W-FR #2"},
		{"duplicate a folder", func(m *wizardmodels.WizardModel) error {
			_, err := DuplicateFolderWithPrefix(m, "H", "copy", "H-")
			return err
		}, "DE W-FR W-NL H-DE H-W-FR H-DE #2 H-W-FR #2"},
	} {
		m := &wizardmodels.WizardModel{Sources: []corestate.Source{
			{ID: "r1", Node: srv("DE")}, {ID: "r2", Node: off},
			folder("W", "W-", srv("NL")), folder("H", "H-", srv("DE"), srv("W-FR")),
		}}
		if err := c.op(m); err != nil {
			t.Errorf("%s: %v", c.what, err)
			continue
		}
		var got []string
		for _, o := range corestate.OwnServers(m.Sources) {
			got = append(got, o.Tag)
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %q, want %q", c.what, s, c.want)
		}
	}
}

// Группа в копии папки ведёт на переименованные серверы копии, в том числе
// ссылкой без folder_id; своё имя и чужой член остаются.
func TestDuplicateFolderGroupFollowsNewNames(t *testing.T) {
	link := func(id, tag string) corestate.NodeLink { return corestate.NodeLink{FolderID: id, Tag: tag} }
	def := link("", "DE")
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{{ID: "F", Name: "F",
		Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
		Nodes: []corestate.Node{
			{Kind: corestate.SourceKindAuto, Tag: "Auto", Enabled: true, Group: &corestate.AutoGroup{
				Members: []corestate.NodeLink{link("", "DE"), link("F", "NL"), link("X", "DE")}, Default: &def}},
			{Kind: corestate.SourceKindServer, Tag: "DE", Enabled: true},
			{Kind: corestate.SourceKindServer, Tag: "NL", Enabled: true},
		}}}}
	at, err := DuplicateFolderWithPrefix(m, "F", "copy", "")
	if err != nil {
		t.Fatal(err)
	}
	cp := m.Sources[at]
	g := cp.Nodes[0]
	want := []corestate.NodeLink{link("", "DE #2"), link(cp.ID, "NL #2"), link("X", "DE")}
	if g.Tag != "Auto" || !reflect.DeepEqual(g.Group.Members, want) || *g.Group.Default != want[0] {
		t.Errorf("group %q: members %+v, default %+v", g.Tag, g.Group.Members, g.Group.Default)
	}
	if o := m.Sources[0].Nodes[0].Group; o.Members[0].Tag != "DE" || o.Default.Tag != "DE" {
		t.Errorf("the original changed: %+v", o)
	}
}

// Правило на сервер идёт за ним под новое имя.
func TestMovedServerTakesItsRulesToTheFreeName(t *testing.T) {
	m := folderTargetsModel()
	m.Sources = append(m.Sources, wizardmodels.Source{ID: "01ROOT",
		Node: corestate.Node{Kind: corestate.SourceKindServer, Tag: "DE", Enabled: true}})
	if _, err := MoveNodeToRoot(m, 0, "DE"); err != nil {
		t.Fatal(err)
	}
	if rule, dns := folderTargetsNow(t, m); rule != "DE #2" || dns != "DE #2" {
		t.Errorf("rule → %q, dns → %q, want DE #2", rule, dns)
	}
}

// Новый префикс папки даёт занятое имя: сервер получает свободное, ссылки идут
// за ним; соседи и имена без столкновений не меняются, без смены префикса
// старые тёзки остаются.
func TestFolderPrefixChangeGivesFreeNames(t *testing.T) {
	srv := func(tag string) corestate.Node {
		return corestate.Node{Kind: corestate.SourceKindServer, Tag: tag, Enabled: true}
	}
	model := func() *wizardmodels.WizardModel {
		dep := srv("dep")
		dep.Detour = &corestate.NodeLink{FolderID: "F", Tag: "DE"}
		filled := srv("DE")
		filled.Origin = &corestate.Origin{SubURL: "https://example.com/sub"}
		off := srv("X-DE")
		off.Enabled = false
		return &wizardmodels.WizardModel{Sources: []corestate.Source{
			{ID: "r1", Node: off}, {ID: "r2", Node: dep}, {ID: "r3", Node: srv("W-NL")},
			{ID: "F", Name: "F", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
				TagPolicy: &corestate.TagPolicy{Prefix: "W-"}, Nodes: []corestate.Node{filled, srv("DE #2"), srv("NL")}},
		}}
	}
	tags := func(m *wizardmodels.WizardModel) string {
		var out []string
		for _, n := range m.Sources[3].Nodes {
			out = append(out, n.Tag)
		}
		return strings.Join(out, " ")
	}

	m := model()
	affected := RetargetAfterFolderTagPolicy(m, func() { m.Sources[3].TagPolicy = &corestate.TagPolicy{Prefix: "X-"} })
	if got := tags(m); got != "DE #3 DE #2 NL" {
		t.Errorf("tags = %q", got)
	}
	if d := m.Sources[1].Detour; d.Tag != "DE #3" || d.FolderID != "F" || !reflect.DeepEqual(affected, []string{"dep"}) {
		t.Errorf("detour = %+v, affected = %v", d, affected)
	}
	if u := m.Sources[3].Nodes[0].Origin.SubURL; u != "" {
		t.Errorf("a renamed copy is still linked to %q", u)
	}

	m = model()
	RetargetAfterFolderTagPolicy(m, func() { m.Sources[3].Name = "G" })
	if got := tags(m); got != "DE DE #2 NL" {
		t.Errorf("without a prefix change: tags = %q", got)
	}
}

// Тёзки внутри папки: имя, свободное вне её, смена префикса не трогает;
// занятое снаружи меняется у обоих, ссылки идут за первым.
func TestFolderPrefixChangeAndNamesakesInside(t *testing.T) {
	node := func(kind corestate.SourceKind, tag string) corestate.Node {
		return corestate.Node{Kind: kind, Tag: tag, Enabled: true}
	}
	for _, c := range []struct{ root, want, detour string }{
		{"other", "DE DE NL NL", "DE"},
		{"X-DE", "DE #2 DE #3 NL NL", "DE #2"},
	} {
		root := node(corestate.SourceKindServer, c.root)
		root.Detour = &corestate.NodeLink{FolderID: "F", Tag: "DE"}
		m := &wizardmodels.WizardModel{Sources: []corestate.Source{{ID: "r", Node: root},
			{ID: "F", Name: "F", Node: node(corestate.SourceKindFolder, ""), Nodes: []corestate.Node{
				node(corestate.SourceKindServer, "DE"), node(corestate.SourceKindServer, "DE"),
				node(corestate.SourceKindAuto, "NL"), node(corestate.SourceKindServer, "NL")}}}}
		RetargetAfterFolderTagPolicy(m, func() { m.Sources[1].TagPolicy = &corestate.TagPolicy{Prefix: "X-"} })
		var got []string
		for _, n := range m.Sources[1].Nodes {
			got = append(got, n.Tag)
		}
		if s := strings.Join(got, " "); s != c.want || m.Sources[0].Detour.Tag != c.detour {
			t.Errorf("root %q: %q, detour → %q, want %q, %q", c.root, s, m.Sources[0].Detour.Tag, c.want, c.detour)
		}
	}
}
