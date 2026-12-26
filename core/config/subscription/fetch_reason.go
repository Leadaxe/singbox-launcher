package subscription

import (
	"regexp"
	"strings"

	"singbox-launcher/internal/locale"
)

// fetchReasonKeys — причины, по которым подписка не загрузилась. В состоянии
// (updateStatus.last_error_msg) причина лежит готовой английской строкой, поэтому
// окно узнаёт её по ключу. Подробный ключ стоит раньше общего.
var fetchReasonKeys = []string{
	"create request: %s",                                         // l10n-key
	"network error: %s",                                          // l10n-key
	"fetch subscription: %s",                                     // l10n-key
	"read body: %s",                                              // l10n-key
	"empty subscription body",                                    // l10n-key
	"subscription: empty body",                                   // l10n-key
	"subscription content is empty",                              // l10n-key
	"subscription body exceeds %d bytes",                         // l10n-key
	"decode subscription: %s",                                    // l10n-key
	"decoded content is empty",                                   // l10n-key
	"decoded content contains invalid UTF-8 sequences",           // l10n-key
	"failed to decode base64 content: %s",                        // l10n-key
	"failed to decode base64",                                    // l10n-key
	"subscription JSON array: %s",                                // l10n-key
	"subscription parser returned no material",                   // l10n-key
	"subscription body yielded no nodes (%d record(s) degraded)", // l10n-key
	"subscription URL returned JSON configuration instead of subscription list (base64 or plain text links)", // l10n-key

	// core.GetNetworkErrorMessage
	"Unknown network error",                    // l10n-key
	"Network timeout: connection timed out",    // l10n-key
	"Network error: cannot connect to server",  // l10n-key
	"Network error: %s",                        // l10n-key
	"DNS error: cannot resolve hostname (%s)",  // l10n-key
	"Request timeout: operation took too long", // l10n-key
	"Request canceled",                         // l10n-key
}

// fetchAnswerKeys — начало отказа, за которым могут идти слова и ссылка провайдера:
// они остаются как есть.
var fetchAnswerKeys = []string{
	"subscription server returned status %d (unauthorized — subscription token may have expired)",               // l10n-key
	"subscription server returned status %d (forbidden — provider blocked this request (token, IP, or region))", // l10n-key
	"subscription server returned status %d (not found — subscription URL may have moved)",                      // l10n-key
	"subscription server returned status %d (gone — this subscription URL is retired)",                          // l10n-key
	"subscription server returned status %d (rate limited — try again later)",                                   // l10n-key
	"subscription server returned status %d (server error — subscription provider is having issues)",            // l10n-key
	"subscription server returned status %d (client error)",                                                     // l10n-key
	"subscription server returned status %d",                                                                    // l10n-key
	"subscription provider reports HWID/device limit reached",                                                   // l10n-key
	"subscription provider returned empty body with announce header",                                            // l10n-key
}

var addressInText = regexp.MustCompile(`(?i)[a-z][a-z0-9+.\-]*://[^\s"']+`)

// ShortAddress — адрес без логина, пути и параметров: в них ключ подписки.
func ShortAddress(address string) string {
	scheme, rest, _ := strings.Cut(address, "://")
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	host, tail := rest[:end], rest[end:]
	host = host[strings.LastIndex(host, "@")+1:]
	if len(tail) > 1 {
		tail = "/…"
	}
	return scheme + "://" + host + tail
}

// ShortAddresses — text, где укорочен каждый адрес.
func ShortAddresses(text string) string {
	return addressInText.ReplaceAllStringFunc(text, ShortAddress)
}

// FetchReasonText — причина неудачной загрузки msg подписки url на языке окна.
// Хвост системной ошибки остаётся как пришёл, адрес подписки — без ключа; ссылки из
// слов провайдера целы.
func FetchReasonText(msg, url string) string {
	msg = strings.TrimSpace(msg)
	if url != "" {
		msg = strings.ReplaceAll(msg, url, ShortAddress(url))
	}
	if msg == HWIDNotSupportedNotice {
		return locale.T(msg)
	}
	if text, ok := locale.KnownText(msg, fetchReasonKeys, knownFetchReason); ok {
		return ShortAddresses(text)
	}
	for _, key := range fetchAnswerKeys {
		// Заголовок провайдера впереди и его слова позади ключа — не наши.
		at := regexp.MustCompile(strings.Replace(regexp.QuoteMeta(key), "%d", "[0-9]+", 1)).FindStringIndex(msg)
		if at == nil {
			continue
		}
		text, _ := locale.KnownText(msg[at[0]:at[1]], []string{key}, nil)
		return msg[:at[0]] + text + msg[at[1]:]
	}
	return msg
}

func knownFetchReason(text string) string {
	out, _ := locale.KnownText(text, fetchReasonKeys, knownFetchReason)
	return out
}
