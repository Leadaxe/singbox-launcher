package linkmap

import (
	"encoding/base64"
	"strings"
	"unicode/utf8"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/usererr"
)

// Файл исполняет распаковщик `label_records` (контракт 1.1.211,
// MAPPER_ENGINE §2.2): текст из записей «Метка: значение» → по объекту
// контейнера на запись → ссылка той секции, что ведёт `container.scheme`.
//
// Меток, заголовков и схем здесь нет: какая метка в какой ключ идёт, где
// начинается запись и что значит «значения нет», объявляет вид источника.

// unwrapLabelRecords — имя распаковщика.
const unwrapLabelRecords = "label_records"

// RecordWarn — предупреждение узла, выведенное из значений записи.
type RecordWarn struct {
	Code   string
	Params map[string]string
}

// RecordLink — исход одной записи документа.
type RecordLink struct {
	// Link — ссылка узла; пуста у отвергнутой записи.
	Link string
	// Code / Field — отказ: код и метка, которой не хватило.
	Code  string
	Field string
	// Excerpt — строки записи, которые прочитал распаковщик, «Метка: значение»
	// в порядке записи. Прочих строк в нём нет: исходник отказа хранится в
	// состоянии, а запись может нести то, чего правило не берёт.
	Excerpt string
	// Warnings — предупреждения узла.
	Warnings []RecordWarn
}

// Refused — запись отвергнута.
func (r RecordLink) Refused() bool { return r.Link == "" }

// recordLine — строка записи: метка и значение либо заголовок.
type recordLine struct {
	label, value string
	header       bool
	raw          string
}

// LabelRecordLinks — записи документа, если его вид объявлен распаковщиком
// `label_records`; ok == false — вид другой.
func LabelRecordLinks(set *registry.MapperSet, text string) ([]RecordLink, bool) {
	if set == nil {
		return nil, false
	}
	kind, sel := SelectSource(set, NewContent(text))
	if sel.Index < 0 || kind.Unwrap != unwrapLabelRecords || kind.Records == nil {
		return nil, false
	}
	out, err := labelRecordLinks(set, kind, text)
	if err != nil {
		return nil, false
	}
	return out, true
}

// DocumentLinks — документ, который распаковщик движка печатает ссылками
// (`container_link` — одна, `label_records` — по записи), одним судом вида:
// путь тела подписки зовёт его на каждое тело, и второй проход детекта по
// телу на тысячи строк был бы лишним. ok == false — вид другой либо
// документ не распаковался.
func DocumentLinks(set *registry.MapperSet, text string) ([]RecordLink, bool) {
	if set == nil {
		return nil, false
	}
	kind, sel := SelectSource(set, NewContent(text))
	if sel.Index < 0 {
		return nil, false
	}
	switch kind.Unwrap {
	case unwrapContainerLink:
		link, err := containerLink(set, kind, text)
		if err != nil {
			return nil, false
		}
		return []RecordLink{{Link: link}}, true
	case unwrapLabelRecords:
		if kind.Records == nil {
			return nil, false
		}
		out, err := labelRecordLinks(set, kind, text)
		if err != nil {
			return nil, false
		}
		return out, true
	}
	return nil, false
}

func labelRecordLinks(set *registry.MapperSet, kind registry.SourceKind, text string) ([]RecordLink, error) {
	m, scheme, err := containerSection(set, kind)
	if err != nil {
		return nil, err
	}
	spec := kind.Records
	var out []RecordLink
	for _, rec := range splitRecords(spec, text) {
		out = append(out, buildRecord(m, scheme, kind, spec, rec))
	}
	if len(out) == 0 {
		return nil, usererr.Userf("the text has no server names")
	}
	return out, nil
}

// splitRecords режет текст на записи по строке Start; когда её в документе
// нет ни одной — по строке метки StartLabel (документ без заголовков).
func splitRecords(spec *registry.SourceRecords, text string) [][]recordLine {
	var lines []recordLine
	hasStart := false
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || hasAnyPrefix(line, spec.SkipPrefixes) {
			continue
		}
		rl := recordLine{raw: line}
		if line == spec.Start {
			rl.header, hasStart = true, true
		} else if i := strings.Index(line, spec.Separator); spec.Separator != "" && i > 0 {
			rl.label = strings.TrimSpace(line[:i])
			rl.value = strings.TrimSpace(line[i+len(spec.Separator):])
		} else {
			rl.header = true
		}
		lines = append(lines, rl)
	}
	opens := func(l recordLine) bool {
		if hasStart {
			// Строка начала — заголовок первого блока записи: `after` может
			// назвать и её.
			return l.header && l.raw == spec.Start
		}
		return spec.StartLabel != "" && !l.header && l.label == spec.StartLabel
	}
	var (
		out [][]recordLine
		cur []recordLine
	)
	for _, l := range lines {
		if opens(l) {
			if cur != nil {
				out = append(out, cur)
			}
			cur = []recordLine{l}
			continue
		}
		if cur != nil {
			cur = append(cur, l)
		}
	}
	if cur != nil {
		out = append(out, cur)
	}
	return out
}

