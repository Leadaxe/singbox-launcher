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

	"singbox-launcher/internal/outboundutil"
)

// PartsBody — ВИД записи kind=inline с телом-массивом (правило из нескольких
// частей). Parts — части по порядку, картой (копии: мутировать можно).
type PartsBody struct {
	Name  string
	Parts []map[string]interface{}
	// Out — выбранное Направление (`vars.outbound`) для частей с `@outbound`.
	Out string
}

const (
	// RulePartOutRef — значение `outbound` части, ведущей в Направление
	// правила (контракт 1.1.216). Ровно эта строка, целиком; другие
	// `@имена` в частях не подставляются.
	RulePartOutRef = "@outbound"
	// RulePartOutVar — имя переменной записи с выбранным Направлением.
	RulePartOutVar = "outbound"
)

// PartsUseOut — хоть одна часть ведёт в Направление правила (`@outbound`).
func PartsUseOut(parts []map[string]interface{}) bool {
	for _, p := range parts {
		if ob, _ := p["outbound"].(string); ob == RulePartOutRef {
			return true
		}
	}
	return false
}

// PartsOut — выбранное Направление записи для частей с `@outbound` (`vars.outbound`).
func (r *Rule) PartsOut() string {
	if r == nil {
		return ""
	}
	return r.Vars[RulePartOutVar]
}

// SetPartsOut — записать выбранное Направление (пустое — снять `vars.outbound`).
func (r *Rule) SetPartsOut(out string) {
	if out == "" {
		if r.Vars != nil {
			delete(r.Vars, RulePartOutVar)
			if len(r.Vars) == 0 {
				r.Vars = nil
			}
		}
		return
	}
	if r.Vars == nil {
		r.Vars = map[string]string{}
	}
	r.Vars[RulePartOutVar] = out
}

// PartsOutUsable — out годится Направлением частей с `@outbound`: не пусто и
// не действие (`reject`/`drop` — не тег outbound'а; на месте `@outbound` они
// дали бы висячую цель).
func PartsOutUsable(out string) bool {
	return out != "" && !outboundutil.IsActionTarget(out)
}

// SubstitutePartsOut — `@outbound` в `outbound` частей заменяется на out (части
// меняются на месте). Негодный out (PartsOutUsable) — части не трогаются:
// `@outbound` остаётся висячей целью, и правило снимается целиком.
func SubstitutePartsOut(parts []map[string]interface{}, out string) {
	if !PartsOutUsable(out) {
		return
	}
	for _, p := range parts {
		if ob, _ := p["outbound"].(string); ob == RulePartOutRef {
			p["outbound"] = out
		}
	}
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
		// Одна часть — обычное правило: `@outbound` становится выбранным
		// Направлением прямо в теле, `vars.outbound` больше не нужен.
		if out := r.PartsOut(); out != "" {
			_, _ = r.RewritePartOutboundsIn(func(tag string) (string, bool) {
				return out, tag == RulePartOutRef
			}, true)
		}
		r.SetPartsOut("")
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
	if r.PartsOut() != "" {
		if parts, ok := r.RuleParts(); ok && !PartsUseOut(parts) {
			r.SetPartsOut("")
			changed = true
		}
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
	return r.RewritePartOutboundsIn(func(tag string) (string, bool) {
		if tag == RulePartOutRef {
			return tag, false // `@outbound` — не тег; его значение — vars.outbound
		}
		return rename(tag)
	}, false)
}

// RewritePartOutboundsIn — как RewritePartOutbounds; single — тело-объект
// тоже переписывается (одна часть после нормализации).
func (r *Rule) RewritePartOutboundsIn(rename func(tag string) (string, bool), single bool) (bool, error) {
	raws, ok := RuleBodyPartsRaw(r.Body)
	isObject := false
	if !ok {
		if !single || RuleBodyIsArray(r.Body) || len(bytes.TrimSpace(r.Body)) == 0 {
			return false, nil
		}
		raws, isObject = []json.RawMessage{bytes.TrimSpace(r.Body)}, true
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
		if isObject {
			r.Body = raws[0]
		} else {
			r.Body = joinRuleParts(raws)
		}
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
			if ob == RulePartOutRef {
				ob = r.PartsOut()
				if ob == "" {
					continue
				}
			}
			out = append(out, ob)
		}
	}
	return out
}
