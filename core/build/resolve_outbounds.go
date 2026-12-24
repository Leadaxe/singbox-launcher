// Package build — File resolve_outbounds.go (SPEC 057/058-R-N).
//
// Resolver для outbounds — параллельно resolve_dns.go / resolve_route.go.
// Pure func: state.connections.outbounds[] + template → merged view с meta-info.
//
// **Принципы (SPEC 058-R-N STATE_AS_TEMPLATE_DIFF):**
//
//	state.connections.outbounds[] entries делятся на:
//	  - **Direct** (Ref="")          — self-contained body живёт inline в state.
//	  - **Referenced template** (Ref="#TEMPLATE#") — body live из
//	    template.parser_config.outbounds[tag].
//	  - **Referenced preset** (Ref="<preset_id>") — body live из
//	    template.presets[id].outbounds (mode=add) для этого tag.
//
//	Updates[] стек применяется поверх resolved base в order:
//	  - preset patches (mode=update) — в rule order
//	  - USER patch (ref="#USER#") — всегда последним
//
// **Build emit:** runtime path вызывает PrepareOutboundsForGenerator
// (SyncOutboundsWithTemplate → MergeOutboundUpdatesInPlace) до
// GenerateOutboundsFromParserConfig. Sync
// поддерживает state shape (template entries thin); Merge резолвит body из
// template для referenced entries и flatten'ит Updates[] стек в финальный body.
package build

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
)

// resolveBaseBody — для referenced entry возвращает base body из template/preset.
// Для direct entry возвращает ob как есть.
//
// Returns: (base, resolved). resolved=false означает referenced entry с broken
// ref (template tag исчез или preset disabled/missing); caller обычно дропает
// такие entries через sync. Body в этом случае = ob (degraded view для UI).
func resolveBaseBody(
	ob configtypes.Direction,
	tmplOutbounds []configtypes.Direction,
	presetByID map[string]*template.Preset,
	target template.TargetSpec,
) (configtypes.Direction, bool) {
	switch ob.Ref {
	case "":
		// Direct entry — body inline.
		return ob, true
	case configtypes.RefTemplate:
		// Referenced template — lookup body из template.parser_config.outbounds[tag].
		for _, t := range tmplOutbounds {
			if t.Tag == ob.Tag {
				base := t
				base.Ref = ob.Ref         // preserve ref в merged для UI metadata
				base.Updates = ob.Updates // preserve updates stack (will be applied)
				// SPEC 104: выключение — свойство ЗАПИСИ, а не тела. Тумблер в
				// списке Направлений пишет его в саму thin-запись, и терять его
				// вместе с телом нельзя: генератор увидел бы шаблонное «включено»
				// и собрал выключенное Направление (симптом: «(off) vpn ②» в
				// мастере, но группа в config.json и в Selector group).
				// В патчах ключа `disabled` нет: из старых его переносит в запись
				// загрузка (state.sanitizeOutboundRefs).
				base.Disabled = ob.Disabled
				return base, true
			}
		}
		return ob, false
	default:
		// Referenced preset — lookup body из template.presets[ref].outbounds[mode=add, tag].
		preset, ok := presetByID[ob.Ref]
		if !ok {
			return ob, false
		}
		base, ok := presetGroupBody(preset, ob.Tag, target)
		if !ok {
			return ob, false
		}
		base.Ref = ob.Ref
		base.Updates = ob.Updates
		// SPEC 104: выключение — свойство записи, см. ветку #TEMPLATE# выше.
		base.Disabled = ob.Disabled
		return base, true
	}
}

// presetGroupBody — тело группы tag, которую добавляет пресет. Единственный
// источник и для сборки (resolveBaseBody), и для сравнения с записью
// пользователя (bindDirectionToBase): посчитанные по-разному, они дали бы
// правку, которой человек не делал. Переменные — умолчания пресета: у записи
// состояния значений переменных нет.
func presetGroupBody(preset *template.Preset, tag string, target template.TargetSpec) (configtypes.Direction, bool) {
	entries, _ := ExpandPresetOutbounds(preset, nil, target)
	for _, entry := range entries {
		if entry.Mode == "add" && entry.Config.Tag == tag {
			return entry.Config, true
		}
	}
	return configtypes.Direction{}, false
}

// presetGroupOptions — options группы tag у первого пресета шаблона, который её
// добавляет, включён он или нет; false — такой группы нет ни у одного.
func presetGroupOptions(td *template.TemplateData, tag string, target template.TargetSpec) (map[string]interface{}, bool) {
	if td == nil {
		return nil, false
	}
	for i := range td.Presets {
		if body, ok := presetGroupBody(&td.Presets[i], tag, target); ok {
			return body.Options, true
		}
	}
	return nil, false
}

