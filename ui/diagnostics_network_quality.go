// File diagnostics_network_quality.go — вкладка Network quality окна
// Diagnostics (SPEC 198): тест качества сети ядром (StartNetworkQualityTest,
// аналог networkQuality в macOS) через явный узел или группу — задержка в
// покое, затем загрузка и отдача под нагрузкой: скорость и RPM. Пункта
// «по правилам» нет: пустой тег ядро ведёт в route.final мимо правил.
package ui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/components"
)

// networkQualityConfigURL — URL конфига теста, общий для окон до выхода
// (пусто — первая запись network_quality_configs).
var networkQualityConfigURL string

// newNetworkQualityConfigField — поле Config: ▾ даёт готовые конфиги по
// имени (выбор ставит URL), свой http(s)-адрес вписывается.
func newNetworkQualityConfigField() *widget.SelectEntry {
	var labels []string
	for _, c := range services.NetworkQualityConfigs {
		labels = append(labels, c.Label)
	}
	e := widget.NewSelectEntry(labels)
	e.SetPlaceHolder(services.DefaultNetworkQualityConfigURL())
	if networkQualityConfigURL != "" {
		e.SetText(networkQualityConfigURL)
	} else {
		e.SetText(services.DefaultNetworkQualityConfigURL())
	}
	e.OnChanged = func(text string) {
		for _, c := range services.NetworkQualityConfigs {
			if text == c.Label {
				e.SetText(c.Value)
				return
			}
		}
	}
	return e
}

// networkQualityContent — вкладка Network quality; stop отменяет идущий тест
// (окно закрыто).
func networkQualityContent(ac *core.AppController, target core.CoreTarget) (content fyne.CanvasObject, stop func()) {
	stop = func() {}
	note := func(text string) fyne.CanvasObject {
		l := widget.NewLabel(text)
		l.Wrapping = fyne.TextWrapWord
		return container.NewVBox(l)
	}
	tr, ok := coreToolsAvailable(ac, target)
	src, canTest := tr.(services.NetworkQualityTestSource)
	if !ok || !canTest {
		return note(locale.T("Network quality test needs the daemon mode.")), stop
	}
	// Пустой тег — тест по правилам маршрутизации (ядро с 1.14.7-lx.44; старое
	// ядро шло в route.final мимо правил). Первым и по умолчанию, как у STUN.
	defaultPath := locale.T("Core: routing rules")
	opts := []string{defaultPath}
	if ac.APIService != nil {
		for _, p := range ac.APIService.ProxiesListIn(target.Scope) {
			opts = append(opts, p.Name)
		}
	}
	pathSel := widget.NewSelect(opts, nil)
	pathSel.SetSelected(opts[0])

	urlEntry := newNetworkQualityConfigField()

	maxRuntime := int(services.NetworkQualityMaxRuntime / time.Second)
	progress := widget.NewProgressBar()
	progress.Hide()
	status := diagnosticsCaption("")
	status.Hide()
	result := container.NewVBox()
	errL := newChainErrLabel()

	var scroll *container.Scroll
	// История прогонов (SPEC 199): нажатие показывает сохранённый результат.
	history := newDiagHistoryBlock(diagHistoryFor(diagHistoryNQ, target), func(e *diagHistoryEntry) {
		saved, ok := e.Payload.(nqSaved)
		if !ok {
			return
		}
		urlEntry.SetText(saved.ConfigURL)
		for _, o := range pathSel.Options {
			if o == saved.Path {
				pathSel.SetSelected(o)
				break
			}
		}
		errL.Hide()
		progress.Hide()
		result.Objects = nil
		result.Refresh()
		caption := diagSavedCaption(e)
		switch {
		case saved.ErrText != "":
			errL.SetText(saved.ErrText)
			errL.Show()
		case saved.Stopped:
			caption += " · " + locale.T("Stopped")
		default:
			fillNetworkQualityResult(result, saved.Res)
		}
		status.SetText(caption)
		status.Show()
		if scroll != nil {
			scroll.ScrollToTop()
		}
	})

	var cancel context.CancelFunc
	var run *widget.Button
	finish := func() {
		cancel = nil
		run.SetText(locale.T("Run"))
		run.SetIcon(theme.MediaPlayIcon())
		run.Importance = widget.HighImportance
		run.Refresh()
		progress.Hide()
		history.setEnabled(true)
	}
	run = widget.NewButtonWithIcon(locale.T("Run"), theme.MediaPlayIcon(), func() {
		if cancel != nil {
			cancel()
			return
		}
		configURL := strings.TrimSpace(urlEntry.Text)
		if configURL == "" {
			configURL = services.DefaultNetworkQualityConfigURL()
		}
		if u, err := url.Parse(configURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errL.SetText(locale.T("Config must be an http(s) address."))
			errL.Show()
			return
		}
		networkQualityConfigURL = configURL
		through := pathSel.Selected
		tag := ""
		if through != defaultPath {
			tag = through
		}
		ctx, c := context.WithCancel(context.Background())
		cancel = c
		errL.Hide()
		result.Objects = nil
		result.Refresh()
		progress.SetValue(0)
		progress.Show()
		status.SetText(locale.T("Fetching the test config…"))
		status.Show()
		run.SetText(locale.T("Stop"))
		run.SetIcon(theme.MediaStopIcon())
		run.Importance = widget.MediumImportance
		run.Refresh()
		history.setEnabled(false)
		started := time.Now()
		go func() {
			res, err := src.NetworkQualityTest(ctx, configURL, tag, func(p services.NetworkQualityProgress) {
				fyne.Do(func() {
					if p.Final {
						return
					}
					switch p.Phase {
					case services.NetworkQualityPhaseIdle:
						status.SetText(locale.T("Measuring idle latency…"))
					default:
						status.SetText(locale.T("Measuring download and upload…"))
						v := p.Elapsed.Seconds() / float64(maxRuntime)
						if v > 1 {
							v = 1
						}
						progress.SetValue(v)
					}
					fillNetworkQualityResult(result, p)
				})
			})
			stopped := ctx.Err() == context.Canceled
			c()
			fyne.Do(func() {
				finish()
				saved := nqSaved{ConfigURL: configURL, Path: through, Res: res}
				defer func() {
					text, level := networkQualityResultText(saved)
					history.add(&diagHistoryEntry{At: time.Now(), Title: through, Result: text, Level: level, Payload: saved})
				}()
				if stopped {
					saved.Stopped = true
					status.SetText(locale.T("Stopped."))
					return
				}
				if err == nil && res.Error != "" {
					err = errors.New(res.Error)
				}
				if err != nil {
					status.Hide()
					debuglog.WarnLog("network quality: %s: %v", through, err)
					errL.SetText(locale.Tf("The core could not run the network quality test through %s: %v", through, diagErrorText(err.Error())))
					errL.Show()
					saved.ErrText = errL.Text
					return
				}
				// Итог ядра несёт elapsedMs = 0, а в ходе теста отсчёт начинается
				// заново после покоя — время всего теста меряем сами.
				status.SetText(locale.Tf("Done in %d s", int(time.Since(started).Round(time.Second)/time.Second)))
				fillNetworkQualityResult(result, res)
			})
		}()
	})
	run.Importance = widget.HighImportance

	wheel := components.NewWheelThrough()
	configRow := fynewidget.NewSettingsRow(locale.T("Config"), locale.T("Needs a Responsiveness server (Apple networkQuality format)."), nil)
	configRow.SetWide(wheel.Wrap(urlEntry))
	body := container.NewVBox(
		fynewidget.NewSettingsBlock("",
			configRow,
			fynewidget.NewSettingsRow(locale.T("Through"), "", fynewidget.FitSelect(pathSel)),
		),
		diagnosticsCaption(locale.Tf("The test downloads and uploads for up to %d s — noticeable on mobile data.", maxRuntime)),
		diagLeft(run),
		errL,
		progress,
		status,
		diagSections(result),
		history.box,
	)
	stop = func() {
		if cancel != nil {
			cancel()
		}
	}
	scroll = wheelScrollGutter(body, wheel)
	return scroll, stop
}

