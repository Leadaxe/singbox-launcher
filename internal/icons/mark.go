package icons

import (
	"strings"

	"fyne.io/fyne/v2"
)

// marks — знаки, которые код ставит в начало готовой строки, когда уровень
// едет вместе с текстом (подстрока узла, строка списка, отчёт).
var marks = []struct {
	mark string
	icon fyne.Resource
}{
	{"❌", Error},
	{"✖", Error},
	{"✗", Error},
	{"⚠", Warning},
	{"✔", OK},
	{"✓", OK},
	{"📁", themedDim("folder")},
}

// SplitMark отделяет знак в начале строки: значок набора и текст без знака.
// Знака нет — nil и строка как есть. Для показа: сама строка со знаком нужна
// там, где значок не поставить, — в подсказке, в буфере обмена, в журнале.
func SplitMark(text string) (fyne.Resource, string) {
	for _, m := range marks {
		if rest := strings.TrimPrefix(text, m.mark); rest != text {
			return m.icon, strings.TrimLeft(strings.TrimPrefix(rest, "\uFE0F"), " ")
		}
	}
	return nil, text
}
