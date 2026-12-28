// File warp_profile.go — официальный формат WARP у сервера WireGuard (контракт
// 1.1.280): поле записи warp_profile → ключ ядра `profile`. Окно и API отвечают о
// нём той же проверкой, по которой ключ пишет сборка.
package config

import (
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
)

const (
	warpProfileField = "profile"
	warpProfileValue = "cloudflare"
	// warpPeerPublicKey — открытый ключ серверов Cloudflare WARP, общий у всех.
	warpPeerPublicKey = "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="
	// warpProfileDefault — формат, пока человек не выбрал; включает его владелец
	// проекта после проверки.
	warpProfileDefault = false
)

// WarpProfileVerdict — формат WARP у сервера.
type WarpProfileVerdict struct {
	// Applies — это WARP по WireGuard.
	Applies bool
	// On — формат включён: выбором человека, а без него телом.
	On bool
	// ForeignHeaders — s1–s4 или h1–h4 AmneziaWG не как у WARP: ключ не пишется.
	ForeignHeaders bool
	// MinCore — с какого ядра формат есть; OldCore — ядро, которое исполнит
	// конфиг, старше или неизвестно: ключ до него не дойдёт.
	MinCore string
	OldCore bool
}

// JudgeWarpProfile судит тело сервера; chosen — поле записи, nil — не выбирал.
func JudgeWarpProfile(raw []byte, chosen *bool, coreVersion string) WarpProfileVerdict {
	var v WarpProfileVerdict
	var body map[string]interface{}
	if json.Unmarshal(raw, &body) != nil || !isWarpWireguard(body) {
		return v
	}
	v.Applies = true
	v.On = warpProfileDefault || body[warpProfileField] == warpProfileValue
	if chosen != nil {
		v.On = *chosen
	}
	v.ForeignHeaders = warpForeignHeaders(body)
	if reg, err := registry.Get(); err == nil {
		if f, ok := reg.Field("wireguard", warpProfileField); ok {
			v.MinCore = f.MinCore
		}
	}
	coreVersion = strings.TrimSpace(coreVersion)
	v.OldCore = coreVersion == "" || !nodeflow.CoreAtLeast(coreVersion, v.MinCore)
	return v
}

// withWarpProfile — тело для сборки. Не выбирал — тело как есть, но с чужими
// заголовками ключ снимается и тогда, как в L×Box; ядру, которое
// ключа не знает, его не пишет общий гейт (min_core реестра).
func withWarpProfile(raw json.RawMessage, chosen *bool) json.RawMessage {
	v := JudgeWarpProfile(raw, chosen, "")
	if !v.Applies || chosen == nil && !warpProfileDefault && !v.ForeignHeaders {
		return raw
	}
	obj, err := decodeOrderedJSONObject(raw)
	if err != nil {
		return raw
	}
	if v.On && !v.ForeignHeaders {
		obj.setLast(warpProfileField, marshalJSONStringRaw(warpProfileValue))
	} else {
		obj.delete(warpProfileField)
	}
	return obj.encode()
}

// isWarpWireguard — единственный пир, и ключ у него Cloudflare.
func isWarpWireguard(body map[string]interface{}) bool {
	peers, _ := body["peers"].([]interface{})
	if body["type"] != "wireguard" || len(peers) != 1 {
		return false
	}
	peer, _ := peers[0].(map[string]interface{})
	return peer["public_key"] == warpPeerPublicKey
}

func warpForeignHeaders(body map[string]interface{}) bool {
	differs := func(key string, plain int) bool {
		v, set := body[key]
		text := fmt.Sprint(v)
		return set && v != nil && text != "" && text != fmt.Sprint(plain)
	}
	for i := 1; i <= 4; i++ {
		if differs(fmt.Sprintf("s%d", i), 0) || differs(fmt.Sprintf("h%d", i), i) {
			return true
		}
	}
	return false
}
