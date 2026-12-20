// File rule_core_gate.go — готовые секции конфига под ядро-исполнитель:
// лишние ключи правил, новое имя сниффера Tailscale, один способ
// TLS-фрагментации. Всё это ядро новее отвергает вместе со всем конфигом, а
// старое принимало: сохранённое правило или настройка не должны лишать
// запуска после смены ядра.
package nodeflow

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"

	"singbox-launcher/core/config/registry"
)

// Core115Names — первая сборка ядра, где сниффер Tailscale зовётся
// `tailscale-disco`, а `fragment` и `record_fragment` вместе — ошибка
// загрузки. В 1.15.0-lx.1-rc.1…rc.5 и на всей линии 1.14 — прежнее.
const Core115Names = "1.15.0-lx.1-rc.6"

const (
	protocolTailscaleOld = "tailscale"
	protocolTailscaleNew = "tailscale-disco"
)

// ruleServiceKeys — ключи обычного правила сверх списков условий реестра:
// служебные и модификаторы условий (allowlists.json держит их вне «условий»
// намеренно).
var ruleServiceKeys = []string{
	"action", "type", "invert",
	"rule_set_ip_cidr_match_source", "rule_set_ipcidr_match_source",
}

// logicalRuleKeys — всё, что ядро знает у логического правила, кроме ключей
// действия: условия у него только внутри `rules`.
var logicalRuleKeys = []string{"action", "type", "mode", "rules", "invert"}

// conditionsSince — условия, которых нет в ядрах младше названного.
var conditionsSince = map[string]string{
	"dns_server_address":  "1.15.0-lx.1-rc.1",
	"dns_search_domain":   "1.15.0-lx.1-rc.1",
	"gateway_mac_address": "1.15.0-lx.1-rc.6",
}

// ruleSectionShape — секция правил: список условий реестра, свои служебные
// ключи и ключи действий `reject` и `route-options` (option/rule_action.go
// ядра).
type ruleSectionShape struct {
	conditions string
	service    []string
	// notHere — есть в списке условий реестра, но не в правиле этой секции:
	// `rules` — только у логического, `client` — только у route.
	notHere []string
	actions map[string][]string
}

var rejectActionKeys = []string{"method", "no_drop"}

var ruleSections = map[string]ruleSectionShape{
	"route": {
		conditions: "route_rule_conditions",
		notHere:    []string{"rules"},
		actions: map[string][]string{
			"reject": rejectActionKeys,
			"route-options": {
				"override_address", "override_port", "network_strategy", "fallback_delay",
				"udp_disable_domain_unmapping", "udp_connect", "udp_timeout",
				"tls_fragment", "tls_fragment_fallback_delay", "tls_record_fragment",
				"tls_spoof", "tls_spoof_method",
			},
		},
	},
	"dns": {
		conditions: "dns_rule_conditions",
		notHere:    []string{"rules", "client"},
		service:    []string{"match_response", "rule_set_ip_cidr_accept_empty", "race"},
		actions: map[string][]string{
			"reject": rejectActionKeys,
			"route-options": {
				"timeout", "strategy", "disable_cache", "disable_optimistic_cache",
				"rewrite_ttl", "client_subnet", "remove_client_subnet",
			},
		},
	},
}

// AdaptSectionForCore — секция готового конфига под ядро версии version и
// список правок для журнала. Правок нет — те же байты.
//
//   - route, dns: у правил `reject` и `route-options` снимаются ключи, которых
//     у такого правила нет. До 1.14.10-lx.57 ядро их молча пропускало, с неё —
//     ошибка загрузки; правило работает как раньше. От версии зависят только
//     conditionsSince.
//   - route, dns: сниффер и протокол Tailscale — под именем, которое ядро знает.
//   - везде: из пары `fragment` + `record_fragment` ядру с Core115Names остаётся
//     `record_fragment` (оно берёт один способ, а `fragment` у узла под detour
//     ядро снимает само — lx.detour.strip). В правиле `route-options` такую пару
//     отвергает и ядро 1.14 — там она снимается всегда.
//
// Пустая version — правок по версии нет, как у прочих гейтов.
func AdaptSectionForCore(section string, raw json.RawMessage, version string) (json.RawMessage, []string) {
	version = strings.TrimSpace(version)
	shape, hasRules := ruleSections[section]
	newNames := version != "" && CoreAtLeast(version, Core115Names)
	fragments := newNames && bytes.Contains(raw, []byte(`record_fragment"`))
	if !fragments && !hasRules {
		return raw, nil
	}
	var v interface{}
	if json.Unmarshal(raw, &v) != nil {
		return raw, nil
	}
	notes := map[string]bool{}
	if fragments {
		dropDoubleFragment(v, notes)
	}
	if m, ok := v.(map[string]interface{}); ok && hasRules {
		rules, _ := m["rules"].([]interface{})
		kept := make([]interface{}, 0, len(rules))
		for _, r := range rules {
			if rule, ok := r.(map[string]interface{}); ok {
				if !dropForeignActionKeys(section, shape, rule, version, notes) {
					continue
				}
				if rule["action"] == "route-options" {
					// Здесь пара запрещена и ядром 1.14.
					dropFragmentPair(rule, "tls_", notes)
				}
				if version != "" {
					renameTailscaleProtocol(rule, newNames, notes)
				}
			}
			kept = append(kept, r)
		}
		if len(kept) < len(rules) {
			m["rules"] = kept
		}
	}
	if len(notes) == 0 {
		return raw, nil
	}
	out, err := json.Marshal(v)
	if err != nil {
		return raw, nil
	}
	list := make([]string, 0, len(notes))
	for n := range notes {
		list = append(list, n)
	}
	sort.Strings(list)
	return out, list
}

