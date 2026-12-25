package subscription

import (
	"regexp"
	"strings"
)

var (
	bareHostURL      = regexp.MustCompile(`^(https?)://([^/?#\s]+)/?(#.*)?$`)
	explicitHostPort = regexp.MustCompile(`^(?:\[[^\]]+\]|[^:\[\]]+):\d+$`)
)

// BareProxyLink — обычный адрес `http(s)://`, который на деле HTTP(S)-прокси:
// пути и параметров нет, а порт или логин написаны явно. Ответ — та же ссылка
// схемой прокси (логин, пароль и имя после `#` как написаны).
//
// Путь или параметры — другой протокол с похожей записью (TrustTunnel, naive),
// подписка или ссылка на сайт.
func BareProxyLink(line string) (string, bool) {
	line = strings.TrimSpace(line)
	m := bareHostURL.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	if !strings.Contains(m[2], "@") && !explicitHostPort.MatchString(m[2]) {
		return "", false
	}
	return "proxy-" + m[1] + "://" + m[2] + m[3], true
}
