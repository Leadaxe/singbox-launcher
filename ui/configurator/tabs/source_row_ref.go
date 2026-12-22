package tabs

import (
	"strings"

	wizardmodels "singbox-launcher/ui/configurator/models"
)

// sourceRowRef — какой источник открыт в окне. Номер строки для этого не
// годится: пока окно открыто, список перечитывают («Reload settings») и
// переставляют, и запись по номеру легла бы поверх другого источника.
type sourceRowRef struct {
	id string
	// index, kind, name — запасной путь: та же строка с тем же видом и именем.
	// Источнику, у которого в файле ID нет, Load выдаёт новый при каждом
	// чтении, и после «Reload settings» прежний ID не находится.
	index int
	kind  wizardmodels.SourceKind
	name  string
}

func newSourceRowRef(m *wizardmodels.WizardModel, index int) sourceRowRef {
	s := &m.Sources[index]
	return sourceRowRef{id: strings.TrimSpace(s.ID), index: index, kind: s.Kind, name: sourceRowName(s)}
}

func sourceRowName(s *wizardmodels.Source) string {
	if s.Kind == wizardmodels.SourceKindFolder || s.Kind == wizardmodels.SourceKindSubscription {
		return s.Name + "\x00" + s.URL
	}
	return s.NodeTagOrLabel()
}

// in — нынешний номер строки источника в модели; -1 — его там больше нет.
func (r sourceRowRef) in(m *wizardmodels.WizardModel) int {
	if m == nil {
		return -1
	}
	if r.id != "" {
		for i := range m.Sources {
			if strings.TrimSpace(m.Sources[i].ID) == r.id {
				return i
			}
		}
	}
	if r.index < len(m.Sources) {
		s := &m.Sources[r.index]
		if s.Kind == r.kind && sourceRowName(s) == r.name {
			return r.index
		}
	}
	return -1
}
