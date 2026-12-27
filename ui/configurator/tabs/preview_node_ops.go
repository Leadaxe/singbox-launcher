// File preview_node_ops.go — операции над ОДНИМ узлом контейнера из вкладки
// Preview окна источника (SPEC 116 этап 3, W5; требование П2, цель 3).
//
// # Почему здесь, а не в новом списке
//
// §O4 = вариант А: список узлов у контейнера один — тот, что уже есть на
// вкладке Preview. Там есть строка узла, чекбокс включённости, правый клик и
// главное — ИДЕНТИЧНОСТЬ узла (сырой тег, `identities[id]`). Второй список
// узлов гарантированно разъехался бы с первым (ловушка «пул и сборка — одни и
// те же вызовы»), поэтому меню расширяется на месте.
//
// # Почему операции применяются к модели СРАЗУ, а не буферизуются в scratch
//
// Окно источника правит value-snapshot (`Source.Clone`) и пишет его в модель
// одной записью на Save. Move/Copy этот контракт держать НЕ МОГУТ: они
// затрагивают ДВА источника — исходный контейнер и целевую папку, — а scratch
// знает ровно один, свой. Буферизовать половину операции значило бы: узел уже
// лежит в чужой папке (её-то мы правим напрямую — она не в scratch'е), а из
// исходного контейнера ещё не ушёл; Cancel окна оставил бы два экземпляра
// узла с одним сырым тегом. Поэтому Move/Copy/Rename/Delete — немедленные
// мутации модели по образцу fetch'а (`ApplyFetchSnapshot`), с полным набором
// побочек `SourcesChanged`, а окно после них ОБЯЗАНО перечитать scratch
// из живой записи (reloadScratch), иначе следующий Save затрёт операцию
// снимком, снятым до неё.
//
// # Что делает каждая операция и чем зовётся
//
// Реестр переписи ссылок и предупреждения — существующие, своих не заводим:
//
//   - Move/Copy → business.MoveNodeToFolder / CopyNodeToFolder, а с целью
//     «верхний уровень» — MoveNodeToRoot / CopyNodeToRoot (W2); все четыре
//     переписывают NodeLink и возвращают имена задетых источников;
//   - смена финального тега → showStaleSelectionDialog (выбор в кэше ядра);
//   - переписанные ссылки при переносе и переименовании →
//     showNodeRefsRepointedDialog, погасшие при удалении →
//     showNodeRefsClearedDialog;
//   - разыменование (Д5) → business.DereferenceNodeOrigin + ShowAutoHideInfo.
package tabs

