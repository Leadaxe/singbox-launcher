package business

import (
	"reflect"
	"testing"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Копия папки (паритет L×Box 806): копия под оригиналом и выключена, ссылки
// внутрь папки ведут в копию, внешние — в оригинал, свёртка не копируется,
// оригинал не меняется. Серверы копии получают свободные имена. Проверка — через сборку конфига.
func TestDuplicateFolder(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{ID: "01DEP", Label: "dep", Node: renameNode(t, "dep", renameDependentURI,
			&corestate.NodeLink{FolderID: "01F1", Tag: "a"})},
		{ID: "01F1", Name: "Work",
			Node:      corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
			TagPolicy: &corestate.TagPolicy{Prefix: "W:"},
			Replace:   &corestate.FolderReplace{Mode: corestate.FolderReplaceManual, Tag: "work-group"},
			Nodes: []corestate.Node{
				renameNode(t, "a", renameDependentURI, nil),
				renameNode(t, "b", renameDependentURI, &corestate.NodeLink{FolderID: "01F1", Tag: "a"}),
			}},
		{ID: "01F2", Name: "Home", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true}},
	}}
	before := cloneSource(m.Sources[1])

	pos, err := DuplicateFolder(m, "01F1", "Work copy")
	if err != nil {
		t.Fatal(err)
	}
	if pos != 2 || m.Sources[3].ID != "01F2" {
		t.Fatalf("копия на позиции %d, ждали сразу под оригиналом", pos)
	}
	cp := m.Sources[pos]
	if cp.ID == "" || cp.ID == "01F1" || cp.Name != "Work copy" || cp.Enabled {
		t.Fatalf("копия: id %q, имя %q, включена %v", cp.ID, cp.Name, cp.Enabled)
	}
	if cp.Replace != nil {
		t.Error("свёртка скопирована")
	}
	if len(cp.Nodes) != 2 || cp.Nodes[1].Detour == nil || cp.Nodes[1].Detour.FolderID != cp.ID {
		t.Fatalf("detour соседа в копии не ведёт в копию: %+v", cp.Nodes)
	}
	if !reflect.DeepEqual(m.Sources[1], before) {
		t.Error("оригинал изменился")
	}

	// Включённая копия со своим префиксом собирается рядом с оригиналом.
	m.Sources[pos].Enabled = true
	m.Sources[pos].TagPolicy.Prefix = "C:"
	nodes := buildNodesByTag(t, m)
	if got := nodes["C:b #2"]; got == nil || got["detour"] != "C:a #2" {
		t.Errorf("C:b #2 → detour %v, ждали C:a #2", got)
	}
	if got := nodes["W:b"]; got == nil || got["detour"] != "W:a" {
		t.Errorf("W:b → detour %v, ждали W:a", got)
	}
	if got := nodes["dep"]; got == nil || got["detour"] != "W:a" {
		t.Errorf("внешняя ссылка dep → %v, ждали W:a (оригинал)", got)
	}
}

func cloneSource(s corestate.Source) corestate.Source {
	c := s
	c.Nodes = nil
	for _, n := range s.Nodes {
		c.Nodes = append(c.Nodes, cloneCanonicalNodeForMove(n))
	}
	if s.TagPolicy != nil {
		tp := *s.TagPolicy
		c.TagPolicy = &tp
	}
	if s.Replace != nil {
		r := *s.Replace
		c.Replace = &r
	}
	return c
}

// Имя копии папки — по общему правилу «X» → «X #2», «X #4» → «X #5»,
// занятое имя пропускается (решение владельца 21.12.2026).
func TestNextFolderCopyName(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{Name: "Proton"}, {Name: "Proton #2"}, {Name: "Work #4"},
	}}
	for in, want := range map[string]string{
		"Proton": "Proton #3", "Proton #2": "Proton #3", "Work #4": "Work #5", "Home": "Home #2",
	} {
		if got := NextFolderCopyName(m, in); got != want {
			t.Errorf("NextFolderCopyName(%q) = %q, want %q", in, got, want)
		}
	}
}
