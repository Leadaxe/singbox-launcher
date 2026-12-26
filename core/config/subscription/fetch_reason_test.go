package subscription

import (
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
)

// Сохранённая причина неудачной загрузки читается на языке окна: системный хвост и
// слова провайдера целы, ключа подписки нет; по-английски текст прежний.
func TestFetchReasonFollowsTheInterface(t *testing.T) {
	was := locale.GetLang()
	defer locale.SetLang(was)
	locale.LoadExternalLocales(filepath.Join("..", "..", "..", "bin", "locale"))
	const url = "https://sub.example/KEY123?t=1"
	announced := &FetchHTTPError{StatusCode: 403, Hint: explainHTTPStatus(403), Announce: &state.ProviderAnnounce{Message: "Renew", URL: "https://t.me/bot/start"}}
	for _, tc := range []struct{ msg, ru string }{
		{`network error: Network error: Get "` + url + `": dial tcp: lookup sub.example: no such host`, `нет связи с сервером подписки: Get "https://sub.example/…": dial tcp: lookup sub.example: no such host`},
		{"network error: Network timeout: connection timed out", "нет связи с сервером подписки: сервер не ответил вовремя"},
		{"empty subscription body", "сервер подписки прислал пустой ответ"},
		{"decode subscription: failed to decode base64 content: failed to decode base64", "ответ — не подписка: в нём нет ни ссылок, ни base64 (base64 не читается)"},
		{"subscription body yielded no nodes (7 record(s) degraded)", "в ответе нет ни одного годного сервера (не прочитано записей: 7)"},
		{announced.Error(), "сервер подписки ответил кодом 403 (доступ закрыт: провайдер не пускает по ключу, IP или региону): Renew  →  https://t.me/bot/start"},
		{(&FetchHTTPError{StatusCode: 302}).Error(), "сервер подписки ответил кодом 302"},
		{"something new at " + url, "something new at https://sub.example/…"},
	} {
		locale.SetLang("ru")
		if got := FetchReasonText(tc.msg, url); got != tc.ru {
			t.Errorf("%s:\n got %s\nwant %s", tc.msg, got, tc.ru)
		}
		locale.SetLang("en")
		if got, want := FetchReasonText(tc.msg, url), strings.ReplaceAll(tc.msg, url, "https://sub.example/…"); got != want {
			t.Errorf("en: %s, want %s", got, want)
		}
	}
	for code := range map[int]bool{401: true, 404: true, 410: true, 418: true, 429: true, 500: true} {
		locale.SetLang("ru")
		if got := FetchReasonText((&FetchHTTPError{StatusCode: code, Hint: explainHTTPStatus(code)}).Error(), ""); !strings.HasPrefix(got, "сервер подписки ответил кодом") || strings.Contains(got, "—") {
			t.Errorf("%d: %s", code, got)
		}
	}
}
