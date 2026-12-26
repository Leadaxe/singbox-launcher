package services

// Проверка чисел общих настроек лаунчера: одна у вкладки Settings и у PATCH
// /settings Debug API.

import (
	"strconv"
	"strings"
	"time"

	"singbox-launcher/core/config/configtypes"
)

// ValidDefaultReload — «интервал по умолчанию»: пусто или длительность вида 4h,
// 30m больше нуля.
func ValidDefaultReload(text string) bool {
	if text = strings.TrimSpace(text); text == "" {
		return true
	}
	d, err := time.ParseDuration(text)
	return err == nil && d > 0
}

// ParseDefaultMaxNodes — «кап узлов по умолчанию»: пусто — 0 (встроенный),
// больше потолка парсера — сам потолок и clamped. ok false — не положительное
// число.
func ParseDefaultMaxNodes(text string) (n int, clamped, ok bool) {
	if text = strings.TrimSpace(text); text == "" {
		return 0, false, true
	}
	n, err := strconv.Atoi(text)
	if err != nil || n <= 0 {
		return 0, false, false
	}
	if n > configtypes.MaxNodesPerSubscription {
		return configtypes.MaxNodesPerSubscription, true, true
	}
	return n, false, true
}

// LooksLikeUUID — 8-4-4-4-12 шестнадцатеричных цифр. Версию и вариант
// провайдеры не проверяют, поэтому и здесь не проверяются.
func LooksLikeUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			isHex := (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
			if !isHex {
				return false
			}
		}
	}
	return true
}
