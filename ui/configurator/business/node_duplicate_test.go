package business

import (
	"strings"
	"testing"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

func TestDuplicateNode_InFolderBelowOriginalOff(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		moveTestFolder("F", "Work", moveTestNode("DE", true, ""), moveTestNode("FR", true, "")),
	}}
	for _, want := range []string{"DE #2", "DE #3"} {
		name, err := DuplicateNode(m, 0, "DE")
		if err != nil || name != want {
			t.Fatalf("duplicate: %q, %v; want %q", name, err, want)
		}
	}
	// Копия копии: «DE #2» → «DE #3» занят → «DE #4».
	if name, _ := DuplicateNode(m, 0, "DE #2"); name != "DE #4" {
		t.Fatalf("copy of a copy: %q", name)
	}
	got := ""
	for _, n := range m.Sources[0].Nodes {
		got += n.Tag + "|"
		if n.Tag != "DE" && n.Tag != "FR" && n.Enabled {
			t.Fatalf("copy %q is on", n.Tag)
		}
	}
	if got != "DE|DE #3|DE #2|DE #4|FR|" {
		t.Fatalf("order: %s", got)
	}
}

func TestDuplicateNode_SubscriptionNodeBecomesRootServerUnlinked(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{
			Node:  corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true},
			ID:    "SUB",
			Nodes: []corestate.Node{moveTestNode("NL-1", true, "https://example.com/sub")},
		},
		{Node: moveTestNode("Other", true, ""), ID: "R"},
	}}
	name, err := DuplicateNode(m, 0, "NL-1")
	if err != nil || name != "NL-1 #2" {
		t.Fatalf("duplicate: %q, %v", name, err)
	}
	if len(m.Sources[0].Nodes) != 1 {
		t.Fatal("subscription changed")
	}
	cp := m.Sources[1]
	if cp.Tag != "NL-1 #2" || cp.Enabled || cp.ID == "" || cp.Origin.SubURL != "" {
		t.Fatalf("copy: %+v", cp.Node)
	}
	if m.Sources[0].Nodes[0].Origin.SubURL == "" {
		t.Fatal("original unlinked")
	}
}

// Контракт 1.1.246 (решение владельца 21.12.2026): автоматический выбор имени
// считает занятыми итоговые теги узлов подписок. Второй «QX» подписки в
// конфиге — «QX #2», поэтому его копия — «QX #3», одно имя в списке и в
// конфиге. Окно «Имя уже занято» узлы подписок по-прежнему не считает.
func TestDuplicateNode_SubscriptionFinalTagsTaken(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{
			Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true},
			ID:   "SUB",
			Nodes: []corestate.Node{
				moveTestNode("QX", true, "https://example.com/sub"),
				moveTestNode("QX", true, "https://example.com/sub"),
			},
		},
	}}
	if _, taken := NamesForServer(m, -1, -1).Holder("QX #2"); taken {
		t.Fatal("name-taken window must not count subscription nodes")
	}
	name, err := DuplicateNode(m, 0, "QX")
	if err != nil || name != "QX #3" {
		t.Fatalf("duplicate to servers: %q, %v; want QX #3", name, err)
	}
	// Включённая копия идёт в конфиг под тем же именем, что в списке.
	m.Sources[1].Enabled = true
	if _, err := RebuildNodePool(m); err != nil {
		t.Fatal(err)
	}
	var tags []string
	for _, n := range m.NodePool {
		tags = append(tags, n.Tag)
	}
	if got := strings.Join(tags, "|"); got != "QX|QX #2|QX #3" {
		t.Fatalf("pool: %s", got)
	}
}

func TestDuplicateNode_RootServer(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{Node: moveTestNode("DE", true, ""), ID: "A"},
		{Node: moveTestNode("DE #2", true, ""), ID: "B"}, // имя уже занято вручную
	}}
	name, err := DuplicateNode(m, 0, "DE")
	if err != nil || name != "DE #3" || m.Sources[1].Tag != "DE #3" {
		t.Fatalf("duplicate: %q, %v", name, err)
	}
}

func TestNextFolderCopyPrefix(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{Node: corestate.Node{Kind: corestate.SourceKindFolder}, ID: "X", TagPolicy: &corestate.TagPolicy{Prefix: "W #2 "}},
	}}
	for in, want := range map[string]string{
		"":      "#2 ",
		"DE":    "DE #2",
		"DE ":   "DE #2 ",
		"DE #4": "DE #5",
		"DE#4":  "DE #5", // старая запись без пробела
		"W":     "W #3",  // «W #2» занят другой папкой
		"W #2 ": "W #3 ",
	} {
		if got := NextFolderCopyPrefix(m, in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestDuplicateFolderWithPrefix_KeepsNames(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		moveTestFolder("F", "Work", moveTestNode("DE", true, "")),
	}}
	m.Sources[0].TagPolicy = &corestate.TagPolicy{Prefix: "W "}
	pos, err := DuplicateFolderWithPrefix(m, "F", "Work copy", "W#2 ")
	if err != nil {
		t.Fatal(err)
	}
	cp := m.Sources[pos]
	if cp.TagPolicy == nil || cp.TagPolicy.Prefix != "W#2 " || cp.Nodes[0].Tag != "DE" || cp.Enabled {
		t.Fatalf("copy: %+v %+v", cp.TagPolicy, cp.Nodes)
	}
	if m.Sources[0].TagPolicy.Prefix != "W " {
		t.Fatal("original prefix changed")
	}
}
