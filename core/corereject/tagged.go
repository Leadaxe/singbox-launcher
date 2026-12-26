package corereject

import (
	"regexp"
	"strings"
)

// Третья форма отказа (контракт 1.1.272, PARSING_PRINCIPLES §9.1): ядро 1.15 судит
// часть настроек до создания узлов, и вид записи стоит без индекса и типа:
//
//	endpoint[<tag>]: profile cloudflare requires private_key
//
// Опознавательного слова, как `initialize`, у неё нет, а `outbound[…]: ` бывает и
// внутри чужого тега или текста. Поэтому форма признаётся только в самом начале
// отказа: перед ней — метка уровня в журнале и известные обёртки ядра.
const leadPrefix = `^(?:.*?\bFATAL(?:\[\d+\])? )?(?:(?:start or reload|create|start|reload) service: )*`

var taggedLead = regexp.MustCompile(leadPrefix + `(outbound|endpoint)\[`)

// parseTaggedLine — строка третьей формы; found — это она. Тег — от самого
// длинного к самому короткому, как у Parse; пустой — ни один не наш.
func parseTaggedLine(line string, tags TagSet) (r Rejection, found bool) {
	m := taggedLead.FindStringSubmatchIndex(line)
	if m == nil {
		return Rejection{}, false
	}
	rest := line[m[1]:]
	for cut := strings.LastIndex(rest, "]: "); cut >= 0; cut = strings.LastIndex(rest[:cut], "]: ") {
		if tag := rest[:cut]; tags.Has(tag) {
			return Rejection{Kind: Kind(line[m[2]:m[3]]), Index: -1, Tag: tag, Text: rest[cut+len("]: "):]}, true
		}
	}
	return Rejection{}, strings.Contains(rest, "]: ")
}
