package ui

import (
	"runtime"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	// purgeOldCopyStaysText — источник миграции в защищённой папке программы
	// без прав не удалить (SPEC 139 §6 п. 6), а MigrateLegacyData при
	// следующем старте скопирует его в пустой DataDir снова.
	purgeOldCopyStaysText = "Without administrator rights the old copy in the program folder stays, and on the next start the launcher copies the data from it into the data folder again. To remove it, run the cleanup as administrator."
)

// buildPurgeButton — кнопка «Remove all data…» раздела Storage (SPEC 135
// §4.3). При запущенном ядре кнопка активна, но диалог очистки не
// открывает: просит сначала остановить VPN. План считается в фоне — обход
// DataDir с кэшами и .srs может занять заметное время.
func buildPurgeButton(ac *core.AppController) fyne.CanvasObject {
	var btn *widget.Button
	btn = widget.NewButtonWithIcon(locale.T("Remove all data…"), theme.DeleteIcon(), func() {
		win := ac.UIService.MainWindow
		if ac.CoreRunningOrStarting() {
			dialog.ShowInformation(locale.T("Remove all launcher data"), locale.T("Stop the VPN first"), win)
			return
		}
		btn.Disable()
		go func() {
			plan := ac.PurgePlan()
			hint, hintSurvives := ac.DaemonUninstallHint()
			autostart := ac.AutostartOwned()
			links := ac.LinkRecord() != ""
			fyne.Do(func() {
				btn.Enable()
				showPurgeDialog(ac, plan, hint, hintSurvives, autostart, links)
			})
		}()
	})
	btn.Importance = widget.DangerImportance
	return container.NewHBox(btn)
}

