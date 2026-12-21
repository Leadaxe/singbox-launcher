// File new_rows.go — событие «в списке появились новые строки» (onNewRows).
//
// Решение владельца 21.12.2026: «должна быть реактивная модель типа
// onNewRows». Места добавления (Add, папка, WARP, Duplicate, цепочка, группа,
// Copy to…) ничего не сообщают: список источников при каждой пересборке
// сравнивает состав модели с тем, что показывал в прошлый раз, и о новом
// оповещает подписчиков сам. Подписчик сейчас один — подсветка
// (copy_highlight.go).
//
// Состав — ULID источников корня и сырые теги узлов в папках. Новым считается
// только то, чего не было, и только если всего стало БОЛЬШЕ: перестановка,
// переименование, вкл/выкл и перенос узла между папкой и корнем строк не
// прибавляют и событий не дают. Пересборка после загрузки модели целиком
// (GUIState.SourcesReloaded) тоже не даёт: загруженное — не новое.
package tabs

import (
	"strings"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// rowKey — адрес строки списка: scope — ULID папки, в составе которой лежит
// узел; пусто — корень Sources. name — сырой тег узла в составе папки.
// id — ULID источника корня (у подписки и папки тега нет).
type rowKey struct {
	scope string
	name  string
	id    string
}

func (k rowKey) valid() bool { return k.name != "" || k.id != "" }

// newRowsHandlers — подписчики события. Живут на UI-потоке.
var newRowsHandlers []func(keys []rowKey)

// onNewRows подписывает fn на новые строки списка источников.
func onNewRows(fn func(keys []rowKey)) {
	newRowsHandlers = append(newRowsHandlers, fn)
}

// sourceRowsSnapshot — состав, который список показывал в прошлый раз.
type sourceRowsSnapshot struct {
	ids     map[string]bool
	members map[string]map[string]bool // ULID папки → сырые теги узлов
	total   int                        // источников корня + узлов в папках
}

// shownRows — состав прошлой пересборки и модель, к которой он относится.
var shownRows struct {
	model *wizardmodels.WizardModel
	snap  sourceRowsSnapshot
}

// resetSourceRows забывает показанный состав: новая вкладка Sources начинает
// с чистого листа, и первая её пересборка события не даёт.
func resetSourceRows() {
	shownRows.model = nil
	shownRows.snap = sourceRowsSnapshot{}
}

func snapshotSourceRows(m *wizardmodels.WizardModel) sourceRowsSnapshot {
	snap := sourceRowsSnapshot{ids: map[string]bool{}, members: map[string]map[string]bool{}}
	if m == nil {
		return snap
	}
	for i := range m.Sources {
		src := &m.Sources[i]
		snap.ids[src.ID] = true
		snap.total++
		if src.Kind != corestate.SourceKindFolder {
			continue
		}
		tags := make(map[string]bool, len(src.Nodes))
		for j := range src.Nodes {
			tags[strings.TrimSpace(src.Nodes[j].Tag)] = true
		}
		snap.members[src.ID] = tags
		snap.total += len(src.Nodes)
	}
	return snap
}

// newRowKeys — адреса строк after, которых не было в before: источники корня
// по ULID, узлы папок (в том числе новой папки) по тегу в её составе. Пусто,
// если строк не прибавилось.
func newRowKeys(before, after sourceRowsSnapshot, m *wizardmodels.WizardModel) []rowKey {
	if m == nil || after.total <= before.total {
		return nil
	}
	var keys []rowKey
	for i := range m.Sources {
		src := &m.Sources[i]
		if src.ID != "" && !before.ids[src.ID] {
			keys = append(keys, rowKey{id: src.ID})
		}
		if src.Kind != corestate.SourceKindFolder || src.ID == "" {
			continue
		}
		had := before.members[src.ID]
		for j := range src.Nodes {
			if src.Nodes[j].IsUnsupported() {
				continue // у неразобранной строки подсветки нет (folderDrillNodeRow)
			}
			tag := strings.TrimSpace(src.Nodes[j].Tag)
			if tag != "" && !had[tag] {
				keys = append(keys, rowKey{scope: src.ID, name: tag})
			}
		}
	}
	return keys
}

// noteSourceRows — точка события: зовётся в начале каждой пересборки списка
// источников, до постройки строк, чтобы подписчики успели отметить новые.
// reload — пересборка после загрузки модели: состав запоминается молча.
func noteSourceRows(m *wizardmodels.WizardModel, reload bool) {
	if m == nil {
		return
	}
	after := snapshotSourceRows(m)
	known := shownRows.model == m && shownRows.snap.ids != nil
	before := shownRows.snap
	shownRows.model = m
	shownRows.snap = after
	if reload || !known {
		return
	}
	keys := newRowKeys(before, after, m)
	if len(keys) == 0 {
		return
	}
	for _, fn := range newRowsHandlers {
		fn(keys)
	}
}
