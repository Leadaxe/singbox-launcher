package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
)

// pendingOpTimeout — сколько держим кнопки выключенными после Stop, не
// дождавшись остановки ядра.
//
// Это НЕ «ожидание успеха», а потолок ожидания: на неудачном пути (отменён
// пароль, демон не ответил) состояние не меняется вовсе. Без потолка кнопки
// остались бы мёртвыми до перезапуска лаунчера.
const pendingOpTimeout = 12 * time.Second

// beginStopping — мгновенная реакция на Stop: гасим кнопки и пишем, что
// операция идёт. Возврат — в updateRunningStatus по приходу реального статуса,
// либо по таймауту.
func (tab *CoreDashboardTab) beginStopping() {
	tab.pendingOp = true
	tab.pendingOpMismatchTicks = 0
	tab.pendingOpGen++
	gen := tab.pendingOpGen

	tab.showCoreBusy(locale.T("Stopping..."), uitheme.ColorMuted, nil)

	go func() {
		time.Sleep(pendingOpTimeout)
		fyne.Do(func() {
			// Другое поколение — операция уже завершилась (или началась
			// новая), этот таймаут просрочен и трогать ничего не должен.
			if !tab.pendingOp || tab.pendingOpGen != gen {
				return
			}
			debuglog.WarnLog("dashboard: core did not stop within %s — releasing buttons", pendingOpTimeout)
			tab.pendingOp = false
			tab.updateRunningStatus()
		})
	}()
}

// showState — знак, слова и строка под ними. note — что сказать вместо сервера.
func (tab *CoreDashboardTab) showState(tone fyne.ThemeColorName, words, note string, showServer bool, tip string, tap func()) {
	if tab.power == nil {
		return
	}
	tab.power.set(tone, tip, tap)
	if tab.stateLabel.Text != words {
		tab.stateLabel.SetText(words)
	}
	tab.stateNote, tab.showServer = note, showServer
	tab.updateSummary()
}

// showCoreBusy — идёт запуск, остановка или перезапуск: Start и Restart
// погашены; cancel — чем операцию отменить (nil — нечем).
func (tab *CoreDashboardTab) showCoreBusy(words string, tone fyne.ThemeColorName, cancel func()) {
	tip := ""
	if cancel != nil {
		tip = locale.TN(1, "Stop")
	}
	tab.showState(tone, words, "", false, tip, cancel)
	tab.showButtons(false, cancel != nil, false, true)
}

// showButtons — Start и Stop занимают одно место: видно то, что сейчас имеет
// смысл; stopping оставляет погашенный Stop, пока операция идёт.
func (tab *CoreDashboardTab) showButtons(start, stop, restart, stopping bool) {
	if tab.startButton == nil {
		return
	}
	enable := func(b fyne.Disableable, on bool) {
		if on {
			b.Enable()
		} else {
			b.Disable()
		}
	}
	show := func(o fyne.CanvasObject, on bool) {
		if o.Visible() == on {
			return
		}
		if on {
			o.Show()
		} else {
			o.Hide()
		}
	}
	enable(tab.startButton, start)
	enable(tab.stopButton, stop)
	enable(tab.restartButton, restart)
	show(tab.stopButton, stop || stopping)
	show(tab.startButton, start || !(stop || stopping))
	tab.syncPrimary()
}

// syncPrimary — синяя кнопка на экране одна: первое, чего не хватает для
// запуска, а если всё есть — сам запуск.
func (tab *CoreDashboardTab) syncPrimary() {
	if tab.startButton == nil || tab.wizardButton == nil || tab.coreDownload == nil || tab.wintunDownload == nil {
		return
	}
	left := true
	for _, x := range []struct {
		btn  *widget.Button
		want bool
	}{
		{tab.coreDownload.button, tab.needCore},
		{tab.wintunDownload.button, tab.needWintun},
		{tab.templateButton, tab.needTemplate},
		{tab.wizardButton, tab.needConfig},
		{tab.startButton, !tab.startButton.Disabled()},
	} {
		imp := widget.MediumImportance
		if x.want && left {
			imp, left = widget.HighImportance, false
		}
		if x.btn.Importance != imp {
			x.btn.Importance = imp
			x.btn.Refresh()
		}
	}
}

