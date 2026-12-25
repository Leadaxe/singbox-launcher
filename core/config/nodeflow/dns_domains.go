// File dns_domains.go — DNS-правила готового конфига под ядро 1.15: они работают по
// доменам, IP-адреса на выбор DNS не влияют (решение владельца 25.12.2026; L×Box —
// app/lib/services/builder/dns_ip_rules.dart, правила те же).
//
// Зачем: программа sing-box 1.15 завершается при запуске, если DNS-правило сверяет
// ответ с адресами или несёт strategy, а `check` об этом молчит. Библиотека в L×Box
// только предупреждает, поэтому там strategy и список с неизвестным составом
// остаются, а здесь — нет. Ядру 1.14 и неизвестной версии секция не меняется.
package nodeflow

import (
	"encoding/json"
	"strings"
)

// DNSDomainsCore — с какого ядра DNS-правила пишутся только по доменам.
const DNSDomainsCore = "1.15.0-lx.1-rc.1"

// RuleSetContents — что лежит в наборе правил с точки зрения DNS; делится так же,
// как в ядре (buildRuleSetMetadata): IP-сети и всё остальное.
type RuleSetContents struct {
	HasIP, HasOther, HasQueryType bool
}

func (c RuleSetContents) ipOnly() bool { return c.HasIP && !c.HasOther }
func (c RuleSetContents) mixed() bool  { return c.HasIP && c.HasOther }

// Add учитывает правило набора, вложенные — тоже.
func (c *RuleSetContents) Add(rule map[string]interface{}) {
	if rule["type"] == "logical" {
		nested, _ := rule["rules"].([]interface{})
		for _, r := range nested {
			if m, ok := r.(map[string]interface{}); ok {
				c.Add(m)
			}
		}
		return
	}
	for k, v := range rule {
		switch {
		case k == "type" || k == "invert" || !isSet(v):
		case k == "ip_cidr":
			c.HasIP = true
		default:
			c.HasOther = true
			c.HasQueryType = c.HasQueryType || k == "query_type"
		}
	}
}

// RuleSetContentsOf — состав набора route.rule_set, которого нет в самом конфиге
// (файл или ссылка); false — неизвестен. Ставит слой приложения, сети не ждёт.
var RuleSetContentsOf func(ruleSet map[string]interface{}) (RuleSetContents, bool)

// Что стало с DNS-правилом.
const (
	DNSRuleOnlyIP       = "only_ip"       // снято: в нём только IP-адреса
	DNSRuleUnknownSet   = "unknown_set"   // снято: состав списка не узнать
	DNSRuleIPDropped    = "ip_dropped"    // адреса сняты, работает по доменам
	DNSRuleStrategyGone = "strategy_gone" // снята strategy
)

// DNSRuleChange — правка одного DNS-правила. Rule — правило до правки.
type DNSRuleChange struct {
	Index int
	Rule  map[string]interface{}
	What  string
}

// Dropped — правила в конфиге больше нет.
func (c DNSRuleChange) Dropped() bool {
	return c.What == DNSRuleOnlyIP || c.What == DNSRuleUnknownSet
}

// Правило ни с чем не совпадает: query_type переводит ядро в режим, где адреса
// наборов оно не смотрит, а домены работают как раньше.
const dnsModeRule = `{"domain":["dns-mode.invalid"],"query_type":["TXT"],"action":"reject"}`

var dnsDomainKeys = []string{"domain", "domain_suffix", "domain_keyword", "domain_regex"}

