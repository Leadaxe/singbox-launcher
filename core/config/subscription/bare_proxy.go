package subscription

import (
	"regexp"
	"strings"
)

var (
	bareHostURL      = regexp.MustCompile(`^(https?)://([^/?#\s]+)/?(?:\?sni=([^&#\s]*))?(#.*)?$`)
	explicitHostPort = regexp.MustCompile(`^(?:\[[^\]]+\]|[^:\[\]]+):\d+$`)
)

// BareProxyLink — обычный адрес `http(s)://`, который на деле HTTP(S)-прокси:
// порт или логин написаны явно, пути нет, параметров нет, кроме единственного
// `sni` у `https`. Ответ — та же ссылка схемой прокси (логин, пароль, `sni` и
// имя после `#` как написаны).
//
// Путь или другие параметры — другой протокол с похожей записью (TrustTunnel,
// naive), подписка или ссылка на сайт. Пустой `sni` — всё равно что не написан;
// `sni` дважды или у `http` (TLS нет) — не прокси.
func BareProxyLink(line string) (string, bool) {
	line = strings.TrimSpace(line)
	m := bareHostURL.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	scheme, authority, sni, name := m[1], m[2], m[3], m[4]
	if !strings.Contains(authority, "@") && !explicitHostPort.MatchString(authority) {
		return "", false
	}
	if scheme != "https" && strings.Contains(strings.TrimSuffix(line, name), "?") {
		return "", false
	}
	query := ""
	if sni != "" {
		query = "?sni=" + sni
	}
	return "proxy-" + scheme + "://" + authority + query + name, true
}

// BareProxyList — вставлены две и больше строк, и каждая — прокси по
// BareProxyLink: тот же список ссылками прокси. Строки-комментарии `#`
// пропускаются. Одиночный адрес и смесь с
// другими строками — не список прокси.
func BareProxyList(text string) (string, bool) {
	var links []string
	for _, line := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(line); t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		link, ok := BareProxyLink(line)
		if !ok {
			return "", false
		}
		links = append(links, link)
	}
	return strings.Join(links, "\n"), len(links) > 1
}

// BareProxiesAsLinks переводит строки `http(s)://`, похожие на прокси, в схему
// прокси. Подписок в папке не бывает, поэтому спорить здесь не с чем; в корне
// такая строка остаётся сначала подпиской.
func BareProxiesAsLinks(input string) string {
	lines := strings.Split(input, "\n")
	for i, l := range lines {
		if link, ok := BareProxyLink(l); ok {
			lines[i] = link
		}
	}
	return strings.Join(lines, "\n")
}