// updateRunningStatus обновляет статус и кнопки по StartPhase и RunningState.
func (tab *CoreDashboardTab) updateRunningStatus() {
	// Без контроллера читать нечего, и дальше по функции каждое обращение —
	// разыменование nil. Проверка стоит ПЕРЕД счётчиком несовпадений (SPEC
	// 113-E): раньше nil-контроллер считался «состояние не то», и на восьмом
	// вызове функция проваливалась ниже — прямо в tab.controller.GetVPNButtonState().
	if tab.controller == nil {
		return
	}
	phase := tab.controller.StartPhase()
	// Stop в полёте — статус мог прийти от промежуточного обновления панели.
	// Не перерисовываем кнопки, пока ядро не остановится: иначе они мигают
	// активный/неактивный посреди операции.
	if tab.pendingOp {
		if phase != core.StartIdle {
			return // отменённый запуск ещё не закончился
		}
		if tab.controller.RunningState.IsRunning() {
			// Ядро может ЗАКОННО остаться работать: нажали Stop, а rebuild после
			// обновления подписок перезапустил ядро. Таймаут-горутина в
			// beginStopping — не единственный спасатель (её fyne.Do однажды
			// терялся, и панель навсегда застревала на «Stopping…»): счётчик
			// движется на попутных обновлениях панели (смена состояния ядра,
			// перечитывание конфига, статус wintun), и несколько подряд при
			// работающем ядре — достаточное доказательство, что ожидаемый
			// переход не случится. Периодического опроса здесь нет: без внешних
			// событий счётчик стоит, и панель отпускает таймаут.
			tab.pendingOpMismatchTicks++
			if tab.pendingOpMismatchTicks < 8 {
				return
			}
			debuglog.WarnLog("dashboard: core keeps running during a pending stop — releasing buttons")
		}
		tab.pendingOp = false
		tab.pendingOpMismatchTicks = 0
	}
	// Запуск идёт — от кого бы он ни пришёл (кнопка, 🔄, трей, Debug API) и
	// сколько бы ни длился. Stop его отменяет.
	buttonState := tab.controller.GetVPNButtonState()
	switch phase {
	case core.StartPending:
		tab.noteCoreRunning(false) // ядро службы перезапускается, не гася состояние
		tab.board.Set(noticeRestart)
		tab.showCoreBusy(locale.T("Starting..."), theme.ColorNamePrimary, tab.stop)
		if buttonState.StartEnabled {
			// Запуск ждёт ответа «проверять дальше?»: Start поднимает окно с
			// вопросом.
			tab.power.set(theme.ColorNamePrimary, locale.TN(1, "Start"), tab.start)
			tab.showButtons(true, true, false, true)
		}
		return
	case core.StartCancelling:
		tab.showCoreBusy(locale.T("Stopping..."), uitheme.ColorMuted, nil)
		return
	}

	tab.noteCoreRunning(buttonState.IsRunning)
	fatal := tab.updateDaemonMarker(buttonState.IsRunning)

	var start func()
	startTip := ""
	if buttonState.StartEnabled {
		start, startTip = tab.start, locale.TN(1, "Start")
	}
	muted := uitheme.ColorMuted
	switch {
	case buttonState.IsRunning:
		tab.showState(theme.ColorNameSuccess, locale.T("Connected"), "", true, locale.TN(1, "Stop"), tab.stop)
	case buttonState.CoreChecking:
		tab.showState(muted, locale.T("Checking..."), "", false, "", nil)
	case !buttonState.BinaryExists:
		tab.showState(theme.ColorNameError, locale.T("Core is not installed"), "", false, "", nil)
	case fatal != "":
		tab.showState(theme.ColorNameError, locale.T("The core has failed"), fatal, false, startTip, start)
	case tab.needConfig || tab.needTemplate && !buttonState.StartEnabled:
		tab.showState(muted, locale.T("No config yet"), "", false, "", nil)
	case tab.needWintun:
		tab.showState(muted, locale.T("Wintun is missing"), "", false, "", nil)
	default:
		tab.showState(muted, locale.TN(1, "Off"), "", false, startTip, start)
	}
	// Restart имеет смысл только при state.json: он пересобирает конфиг из
	// него (SPEC 045).
	tab.showButtons(buttonState.StartEnabled, buttonState.StopEnabled,
		buttonState.BinaryExists && tab.hasState(), false)
	tab.updateRestartNotice(buttonState.IsRunning)
}

