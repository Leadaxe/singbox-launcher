// File response_headers.go — заголовки ответа панели для диагностики: журнал
// и «Raw response» показывают одно и то же.
//
// Значения выводятся только у заведомо безопасных заголовков, у остальных —
// одни имена: в ответе панели бывают cookie, ссылки и данные аккаунта, а
// журнал и этот текст прикладывают к обращениям.
package subscription

import (
	"net/http"
	"sort"
	"strings"

	"singbox-launcher/internal/debuglog"
)

// HWIDNotSupportedNotice — заметка подписки, когда панель ответила заглушкой
// с X-Hwid-Not-Supported. В состоянии хранится английский ключ, переводит
// показ (locale.T).
const HWIDNotSupportedNotice = "The panel answered: app not supported (X-Hwid-Not-Supported). Nodes already in the subscription are unchanged. Check that \"Send device ID\" is on." // l10n-key

// maxHeaderValueRunes — предел длины показанного значения заголовка.
const maxHeaderValueRunes = 200

const headerHWIDPrefix = "X-Hwid-"

// summarizeResponseHeaders — строки «Имя: значение» безопасных заголовков и
// последней строкой имена остальных. hwid — отправленный идентификатор: если
// панель вернула его в значении, он вырезается.
func summarizeResponseHeaders(h http.Header, hwid string) []string {
	var shown, others []string
	for name, values := range h {
		switch {
		case name == "Server", name == "Date", name == "Content-Type",
			strings.HasPrefix(name, headerHWIDPrefix):
			v := strings.Join(values, ", ")
			if hwid != "" {
				v = strings.ReplaceAll(v, hwid, "***")
			}
			if r := []rune(v); len(r) > maxHeaderValueRunes {
				v = string(r[:maxHeaderValueRunes]) + "…"
			}
			shown = append(shown, name+": "+v)
		default:
			others = append(others, name)
		}
	}
	sort.Strings(shown)
	sort.Strings(others)
	if len(others) > 0 {
		shown = append(shown, "other headers: "+strings.Join(others, ", "))
	}
	return shown
}

// logHWIDNotSupported — предупреждение в журнал на каждый ответ с
// X-Hwid-Not-Supported. WARN: выпускная сборка пишет в файл только
// предупреждения и ошибки. Адреса подписки и самого HWID в строке нет.
func logHWIDNotSupported(resp *http.Response, headers []string, hwidSent bool, bodyBytes int) {
	if !truthyHeaderValue(resp.Header.Get(headerHWIDNotSupported)) {
		return
	}
	sent := "no"
	if hwidSent {
		sent = "yes"
	}
	debuglog.WarnLog("subscription: provider answered \"app not supported\": HTTP %d, %d bytes, HWID sent: %s; %s",
		resp.StatusCode, bodyBytes, sent, strings.Join(headers, "; "))
}

// IsProviderBannerHost — адрес, который сервером не бывает (0.0.0.0,
// loopback): такими панели заполняют узлы-заглушки.
func IsProviderBannerHost(host string) bool {
	return bannerTargets().IsBannerHost(host)
}
