package tabs

import (
	"encoding/json"
	"testing"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// SPEC 212: ⚠ стоит ровно у той группы, которую сборка не выпустит, а
// зачёркнут ровно тот участник, который в конфиг не попадёт.
func TestDNSConfigServerTags(t *testing.T) {
	model := func(servers ...string) *wizardmodels.WizardModel {
		m := &wizardmodels.WizardModel{}
		for _, s := range servers {
			m.DNSServers = append(m.DNSServers, json.RawMessage(s))
		}
		return m
	}
	const group = `{"tag":"g","type":"group","enabled":true,"servers":["a","b"]}`

	// Все участники выключены — группа снимается.
	live, emptied := dnsConfigServerTags(model(group,
		`{"tag":"a","type":"udp","enabled":false}`, `{"tag":"b","type":"udp","enabled":false}`))
	if !emptied["g"] || live["g"] || live["a"] {
		t.Errorf("все выключены: live=%v emptied=%v", live, emptied)
	}

	// Один включён — группа остаётся, выключенный не «живой».
	live, emptied = dnsConfigServerTags(model(group,
		`{"tag":"a","type":"udp","enabled":false}`, `{"tag":"b","type":"udp","enabled":true}`))
	if emptied["g"] || !live["g"] || live["a"] || !live["b"] {
		t.Errorf("один включён: live=%v emptied=%v", live, emptied)
	}

	// Выключенный участник нужен DNS-опции правила маршрута: сборка его
	// выпускает, значит группа не пуста и пометки нет.
	m := model(group, `{"tag":"a","type":"udp","enabled":false}`, `{"tag":"b","type":"udp","enabled":false}`)
	rule := &wizardmodels.RuleState{Enabled: true, DNS: &corestate.RuleDNS{Enabled: true, ServerTag: "a"}}
	rule.Rule.Label = "My rule"
	rule.Rule.Rule = map[string]interface{}{"domain_suffix": []interface{}{"example.com"}, "outbound": "direct-out"}
	m.CustomRules = []*wizardmodels.RuleState{rule}
	if len(ruleDNSServerUsers(m, "a")) == 0 {
		t.Fatal("фикстура: правило не даёт DNS-зеркала на сервер a")
	}
	live, emptied = dnsConfigServerTags(m)
	if emptied["g"] || !live["a"] || live["b"] {
		t.Errorf("участник нужен правилу: live=%v emptied=%v", live, emptied)
	}

	// Выключенная группа пометку не получает; вложенная опустевшая группа
	// опустошает и внешнюю.
	live, emptied = dnsConfigServerTags(model(
		`{"tag":"off","type":"group","enabled":false,"servers":["a"]}`,
		`{"tag":"outer","type":"group","enabled":true,"servers":["g"]}`, group,
		`{"tag":"a","type":"udp","enabled":false}`, `{"tag":"b","type":"udp","enabled":false}`))
	if emptied["off"] || !emptied["g"] || !emptied["outer"] {
		t.Errorf("вложенные: live=%v emptied=%v", live, emptied)
	}
}

func TestDNSGroupMembersAfterMarks(t *testing.T) {
	if got := dnsGroupMembersAfterMarks(":  a, b", "g  ·  group"); got != ":  a, b" {
		t.Errorf("без меток: %q", got)
	}
	if got := dnsGroupMembersAfterMarks(":  a, b", "g  ·  group  🔒  ⚠"); got != "  ·  a, b" {
		t.Errorf("после меток: %q", got)
	}
	if got := dnsGroupMembersAfterMarks("", "g  ·  udp  🔒"); got != "" {
		t.Errorf("не группа: %q", got)
	}
}
