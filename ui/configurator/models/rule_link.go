package models

// Правила ссылкой (SPEC 220, BACKUP.md §12): перенос записей файла правил в
// модель Конфигуратора и обратно. Запись → вид правила идёт тем же путём, что
// открытие состояния (LegacyCustomRulesFromRules → PersistedCustomRuleToRuleState),
// вид → запись — тем же, что сохранение (customRuleStateToV6Rule).

import (
	"encoding/json"

	corestate "singbox-launcher/core/state"
)

// AppendImportedRules добавляет правила в конец пользовательской зоны оси, в
// порядке списка. Возвращает число добавленных.
func AppendImportedRules(m *WizardModel, rules []corestate.Rule) int {
	if m == nil {
		return 0
	}
	added := 0
	for _, r := range rules {
		views := corestate.LegacyCustomRulesFromRules([]corestate.Rule{r})
		if len(views) != 1 {
			continue
		}
		rs := PersistedCustomRuleToRuleState(&views[0])
		if rs == nil {
			continue
		}
		rs.Rule.IsDefault = true
		rs.Num = NextRuleNum(m)
		m.CustomRules = append(m.CustomRules, rs)
		added++
	}
	if added > 0 {
		ReconcileRuleOrder(m)
		SortRuleOrderByAxis(m)
	}
	return added
}

// AppendImportedDNS добавляет свои DNS-серверы и DNS-правила.
func AppendImportedDNS(m *WizardModel, servers []corestate.DNSServer, rules []corestate.DNSRule) {
	if m == nil {
		return
	}
	for _, s := range servers {
		obj := make(map[string]interface{}, len(s.Body)+2)
		for k, v := range s.Body {
			obj[k] = v
		}
		obj["tag"] = s.Tag
		if !s.Enabled {
			obj["enabled"] = false
		}
		if raw, err := json.Marshal(obj); err == nil {
			m.DNSServers = append(m.DNSServers, json.RawMessage(raw))
		}
	}
	if len(rules) == 0 {
		return
	}
	for _, r := range rules {
		m.DNSUserRules = append(m.DNSUserRules, DNSUserRule{
			Name:    r.Name,
			Enabled: r.Enabled,
			Body:    r.Body,
		})
		m.DNSRuleOrder = append(m.DNSRuleOrder, DNSRuleSlot{Kind: DNSSlotKindUser, Index: len(m.DNSUserRules) - 1})
	}
	m.DNSRulesText = DNSUserRulesToText(m.DNSUserRules)
}

// RuleStatesToRecords — записи состояния для правил модели (как при
// сохранении). Правило, из которого запись не строится, пропускается.
func RuleStatesToRecords(rules []*RuleState) []corestate.Rule {
	out := make([]corestate.Rule, 0, len(rules))
	for _, rs := range rules {
		if r := customRuleStateToV6Rule(rs); r != nil {
			out = append(out, *r)
		}
	}
	return out
}

// UserDNSServerRecords — свои DNS-серверы модели с данными тегами, в форме
// записи (`kind: user`, тело без тега). Шаблонные и пресетные не попадают.
func UserDNSServerRecords(m *WizardModel, tags map[string]bool, templateTags map[string]bool) []corestate.DNSServer {
	if m == nil || len(tags) == 0 {
		return nil
	}
	var out []corestate.DNSServer
	for _, raw := range m.DNSServers {
		var obj map[string]interface{}
		if json.Unmarshal(raw, &obj) != nil {
			continue
		}
		tag, _ := obj["tag"].(string)
		if tag == "" || !tags[tag] || templateTags[tag] || indexColon(tag) > 0 {
			continue
		}
		enabled := true
		if e, ok := obj["enabled"].(bool); ok {
			enabled = e
		}
		body := make(map[string]interface{}, len(obj))
		for k, v := range obj {
			if k != "tag" && k != "enabled" {
				body[k] = v
			}
		}
		out = append(out, corestate.DNSServer{Kind: corestate.DNSServerKindUser, Tag: tag, Enabled: enabled, Body: body})
	}
	return out
}