// DNSRulesByDomains — секция dns ядру версии version. Правок нет — те же байты.
func DNSRulesByDomains(dns, route json.RawMessage, version string) (json.RawMessage, []DNSRuleChange) {
	version = KnownVersion(version)
	if version == "" || !CoreAtLeast(version, DNSDomainsCore) {
		return dns, nil
	}
	var section map[string]json.RawMessage
	var rules []json.RawMessage
	if json.Unmarshal(dns, &section) != nil || json.Unmarshal(section["rules"], &rules) != nil || len(rules) == 0 {
		return dns, nil
	}
	f := dnsDomainsFilter{sets: ruleSetsByTag(route), seen: map[string]*RuleSetContents{}}
	kept := make([]json.RawMessage, 0, len(rules)+1)
	var changes []DNSRuleChange
	newMode, mixed := false, false
	for i, raw := range rules {
		var rule map[string]interface{}
		if json.Unmarshal(raw, &rule) != nil {
			kept = append(kept, raw)
			continue
		}
		f.unknown = false
		next, left := f.rule(rule)
		if !left {
			what := DNSRuleOnlyIP
			if f.unknown {
				what = DNSRuleUnknownSet
			}
			changes = append(changes, DNSRuleChange{Index: i, Rule: rule, What: what})
			continue
		}
		touched := next != nil
		if touched {
			changes = append(changes, DNSRuleChange{Index: i, Rule: rule, What: DNSRuleIPDropped})
		} else {
			next = rule
		}
		if s, _ := next["strategy"].(string); s != "" && s != "as_is" {
			next = without(next, "strategy")
			touched = true
			changes = append(changes, DNSRuleChange{Index: i, Rule: rule, What: DNSRuleStrategyGone})
			if next["action"] == "route-options" && !hasDNSOption(next) {
				continue // пустое действие ядро не загрузит
			}
		}
		newMode = newMode || f.newMode(next, true)
		mixed = mixed || f.mixed(next)
		if touched {
			enc, err := json.Marshal(next)
			if err != nil {
				return dns, nil
			}
			raw = enc
		}
		kept = append(kept, raw)
	}
	add := mixed && !newMode
	if add {
		kept = append(kept, json.RawMessage(dnsModeRule))
	}
	if len(changes) == 0 && !add {
		return dns, nil
	}
	enc, err := json.Marshal(kept)
	if err != nil {
		return dns, nil
	}
	section["rules"] = enc
	out, err := json.Marshal(section)
	if err != nil {
		return dns, nil
	}
	return out, changes
}

type dnsDomainsFilter struct {
	sets    map[string]map[string]interface{}
	seen    map[string]*RuleSetContents // nil — состав неизвестен
	unknown bool                        // из правила ушёл список с неизвестным составом
}

func ruleSetsByTag(route json.RawMessage) map[string]map[string]interface{} {
	var r struct {
		RuleSet []map[string]interface{} `json:"rule_set"`
	}
	_ = json.Unmarshal(route, &r)
	out := make(map[string]map[string]interface{}, len(r.RuleSet))
	for _, rs := range r.RuleSet {
		if tag, _ := rs["tag"].(string); tag != "" {
			out[tag] = rs
		}
	}
	return out
}

func (f *dnsDomainsFilter) contents(tag string) *RuleSetContents {
	if c, ok := f.seen[tag]; ok {
		return c
	}
	var found *RuleSetContents
	if rs := f.sets[tag]; rs != nil {
		typ, _ := rs["type"].(string)
		if rules, inline := rs["rules"].([]interface{}); inline && (typ == "" || typ == "inline") {
			found = &RuleSetContents{}
			found.Add(map[string]interface{}{"type": "logical", "rules": rules})
		} else if RuleSetContentsOf != nil {
			if c, ok := RuleSetContentsOf(rs); ok {
				found = &c
			}
		}
	}
	f.seen[tag] = found
	return found
}

// rule — правило без условий по адресам ответа. nil — менять нечего; false — без
// них не осталось условия по домену, и правило перехватило бы чужие запросы.
func (f *dnsDomainsFilter) rule(rule map[string]interface{}) (map[string]interface{}, bool) {
	if rule["type"] == "logical" {
		nested, _ := rule["rules"].([]interface{})
		changed, lost := false, false
		kept := make([]interface{}, 0, len(nested))
		for _, r := range nested {
			m, ok := r.(map[string]interface{})
			if !ok {
				kept = append(kept, r)
				continue
			}
			next, left := f.rule(m)
			switch {
			case !left:
				changed, lost = true, true
			case next != nil:
				changed = true
				kept = append(kept, next)
			default:
				kept = append(kept, r)
			}
		}
		if !changed {
			return nil, true
		}
		// `and` без снятой части стало бы шире: остаётся, только если его держит
		// домен. `or` без части — уже.
		if len(kept) == 0 || (lost && rule["mode"] != "or" && !anyDomain(kept)) {
			return nil, false
		}
		out := without(rule)
		out["rules"] = kept
		return out, true
	}

	if isSet(rule["match_response"]) {
		return nil, true // сверка с ответом записана явно
	}
	tags := stringList(rule["rule_set"])
	left := make([]interface{}, 0, len(tags))
	for _, tag := range tags {
		c := f.contents(tag)
		if c == nil {
			f.unknown = true
			continue
		}
		if !c.ipOnly() {
			left = append(left, tag)
		}
	}
	lost := len(left) != len(tags)
	var drop []string
	for _, k := range []string{"ip_cidr", "ip_is_private", "ip_accept_any"} {
		if isSet(rule[k]) {
			drop, lost = append(drop, k), true
		}
	}
	if isSet(rule["rule_set_ip_cidr_accept_empty"]) {
		drop = append(drop, "rule_set_ip_cidr_accept_empty")
	}
	if !lost && len(drop) == 0 {
		return nil, true
	}
	out := without(rule, drop...)
	if len(left) != len(tags) {
		delete(out, "rule_set")
		if len(left) > 0 {
			out["rule_set"] = left
		}
	}
	return out, !lost || hasDomain(out)
}

