package nodeflow

import (
	"encoding/hex"
	"encoding/json"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/core/config/registry"
)

// Строка из тегов `<имя аргумент>` — атрибут `line_tags` поля (контракт 1.1.271).
//
// Ядро читает такую строку только при запуске, и одна негодная роняет весь
// конфиг. Запись узла не меняется: тег, незнакомый этому ядру, может знать
// следующее. Строку, которую ядро не прочтёт, снимает сборка — полевой гейт
// (GateForCore), а у готового конфига StripLinesForCore.

// badLineTag — первый тег строки v, который ядро core не примет; ok — примет всё.
// core == nil — судить без ядра: негодно лишь то, чего не примет ни одно.
func badLineTag(rule *registry.LineTags, v interface{}, core *CoreInfo) (tag string, ok bool) {
	line, isString := v.(string)
	if !isString {
		return "", true // не строка — дело типа поля
	}
	if strings.Contains(line, "\n") {
		// Устройство читает настройки построчно: остаток стал бы другой настройкой.
		return `\n`, false
	}
	for rest := line; ; {
		_, after, found := strings.Cut(rest, "<")
		if !found {
			return "", true
		}
		inner, tail, closed := strings.Cut(after, ">")
		if !closed {
			return shortTag("<" + after), false
		}
		if !lineTagFits(rule, strings.Fields(inner), core) {
			return shortTag("<" + inner + ">"), false
		}
		rest = tail
	}
}

func lineTagFits(rule *registry.LineTags, fields []string, core *CoreInfo) bool {
	if len(fields) == 0 {
		return false
	}
	tag, known := rule.Tags[fields[0]]
	if !known || (core != nil && !coreSince(core.Version, tag.Since)) {
		return false
	}
	arg := ""
	if len(fields) > 1 {
		arg = fields[1]
	}
	switch tag.Arg {
	case "none":
		return arg == ""
	case "hex":
		data, err := hex.DecodeString(strings.TrimPrefix(arg, "0x"))
		return err == nil && len(data) > 0
	case "length":
		n, err := strconv.Atoi(arg)
		return err == nil && n >= 0 && n <= lineTagMax(rule, core)
	}
	return true
}

// lineTagMax — предел длины: у старых ядер на отдельных ОС он ниже общего.
func lineTagMax(rule *registry.LineTags, core *CoreInfo) int {
	limit := rule.MaxLength
	if core == nil || (core.Version != "" && CoreAtLeast(core.Version, rule.OldCores.Below)) {
		return limit
	}
	goos := core.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	if m, ok := rule.OldCores.MaxLength[goos]; ok && m < limit {
		limit = m
	}
	return limit
}

// coreSince — знает ли ядро version то, что появилось в версиях since: линия ядра
// («1.15») → первая версия этой линии. Пусто — знает любое. Линия новее всех
// названных знает, не названная старше — нет; неизвестная версия — нет: ошибиться
// значит оставить человека без VPN.
func coreSince(version string, since map[string]string) bool {
	if len(since) == 0 {
		return true
	}
	version = KnownVersion(version)
	if version == "" {
		return false
	}
	base, _, _ := splitCoreVersion(version)
	if len(base) < 2 {
		return false
	}
	line := strconv.Itoa(base[0]) + "." + strconv.Itoa(base[1])
	if first, ok := since[line]; ok {
		return CoreAtLeast(version, first)
	}
	for _, first := range since {
		if !CoreAtLeast(version, first) {
			return false
		}
	}
	return true
}

func shortTag(s string) string {
	if r := []rune(s); len(r) > 24 {
		return string(r[:24]) + "…"
	}
	return s
}

// RemovedLine — строка, с которой ядро конфиг не запустит: путь поля и тег.
type RemovedLine struct{ Path, Tag string }

// LinesToRemove — строки тела узла, которые сборка под ядро core не пишет, по
// порядку путей.
func LinesToRemove(scheme string, body map[string]interface{}, core CoreInfo) []RemovedLine {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	var out []RemovedLine
	reg.WalkPresent(scheme, body, func(path string, f *registry.Field, v interface{}) {
		if f.LineTags == nil {
			return
		}
		if tag, ok := badLineTag(f.LineTags, v, &core); !ok {
			out = append(out, RemovedLine{path, tag})
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// StripLinesForCore — то же у готового конфига, который исполнит ядро версии
// version: собран он мог быть под другое. root правится на месте; возвращаются
// пары «тег узла: путь тег».
func StripLinesForCore(root map[string]json.RawMessage, version string) []string {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	core := CoreInfo{Version: KnownVersion(version)}
	var notes []string
	for _, section := range []string{"endpoints", "outbounds"} {
		list := rawList(root[section])
		changed := false
		for i, raw := range list {
			body, ok := decodeObject(raw)
			if !ok {
				continue
			}
			typ, _ := body["type"].(string)
			scheme, known := reg.NodeSchemeForSingboxType(typ)
			if !known {
				continue
			}
			lines := LinesToRemove(scheme, body, core)
			if len(lines) == 0 {
				continue
			}
			paths := make([]string, 0, len(lines))
			tag, _ := body["tag"].(string)
			for _, l := range lines {
				paths = append(paths, l.Path)
				notes = append(notes, tag+": "+l.Path+" "+l.Tag)
			}
			if out, err := deleteJSONPaths(raw, paths); err == nil {
				list[i], changed = out, true
			}
		}
		if changed {
			setList(root, section, list)
		}
	}
	return notes
}
