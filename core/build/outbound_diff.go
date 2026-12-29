// Package build — File outbound_diff.go (SPEC 058-R-N).
//
// OutboundFieldDiff — field-level diff между form_value (юзерский edit) и
// merged_base (resolved template body + active preset patches).
//
// Используется Edit dialog'ом на Save: вычисляем минимальный USER patch
// который, applied поверх merged_base, даст form_value. Patch хранится в
// outbound.Updates[] с Ref=RefUser, всегда последним (см. sync reorder).
package build

import (
	"encoding/json"
	"reflect"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/template"
)

// OutboundFieldDiff возвращает map (patch) изменённых полей между form и base.
//
// Семантика по полям (SPEC 058 §"Field-level diff правила"):
//
//	tag            — immutable для referenced entries (изменения игнорируются)
//	type           — пишем, если задан с обеих сторон и отличается
//	filters        — equal → skip; иначе replace целиком
//	options        — per-key diff: пишем только изменённые/новые ключи;
//	                 отсутствующий в form ключ = "оверрайда нет" (берётся base);
//	                 удаление пишет вызывающий (markDeletedOptions)
//	addOutbounds   — slice equal (order matters here для простоты) → skip; иначе replace
//	preferredDefault — replace целиком
//	wizard         — replace целиком
//	comment        — equal → skip; пустая в form + non-empty в base → пишем "" явно
//
// Если diff пуст — возвращает nil (no-op Save → не создаём USER patch).
//
// Используется только для referenced entries. Для direct entries diff не нужен
// (body хранится inline, перезаписывается напрямую).
func OutboundFieldDiff(form, base configtypes.Direction) map[string]interface{} {
	patch := make(map[string]interface{})

	// Type — форма его не меняет, меняет вкладка JSON. Пустой с любой стороны
	// означает «тела нет», а не правку.
	if form.Type != "" && base.Type != "" && form.Type != base.Type {
		patch["type"] = form.Type
	}

	// Filters — equal? skip. Else replace целиком (map equality через reflect).
	if !outboundMapsEqual(form.Filters, base.Filters) {
		if form.Filters != nil {
			patch["filters"] = form.Filters
		} else {
			// Юзер очистил фильтры — пишем пустой map для override.
			patch["filters"] = map[string]interface{}{}
		}
	}

	// Options — per-key diff.
	if optDiff := mapDiff(form.Options, base.Options); len(optDiff) > 0 {
		patch["options"] = optDiff
	}

	// AddOutbounds — strict slice equal (order matters). Replace целиком при diff.
	if !stringSlicesEqual(form.AddOutbounds, base.AddOutbounds) {
		if form.AddOutbounds == nil {
			patch["addOutbounds"] = []interface{}{}
		} else {
			arr := make([]interface{}, len(form.AddOutbounds))
			for i, s := range form.AddOutbounds {
				arr[i] = s
			}
			patch["addOutbounds"] = arr
		}
	}

	// PreferredDefault — replace целиком.
	if !outboundMapsEqual(form.PreferredDefault, base.PreferredDefault) {
		if form.PreferredDefault != nil {
			patch["preferredDefault"] = form.PreferredDefault
		} else {
			patch["preferredDefault"] = map[string]interface{}{}
		}
	}

	// Comment — string equal. Если разный — пишем (включая пустую строку
	// для явного override non-empty base).
	if form.Comment != base.Comment {
		patch["comment"] = form.Comment
	}

	// SPEC 104. Выключения в diff'е нет: оно живёт в самой записи, его ставит
	// переключатель в списке Направлений. Имени тоже нет: у Направления его нет
	// вовсе (контракт 0.9.0), а тег правится не патчем, а переименованием со
	// сменой ссылок.

	// Auto — replace целиком: поля двойника связаны между собой, и
	// по-полевой diff мог бы записать смену режима без параметров пула.
	// nil в форме при непустой базе — это «пользователь выключил двойник»,
	// и такой diff обязан быть записан явно.
	if !reflect.DeepEqual(form.Auto, base.Auto) {
		if form.Auto != nil {
			patch["auto"] = form.Auto
		} else {
			patch["auto"] = nil
		}
	}

	if len(patch) == 0 {
		return nil
	}
	return patch
}

