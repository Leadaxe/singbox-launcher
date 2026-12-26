// File connection_local.go — вкладка LOCAL окна подключения: движок
// локального ядра.
//
// Радио выбирает движок: Process (classic) или Daemon (lxd, macOS и Windows
// x64/arm64).
// Радио — это намерение пользователя: выбор «Daemon» показывает панель
// демона даже когда режим ещё не включён (службу только предстоит установить
// и сопрячь — кнопки для этого как раз на панели). Фактический движок
// переключается, когда это возможно (VPN остановлен, сопряжение есть), и
// отражается в статусе панели.
package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	processHintText = "The launcher spawns `sing-box run` itself and talks to it over the Clash API from config.json. There is nothing to configure here — the clash_api section is managed in the configurator."
)

// buildLocalEngineTab собирает вкладку LOCAL. daemon-панель приходит из
// платформенного builder'а (nil вне daemon-платформ — тогда вкладка
// описывает только classic-режим без переключателя). dispose — останов
// опроса демона панелью (nil — нечего останавливать); звать при закрытии
// окна.
func buildLocalEngineTab(ac *core.AppController, win fyne.Window, onChanged func()) (fyne.CanvasObject, func()) {
	processHint := widget.NewLabel(locale.T(processHintText))
	processHint.Wrapping = fyne.TextWrapWord

	var trySwitchToDaemon func()
	daemonPanel, dispose := buildDaemonPanel(ac, win, func() {
		// Успешное сопряжение: если пользователь уже выбрал daemon-движок,
		// доводим переключение до конца (при первом выборе оно могло
		// упасть на «not paired»).
		if trySwitchToDaemon != nil {
			trySwitchToDaemon()
		}
	})
	if daemonPanel == nil {
		// Не daemon-платформа (Linux, Win7): движок один, переключать нечего.
		return container.NewVBox(
			sectionHeader(locale.T("Process (classic)")),
			processHint,
		), nil
	}

	processLabel := locale.T("Process (classic)")
	daemonLabel := locale.T("Daemon (lxd)")

	processBox := container.NewVBox(processHint)

	var updatingRadio bool
	radio := widget.NewRadioGroup([]string{processLabel, daemonLabel}, nil)
	radio.Required = true

	// persistMode сохраняет выбор движка; не сохранился — возвращает прежний
	// движок prev, иначе следующий запуск молча поднялся бы не на том.
	persistMode := func(mode, prev core.BackendMode) bool {
		if saveSettings(win, ac.FileService.Layout.Data.Bin(), func(s *locale.Settings) { s.CoreBackendMode = string(mode) }) {
			return true
		}
		if err := ac.SwitchBackendMode(prev); err != nil {
			debuglog.ErrorLog("conn.local: back to the %q engine: %v", prev, err)
		}
		return false
	}
	selectQuietly := func(label string) {
		updatingRadio = true
		radio.SetSelected(label)
		updatingRadio = false
	}

	showPanels := func(daemonSelected bool) {
		if daemonSelected {
			processBox.Hide()
			daemonPanel.Show()
		} else {
			daemonPanel.Hide()
			processBox.Show()
		}
	}

	trySwitchToDaemon = func() {
		if ac.BackendMode() == core.BackendDaemon {
			return
		}
		if ac.RunningState.IsRunning() {
			return // переключимся после остановки VPN — статус панели объяснит
		}
		if err := ac.SwitchBackendMode(core.BackendDaemon); err != nil {
			// Не сопряжён/не установлен: панель с командами уже на экране,
			// статус подскажет следующий шаг. Режим остаётся classic.
			debuglog.InfoLog("conn.local: daemon engine not active yet: %v", err)
			return
		}
		if !persistMode(core.BackendDaemon, core.BackendClassic) {
			selectQuietly(processLabel)
			showPanels(false)
			return
		}
		if onChanged != nil {
			onChanged()
		}
	}

	radio.OnChanged = func(selected string) {
		if updatingRadio {
			return
		}
		daemonSelected := selected == daemonLabel
		if !daemonSelected {
			// Process: переключение обязано пройти (гейт — работающий VPN).
			prev := ac.BackendMode()
			if prev != core.BackendClassic {
				if ac.RunningState.IsRunning() {
					selectQuietly(daemonLabel)
					dialogs.ShowErrorText(win, locale.T("Connection settings"), locale.T("Stop the VPN before switching the core engine."))
					return
				}
				if err := ac.SwitchBackendMode(core.BackendClassic); err != nil {
					selectQuietly(daemonLabel)
					dialogs.ShowError(win, err)
					return
				}
			}
			if !persistMode(core.BackendClassic, prev) {
				selectQuietly(daemonLabel)
				return
			}
			if prev != core.BackendClassic && onChanged != nil {
				onChanged()
			}
			showPanels(false)
			return
		}
		// Daemon: показываем панель сразу (намерение), включаем режим когда
		// возможно. Ошибка «not paired» не откатывает выбор — команды
		// установки и сопряжения именно на этой панели.
		showPanels(true)
		if ac.RunningState.IsRunning() && ac.BackendMode() != core.BackendDaemon {
			dialogs.ShowErrorText(win, locale.T("Connection settings"), locale.T("Stop the VPN before switching the core engine."))
			return
		}
		trySwitchToDaemon()
	}

	// Стартовое состояние — фактический движок.
	updatingRadio = true
	if ac.BackendMode() == core.BackendDaemon {
		radio.SetSelected(daemonLabel)
		showPanels(true)
	} else {
		radio.SetSelected(processLabel)
		showPanels(false)
	}
	updatingRadio = false

	// Панель демона — окно Service с вкладками, у каждой своя прокрутка:
	// она занимает всю оставшуюся высоту (Border), а не встраивается в общую
	// прокрутку — вложенная прокрутка сжала бы вкладки до их минимума.
	top := fynewidget.NewCards(fynewidget.NewSettingsBlock(locale.T("Core engine"), fynewidget.SettingsContent(radio)), layout.NewSpacer())
	return container.NewBorder(top, nil, nil, nil, container.NewStack(processBox, daemonPanel)), dispose
}
