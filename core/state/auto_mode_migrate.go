package state

import "singbox-launcher/core/config/configtypes"

// normalizeAutoModes приводит `auto.mode` Направлений и свёрток папок к форме
// v10 (SPEC 195). legacy — файл старше v10: его значения переводятся
// configtypes.MigrateLegacyAutoMode (старый failover = hold). Возвращает
// число изменённых записей.
func normalizeAutoModes(s *State, legacy bool) int {
	if s == nil {
		return 0
	}
	n := 0
	fix := func(a *configtypes.DirectionAuto) {
		if a == nil {
			return
		}
		m := a.Mode
		if legacy {
			m = configtypes.MigrateLegacyAutoMode(m)
		}
		m = configtypes.NormalizeAutoMode(m)
		if m != a.Mode {
			a.Mode = m
			n++
		}
	}
	for i := range s.Directions {
		fix(s.Directions[i].Auto)
	}
	for i := range s.Sources {
		if r := s.Sources[i].Replace; r != nil {
			fix(r.Strategy)
		}
		// Группы провайдера (kind:auto) несут тот же объект режима.
		if g := s.Sources[i].Group; g != nil {
			fix(&g.Strategy)
		}
		for j := range s.Sources[i].Nodes {
			if g := s.Sources[i].Nodes[j].Group; g != nil {
				fix(&g.Strategy)
			}
		}
	}
	return n
}
