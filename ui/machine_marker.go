package ui

import "singbox-launcher/internal/locale"

// markerTooltip — что означает цвет, словами.
//
// Обязательно: цвет сам по себе не объясняет, что делать, и не читается теми,
// кто различает оттенки хуже. Текст называет состояние и подсказывает, что по
// маркеру можно кликнуть.
func markerTooltip(state markerState) string {
	switch state {
	case markerLive:
		return locale.T("The machine answers. Click to see the exchange log.")
	case markerFlaky:
		return locale.T("No answer to the last poll — retrying. Click to see the exchange log.")
	case markerDown:
		return locale.T("The machine is not answering. Click to see the exchange log.")
	default:
		return locale.T("Not connected. Click to see the exchange log.")
	}
}
