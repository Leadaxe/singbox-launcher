package corereject

import (
	"regexp"
	"strings"
)

// Четвёртая форма отказа (контракт 1.1.274, PARSING_PRINCIPLES §9.1): цепочку ядро
// разворачивает до создания узлов и о негодной говорит без вида записи:
//
//	chain <tag>: position 1: q-ss: decode shadowsocks options: …
//
// Как и у третьей, признаётся только начало отказа; тег обязан принадлежать цепочке
// отправленного конфига.
var chainLead = regexp.MustCompile(leadPrefix + `chain `)

// parseChainLine — строка четвёртой формы; found — это она. Тег — от самого
// длинного к самому короткому; пустой — ни одна цепочка не наша.
func parseChainLine(line string, tags TagSet, chains map[string]bool) (r Rejection, found bool) {
	at := chainLead.FindStringIndex(line)
	if at == nil {
		return Rejection{}, false
	}
	rest := line[at[1]:]
	for cut := strings.LastIndex(rest, ": "); cut >= 0; cut = strings.LastIndex(rest[:cut], ": ") {
		if tag := rest[:cut]; chains[tag] && tags.Has(tag) {
			return Rejection{Kind: KindOutbound, Index: -1, Type: "chain", Tag: tag, Text: rest[cut+len(": "):]}, true
		}
	}
	return Rejection{}, strings.Contains(rest, ": ")
}
