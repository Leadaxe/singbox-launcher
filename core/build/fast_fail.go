package build

// Мгновенный отказ туннеля, который не довезёт соединение (ядро форка,
// `lx.fast_fail`). Строка sniff с `tcp_lookahead` ведёт TCP по IPv6 дальше по
// правилам до того, как известно имя сайта: туннель без IPv6 отвечает
// отказом, и программа сразу берёт IPv4-адрес. По IPv4 без имени не ведём —
// запасного адреса у программы нет.
//
// Ключи пишутся только ядру, которое их знает (nodeflow.FastFailSupported).

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// FastFailVar — выключатель «Fast fail for unsupported traffic» пресета
// Traffic Processing; выключен — не пишется ни один из двух ключей.
const FastFailVar = "fast_fail_enabled"

// trafficProcessingPreset — пресет, чья строка sniff несёт `tcp_lookahead`.
const trafficProcessingPreset = "traffic-processing"

// FastFailAvailable — ядро цели знает ключи мгновенного отказа.
func FastFailAvailable(target template.TargetSpec) bool {
	return CoreVersionForTarget != nil && nodeflow.FastFailSupported(CoreVersionForTarget(target))
}

// fastFailEnabled — выключатель в записи пресета; умолчание — включён, запись
// хранит только отличие от него.
func fastFailEnabled(rules []state.Rule) bool {
	on := true
	for i := range rules {
		if rules[i].Kind == state.RuleKindPreset && rules[i].Ref == trafficProcessingPreset {
			on = rules[i].Vars[FastFailVar] != "false"
		}
	}
	return on
}

// markSniffLine ставит `tcp_lookahead` на строку sniff пресета Traffic
// Processing. Строку узнаём по владельцу, а не по месту: правило можно
// сдвинуть, а свои строки sniff бывают и у правил пользователя.
func markSniffLine(r ResolvedRouteRule) map[string]interface{} {
	if r.PresetID != trafficProcessingPreset || r.Body["action"] != "sniff" {
		return r.Body
	}
	body := shallowCopyStringMap(r.Body)
	body[nodeflow.TCPLookaheadKey] = map[string]interface{}{"ip_version": []int{6}}
	return body
}

// withFastFail — копия секций с `lx.fast_fail` и признак, что route получает
// парный ключ. Ядро ключей не знает или корневого lx нет — cfg как есть.
func withFastFail(cfg map[string]json.RawMessage, target template.TargetSpec) (map[string]json.RawMessage, bool) {
	if !FastFailAvailable(target) {
		return cfg, false
	}
	var lx map[string]json.RawMessage
	if json.Unmarshal(cfg["lx"], &lx) != nil || lx == nil {
		return cfg, false
	}
	lx[nodeflow.FastFailKey] = json.RawMessage("true")
	enc, err := json.Marshal(lx)
	if err != nil {
		return cfg, false
	}
	out := make(map[string]json.RawMessage, len(cfg))
	for k, v := range cfg {
		out[k] = v
	}
	out["lx"] = enc
	return out, true
}

// applyFastFailToRoute дополняет готовую секцию route, где строка sniff уже
// помечена (markSniffLine); без неё ранний проход не идёт, границы не нужны:
//   - перед первым отказом, который без имени запретил бы разрешённое по
//     имени, встаёт «граница» — та же строка sniff без ключа: ниже неё
//     решает основной проход, с именем;
//   - отказ, который ловит большую долю соединений, получает `no_drop`:
//     иначе после 50 отказов за 30 секунд ядро молчит вместо отказа.
//
// Порядок правил не меняется.
func applyFastFailToRoute(raw json.RawMessage) json.RawMessage {
	var route map[string]interface{}
	if json.Unmarshal(raw, &route) != nil {
		return raw
	}
	rules, _ := route["rules"].([]interface{})
	nk := newNameKeys(route)

	out := make([]interface{}, 0, len(rules)+1)
	var boundary map[string]interface{}
	sniffSeen, bounded, allowedByName := false, false, false
	for _, r := range rules {
		rule, ok := r.(map[string]interface{})
		if !ok {
			out = append(out, r)
			continue
		}
		action, _ := rule["action"].(string)
		switch {
		case action == "sniff" && rule[nodeflow.TCPLookaheadKey] != nil && !sniffSeen:
			sniffSeen = true
			boundary = shallowCopyStringMap(rule)
			delete(boundary, nodeflow.TCPLookaheadKey)
		case action == "reject":
			broad := isBroadRule(rule)
			if sniffSeen && !bounded && canMatchTCPv6(rule) &&
				(nk.inverted(rule) || (broad && allowedByName)) {
				out = append(out, boundary)
				bounded = true
			}
			// С method drop ключ no_drop — ошибка загрузки.
			if method, _ := rule["method"].(string); broad && method != "drop" {
				rule["no_drop"] = true
			}
		case rule["outbound"] != nil:
			allowedByName = allowedByName || nk.has(rule)
		}
		out = append(out, rule)
	}
	route["rules"] = out
	enc, err := json.Marshal(route)
	if err != nil {
		return raw
	}
	return enc
}