// newMode — с этим правилом ядро и так не сверяет ответы с адресами
// (dns/router.go: defaultRuleDisablesLegacyDNSMode, …ActionDisables…).
func (f *dnsDomainsFilter) newMode(rule map[string]interface{}, top bool) bool {
	if top && (rule["action"] == "evaluate" || rule["action"] == "respond" || isSet(rule["race"]) ||
		isSet(rule["speculative"]) || isSet(rule["disable_optimistic_cache"])) {
		return true
	}
	if nested, ok := rule["rules"].([]interface{}); ok && rule["type"] == "logical" {
		for _, r := range nested {
			if m, ok := r.(map[string]interface{}); ok && f.newMode(m, false) {
				return true
			}
		}
		return false
	}
	for _, k := range []string{"query_type", "ip_version", "match_response", "response_answer", "response_ns", "response_extra"} {
		if isSet(rule[k]) {
			return true
		}
	}
	if rule["response_rcode"] != nil {
		return true
	}
	for _, tag := range stringList(rule["rule_set"]) {
		if c := f.contents(tag); c != nil && c.HasQueryType {
			return true
		}
	}
	return false
}

// mixed — правило ссылается на список с доменами и адресами ответа.
func (f *dnsDomainsFilter) mixed(rule map[string]interface{}) bool {
	if nested, ok := rule["rules"].([]interface{}); ok && rule["type"] == "logical" {
		for _, r := range nested {
			if m, ok := r.(map[string]interface{}); ok && f.mixed(m) {
				return true
			}
		}
		return false
	}
	if isSet(rule["rule_set_ip_cidr_match_source"]) {
		return false
	}
	for _, tag := range stringList(rule["rule_set"]) {
		if c := f.contents(tag); c != nil && c.mixed() {
			return true
		}
	}
	return false
}

func hasDomain(rule map[string]interface{}) bool {
	for _, k := range dnsDomainKeys {
		if isSet(rule[k]) {
			return true
		}
	}
	return isSet(rule["rule_set"])
}

func anyDomain(rules []interface{}) bool {
	for _, r := range rules {
		m, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		if nested, _ := m["rules"].([]interface{}); m["type"] == "logical" {
			if anyDomain(nested) {
				return true
			}
		} else if hasDomain(m) {
			return true
		}
	}
	return false
}

func hasDNSOption(rule map[string]interface{}) bool {
	for _, k := range ruleSections["dns"].actions["route-options"] {
		if isSet(rule[k]) {
			return true
		}
	}
	return false
}

// without — копия правила без ключей keys.
func without(rule map[string]interface{}, keys ...string) map[string]interface{} {
	out := make(map[string]interface{}, len(rule))
	for k, v := range rule {
		out[k] = v
	}
	for _, k := range keys {
		delete(out, k)
	}
	return out
}

// isSet — значение не пустое: пустое ядро считает не написанным.
func isSet(v interface{}) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	case []interface{}:
		return len(x) > 0
	case map[string]interface{}:
		return len(x) > 0
	}
	return true
}

func stringList(v interface{}) []string {
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) != "" {
			return []string{x}
		}
	case []interface{}:
		out := make([]string, 0, len(x))
		for _, s := range x {
			if str, ok := s.(string); ok && str != "" {
				out = append(out, str)
			}
		}
		return out
	}
	return nil
}
