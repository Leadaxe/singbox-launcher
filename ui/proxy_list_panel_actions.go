// File proxy_list_panel_actions.go — полоска над списком серверов: меню, строка
// фильтра, копирование ссылок, настройки замера.
//
// go1.20-совместимо (Win7-джоба).
package ui

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// serversStatusFlash — сколько держится итог действия под списком.
const serversStatusFlash = 8 * time.Second

// showMenuUnder открывает меню под кнопкой, у её правого края.
func showMenuUnder(btn fyne.CanvasObject, menu *fyne.Menu) {
	d := fyne.CurrentApp().Driver()
	c := d.CanvasForObject(btn)
	if c == nil {
		return
	}
	pop := widget.NewPopUpMenu(menu, c)
	pos := d.AbsolutePositionForObject(btn)
	x := pos.X + btn.Size().Width - pop.MinSize().Width
	pop.ShowAtPosition(fyne.NewPos(fyne.Max(x, 0), pos.Y+btn.Size().Height))
}

// statusLineLayout — строка состояния: пустая места не занимает. Прятать её
// нельзя: текст в неё пишут и снаружи панели.
type statusLineLayout struct{ label *widget.Label }

func (l statusLineLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	if l.label.Text == "" {
		return fyne.Size{}
	}
	return l.label.MinSize()
}

func (l statusLineLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) { l.label.Resize(size) }

// serversFilterLine — «Showing 12 of 40 · Reset» над списком.
type serversFilterLine struct {
	box          *fyne.Container
	text         *fynewidget.Label
	shown, total int
}

func newServersFilterLine(reset func()) *serversFilterLine {
	l := &serversFilterLine{text: fynewidget.NewLabel("")}
	l.text.Importance = widget.LowImportance
	btn := widget.NewButton(locale.T("Reset"), reset)
	btn.Importance = widget.LowImportance
	l.box = container.NewHBox(l.text, btn, layout.NewSpacer())
	l.box.Hide()
	return l
}

// set перерисовывает строку только на перемену.
func (l *serversFilterLine) set(on bool, shown, total int) {
	if on == l.box.Visible() && (!on || shown == l.shown && total == l.total) {
		return
	}
	l.shown, l.total = shown, total
	if on {
		l.text.SetText(locale.Tf("Showing %d of %d", shown, total))
		l.box.Show()
	} else {
		l.box.Hide()
	}
	l.box.Refresh()
}

// copyServerLinks кладёт в буфер ссылки строк rows, по одной на строку; групп и
// прямого выхода среди них нет.
func copyServerLinks(win fyne.Window, cfgPath string, rows []api.ProxyInfo, say func(string)) {
	if strings.TrimSpace(cfgPath) == "" {
		dialogs.ShowErrorText(win, locale.T("Servers"), locale.T("Config path is not set."))
		return
	}
	tags := make([]string, 0, len(rows))
	for _, p := range rows {
		if !proxyClashTypeSkippedForShareExport(p) {
			tags = append(tags, p.Name)
		}
	}
	if len(tags) == 0 {
		say(locale.T("There are no servers to copy in this list."))
		return
	}
	go func() {
		fyne.Do(func() { say(locale.T("Preparing export…")) })
		// hasKey — по всему блоку сразу: подтверждение одно на операцию,
		// а не на каждый узел (иначе экспорт 500-узловой подписки
		// превратился бы в 500 диалогов).
		lines, hasKey, err := config.BuildShareURILinesWithSecretForOutboundTags(cfgPath, tags)
		fyne.Do(func() {
			if err != nil {
				dialogs.ShowError(win, err)
				return
			}
			if len(lines) == 0 {
				dialogs.ShowErrorText(win, locale.T("Servers"), locale.T("No share links could be built for this list."))
				return
			}
			fynewidget.ConfirmShareURISecretBulk(win, hasKey, func() {
				if app := fyne.CurrentApp(); app != nil && app.Clipboard() != nil {
					app.Clipboard().SetContent(strings.Join(lines, "\n"))
				}
				say(locale.Tf("Clipboard: %d lines (one URI per line)", len(lines)))
			})
		})
	}()
}

