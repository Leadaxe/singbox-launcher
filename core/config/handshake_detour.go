// File handshake_detour.go — ссылка handshake_detour узла на сборке (контракт
// 1.1.261): через неё открывается туннель, дальше трафик идёт напрямую, а сайты
// видят страну этого узла.
//
// Отличие от detour одно: ссылка не разрешилась — узел выпадает, а не остаётся
// без неё. Без ключа он работал бы, но молча со своей страной.
package config

import (
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/locale"
)

// buildHandshakeDetourField — managed-поле тела, которое пишет сборка.
const buildHandshakeDetourField = "handshake_detour"

const (
	codeHandshakeDetourUnavailable = "handshake_detour_unavailable"
	codeHandshakeDetourConflict    = "handshake_detour_conflict"
)

const (
	emitHandshakeUnavailableText = "node %q is left out: it is opened through %q, which is not available"
	emitHandshakeConflictText    = "node %q is left out: it is opened through another server, but %s"
	emitHandshakeNoFieldText     = "the protocol of the node does not support it"
)

// stampPendingHandshakeDetour ставит узлу ссылку записи и ключ тела с сырым
// тегом цели. Ключ нужен раньше резолва: по нему узловой гейт ядра снимает узел
// на ядре, которое ключа не знает. Финальный тег пишет resolveHandshakeDetour.
func stampPendingHandshakeDetour(cn *configtypes.CanonicalNode, node *ParsedNode) {
	if cn.HandshakeDetour == nil || cn.Kind != canonicalKindServer {
		return
	}
	node.CanonicalHandshakeDetour = cn.HandshakeDetour
	if node.Outbound == nil {
		node.Outbound = map[string]interface{}{}
	}
	node.Outbound[buildHandshakeDetourField] = cn.HandshakeDetour.Tag
}

// handshakeDetourConflict — ключ с тем, что ядро рядом с ним не принимает. Пары
// — данные реестра (`conflicts` с `action: drop_node`). detour судится по
// ссылке, а не по итогу резолва: недоступный detour снимается, но две настройки
// друг другу всё равно противоречат.
func handshakeDetourConflict(n *ParsedNode) *EmissionWarning {
	if n == nil || n.CanonicalHandshakeDetour == nil {
		return nil
	}
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	code, reason := codeHandshakeDetourConflict, ""
	if _, known := reg.Field(n.Scheme, buildHandshakeDetourField); !known {
		reason = locale.T(emitHandshakeNoFieldText)
	} else {
		body := make(map[string]interface{}, len(n.Outbound)+1)
		for k, v := range n.Outbound {
			body[k] = v
		}
		if n.CanonicalDetour != nil {
			body[buildDetourField] = n.CanonicalDetour.Tag
		}
		c := reg.ManagedConflict(n.Scheme, buildHandshakeDetourField, body)
		if c == nil {
			return nil
		}
		code, reason = c.Code, c.ReasonEn
		if locale.GetLang() == "ru" && c.ReasonRu != "" {
			reason = c.ReasonRu
		}
	}
	params := map[string]string{"tag": n.Tag, "reason": reason}
	return &EmissionWarning{Code: code, Params: params,
		Text: registryWarningText(code, params, locale.Tf(emitHandshakeConflictText, n.Tag, reason))}
}

// resolveHandshakeDetour пишет узлу финальный тег цели. Не nil — цели нет, она
// выключена, сама выпала или это сам узел: носитель выпадает.
func resolveHandshakeDetour(n *ParsedNode, targets *NodeLinkTargets, dropped map[*ParsedNode]bool) *EmissionWarning {
	if n.CanonicalHandshakeDetour == nil {
		return nil
	}
	res := targets.Resolve(*n.CanonicalHandshakeDetour)
	if res.Problem != "" || (res.Node != nil && dropped[res.Node]) || res.Tag == n.Tag {
		return handshakeDetourUnavailable(n)
	}
	n.Outbound[buildHandshakeDetourField] = res.Tag
	return nil
}

// handshakeDetourUnavailable — запись о выпавшем носителе; nil — ссылки у узла
// нет.
func handshakeDetourUnavailable(n *ParsedNode) *EmissionWarning {
	if n == nil || n.CanonicalHandshakeDetour == nil {
		return nil
	}
	target := strings.TrimSpace(n.CanonicalHandshakeDetour.Tag)
	params := map[string]string{"tag": n.Tag, "target": target}
	return &EmissionWarning{Code: codeHandshakeDetourUnavailable, Params: params,
		Text: registryWarningText(codeHandshakeDetourUnavailable, params, locale.Tf(emitHandshakeUnavailableText, n.Tag, target))}
}