// updateRestartNotice — настройки изменены, а ядро работает на прежних. Ядро
// стоит — говорить не о чем: изменения заберёт следующий запуск.
func (tab *CoreDashboardTab) updateRestartNotice(running bool) {
	st := tab.controller.StateService
	if st == nil {
		return
	}
	gen := st.ConfigStaleGen()
	if !running || !st.IsConfigStale() || gen == tab.restartHidden {
		tab.board.Set(noticeRestart)
		return
	}
	tab.board.Set(noticeRestart, boardNotice{
		Tone:   theme.ColorNameWarning,
		Title:  locale.T("Restart to apply the changes"),
		Body:   locale.T("The VPN still works on the previous settings."),
		Action: locale.T("Restart"),
		Run:    tab.restart,
		Hide: func() {
			tab.restartHidden = gen
			tab.updateRestartNotice(true)
		},
	})
}

// setRowNote — подробности строки; tone — важность: ошибка, предупреждение,
// обычное пояснение.
func setRowNote(row *fynewidget.SettingsRow, tone widget.Importance, text string) {
	if row.Note.Importance != tone {
		row.Note.Importance = tone
		row.Note.Refresh()
	}
	row.SetNote(text)
}

func (tab *CoreDashboardTab) updateConfigInfo() {
	// Обновляем статусы sing-box и wintun.dll
	_ = tab.updateVersionInfo()
	if runtime.GOOS == "windows" {
		tab.updateWintunStatus()
	}

	// State selector — пере-сканить sources, новые "Save As" из визарда
	// должны появляться в dropdown'е без перезапуска.
	tab.refreshStateSelector()

	// Конфиг пересобран — цепочка могла выпасть или вернуться (SPEC 189).
	tab.chains.refresh()

	if tab.configRow == nil {
		return
	}
	// Шаблон годится любой из двух (App или Data) — решает резолвер SPEC 135 §3.3.
	tab.needTemplate = wizardtemplate.ResolveTemplate(tab.controller.FileService.Layout).Source == ""
	tab.needConfig = false

	configPath := tab.controller.FileService.ConfigPath
	tip := filepath.Base(configPath)
	info, err := os.Stat(configPath)
	switch {
	case err == nil:
		tip += " · " + info.ModTime().Format("2006-01-02 15:04")
		if st := tab.controller.StateService; st != nil && st.IsConfigStale() {
			setRowNote(tab.configRow, widget.WarningImportance, locale.T("Changes are not applied yet"))
		} else {
			setRowNote(tab.configRow, widget.LowImportance, locale.Tf("Config is up to date · %s", dayOfMonth(info.ModTime())))
		}
		if st := tab.controller.StateService; st != nil {
			st.LastUpdateMutex.RLock()
			at := st.LastUpdateSucceededAt
			st.LastUpdateMutex.RUnlock()
			if !at.IsZero() {
				tip += "\n" + locale.Tf("Subscriptions updated at %s", at.Format("2006-01-02 15:04"))
			}
		}
	case os.IsNotExist(err):
		tab.needConfig = !tab.needTemplate
		setRowNote(tab.configRow, widget.LowImportance, locale.T("No config yet: add a subscription or a server"))
	default:
		setRowNote(tab.configRow, widget.DangerImportance, locale.Tf("Config error: %v", err))
	}
	tab.configRow.SetToolTip(tip)

	setVisible(tab.templateButton, tab.needTemplate)
	setVisible(tab.wizardButton, !tab.needTemplate)
	if tab.needTemplate {
		tab.templateButton.Enable()
	}

	// ↻: есть откуда читать подписки (state.json), и обновление не идёт.
	tab.controller.ParserMutex.Lock()
	parserRunning := tab.controller.ParserRunning
	tab.controller.ParserMutex.Unlock()
	if tab.hasState() && !parserRunning && !tab.needTemplate {
		tab.updateConfigButton.Enable()
	} else {
		tab.updateConfigButton.Disable()
	}
	// Подписки ждут обновления — значок синий, а не вся кнопка: синяя кнопка
	// на экране одна.
	icon := icons.Refresh
	if tab.controller.StateService != nil && tab.controller.StateService.IsCacheStale() {
		icon = icons.Colored(icons.Refresh, theme.ColorNamePrimary)
	}
	if tab.updateConfigButton.Icon == nil || tab.updateConfigButton.Icon.Name() != icon.Name() {
		tab.updateConfigButton.SetIcon(icon)
	}

	// Обновляем статус кнопок Start/Stop, так как они зависят от наличия конфига
	tab.updateRunningStatus()
}

