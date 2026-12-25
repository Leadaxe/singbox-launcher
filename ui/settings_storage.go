package ui

import (
	"image/color"
	"path/filepath"
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// buildStorageSection — раздел Storage вкладки Settings (SPEC 135 §4.1): где
// лежат программа, данные, логи, какое ядро и какой шаблон выбраны.
//
// Значение стоит под именем: пути длинные и переносятся где угодно. Их можно
// выделить и скопировать по частям; целиком блок копирует Copy paths.
//
// Второе значение — refresh: перечитывает блок (ядро меняется после
// скачивания, версия ядра становится известна после первой проверки).
// Зовётся при выборе вкладки Settings, фоновых опросов нет.
func buildStorageSection(ac *core.AppController) (fyne.CanvasObject, func()) {
	// Текущий блок — открывающие кнопки читают пути отсюда, а не из
	// замыкания на момент постройки.
	var info paths.PathsInfo

	openBtn := func(dir func() string) fyne.CanvasObject {
		btn := ttwidget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() {
			d := dir()
			if d == "" {
				return
			}
			if err := platform.OpenFolder(d); err != nil {
				debuglog.ErrorLog("settings.storage: open folder %s: %v", d, err)
				dialogs.ShowError(ac.UIService.MainWindow, err)
			}
		})
		btn.SetToolTip(locale.T("Open folder"))
		return btn
	}
	row := func(name string, btn fyne.CanvasObject) *fynewidget.SettingsRow {
		r := fynewidget.NewSettingsRow(name, "", btn)
		r.Note.Wrapping = fyne.TextWrapBreak
		r.Note.Selectable = true
		return r
	}
	modeRow := row(locale.T("Mode"), nil)
	appRow := row(locale.T("Program"), openBtn(func() string { return string(info.Layout.App) }))
	dataRow := row(locale.T("Data"), openBtn(func() string { return string(info.Layout.Data) }))
	logsRow := row(locale.T("Logs"), openBtn(func() string { return string(info.Layout.Logs) }))
	coreRow := row(locale.T("Core"), openBtn(func() string {
		if info.CorePath == "" {
			return ""
		}
		return filepath.Dir(info.CorePath)
	}))
	tmplRow := row(locale.T("Template"), nil)
	rows := []fyne.CanvasObject{modeRow, appRow, dataRow, logsRow, coreRow, tmplRow}
	var wintunRow *fynewidget.SettingsRow
	if runtime.GOOS == "windows" {
		wintunRow = row("wintun", nil) // l10n-exempt: product name
		rows = append(rows, wintunRow)
	}

	orUnknown := func(s string) string {
		if s == "" {
			return locale.T("unknown")
		}
		return s
	}
	render := func() {
		modeRow.SetNote(storageModeText(info.Layout))
		appRow.SetNote(string(info.Layout.App))
		dataRow.SetNote(string(info.Layout.Data))
		logsRow.SetNote(string(info.Layout.Logs))

		meta := locale.Tf("Version: %s, source: %s", orUnknown(info.CoreVersion), orUnknown(info.CoreSource))
		if info.CoreSource == "" {
			meta = locale.T("Not found: the core will be downloaded to this path")
		}
		if info.ShadowedCore != "" {
			meta += "\n" + locale.Tf("Shadows: %s", info.ShadowedCore)
		}
		coreRow.SetNote(info.CorePath + "\n" + meta)

		source := locale.Tf("Source: %s", info.TemplateSource)
		if info.TemplateSource == "" {
			source = locale.T("Not found: the template will be downloaded to this path")
		}
		tmplRow.SetNote(info.TemplatePath + "\n" + source)

		if wintunRow != nil {
			state := locale.T("not found")
			if info.WintunFound {
				state = locale.T("found")
			}
			wintunRow.SetNote(info.WintunPath + " (" + state + ")")
		}
	}

	// Остаток прошлого переезда (storage_leftover): что переключатель
	// Portable не смог стереть. Строка видна, пока путь существует.
	leftoverVal := widget.NewLabel("")
	leftoverVal.Wrapping = fyne.TextWrapBreak
	leftoverVal.Importance = widget.WarningImportance
	leftover := fynewidget.SettingsContent(leftoverVal)
	leftover.Hide()
	renderLeftover := func() {
		p := ac.StorageLeftover()
		if p == "" {
			leftover.Hide()
			return
		}
		leftoverVal.SetText(locale.Tf("Left over from the move: %s", p))
		leftover.Show()
	}

	// Место этапов 8–9 SPEC 135 под таблицей путей: чекбокс Portable (§4.2)
	// и кнопка «Remove all data…» (§4.3).
	extra := []fyne.CanvasObject{leftover}
	refreshPortable := func() {}
	if core.PortableToggleAvailable() {
		var portable fyne.CanvasObject
		portable, refreshPortable = buildPortableToggle(ac)
		extra = append(extra, portable)
	}
	extra = append(extra, fynewidget.SettingsContent(buildPurgeButton(ac)))

	// Версия ядра — только из сессионного кэша контроллера. Если её ещё
	// никто не спрашивал, спрашиваем один раз в фоне: результат кэшируется,
	// и следующие вызовы бинарь уже не запускают.
	refresh := func() {
		refreshPortable()
		renderLeftover()
		info = ac.PathsInfo()
		render()
		if info.CoreVersion != "" || info.CoreSource == "" {
			return
		}
		go func() {
			if _, err := ac.GetInstalledCoreVersion(); err != nil {
				return
			}
			fyne.Do(func() {
				info = ac.PathsInfo()
				render()
			})
		}()
	}
	refresh()

	copyBtn := widget.NewButtonWithIcon(locale.T("Copy paths"), theme.ContentCopyIcon(), func() {
		ac.UIService.Application.Clipboard().SetContent(ac.PathsInfo().Text())
		dialogs.ShowAutoHideInfo(ac.UIService.Application, ac.UIService.MainWindow,
			locale.T("Paths copied"), locale.T("Data, logs, core and template paths copied. Paste them into the bug report."))
	})

	head := fynewidget.SettingsContent(fynewidget.NewNote(
		locale.T("Where the launcher keeps its files. Attach “Copy paths” to bug reports.")))
	all := append([]fyne.CanvasObject{head}, rows...)
	all = append(all, fynewidget.SettingsContent(container.NewHBox(copyBtn)))
	return fynewidget.NewSettingsBlock(locale.T("Storage"), append(all, extra...)...), refresh
}

