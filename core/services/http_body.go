package services

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// IsTextualContentType — тип тела, который имеет смысл рисовать текстом:
// text/*, а также json, xml, javascript и x-www-form-urlencoded. Пустой тип
// считается текстом (сервер его не прислал) — решает содержимое.
func IsTextualContentType(contentType string) bool {
	t := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if t == "" {
		return true
	}
	return strings.HasPrefix(t, "text/") ||
		strings.Contains(t, "json") ||
		strings.Contains(t, "xml") ||
		strings.Contains(t, "javascript") ||
		strings.Contains(t, "x-www-form-urlencoded")
}

// IsBinaryBody — тело не рисуется: нетекстовый Content-Type, NUL-байт или
// невалидный UTF-8. У обрезанного тела хвост мог разрезать многобайтный
// символ — его перед проверкой отбрасываем, чтобы не принять текст за бинарь.
func IsBinaryBody(contentType string, body []byte, truncated bool) bool {
	if !IsTextualContentType(contentType) {
		return true
	}
	if truncated {
		body = body[:utf8SafeEnd(body)]
	}
	if bytes.IndexByte(body, 0) >= 0 {
		return true
	}
	return !utf8.Valid(body)
}

// utf8SafeEnd — длина без незавершённой многобайтной последовательности в хвосте.
func utf8SafeEnd(b []byte) int {
	end := len(b)
	i := end - 1
	cont := 0
	for i >= 0 && cont < 3 && b[i]&0xC0 == 0x80 {
		i--
		cont++
	}
	if i >= 0 && b[i]&0xC0 == 0xC0 {
		end = i
	}
	return end
}
