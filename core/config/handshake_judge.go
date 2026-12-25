// File handshake_judge.go — что можно сказать о handshake_detour узла до сборки:
// окну сервера и API отвечает одна и та же проверка, на тех же данных реестра,
// по которым узел снимает сборка (handshake_detour.go).
package config

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/locale"
)

// HandshakeServerFix — адрес WARP, на котором туннель с jump-сервером проверен.
const HandshakeServerFix = "162.159.198.2"

// handshakeBadServers — адреса WARP, где туннель с jump-сервером не открывается:
// первый туннель идёт по TCP, а на 198.1 по TCP отвечает не WARP (замер ядра);
// 192.1 — адрес WireGuard, MASQUE там нет. О прочих адресах ничего не говорим: у
// Zero Trust и WARP+ они свои.
var handshakeBadServers = map[string]bool{"162.159.198.1": true, "162.159.192.1": true}

// HandshakeVerdict — итог проверки узла.
type HandshakeVerdict struct {
	// Applies — у протокола узла есть handshake_detour.
	Applies bool
	// MinCore — с какого ядра он работает; OldCore — ядро, которое исполнит
	// конфиг, старше. Версия неизвестна — тоже OldCore: на сборке узел снимется.
	MinCore string
	OldCore bool
	// Detour — узел уже подключается через другой сервер.
	Detour bool
	// Conflict — чего ещё ядро рядом с ним не примет (текст реестра); пусто —
	// препятствий нет.
	Conflict string
	// BadServer — на этом адресе туннель не открывается, проверен HandshakeServerFix.
	BadServer bool
}

// JudgeHandshake судит тело узла. detour — узел подключается через другой сервер
// (своя ссылка или общая у папки), coreVersion — ядро, которое исполнит конфиг.
func JudgeHandshake(raw []byte, detour bool, coreVersion string) HandshakeVerdict {
	var v HandshakeVerdict
	var body map[string]interface{}
	reg, err := registry.Get()
	if err != nil || json.Unmarshal(raw, &body) != nil {
		return v
	}
	if old, ok := nodeflow.DemoteNode(body); ok {
		body = old
	}
	typ, _ := body["type"].(string)
	scheme, ok := reg.NodeSchemeForSingboxType(typ)
	if !ok {
		return v
	}
	field, ok := reg.Field(scheme, buildHandshakeDetourField)
	if !ok {
		return v
	}
	v.Applies, v.MinCore, v.Detour = true, field.MinCore, detour
	coreVersion = strings.TrimSpace(coreVersion)
	v.OldCore = coreVersion == "" || !nodeflow.CoreAtLeast(coreVersion, field.MinCore)
	delete(body, buildDetourField) // о нём говорит Detour
	body[buildHandshakeDetourField] = "-"
	if c := reg.ManagedConflict(scheme, buildHandshakeDetourField, body); c != nil {
		v.Conflict = c.ReasonEn
		if locale.GetLang() == "ru" && c.ReasonRu != "" {
			v.Conflict = c.ReasonRu
		}
	}
	server, _ := body["server"].(string)
	server = strings.TrimSpace(server)
	v.BadServer = handshakeBadServers[server]
	return v
}

// DirectionsToTerminals — теги групп, через которые трафик может уйти в прямой или
// блокирующий выход (вглубь): jump-сервером такая группа не бывает. Двойник
// `-auto` состоит из одних серверов и сюда не попадает.
func DirectionsToTerminals(dirs []configtypes.Direction, terminals []string) map[string]bool {
	exits := make(map[string]bool, len(terminals))
	for _, t := range terminals {
		if t = strings.TrimSpace(t); t != "" {
			exits[t] = true
		}
	}
	members := make(map[string][]string, len(dirs))
	for i := range dirs {
		list := make([]string, 0, len(dirs[i].AddOutbounds))
		for _, o := range dirs[i].AddOutbounds {
			list = append(list, strings.TrimSpace(o))
		}
		members[strings.TrimSpace(dirs[i].Tag)] = list
	}
	out := map[string]bool{}
	for tag := range members {
		if CanReachTerminal(tag, exits, members) {
			out[tag] = true
		}
	}
	for t := range exits {
		out[t] = true
	}
	return out
}

// IsTerminalBody — тело узла — прямой или блокирующий выход.
func IsTerminalBody(raw []byte) bool {
	var body struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(raw, &body) == nil && IsTerminalType(body.Type)
}
