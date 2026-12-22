// Package build — File preset_outbounds.go.
//
// SPEC 057-R-N (current): preset outbound binding живёт в state directly
// через Ref/Updates fields на Direction. Runtime path использует
// SyncOutboundsWithTemplate (sync_outbounds.go) +
// MergeOutboundUpdatesInPlace (resolve_outbounds.go).
//
// Этот файл оставляет вспомогательные helper'ы:
//   - ExpandPresetOutbounds — конвертит template.PresetOutbound[i] →
//     []presetOutboundEntry (vars-substitution + if/if_or filter).
//     Используется sync_outbounds.go для расчёта expected add/update entries.
//   - applyOutboundUpdate — типизированный field-merge patch'а в target.
//     Используется resolve_outbounds.go::mergeOutboundUpdates.
//   - CleanDanglingOutboundsInRouteRules — cleanup route.rules при отсутствии
//     target outbound (e.g. preset disabled, dropped its add).
//   - cloneOptions / unionStringList — internal helpers для applyOutboundUpdate.
package build

import (
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/template"
)

// outboundSentinelLiterals — теги, которые типично преобразуются upstream
// в action-based rule (reject/block) или sing-box well-known outbound'ы
// (direct/dns-out). Если они оказываются в rule.outbound — НЕ считаем
// dangling даже если их нет в финальном outbounds[].
//
// Защита от ложных drop'ов: preset/user может эмитить rule с outbound:"reject"
// напрямую (без прохождения через outboundutil.ApplyOutboundToRule),
// и cleanup не должен убирать такие rule из конфига.
var outboundSentinelLiterals = map[string]bool{
	"reject":  true,
	"block":   true,
	"drop":    true,
	"direct":  true,
	"dns-out": true,
}

// presetOutboundEntry — internal: разделяет режим применения и сам
// configtypes.Direction (без control-полей mode/if/if_or).
//
// Возвращается ExpandPresetOutbounds и потребляется sync_outbounds.go.
// PresetID нужен для warning'ов и для разрешения origin'а в Updates[] стеке.
type presetOutboundEntry struct {
	Mode     string // "add" | "update"
	Config   configtypes.Direction
	PresetID string
}

