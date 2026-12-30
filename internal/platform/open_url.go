package platform

import (
	"errors"
	"strings"

	"singbox-launcher/internal/urlsafe"
)

// ErrURLNotOpened — адрес не ссылка на страницу.
var ErrURLNotOpened = errors.New("the address is not a web link, it was not opened")

// OpenURL открывает страницу в браузере. Адрес может прийти извне (подписка,
// сервер входа), а открывалка системы умеет больше, чем страницы, поэтому
// дальше проходят только http, https и tg.
func OpenURL(url string) error {
	if !urlsafe.IsSafeAnnounceURL(url) {
		return ErrURLNotOpened
	}
	return openURL(strings.TrimSpace(url))
}