// showPingTestSettings — адрес, число одновременных запросов и предел времени.
func showPingTestSettings(ac *core.AppController, say func(string)) {
	currentURL := api.GetPingTestURL()

	// Predefined endpoints with titles from api package.
	endpoints := []api.PingTestEndpoint{
		api.PingTestEndpointGStatic,
		api.PingTestEndpointGoogle,
		api.PingTestEndpointGosuslugi,
		api.PingTestEndpointYaStaticICO,
	}

	// Комбобокс: пресеты в выпадающем списке подставляют свой URL в
	// поле, произвольный адрес вписывается туда же. Подпись под полем
	// называет пресет, с которым совпал текст, или «Custom».
	options := make([]string, 0, len(endpoints))
	for _, ep := range endpoints {
		options = append(options, ep.URL)
	}
	urlRow := fynewidget.NewSettingsRow(locale.T("Ping test URL"), "", nil)
	updatePresetHint := func(text string) {
		title := locale.T("Custom")
		for _, ep := range endpoints {
			if strings.TrimSpace(text) == ep.URL {
				title = ep.Title
				break
			}
		}
		urlRow.SetNote(title)
	}

	urlEntry := widget.NewSelectEntry(options)
	urlEntry.SetPlaceHolder("https://example.com/generate_204") // l10n-key // l10n-exempt: sample URL
	urlEntry.SetText(currentURL)
	urlRow.SetWide(urlEntry)
	updatePresetHint(currentURL)
	urlEntry.OnChanged = updatePresetHint

	parallelChosen := strconv.Itoa(api.GetPingTestAllConcurrency())
	parallelSelect := widget.NewSelect(pingAllConcurrencyOptions, func(v string) {
		parallelChosen = v
	})
	parallelSelect.SetSelected(parallelChosen)

	// Бюджет одиночной проверки. Показывается в секундах, хранится в
	// миллисекундах: секунды читаются, а ядро и Clash принимают мс.
	timeoutChosen := strconv.Itoa(api.GetPingTestTimeoutMs() / 1000)
	timeoutOptions := pingTestTimeoutOptions
	if !slicesContains(timeoutOptions, timeoutChosen) {
		// Значение не из списка (правка settings.json руками): оно
		// добавляется отдельным пунктом, а не подменяется дефолтом —
		// иначе сохранение диалога, где меняли только URL, молча
		// перетирало бы бюджет пользователя.
		timeoutOptions = append([]string{timeoutChosen}, timeoutOptions...)
	}
	timeoutSelect := widget.NewSelect(timeoutOptions, func(v string) {
		timeoutChosen = v
	})
	timeoutSelect.SetSelected(timeoutChosen)

	content := fynewidget.NewSettingsBlock("",
		urlRow,
		fynewidget.NewSettingsRow(locale.T("Parallel requests (ping all):"), "", fynewidget.FixedWidth(90, parallelSelect)),
		fynewidget.NewSettingsRow(strings.TrimSuffix(locale.T("Single test timeout:"), ":")+", "+locale.T("s"), "", fynewidget.FixedWidth(90, timeoutSelect)),
	)

	var d *dialog.ConfirmDialog
	d = dialog.NewCustomConfirm(locale.T("Ping test settings"), locale.T("Save"), locale.T("Cancel"), content, func(ok bool) {
		if !ok {
			return
		}
		newURL := currentURL
		if t := strings.TrimSpace(urlEntry.Text); t != "" {
			newURL = t
		}
		if newURL != currentURL && !stateedit.ValidCheckURL(newURL) {
			d.Show() // введённое остаётся в окне
			dialog.ShowError(errors.New(locale.T("The ping test URL must begin with http:// or https://.")), ac.UIService.MainWindow)
			return
		}

		prevParallel, prevTimeout := api.GetPingTestAllConcurrency(), api.GetPingTestTimeoutMs()
		api.SetPingTestURL(newURL)
		n, _ := strconv.Atoi(parallelChosen)
		if n == 0 && parallelSelect.Selected != "" {
			n, _ = strconv.Atoi(parallelSelect.Selected)
		}
		api.SetPingTestAllConcurrency(n)
		if secs, err := strconv.Atoi(timeoutChosen); err == nil && secs > 0 {
			api.SetPingTestTimeoutMs(secs * 1000)
		}

		binDir := ac.FileService.Layout.Data.Bin()
		if !saveSettings(ac.UIService.MainWindow, binDir, func(s *locale.Settings) {
			s.PingTestURL = api.GetPingTestURL()
			s.PingTestAllConcurrency = api.GetPingTestAllConcurrency()
			s.PingTestTimeoutMs = api.GetPingTestTimeoutMs()
		}) {
			api.SetPingTestURL(currentURL)
			api.SetPingTestAllConcurrency(prevParallel)
			api.SetPingTestTimeoutMs(prevTimeout)
			return
		}

		say(locale.Tf("Ping test URL updated: %s", newURL))
	}, ac.UIService.MainWindow)
	d.Resize(fyne.NewSize(440, 0))
	d.Show()
}
