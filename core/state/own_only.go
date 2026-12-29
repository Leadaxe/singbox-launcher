package state

import (
	"encoding/json"

	"singbox-launcher/internal/debuglog"
)

// fromSubscription — узел прислала подписка, а не завёл человек: он лежит в
// подписке или в папке, которую подписка наполняет (origin.sub_url). Правка
// такого узла руками sub_url снимает, и узел становится своим.
func fromSubscription(container SourceKind, n *Node) bool {
	return container == SourceKindSubscription || n != nil && n.Origin != nil && n.Origin.SubURL != ""
}

// DropOwnOnlyFields снимает с узла подписки поля, которые действуют только у
// своего сервера (own_only реестра, контракт 1.1.296), и ставит узлу код о
// каждом. Звать только на узле, который прислала подписка. true — тело другое.
func DropOwnOnlyFields(n *Node) bool {
	if n == nil || n.Kind != SourceKindServer || len(n.Body) == 0 || migrationHooks.StripOwnOnly == nil {
		return false
	}
	body, warns := migrationHooks.StripOwnOnly(n.Body)
	if len(warns) == 0 {
		return false
	}
	n.Body = body
	n.Warnings = append(append([]NodeWarning{}, n.Warnings...), warns...)
	debuglog.WarnLog("state: node %q: settings of an own server left out (%s)", n.Tag, warningCodesLabel(warns))
	return true
}

// bodyWithoutOwnOnly — то же для сборки: в конфиг такие поля не идут, каким бы
// путём они ни попали в состояние.
func bodyWithoutOwnOnly(body json.RawMessage) json.RawMessage {
	if len(body) == 0 || migrationHooks.StripOwnOnly == nil {
		return body
	}
	if clean, warns := migrationHooks.StripOwnOnly(body); len(warns) > 0 {
		return clean
	}
	return body
}
