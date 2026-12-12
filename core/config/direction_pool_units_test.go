package config

import (
	"testing"

	"singbox-launcher/core/config/configtypes"
)

// Свёрнутая подписка — одна единица с тегом замены на месте первого узла,
// её узлы — члены; узлы развёрнутой папки остаются сами по себе.
func TestDirectionPoolUnitsCollapsedFolder(t *testing.T) {
	proxies := []ProxySource{
		{Canonical: &configtypes.CanonicalSource{IsContainer: true}},
		{Canonical: &configtypes.CanonicalSource{IsContainer: true,
			Replace: &configtypes.FolderReplace{Mode: configtypes.FolderReplaceBoth, Tag: "liberty"}}},
	}
	a := &ParsedNode{Tag: "a", SourceIndex: 0}
	m1 := &ParsedNode{Tag: "m1", SourceIndex: 1}
	b := &ParsedNode{Tag: "b", SourceIndex: 0}
	m2 := &ParsedNode{Tag: "m2", SourceIndex: 1}

	units := DirectionPoolUnits([]*ParsedNode{a, m1, b, m2}, proxies)
	if len(units) != 3 {
		t.Fatalf("единиц %d, ждали 3", len(units))
	}
	if units[0].Node != a || units[2].Node != b {
		t.Errorf("порядок обычных узлов нарушен")
	}
	g := units[1]
	if !g.Group || g.Node.Tag != "liberty" || len(g.Members) != 2 || g.Members[0] != m1 || g.Members[1] != m2 {
		t.Errorf("группа собрана неверно: %+v", g)
	}

	if got := DirectionPoolUnits([]*ParsedNode{a, m1}, nil); len(got) != 2 || got[1].Group {
		t.Errorf("без proxies свёртки быть не должно: %+v", got)
	}
}
