// Package lxboxlink читает ссылки `lxbox://<действие>/<данные>`: подписка
// (sub) и сервер (node). Норма — contract/docs/BACKUP.md §13; ссылку на
// правила (rules) читает core/backup, запись у неё общая — Split.
package lxboxlink

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	// Scheme — схема ссылок L×Box.
	Scheme = "lxbox"

	ActionSub   = "sub"
	ActionNode  = "node"
	ActionRules = "rules"

	// MaxTextBytes — предел раскодированного текста, как у файла правил.
	MaxTextBytes = 5 << 20
	// MaxLinkBytes — предел самой ссылки при передаче между экземплярами:
	// MaxTextBytes в процентной записи (три знака на байт) с запасом.
	MaxLinkBytes = 3*MaxTextBytes + 4096
)

// Тексты отказов — общие с LxBox (BACKUP.md §13).
const (
	TextDamaged     = "This link is empty or damaged"                            // l10n-key
	TextNoAddress   = "This link has no subscription address"                    // l10n-key
	TextNodeIsSub   = "This link has a subscription address instead of a server" // l10n-key
	TextTooLarge    = "This link is too large"                                   // l10n-key
	TextUnsupported = "This link is not supported by this app version"           // l10n-key
)

// Error — отказ прочесть ссылку; Text переводит UI (locale.T).
type Error struct{ Text string }

func (e *Error) Error() string { return e.Text }

// Link — прочитанная ссылка на подписку или сервер.
type Link struct {
	Action string
	// URL, Name — подписка: адрес без имени и имя для показа.
	URL, Name string
	// Text — что отдать разбору вставки: у подписки адрес вместе с `#имя`.
	Text string
}

var (
	schemePrefix = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)
	spaces       = regexp.MustCompile(`\s+`)
	lineBreaks   = strings.NewReplacer("\r", "", "\n", "", "\t", "")
)

// Is — текст начинается со схемы lxbox.
func Is(text string) bool {
	s := strings.TrimSpace(text)
	return len(s) > len(Scheme) && strings.EqualFold(s[:len(Scheme)+1], Scheme+":")
}

// Split делит ссылку на действие (строчными) и данные. Читаются записи
// `lxbox://X/…`, `lxbox://X:…` и `lxbox:X:…`. ok=false — не ссылка lxbox.
func Split(text string) (action, data string, ok bool) {
	s := strings.TrimSpace(text)
	if !Is(s) {
		return "", "", false
	}
	s = strings.TrimPrefix(s[len(Scheme)+1:], "//")
	if i := strings.IndexAny(s, "/:"); i >= 0 {
		return strings.ToLower(s[:i]), strings.TrimSpace(s[i+1:]), true
	}
	return strings.ToLower(s), "", true
}

// Parse читает ссылку на подписку или сервер.
func Parse(text string) (Link, error) {
	action, data, ok := Split(text)
	if !ok {
		return Link{}, &Error{TextDamaged}
	}
	if action != ActionSub && action != ActionNode {
		return Link{}, &Error{TextUnsupported}
	}
	body, err := decode(data)
	if err != nil {
		return Link{}, err
	}
	if action == ActionNode {
		for _, line := range strings.Split(body, "\n") {
			if isHTTP(strings.TrimSpace(line)) {
				return Link{}, &Error{TextNodeIsSub}
			}
		}
		return Link{Action: action, Text: body}, nil
	}
	addr, name, hasName := strings.Cut(body, "#")
	addr = spaces.ReplaceAllString(addr, "")
	u, perr := url.Parse(addr)
	if !isHTTP(addr) || perr != nil || u.Hostname() == "" {
		return Link{}, &Error{TextNoAddress}
	}
	// Схема — строчными: разбор вставки сравнивает её побуквенно.
	addr = strings.ToLower(addr[:len(u.Scheme)]) + addr[len(u.Scheme):]
	l := Link{Action: action, URL: addr, Text: addr}
	name = strings.TrimSpace(lineBreaks.Replace(name))
	if hasName && name != "" {
		l.Text += "#" + name
		l.Name = name
		if dec, err := url.PathUnescape(name); err == nil && utf8.ValidString(dec) {
			l.Name = strings.TrimSpace(dec)
		}
	}
	return l, nil
}

func isHTTP(s string) bool {
	s = strings.ToLower(s)
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// decode — данные ссылки → текст (BACKUP.md §13 «Данные»).
func decode(data string) (string, error) {
	data = strings.TrimSpace(data)
	if schemePrefix.MatchString(data) {
		return limited(data)
	}
	data, outer, hasOuter := strings.Cut(data, "#")
	text := ""
	if strings.Contains(data, "%") {
		dec, err := url.PathUnescape(data)
		if err != nil || !utf8.ValidString(dec) {
			return "", &Error{TextDamaged}
		}
		data = strings.TrimSpace(dec)
		if schemePrefix.MatchString(data) {
			text = data
		}
	}
	if text == "" {
		clean := strings.NewReplacer("+", "-", "/", "_").Replace(spaces.ReplaceAllString(data, ""))
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(clean, "="))
		if err != nil || !utf8.Valid(raw) {
			return "", &Error{TextDamaged}
		}
		text = string(raw)
	}
	if strings.TrimSpace(text) == "" {
		return "", &Error{TextDamaged}
	}
	if single := strings.TrimSpace(text); hasOuter && outer != "" && !strings.Contains(text, "#") &&
		!strings.Contains(single, "\n") && schemePrefix.MatchString(single) {
		text = single + "#" + outer
	}
	return limited(text)
}

func limited(text string) (string, error) {
	if len(text) > MaxTextBytes {
		return "", &Error{TextTooLarge}
	}
	return text, nil
}
