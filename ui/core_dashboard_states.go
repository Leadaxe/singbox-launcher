// File core_dashboard_states.go — секция Saved states дашборда: список, смена
// состояния, сохранение копии.
package ui

import (
	"fmt"
	"os"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
)

// createStateBlock — строка «Saved states»: dropdown со
// списком именованных состояний (`bin/wizard_states/<id>.json`): переключение
// и сохранение копии текущего. Rename / delete — внутри Configurator.
func (tab *CoreDashboardTab) createStateBlock() fyne.CanvasObject {
	tab.stateSelect = widget.NewSelect(nil, nil)
	tab.stateSelect.PlaceHolder = locale.T("Switch state…")
	tab.stateSelect.OnChanged = func(selectedID string) {
		// The first option is "● Current (active)" — a safe no-op anchor so a
		// stray tap on the top of the list never switches away from the live
		// state. Empty / current selection does nothing.
		if selectedID == "" || selectedID == locale.T("● Current (active)") {
			return
		}
		if tab.controller == nil || tab.controller.FileService == nil {
			return
		}
		if selectedID == locale.T("Save current…") {
			// Копия под своим именем; живое состояние остаётся прежним.
			tab.selectCurrentStateSilently()
			tab.promptSaveCurrentStateAs(func() {})
			return
		}
		// Preserve current state.json before overwriting. If there is no
		// current state (cold install / freshly cleared) — нечего терять,
		// просто переключаемся. Иначе показываем 3-кнопочный модал.
		statePath := platform.GetWizardStatePath(tab.controller.FileService.Layout.Data)
		if _, err := os.Stat(statePath); os.IsNotExist(err) {
			tab.performStateSwitch(selectedID)
			return
		}
		tab.confirmStateSwitch(selectedID)
	}
	tab.stateRow = fynewidget.NewSettingsRow(locale.T("Saved states"), "", fynewidget.FitSelect(tab.stateSelect))
	tab.refreshStateSelector()
	return tab.stateRow
}

// refreshStateSelector перечитывает `bin/wizard_states/` и обновляет options
// dropdown'а. Текущая state.json не входит в список — она и есть «куда
// мы сейчас попали»; селектор показывает чем её заменить. Selected сбрасывается
// в plareholder, чтобы повторный выбор того же ID мог сработать.
func (tab *CoreDashboardTab) refreshStateSelector() {
	if tab.stateSelect == nil || tab.controller == nil || tab.controller.FileService == nil {
		return
	}
	dir := platform.GetWizardStatesDir(tab.controller.FileService.Layout.Data)
	entries, err := os.ReadDir(dir)
	if err != nil {
		tab.stateSelect.Options = nil
		tab.stateSelect.Refresh()
		return
	}
	// First option is the live state, as a safe anchor (see OnChanged). The
	// active state.json itself is not a switch target — it's "where we are now".
	currentLabel := locale.T("● Current (active)")
	options := []string{currentLabel}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		// Пропускаем только активный state.json — нет смысла «переключаться
		// на себя». Все остальные .json — пользовательские «Save As»,
		// показываем в dropdown'е.
		if name == "state.json" {
			continue
		}
		options = append(options, strings.TrimSuffix(name, ".json"))
	}
	note := ""
	if n := len(options) - 1; n > 0 {
		note = locale.Tf("%d saved", n)
	}
	tab.stateRow.SetNote(note)
	if tab.hasState() {
		options = append(options, locale.T("Save current…"))
	}
	if sameStrings(tab.stateSelect.Options, options) && tab.stateSelect.Selected == currentLabel {
		return
	}
	tab.stateSelect.Options = options
	// Show "● Current (active)" as the selected value (not the placeholder), so
	// the control always reflects that we are on the live state.
	tab.selectCurrentStateSilently()
	tab.stateSelect.Refresh()
}

// selectCurrentStateSilently выставляет в dropdown'е пункт «● Текущее» как
// выбранный, не дёргая OnChanged. Выбор «текущее» и так no-op, но silent-set
// избавляет от лишней попытки switch'а во время refresh / на Cancel модала.
func (tab *CoreDashboardTab) selectCurrentStateSilently() {
	if tab.stateSelect == nil {
		return
	}
	saved := tab.stateSelect.OnChanged
	tab.stateSelect.OnChanged = nil
	tab.stateSelect.SetSelected(locale.T("● Current (active)"))
	tab.stateSelect.OnChanged = saved
}

// performStateSwitch — рабочая лошадка: делает <id>.json текущим состоянием
// (core.SwitchToSavedState), рефрешит селектор и статусы. Раньше эта
// логика жила inline в OnChanged — выделена чтобы переиспользовать после
// «save current and switch» / «discard and switch» flow'ов.
func (tab *CoreDashboardTab) performStateSwitch(selectedID string) {
	if err := tab.controller.SwitchToSavedState(selectedID); err != nil {
		debuglog.WarnLog("CoreDashboard: SwitchToSavedState(%q): %v", selectedID, err)
		if tab.controller != nil && tab.controller.UIService != nil && tab.controller.UIService.MainWindow != nil {
			dialogs.ShowError(tab.controller.UIService.MainWindow, err)
		}
		return
	}
	tab.refreshStateSelector()
	if tab.controller.UIService != nil {
		if tab.controller.UIService.UpdateConfigStatusFunc != nil {
			tab.controller.UIService.UpdateConfigStatusFunc()
		}
		if tab.controller.UIService.UpdateCoreStatusFunc != nil {
			tab.controller.UIService.UpdateCoreStatusFunc()
		}
	}
}