// ExpandPresetOutbounds разворачивает preset.Outbounds[] в []presetOutboundEntry
// с уже применённой substitution @var и if/if_or фильтрацией.
//
// userVars — значения переменных из state.rule.body.vars (только diff от
// template default'ов; пустые/отсутствующие резолвятся через
// preset.vars[].Default).
//
// Алгоритм идентичен ExpandPresetForNodes (rule/rule_set/dns_rule path), но для
// каждой entry дополнительно:
//   - normalizes Mode ("" → "add"; loader уже зачистил unknown);
//   - JSON round-trip через map для substitute @var;
//   - drop control-полей (mode/if/if_or) из map ДО unmarshal в Direction;
//   - типизированный re-unmarshal в configtypes.Direction.
//
// На unresolved @var — entry skip + warning, остальные entries продолжают
// обрабатываться (в отличие от ExpandPresetForNodes который отменяет весь preset
// на unresolved — там dangling @var в rule_set/rule может всё разломать,
// здесь же одна сломанная entry не блокирует другие).
func ExpandPresetOutbounds(preset *template.Preset, userVars map[string]string, target template.TargetSpec) ([]presetOutboundEntry, []ExpandWarning) {
	if preset == nil || len(preset.Outbounds) == 0 {
		return nil, nil
	}

	// === 1. Build varsMap (тот же паттерн что в ExpandPresetForNodes). ===
	varsMap := make(map[string]string, len(preset.Vars))
	for _, v := range preset.Vars {
		if userVal, ok := userVars[v.Name]; ok && userVal != "" {
			varsMap[v.Name] = userVal
		} else {
			varsMap[v.Name] = v.Default
		}
	}

	// === 2. Filter vars по if/if_or; неактивные → удалить из map. ===
	activeVars := filterActiveVars(preset.Vars, varsMap, target)
	for name := range varsMap {
		if !activeVars[name] {
			delete(varsMap, name)
		}
	}

	var warnings []ExpandWarning
	out := make([]presetOutboundEntry, 0, len(preset.Outbounds))

	for i := range preset.Outbounds {
		ob := preset.Outbounds[i]

		// === 3. Filter by entry if/if_or. ===
		if !evalIf(ob.If, ob.IfOr, varsMap) {
			continue
		}

		mode := ob.Mode
		if mode == "" {
			mode = "add"
		}

		// === 4. Marshal → map → substitute → strip control → unmarshal. ===
		raw, err := json.Marshal(ob)
		if err != nil {
			warnings = append(warnings, ExpandWarning{
				PresetID: preset.ID,
				Message:  fmt.Sprintf("outbounds[%d] (tag=%q): marshal: %v", i, ob.Tag, err),
			})
			continue
		}
		var asMap map[string]interface{}
		if err := json.Unmarshal(raw, &asMap); err != nil {
			warnings = append(warnings, ExpandWarning{
				PresetID: preset.ID,
				Message:  fmt.Sprintf("outbounds[%d] (tag=%q): unmarshal: %v", i, ob.Tag, err),
			})
			continue
		}
		substituted, subWarns, ok := substitutePresetBody(asMap, preset.Vars, nil, varsMap, target, nil)
		warnings = append(warnings, substitutionWarnings(preset.ID, subWarns)...)
		if !ok {
			warnings = append(warnings, ExpandWarning{
				PresetID: preset.ID,
				Message: fmt.Sprintf(
					"outbounds[%d] (tag=%q): substitution failed (entry skipped)",
					i, ob.Tag),
			})
			continue
		}
		substMap, _ := substituted.(map[string]interface{})
		if substMap == nil {
			continue
		}
		// Control-поля не должны попасть в configtypes.Direction
		// (он их и не имеет — strict-decoder бы ругался; но native генератор
		// потом маршалит Direction обратно через json.Marshal, где
		// неизвестные ключи не возникают, так что strip — defensive).
		delete(substMap, "mode")
		delete(substMap, "if")
		delete(substMap, "if_or")

		finalRaw, err := json.Marshal(substMap)
		if err != nil {
			warnings = append(warnings, ExpandWarning{
				PresetID: preset.ID,
				Message: fmt.Sprintf(
					"outbounds[%d] (tag=%q): re-marshal: %v", i, ob.Tag, err),
			})
			continue
		}
		var oc configtypes.Direction
		if err := json.Unmarshal(finalRaw, &oc); err != nil {
			warnings = append(warnings, ExpandWarning{
				PresetID: preset.ID,
				Message: fmt.Sprintf(
					"outbounds[%d] (tag=%q): re-unmarshal to Direction: %v",
					i, ob.Tag, err),
			})
			continue
		}
		out = append(out, presetOutboundEntry{
			Mode:     mode,
			Config:   oc,
			PresetID: preset.ID,
		})
	}
	return out, warnings
}