import (
	"errors"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	"singbox-launcher/ui/configurator/outbounds_configurator"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// previewNodeOps — контекст операций над узлом для одного открытого окна
// источника.
//
// Собирается один раз при построении окна и передаётся в контекстное меню
// строки: меню знает, ЧТО можно сделать с узлом, но не знает, как устроена
// модель, — ровно как раньше оно знало только `*config.ParsedNode`.
type previewNodeOps struct {
	presenter *wizardpresentation.WizardPresenter
	guiState  *wizardpresentation.GUIState
	// win — окно источника: владелец диалогов операции. Диалог живёт ровно
	// столько, сколько окно, и закрытие окна его уносит.
	win fyne.Window
	// sourceIndex — позиция контейнера в m.Sources у строки списка: список
	// перерисовывается с каждой мутацией. Читать через index().
	sourceIndex int
	// row — источник окна правки: оно живёт дольше списка, и номер строки за
	// это время меняется. nil — операции строки списка, номер в sourceIndex.
	row *sourceRowRef
	// kind — вид контейнера на момент открытия окна. От него зависит, какие
	// пункты меню вообще существуют: у подписки узлы несвободны
	// (features/sources.md §«Свобода и несвобода узлов»).
	kind corestate.SourceKind
	// reloadScratch — перечитать рабочую копию окна из живой записи модели.
	// Обязателен после КАЖДОЙ немедленной мутации (см. шапку файла).
	reloadScratch func()
	// reloadNodes — то же, но только состав: несохранённые поля окна остаются.
	reloadNodes func()
	// refreshPreview — перерисовать список узлов вкладки.
	refreshPreview func()
	// rootNode — контейнера нет: sourceIndex указывает на САМ узел в
	// m.Sources, а не на контейнер с составом. Так открывается окно узла для
	// корневого server-источника: Node встроен в Source, и адресовать его
	// надо верхним уровнем, а не Nodes[].
	//
	// Двух окон на одну задачу быть не должно (обкатка): у узла есть ровно
	// одно окно, и различие «в папке / в корне» — это адрес узла, а не повод
	// заводить вторую форму.
	rootNode bool
}

// index — нынешний номер строки источника; -1 — его в модели больше нет.
func (o *previewNodeOps) index() int {
	if o.row != nil {
		return o.row.in(o.presenter.Model())
	}
	return o.sourceIndex
}

// nodeOpsAllowed — состав этого контейнера правится командами меню.
//
// Только ПАПКА, и ровно по двум причинам, разным:
//
//   - подписка: её состав принадлежит провайдеру (features/sources.md
//     §«Свобода и несвобода узлов») — следующий fetch вернул бы удалённый узел
//     и переименовал переименованный; показывать управление, которое отменит
//     первое же обновление, хуже, чем не показывать его вовсе;
//   - server/chain/auto: у такого источника нет состава — его единственный
//     узел и есть сам Source, он переименовывается полем формы и удаляется
//     кнопкой строки в списке Sources. Второй путь к тем же двум действиям
//     разъехался бы с первым (у формы есть сброс ссылок на Save, у меню его
//     не было бы).
//
// «Duplicate» при этом есть ВЕЗДЕ: копия ничего в источнике не меняет —
// это ровно требование П2 «забрать узел провайдера себе». Пункта «Copy to…»
// в меню нет (решение владельца 21.12.2026); ветка copy диалога осталась
// для тестов механики W2.
func (o *previewNodeOps) nodeOpsAllowed() bool {
	if o == nil {
		return false
	}
	// Корневой узел принадлежит пользователю целиком — как узел папки.
	if o.rootNode {
		return true
	}
	return o.kind == corestate.SourceKindFolder
}

// reorderAllowed — порядок узлов этого контейнера принадлежит пользователю.
//
// Только папка: порядок узлов подписки задаёт тело провайдера (merge кладёт
// свежие узлы в порядке тела — features/sources.md §«Merge-заливка»), и
// перестановка потерялась бы на первом же обновлении. Показать захват там
// значило бы пообещать порядок, который мы не удержим.
// Совпадает с nodeOpsAllowed по условию, но не по причине: там речь о правке
// состава, здесь — о порядке. Разъединены намеренно — если у какого-то вида
// контейнера появится одно без другого, поменяется одна функция, а не обе.
func (o *previewNodeOps) reorderAllowed() bool {
	return o != nil && o.kind == corestate.SourceKindFolder
}

// applyReorder переставляет узел папки с позиции from на позицию to (П5).
//
// Позиции приходят от списка UI, а узлы адресуются СЫРЫМИ тегами (identities):
// сопоставление «слот → узел» делается по тегу, а не по индексу в Nodes.
// С W11 индексы, вообще говоря, совпадают — buildPreviewRows (preview_rows.go)
// строит строку на КАЖДЫЙ элемент `src.Nodes` в его порядке, включая
// выключенные и неразобранные. Но резолв по тегу оставлен намеренно: он не
// зависит от этого свойства списка, и день, когда превью начнёт фильтровать
// строки, не превратит перестановку в тихую порчу состава.
//
// Перестановка не меняет ни одного тега, поэтому ни реестра переписи, ни
// предупреждения о протухшем выборе тут нет: адрес узла (контейнер, сырой тег)
// прежний, меняется только порядок эмиссии.
//
// Одна оговорка про {$num}: переменная тега нумерует узлы по порядку, и
// перестановка сдвинет номера — но это ровно то, чего пользователь и добивался
// перетаскиванием, и предупреждать о собственном действии незачем.
func (o *previewNodeOps) applyReorder(identities []string, from, to int) {
	if from == to || from < 0 || to < 0 || from >= len(identities) || to >= len(identities) {
		return
	}
	m := o.presenter.Model()
	if m == nil || o.index() < 0 || o.index() >= len(m.Sources) {
		return
	}
	src := &m.Sources[o.index()]

	fromIdx := nodeIndexByTag(src.Nodes, identities[from])
	toIdx := nodeIndexByTag(src.Nodes, identities[to])
	if fromIdx < 0 || toIdx < 0 || fromIdx == toIdx {
		return
	}

	src.Nodes = moveNodeWithinSlice(src.Nodes, fromIdx, toIdx)

	o.presenter.SourcesChanged(wizardpresentation.SourcesChange{})
	o.afterModelMutation()
}

// moveNodeWithinSlice переставляет элемент from на позицию to.
//
// Вырезать и вставить, а не поменять местами: пользователь тащил строку СКВОЗЬ
// соседей, и swap переставил бы двоих вместо одного (строка «через одного»
// уехала бы туда, откуда тащили).
//
// СЕМАНТИКА `to` — та же, что у chainForm.moveHop (source_chain_tab.go:669),
// единственного другого потребителя DragReorderGroup со списком-моделью:
// индекс отсчитывается по слайсу УЖЕ БЕЗ вырезанного элемента, поправки на
// сдвиг тут нет. Расхождение двух реализаций одной перестановки было бы хуже
// любой из двух семантик по отдельности: захват один, а вести себя стал бы
// по-разному в цепочке и в папке.
//
// Отдельной функцией — арифметика вставки после выреза единственное, что здесь
// можно перепутать, и она обязана проверяться тестом без Fyne.
//
// go1.20-гард: без slices.Insert/Delete — ручная сборка нового слайса.
func moveNodeWithinSlice(nodes []corestate.Node, from, to int) []corestate.Node {
	if from == to || from < 0 || to < 0 || from >= len(nodes) || to >= len(nodes) {
		return nodes
	}
	node := nodes[from]
	rest := append(nodes[:from:from], nodes[from+1:]...)
	out := make([]corestate.Node, 0, len(rest)+1)
	out = append(out, rest[:to]...)
	out = append(out, node)
	out = append(out, rest[to:]...)
	return out
}

// nodeIndexByTag — позиция узла с этим сырым тегом; -1, если такого нет.
func nodeIndexByTag(nodes []corestate.Node, tag string) int {
	if tag == "" {
		return -1
	}
	for i := range nodes {
		if nodes[i].Tag == tag {
			return i
		}
	}
	return -1
}

// moveTargets — куда можно деть узел: верхний уровень и все папки модели.
//
// Возвращает параллельные срезы (подписи для селекта, ULID'ы) — Fyne'овский
// widget.Select работает строками, а адресовать папку строкой имени нельзя:
// имена не уникальны, а ULID уникален по построению. Пустой ULID = корневое
// пространство, ровно как у NodeLink{FolderID: ""}.
//
// Собственная папка узла из списка НЕ исключается: обе операции в свой же
// контейнер осмысленны и обе тихие — copy даёт дубликат с суффиксом в теге
// (placeNodeIntoFolder уникализирует), move не делает ничего. Прятать цель
// значило бы объяснять пользователю, почему список зависит от того, откуда он
// пришёл, — а никакой разницы для него нет.
//
// «Верхний уровень» первой строкой, и показывается он не всегда:
//
//   - copy — всегда: копия в корень законна откуда угодно, включая сам корень
//     (там это дубликат узла);
//   - move — только из папки: корневому узлу переезжать в корень некуда, и
//     пункт, который ничего не делает, хуже отсутствующего.
func (o *previewNodeOps) moveTargets(move bool) (labels []string, ids []string) {
	m := o.presenter.Model()
	if m == nil {
		return nil, nil
	}
	if !move || o.inFolder() {
		labels = append(labels, locale.T("Top level"))
		ids = append(ids, "")
	}
	seen := map[string]int{}
	for i := range m.Sources {
		s := &m.Sources[i]
		if s.Kind != corestate.SourceKindFolder {
			continue
		}
		id := strings.TrimSpace(s.ID)
		if id == "" {
			continue
		}
		label := wizardbusiness.SourceDisplayName(*s)
		// Две папки с одинаковым именем — законная ситуация (имя папки ничем
		// не занято и ссылок на него нет). В селекте они обязаны различаться,
		// иначе пользователь выберет не ту: дописываем порядковый номер.
		seen[label]++
		if n := seen[label]; n > 1 {
			label = fmt.Sprintf("%s (%d)", label, n)
		}
		labels = append(labels, label)
		ids = append(ids, id)
	}
	return labels, ids
}

// inFolder — узел лежит ВНУТРИ папки, то есть у него есть куда «выйти».
//
// Не то же, что kind == SourceKindFolder: у корневого узла (rootNode)
// sourceIndex указывает на сам Source, и kind там — вид этого узла, а не
// контейнера. Различие важно ровно в одном месте — показывать ли «Верхний
// уровень» у move.
func (o *previewNodeOps) inFolder() bool {
	return o != nil && !o.rootNode && o.kind == corestate.SourceKindFolder
}

// showMoveOrCopyDialog — выбор цели для move/copy: папка или верхний уровень.
//
// Один диалог на обе операции: они отличаются ровно вызовом бизнес-функции и
// заголовком, а разводить два почти одинаковых окна значило бы получить два
// расходящихся набора проверок.
//
// Ловушка Fyne (fyne-label-minwidth-trap): подпись обязана быть Wrapping —
// без него длинный тег узла в одну строку задаёт диалогу min-width.
func (o *previewNodeOps) showMoveOrCopyDialog(rawTag string, move bool) {
	labels, ids := o.moveTargets(move)
	if len(labels) == 0 {
		// Целей нет вовсе. Единственный оставшийся случай — move КОРНЕВОГО узла
		// при полном отсутствии папок: корень ему не цель, а папок нет. Молчать
		// нельзя, иначе пункт меню выглядит сломанным.
		dialog.ShowInformation(
			locale.T("No folders yet"),
			locale.T("Create a folder first: Sources → ⋮ → Add folder."),
			o.win)
		return
	}

	title := locale.T("Copy node")
	if move {
		title = locale.T("Move node")
	}

	body := widget.NewLabel(locale.Tf("Node %q — pick the destination:", rawTag))
	body.Wrapping = fyne.TextWrapWord

	sel := widget.NewSelect(labels, nil)
	sel.SetSelectedIndex(0)

	content := container.NewVBox(body, sel)

	d := dialog.NewCustomConfirm(title, locale.T("OK"), locale.T("Cancel"), content,
		func(ok bool) {
			if !ok {
				return
			}
			idx := sel.SelectedIndex()
			if idx < 0 || idx >= len(ids) {
				return
			}
			o.applyMoveOrCopy(rawTag, ids[idx], move)
		}, o.win)
	d.Resize(fyne.NewSize(520, 220))
	d.Show()
}

// applyMoveOrCopy выполняет перенос/копирование и разгребает последствия.
//
// dstID == "" — верхний уровень (MoveNodeToRoot / CopyNodeToRoot); иначе ULID
// целевой папки. Пустой ULID здесь не «не выбрано»: селект всегда отдаёт
// выбранный элемент, а корень адресуется именно пустым FolderID.
//
// Порядок обязателен: сначала мутация модели (W2), потом побочки
// (SourcesChanged), потом перечитывание scratch'а окна, и только затем
// диалоги — они модальные, и показать их до перечитывания значило бы дать
// пользователю нажать Save по устаревшему снимку.
func (o *previewNodeOps) applyMoveOrCopy(rawTag, dstID string, move bool) {
	m := o.presenter.Model()
	if m == nil {
		return
	}
	// Перенос узла туда, где он уже лежит, — ничего не делает, и весь хвост
	// (побочки, перечитывание scratch'а, диалог о протухшем выборе) обязан
	// отпасть вместе с ним: бизнес-слой на такой вызов вернёт (nil, nil), но
	// отличить это от «перенесли, ссылок не задето» по возврату нельзя.
	// Поэтому решаем ЗДЕСЬ, по адресу, и одним способом на оба вида цели —
	// второй признак (флаг из бизнес-функций) означал бы две правды об одном.
	if move && o.moveIsNoop(m, dstID) {
		return
	}
	at := o.index()
	var stale staleSelectionScope // сменилось ли у перенесённого имя в конфиге
	run := func(m *wizardmodels.WizardModel) (affected []string, err error) {
		switch {
		case move:
			stale.OldNode, stale.NewNode, affected, err = wizardbusiness.MoveNode(m, at, rawTag, dstID)
			return affected, err
		case dstID == "":
			return wizardbusiness.CopyNodeToRoot(m, at, rawTag)
		}
		return wizardbusiness.CopyNodeToFolder(m, at, rawTag, dstID)
	}
	// Сервер без своего detour получает общий detour папки: перенос может
	// замкнуть круг.
	refusal := wizardbusiness.RelinkRefusal(m, func(after *wizardmodels.WizardModel) { _, _ = run(after) })
	if refusal != "" {
		dialog.ShowError(errors.New(refusal), o.win)
		return
	}
	foldNotice := wizardbusiness.WatchFolds(m)
	affected, err := run(m)
	if err != nil {
		dialog.ShowError(err, o.win)
		return
	}

	o.presenter.SourcesChanged(wizardpresentation.SourcesChange{DNS: len(affected) > 0})
	o.afterModelMutation()
	showFoldNotice(o.win, foldNotice(m))

	// Предупреждение о протухшем выборе — ТОЛЬКО у переноса, и только если финальный
	// тег узла сменился (у целевой папки своя тег-политика, у исходного контейнера
	// была своя): ручной выбор в селекторах живого ядра адресован СТАРЫМ
	// тегом — переписать его лаунчер не может (SPEC 118 Т8). Копия же ничего
	// не переименовывает: оригинал на месте под прежним тегом, и пугать
	// пользователя сбросом выбора было бы враньём.
	if move {
		showStaleSelectionDialog(o.win, stale)
	}

	// Критерий A3: всякая ссылка, чья цель сменила финальный тег, либо
	// переписана реестром, либо НАЗВАНА. Реестр W2 вернул имена — показываем
	// их тем же окном, что и перепись ссылок при переименовании.
	if len(affected) > 0 {
		showNodeRefsRepointedDialog(o.win, affected)
	}
}

// moveIsNoop — перенос в контейнер, где узел уже лежит.
//
// Два случая, оба тихие:
//
//   - цель = собственная папка узла (ULID контейнера совпал с выбранным);
//   - цель = верхний уровень, а узел и так корневой.
//
// Второй в UI недостижим — moveTargets не показывает «Верхний уровень» у
// корневого узла, — но проверка стоит здесь, а не там: список целей строится
// для показа, а не для защиты, и завязывать на его состав корректность мутации
// значит потерять её при первой же правке фильтра.
func (o *previewNodeOps) moveIsNoop(m *wizardmodels.WizardModel, dstID string) bool {
	if o.index() < 0 || o.index() >= len(m.Sources) {
		return false
	}
	dstID = strings.TrimSpace(dstID)
	if dstID == "" {
		return !o.inFolder()
	}
	return o.inFolder() && strings.TrimSpace(m.Sources[o.index()].ID) == dstID
}

// showDeleteDialog — удаление узла из контейнера, с подтверждением.
//
// Подтверждение обязательно: узел, добавленный руками, восстановить неоткуда
// (у папки нет URL и нет «обновить»), а узел, залитый из подписки, вернётся
// только повторной заливкой.
//
// На сервер смотрят правила или DNS — подтверждение спрашивает одну цель
// замены, как у корневого сервера (SPEC 205 §13).
func (o *previewNodeOps) showDeleteDialog(rawTag string) {
	title := locale.T("Delete node")
	message := locale.Tf("Delete node %q from this folder?", rawTag)
	m := o.presenter.Model()
	if o.inFolder() && m != nil && o.index() >= 0 && o.index() < len(m.Sources) {
		gone := wizardbusiness.FolderServerTargets(m, m.Sources[o.index()].ID, rawTag)
		if block, target := newGoneTargetsBlock(m, wizardbusiness.GoneTargets{Tags: gone}); block != nil {
			msg := widget.NewLabel(message)
			msg.Wrapping = fyne.TextWrapWord
			d := dialog.NewCustomConfirm(title, locale.T("Delete"), locale.T("Cancel"),
				container.NewVBox(msg, block), func(ok bool) {
					if ok {
						wizardbusiness.SwitchTargets(o.presenter.Model(), gone, *target)
						o.applyDelete(rawTag)
						o.presenter.RefreshDNSListAndSelects()
					}
				}, o.win)
			d.Resize(fyne.NewSize(460, d.MinSize().Height))
			d.Show()
			return
		}
	}
	dialog.ShowConfirm(title, message, func(ok bool) {
		if ok {
			o.applyDelete(rawTag)
		}
	}, o.win)
}

// newGoneTargetsBlock — выбор замены для правил, маршрута по умолчанию и
// DNS-серверов, чьи цели уходят с серверами папки или с группой источника; nil —
// спрашивать не о чем. Второй результат — выбранная цель, живая до закрытия
// диалога.
func newGoneTargetsBlock(m *wizardmodels.WizardModel, gone wizardbusiness.GoneTargets) (fyne.CanvasObject, *string) {
	rules, final, dns := gone.Named(m)
	if len(rules) == 0 && !final && len(dns) == 0 {
		return nil, nil
	}
	target := new(string)
	block, def := outbounds_configurator.NewSwitchTargetBlock(
		m, wizardbusiness.ReplacementTargetsFor(m, gone.Tags), rules, final, dns, func(v string) { *target = v })
	*target = def
	return block, target
}

// askGoneTargets — вопрос перед тем, как у источника не станет группы, на которую
// ещё ведут правила; false — вести некому, вопроса нет.
func askGoneTargets(m *wizardmodels.WizardModel, gone wizardbusiness.GoneTargets, onConfirm func(target string), win fyne.Window) bool {
	block, target := newGoneTargetsBlock(m, gone)
	if block == nil {
		return false
	}
	d := dialog.NewCustomConfirm(locale.T("Turn off the group?"), locale.T("Turn off"), locale.T("Cancel"), block,
		func(ok bool) {
			if ok {
				onConfirm(*target)
			}
		}, win)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
	return true
}

// applyDelete убирает узел из контейнера.
//
// Ссылки на него гаснут вместе с ним (решение владельца 15.09.2026):
// переписывать не на что — узла больше нет, а подставить соседа нельзя.
// Узнать об этом пользователь обязан здесь, а не из отчёта следующей сборки,
// — поэтому задетые источники называются диалогом удаления.
func (o *previewNodeOps) applyDelete(rawTag string) {
	m := o.presenter.Model()
	if m == nil || o.index() < 0 || o.index() >= len(m.Sources) {
		return
	}
	src := &m.Sources[o.index()]
	folderID := strings.TrimSpace(src.ID)
	found := -1
	for i := range src.Nodes {
		if src.Nodes[i].Tag == rawTag {
			found = i
			break
		}
	}
	if found < 0 {
		return
	}
	// SPEC 122 норма 1: каталог состояния узла tailnet уходит вместе с узлом.
	// До выреза из состава — после него тег узла взять уже неоткуда.
	wizardbusiness.RemoveTailscaleStateDirForNode(m.MachineID, src, &src.Nodes[found])
	src.Nodes = append(src.Nodes[:found], src.Nodes[found+1:]...)
	// Тег "" целью переписи означает «цели больше нет»: реестр W2 гасит
	// ссылку, а не уводит её на чужой узел.
	affected := wizardbusiness.ClearContainerNodeLinks(m, folderID, rawTag)

	o.presenter.SourcesChanged(wizardpresentation.SourcesChange{})
	o.afterModelMutation()

	if len(affected) > 0 {
		showNodeRefsClearedDialog(o.win, rawTag, affected)
	}
}

// nodeWindowClosed — окно узла, открытое из списка, закрыто: состав мог смениться.
func (o *previewNodeOps) nodeWindowClosed() {
	if o.reloadNodes == nil {
		return // строка Конфигуратора: её список перерисовывает сам Save
	}
	o.reloadNodes()
	if o.refreshPreview != nil {
		o.refreshPreview()
	}
}

// afterModelMutation — общий хвост немедленной операции: окно перечитывает
// рабочую копию из живой записи и перерисовывает список узлов.
//
// Без перечитывания следующий Save окна записал бы снимок, снятый ДО
// операции, и молча откатил её (см. шапку файла).
//
// Про sourceIndex после выноса узла в корень: новый верхний Source встаёт
// СРАЗУ ЗА контейнером (business.insertSourceAfter), поэтому индекс самого
// контейнера не меняется — сдвигаются только источники ПОСЛЕ него. И окно
// источника, и drill-down списка продолжают адресовать свой контейнер тем же
// o.index(), и перечитывание ниже попадает в него, а не в вынесенный узел.
func (o *previewNodeOps) afterModelMutation() {
	if o.reloadScratch != nil {
		o.reloadScratch()
	}
	if o.refreshPreview != nil {
		o.refreshPreview()
	}
}

// notifyNodeDereferenced — единственный текст об авторазыменовании на все его
// поводы (правка тега, правка тела, Regen).
//
// Существующий ShowAutoHideInfo, а не модальный диалог: разыменование —
// следствие действия, которое пользователь только что сделал сам, и
// останавливать его подтверждением незачем; сказать о последствии — нужно.
func notifyNodeDereferenced(win fyne.Window, rawTag string) {
	if win == nil {
		return
	}
	dialogs.ShowAutoHideInfo(fyne.CurrentApp(), win,
		locale.T("Node unlinked from its subscription"),
		locale.Tf("Node %q was edited, so it no longer follows the subscription: the next fill will neither overwrite nor remove it.", rawTag))
}

// dereferenceEditedSourceNode — авторазыменование при правке ТЕЛА верхнего
// узла-источника (Apply JSON / Regen from raw на вкладке JSON окна).
//
// Второй повод разыменования из тех же Д5/A4: правка body или пересборка из
// raw — такой же «ручной чих», как правка тега. Верхний узел живёт в scratch'е
// окна, поэтому здесь мутируется рабочая копия, а не модель: снимок доедет до
// модели штатным Save, и разыменование доедет вместе с ним.
//
// Возвращает true, если связь была снята — вызывающий показывает уведомление
// ровно один раз и только по делу.
func dereferenceEditedSourceNode(src *wizardmodels.Source) bool {
	if src == nil {
		return false
	}
	return wizardbusiness.DereferenceNodeOrigin(&src.Node)
}

// duplicate — «Duplicate»: копия узла сразу под оригиналом, выключенная, с
// именем «<имя> #2» (business.DuplicateNode; решение владельца 21.12.2026).
// У узла подписки копия ложится корневым сервером под подпиской.
func (o *previewNodeOps) duplicate(rawTag string) {
	m := o.presenter.Model()
	if m == nil {
		return
	}
	name, err := wizardbusiness.DuplicateNode(m, o.index(), rawTag)
	if err != nil {
		dialog.ShowError(err, o.win)
		return
	}
	// Вместо всплывающего окна — подсветка строки копии и уведомление
	// системы (решение владельца 21.12.2026). Подсветку зовёт не эта
	// функция: пересборка списка сама замечает новую строку (new_rows.go).
	o.presenter.SourcesChanged(wizardpresentation.SourcesChange{})
	o.afterModelMutation()
	title := locale.T("Copy added below, turned off")
	body := locale.Tf("%s — turn it on when it's ready.", name)
	if !platform.SendNotification(title, body) {
		if app := fyne.CurrentApp(); app != nil {
			app.SendNotification(&fyne.Notification{Title: title, Content: body})
		}
	}
}
