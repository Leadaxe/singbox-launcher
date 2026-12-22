// File profile_text.go — профиль OpenVPN (`.ovpn`): текст целиком — один узел
// (SPEC 222, контракт 1.1.251).
//
// Опознание, директивы, поля и отказы — таблица реестра
// (source_kinds.json `openvpn_profile`, protocols/openvpn-client.json
// `mappers.ovpn`); здесь только вход к ней.
package subscription

import (
	"errors"
	"fmt"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/linkmap"
	"singbox-launcher/core/config/registry"
)

// profileMapper — имя секции-маппера профиля в реестре.
const profileMapper = "ovpn"

// WarnOvpnCredentialsMissing — код «профиль требует логин и пароль»: форма
// показывает его своими словами.
const WarnOvpnCredentialsMissing = "ovpn_credentials_missing"

// IsProfileText — текст есть профиль OpenVPN: предикат вида источника
// реестра, а не проверка в коде.
func IsProfileText(text string) bool {
	plans, err := linkmap.Planes()
	if err != nil || strings.TrimSpace(text) == "" {
		return false
	}
	return linkmap.MatchesMapperKind(plans.Mappers(), profileMapper, text)
}

// ParseProfile собирает узел из текста профиля. hint — имя от вызывающего
// (имя файла): метка узла, когда профиль своей не несёт.
func ParseProfile(text, hint string, skipFilters []map[string]string) (*configtypes.ParsedNode, error) {
	plans, err := linkmap.Planes()
	if err != nil {
		return nil, err
	}
	scheme, plan, ok := linkmap.SelectKind(plans, profileMapper, text)
	if !ok {
		return nil, errors.New("not an OpenVPN profile")
	}
	reg, err := registry.Get()
	if err != nil {
		return nil, err
	}
	bodyType := reg.SingboxType(scheme)
	res, err := linkmap.ParseURIHint(plan, text, bodyType, hint, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid %s profile: %w", scheme, err)
	}
	node, err, _ := nodeFromEngine(plan, res, scheme, plan.Mapper.BodySource, bodyType, skipFilters)
	return node, err
}

// ProfileNamed — у узла профиля есть имя: метка своя либо от вызывающего, а
// не адрес сервера, которым подставляется отсутствие имени.
func ProfileNamed(node *configtypes.ParsedNode) bool {
	if node == nil {
		return false
	}
	first := node.Server
	if list, ok := node.Outbound["servers"].([]interface{}); ok && first == "" && len(list) > 0 {
		if m, isObj := list[0].(map[string]interface{}); isObj {
			first, _ = m["server"].(string)
		}
	}
	return node.Label != "" && node.Label != first
}

// RejectText — причина отказа разбора словами реестра на языке lang:
// заголовок и объяснение кода. Кода у ошибки нет — её собственный текст.
func RejectText(err error, lang string) string {
	if err == nil {
		return ""
	}
	var rej *linkmap.RejectError
	if errors.As(err, &rej) {
		if reg, rerr := registry.Get(); rerr == nil {
			if title, text, ok := reg.WarningText(rej.Code, lang, rej.Params); ok && title != "" {
				return title + "\n\n" + text
			}
		}
	}
	return err.Error()
}
