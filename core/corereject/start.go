package corereject

import (
	"regexp"
	"strings"
)

// startForm — отказ УЖЕ принятого конфига при запуске узла:
//
//	start service: post-start endpoint: post-start endpoint/wireguard[<tag>]: <text>
//
// Такой отказ узел не выключает и конфиг не пересобирает: причиной бывает и
// среда (порт занят, нет прав). Разбор нужен, чтобы назвать узел человеку.
var startForm = regexp.MustCompile(`(?:^|[\s:])(?:initialize|start|post-start|finish-start) (outbound|endpoint)/([a-z0-9_-]+)\[`)

// ipcLine — хвост текста WireGuard: ядро печатает настройки устройства (и
// ключи) построчно, а причину дописывает к последней.
var ipcLine = regexp.MustCompile(`^[a-z0-9_]+=\S*: (?:IPC error -?\d+: )?`)

// ParseStart — узел, который назвал отказ запуска; тег сопоставляется с тегами
// отправленного конфига по тем же правилам, что у Parse.
func ParseStart(out string, tags TagSet) (Rejection, bool) {
	if tags == nil {
		return Rejection{}, false
	}
	m := startForm.FindStringSubmatchIndex(out)
	if m == nil {
		return Rejection{}, false
	}
	rest := out[m[1]:]
	for cut := strings.LastIndex(rest, "]: "); cut >= 0; cut = strings.LastIndex(rest[:cut], "]: ") {
		if tag := rest[:cut]; tags.Has(tag) {
			text := strings.TrimSpace(rest[cut+len("]: "):])
			if i := strings.LastIndex(text, "\n"); i >= 0 {
				text = ipcLine.ReplaceAllString(strings.TrimSpace(text[i+1:]), "")
			}
			return Rejection{Kind: Kind(out[m[2]:m[3]]), Index: -1, Type: out[m[4]:m[5]], Tag: tag, Text: text}, true
		}
	}
	return Rejection{}, false
}
