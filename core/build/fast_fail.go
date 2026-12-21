package build

// Мгновенный отказ туннеля, который не довезёт соединение (ядро форка,
// `lx.fast_fail`). Строка sniff с `tcp_lookahead` ведёт TCP по IPv6 дальше по
// правилам до того, как известно имя сайта: туннель без IPv6 отвечает
// отказом, и программа сразу берёт IPv4-адрес. По IPv4 без имени не ведём —
// запасного адреса у программы нет. Правила пользователя не меняются: отказ,
// подошедший без имени, — настоящий отказ (решение владельца 19.12.2026).
//
// Ключи пишутся только ядру, которое их знает (nodeflow.FastFailSupported).

import (
	"encoding/json"

	"singbox-launcher/core/config/nodeflow"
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