func lookup(rec []recordLine, from, after string) (string, int) {
	start := 0
	if after != "" {
		start = -1
		for i, l := range rec {
			if l.header && l.raw == after {
				start = i + 1
				break
			}
		}
		if start < 0 {
			// Заголовка в записи нет (документ без заголовков) — метка
			// ищется по всей записи.
			start = 0
		}
	}
	for i := start; i < len(rec); i++ {
		if !rec[i].header && rec[i].label == from {
			return rec[i].value, i
		}
	}
	return "", -1
}

func isNoRecordValue(spec *registry.SourceRecords, v string) bool {
	if v == "" {
		return true
	}
	for _, e := range spec.Empty {
		if v == e {
			return true
		}
	}
	return false
}

func buildRecord(m *registry.Mapper, scheme string, kind registry.SourceKind, spec *registry.SourceRecords, rec []recordLine) RecordLink {
	used := map[int]bool{}
	value := func(from, after string) (string, bool) {
		v, i := lookup(rec, from, after)
		if i < 0 {
			return "", false
		}
		used[i] = true
		if isNoRecordValue(spec, v) {
			return "", false
		}
		return v, true
	}

	var res RecordLink
	obj := map[string]interface{}{}
	for _, f := range spec.Fields {
		if len(f.Parts) > 0 {
			var parts []string
			for _, p := range f.Parts {
				v, ok := value(p.From, p.After)
				if !ok {
					continue
				}
				if v, ok = decodeSteps(v, p.Decode); ok && v != "" {
					parts = append(parts, v)
				}
			}
			s := strings.Join(parts, f.Join)
			if s == "" {
				s = f.Fallback
			}
			if s != "" {
				obj[f.Key] = s
			}
			continue
		}
		v, ok := value(f.From, f.After)
		if !ok {
			if f.Required && res.Code == "" {
				res.Code, res.Field = spec.MissingCode, f.From
				if f.MissingCode != "" {
					res.Code = f.MissingCode
				}
			}
			continue
		}
		if f.Map != nil {
			mv, hit := f.Map[v]
			if !hit {
				continue
			}
			v = mv
		}
		if f.Format != "" {
			v = strings.ReplaceAll(f.Format, "{}", v)
		}
		obj[f.Key] = v
	}
	for _, w := range spec.Warnings {
		v, i := lookup(rec, w.From, w.After)
		if i < 0 {
			continue
		}
		used[i] = true
		if isNoRecordValue(spec, v) || containsString(w.Unless, v) {
			continue
		}
		rw := RecordWarn{Code: w.Code}
		if w.Param != "" {
			rw.Params = map[string]string{w.Param: v}
		}
		res.Warnings = append(res.Warnings, rw)
	}

	var ex []string
	for i, l := range rec {
		if used[i] || (i == 0 && l.header) {
			ex = append(ex, l.raw)
		}
	}
	res.Excerpt = strings.Join(ex, "\n")

	if res.Code != "" {
		res.Warnings = nil
		return res
	}
	link, err := containerLinkOf(m, scheme, kind, obj)
	if err != nil {
		// Объект ссылкой не выразился — отказ формы, а не пропажа записи.
		res.Code = "form_unrecognized"
		return res
	}
	res.Link = link
	return res
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// decodeSteps применяет шаги `decode` части по порядку.
func decodeSteps(v string, steps []string) (string, bool) {
	for _, step := range steps {
		switch {
		case step == "base64":
			raw, err := decodeBase64Loose(v)
			if err != nil || !utf8.Valid(raw) {
				return "", false
			}
			v = string(raw)
		case strings.HasPrefix(step, "before:"):
			sep := strings.TrimPrefix(step, "before:")
			i := strings.Index(v, sep)
			if sep == "" || i <= 0 {
				return "", false
			}
			v = v[:i]
		case step == "flag":
			f, ok := regionFlag(v)
			if !ok {
				return "", false
			}
			v = f
		default:
			return "", false
		}
	}
	return v, true
}

// decodeBase64Loose — base64 стандартного или url-алфавита, с выравниванием
// `=` и без него.
func decodeBase64Loose(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	trimmed := strings.TrimRight(s, "=")
	if raw, err := base64.RawStdEncoding.DecodeString(trimmed); err == nil {
		return raw, nil
	}
	return base64.RawURLEncoding.DecodeString(trimmed)
}

// regionFlag — флаг из двухбуквенного кода страны (ISO 3166-1 alpha-2):
// буквы становятся региональными индикаторами Unicode.
func regionFlag(code string) (string, bool) {
	if len(code) != 2 {
		return "", false
	}
	var b strings.Builder
	for _, c := range strings.ToUpper(code) {
		if c < 'A' || c > 'Z' {
			return "", false
		}
		b.WriteRune(0x1F1E6 + (c - 'A'))
	}
	return b.String(), true
}
