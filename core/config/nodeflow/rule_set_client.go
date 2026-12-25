package nodeflow

import (
	"encoding/json"
	"strings"
)

// RuleSetClientMinCore — линия ядра, на которой удалённый набор правил с
// `download_detour` или вовсе без клиента загрузки останавливает ядро на
// запуске (опции устарели в 1.14, `sing-box check` об этом молчит). Новую
// форму, `http_client`, знает и 1.14, поэтому обратный ход не нужен.
const RuleSetClientMinCore = "1.15.0"

// AdaptRuleSetsForCore пишет удалённым наборам секции route `http_client`: через
// выход из `download_detour`, а без него — через выход по умолчанию, как ядро
// качало их и раньше. outbounds — все исходящие и endpoint'ы конфига. Менять
// нечего, версия младше порога или неизвестна — те же байты и false.
func AdaptRuleSetsForCore(route json.RawMessage, outbounds []json.RawMessage, version string) (json.RawMessage, bool) {
	version = strings.TrimSpace(version)
	if version == "" || !CoreAtLeast(version, RuleSetClientMinCore) {
		return route, false
	}
	r, ok := decodeObject(route)
	if !ok {
		return route, false
	}
	sets, _ := r["rule_set"].([]interface{})
	_, hasDefault := r["default_http_client"]
	final, _ := r["final"].(string)
	changed := false
	for _, item := range sets {
		rs, ok := item.(map[string]interface{})
		if !ok || rs["type"] != "remote" || rs["http_client"] != nil {
			continue
		}
		detour, _ := rs["download_detour"].(string)
		if detour == "" {
			if hasDefault {
				continue
			}
			detour = final
			if detour == "" {
				detour = firstTag(outbounds)
			}
		}
		delete(rs, "download_detour")
		rs["http_client"] = ruleSetClient(detour, outbounds)
		changed = true
	}
	if !changed {
		return route, false
	}
	out, err := json.Marshal(r)
	if err != nil {
		return route, false
	}
	return out, true
}

// ruleSetClient — клиент загрузки через выход detour. Прямой выход без своих
// настроек ядро в `detour` не принимает («detour to an empty direct outbound
// makes no sense»), а пустой клиент считает незаданным: тогда пишется срок
// соединения, равный умолчанию ядра.
func ruleSetClient(detour string, outbounds []json.RawMessage) map[string]interface{} {
	if detour == "" || plainDirect(detour, outbounds) {
		return map[string]interface{}{"connect_timeout": "5s"}
	}
	return map[string]interface{}{"detour": detour}
}

// plainDirect — тег называет `direct` без настроек соединения.
func plainDirect(tag string, outbounds []json.RawMessage) bool {
	for _, raw := range outbounds {
		body, ok := decodeObject(raw)
		if !ok || body["tag"] != tag {
			continue
		}
		if body["type"] != "direct" {
			return false
		}
		for k := range body {
			switch k {
			case "type", "tag", "override_address", "override_port":
			default:
				return false
			}
		}
		return true
	}
	return false
}

func firstTag(outbounds []json.RawMessage) string {
	for _, raw := range outbounds {
		if body, ok := decodeObject(raw); ok {
			tag, _ := body["tag"].(string)
			return tag
		}
	}
	return ""
}
