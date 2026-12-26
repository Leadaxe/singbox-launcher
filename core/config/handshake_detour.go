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
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/debuglog"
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
// друг другу всё равно противоречат. coreVersion — ядро, которое исполнит конфиг.
func handshakeDetourConflict(n *ParsedNode, coreVersion string) *EmissionWarning {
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
		c := reg.ManagedConflict(n.Scheme, buildHandshakeDetourField, body, nodeflow.CoreReached(coreVersion))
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
	if res.Problem != "" || (res.Node != nil && dropped[res.Node]) || res.Tag == n.Tag || (res.Node == nil && targets.terminals[res.Tag] != "") {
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

// SetTerminals объявляет прямой и блокирующий выходы шаблона.
func (t *NodeLinkTargets) SetTerminals(direct, block string) {
	if t == nil {
		return
	}
	t.terminals = map[string]string{}
	if direct = strings.TrimSpace(direct); direct != "" {
		t.terminals[direct] = "direct"
	}
	if block = strings.TrimSpace(block); block != "" {
		t.terminals[block] = "block"
	}
}

// IsTerminalType — прямой или блокирующий выход, чьим бы он ни был: шаблона или
// своим узлом человека.
func IsTerminalType(typ string) bool { return typ == "direct" || typ == "block" }

// HandshakeTargetFits — можно ли открыть туннель через tag (контракт 1.1.276). Прямой
// выход рядом с серверами в группе с ручным выбором годится: человек выбирает его
// сам. Не годятся: сам прямой или блокирующий выход; блокировка где угодно в
// составе; прямой выход, который может взять автовыбор; группа, где кроме прямого
// выхода ничего нет. Состав — вглубь. types — типы outbound'ов по тегам, неизвестный
// тег — сервер; members — куда ведёт группа (весь состав) и цепочка (последняя
// позиция).
func HandshakeTargetFits(tag string, types map[string]string, members map[string][]string) bool {
	if IsTerminalType(types[tag]) {
		return false
	}
	type step struct {
		tag  string
		auto bool
	}
	seen := map[step]bool{}
	direct, server := false, false
	var walk func(step) bool
	walk = func(s step) bool {
		if seen[s] {
			return true
		}
		seen[s] = true
		switch types[s.tag] {
		case "block":
			return false
		case "direct":
			direct = true
			return !s.auto
		case "selector", "urltest", configtypes.ChainOutboundType:
			auto := s.auto || types[s.tag] == "urltest"
			for _, m := range members[s.tag] {
				if !walk(step{m, auto}) {
					return false
				}
			}
		default:
			server = true
		}
		return true
	}
	return walk(step{tag: tag}) && (server || !direct)
}

// ExitMembers — члены записи, через которые из неё выходит трафик: у группы все, у
// цепочки последняя позиция, у прочих никакие.
func ExitMembers(typ string, outbounds []string) []string {
	switch typ {
	case "selector", "urltest":
		return outbounds
	case configtypes.ChainOutboundType:
		if len(outbounds) > 0 {
			return outbounds[len(outbounds)-1:]
		}
	}
	return nil
}

// markHandshakePaths записывает узлам с handshake_detour все теги, через которые
// идёт открытие: цель, её detour и так далее до первой цели, которая не узел.
// Группа из этого пути такой узел в состав не берёт.
func markHandshakePaths(nodes []*ParsedNode) {
	var byTag map[string]*ParsedNode
	for _, n := range nodes {
		if n == nil || n.CanonicalHandshakeDetour == nil {
			continue
		}
		if byTag == nil {
			byTag = make(map[string]*ParsedNode, len(nodes))
			for _, x := range nodes {
				if x != nil {
					byTag[x.Tag] = x
				}
			}
		}
		n.HandshakePath = nil
		seen := map[string]bool{n.Tag: true}
		for t := nodeDetourTarget(n); t != "" && !seen[t]; t = nodeDetourTarget(byTag[t]) {
			seen[t] = true
			n.HandshakePath = append(n.HandshakePath, t)
		}
	}
}

// dropHandshakeToTerminals снимает узлы, чей помощник в собранном составе групп
// не годится (HandshakeTargetFits).
func dropHandshakeToTerminals(nodes []*ParsedNode, proxies []ProxySource, emitted []string, terminals map[string]string) ([]*ParsedNode, map[string]bool, []EmissionWarning) {
	var members map[string][]string
	var types map[string]string
	gone := map[string]bool{}
	var warnings []EmissionWarning
	kept := make([]*ParsedNode, 0, len(nodes))
	for _, n := range nodes {
		if n == nil || n.CanonicalHandshakeDetour == nil {
			kept = append(kept, n)
			continue
		}
		if members == nil {
			members, types = map[string][]string{}, map[string]string{}
			for tag, typ := range terminals {
				types[tag] = typ
			}
			for _, raw := range emitted {
				if e, ok := parseEmittedSelector(raw); ok {
					members[e.Tag], types[e.Tag] = ExitMembers(e.Type, e.Outbounds), e.Type
				}
			}
		}
		if HandshakeTargetFits(nodeDetourTarget(n), types, members) {
			kept = append(kept, n)
			continue
		}
		gone[n.Tag] = true
		w := *handshakeDetourUnavailable(n)
		if n.SourceIndex >= 0 && n.SourceIndex < len(proxies) {
			w.SourceID = strings.TrimSpace(proxies[n.SourceIndex].ID)
			w.SourceLabel = sourceDisplayName(proxies[n.SourceIndex], n.SourceIndex)
		}
		warnings = append(warnings, w)
		debuglog.WarnLog("nodelink: %s", w.Text)
	}
	return kept, gone, warnings
}

// withoutEmittedTags — строки прохода без записей с тегами gone.
func withoutEmittedTags(emitted []string, gone map[string]bool) []string {
	kept := make([]string, 0, len(emitted))
	for _, raw := range emitted {
		if e, ok := parseEmittedSelector(raw); ok && gone[e.Tag] {
			continue
		}
		kept = append(kept, raw)
	}
	return kept
}