// applyUpdatesToBase — applies Updates[] stack к resolved base.
// Returns копию (не мутирует input).
func applyUpdatesToBase(base configtypes.Direction, updates []configtypes.OutboundUpdate) configtypes.Direction {
	merged := base
	merged.Updates = nil // metadata, не пишется в config.json

	for _, u := range updates {
		merged = applyOutboundUpdatePatch(merged, u.Patch, u.Ref == configtypes.RefUser)
		// Options здесь уже копия: патч с ключами options её создал.
		for _, k := range deletedOptions([]configtypes.OutboundUpdate{u}) {
			delete(merged.Options, k)
		}
	}
	return merged
}

// MergeOutboundUpdates — exported wrapper для per-entry merge (UI preview,
// dialog Edit и т.п.). Возвращает копию outbound с resolved body и
// применёнными Updates[] патчами.
//
// td может быть nil — тогда referenced entries будут degraded (body = ob.body
// без template lookup). Direct entries работают всегда.
func MergeOutboundUpdates(ob configtypes.Direction, td *template.TemplateData, target template.TargetSpec) configtypes.Direction {
	return mergeOutboundUpdates(ob, td, target)
}

// mergeOutboundUpdates — вычисляет merged outbound body: resolve base
// (template/preset/inline) + apply Updates в order. Возвращает копию.
func mergeOutboundUpdates(ob configtypes.Direction, td *template.TemplateData, target template.TargetSpec) configtypes.Direction {
	tmplOutbounds := td.GlobalOutbounds()
	presetByID := make(map[string]*template.Preset)
	if td != nil {
		for i := range td.Presets {
			presetByID[td.Presets[i].ID] = &td.Presets[i]
		}
	}
	base, _ := resolveBaseBody(ob, tmplOutbounds, presetByID, target)
	return applyUpdatesToBase(base, ob.Updates)
}

// ResolveDirections — Направления состояния ТЕЛОМ ПОСЛЕ СЛИЯНИЯ: база из
// шаблона или пресета, патчи пресетов и USER-патч поверх. Тело то же, что у
// /state/outbounds/resolved и у сборки.
//
// Нужен тому, кто уносит Направление с этой машины (экспорт бэкапа).
// Ссылочная запись в состоянии тонкая — sync срезает её до tag+ref+updates
// (stripReferencedBody), — и сторона без нашего шаблона получила бы от неё
// один тег: без отбора узлов и без включений.
//
// В отличие от MergeOutboundUpdatesInPlace запись с оборванной ссылкой не
// выбрасывается, а остаётся тем, что удалось собрать (патчи поверх самой
// записи): Направление в состоянии есть, и молча пропасть из переноса оно не
// вправе. Длина и порядок совпадают со входом; вход не мутируется.
func ResolveDirections(dirs []configtypes.Direction, td *template.TemplateData, target template.TargetSpec) []configtypes.Direction {
	if len(dirs) == 0 {
		return nil
	}
	tmplOutbounds := td.GlobalOutbounds()
	presetByID := make(map[string]*template.Preset)
	if td != nil {
		for i := range td.Presets {
			presetByID[td.Presets[i].ID] = &td.Presets[i]
		}
	}
	out := make([]configtypes.Direction, 0, len(dirs))
	for _, ob := range dirs {
		base, _ := resolveBaseBody(ob, tmplOutbounds, presetByID, target)
		out = append(out, applyUpdatesToBase(base, ob.Updates))
	}
	return out
}

// PrepareOutboundsForGenerator готовит Направления к генератору узлов: старые записи — в
// ссылочную форму (SPEC 058), список — по включённым пресетам, ссылки и правки
// — в полное тело, потому что генератор ни Ref, ни Updates не знает.
//
// pc — одноразовая проекция: стек Updates в ней теряется, и в состояние или
// модель результат возвращать нельзя — при следующей сборке правки легли бы
// второй раз. Без шаблона — ничего не делает.
func PrepareOutboundsForGenerator(pc *configtypes.ParserConfig, rules []state.Rule, td *template.TemplateData, target template.TargetSpec) {
	if td == nil {
		return
	}
	// Пустой список оставляли версии до 0.9.0.1: без Направлений шаблона нет
	// `proxy-out`, и собирать нечего.
	if len(pc.ParserConfig.Outbounds) == 0 {
		pc.ParserConfig.Outbounds = td.GlobalOutbounds()
	}
	_ = MigrateOutboundsToReferencedShape(&pc.ParserConfig.Outbounds, rules, td, target)
	SyncOutboundsWithTemplate(rules, &pc.ParserConfig.Outbounds, td.Presets, TemplateOutboundTags(td), target)
	MergeOutboundUpdatesInPlace(pc, td, target)
}

