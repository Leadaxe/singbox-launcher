// Package outbounds_configurator provides reusable UI for configuring outbounds in the wizard:
// list of all outbounds (global + per-source) with Edit/Delete/Add.
//
// SPEC 117: все операции пакета выполняются на canonical-модели
// (model.GlobalOutbounds); каждая мутация
// завершается model.BumpRevision(). Legacy-проекция ParserConfig не
// читается и не пишется.
package outbounds_configurator

import (
	"errors"
	"reflect"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"

	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	outboundEnableTooltipText = "Include this direction in the config. A switched-off direction keeps its settings but is not built and cannot be picked as a rule target."
)

// OutboundEditPresenter is used to register the Edit/Add window with the wizard overlay (single instance, focus redirect).
type OutboundEditPresenter interface {
	OpenOutboundEditWindow() fyne.Window
	SetOutboundEditWindow(fyne.Window)
	ClearOutboundEditWindow()
	UpdateChildOverlay()
	Model() *wizardmodels.WizardModel
	// EditCount растёт с каждой правкой Конфигуратора, и той, что ревизию модели не
	// меняет: правила, DNS, выход по умолчанию.
	EditCount() uint64
}

// NewConfiguratorContent builds a reusable outbounds configurator content for embedding into tabs.
// Направления берутся из canonical-модели (editPresenter.Model().GlobalOutbounds), её же мутируют все операции.
// onApply is called after each mutation (Edit/Add/Delete/drag) so the caller can invalidate caches and sync UI.
// editPresenter is required (Model() supplies the canonical model); when set, the Edit/Add window is registered for overlay.
// The returned refresh function rebuilds the list from the current model (call after outbounds change outside the list, e.g. Sources → Edit).
func NewConfiguratorContent(parent fyne.Window, editPresenter OutboundEditPresenter, onApply func()) (fyne.CanvasObject, func()) {
	listContent := container.NewVBox()
	var selection fynewidget.RowSelection

	var refreshList func()
	// Сервер свёрнутой папки в отборе виден только по собранному пулу узлов.
	// Собирается в фоне и один раз на состав источников.
	poolFor := -1
	needPool := func(model *wizardmodels.WizardModel) {
		if model.NodePool != nil || poolFor == model.NodePoolGeneration || !wizardbusiness.HasFolded(model) {
			return
		}
		in, err := wizardbusiness.SnapshotNodePool(model)
		if err != nil {
			return
		}
		poolFor = model.NodePoolGeneration
		go func() {
			built := in.Build()
			fyne.Do(func() {
				if model == editPresenter.Model() && built.Apply(model) {
					refreshList()
				}
			})
		}()
	}
	// Направления без серверов видны только по собранному составу групп: он
	// считается в фоне, по одному разу на правку.
	var (
		empty      map[string]config.DirectionIssue
		emptyModel *wizardmodels.WizardModel
		emptyRev   uint64
		emptyEdits uint64
		emptyBusy  bool
	)
	needEmpty := func(model *wizardmodels.WizardModel) {
		if emptyModel != model {
			empty = nil
		}
		if emptyBusy || (emptyModel == model && emptyRev == model.Revision && emptyEdits == editPresenter.EditCount()) {
			return
		}
		emptyBusy, emptyModel, emptyRev, emptyEdits = true, model, model.Revision, editPresenter.EditCount()
		snapshot := model.Snapshot()
		go func() {
			found := wizardbusiness.EmptyDirectionIssues(snapshot)
			fyne.Do(func() {
				emptyBusy = false
				now := editPresenter.Model()
				if now == nil {
					return
				}
				same := now == model
				changed := same && !reflect.DeepEqual(found, empty)
				if same {
					empty = found
				}
				// Модель сменилась, пока считали, — список попросит новый счёт.
				if changed || !same || now.Revision != emptyRev || editPresenter.EditCount() != emptyEdits {
					refreshList()
				}
			})
		}()
	}
	refreshList = func() {
		model := editPresenter.Model()
		if model == nil {
			listContent.Objects = nil
			listContent.Refresh()
			return
		}
		// SPEC 058-R-N: re-sync на каждый refresh — после любой мутации
		// (Restore missing / Add / Edit / Del / preset toggle) приводит
		// state в правильный shape: новые outbounds получают expected
		// preset update patches; orphan entries дропаются. Idempotent.
		wizardbusiness.SyncPresetDirections(model)
		rows := collectRowsForUI(model)
		needPool(model)
		needEmpty(model)
		issues := stateedit.AddEmptyIssues(wizardbusiness.ModelDirectionIssues(model), empty)
		items := make([]fyne.CanvasObject, 0, len(rows))

		// SPEC 109: перетаскивание вместо ↑/↓ — тот же механизм, что на
		// Rules и DNS. Порядок Направлений для КОНФИГА не значим (генератор
		// сортирует топологически по addOutbounds), но он определяет, что
		// форма предложит в addOutbounds: только записи выше текущей.
		dragGroup := fynewidget.NewDragReorderGroup(func(from, to int) {
			model := editPresenter.Model()
			if model == nil {
				return
			}
			outs := model.GlobalOutbounds
			if from < 0 || from >= len(outs) || to < 0 || to >= len(outs) || from == to {
				return
			}
			moved := outs[from]
			rest := append(outs[:from:from], outs[from+1:]...)
			out := make([]config.Direction, 0, len(outs))
			out = append(out, rest[:to]...)
			out = append(out, moved)
			out = append(out, rest[to:]...)
			model.GlobalOutbounds = out
			model.BumpRevision()
			refreshList()
			if onApply != nil {
				onApply()
			}
		})

		// SPEC 108: заголовки секций убраны вместе со строками групп
		// подписок — в списке остались только Направления, и делить его
		// больше не на что.
		for rowIdx, r := range rows {
			r := r
			rowIdx := rowIdx

			// Для ссылочных записей (ref != "") имя, тип и Auto живут в
			// шаблоне/пресете, в state лежит тонкая оболочка — берём
			// merged-тело, как это делает редактор. Иначе `proxy-out` с
			// auto{} в шаблоне в списке выглядел бы обычным селектором.
			shown := *r.Outbound
			if r.Outbound.Ref != "" {
				if merged := wizardbusiness.ResolveMergedOutbound(editPresenter.Model(), r.Outbound.Tag); merged != nil {
					shown = *merged
				}
			}
			// Строка начинается с тега — единственного имени Направления
			// (контракт 0.9.0). Прежде здесь стояло «имя (тег)», и одна и
			// та же запись читалась в списке одним именем, а в выпадашке
			// целей правил — другим.
			name := strings.ToValidUTF8(shown.DisplayName(), "")
			row := fynewidget.NewListRow()
			row.Off = r.Outbound.Disabled
			icon := icons.Switch
			var details fynewidget.RowDetails
			// Тип показываем только у самостоятельных urltest-групп шаблона:
			// у Направления он всегда selector, и писать это в каждой
			// строке — шум.
			if shown.Type == "urltest" {
				icon = icons.Auto
				details.Data(shown.Type)
			}
			if shown.Auto != nil {
				details.Words(locale.T("Auto"))
			}
			row.ToolTip = name
			switch {
			case r.IsPreset:
				details.Words(locale.T("from the library"))
				details.Data(r.PresetLabel)
				row.ToolTip += " — " + r.PresetLabel
			case r.IsTemplate:
				details.Words(locale.T("from the template"))
			}
			if r.HasUserPatch && (r.IsTemplate || r.IsPreset) {
				details.Words(locale.T("changed by you"))
			}
			if r.IsRequired {
				row.ToolTip += "\n" + locale.T("Required by the template: it cannot be deleted.")
			}
			if list := issues[r.Outbound.Tag]; len(list) > 0 {
				texts := make([]string, 0, len(list))
				for _, issue := range list {
					texts = append(texts, issue.Text(true))
				}
				full := strings.Join(texts, "\n")
				short := locale.T("1 warning")
				if len(list) > 1 {
					short = locale.Plural("%d warnings", len(list))
				}
				details.Part(fynewidget.RowPart{Text: short, Color: theme.ColorNameWarning, ToolTip: full,
					Tapped: func() { dialog.ShowInformation(name, full, parent) }})
				row.ToolTip += "\n" + full
			}
			// Сведение, а не сбой: цвет обычный. Живёт, пока жив отчёт сборки.
			if n, texts := config.LeftOutOfDirection(model.MachineID, r.Outbound.Tag); n > 0 {
				full := strings.Join(texts, "\n")
				details.Part(fynewidget.RowPart{Text: locale.Tf("left out: %d", n), ToolTip: full,
					Tapped: func() { dialog.ShowInformation(name, full, parent) }})
				row.ToolTip += "\n" + full
			}
			row.SetName(icon, name, "")
			row.SetDetails(details...)

			// SPEC 057-R-N + SPEC 109: preset rows — natural slice members с
			// ref. Перетаскивание двигает элемент слайса целиком, поэтому
			// preset binding (ref + updates) переезжает вместе с телом.
			// Edit button — доступен для всех rows включая preset/required.
			// Для preset: scope locked, Ref/Updates preserved (sync-managed
			// metadata, не должны wipe'нуться юзерским body edit).
			editDirection := func() {
				rowsNow := collectRowsForUI(editPresenter.Model())
				if rowIdx >= len(rowsNow) {
					return
				}
				r2 := rowsNow[rowIdx]
				tagsForAdd := tagsAbove(rowsNow, rowIdx)
				ShowEditDialog(parent, editPresenter, r2.Outbound, r2.IsGlobal, r2.SourceIndex, tagsForAdd, func(updated *config.Direction, scopeKind string, sourceIndex int) {
					model := editPresenter.Model()
					if model == nil {
						return
					}
					// SPEC 118 W5: локальных Направлений источника больше нет —
					// Направление всегда глобальное, и scope выбирать не из
					// чего. Осталась одна ветка: правка тела на месте.
					{
						// In-place body update. SPEC 058-R-N: для referenced
						// entries Edit dialog (Phase 4 applyEditedConfig) уже
						// вычислил USER patch и put его в updated.Updates +
						// strip'нул body. Для direct entries — updated имеет
						// full body inline + сохранённые Updates. В обоих
						// случаях просто перезаписываем r2.Outbound = *updated
						// (указатель смотрит в canonical-слайс).
						*r2.Outbound = *updated
					}
					model.BumpRevision()
					refreshList()
					if onApply != nil {
						onApply()
					}
				})
			}

			deleteDirection := func() {
				rowsNow := collectRowsForUI(editPresenter.Model())
				if rowIdx >= len(rowsNow) || rowsNow[rowIdx].IsPreset || rowsNow[rowIdx].IsRequired {
					return
				}
				r2 := rowsNow[rowIdx]
				model := editPresenter.Model()
				if model == nil || !r2.IsGlobal || r2.IndexInSlice < 0 || r2.IndexInSlice >= len(model.GlobalOutbounds) {
					return
				}
				// SPEC 203: подтверждение с перечнем задетого и одной целью
				// замены — как в L×Box.
				deletedTag := model.GlobalOutbounds[r2.IndexInSlice].Tag
				showDeleteDirectionDialog(parent, model, deletedTag, func(target string) {
					wizardbusiness.DeleteDirection(model, deletedTag, target)
					model.BumpRevision()
					refreshList()
					if onApply != nil {
						onApply()
					}
				})
			}

			// Reset — снять правку пользователя у записи шаблона или пресета
			// (SPEC 058-R-N): тело возвращается к их живым умолчаниям. Кнопки
			// нет, пока снимать нечего.
			resetDirection := func() {
				rowsNow := collectRowsForUI(editPresenter.Model())
				if rowIdx >= len(rowsNow) {
					return
				}
				model := editPresenter.Model()
				if !resetUserPatch(model, rowsNow[rowIdx]) {
					return
				}
				model.BumpRevision()
				refreshList()
				if onApply != nil {
					onApply()
				}
			}

			// Reset — у любой записи шаблона или пресета с правкой пользователя;
			// Delete нет у обязательных и у записей пресета.
			locked := r.IsPreset || r.IsRequired
			reset := row.AddAction("", theme.ViewRefreshIcon(), locale.T("Reset — clear your changes, revert to defaults"), resetDirection)
			reset.MenuText = locale.TN(1, "Reset")
			reset.Unavailable = !canReset(r)
			row.AddAction("", theme.DocumentCreateIcon(), locale.T("Edit"), editDirection)
			row.AddAction("", theme.DeleteIcon(), locale.T("Delete"), deleteDirection).Unavailable = locked

			// SPEC 104: выключение Направления — свойство записи, а не
			// форма: выключенное не материализуется и не предлагается целью
			// правил, но остаётся в списке со всеми настройками.
			// Служебные группы подписок (isLocal) не выключаются — их
			// жизненным циклом управляет сама подписка.
			if r.IsGlobal {
				// Состояние — полем, а не SetChecked: тот зовёт OnChanged, тот
				// перестраивает список, и главный поток уходит в бесконечную
				// рекурсию (окно замирает).
				enable := fynewidget.NewSwitch(nil)
				enable.Checked = !r.Outbound.Disabled
				enable.OnChanged = func(on bool) {
					model := editPresenter.Model()
					if model == nil {
						return
					}
					rowsNow := collectRowsForUI(model)
					if rowIdx >= len(rowsNow) {
						return
					}
					idx := rowsNow[rowIdx].IndexInSlice
					if idx < 0 || idx >= len(model.GlobalOutbounds) {
						return
					}
					if model.GlobalOutbounds[idx].Disabled == !on {
						return // значение уже такое — перестраивать нечего
					}
					if on {
						refusal := wizardbusiness.SwitchOnRefusal(model, func(after *wizardmodels.WizardModel) {
							after.GlobalOutbounds[idx].Disabled = false
						})
						if refusal != "" {
							enable.Checked = false // SetChecked позвал бы этот же обработчик
							enable.Refresh()
							dialog.ShowError(errors.New(refusal), parent)
							return
						}
					}
					foldNotice := wizardbusiness.WatchFolds(model)
					model.GlobalOutbounds[idx].Disabled = !on
					model.BumpRevision()
					refreshList()
					if onApply != nil {
						onApply()
					}
					if text := foldNotice(model); text != "" {
						dialog.ShowInformation(locale.T("Warning"), text, parent)
					}
				}
				enable.SetToolTip(locale.T(outboundEnableTooltipText))
				row.AddAlways(enable)
			}

			grip := fynewidget.NewDragHandle(dragGroup, rowIdx, nil)
			grip.SetToolTip(locale.T("Drag to reorder"))
			row.SetGrip(grip)
			selection.Add(row, r.Outbound.Tag)
			// Регистрируем КАЖДУЮ строку, а не только перетаскиваемую:
			// вычисление точки вставки просматривает полосы всех строк.
			dragGroup.Register(rowIdx, row)
			items = append(items, row)
		}
		listContent.RemoveAll()
		listContent.Add(fynewidget.NewSettingsBlock("", items...))
	}

	refreshList()

	addBtn := widget.NewButtonWithIcon(locale.T("Add"), theme.ContentAddIcon(), func() {
		model := editPresenter.Model()
		if model == nil {
			return
		}
		existingTags := collectAllTags(model)
		ShowEditDialog(parent, editPresenter, nil, true, -1, existingTags, func(updated *config.Direction, scopeKind string, sourceIndex int) {
			model := editPresenter.Model()
			if model == nil {
				return
			}
			// Направление всегда глобальное (SPEC 118 W5).
			model.GlobalOutbounds = append(model.GlobalOutbounds, *updated)
			model.BumpRevision()
			refreshList()
			if onApply != nil {
				onApply()
			}
		})
	})

	// SPEC 057-R-N: Restore missing template outbounds — recovery для случая,
	// когда юзер случайно удалил template-defined entries (auto-proxy-out,
	// vpn ①, vpn ② и т.п.). Walk template.parser_config.outbounds; для
	// каждого tag'а не в current state — append в конец. Required outbound'ы
	// (proxy-out) restore'нутся первыми если отсутствуют.
	// Note: direct-out не в template.parser_config — это sing-box built-in
	// (если нужен — добавится через Add).
	// ttwidget.Button нативно поддерживает SetToolTip (в отличие от
	// fynewidget.HoverForwardButton, который только wraps standard widget.Button).
	// Кнопка standalone (вне row) — hover forwarding не нужен.
	restoreBtn := ttwidget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		model := editPresenter.Model()
		if model == nil {
			return
		}
		// SPEC 058-R-N: запись — ссылка (тег и ref), тело живёт в шаблоне.
		auto := map[string]bool{}
		for _, d := range templateGlobalOutbounds(model) {
			auto[d.Tag] = auto[d.Tag] || d.Auto != nil
		}
		// То, чьё имя автовыбора занято, остаётся удалённым, остальные возвращаются.
		var back []config.Direction
		var left []string
		for _, d := range stateedit.MissingTemplateDirections(model.GlobalOutbounds, templateGlobalOutbounds(model)) {
			if text := wizardbusiness.AutoTakenText(model, d.Tag, ""); auto[d.Tag] && text != "" {
				left = append(left, text)
				continue
			}
			back = append(back, d)
		}
		if len(back) > 0 {
			model.GlobalOutbounds = append(model.GlobalOutbounds, back...)
			model.BumpRevision()
			refreshList()
			if onApply != nil {
				onApply()
			}
		}
		if len(left) > 0 {
			dialog.ShowInformation(locale.T("Warning"), locale.T("Not brought back:")+"\n"+strings.Join(left, "\n"), parent)
		}
	})
	restoreBtn.Importance = widget.LowImportance
	restoreBtn.SetToolTip(locale.T("Restore template-defined outbounds that were deleted (e.g. auto-proxy-out, vpn ①, vpn ②). Existing entries unchanged."))

	// Без вложенного Scroll: список групп короткий, а собственный скролл,
	// растянувшись на всю высоту, вмещал все строки и молча съедал колесо
	// мыши (Fyne не пробрасывает wheel наружу из Scroll, которому некуда
	// скроллить) — над списком образовывалась мёртвая зона. Список живёт в
	// общем скролле вкладки Outbounds.
	rightTopButtons := container.NewHBox(restoreBtn, addBtn)
	top := container.NewBorder(nil, nil, nil, rightTopButtons, fynewidget.NewNote(locale.T("Directions")))
	return container.NewBorder(
		top,
		nil,
		nil, components.NewScrollGutter(),
		listContent,
	), refreshList
}
