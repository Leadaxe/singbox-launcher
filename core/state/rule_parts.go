package state

// Правило из нескольких частей (контракт 1.1.215, решение владельца
// 12.12.2026, D-159; BACKUP.md §2 «Правило из нескольких частей»).
//
// `body` записи kind=inline — объект-дерево ЛИБО непустой массив объектов
// правил sing-box. Запись одна: одно имя, `enabled`, `num`, `id`. Части —
// правила ядра как есть, каждая со своей целью (`outbound` | `action`):
// лаунчер их не разбирает, направление в них не подставляет; сборка выпускает
// их подряд на месте записи. `dns`, `resolve` и настройки наборов у такой
// записи не действуют. Массив из одного объекта — тот же объект.

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// PartsBody — ВИД записи kind=inline с телом-массивом (правило из нескольких
// частей). Parts — части по порядку, картой (копии: мутировать можно).
type PartsBody struct {
	Name  string
	Parts []map[string]interface{}
}

// RuleBodyIsArray — тело записи — JSON-массив (сырые байты, без разбора).
func RuleBodyIsArray(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && t[0] == '['
}

// RuleBodyPartsRaw — элементы тела-массива как есть; ok=false — тело не
// массив (или не разбирается).
func RuleBodyPartsRaw(raw json.RawMessage) ([]json.RawMessage, bool) {
	if !RuleBodyIsArray(raw) {
		return nil, false
	}
	var parts []json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(raw), &parts); err != nil {
		return nil, false
	}
	return parts, true
}

// IsMultiPart — запись inline|srs — правило из нескольких частей (тело —
// массив из двух и более объектов после нормализации; массив до нормализации
// тоже отвечает true).
func (r *Rule) IsMultiPart() bool {
	if r == nil || (r.Kind != RuleKindInline && r.Kind != RuleKindSrs) {
		return false
	}
	return RuleBodyIsArray(r.Body)
}

// RuleParts — части правила картами по порядку; ok=false — тело не массив
// или в нём есть элемент-не-объект.
func (r *Rule) RuleParts() ([]map[string]interface{}, bool) {
	if r == nil {
		return nil, false
	}
	raws, ok := RuleBodyPartsRaw(r.Body)
	if !ok {
		return nil, false
	}
	out := make([]map[string]interface{}, 0, len(raws))
	for _, p := range raws {
		var m map[string]interface{}
		if err := json.Unmarshal(p, &m); err != nil || m == nil {
			return nil, false
		}
		out = append(out, m)
	}
	return out, true
}

// isJSONObject — сырой элемент — JSON-объект.
func isJSONObject(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '{' {
		return false
	}
	var m map[string]json.RawMessage
	return json.Unmarshal(t, &m) == nil
}

// joinRuleParts — сырые части обратно массивом (байты частей не трогаются).
func joinRuleParts(parts []json.RawMessage) json.RawMessage {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i, p := range parts {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.Write(bytes.TrimSpace(p))
	}
	buf.WriteByte(']')
	return buf.Bytes()
}

