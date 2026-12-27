package icons

import (
	"strings"

	"fyne.io/fyne/v2"

	"singbox-launcher/internal/locale"
)

// Знаки режима группы. Группа описывает себя одной строкой («<знак> [4]
// failover ‣ узел»), и режим едет в её начале. Это коды из области частного
// использования Unicode: в именах узлов их не бывает, и сами по себе они не
// показываются — SplitMark меняет их на значок.
const (
	MarkFastest  = "\uE101"
	MarkHold     = "\uE102"
	MarkFailover = "\uE103"
	MarkBalancer = "\uE104"
	MarkManual   = "\uE105"
)

// MarkSubscription — подписка в списке рядом с папками: папка со ссылкой внутри.
const MarkSubscription = "\uE106"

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
	{MarkSubscription, themedDim("folder-link")},
	{MarkFastest, themedDim("mode-fastest")},
	{MarkHold, themedDim("mode-hold")},
	{MarkFailover, themedDim("mode-failover")},
	{MarkBalancer, themedDim("mode-balancer")},
	{MarkManual, themedDim("mode-manual")},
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

// MarkTip — подсказка к значку, которым SplitMark заменит знак в начале строки:
// режим группы словом. Пусто — подсказка не нужна.
func MarkTip(text string) string {
	switch {
	case strings.HasPrefix(text, MarkFastest):
		return locale.T("fastest")
	case strings.HasPrefix(text, MarkHold):
		return locale.T("hold")
	case strings.HasPrefix(text, MarkFailover):
		return locale.T("failover")
	case strings.HasPrefix(text, MarkBalancer):
		return locale.T("balancer")
	case strings.HasPrefix(text, MarkManual):
		return locale.T("manual choice")
	}
	return ""
}