// storageModeText — строка Mode: режим раскладки, для Env — какие
// переменные окружения сработали, и пометка portable.txt, лежащего в
// непишущейся папке программы (SPEC 139 §7).
func storageModeText(l paths.Layout) string {
	var s string
	var notes []string
	switch l.Mode {
	case paths.ModePortable:
		s = locale.T("Portable")
	case paths.ModeLegacy:
		s = locale.T("Legacy")
	case paths.ModeSystem:
		s = locale.T("System")
	case paths.ModeEnv:
		s = locale.T("Environment")
		notes = append(notes, l.EnvSource...)
	default:
		s = string(l.Mode)
	}
	if l.MarkerIgnored {
		notes = append(notes, locale.T("portable.txt ignored"))
	}
	if len(notes) > 0 {
		s += " (" + strings.Join(notes, ", ") + ")"
	}
	return s
}

// buildPortableToggle — чекбокс Portable раздела Storage (SPEC 135 §4.2) и
// серая строка под ним: куда уедут данные или почему переключать нельзя.
//
// Клик не меняет режим сам: чекбокс сразу возвращается в прежнее состояние,
// а переезд идёт только после подтверждения и заканчивается перезапуском —
// раскладка считается один раз при старте. Второе значение — refresh,
// зовётся вместе с остальными строками Storage при выборе вкладки.
func buildPortableToggle(ac *core.AppController) (fyne.CanvasObject, func()) {
	check := fynewidget.NewSwitch(nil)
	row := fynewidget.NewSettingsRow(locale.T("Portable mode (keep data next to the program)"), "", check)
	row.Note.Wrapping = fyne.TextWrapBreak

	var onChanged func(bool)
	setChecked := func(v bool) {
		check.OnChanged = nil
		check.SetChecked(v)
		check.OnChanged = onChanged
	}

	refresh := func() {
		checked, enabled, reason := ac.PortableToggleState()
		setChecked(checked)
		if !enabled {
			check.Disable()
			row.SetNote(reason)
			return
		}
		check.Enable()
		to, err := ac.PortableSwitchTarget(!checked)
		if err != nil {
			debuglog.WarnLog("settings.storage: portable target: %v", err)
			row.SetNote(err.Error())
			return
		}
		row.SetNote(locale.Tf("Switching moves the data to: %s", to))
	}

	onChanged = func(on bool) {
		setChecked(!on)
		confirmPortableSwitch(ac, on, refresh)
	}
	check.OnChanged = onChanged
	refresh()

	return row, refresh
}

// confirmPortableSwitch — подтверждение «откуда → куда» и переезд в фоне под
// модальным прогрессом (он же не даёт нажать Start в окне; трей и Debug API
// останавливает флаг переезда в контроллере). Перезапуск делает сам
// SwitchPortable сразу после переезда.
func confirmPortableSwitch(ac *core.AppController, on bool, refresh func()) {
	win := ac.UIService.MainWindow
	from := ac.FileService.Layout.Data.Bin()
	to, err := ac.PortableSwitchTarget(on)
	if err != nil {
		dialogs.ShowError(win, err)
		return
	}
	confirm := dialog.NewConfirm(
		locale.T("Move launcher data"),
		locale.Tf("Data will be moved from:\n%s\nto:\n%s", from, to)+
			"\n\n"+locale.T("The launcher will restart immediately after the move."),
		func(yes bool) {
			if !yes {
				return
			}
			progress := showPortableSwitchProgress(win)
			go func() {
				// Успех перезапускает лаунчер изнутри SwitchPortable (прогресс
				// остаётся до выхода); итог и остаток — в логе и в Storage
				// после перезапуска. Сюда возвращается только ошибка.
				if _, err := ac.SwitchPortable(on); err != nil {
					fyne.Do(func() {
						progress.Hide()
						dialog.ShowError(err, win)
						refresh()
					})
				}
			}()
		}, win)
	confirm.SetConfirmText(locale.T("Yes"))
	confirm.SetDismissText(locale.T("Cancel"))
	confirm.Show()
}

// showPortableSwitchProgress — модальный прогресс на время копирования.
func showPortableSwitchProgress(win fyne.Window) dialog.Dialog {
	label := widget.NewLabel(locale.T("Moving data…"))
	// Wrapping: Label без переноса раздувает диалог по всей строке;
	// ширину задаёт распорка.
	label.Wrapping = fyne.TextWrapWord
	spacer := canvas.NewRectangle(color.Transparent)
	spacer.SetMinSize(fyne.NewSize(280, 1))
	d := dialog.NewCustomWithoutButtons(locale.T("Move launcher data"),
		container.NewVBox(label, widget.NewProgressBarInfinite(), spacer), win)
	d.Show()
	return d
}