// applyOutboundUpdate — типизированный field-merge patch'а в target.
//
// Возвращает НОВУЮ структуру (target value-immutable; AddOutbounds/Options/
// Filters/PreferredDefault внутри — fresh-allocated через cloneOptions/union).
//
// Семантика полей (см. PresetOutbound docstring):
//   - Type, Tag    — НЕ меняются (immutable; Type loader уже зачищает для update)
//   - Filters      — replace целиком (если patch.Filters != nil)
//   - AddOutbounds — union (preserve order, dedupe); для USER patch список
//     затем заменяется целиком в applyOutboundUpdatePatch (см. userPatch)
//   - Options.*    — per-key replace в target.Options (нет глубокого merge);
//     nil-значение = "оверрайда нет" → key берётся из target (issue #91)
//   - PreferredDefault — replace
//   - Wizard       — replace
//   - Comment      — replace iff patch.Comment != ""
//   - Label        — replace iff patch.Label != "" (SPEC 104)
//   - Auto         — replace целиком iff patch.Auto != nil (SPEC 104)
func applyOutboundUpdate(target, patch configtypes.Direction) configtypes.Direction {
	out := target

	if patch.Filters != nil {
		out.Filters = cloneOptions(patch.Filters)
	}
	if len(patch.AddOutbounds) > 0 {
		out.AddOutbounds = unionStringList(target.AddOutbounds, patch.AddOutbounds)
	}
	if len(patch.Options) > 0 {
		merged := cloneOptions(target.Options)
		if merged == nil {
			merged = make(map[string]interface{}, len(patch.Options))
		}
		for k, v := range patch.Options {
			// nil == "нет оверрайда для этого ключа" — значение берётся из base.
			// Историческая причина (issue #91): mapDiff писал nil как tombstone
			// "ключ удалён", merge копировал его как живое значение, и emitter
			// выдавал "interval":null → sing-box падал с invalid duration "".
			// Такие null'ы залипли в state.json у пользователей, поэтому чтение
			// обязано их игнорировать, а не переносить в merged.
			if v == nil {
				continue
			}
			merged[k] = v
		}
		out.Options = merged
	}
	if patch.PreferredDefault != nil {
		out.PreferredDefault = cloneOptions(patch.PreferredDefault)
	}
	if patch.Comment != "" {
		out.Comment = patch.Comment
	}
	// Двойник заменяется целиком: его поля связаны между собой (режим и
	// параметры пула), и по-полевой merge собрал бы round_robin без пула.
	if patch.Auto != nil {
		out.Auto = patch.Auto
	}
	// Disabled приходит через map-патч (см. applyOutboundUpdatePatch): там
	// отсутствие ключа отличимо от false, а в типизированной форме — нет.
	return out
}