// MergeOutboundUpdatesInPlace — runtime helper: walks parserCfg.Outbounds[] и
// для каждой entry резолвит base (template/preset/inline) + flatten'ит
// Updates[] стек в финальное body. Mutates in-place.
//
// Сборка зовёт её через PrepareOutboundsForGenerator, ПОСЛЕ
// SyncOutboundsWithTemplate — sync кладёт thin referenced entries с
// Ref+Updates, этот helper resolves bodies и материализует patches в финальный
// body для GenerateOutboundsFromParserConfig (который про Ref/Updates не знает).
//
// td может быть nil — fallback на existing body (SPEC 057 shape). Это нужно для
// legacy state без миграции и для тестов.
//
// Idempotent: повторный вызов после первого даёт тот же результат.
func MergeOutboundUpdatesInPlace(parserCfg *configtypes.ParserConfig, td *template.TemplateData, target template.TargetSpec) {
	if parserCfg == nil {
		return
	}
	tmplOutbounds := td.GlobalOutbounds()
	presetByID := make(map[string]*template.Preset)
	if td != nil {
		for i := range td.Presets {
			presetByID[td.Presets[i].ID] = &td.Presets[i]
		}
	}
	kept := parserCfg.ParserConfig.Outbounds[:0]
	for i := range parserCfg.ParserConfig.Outbounds {
		ob := parserCfg.ParserConfig.Outbounds[i]
		if ob.Ref == "" && len(ob.Updates) == 0 {
			kept = append(kept, ob) // direct без patches — nothing to do
			continue
		}
		base, resolved := resolveBaseBody(ob, tmplOutbounds, presetByID, target)
		merged := applyUpdatesToBase(base, ob.Updates)
		// Осиротевшая ссылка (тег исчез из template/preset, например после
		// переименования записи) даёт degraded thin body без type. Эмитить его
		// нельзя: sing-box отвергает ВЕСЬ конфиг («unknown outbound type: ""»),
		// один битый огрызок кладёт остальные 40+ рабочих outbound'ов. Дропаем
		// с warning'ом. td==nil (legacy SPEC 057) сюда не попадает: там body
		// inline и type непустой.
		if !resolved && strings.TrimSpace(base.Type) == "" {
			debuglog.WarnLog("outbound resolve: %q references missing template/preset body (ref=%q) — dropped from build", ob.Tag, ob.Ref)
			continue
		}
		kept = append(kept, merged)
	}
	parserCfg.ParserConfig.Outbounds = kept
}

// applyOutboundUpdatePatch — применяет один patch (map) к target outbound.
// Тонкая обёртка вокруг applyOutboundUpdate(target, patch Direction)
// для удобства работы с map-форматом из OutboundUpdate.Patch.
//
// Конвертирует map → Direction (через JSON marshal/unmarshal на patch
// keys) → вызывает existing applyOutboundUpdate → возвращает результат.
//
// userPatch=true (ref=#USER#): addOutbounds в патче — это полный список из
// формы (OutboundFieldDiff: "replace целиком"), а не добавка; union из
// applyOutboundUpdate тут доливал бы снятые юзером теги обратно из базы, и
// чекбокс (например proxy-out) было бы невозможно выключить. Поэтому при
// наличии ключа "addOutbounds" список заменяется как есть, включая пустой [].
// Preset-патчи (userPatch=false) сохраняют union — они добавляют теги, не зная
// базового списка. Тип меняет тоже только правка пользователя.
//
// Если patch не парсится — возвращает target без изменений (safe noop).
func applyOutboundUpdatePatch(target configtypes.Direction, patch map[string]interface{}, userPatch bool) configtypes.Direction {
	if len(patch) == 0 {
		return target
	}
	patchJSON, err := json.Marshal(patch)
	if err != nil {
		return target
	}
	var patchOC configtypes.Direction
	if err := json.Unmarshal(patchJSON, &patchOC); err != nil {
		return target
	}
	out := applyOutboundUpdate(target, patchOC)

	// SPEC 104. Для полей, у которых нулевое значение осмысленно, источник
	// истины — НАЛИЧИЕ ключа в map, а не значение в типизированной копии.
	// Тот же приём применён ниже к addOutbounds.
	if raw, ok := patch["auto"]; ok {
		// Явный null — «двойник выключен», а не «не задано».
		if raw == nil {
			out.Auto = nil
		} else {
			out.Auto = patchOC.Auto
		}
	}
	if userPatch {
		if patchOC.Type != "" {
			out.Type = patchOC.Type
		}
		if _, ok := patch["addOutbounds"]; ok {
			out.AddOutbounds = append([]string(nil), patchOC.AddOutbounds...)
		}
	}
	return out
}
