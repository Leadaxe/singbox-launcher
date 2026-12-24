package tabs

import (
	"testing"

	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Окно источника находит свою строку после перечитывания списка: по ID — где
// бы она ни стояла, иначе — только если на прежнем месте тот же вид и имя.
func TestSourceRowRefFollowsSource(t *testing.T) {
	server := func(id, tag string) wizardmodels.Source {
		return wizardmodels.Source{ID: id, Node: wizardmodels.Node{Kind: wizardmodels.SourceKindServer, Tag: tag}}
	}
	a, b, old := server("A", "a"), server("B", "b"), server("", "old")
	m := &wizardmodels.WizardModel{Sources: []wizardmodels.Source{a, b, old}}
	refB, refOld := newSourceRowRef(m, 1), newSourceRowRef(m, 2)

	renamed := server("B", "b2")
	for _, c := range []struct {
		name         string
		sources      []wizardmodels.Source
		wantB, wantO int
	}{
		{"без изменений", []wizardmodels.Source{a, b, old}, 1, 2},
		{"перестановка", []wizardmodels.Source{renamed, a, old}, 0, 2},
		{"строка удалена выше", []wizardmodels.Source{b, old}, 0, -1},
		{"тот же источник с новым ID", []wizardmodels.Source{a, server("NEW", "b"), old}, 1, 2},
		{"на месте другой источник", []wizardmodels.Source{a, server("C", "c"), server("", "other")}, -1, -1},
		{"удалён, на его месте другой", []wizardmodels.Source{a, old}, -1, -1},
	} {
		m.Sources = c.sources
		if got := refB.in(m); got != c.wantB {
			t.Errorf("%s: с ID → %d, нужно %d", c.name, got, c.wantB)
		}
		if got := refOld.in(m); got != c.wantO {
			t.Errorf("%s: без ID → %d, нужно %d", c.name, got, c.wantO)
		}
	}
}
