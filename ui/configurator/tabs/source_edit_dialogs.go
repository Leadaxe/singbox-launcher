// File source_edit_dialogs.go — перепись ссылок после переименования узла и окна
// о последствиях правки: погасшие и переехавшие ссылки, устаревший выбор в
// группах, неприменённая правка.
package tabs

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// applyClearedNodeTag (SPEC 113-E) упразднён вместе со scratch-паттерном
// (SPEC 117): рабочая копия несёт Node.Tag напрямую, и очистка поля — такая
// же буферизованная правка, как любая другая; Save применяет её присваиванием
// копии целиком.

// repointRefsAfterRootNodeRename переписывает ссылки на верхний узел, чьё имя
// сменилось с oldTag на newTag, и возвращает имена задетых источников и
// записей.
//
// Решение владельца 15.09.2026: переименование верхнего узла ведёт ссылки за
// ним — detour, позиции цепочек, члены групп, цели правил, route.final, опции
// Направлений, переменные пресетов и detour DNS (business.RenameRootNodeRefs).
// Прежний сброс оставлял маршрут без хопа там, где узел никуда не делся.
//
// Правка ложится ПОСЛЕ записи формы, поэтому обновления вкладок повторяются:
// первая волна (afterSourceEditApplied) видела ссылки ещё на старом имени.
func repointRefsAfterRootNodeRename(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	oldTag string,
	newTag string,
) []string {
	m := presenter.Model()
	if m == nil {
		return nil
	}
	affected := wizardbusiness.RenameRootNodeRefs(m, oldTag, newTag)
	if len(affected) == 0 {
		return nil
	}
	presenter.SourcesChanged(wizardpresentation.SourcesChange{LaterOptions: true, DNS: true})
	return affected
}

// showNodeRefsClearedDialog сообщает, какие ссылки погасли вместе с удалённым
// узлом (решение владельца 15.09.2026).
//
// Окно информирующее: удаление уже применено, отменять в нём нечего. Имена —
// источники, у которых погас detour, позиция или член группы, и записи,
// которые называли узел по имени (Направление теряет опцию; цель правила,
// route.final, detour DNS, переменная пресета и умолчание Направления
// остаются без цели — их правит пользователь).
//
// Ловушка Fyne (fyne-label-minwidth-trap): Label без Wrapping задаёт окну
// min-width своей строкой в одну линию — список из десятка имён растянул бы
// диалог на весь экран. Отсюда Wrapping и явный Resize у содержимого.
func showNodeRefsClearedDialog(parent fyne.Window, nodeTag string, affected []string) {
	if parent == nil || len(affected) == 0 {
		return
	}
	body := widget.NewLabel(locale.Tf(
		"Node %q was deleted. Links through it were removed, and anything that chose it as a target needs a new one. Affected: %s",
		nodeTag, strings.Join(affected, ", ")))
	body.Wrapping = fyne.TextWrapWord

	content := container.NewVScroll(body)
	content.SetMinSize(fyne.NewSize(460, 120))
	dialog.ShowCustom(locale.T("Links to the deleted node"), locale.T("OK"), content, parent)
}

// showContainerRefsClearedDialog — после удаления папки или подписки: какие
// группы ссылались на неё целиком и потеряли этого члена (SPEC 201).
func showContainerRefsClearedDialog(parent fyne.Window, name string, groups []string) {
	if parent == nil || len(groups) == 0 {
		return
	}
	body := widget.NewLabel(locale.Tf(
		"%q was deleted. Groups that linked to it as a whole lost that member: %s",
		name, strings.Join(groups, ", ")))
	body.Wrapping = fyne.TextWrapWord
	content := container.NewVScroll(body)
	content.SetMinSize(fyne.NewSize(460, 120))
	dialog.ShowCustom(locale.T("Links to the deleted source"), locale.T("OK"), content, parent)
}

