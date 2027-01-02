// File direct_via_detour.go — прямые соединения Tailscale через detour узла (контракт
// 1.1.306): поле записи direct_via_detour → ключ ядра `wireguard_dialer.detour`. Окно и
// API отвечают о нём той же проверкой, по которой ключ пишет сборка.
package config

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
)

const (
	directDialerField       = "wireguard_dialer"
	directDetourField       = directDialerField + "." + buildDetourField
	codeDirectDetourBlocked = "tailscale_direct_detour_listen_conflict"
)

// DirectViaDetourVerdict — что можно сказать о direct_via_detour узла.
type DirectViaDetourVerdict struct {
	// Applies — у протокола узла есть отдельная дорога для прямых соединений.
	Applies bool
	// Own — сервер для них уже назван в теле: действует он.
	Own bool
	// Blocked — поле тела, рядом с которым ядро ключа не принимает; "" — нет такого.
	Blocked string
	// MinCore — с какого ядра ключ есть; OldCore — ядро, которое исполнит конфиг,
	// старше или неизвестно.
	MinCore string
	OldCore bool
}

// Works — ключ дойдёт до ядра, если у узла есть detour.
func (v DirectViaDetourVerdict) Works() bool {
	return v.Applies && !v.Own && v.Blocked == "" && !v.OldCore
}

// JudgeDirectViaDetour судит тело узла; coreVersion — ядро, которое исполнит конфиг.
func JudgeDirectViaDetour(raw []byte, coreVersion string) DirectViaDetourVerdict {
	var body map[string]interface{}
	if json.Unmarshal(raw, &body) != nil {
		return DirectViaDetourVerdict{}
	}
	reg, err := registry.Get()
	if err != nil {
		return DirectViaDetourVerdict{}
	}
	typ, _ := body["type"].(string)
	scheme, ok := reg.NodeSchemeForSingboxType(typ)
	if !ok {
		return DirectViaDetourVerdict{}
	}
	return judgeDirectViaDetour(reg, scheme, body, coreVersion)
}

func judgeDirectViaDetour(reg *registry.Registry, scheme string, body map[string]interface{}, coreVersion string) DirectViaDetourVerdict {
	var v DirectViaDetourVerdict
	dialer, ok := reg.Field(scheme, directDialerField)
	if !ok {
		return v
	}
	v.Applies, v.MinCore = true, dialer.MinCore
	v.OldCore = !nodeflow.CoreReached(strings.TrimSpace(coreVersion))(dialer.MinCore)
	if own, _ := body[directDialerField].(map[string]interface{}); own != nil {
		v.Own = own[buildDetourField] != nil && own[buildDetourField] != ""
	}
	if f, ok := reg.Field(scheme, directDetourField); ok {
		for _, c := range f.Conflicts {
			with, known := reg.Field(scheme, c.With)
			if set := body[c.With]; set != nil && (set != 0.0 || known && with.Tristate) {
				v.Blocked = c.With
				break
			}
		}
	}
	return v
}

// DirectGoesViaDetour — в узле работающего конфига raw прямые соединения идут через
// другой сервер: включено переключателем или написано в JSON.
func DirectGoesViaDetour(raw []byte) bool {
	var body struct {
		Dialer struct {
			Detour string `json:"detour"`
		} `json:"wireguard_dialer"`
	}
	return json.Unmarshal(raw, &body) == nil && body.Dialer.Detour != ""
}

// applyDirectViaDetour дописывает узлу конфига сервер для прямых соединений — тот же,
// что в detour; остальные поля своего объекта остаются.
func applyDirectViaDetour(endpoint map[string]interface{}, node *ParsedNode) {
	detour, _ := endpoint[buildDetourField].(string)
	if !node.Record.DirectViaDetour || detour == "" {
		return
	}
	reg, err := registry.Get()
	if err != nil || !judgeDirectViaDetour(reg, node.Scheme, endpoint, coreInfoFor(node.BuildTarget).Version).Works() {
		return
	}
	dialer := map[string]interface{}{buildDetourField: detour}
	if own, _ := endpoint[directDialerField].(map[string]interface{}); own != nil {
		for k, v := range own {
			if k != buildDetourField {
				dialer[k] = v
			}
		}
	}
	endpoint[directDialerField] = dialer
}

// directViaDetourBlocked — строка отчёта: поле включено, detour есть, а ключ не
// пишется из-за порта для входящих. nil — сказать нечего.
func directViaDetourBlocked(n *ParsedNode, coreVersion string) *EmissionWarning {
	if n == nil || !n.Record.DirectViaDetour {
		return nil
	}
	if d, _ := n.Outbound[buildDetourField].(string); d == "" {
		return nil
	}
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	v := judgeDirectViaDetour(reg, n.Scheme, n.Outbound, coreVersion)
	if !v.Applies || v.Own || v.OldCore || v.Blocked == "" {
		return nil
	}
	params := map[string]string{"tag": n.Tag, "path": directDetourField, "with": v.Blocked}
	return &EmissionWarning{Code: codeDirectDetourBlocked, Params: params,
		Text: registryWarningText(codeDirectDetourBlocked, params, directDetourField+" conflicts with "+v.Blocked)}
}
