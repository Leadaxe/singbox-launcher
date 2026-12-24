// File mixins.go — миксины в состоянии: у каждого есть id.
package state

import "singbox-launcher/core/mixin"

// withMixinIDs дописывает id записям без него (файл правили руками) и
// повторённым.
func withMixinIDs(list []mixin.Mixin) []mixin.Mixin {
	seen := make(map[string]bool, len(list))
	for i := range list {
		if list[i].ID == "" || seen[list[i].ID] {
			list[i].ID = MakeULID()
		}
		seen[list[i].ID] = true
	}
	return list
}

// AddMixins дописывает миксины в конец с новыми id; миксин с той же целью,
// действием и значением, что у стоящего, пропускается. Возвращает, сколько
// добавлено.
func (s *State) AddMixins(in []mixin.Mixin) int {
	added := 0
next:
	for _, m := range in {
		for _, have := range s.Mixins {
			if have.SameBody(m) {
				continue next
			}
		}
		m.ID = MakeULID()
		s.Mixins = append(s.Mixins, m)
		added++
	}
	return added
}