// confirmStateSwitch — 3-кнопочный модал перед перезаписью state.json
// именованным state'ом:
//
//	[Save current] — открывает name-input dialog, копирует state.json в
//	                 <name>.json, потом switch.
//	[Discard]      — switch напрямую (текущее состояние теряется).
//	[Cancel]       — закрывает модал, сбрасывает выбор в dropdown'е.
//
// Закрытие через ESC / dismiss-text эквивалентно Cancel.
//
// SPEC: добавлено после инцидента когда юзер случайно загрузил `base.json`
// из главного экрана и потерял несохранённые preset-rules.
func (tab *CoreDashboardTab) confirmStateSwitch(targetID string) {
	if tab.controller == nil || tab.controller.UIService == nil || tab.controller.UIService.MainWindow == nil {
		// Нет окна — fallback на старое поведение (без модала).
		tab.performStateSwitch(targetID)
		return
	}
	win := tab.controller.UIService.MainWindow

	body := widget.NewLabel(locale.Tf("Switching will overwrite the current state.json with \"%s\". Save the current state under a new name first, or discard it?", targetID))
	body.Wrapping = fyne.TextWrapWord

	var dlg dialog.Dialog
	// «Не сохранять и переключить» — оригинальное поведение.
	discardBtn := widget.NewButton(locale.T("Discard"), func() {
		if dlg != nil {
			dlg.Hide()
		}
		tab.performStateSwitch(targetID)
	})
	// «Сохранить текущее → переключить»: подцепляем secondary dialog.
	saveBtn := widget.NewButton(locale.T("Save current…"), func() {
		if dlg != nil {
			dlg.Hide()
		}
		tab.promptSaveCurrentStateAs(func() {
			tab.performStateSwitch(targetID)
		})
	})
	saveBtn.Importance = widget.HighImportance

	buttons := container.NewHBox(layout.NewSpacer(), discardBtn, saveBtn)
	dlg = dialogs.NewCustom(
		locale.T("Save current state?"),
		body,
		buttons,
		locale.T("Cancel"),
		win,
	)
	dlg.SetOnClosed(func() {
		// Кнопки сами вызывают dlg.Hide() — на Cancel/ESC возвращаем dropdown
		// на «● Текущее», чтобы он не показывал «выбран X» при не-сработавшем
		// switch'е и всегда отражал, что мы на живом state. После
		// performStateSwitch refreshStateSelector сделает то же самое.
		tab.selectCurrentStateSilently()
	})
	dlg.Show()
}

// promptSaveCurrentStateAs — диалог ввода имени для save-as копии
// текущего state.json в `bin/wizard_states/<id>.json`. На успех вызывает
// `then()` (обычно — переключение на новый state).
//
// Reuse semantic ShowSaveStateDialog'а из визарда (валидация ID,
// предупреждение о существующем имени), но не зависит от
// WizardPresenter — диалог рисуется поверх main window'а.
func (tab *CoreDashboardTab) promptSaveCurrentStateAs(then func()) {
	if tab.controller == nil || tab.controller.UIService == nil || tab.controller.UIService.MainWindow == nil || tab.controller.FileService == nil {
		return
	}
	win := tab.controller.UIService.MainWindow

	idEntry := widget.NewEntry()
	idEntry.SetPlaceHolder(locale.T("my-vpn-profile"))

	warning := widget.NewLabel("")
	warning.Hide()

	idEntry.OnChanged = func(text string) {
		t := strings.TrimSpace(text)
		if t == "" {
			warning.Hide()
			return
		}
		if err := state.ValidateStateID(t); err != nil {
			warning.SetText(err.Error())
			warning.Show()
			return
		}
		if tab.controller.SavedStateExists(t) {
			warning.SetText(locale.Tf("%s already exists — it will be overwritten", t+".json"))
			warning.Show()
			return
		}
		warning.Hide()
	}

	var dlg dialog.Dialog
	saveBtn := widget.NewButton(locale.T("Save"), func() {
		id := strings.TrimSpace(idEntry.Text)
		if id == "" {
			dialog.ShowError(fmt.Errorf("%s", locale.T("Name cannot be empty")), win)
			return
		}
		if err := tab.controller.SaveCurrentStateAs(id); err != nil {
			dialog.ShowError(err, win)
			return
		}
		if dlg != nil {
			dlg.Hide()
		}
		// Refresh dropdown сразу — новый файл должен появиться, даже если
		// then() не вызовет refresh'а (для defensive).
		tab.refreshStateSelector()
		then()
	})
	saveBtn.Importance = widget.HighImportance

	body := container.NewVBox(
		widget.NewLabel(locale.T("Name (letters, digits, - and _ only):")),
		idEntry,
		warning,
	)
	buttons := container.NewHBox(layout.NewSpacer(), saveBtn)
	dlg = dialogs.NewCustom(
		locale.T("Save current state as…"),
		body,
		buttons,
		locale.T("Cancel"),
		win,
	)
	dlg.SetOnClosed(func() {
		// Cancel в этом sub-dialog'е = передумали сохранять и передумали
		// переключаться: выбранным остаётся текущее.
		tab.selectCurrentStateSilently()
	})
	dlg.Resize(fyne.NewSize(380, 180))
	dlg.Show()
	idEntry.FocusGained()
}
