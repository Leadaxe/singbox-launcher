package business

import (
	"testing"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

func TestDuplicateNode_InFolderBelowOriginalOff(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		moveTestFolder("F", "Work", moveTestNode("DE", true, ""), moveTestNode("FR", true, "")),
	}}
	for _, want := range []string{"Copy DE", "Copy2 DE"} {
		name, err := DuplicateNode(m, 0, "DE")
		if err != nil || name != want {
			t.Fatalf("duplicate: %q, %v; want %q", name, err, want)
		}
	}
	// Копия копии — от исходного имени.
	if name, _ := DuplicateNode(m, 0, "Copy DE"); name != "Copy3 DE" {
		t.Fatalf("copy of a copy: %q", name)
	}
	got := ""
	for _, n := range m.Sources[0].Nodes {
		got += n.Tag + "|"
		if n.Tag != "DE" && n.Tag != "FR" && n.Enabled {
			t.Fatalf("copy %q is on", n.Tag)
		}
	}
	if got != "DE|Copy2 DE|Copy DE|Copy3 DE|FR|" {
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
	if err != nil || name != "Copy NL-1" {
		t.Fatalf("duplicate: %q, %v", name, err)
	}
	if len(m.Sources[0].Nodes) != 1 {
		t.Fatal("subscription changed")
	}
	cp := m.Sources[1]
	if cp.Tag != "Copy NL-1" || cp.Enabled || cp.ID == "" || cp.Origin.SubURL != "" {
		t.Fatalf("copy: %+v", cp.Node)
	}
	if m.Sources[0].Nodes[0].Origin.SubURL == "" {
		t.Fatal("original unlinked")
	}
}

func TestDuplicateNode_RootServer(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{Node: moveTestNode("DE", true, ""), ID: "A"},
		{Node: moveTestNode("Copy DE", true, ""), ID: "B"}, // имя уже занято вручную
	}}
	name, err := DuplicateNode(m, 0, "DE")
	if err != nil || name != "Copy2 DE" || m.Sources[1].Tag != "Copy2 DE" {
		t.Fatalf("duplicate: %q, %v", name, err)
	}
}

func TestNextFolderCopyPrefix(t *testing.T) {
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{Node: corestate.Node{Kind: corestate.SourceKindFolder}, ID: "X", TagPolicy: &corestate.TagPolicy{Prefix: "W#2 "}},
	}}
	for in, want := range map[string]string{
		"":     "#2 ",
		"DE":   "DE#2",
		"DE ":  "DE#2 ",
		"DE#4": "DE#5",
		"W":    "W#3", // «W#2» занят другой папкой
		"W#2 ": "W#3 ",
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
