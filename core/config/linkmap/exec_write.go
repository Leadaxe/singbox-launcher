package linkmap

// Запись в тело узла: спор за путь по priority и merge.

import (
	"singbox-launcher/core/config/registry"
)

type writeMark struct {
	entry    string
	priority int
	decl     int
}

// pathOf — целевой путь записи с учётом карты по типу тела.
func (st *execState) pathOf(p *registry.Param) string {
	if p.MapsTo == nil {
		return ""
	}
	if p.MapsTo.Path != "" {
		return p.MapsTo.Path
	}
	if len(p.MapsTo.ByType) > 0 {
		return p.MapsTo.ByType[st.bodyType]
	}
	return ""
}

// write кладёт значение в тело, разрешая конфликт двух записей в один путь.
func (st *execState) write(entry, src string, raw, val interface{}, path string, priority, decl int, why string) {
	st.writeMerge(entry, src, raw, val, path, priority, decl, why, "")
}

func (st *execState) writeMerge(entry, src string, raw, val interface{}, path string, priority, decl int, why, merge string) {
	if !st.claim(entry, path, priority, decl, merge) {
		st.trace.Add(Event{
			Stage: StageField, Mapper: st.mapperName, Entry: entry,
			Src: src, Raw: raw, Val: val, Path: path, Act: ActSkip,
			Why: WhyLowerPriority(st.writtenBy[path].entry),
		})
		return
	}
	val = st.mergeInto(path, val, merge)
	act := ActWrite
	if _, exists := getPath(st.res.Body, path); exists {
		act = ActOverride
	}
	setPath(st.res.Body, path, val)
	st.trace.Add(Event{
		Stage: StageField, Mapper: st.mapperName, Entry: entry,
		Src: src, Raw: raw, Val: val, Path: path, Act: act, Why: orDash(why),
	})
}

// writeAssign — то же для присваивания из sets/implies (стадия трассы иная).
func (st *execState) writeAssign(entry string, val interface{}, path string, priority, decl int, why, merge string) {
	if !st.claim(entry, path, priority, decl, merge) {
		st.trace.Add(Event{
			Stage: StageSets, Mapper: st.mapperName, Entry: entry,
			Src: "-", Raw: nil, Val: val, Path: path, Act: ActSkip,
			Why: WhyLowerPriority(st.writtenBy[path].entry),
		})
		return
	}
	val = st.mergeInto(path, val, merge)
	act := ActWrite
	if _, exists := getPath(st.res.Body, path); exists {
		act = ActOverride
	}
	setPath(st.res.Body, path, val)
	st.trace.Add(Event{
		Stage: StageSets, Mapper: st.mapperName, Entry: entry,
		Src: "-", Raw: nil, Val: val, Path: path, Act: act, Why: orDash(why),
	})
}

// mergeInto исполняет `merge: append`/`prepend` — слияние со ЗНАЧЕНИЕМ,
// которое уже лежит в пути, а не его замену.
//
// Норма MAPPER_ENGINE.md §7: `merge` решает, что делать с ЗАНЯТЫМ путём, и
// `append`/`prepend` отличаются от `overwrite` ровно тем, что старое значение
// остаётся. Без этого обе формы вели себя как `overwrite`: multi-port из
// authority (`host:443,20000-30000`) молча вытеснялся диапазонами `?mport=`,
// и port-hopping терял половину диапазонов без единого кода.
//
// Сливаются только СПИСКИ: путь-скаляр списком не становится (это была бы
// смена типа тела), и у него побеждает пришедшее значение, как при
// `overwrite` — merge разрешает спор за путь, а не меняет его форму.
func (st *execState) mergeInto(path string, val interface{}, merge string) interface{} {
	if merge != "append" && merge != "prepend" {
		return val
	}
	prev, ok := getPath(st.res.Body, path)
	if !ok {
		return val
	}
	pl, ok1 := asValueList(prev)
	vl, ok2 := asValueList(val)
	if !ok1 || !ok2 {
		return val
	}
	out := make([]interface{}, 0, len(pl)+len(vl))
	if merge == "prepend" {
		out = append(out, vl...)
		out = append(out, pl...)
	} else {
		out = append(out, pl...)
		out = append(out, vl...)
	}
	return out
}

// claim решает, кто владеет путём.
//
// Норма MAPPER_ENGINE.md §7: `priority` (МЕНЬШЕ = раньше), при равном
// приоритете — порядок объявления, а что делать с ЗАНЯТЫМ путём, решает
// `merge` (`keep_first` по умолчанию). То есть первый писавший держит путь,
// пока пришедший позже явно не объявил `overwrite`.
//
// Правило «sets побеждает» неверно: побеждает не источник значения, а
// объявленный порядок.
func (st *execState) claim(entry, path string, priority, decl int, merge string) bool {
	prev, taken := st.writtenBy[path]
	if !taken {
		st.writtenBy[path] = &writeMark{entry: entry, priority: priority, decl: decl}
		return true
	}
	// Запись, которая по порядку ДОЛЖНА была идти раньше занявшей путь,
	// всё равно её перебивает: порядок исполнения и порядок объявления в
	// пределах одного прохода совпадают, поэтому сюда попадает только
	// селектор против записи прохода B — и он объявлен раньше.
	earlier := priority < prev.priority || (priority == prev.priority && decl < prev.decl)
	if earlier {
		st.writtenBy[path] = &writeMark{entry: entry, priority: priority, decl: decl}
		return true
	}
	switch merge {
	case "overwrite", "prepend", "append":
		st.writtenBy[path] = &writeMark{entry: entry, priority: priority, decl: decl}
		return true
	}
	return false
}