// NormalizeRuleParts приводит тело-массив к норме 1.1.215: элементы-не-объекты
// отбрасываются (dropped — их номера с 1), массив из одного объекта
// становится объектом, у правила из частей `kind` — inline, поля `dns`,
// `refs` записи и настройки наборов снимаются. Тело не массив — ничего не
// делает. empty — объектов в массиве нет: запись нормой не выражается (её
// отбрасывает вход), тело не трогается.
func NormalizeRuleParts(r *Rule) (changed bool, dropped []int, empty bool) {
	if r == nil || (r.Kind != RuleKindInline && r.Kind != RuleKindSrs) {
		return false, nil, false
	}
	raws, ok := RuleBodyPartsRaw(r.Body)
	if !ok {
		if RuleBodyIsArray(r.Body) {
			return false, nil, true
		}
		return false, nil, false
	}
	kept := make([]json.RawMessage, 0, len(raws))
	for i, p := range raws {
		if !isJSONObject(p) {
			dropped = append(dropped, i+1)
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return false, dropped, true
	}
	if len(kept) == 1 {
		r.Body = append(json.RawMessage(nil), bytes.TrimSpace(kept[0])...)
		return true, dropped, false
	}
	// Тело переписывается, только когда элемент выброшен: иначе байты
	// (отступы файла, порядок ключей) остаются как были.
	if len(dropped) > 0 {
		r.Body = joinRuleParts(kept)
		changed = true
	}
	if r.Kind != RuleKindInline {
		r.Kind = RuleKindInline
		changed = true
	}
	if r.Refs != nil {
		r.Refs = nil
		changed = true
	}
	if r.DNS != nil {
		r.DNS = nil
		changed = true
	}
	if r.SrsMode != "" || r.UpdateIntervalHours != nil || r.DownloadDetour != "" {
		r.SrsMode, r.UpdateIntervalHours, r.DownloadDetour = "", nil, ""
		changed = true
	}
	return changed, dropped, false
}

// NewPartsRule — правило из частей (kind=inline). Одна часть — правило с
// этим телом-объектом (вид выводится как у NewTreeRule); ни одной — ошибка.
// Ключи части — по алфавиту (часть приходит картой).
func NewPartsRule(name string, parts []map[string]interface{}) (Rule, error) {
	if len(parts) == 0 {
		return Rule{}, fmt.Errorf("state: rule %q: no rule objects", name)
	}
	raws := make([]json.RawMessage, 0, len(parts))
	for _, p := range parts {
		if p == nil {
			p = map[string]interface{}{}
		}
		b, err := json.Marshal(p)
		if err != nil {
			return Rule{}, err
		}
		raws = append(raws, b)
	}
	r := Rule{Kind: RuleKindInline, Name: name, Body: joinRuleParts(raws)}
	NormalizeRuleParts(&r)
	if len(parts) == 1 {
		NormalizeRuleRecord(&r)
	}
	return r, nil
}

// RulePartHasRefs — у части есть ключ `refs` на любом уровне дерева: ключ
// приложения, ядро на нём не стартует, а в частях ссылки не поддерживаются.
func RulePartHasRefs(part map[string]interface{}) bool {
	found := false
	WalkRuleTree(part, func(_ []int, node map[string]interface{}, _ bool) bool {
		if _, has := node[ruleKeyRefs]; has {
			found = true
			return false
		}
		return true
	})
	return found
}

// RewritePartOutbounds переписывает `outbound` каждой части по rename,
// не трогая остальные ключи и их порядок. changed — хоть одна часть
// изменилась. Тело не массив — ничего не делает.
func (r *Rule) RewritePartOutbounds(rename func(tag string) (string, bool)) (bool, error) {
	raws, ok := RuleBodyPartsRaw(r.Body)
	if !ok {
		return false, nil
	}
	changed := false
	for i, p := range raws {
		keys, vals, err := decodeObjectOrdered(bytes.TrimSpace(p))
		if err != nil {
			continue
		}
		var ob string
		if v, has := vals["outbound"]; !has || json.Unmarshal(v, &ob) != nil || ob == "" {
			continue
		}
		to, ok := rename(ob)
		if !ok || to == ob {
			continue
		}
		w := newOrderedObject()
		for _, k := range keys {
			if k == "outbound" {
				b, err := json.Marshal(to)
				if err != nil {
					return false, err
				}
				w.put(k, b)
				continue
			}
			w.put(k, vals[k])
		}
		raws[i] = w.bytes()
		changed = true
	}
	if changed {
		r.Body = joinRuleParts(raws)
	}
	return changed, nil
}

// RulePartOutbounds — цели `outbound` частей по порядку (пустые пропущены).
func (r *Rule) RulePartOutbounds() []string {
	parts, ok := r.RuleParts()
	if !ok {
		return nil
	}
	var out []string
	for _, p := range parts {
		if ob, _ := p["outbound"].(string); ob != "" {
			out = append(out, ob)
		}
	}
	return out
}