// AdaptListForCore — то же для списка тел узлов (outbounds, endpoints);
// исходный список не меняется.
func AdaptListForCore(entries []json.RawMessage, version string) ([]json.RawMessage, []string) {
	var out []json.RawMessage
	var notes []string
	for i, raw := range entries {
		fixed, n := AdaptSectionForCore("", raw, version)
		if len(n) == 0 {
			continue
		}
		if out == nil {
			out = append(make([]json.RawMessage, 0, len(entries)), entries...)
			notes = n
		}
		out[i] = fixed
	}
	if out == nil {
		return entries, nil
	}
	return out, notes
}

// dropForeignActionKeys снимает с правила ключи, которых ядро у него не знает.
// false — вместе с ними ушло последнее условие: такое правило перехватило бы
// всё, и в конфиг оно не идёт.
func dropForeignActionKeys(section string, shape ruleSectionShape, rule map[string]interface{}, version string, notes map[string]bool) bool {
	action, _ := rule["action"].(string)
	own, ok := shape.actions[action]
	if !ok {
		return true
	}
	known := map[string]bool{}
	isCondition := map[string]bool{}
	add := func(list []string) {
		for _, k := range list {
			known[k] = true
		}
	}
	reg, err := registry.Get()
	if err != nil {
		return true
	}
	conditions := reg.Allowlist(shape.conditions)
	if len(conditions) == 0 {
		return true
	}
	// Условие чужой секции (query_type у route) ядро не знает, но автор им
	// сужал правило: его потеря — тоже потеря условия.
	for _, other := range ruleSections {
		for _, k := range reg.Allowlist(other.conditions) {
			isCondition[k] = true
		}
	}
	for k := range conditionsSince {
		isCondition[k] = true
	}
	if section == "route" {
		delete(isCondition, "outbound") // условие только у dns, здесь — цель
	}
	if rule["type"] == "logical" {
		add(logicalRuleKeys)
	} else {
		add(conditions)
		for _, k := range shape.notHere {
			delete(known, k)
		}
		add(ruleServiceKeys)
		add(shape.service)
		for k, since := range conditionsSince {
			known[k] = version == "" || CoreAtLeast(version, since)
		}
	}
	add(own)
	lost, left := false, false
	for k := range rule {
		if known[k] {
			left = left || isCondition[k]
		} else {
			lost = lost || isCondition[k]
			delete(rule, k)
			notes[section+" rule with action "+action+": key "+k+" dropped, the core does not take it there"] = true
		}
	}
	if lost && !left {
		notes[section+" rule with action "+action+" left out: the core does not know its only condition"] = true
		return false
	}
	return true
}

// renameTailscaleProtocol меняет имя в `protocol` и `sniffer` правила и его
// под-правил.
func renameTailscaleProtocol(rule map[string]interface{}, newNames bool, notes map[string]bool) {
	from, to := protocolTailscaleNew, protocolTailscaleOld
	if newNames {
		from, to = to, from
	}
	for _, key := range []string{"protocol", "sniffer"} {
		switch v := rule[key].(type) {
		case string:
			if v == from {
				rule[key] = to
				notes[key+" "+from+" written as "+to] = true
			}
		case []interface{}:
			for i, item := range v {
				if item == from {
					v[i] = to
					notes[key+" "+from+" written as "+to] = true
				}
			}
		}
	}
	subs, _ := rule["rules"].([]interface{})
	for _, s := range subs {
		if sub, ok := s.(map[string]interface{}); ok {
			renameTailscaleProtocol(sub, newNames, notes)
		}
	}
}

func dropDoubleFragment(v interface{}, notes map[string]bool) {
	switch x := v.(type) {
	case []interface{}:
		for _, item := range x {
			dropDoubleFragment(item, notes)
		}
	case map[string]interface{}:
		for _, prefix := range []string{"", "tls_"} {
			dropFragmentPair(x, prefix, notes)
		}
		for _, item := range x {
			dropDoubleFragment(item, notes)
		}
	}
}

func dropFragmentPair(m map[string]interface{}, prefix string, notes map[string]bool) {
	if m[prefix+"record_fragment"] == true && fragmentOn(m[prefix+"fragment"]) {
		delete(m, prefix+"fragment")
		notes[prefix+"fragment removed — the core takes only one of "+prefix+"fragment and "+prefix+"record_fragment"] = true
	}
}

// fragmentOn — `fragment: true` либо имя способа (форма ядра 1.15).
func fragmentOn(v interface{}) bool {
	s, isString := v.(string)
	return v == true || isString && s != ""
}
