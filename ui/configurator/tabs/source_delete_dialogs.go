// File source_delete_dialogs.go — удаление источника и непустой папки: вопросы
// и сама правка модели.
package tabs

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	"singbox-launcher/ui/configurator/outbounds_configurator"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// showSourceRowDeleteDialog — удаление источника кнопкой-корзиной строки.
//
// Вынесено из замыкания строки (W13 заход 2, пункт 5): тот же путь зовёт и
// пункт «Delete» контекстного меню верхнего узла — принцип «меню = кнопки»
// требует ОДНОЙ реализации на оба входа, иначе меню и корзина разъедутся
// текстами подтверждения и веткой непустой папки.
//
// `folderNodeCount > 0` = непустая папка: у неё удаление не «да/нет», а выбор
// судьбы узлов (сценарий С7) — своим диалогом, showFolderDeleteDialog.
func showSourceRowDeleteDialog(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	sourceIndex int,
	sourceID string,
	shortLabel string,
	folderNodeCount int,
) {
	if presenter == nil || guiState == nil || guiState.Window == nil {
		return
	}
	// SPEC 116 сценарий С7: у НЕПУСТОЙ папки удаление — не «да/нет», а выбор
	// судьбы её узлов: снести вместе с папкой либо вынести в корень. Обычное
	// подтверждение здесь предлагало бы ровно один исход и молча уносило
	// десяток настроенных узлов.
	if folderNodeCount > 0 {
		showFolderDeleteDialog(presenter, guiState, sourceID, shortLabel, folderNodeCount)
		return
	}
	message := locale.Tf("Delete \"%s\"? The source and its nodes are removed from the configuration.", shortLabel)
	// SPEC 203 (решение 02.12.2026, как в L×Box): если на группу смотрят
	// правила, route.final или DNS, подтверждение спрашивает одну цель
	// замены — висячая цель правила роняла бы старт. SPEC 205: то же у
	// корневого сервера (в том числе Tailscale) и цепочки — они тоже цели.
	switchTarget := ""
	var switchBlock fyne.CanvasObject
	if m := presenter.Model(); m != nil && sourceIndex >= 0 && sourceIndex < len(m.Sources) &&
		sourceRowNodeOpsAllowed(m.Sources[sourceIndex].Kind) {
		groupTag := strings.TrimSpace(m.Sources[sourceIndex].NodeTagOrLabel())
		if rules, final, dns := wizardbusiness.RootNodeSingleTargets(m, groupTag); len(rules) > 0 || final || len(dns) > 0 {
			switchBlock, switchTarget = outbounds_configurator.NewSwitchTargetBlock(
				m, wizardbusiness.RootNodeReplacementTargets(m, groupTag), rules, final, dns,
				func(v string) { switchTarget = v })
		}
	}
	onConfirm := func(ok bool) {
		if !ok {
			return
		}
		m := presenter.Model()
		if m == nil || sourceIndex < 0 || sourceIndex >= len(m.Sources) {
			return
		}
		// Верхний узел: его имя берётся ДО выреза — после него взять негде.
		// У контейнера (папки, подписки) имени-адреса нет, и его удаление
		// ссылок не гасит (NODE_LINK.md §6).
		rootNodeTag := ""
		if sourceRowNodeOpsAllowed(m.Sources[sourceIndex].Kind) {
			rootNodeTag = strings.TrimSpace(m.Sources[sourceIndex].NodeTagOrLabel())
		}
		// SPEC 122 норма 1: строка уходит ВМЕСТЕ с составом — корневой
		// узел tailnet либо контейнер со своими tailnet-узлами; каталоги
		// их состояния уходят следом.
		wizardbusiness.RemoveTailscaleStateDirsForSource(m.MachineID, &m.Sources[sourceIndex])
		containerID := m.Sources[sourceIndex].ID
		m.Sources = append(m.Sources[:sourceIndex], m.Sources[sourceIndex+1:]...)
		// SPEC 201: группы, ссылавшиеся на контейнер целиком, теряют этого
		// члена вместе с ним — и называются.
		groupsHit := wizardbusiness.ClearContainerMemberLinks(m, containerID)
		// Ссылки на удалённый верхний узел гаснут вместе с ним (решение
		// владельца 15.09.2026). ДО SourcesChanged: её обновление
		// опций сбрасывает осиротевшие цели правил, и назвать их после
		// было бы уже не по чему.
		if switchBlock != nil {
			wizardbusiness.SwitchRootNodeSingleTargets(m, rootNodeTag, switchTarget)
		}
		affected := wizardbusiness.ClearRootNodeRefs(m, rootNodeTag)
		presenter.SourcesChanged(wizardpresentation.SourcesChange{})
		showNodeRefsClearedDialog(guiState.Window, rootNodeTag, affected)
		showContainerRefsClearedDialog(guiState.Window, shortLabel, groupsHit)
	}
	if switchBlock == nil {
		dialog.ShowConfirm(locale.T("Confirmation"), message, onConfirm, guiState.Window)
		return
	}
	msg := widget.NewLabel(message)
	msg.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomConfirm(locale.T("Confirmation"), locale.T("Delete"), locale.T("Cancel"),
		container.NewVBox(msg, switchBlock), onConfirm, guiState.Window)
	d.Resize(fyne.NewSize(460, d.MinSize().Height))
	d.Show()
}