// nameKeys — условия, которые до сниффинга не известны.
type nameKeys struct {
	keys    map[string]bool
	addrSet map[string]bool // inline-наборы без доменных ключей: имя им не нужно
}

func newNameKeys(route map[string]interface{}) nameKeys {
	nk := nameKeys{keys: map[string]bool{"protocol": true, "client": true}, addrSet: map[string]bool{}}
	if reg, err := registry.Get(); err == nil {
		for k := range reg.RuleDomainKeys() {
			nk.keys[k] = true
		}
	}
	sets, _ := route[ruleTreeKeyRuleSet].([]interface{})
	for _, s := range sets {
		m, _ := s.(map[string]interface{})
		if m[ruleTreeKeyType] != ruleSetTypeInline {
			continue
		}
		if tag, _ := m[ruleTreeKeyTag].(string); !nk.hasIn(m[ruleTreeKeyRules]) {
			nk.addrSet[tag] = true
		}
	}
	return nk
}

// has — условие по имени есть хоть в одном узле правила. Файл набора не
// читаем: любой набор, кроме inline без доменов, считается именным.
func (nk nameKeys) has(rule map[string]interface{}) bool {
	for k, v := range rule {
		if nk.keys[k] && !isZeroJSONValue(v) {
			return true
		}
	}
	for _, tag := range ruleSetTags(rule[ruleTreeKeyRuleSet]) {
		if !nk.addrSet[tag] {
			return true
		}
	}
	return nk.hasIn(rule[ruleTreeKeyRules])
}

func (nk nameKeys) hasIn(rules interface{}) bool {
	list, _ := rules.([]interface{})
	for _, r := range list {
		if m, ok := r.(map[string]interface{}); ok && nk.has(m) {
			return true
		}
	}
	return false
}

// inverted — «не из списка»: без имени такое условие подходит всему.
func (nk nameKeys) inverted(rule map[string]interface{}) bool {
	if inv, _ := rule[ruleTreeKeyInvert].(bool); inv && nk.has(rule) {
		return true
	}
	subs, _ := rule[ruleTreeKeyRules].([]interface{})
	for _, r := range subs {
		if m, ok := r.(map[string]interface{}); ok && nk.inverted(m) {
			return true
		}
	}
	return false
}

// isBroadRule — правило ловит всё или большую долю соединений: условий нет
// либо они только по версии IP, протоколу TCP/UDP, портам сайтов и «любому»
// адресу.
func isBroadRule(rule map[string]interface{}) bool {
	for k, v := range rule {
		if isZeroJSONValue(v) {
			continue
		}
		switch k {
		case "action", "method", "no_drop", "network", "ip_version":
		case "port":
			if !anyValue(v, func(x interface{}) bool { return x == float64(443) || x == float64(80) }) {
				return false
			}
		case "ip_cidr":
			if !anyValue(v, func(x interface{}) bool { s, _ := x.(string); return strings.HasSuffix(s, "/0") }) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// canMatchTCPv6 — правило может подойти TCP по IPv6, единственному, что идёт
// без имени.
func canMatchTCPv6(rule map[string]interface{}) bool {
	if v := rule["network"]; !isZeroJSONValue(v) && !anyValue(v, func(x interface{}) bool { return x == "tcp" }) {
		return false
	}
	v := rule["ip_version"]
	return isZeroJSONValue(v) || anyValue(v, func(x interface{}) bool { return x == float64(6) })
}

// anyValue — pred верен для значения или любого элемента списка.
func anyValue(v interface{}, pred func(interface{}) bool) bool {
	list, ok := v.([]interface{})
	if !ok {
		return pred(v)
	}
	for _, x := range list {
		if pred(x) {
			return true
		}
	}
	return false
}
