package ui

import (
	"fmt"
	"runtime"

	"fyne.io/fyne/v2/theme"

	"singbox-launcher/core"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
)

// daemonCoreOlderTip — подсказка ⚙ на дашборде, когда ядро демона старее.
const daemonCoreOlderTip = "The daemon core is older than required — open Connection settings → Core to update it"

// Маркер канала к ЛОКАЛЬНОМУ демону: строка «Service» под состоянием ядра.
//
// Раньше на вкладке Local в daemon-режиме при остановленном ядре всплывал
// диалог «ядро ещё не запущено». Это штатное состояние, а не сбой: модальным
// окном оно било по рукам при каждом входе на вкладку. Состояние канала
// показывает кружок — тот же, что у машин на вкладке Remote, чтобы «связь есть
// / моргает / нет» читалось одинаково в обеих половинах приложения.
//
// Источник состояния — уже существующий стрим статуса демона
// (DaemonBackend.superviseStatus), а не отдельный опрос: индикатор не добавляет
// в сеть ни одного запроса.

// daemonMarkerFor — состояние маркера локального демона по состоянию канала.
// Зеркалит markerFor у машин: серый — ещё не связывались, жёлтый — промахи без
// вердикта, красный — устойчиво не отвечает ИЛИ ответил, но ядро в FATAL.
func daemonMarkerFor(link core.DaemonLinkState) markerState {
	if !link.EverConnected {
		return markerIdle
	}
	switch {
	case link.FailStreak >= heartbeatFailThreshold:
		return markerDown
	case link.FailStreak > 0:
		return markerFlaky
	}
	// Демон отвечает, но ответ может быть плохой новостью: ядро внутри упало.
	// Зелёный тут значил бы «всё хорошо» ровно там, где всё плохо.
	if link.CoreFatal {
		return markerDown
	}
	return markerLive
}

// daemonMarkerTooltip — подсказка маркера словами (цвет сам себя не объясняет
// и не читается теми, кто различает оттенки хуже).
//
// Зелёный различает запущенное и остановленное ядро: канал в обоих случаях
// в порядке, но подсказка при остановленном ядре — единственное место, где
// вместо исчезнувшего диалога сказано, что делать (нажать Start).
func daemonMarkerTooltip(state markerState, link core.DaemonLinkState, coreRunning bool) string {
	switch state {
	case markerLive:
		if coreRunning {
			return locale.T("The daemon answers; the core is running. Click for connection settings.")
		}
		return locale.T("The daemon is paired and answers; the core is stopped. Press Start to bring the VPN up.")
	case markerFlaky:
		return locale.T("The daemon stopped answering — reconnecting. Click for connection settings.")
	case markerDown:
		if link.CoreFatal {
			return fmt.Sprintf(locale.T("The core inside the daemon failed: %s. Click for connection settings."), link.FatalErr)
		}
		return locale.T("The daemon is not answering. Check that the service is running (Connection settings).")
	default:
		return locale.T("Connecting to the daemon…")
	}
}

// updateDaemonMarker приводит строку «Service» и записи о службе к состоянию
// канала. В classic-режиме DaemonLink отдаёт ok=false — строки нет вовсе.
// Возвращает причину, если ядро внутри службы упало.
func (tab *CoreDashboardTab) updateDaemonMarker(coreRunning bool) (fatal string) {
	if tab.serviceBtn == nil {
		return "" // панель без виджетов: тесты
	}
	link, ok := tab.controller.DaemonLink()
	tab.updateDaemonCoreNotice(ok)
	tab.updateRefusedNotice(ok && coreRunning)
	setVisible(tab.serviceBtn, ok)
	if !ok {
		tab.board.Set(noticeService)
		return ""
	}
	state := daemonMarkerFor(link)
	icon := icons.DotIdle
	switch state {
	case markerLive:
		icon = icons.DotOK
	case markerFlaky:
		icon = icons.DotWarning
	case markerDown:
		icon = icons.DotError
	}
	if tab.serviceBtn.Icon != icon {
		tab.serviceBtn.SetIcon(icon)
	}
	tip := daemonMarkerTooltip(state, link, coreRunning)
	tab.serviceBtn.SetToolTip(tip)

	if state != markerDown || link.CoreFatal {
		tab.linkHidden = false
		tab.board.Set(noticeService)
		if state == markerDown {
			return link.FatalErr
		}
		return ""
	}
	if tab.linkHidden {
		return ""
	}
	tab.board.Set(noticeService, boardNotice{
		Tone:   theme.ColorNameError,
		Title:  locale.T("The service is not answering"),
		Body:   tip,
		Action: locale.T("Open settings"),
		Run:    tab.openConnection,
		Hide: func() {
			tab.linkHidden = true
			tab.board.Set(noticeService)
		},
	})
	return ""
}

// updateDaemonCoreNotice — ядро локального демона старее требуемого (macOS,
// daemon-режим): жёлтая точка на ⚙ и запись в блоке сообщений; лечится в
// Connection settings → Core (Update или переустановка).
func (tab *CoreDashboardTab) updateDaemonCoreNotice(daemonMode bool) {
	version := ""
	if daemonMode && runtime.GOOS == "darwin" {
		version = core.DaemonCachedVersion()
	}
	old := version != "" && tab.controller.ServiceCoreDiffers(version)
	setVisible(tab.connDot, old)
	if !old {
		tab.board.Set(noticeCoreOld)
		tab.connBtn.SetToolTip(locale.T("Connection settings: core engine and daemon pairing"))
		return
	}
	tab.connBtn.SetToolTip(locale.T(daemonCoreOlderTip))
	if tab.coreOldHidden == version {
		tab.board.Set(noticeCoreOld)
		return
	}
	chosen := tab.controller.ChosenCoreVersion()
	running, required := core.CoreVersionPairLabels(version, chosen)
	title, body := locale.T("The service core is old"), locale.Tf(serviceCoreOlderLineText, running, required)
	if core.CompareCoreVersion(version, chosen) != core.CoreVersionOlder {
		title = locale.T("The service runs another core")
		body = locale.Tf("The service still runs core %s, and %s is chosen here. Update the service in the settings.", version, chosen)
	}
	tab.board.Set(noticeCoreOld, boardNotice{
		Tone:   theme.ColorNameWarning,
		Title:  title,
		Body:   body,
		Action: locale.T("Open settings"),
		Run:    tab.openConnection,
		Hide: func() {
			tab.coreOldHidden = version
			tab.board.Set(noticeCoreOld)
		},
	})
}
