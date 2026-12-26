package emojitag

import "strings"

// Leading отделяет эмодзи от имени для показа в строке списка: он один во всём
// имени и стоит первым. Тогда слева направо читается ровно то, что записано.
//
// ok=false — имя показывают целиком: эмодзи нет, их несколько, он не первый
// или кроме него в имени ничего нет. Это только показ: тег остаётся прежним.
func Leading(name string) (emoji, rest string, ok bool) {
	runes := []rune(strings.TrimSpace(name))
	first, count := 0, 0
	for i := 0; i < len(runes); {
		n := clusterLen(runes[i:])
		if n == 0 {
			i++
			continue
		}
		count++
		if i == 0 {
			first = n
		}
		i += n
	}
	if count != 1 || first == 0 {
		return "", name, false
	}
	rest = strings.TrimSpace(string(runes[first:]))
	if rest == "" {
		return "", name, false
	}
	return string(runes[:first]), rest, true
}

// clusterLen — сколько рун занимает эмодзи в начале строки; 0 — его там нет.
// Флаг, эмодзи с оттенком, составное (через U+200D) и цифра в рамке — одно.
func clusterLen(r []rune) int {
	if len(r) >= 2 && isRegionalIndicator(r[0]) && isRegionalIndicator(r[1]) {
		return 2
	}
	if len(r) >= 3 && (r[0] >= '0' && r[0] <= '9' || r[0] == '#' || r[0] == '*') && r[1] == 0xFE0F && r[2] == 0x20E3 {
		return 3
	}
	if len(r) == 0 || !isEmojiRune(r[0]) {
		return 0
	}
	n := 1
	for n < len(r) {
		switch {
		case isEmojiModifier(r[n]), r[n] >= 0xE0020 && r[n] <= 0xE007F: // оттенок; буквы флагов Англии и Шотландии
			n++
		case r[n] == 0x200D && n+1 < len(r):
			n += 2
		default:
			return n
		}
	}
	return n
}
