package nodeflow

// Отложенные дописывания: requires с set и coerce_when.

import (
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/registry"
)

// deferredRule — отложенное правило: idx — длина warnings[] в момент, когда
// правило встретилось при обходе; apply исполняет его по готовому телу и
// возвращает код, если правило сработало.
type deferredRule struct {
	idx   int
	apply func() (Warning, bool)
}

// deferImply откладывает `requires … set`: поле path требует rq.Path, а его
// нет. Дописывается по готовому телу — только если само поле пережило обход
// (REALITY с негодным ключом снимается позже, и uTLS ему тогда не нужен).
func (s *sanitizer) deferImply(path string, rq registry.Relation) {
	s.deferred = append(s.deferred, deferredRule{idx: len(s.res.Warnings), apply: func() (Warning, bool) {
		if _, ok := lookupPath(s.cleanRoot, strings.Split(path, ".")); !ok {
			return Warning{}, false
		}
		target := strings.Split(rq.Path, ".")
		if v, ok := lookupPath(s.cleanRoot, target); ok && !isEmptyValue(v) {
			return Warning{}, false
		}
		if !setPath(s.cleanRoot, target, rq.Set) {
			return Warning{}, false
		}
		// Путь снова ЗАДАН: если его (или объект на пути к нему) сняло своё
		// правило, пометка снимается — иначе условия следующих отложенных
		// правил не увидели бы материализованного значения.
		for i := 1; i <= len(target); i++ {
			delete(s.dropped, strings.Join(target[:i], "."))
		}
		s.res.Implied = append(s.res.Implied, rq.Path)
		s.res.Repaired = append(s.res.Repaired, rq.Path)
		code := codeOr(rq.Code, "field_requires")
		return Warning{Code: code, Path: path,
			Params: s.declaredParams(code, map[string]string{"path": path, "requires": rq.Path})}, true
	}})
}

// deferCoerce откладывает `coerce_when`: значение v из списка правила
// меняется, только если условие верно на ГОТОВОМ теле и на пути всё ещё
// лежит то же значение.
func (s *sanitizer) deferCoerce(path string, f *registry.Field, v interface{}) {
	cw := f.CoerceWhen
	if cw == nil || cw.Value == nil || !inValues(cw.Values, v) {
		return
	}
	s.deferred = append(s.deferred, deferredRule{idx: len(s.res.Warnings), apply: func() (Warning, bool) {
		parts := strings.Split(path, ".")
		cur, ok := lookupPath(s.cleanRoot, parts)
		if !ok || !sameValue(v, cur) || !s.conditionHolds(cw.When) {
			return Warning{}, false
		}
		nv, ok := coerce(f, cw.Value)
		if !ok || !setPath(s.cleanRoot, parts, nv) {
			return Warning{}, false
		}
		s.res.Repaired = append(s.res.Repaired, path)
		code := cw.Code
		w := Warning{Code: code, Path: path, Params: s.declaredParams(code, map[string]string{"path": path})}
		if f.Secret {
			w.Value = maskedValue
		} else {
			w.Value = configtypes.TruncateWarningValue(displayValue(v))
		}
		return w, true
	}})
}

// applyDeferred исполняет отложенные правила в порядке обхода и ставит их
// коды туда, где они встали бы при обходе (порядок по body.order, PARSING_PRINCIPLES §6).
// У отбракованного узла тела нет — дописывать и менять нечего.
func (s *sanitizer) applyDeferred() {
	if s.res.Drop != nil || len(s.deferred) == 0 {
		return
	}
	s.final = true
	defer func() { s.final = false }()
	shift := 0
	for _, d := range s.deferred {
		w, ok := d.apply()
		if !ok || w.Code == "" {
			continue
		}
		key := w.Code + "\x00" + w.Path
		if s.seen[key] {
			continue
		}
		s.seen[key] = true
		at := d.idx + shift
		if at > len(s.res.Warnings) {
			at = len(s.res.Warnings)
		}
		s.res.Warnings = append(s.res.Warnings, Warning{})
		copy(s.res.Warnings[at+1:], s.res.Warnings[at:])
		s.res.Warnings[at] = w
		s.res.RepairWarnings = append(s.res.RepairWarnings, w)
		shift++
	}
}