// showNodeRefsRepointedDialog сообщает, чьи ссылки ПЕРЕЕХАЛИ вслед за узлом —
// перенесённым или переименованным.
//
// Отдельный текст, а не showNodeRefsClearedDialog: там ссылки погасли вместе с
// узлом, здесь реестр переписи довёл их до нового адреса и ничего не потеряно.
// Сказать «links have been cleared» про удавшийся перенос значило бы отправить
// пользователя чинить целое.
//
// Ловушка Fyne (fyne-label-minwidth-trap): Label без Wrapping задаёт окну
// min-width своей строкой в одну линию — список имён растянул бы диалог.
func showNodeRefsRepointedDialog(parent fyne.Window, affected []string) {
	if parent == nil || len(affected) == 0 {
		return
	}
	body := widget.NewLabel(locale.Tf(
		"Links were updated in: %s",
		strings.Join(affected, ", ")))
	body.Wrapping = fyne.TextWrapWord

	content := container.NewVScroll(body)
	content.SetMinSize(fyne.NewSize(460, 120))
	dialog.ShowCustom(locale.T("Links updated"), locale.T("OK"), content, parent)
}

// showFoldNotice — сохранено, но группа папки или подписки в конфиг либо в Направление
// не попадёт (wizardbusiness.WatchFolds). Пустой текст — говорить не о чем.
func showFoldNotice(parent fyne.Window, text string) {
	if parent == nil || text == "" {
		return
	}
	dialog.ShowInformation(locale.T("Warning"), text, parent)
}

// showStaleSelectionDialog предупреждает о протухании ручного выбора в
// селекторах живого ядра (SPEC 118 Т8, features/directions.md §10).
//
// Тот же информирующий диалог, что у переписи ссылок при переименовании узла:
// правка уже сохранена, отменять в нём нечего, а выбор в cache.db — не наша
// собственность (переписать его лаунчер не может; у Remote-машины он вообще
// на другой машине).
//
// Ловушка Fyne (fyne-label-minwidth-trap): Label без Wrapping задаёт окну
// min-width своей строкой в одну линию.
func showStaleSelectionDialog(parent fyne.Window, stale staleSelectionScope) {
	if parent == nil || stale.Empty() {
		return
	}
	var lines []string
	if stale.NodesRenamed {
		lines = append(lines, locale.T("Tag prefix/postfix changed — every node of this source is renamed in the config."))
	}
	if stale.LeftFolder {
		lines = append(lines, locale.T("Outside the folder its tag prefix and postfix are not added: the servers have new names in the config."))
	}
	if stale.OldNode != stale.NewNode {
		lines = append(lines, locale.Tf("%q is now called %q in the config.", stale.OldNode, stale.NewNode))
	}
	if len(stale.GroupTags) > 0 {
		lines = append(lines, locale.Tf("Group tags changed: %s.", strings.Join(stale.GroupTags, ", ")))
	}
	lines = append(lines, locale.T("A manual pick in a selector is remembered by the running core (cache.db) by tag, and the launcher cannot rewrite it: the affected selectors fall back to their default until you pick again. On a remote machine this applies to its own core."))

	body := widget.NewLabel(strings.Join(lines, "\n\n"))
	body.Wrapping = fyne.TextWrapWord

	content := container.NewVScroll(body)
	content.SetMinSize(fyne.NewSize(460, 160))
	dialog.ShowCustom(locale.T("Selector choices will reset"), locale.T("OK"), content, parent)
}

// showPendingEditDialog — вопрос о неприменённой правке редактора окна узла.
// Три кнопки в dialog.ShowConfirm не помещаются — окно собрано тем же
// приёмом, что диалог удаления папки (NewCustomWithoutButtons). Диалог
// закрывается ДО ответа: применение может показать свой вопрос или ошибку,
// и они не должны лечь под этот.
func showPendingEditDialog(win fyne.Window, message, applyLabel string, answer func(pendingEditChoice)) {
	body := widget.NewLabel(message)
	body.Wrapping = fyne.TextWrapWord
	var d *dialog.CustomDialog
	reply := func(c pendingEditChoice) func() {
		return func() {
			if d != nil {
				d.Hide()
			}
			answer(c)
		}
	}
	cancelBtn := widget.NewButton(locale.T("Cancel"), reply(pendingEditCancel))
	discardBtn := widget.NewButton(locale.T("Discard changes"), reply(pendingEditDiscard))
	applyBtn := widget.NewButton(applyLabel, reply(pendingEditApply))
	applyBtn.Importance = widget.HighImportance
	content := container.NewVBox(
		body,
		container.NewHBox(layout.NewSpacer(), cancelBtn, discardBtn, applyBtn),
	)
	d = dialog.NewCustomWithoutButtons(locale.T("Unsaved changes"), content, win)
	d.Resize(fyne.NewSize(480, 160))
	d.Show()
}