// outboundMapsEqual — deep equality для map[string]interface{}.
func outboundMapsEqual(a, b map[string]interface{}) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}

// mapDiff — возвращает per-key diff: ключи изменённых/новых значений из form.
//
// Ключи, присутствующие в base но отсутствующие в form, НЕ попадают в patch:
// patch — это набор оверрайдов поверх base, и отсутствие ключа означает
// "оверрайда нет" (значение берётся из base), а не "ключ удалён".
//
// Раньше здесь писался nil как tombstone "ключ удалён", но applyOutboundUpdate
// никогда этот контракт не реализовывал — он копировал nil как живое значение,
// и emitter выдавал "interval":null, на котором sing-box падал с
// `invalid duration ""` (issue #91). Отсутствие ключа само по себе ни о чём не
// говорит: импорт бэкапа не переносит часть опций вовсе. Удаление записывает
// тот, кто о нём знает, — правка записи человеком (EditDirection).
//
// Если diff пуст — nil.
func mapDiff(form, base map[string]interface{}) map[string]interface{} {
	if len(form) == 0 && len(base) == 0 {
		return nil
	}
	out := make(map[string]interface{})
	// Изменённые / новые keys.
	for k, v := range form {
		if bv, ok := base[k]; !ok || !reflect.DeepEqual(v, bv) {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// stringSlicesEqual — strict slice equality.
func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// UpsertUserPatch — обновляет/добавляет/удаляет USER patch в updates[] стеке.
// Если patch пуст (nil/empty) — удаляет existing USER entry (no-op Save).
// Если присутствует USER entry — replace (всегда один USER на outbound).
// Если отсутствует — append (sync.reorderUpdates переместит в конец).
//
// explicit — правку делает ЖИВОЙ пользователь через форму, а не миграция и
// не синхронизация. Только он позволяет отличить осознанную очистку поля от
// артефакта с тем же содержимым; по самому патчу это неразличимо, поэтому
// признак и приходит от вызывающего, а не угадывается здесь.
//
// Используется Edit dialog'ом после OutboundFieldDiff.
func UpsertUserPatch(updates []configtypes.OutboundUpdate, patch map[string]interface{}, explicit bool) []configtypes.OutboundUpdate {
	// Патч из одних «пустых» значений ({}, [], "") приходит в двух РАЗНЫХ
	// случаях, и различить их по содержимому невозможно — оно одинаковое:
	//
	//  1. артефакт: до SPEC 058 форма отдавала пустыми поля, которых
	//     пользователь не трогал. Такой патч затирал пресетный фильтр
	//     (russian → `!/(🇷🇺)/i` на proxy-out) и молча выпускал российский
	//     трафик через российский узел;
	//  2. осознанная очистка: пользователь стёр поле — например, убрал
	//     умолчание группы. Пустое значение здесь и есть правка.
	//
	// Раньше оба случая отбрасывались, и второй молча терялся: убранное
	// умолчание не сохранялось, форма показывала шаблонное значение снова, а
	// в конфиг уезжала мёртвая ссылка (`default: "proxy-out"` при составе
	// без proxy-out не давал ядру стартовать).
	//
	// Различает не содержимое, а происхождение. Сегодняшняя форма считает
	// diff против базы БЕЗ USER-патча, то есть пустое значение в её выводе
	// означает ровно «пользователь убрал то, что было». Помечаем такой патч
	// Explicit и сохраняем целиком; legacy-патчи флага не имеют и чистятся
	// как прежде — их снимает рубеж загрузки (state.sanitizeOutboundRefs).
	if !explicit {
		patch = dropEmptyOverrides(patch)
	}
	explicit = explicit && hasEmptyOverride(patch)
	// Remove existing USER patch (if any).
	out := make([]configtypes.OutboundUpdate, 0, len(updates)+1)
	for _, u := range updates {
		if u.Ref != configtypes.RefUser {
			out = append(out, u)
		}
	}
	// Append new USER patch if non-empty.
	if len(patch) > 0 {
		out = append(out, configtypes.OutboundUpdate{
			Ref:      configtypes.RefUser,
			Patch:    patch,
			Explicit: explicit,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// hasEmptyOverride — есть ли в патче хоть одно пустое значение, то есть
// «пользователь стёр поле».
//
// Именно наличие пустого, а не «все пустые»: очистка одного поля вместе с
// правкой другого — тот же осознанный ввод, и терять её нельзя.
func hasEmptyOverride(patch map[string]interface{}) bool {
	for k, v := range patch {
		switch t := v.(type) {
		case nil:
			// null у auto — «двойник выключен», осознанное значение, но не
			// очистка поля: оно и так переживает dropEmptyOverrides.
			if k != "auto" {
				return true
			}
		case string:
			if t == "" {
				return true
			}
		case map[string]interface{}:
			if len(t) == 0 || (k == "options" && len(nilKeys(t)) > 0) {
				return true
			}
		case []interface{}:
			if len(t) == 0 {
				return true
			}
		case []string:
			if len(t) == 0 {
				return true
			}
		}
	}
	return false
}

// nilKeys — ключи карты со значением null.
func nilKeys(m map[string]interface{}) []string {
	var out []string
	for k, v := range m {
		if v == nil {
			out = append(out, k)
		}
	}
	return out
}

// deletedOptions — ключи options, которые человек удалил: null в USER-патче с
// Explicit. Без Explicit null — след старых версий (issue #91) и ничего не
// значит.
func deletedOptions(updates []configtypes.OutboundUpdate) []string {
	for _, u := range updates {
		if u.Ref == configtypes.RefUser && u.Explicit {
			opts, _ := u.Patch["options"].(map[string]interface{})
			return nilKeys(opts)
		}
	}
	return nil
}

// markDeletedOptions — patch с null у ключей keys в options; прежние null
// уходят. Вход не меняется.
func markDeletedOptions(patch map[string]interface{}, keys []string) map[string]interface{} {
	opts, _ := patch["options"].(map[string]interface{})
	if len(keys) == 0 && len(nilKeys(opts)) == 0 {
		return patch
	}
	out := make(map[string]interface{}, len(patch)+1)
	for k, v := range patch {
		out[k] = v
	}
	next := make(map[string]interface{}, len(opts)+len(keys))
	for k, v := range opts {
		if v != nil {
			next[k] = v
		}
	}
	for _, k := range keys {
		next[k] = nil
	}
	if out["options"] = next; len(next) == 0 {
		delete(out, "options")
	}
	return out
}

// missingOptions — ключи base, которых в opts нет; null равен отсутствию.
func missingOptions(opts, base map[string]interface{}) []string {
	var out []string
	for k := range base {
		if opts[k] == nil {
			out = append(out, k)
		}
	}
	return out
}

// EditDirection готовит к записи тело cfg, которое человек задал Направлению
// existing в форме или на вкладке JSON. Запись по ссылке становится тонкой:
// отличия от шаблона или пресета ложатся USER-патчем, и удалённый ключ options
// тоже. Собственная остаётся телом; у группы пресета, пережившей его,
// удалённые ключи запоминаются тем же патчем: при включении пресета иначе не
// узнать, удалил ключ человек или его в записи и не было. По той же причине
// отмечается группа, у которой человек очистил всё (MarkOwnBody).
func EditDirection(cfg *configtypes.Direction, existing configtypes.Direction, td *template.TemplateData, target template.TargetSpec) {
	cfg.Ref = existing.Ref
	if cfg.Ref == "" {
		if len(existing.Updates) > 0 {
			// Содержимое USER-патча человек видел в теле и уже поправил там:
			// оставленный патч лёг бы поверх и отменил правку.
			cfg.Updates = UpsertUserPatch(existing.Updates, nil, false)
		}
		known := make(map[string]interface{}, len(existing.Options))
		for k, v := range existing.Options {
			known[k] = v
		}
		for _, k := range deletedOptions(existing.Updates) {
			known[k] = true
		}
		var keys []string
		preset, isPresetGroup := presetGroupOptions(td, cfg.Tag, target)
		for _, k := range missingOptions(cfg.Options, preset) {
			if known[k] != nil {
				keys = append(keys, k)
			}
		}
		cfg.Updates = withDeletedOptions(cfg.Updates, keys)
		if isPresetGroup {
			cfg.MarkOwnBody()
		}
		return
	}
	// Сравниваем с телом без USER-патча: он и есть результат этой правки.
	base := existing
	base.Updates = UpsertUserPatch(existing.Updates, nil, false)
	mergedBase := MergeOutboundUpdates(base, td, target)
	// Тело по ссылке ищется по тегу. Переименование рвёт эту связь, и в
	// config.json уехала бы заглушка без type (sing-box бракует весь конфиг).
	// То же — уже осиротевшая ссылка: сравнивать не с чем. В обоих случаях
	// запись становится собственной с тем телом, которое человек сохраняет.
	if cfg.Tag != existing.Tag || (td != nil && strings.TrimSpace(mergedBase.Type) == "") {
		cfg.Ref, cfg.Updates = "", nil
		return
	}
	patch := markDeletedOptions(OutboundFieldDiff(*cfg, mergedBase), missingOptions(cfg.Options, mergedBase.Options))
	cfg.Updates = UpsertUserPatch(base.Updates, patch, true)
	stripReferencedBody(cfg)
}

// EditedDirection — тело, которое сборка возьмёт для Направления existing, если
// сохранить cfg. Им пользуется Preview окна. existing nil — новое Направление.
func EditedDirection(cfg configtypes.Direction, existing *configtypes.Direction, td *template.TemplateData, target template.TargetSpec) configtypes.Direction {
	if existing == nil {
		return cfg
	}
	EditDirection(&cfg, *existing, td, target)
	return MergeOutboundUpdates(cfg, td, target)
}

// DirectionFormBase — то, чего форма Направления не показывает и потому берёт из
// его тела body: тип, комментарий, выключение, options, prefer_block. body nil —
// новое Направление: только ему prefer_block ставится самим лаунчером.
func DirectionFormBase(body *configtypes.Direction) configtypes.Direction {
	out := configtypes.Direction{Type: "selector", Options: map[string]interface{}{"interrupt_exist_connections": true}}
	if body == nil {
		out.PreferBlock = true
		return out
	}
	if body.Type != "" {
		out.Type = body.Type
	}
	out.Comment, out.Disabled, out.PreferBlock = body.Comment, body.Disabled, body.PreferBlock
	if body.Options != nil {
		out.Options = make(map[string]interface{}, len(body.Options))
		for k, v := range body.Options {
			out.Options[k] = v
		}
	}
	return out
}

// withDeletedOptions — стек, USER-патч которого помнит удалёнными ровно keys.
func withDeletedOptions(updates []configtypes.OutboundUpdate, keys []string) []configtypes.OutboundUpdate {
	user := configtypes.OutboundUpdate{}
	for _, u := range updates {
		if u.Ref == configtypes.RefUser {
			user = u
		}
	}
	if len(keys) == 0 && len(deletedOptions(updates)) == 0 {
		return updates
	}
	return UpsertUserPatch(updates, markDeletedOptions(user.Patch, keys), true)
}

// DirectionFromJSON — тело Направления existing по тексту вкладки JSON. Запись
// по ссылке показана там тонкой (tag, ref, updates), поэтому тело собирается
// из шаблона или пресета и USER-патча текста. Поле, дописанное рядом со
// ссылкой, заменяет поле пресета целиком, как у собственной записи: пустое или
// null очищает его, не названное остаётся прежним. Патчи пресетов в тексте не правятся. existing nil —
// новое Направление.
func DirectionFromJSON(raw []byte, existing *configtypes.Direction, td *template.TemplateData, target template.TargetSpec) (configtypes.Direction, error) {
	var cfg configtypes.Direction
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, err
	}
	if existing == nil || existing.Ref == "" {
		return cfg, nil
	}
	written := map[string]interface{}{}
	if err := json.Unmarshal(raw, &written); err != nil {
		return cfg, err
	}
	record := configtypes.Direction{Tag: existing.Tag, Ref: existing.Ref, Disabled: cfg.Disabled}
	var before map[string]interface{}
	for _, u := range existing.Updates {
		if u.Ref == configtypes.RefUser {
			before = u.Patch
		}
	}
	record.Updates = UpsertUserPatch(existing.Updates, nil, false)
	for _, u := range cfg.Updates {
		if u.Ref == configtypes.RefUser {
			// Изменённую правку написал человек: null в ней — удаление.
			// null в целиком заменяемых полях — то же, что пустое.
			if !reflect.DeepEqual(u.Patch, before) {
				u.Explicit = true
				for _, k := range []string{"filters", "preferredDefault"} {
					if v, ok := u.Patch[k]; ok && v == nil {
						u.Patch[k] = map[string]interface{}{}
					}
				}
			}
			record.Updates = append(record.Updates, u)
		}
	}
	body := MergeOutboundUpdates(record, td, target)
	has := func(field string) bool { _, ok := written[field]; return ok }
	if cfg.Type != "" {
		body.Type = cfg.Type
	}
	if has("options") {
		body.Options = cfg.Options
	}
	if has("filters") {
		body.Filters = cfg.Filters
	}
	if has("addOutbounds") {
		body.AddOutbounds = cfg.AddOutbounds
	}
	if has("preferredDefault") {
		body.PreferredDefault = cfg.PreferredDefault
	}
	if has("comment") {
		body.Comment = cfg.Comment
	}
	if has("auto") {
		body.Auto = cfg.Auto
	}
	body.Tag = cfg.Tag
	return body, nil
}

// dropEmptyOverrides убирает из патча ключи с пустым значением. Если после
// этого ничего не осталось — возвращает nil (патча нет).
//
// Пустым считаем: nil, пустую строку, пустой map, пустой слайс. Нулевые числа
// и false — НЕ пустые: `disabled:false` и `tolerance:0` — осмысленные
// значения (см. applyOutboundUpdatePatch).
func dropEmptyOverrides(patch map[string]interface{}) map[string]interface{} {
	if len(patch) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(patch))
	for k, v := range patch {
		switch t := v.(type) {
		case nil:
			// Явный null у auto — это «двойник выключен» (осознанно); у
			// остальных ключей null ничего не значит и выбрасывается.
			if k == "auto" {
				out[k] = v
			}
		case string:
			if t != "" {
				out[k] = v
			}
		case map[string]interface{}:
			// Вложенный объект чистится тем же правилом: `auto` несёт
			// pool_tolerance/tolerance пустыми, и они сериализуются в null
			// (omitempty на структуре не работает — Go опускает только
			// нулевые скаляры). Такой null в патче читается как правка,
			// которой пользователь не делал.
			if inner := dropEmptyOverrides(t); len(inner) > 0 {
				out[k] = inner
			}
		case []interface{}:
			if len(t) > 0 {
				out[k] = v
			}
		case []string:
			if len(t) > 0 {
				out[k] = v
			}
		default:
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
