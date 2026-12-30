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
	// Warmup — перед переходом на прямую линию ядро проводит на ней полное
	// рукопожатие (handshake_detour_warmup, контракт 1.1.304), положение настройки.
	// WarmupMinCore — с какого ядра она есть; WarmupOldCore — ядро старше или
	// неизвестно: узел работает, но настройка до него не доходит. WarmupAlways* —
	// то же для WarmupAlways: ему нужно ядро новее.
	Warmup              WarmupMode
	WarmupMinCore       string
	WarmupOldCore       bool
	WarmupAlwaysMinCore string
	WarmupAlwaysOldCore bool
}

// WarmupMode — положение прогрева прямой линии.
type WarmupMode string

const (
	WarmupAuto   WarmupMode = "auto"   // с прогревом и без него по очереди; ключа нет
	WarmupAlways WarmupMode = "always" // true
	WarmupNever  WarmupMode = "never"  // false
)

// SetWarmup пишет положение прогрева в тело узла.
func SetWarmup(body map[string]interface{}, mode WarmupMode) {
	switch mode {
	case WarmupAlways:
		body[HandshakeWarmupField] = true
	case WarmupNever:
		body[HandshakeWarmupField] = false
	default:
		delete(body, HandshakeWarmupField)
	}
}

func warmupOf(body map[string]interface{}) WarmupMode {
	switch body[HandshakeWarmupField] {
	case true:
		return WarmupAlways
	case false:
		return WarmupNever
	}
	return WarmupAuto
}

// HandshakeWarmupField — ключ тела узла, см. HandshakeVerdict.Warmup.
const HandshakeWarmupField = "handshake_detour_warmup"

// JudgeHandshake судит тело узла. detour — узел подключается через другой сервер
// (своя ссылка или общая у папки), coreVersion — ядро, которое исполнит конфиг.
func JudgeHandshake(raw []byte, detour bool, coreVersion string) HandshakeVerdict {
	var v HandshakeVerdict
	var body map[string]interface{}
	reg, err := registry.Get()
	if err != nil || json.Unmarshal(raw, &body) != nil {
		return v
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
	if f, ok := reg.Field(scheme, HandshakeWarmupField); ok {
		reached := nodeflow.CoreReached(coreVersion)
		v.Warmup, v.WarmupMinCore, v.WarmupOldCore = warmupOf(body), f.MinCore, !reached(f.MinCore)
		for _, r := range f.ValueMinCore {
			if r.Value == true {
				v.WarmupAlwaysMinCore, v.WarmupAlwaysOldCore = r.MinCore, !reached(r.MinCore)
			}
		}
	}
	delete(body, buildDetourField) // о нём говорит Detour
	body[buildHandshakeDetourField] = "-"
	if c := reg.ManagedConflict(scheme, buildHandshakeDetourField, body, nodeflow.CoreReached(coreVersion)); c != nil {
		v.Conflict = c.ReasonEn
		if locale.GetLang() == "ru" && c.ReasonRu != "" {
			v.Conflict = c.ReasonRu
		}
	}
	return v
}

// HandshakeKnownToCore — умеет ли ядро coreVersion открывать WARP по MASQUE через
// другой сервер; версия неизвестна — нет.
func HandshakeKnownToCore(coreVersion string) bool {
	return !JudgeHandshake([]byte(`{"type":"masque"}`), false, coreVersion).OldCore
}

// HandshakeUnfit — корневые теги, через которые туннель не открыть
// (HandshakeTargetFits). До сборки состав Направления по отбору неизвестен: считается,
// что серверы в нём есть, а пустое разберёт сборка. types — типы прямых и блокирующих
// выходов по тегам. Двойник `-auto` состоит из одних серверов и сюда не попадает.
func HandshakeUnfit(dirs []configtypes.Direction, types map[string]string) map[string]bool {
	const servers = "\x00servers"
	all := make(map[string]string, len(types)+len(dirs))
	out := map[string]bool{}
	for t, typ := range types {
		all[t] = typ
		out[t] = true
	}
	members := make(map[string][]string, len(dirs))
	for i := range dirs {
		tag := strings.TrimSpace(dirs[i].Tag)
		all[tag] = "selector"
		if dirs[i].Type == "urltest" {
			all[tag] = "urltest"
		}
		list := []string{servers}
		for _, o := range dirs[i].AddOutbounds {
			list = append(list, strings.TrimSpace(o))
		}
		members[tag] = list
	}
	for tag := range members {
		if !HandshakeTargetFits(tag, all, members) {
			out[tag] = true
		}
	}
	return out
}

// TerminalBodyType — "direct" или "block" у тела прямого или блокирующего выхода;
// "" у прочих.
func TerminalBodyType(raw []byte) string {
	var body struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &body) != nil || !IsTerminalType(body.Type) {
		return ""
	}
	return body.Type
}

// IsTerminalBody — тело узла — прямой или блокирующий выход.
func IsTerminalBody(raw []byte) bool { return TerminalBodyType(raw) != "" }
