package linkmap

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"singbox-launcher/core/config/registry"
)

// applyFold — свёртка массива объектов в поля тела (Param.Fold, контракт
// 1.1.202, MAPPER_ENGINE §4b). Схем движок не знает: что разложить, куда и с
// какими границами, говорит таблица. Первый потребитель — шум Xray freedom
// (`settings.noises`) → поля AmneziaWG у wireguard.
//
// Порядок нормативен (одинаков у обоих движков):
//  1. элементы обходятся по порядку массива;
//  2. элемент без случая (`cases`), ключ вне `carry`, нечитаемое значение,
//     элемент сверх `spread.to` — потеря; на узел один код on_lost;
//  3. spread пишет каждый прочитанный элемент в следующее свободное поле;
//     значение длиннее max_len — поле не пишется, код on_invalid, слот не
//     занят;
//  4. stats пишет тройку целиком после обхода или не пишет (код on_invalid).
func (st *execState) applyFold(e *Entry) {
	f := e.Param.Fold
	raw, ok := st.space.LookupRaw(f.From)
	if !ok {
		return
	}
	items, ok := raw.([]interface{})
	if !ok || len(items) == 0 {
		return
	}
	carry := make(map[string]bool, len(f.Carry))
	for _, k := range f.Carry {
		carry[strings.ToLower(k)] = true
	}
	lost, invalid := false, false

	type stat struct {
		n, lo, hi int
		seen      bool
	}
	stats := map[*registry.FoldStats]*stat{}
	// statsOrder — порядок первой встречи в массиве: несколько stats одной
	// записи пишутся в нём (§4b), а не в порядке обхода карты.
	var statsOrder []*registry.FoldStats
	slotsUsed := map[*registry.FoldSpread]int{}

	for _, it := range items {
		obj, ok := it.(map[string]interface{})
		if !ok {
			lost = true
			continue
		}
		for k := range obj {
			if !carry[strings.ToLower(k)] {
				lost = true // delay и прочие ключи элемента
			}
		}
		kind := strings.ToLower(strings.TrimSpace(toString(obj[f.Key])))
		c := foldCase(f.Cases, kind)
		if c == nil {
			lost = true
			continue
		}
		val := strings.TrimSpace(toString(obj[f.Item]))
		switch {
		case c.Spread != nil:
			sp := c.Spread
			if val == "" || (sp.Pattern != "" && !regexp.MustCompile(sp.Pattern).MatchString(val)) {
				lost = true
				continue
			}
			// max_len — в символах (code point), не в байтах (§4b).
			if sp.MaxLen > 0 && utf8.RuneCountInString(val) > sp.MaxLen {
				invalid = true
				continue
			}
			path := st.nextFreeSlot(sp.To, slotsUsed[sp])
			if path == "" {
				lost = true
				continue
			}
			slotsUsed[sp] = foldSlotIndex(sp.To, path) + 1
			st.write(e.Name, f.From, val, strings.ReplaceAll(sp.Template, "{}", val), path, e.Param.Priority, e.Decl, "")
		case c.Stats != nil:
			lo, hi, ok := parseFoldRange(val)
			if !ok {
				lost = true
				continue
			}
			s := stats[c.Stats]
			if s == nil {
				s = &stat{}
				stats[c.Stats] = s
				statsOrder = append(statsOrder, c.Stats)
			}
			if !s.seen || lo < s.lo {
				s.lo = lo
			}
			if !s.seen || hi > s.hi {
				s.hi = hi
			}
			s.n++
			s.seen = true
		default:
			lost = true
		}
	}

	for _, spec := range statsOrder {
		s := stats[spec]
		if !s.seen {
			continue
		}
		if (spec.CountMin > 0 && s.n < spec.CountMin) || (spec.CountMax > 0 && s.n > spec.CountMax) ||
			s.lo > s.hi || (spec.MaxValue > 0 && s.hi > spec.MaxValue) {
			invalid = true
			continue
		}
		for _, w := range []struct {
			path string
			v    int
		}{{spec.Count, s.n}, {spec.Min, s.lo}, {spec.Max, s.hi}} {
			if w.path != "" {
				st.write(e.Name, f.From, w.v, w.v, w.path, e.Param.Priority, e.Decl, "")
			}
		}
	}

	if lost {
		if code := codeOf(f.OnLost); code != "" {
			st.note(code, paramsOf(f.OnLost))
		}
	}
	if invalid {
		if code := codeOf(f.OnInvalid); code != "" {
			st.note(code, paramsOf(f.OnInvalid))
		}
	}
}

func foldCase(cases map[string]*registry.FoldCase, kind string) *registry.FoldCase {
	for k, c := range cases {
		if strings.EqualFold(k, kind) {
			return c
		}
	}
	return nil
}

// nextFreeSlot — первое поле из to, начиная с from, которое в теле ещё не
// задано и не занято другой записью этого прохода.
func (st *execState) nextFreeSlot(to []string, from int) string {
	for i := from; i < len(to); i++ {
		path := to[i]
		if _, taken := st.writtenBy[path]; taken {
			continue
		}
		if _, exists := getPath(st.res.Body, path); exists {
			continue
		}
		return path
	}
	return ""
}

func foldSlotIndex(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

// parseFoldRange — «N» или «A-B» в неотрицательных целых. «A-B» с A > B
// читается как есть: границы сводки судит stats (jmin > jmax → тройка
// снимается с кодом), а не разбор.
func parseFoldRange(s string) (lo, hi int, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, false
	}
	if i := strings.IndexByte(s, '-'); i > 0 {
		a, err1 := strconv.Atoi(strings.TrimSpace(s[:i]))
		b, err2 := strconv.Atoi(strings.TrimSpace(s[i+1:]))
		if err1 != nil || err2 != nil || a < 0 || b < 0 {
			return 0, 0, false
		}
		return a, b, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, 0, false
	}
	return n, n, true
}