// showPurgeDialog — подтверждение очистки: по строке на элемент плана с
// чекбоксом, путём и размером; Data снять нельзя. На Windows — отдельный
// чекбокс сетевой очистки и, если значение автозапуска указывает на этот
// exe (autostart), чекбокс его удаления (SPEC 139 §8). Без прав
// администратора сетевая очистка и остатки в защищённой папке программы
// сняты и недоступны (SPEC 139 §6 п. 5–6). Если установлена служба демона,
// над кнопками — команда её удаления. daemonSurvives — команда через
// root-owned копию службы (SPEC 136): служба и команда переживают удаление
// данных; иначе команда через ядро лаунчера, и выполнить её надо до
// удаления.
//
// Подписи — Label с переносом рядом с пустым чекбоксом: текст Check не
// переносится и длинным путём раздул бы диалог.
func showPurgeDialog(ac *core.AppController, plan paths.PurgePlan, daemonHint string, daemonSurvives, autostart, links bool) {
	win := ac.UIService.MainWindow
	if len(plan.Items) == 0 && !autostart && !links {
		dialog.ShowInformation(locale.T("Remove all launcher data"), locale.T("Nothing to remove."), win)
		return
	}

	intro := widget.NewLabel(locale.T("The following will be deleted. The program folder itself is not touched — delete it yourself afterwards."))
	intro.Wrapping = fyne.TextWrapWord

	list, listRoot := fynewidget.NewSections()
	checks := make([]*widget.Check, len(plan.Items))
	oldCopyStays := false // источник миграции в защищённой папке пропущен
	for i, it := range plan.Items {
		check := widget.NewCheck("", nil)
		// Системная папка с state.json при portable по умолчанию снята:
		// это могут быть настоящие данные, скрытые маркером.
		check.SetChecked(it.Selected)
		if it.Kind == paths.PurgeData || it.NeedsAdmin {
			check.Disable()
		}
		checks[i] = check

		text := widget.NewLabel(purgeKindText(it.Kind) + ": " + it.Path)
		text.Wrapping = fyne.TextWrapBreak
		lines := container.NewVBox(text, fynewidget.NewNote(locale.Tf("%d files, %s", it.FileCount, paths.FormatBytes(it.Bytes))))
		if len(it.Files) > 0 {
			// Env: удаляется только перечисленное, сам каталог остаётся.
			only := fynewidget.NewLabel(locale.Tf("Only: %s", strings.Join(it.FileNames(), ", ")))
			only.Wrapping = fyne.TextWrapWord
			only.Importance = widget.LowImportance
			lines.Add(only)
		}
		if it.Note != "" {
			note := fynewidget.NewLabel(purgeNoteText(it.Note))
			note.Wrapping = fyne.TextWrapWord
			note.Importance = widget.LowImportance
			lines.Add(note)
		}
		if it.NeedsAdmin {
			lines.Add(needsAdminLabel())
		}
		list.Add(container.NewBorder(nil, nil, container.NewVBox(check), nil, lines))
		if it.NeedsAdmin && it.Note == paths.PurgeNotePreMigrationApp {
			oldCopyStays = true
		}
	}
	if oldCopyStays {
		warn := widget.NewLabel(locale.T(purgeOldCopyStaysText))
		warn.Wrapping = fyne.TextWrapWord
		warn.Importance = widget.WarningImportance
		list.Add(warn)
	}

	var networkCheck, autostartCheck, linksCheck *widget.Check
	if links {
		list.Add(widget.NewSeparator())
		linksCheck = widget.NewCheck("", nil)
		linksCheck.SetChecked(true)
		label := widget.NewLabel(locale.T(openLinksText))
		label.Wrapping = fyne.TextWrapWord
		list.Add(container.NewBorder(nil, nil, container.NewVBox(linksCheck), nil, label))
	}
	if runtime.GOOS == "windows" {
		list.Add(widget.NewSeparator())
		if autostart {
			autostartCheck = widget.NewCheck("", nil)
			autostartCheck.SetChecked(true)
			label := widget.NewLabel(locale.T("Autostart entry (Start with Windows)"))
			label.Wrapping = fyne.TextWrapWord
			list.Add(container.NewBorder(nil, nil, container.NewVBox(autostartCheck), nil, label))
		}
		networkCheck = widget.NewCheck("", nil)
		networkCheck.SetChecked(true)
		label := widget.NewLabel(locale.T("Network cleanup: ghost wintun adapters and orphan firewall rules"))
		label.Wrapping = fyne.TextWrapWord
		lines := container.NewVBox(label)
		if ac.NetworkCleanupNeedsAdmin() {
			networkCheck.SetChecked(false)
			networkCheck.Disable()
			lines.Add(needsAdminLabel())
		}
		list.Add(container.NewBorder(nil, nil, container.NewVBox(networkCheck), nil, lines))
	}

	scroll := container.NewVScroll(listRoot)
	scroll.SetMinSize(fyne.NewSize(520, 240))

	var bottom fyne.CanvasObject
	if daemonHint != "" {
		command := func() (string, error) { return daemonHint, nil }
		// macOS — команда для Terminal, Windows — «Run as administrator»
		// (connection_local_daemon.go).
		row := daemonPurgeRow(ac, win, daemonSurvives, command)
		bottom = container.NewVBox(widget.NewSeparator(),
			container.NewBorder(nil, nil, container.NewVBox(fynewidget.NewIcon(theme.WarningIcon())), nil, row))
	}
	content := container.NewBorder(intro, bottom, nil, nil, scroll)

	confirm := dialog.NewCustomConfirm(locale.T("Remove all launcher data"), locale.T("Delete"), locale.T("Cancel"), content,
		func(yes bool) {
			if !yes {
				return
			}
			for i, check := range checks {
				plan.Items[i].Selected = check.Checked
			}
			network := networkCheck != nil && networkCheck.Checked
			removeAutostart := autostartCheck != nil && autostartCheck.Checked
			removeLinks := linksCheck != nil && linksCheck.Checked
			debuglog.WarnLog("settings.storage: removing launcher data and exiting:\n%s", plan.Text())
			go func() {
				// Успех завершает процесс внутри (os.Exit); ошибка — только до
				// начала удаления.
				if err := ac.ExecutePurgeAndExit(plan, network, removeAutostart, removeLinks); err != nil {
					dialogs.ShowError(win, err)
				}
			}()
		}, win)
	confirm.Resize(fyne.NewSize(600, 460))
	confirm.Show()
}

// needsAdminLabel — пометка пункта очистки, недоступного без прав
// администратора (SPEC 139 §6 п. 5–6).
func needsAdminLabel() *widget.Label {
	l := widget.NewLabel(locale.T("Requires administrator rights"))
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.WarningImportance
	return l
}

// purgeKindText — подпись раздела плана.
func purgeKindText(k paths.PurgeKind) string {
	switch k {
	case paths.PurgeData:
		return locale.T("Data")
	case paths.PurgeLogs:
		return locale.T("Logs")
	case paths.PurgeLeftover:
		return locale.T("Unused data")
	}
	return string(k)
}

// purgeNoteText — локализованное пояснение к лишнему (PurgeItem.Note).
func purgeNoteText(note string) string {
	switch note {
	case paths.PurgeNoteMovedAway:
		return locale.T("Left over from a data move")
	case paths.PurgeNoteUnusedSystem:
		return locale.T("Unused system data folder")
	case paths.PurgeNoteSystemDataHasState:
		return locale.T("System data folder with settings — kept by default")
	case paths.PurgeNoteOldLogs:
		return locale.T("Old logs next to the program")
	case paths.PurgeNotePreMigration:
		return locale.T("Data from before the migration, inside the app bundle")
	case paths.PurgeNotePreMigrationApp:
		return locale.T("Data from before the migration, next to the program")
	}
	return note
}