// nqSaved — сохранённый прогон Network Quality для показа из истории.
type nqSaved struct {
	ConfigURL, Path string
	Res             services.NetworkQualityProgress
	ErrText         string
	Stopped         bool
}

// networkQualityResultText — итог прогона строкой истории: скорость вниз и
// вверх (формат общий с LxBox 778). Цифра с низкой точностью — предупреждение.
func networkQualityResultText(s nqSaved) (string, int) {
	switch {
	case s.ErrText != "":
		return s.ErrText, diagLevelError
	case s.Stopped:
		return locale.T("Stopped"), diagLevelStopped
	}
	text := locale.Tf("↓ %s · ↑ %s", formatBitrate(s.Res.DownloadCapacity), formatBitrate(s.Res.UploadCapacity))
	low := services.NetworkQualityAccuracyLow
	r := s.Res
	if r.DownloadCapacityAccuracy == int32(low) || r.UploadCapacityAccuracy == int32(low) ||
		r.DownloadRPMAccuracy == int32(low) || r.UploadRPMAccuracy == int32(low) {
		return text, diagLevelWarning
	}
	return text, diagLevelSuccess
}

// formatBitrate — бит/с как «84.2 Mbps», от 1000 Мбит/с — «1.2 Gbps».
func formatBitrate(bps int64) string {
	mbps := float64(bps) / 1e6
	if mbps >= 1000 {
		return fmt.Sprintf("%.1f Gbps", mbps/1000)
	}
	return fmt.Sprintf("%.1f Mbps", mbps)
}

// fillNetworkQualityResult — строки итога; ноль в ходе теста = ещё не
// измерено (строки нет). Пометка точности — только в итоге: 0 (low) там же и
// значение proto по умолчанию.
func fillNetworkQualityResult(box *fyne.Container, p services.NetworkQualityProgress) {
	box.Objects = nil
	mark := func(text string, accuracy int32) string {
		if p.Final && accuracy == services.NetworkQualityAccuracyLow {
			return text + " · " + locale.T("low accuracy")
		}
		return text
	}
	mbit := formatBitrate
	if p.DownloadCapacity > 0 || p.Final {
		box.Add(stunRow(locale.T("Download speed"), mark(mbit(p.DownloadCapacity), p.DownloadCapacityAccuracy), false))
	}
	if p.UploadCapacity > 0 || p.Final {
		box.Add(stunRow(locale.T("Upload speed"), mark(mbit(p.UploadCapacity), p.UploadCapacityAccuracy), false))
	}
	if p.DownloadRPM > 0 || p.Final {
		box.Add(stunRow(locale.T("Download RPM"), mark(fmt.Sprintf("%d", p.DownloadRPM), p.DownloadRPMAccuracy), false))
	}
	if p.UploadRPM > 0 || p.Final {
		box.Add(stunRow(locale.T("Upload RPM"), mark(fmt.Sprintf("%d", p.UploadRPM), p.UploadRPMAccuracy), false))
	}
	if p.IdleLatency > 0 {
		box.Add(stunRow(locale.T("Idle latency"), locale.Tf("%d ms", p.IdleLatency.Milliseconds()), false))
	}
	box.Refresh()
}