// cloneOptions — deep-copy map[string]interface{} через JSON round-trip.
// nil-вход → nil-выход (без аллокации пустого map'а — caller проверяет).
func cloneOptions(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	var out map[string]interface{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// RuleTargetMissing — правило маршрута, снятое сборкой: его цели нет в
// собранном конфиге (контракт 1.1.194, `rule_target_missing`).
type RuleTargetMissing struct {
	// Rule — имя правила (имя записи inline/srs, подпись пресета); без
	// имени — «Route rule #N», N — позиция в route.rules[] с нуля, как в L×Box.
	Rule string
	// Target — тег цели, как он стоял в правиле.
	Target string
}

// DanglingRuleOptions — вход CleanDanglingOutboundsInRouteRules.
type DanglingRuleOptions struct {
	// Names — имена правил по позиции в route.rules[]; пустое или короче
	// списка — правило без имени.
	Names []string
	// Groups — по той же позиции: номер группы у части правила из
	// нескольких частей (контракт 1.1.215), иначе 0. Висячая цель любой части
	// снимает всю группу одной записью RuleTargetMissing; на Final части не
	// уводятся (остаток без одной части меняет смысл правила).
	Groups []int
	// DroppedGroups — группы, которые конфиг собирался выпустить, но сборка
	// не написала (опустели, кольцо, висячий detour). Правило на такую
	// группу уводится на Final, как в L×Box (правило на группу, которая не
	// собралась, — фича 565 / 033 там); прочие висячие цели снимаются.
	DroppedGroups map[string]bool
	// Final — route.final собранного конфига; пусто или не в finalTags —
	// увести некуда, правило снимается.
	Final string
}

// sendsToFinal — правило на target уводится на route.final, а не снимается.
func (o DanglingRuleOptions) sendsToFinal(target string, finalTags map[string]bool) bool {
	return o.DroppedGroups[target] && o.Final != "" && finalTags[o.Final]
}

// CleanDanglingOutboundsInRouteRules чистит rule.outbound ссылки в
// route.rules[], которых нет в finalTags (т.е. tag отсутствует в финальном
// config.outbounds[]).
//
// Решение владельца 02.12.2026 («как в L×Box», задача L×Box 784): правило с
// целью, которой нет в конфиге, СНИМАЕТСЯ — даже когда route.final есть, —
// и на каждое снятое правило возвращается RuleTargetMissing (код реестра
// `rule_target_missing`). Прежний увод на route.final молча менял маршрут
// трафика, о котором пользователь не просил. Исключение то же, что у L×Box:
// цель — группа, которую сборка собиралась выпустить, но не написала
// (opts.DroppedGroups), — правило уводится на route.final, если тот жив.
//
// Возвращает (newRoute, строки лога, снятые правила, err). routeRaw НЕ
// мутируется. Sentinel-теги (reject/block/drop/direct/dns-out) и rules без
// outbound (action-based) пропускаются без изменений.
//
// Skip в preview mode — caller отвечает за условие (наследие 0c3dce5 / P8:
// ctx.Cache в preview может быть неполный, false-positive dangling).
func CleanDanglingOutboundsInRouteRules(routeRaw json.RawMessage, finalTags map[string]bool, opts DanglingRuleOptions) (json.RawMessage, []string, []RuleTargetMissing, error) {
	if len(routeRaw) == 0 {
		return routeRaw, nil, nil, nil
	}
	var route map[string]interface{}
	if err := json.Unmarshal(routeRaw, &route); err != nil {
		return nil, nil, nil, fmt.Errorf("clean dangling outbounds: parse route: %w", err)
	}
	rulesRaw, _ := route["rules"].([]interface{})
	if len(rulesRaw) == 0 {
		return routeRaw, nil, nil, nil
	}

	var warnings []string
	var dropped []RuleTargetMissing
	// Группы правил из нескольких частей с висячей целью хоть в одной части:
	// группа → первая висячая цель.
	badGroup := map[int]string{}
	for i, item := range rulesRaw {
		g := groupAt(opts.Groups, i)
		if g == 0 {
			continue
		}
		if m, ok := item.(map[string]interface{}); ok {
			if target, dangling := danglingRuleTarget(m, finalTags); dangling {
				if _, seen := badGroup[g]; !seen {
					badGroup[g] = target
				}
			}
		}
	}
	reported := map[int]bool{}
	kept := make([]interface{}, 0, len(rulesRaw))
	for i, item := range rulesRaw {
		if g := groupAt(opts.Groups, i); g != 0 {
			if target, bad := badGroup[g]; bad {
				if !reported[g] {
					reported[g] = true
					name := ""
					if i < len(opts.Names) {
						name = opts.Names[i]
					}
					name = routeRuleLabel(name, i)
					dropped = append(dropped, RuleTargetMissing{Rule: name, Target: target})
					warnings = append(warnings, fmt.Sprintf(
						"route.rules: %s: target %q does not exist → rule dropped with all its parts (rule_target_missing)", name, target))
				}
				continue
			}
		}
		m, ok := item.(map[string]interface{})
		if !ok {
			// Не-объект rule — пропускаем как есть (defensive).
			kept = append(kept, item)
			continue
		}
		target, dangling := danglingRuleTarget(m, finalTags)
		if !dangling {
			kept = append(kept, m)
			continue
		}
		name := ""
		if i < len(opts.Names) {
			name = strings.TrimSpace(opts.Names[i])
		}
		if name == "" {
			name = fmt.Sprintf("Route rule #%d", i)
		}
		if opts.sendsToFinal(target, finalTags) {
			cloned := make(map[string]interface{}, len(m))
			for k, v := range m {
				cloned[k] = v
			}
			cloned["outbound"] = opts.Final
			kept = append(kept, cloned)
			warnings = append(warnings, fmt.Sprintf(
				"route.rules: %s: group %q was not built → rule sent to route.final %q", name, target, opts.Final))
			continue
		}
		dropped = append(dropped, RuleTargetMissing{Rule: name, Target: target})
		warnings = append(warnings, fmt.Sprintf(
			"route.rules: %s: target %q does not exist → rule dropped (rule_target_missing)", name, target))
	}
	if len(dropped) == 0 && len(warnings) == 0 {
		return routeRaw, nil, nil, nil
	}
	if len(kept) > 0 {
		route["rules"] = kept
	} else {
		delete(route, "rules")
	}

	out, err := json.MarshalIndent(route, "", "  ")
	if err != nil {
		return nil, warnings, dropped, fmt.Errorf("clean dangling outbounds: marshal: %w", err)
	}
	return out, warnings, dropped, nil
}

// danglingRuleTarget — цель правила, которой нет в finalTags. Правило без
// outbound (action-based) и sentinel-литералы (reject/block/direct/dns-out —
// преобразуются upstream) висячими не бывают.
func danglingRuleTarget(rule map[string]interface{}, finalTags map[string]bool) (string, bool) {
	outStr, _ := rule["outbound"].(string)
	if outStr == "" || outboundSentinelLiterals[outStr] || finalTags[outStr] {
		return "", false
	}
	return outStr, true
}

// collectAllFinalOutboundTags — set всех outbound-тегов, которые попадут
// в финальный `config.outbounds[]`.
//
// Источники:
//   - cfg["outbounds"] — template static outbounds (direct-out etc.) ПОСЛЕ
//     applied preset.outbounds pre-patch'а (потому что preset.outbounds
//     mode=add цели тоже идут через native generator → попадают в Cache).
//   - ctx.Cache.Outbounds — все parser-generated outbounds (proxy-out,
//     auto-proxy-out, vpn ①/②, ноды с tag_prefix'ами, добавленные preset'ом
//     "ru VPN 🇷🇺", etc.).
//
// Sentinel-теги (reject/block/drop) НЕ включены — они обрабатываются отдельно
// в danglingRuleTarget через outboundSentinelLiterals lookup.
func collectAllFinalOutboundTags(ctx BuildContext, cfg map[string]json.RawMessage) map[string]bool {
	tags := make(map[string]bool, 32)

	if raw, ok := cfg["outbounds"]; ok && len(raw) > 0 {
		var arr []map[string]interface{}
		if err := json.Unmarshal(raw, &arr); err == nil {
			for _, ob := range arr {
				if tag, _ := ob["tag"].(string); tag != "" {
					tags[tag] = true
				}
			}
		}
	}
	if ctx.Cache != nil {
		// Endpoints тоже в set: sing-box резолвит group members / route
		// outbounds / detour и через endpoint manager, так что WG-endpoint —
		// легитимная цель ссылки, а не dangling.
		for _, list := range [][]json.RawMessage{ctx.Cache.Outbounds, ctx.Cache.Endpoints} {
			for _, raw := range list {
				// Legacy cache-entries могут нести `// comment`-префикс перед
				// JSON — без среза префикса Unmarshal падает и тег теряется.
				_, jsonPart := splitEntryComment(string(raw))
				var ob map[string]interface{}
				if err := json.Unmarshal([]byte(strings.TrimRight(strings.TrimSpace(jsonPart), ",")), &ob); err != nil {
					continue
				}
				if tag, _ := ob["tag"].(string); tag != "" {
					tags[tag] = true
				}
			}
		}
	}
	return tags
}

// unionStringList — union двух []string preserving первое вхождение
// (a-первый, b-второй); dedup case-sensitive.
//
// Используется для merge'а AddOutbounds в mode=update: preset.AddOutbounds
// добавляются ПОСЛЕ target.AddOutbounds (template-defined идут первыми,
// preset-added — после). Это сохраняет стабильность ordering'а в UI selector'е.
func unionStringList(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, s := range a {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range b {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