// showFolderDeleteDialog — удаление НЕПУСТОЙ папки (SPEC 116 сценарий С7).
//
// Два исхода, а не «да/нет»: узлы в папке — собственность пользователя, и
// молча унести их вместе с контейнером нельзя.
//
//   - «Delete with nodes» — папка и её узлы уходят из конфигурации;
//   - «Move nodes to root» — каждый узел становится верхним Source
//     (business.ExtractFolderNodesToRoot, волна W2), после чего опустевшая
//     папка удаляется.
//
// Ссылки НА вынесенные узлы (detour, хопы, члены Auto) переписывает реестр
// W2 — они не рвутся, и сообщать о них нечего. А вот ФИНАЛЬНЫЙ тег узла у
// папки с тег-политикой меняется (в корне политики нет), и ручной выбор в
// селекторах живого ядра по нему протухает — про это предупреждает
// существующий showStaleSelectionDialog, своего диалога не заводим.
//
// Три кнопки не влезают в dialog.ShowConfirm, поэтому окно собрано
// NewCustomWithoutButtons — тем же приёмом, что диалог WARP.
//
// Ловушка Fyne (fyne-label-minwidth-trap): текст обязан быть Wrapping, иначе
// имя папки в одну строку задаёт окну min-width и раздувает диалог.
func showFolderDeleteDialog(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	folderID string,
	folderLabel string,
	nodeCount int,
) {
	if presenter == nil || guiState == nil || guiState.Window == nil || folderID == "" {
		return
	}

	body := widget.NewLabel(locale.Tf(
		"Folder %q holds %d node(s). Delete them together with the folder, or move them to the root of the sources list?",
		folderLabel, nodeCount))
	body.Wrapping = fyne.TextWrapWord

	var d *dialog.CustomDialog

	// Позиция папки ищется по ULID НА КЛИКЕ, а не берётся индексом из строки
	// списка: пока висел диалог, порядок Sources мог поменяться (фоновый
	// fetch, перетаскивание, второе окно), и удаление по устаревшему индексу
	// снесло бы чужой источник. ULID — единственная идентификация папки.
	folderIndex := func() int {
		m := presenter.Model()
		if m == nil {
			return -1
		}
		for i := range m.Sources {
			if m.Sources[i].ID == folderID && m.Sources[i].Kind == corestate.SourceKindFolder {
				return i
			}
		}
		return -1
	}

	// На серверы папки смотрят правила или DNS — «Delete with nodes» переводит
	// их на одну цель (SPEC 205 §13). «Move nodes to root» ведёт их следом сам.
	goneTargets := wizardbusiness.FolderServerTargets(presenter.Model(), folderID, "")
	switchBlock, switchTarget := newFolderTargetsBlock(presenter.Model(), goneTargets)

	deleteBtn := widget.NewButton(locale.T("Delete with nodes"), func() {
		if d != nil {
			d.Hide()
		}
		m := presenter.Model()
		idx := folderIndex()
		if m == nil || idx < 0 {
			return
		}
		// SPEC 122 норма 1: «Delete with nodes» уносит и узлы папки —
		// каталоги их состояния уходят вместе с ними.
		wizardbusiness.RemoveTailscaleStateDirsForSource(m.MachineID, &m.Sources[idx])
		if switchBlock != nil {
			wizardbusiness.SwitchTargets(m, goneTargets, *switchTarget)
		}
		containerID := m.Sources[idx].ID
		m.Sources = append(m.Sources[:idx], m.Sources[idx+1:]...)
		groupsHit := wizardbusiness.ClearContainerMemberLinks(m, containerID)
		presenter.SourcesChanged(wizardpresentation.SourcesChange{DNS: switchBlock != nil})
		showContainerRefsClearedDialog(guiState.Window, folderLabel, groupsHit)
	})
	deleteBtn.Importance = widget.DangerImportance

	extractBtn := widget.NewButton(locale.T("Move nodes to root"), func() {
		if d != nil {
			d.Hide()
		}
		m := presenter.Model()
		idx := folderIndex()
		if m == nil || idx < 0 {
			return
		}
		// Политика читается ДО выноса: после него папки в модели уже нет.
		hadTagPolicy := m.Sources[idx].TagPolicy != nil && !m.Sources[idx].TagPolicy.IsZero()
		// Порядок обязателен: сначала вынести (функция W2 адресует папку по
		// индексу и вставляет узлы сразу ЗА ней), потом удалить опустевшую —
		// иначе вставлять было бы некуда и позиция узлов в списке уехала бы
		// в конец, за все подписки.
		// Список задетых источников — не побочный продукт, а вторая половина
		// критерия A3: ссылка, чья цель сменила финальный тег, либо
		// переписана реестром, либо названа. Реестр её переписал — и
		// пользователь обязан узнать, где именно, а не обнаружить чужую
		// правку в чужом источнике при следующем открытии.
		lost := detourLostLines(&m.Sources[idx], nil)
		affected := wizardbusiness.ExtractFolderNodesToRoot(m, idx)
		containerID := m.Sources[idx].ID
		m.Sources = append(m.Sources[:idx], m.Sources[idx+1:]...)
		groupsHit := wizardbusiness.ClearContainerMemberLinks(m, containerID)
		presenter.SourcesChanged(wizardpresentation.SourcesChange{DNS: len(affected) > 0})
		showContainerRefsClearedDialog(guiState.Window, folderLabel, groupsHit)
		if len(affected) > 0 {
			showNodeRefsRepointedDialog(guiState.Window, affected)
		}
		// Протухший выбор в ядре — только при тег-политике: без неё сырой тег
		// узла и был его финальным именем, вынос в корень его не менял.
		if hadTagPolicy {
			showStaleSelectionDialog(guiState.Window, staleSelectionScope{NodesRenamed: true})
		}
		showDetourLostDialog(guiState.Window, lost)
	})

	cancelBtn := widget.NewButton(locale.T("Cancel"), func() {
		if d != nil {
			d.Hide()
		}
	})

	content := container.NewVBox(body)
	if switchBlock != nil {
		content.Add(switchBlock)
	}
	content.Add(container.NewHBox(layout.NewSpacer(), cancelBtn, extractBtn, deleteBtn))
	d = dialog.NewCustomWithoutButtons(locale.T("Delete folder"), content, guiState.Window)
	height := float32(200)
	if h := d.MinSize().Height; switchBlock != nil && h > height {
		height = h
	}
	d.Resize(fyne.NewSize(520, height))
	d.Show()
}

// detourLostLines — какие серверы папки, уходя из неё, остались бы без её общего
// detour и пошли бы напрямую. only — один узел (сырой тег), nil — все. Зовётся до
// переноса.
func detourLostLines(folder *corestate.Source, only *string) []string {
	var lines []string
	for i := range folder.Nodes {
		tag := folder.Nodes[i].Tag
		if only != nil && tag != *only {
			continue
		}
		if through := stateedit.FolderDetour(folder, tag); through != nil {
			lines = append(lines, locale.Tf(stateedit.DetourLostText, tag, through.Tag))
		}
	}
	return lines
}

// showDetourLostDialog предупреждает, что перенесённые серверы теперь
// подключаются напрямую (решение 26.12.2026). Перенос уже сделан.
func showDetourLostDialog(parent fyne.Window, lines []string) {
	if parent == nil || len(lines) == 0 {
		return
	}
	body := widget.NewLabel(strings.Join(lines, "\n\n"))
	body.Wrapping = fyne.TextWrapWord
	content := container.NewVScroll(body)
	content.SetMinSize(fyne.NewSize(460, 120))
	dialog.ShowCustom(locale.T("Servers now connect directly"), locale.T("OK"), content, parent)
}
