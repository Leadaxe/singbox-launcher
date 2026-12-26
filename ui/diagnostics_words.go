// File diagnostics_words.go — слова окна Diagnostics для того, что приходит
// готовым текстом: ошибки сети и имена готовых адресов.
package ui

import (
	"strings"
	"unicode"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
)

// diagErrorText — известная ошибка сети словами; незнакомая — как пришла.
func diagErrorText(text string) string {
	if words := diagErrorWords(text); words != "" {
		return words
	}
	return text
}

// diagErrorLine — то же отдельной строкой, с заглавной буквы.
func diagErrorLine(text string) string {
	words := []rune(diagErrorWords(text))
	if len(words) == 0 {
		return text
	}
	words[0] = unicode.ToUpper(words[0])
	return string(words)
}

// diagFailedAt — на каком этапе сбой и почему; незнакомая ошибка ядра остаётся
// в раскрытом этапе.
func diagFailedAt(step, err string) string {
	if words := diagErrorWords(err); words != "" {
		return locale.Tf("Failed at “%s”: %s", step, words)
	}
	return locale.Tf("Failed at “%s”", step)
}

// diagErrorWords — "", если ошибка незнакома.
func diagErrorWords(text string) string {
	low := strings.ToLower(text)
	has := func(tails ...string) bool {
		for _, t := range tails {
			if strings.Contains(low, t) {
				return true
			}
		}
		return false
	}
	switch {
	case has("no such host", "nxdomain", "name error"):
		return locale.T("name not found")
	case text == "REFUSED", has("query refused"):
		return locale.T("refused")
	case has("connection refused", "actively refused"):
		return locale.T("connection refused")
	case has("connection reset", "forcibly closed"):
		return locale.T("connection reset")
	case has("i/o timeout", "deadline exceeded", "timed out", "handshake timeout"):
		return locale.T("no answer in time")
	}
	return ""
}

// diagTargetName — имя готового адреса: слова переводятся, названия — нет.
func diagTargetName(t services.DiagnosticsTarget) string {
	switch t.Label {
	case "Cloudflare trace (hostname)":
		return locale.T("Cloudflare trace (hostname)")
	case "IP & location":
		return locale.T("IP & location")
	case "IP info":
		return locale.T("IP info")
	case "IP & provider (ip.wtf)":
		return locale.T("IP & provider (ip.wtf)")
	case "stunprotocol.org (NAT type)":
		return locale.T("stunprotocol.org (NAT type)")
	case "VoIPgate (NAT type)":
		return locale.T("VoIPgate (NAT type)")
	}
	return t.Label
}
