package stateedit

// Отказ в правке, которая замыкает круг: сервер идёт через сервер, а тот —
// обратно через него. Граф и поиск круга — сборки (build.LinkGraph).

import (
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// DetourField — поле запроса с целью дозвона.
const DetourField = "detour.tag"

// RingGuard помнит ссылки состояния до правки.
type RingGuard struct {
	td          *template.TemplateData
	field       string
	before, all *build.LinkGraph
}

// WatchRings запоминает ссылки st до правки. field — поле запроса, к которому
// относится отказ; пусто — без поля.
func WatchRings(st *state.State, td *template.TemplateData, field string) *RingGuard {
	g := &RingGuard{td: td, field: field, before: build.NewLinkGraph(st, td, false)}
	if field == DetourField {
		// Ссылку на круг не принимаем и у выключенного сервера: включить его
		// потом было бы нельзя.
		g.all = build.NewLinkGraph(st, td, true)
	}
	return g
}

// Check — отказ, если правка создала круг. Круг, который был до неё, правке не
// мешает.
func (g *RingGuard) Check(st *state.State) error {
	var ring []build.RingStep
	if g.all != nil {
		ring = build.NewLinkGraph(st, g.td, true).NewNamedRing(g.all)
	}
	if ring == nil {
		ring = build.NewLinkGraph(st, g.td, false).NewRing(g.before)
	}
	if ring == nil {
		return nil
	}
	return fieldErr(g.field, "%s: this is a circle, the traffic would never get out. Nothing was changed", ringText(ring))
}

func ringText(ring []build.RingStep) string {
	parts := make([]string, 0, len(ring))
	for i, s := range ring {
		who, verb, to := fmt.Sprintf("%q", s.From), "already goes", fmt.Sprintf("%q", s.To)
		if i == 0 {
			verb = "goes"
		}
		if s.At != "" && s.At != s.From {
			who += fmt.Sprintf(" as a member of %q", s.At)
		}
		if s.To == s.From {
			to = "itself"
		}
		if s.Chain != "" {
			to += fmt.Sprintf(" in chain %q", s.Chain)
		}
		parts = append(parts, who+" "+verb+" through "+to)
	}
	last := len(parts) - 1
	if last == 0 {
		return parts[0]
	}
	return strings.Join(parts[:last], ", ") + ", and " + parts[last]
}