// setVisible показывает или прячет объект; без перемены ничего не рисует.
func setVisible(o fyne.CanvasObject, on bool) {
	if o.Visible() == on {
		return
	}
	if on {
		o.Show()
	} else {
		o.Hide()
	}
}

// updateVersionInfo обновляет информацию о версии sing-box и подпись кнопки
// Download/Reinstall по сравнению с закреплённым выбранной линии
// (SPEC 046).
//
// `GetInstalledCoreVersion()` может долго выполняться (запуск
// `sing-box version` на медленной системе), поэтому вызов вынесен в
// горутину; UI обновляется через fyne.Do. Никаких сетевых походов отсюда
// не делается — версия pinned, не «свежайшая из GitHub».
func (tab *CoreDashboardTab) updateVersionInfo() error {
	go func() {
		installedVersion, err := tab.controller.GetInstalledCoreVersion()
		line := tab.controller.CoreChoice()
		required := core.CoreVersionOf(line)
		verdict := core.CompareCoreVersion(installedVersion, required)
		wrongBuild := err == nil && tab.controller.InstalledCoreUnfitForThisMacOS()
		fyne.Do(func() {
			tab.needCore = false
			row, control := tab.coreRow, tab.coreDownload
			control.lines.show(line)
			if line == core.CoreLinePreview && err == nil {
				installedVersion += " · " + locale.T("preview, at your own risk")
			}
			switch {
			case tab.downloadInProgress:
				// Идёт скачивание: место кнопки занято его ходом.
			case wrongBuild:
				// Intel ниже macOS 13 с обычной сборкой ядра (например, от
				// установщика старой версии): подталкиваем к legacy-сборке.
				tab.needCore = true
				setRowNote(row, widget.WarningImportance, locale.Tf("%s (needs macOS 13)", installedVersion))
				control.offer(locale.Tf("Reinstall v%s", required))
			case err != nil:
				tab.needCore = true
				setRowNote(row, widget.DangerImportance, locale.T("Not installed"))
				control.offer(locale.Tf("Download v%s", required))
			case verdict == core.CoreVersionNewer:
				// Новее закреплённой — поставлена руками: не понижаем.
				setRowNote(row, widget.LowImportance, locale.Tf("%s (newer than v%s, kept)", installedVersion, required))
				control.offer("")
			case verdict == core.CoreVersionOlder:
				setRowNote(row, widget.LowImportance, locale.Tf("%s · %s is available", installedVersion, required))
				control.offer(locale.T("Update"))
			case verdict != core.CoreVersionCurrent:
				// Сравнить нельзя: могли поставить вручную, не подталкиваем.
				setRowNote(row, widget.LowImportance, installedVersion)
				control.offer(locale.Tf("Reinstall v%s", required))
			default:
				setRowNote(row, widget.LowImportance, installedVersion)
				control.offer("")
			}
			tab.syncPrimary()
		})
	}()
	return nil
}

// updateWintunStatus обновляет статус wintun.dll
func (tab *CoreDashboardTab) updateWintunStatus() {
	if runtime.GOOS != "windows" {
		return // wintun нужен только на Windows
	}

	exists, err := tab.controller.CheckWintunDLL()
	tab.needWintun = err == nil && !exists
	switch {
	case tab.wintunDownloadInProgress:
	case err != nil:
		setRowNote(tab.wintunRow, widget.DangerImportance, locale.T("Error checking wintun.dll"))
		tab.wintunDownload.offer("")
	case exists:
		setRowNote(tab.wintunRow, widget.LowImportance, locale.T("ok"))
		tab.wintunDownload.offer("")
	default:
		setRowNote(tab.wintunRow, widget.DangerImportance, locale.T("not found"))
		tab.wintunDownload.offer(locale.T("Download"))
	}

	// Обновляем статус кнопок Start/Stop, так как они зависят от наличия wintun.dll
	tab.updateRunningStatus()
}
