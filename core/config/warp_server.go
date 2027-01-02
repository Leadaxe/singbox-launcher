package config

import (
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/warp"
)

// WarpServer — адрес и порт сервера Cloudflare WARP в теле узла.
type WarpServer struct {
	Masque bool
	// HTTP — версия HTTP у MASQUE, у WireGuard пусто.
	HTTP WarpHTTP
	Host string
	Port int
	// HandshakeMode — режим Handshake detour.
	HandshakeMode HandshakeMode
}

// Lists — из чего выбирают адрес и порт этого сервера; coreVersion — ядро, которое
// исполнит конфиг.
func (s WarpServer) Lists(coreVersion string) warp.ServerLists {
	return warp.ServerLists{Masque: s.Masque, HTTP: string(s.HTTP), HandshakeUDP: s.Masque && HandshakeOverUDP(coreVersion, s.HandshakeMode)}
}

// WarpHTTP — версия HTTP туннеля MASQUE.
type WarpHTTP string

const (
	WarpHTTPAuto WarpHTTP = "auto" // HTTP/3, не вышло — HTTP/2
	WarpHTTP3    WarpHTTP = "h3"
	WarpHTTP2    WarpHTTP = "h2"
)

// warpHTTPOf — версия из тела. У новой формы `version: 3` без
// `disable_version_fallback` ядро само меняет на HTTP/2, то есть это auto.
func warpHTTPOf(body map[string]interface{}) WarpHTTP {
	version := fmt.Sprint(body["version"])
	switch {
	case body["vhttp"] == "h2", body["type"] == "masque-client" && version == "2":
		return WarpHTTP2
	case body["vhttp"] == "h3", body["type"] == "masque-client" && version == "3" && body["disable_version_fallback"] == true:
		return WarpHTTP3
	}
	return WarpHTTPAuto
}

// SetWarpHTTP пишет версию HTTP; остальное в теле не меняется.
func SetWarpHTTP(body map[string]interface{}, http WarpHTTP) {
	if body["type"] != "masque-client" {
		body["vhttp"] = string(http)
		return
	}
	delete(body, "version")
	delete(body, "disable_version_fallback")
	switch http {
	case WarpHTTP3:
		body["version"], body["disable_version_fallback"] = 3, true
	case WarpHTTP2:
		body["version"] = 2
	}
}

// WarpServerOf — адрес сервера WARP по WireGuard или MASQUE; ok == false — узел не
// WARP. У старой формы MASQUE профиль cloudflare — умолчание.
func WarpServerOf(raw []byte) (s WarpServer, ok bool) {
	var body map[string]interface{}
	if json.Unmarshal(raw, &body) != nil {
		return s, false
	}
	at := body
	hostKey, portKey := "server", "server_port"
	profile, _ := body["profile"].(string)
	switch typ := body["type"]; {
	case isWarpWireguard(body):
		at = body["peers"].([]interface{})[0].(map[string]interface{})
		hostKey, portKey = "address", "port"
	case typ == "masque" && (profile == "" || profile == warpProfileValue):
		s.Masque, s.HTTP, s.HandshakeMode = true, warpHTTPOf(body), handshakeModeOf(body)
	case typ == "masque-client" && profile == warpProfileValue:
		s.Masque, s.HTTP, s.HandshakeMode = true, warpHTTPOf(body), handshakeModeOf(body)
	default:
		return s, false
	}
	s.Host, _ = at[hostKey].(string)
	port, _ := at[portKey].(float64)
	s.Port = int(port)
	return s, true
}

// SetWarpServer пишет адрес и порт вместе; остальное в теле не меняется.
func SetWarpServer(body map[string]interface{}, host string, port int) {
	if peers, ok := body["peers"].([]interface{}); ok && len(peers) > 0 {
		if peer, ok := peers[0].(map[string]interface{}); ok {
			peer["address"], peer["port"] = host, port
			return
		}
	}
	body["server"], body["server_port"] = host, port
}

// WarpSNI — имя сайта сервера WARP по MASQUE; "" — ядро берёт своё.
func WarpSNI(raw []byte) string {
	var body struct {
		SNI string `json:"sni"` // прежнее имя ключа
		TLS struct {
			ServerName string `json:"server_name"`
		} `json:"tls"`
	}
	_ = json.Unmarshal(raw, &body)
	if body.TLS.ServerName != "" {
		return body.TLS.ServerName
	}
	return body.SNI
}

// SetWarpSNI пишет имя сайта, "" убирает его; остальное в теле не меняется.
func SetWarpSNI(body map[string]interface{}, name string) {
	delete(body, "sni")
	tls, _ := body["tls"].(map[string]interface{})
	if name != "" {
		if tls == nil {
			tls = map[string]interface{}{}
			body["tls"] = tls
		}
		tls["server_name"] = name
		return
	}
	delete(tls, "server_name")
	if len(tls) == 0 {
		delete(body, "tls")
	}
}

// fitWarpInsideDetour уменьшает на сборке MTU сервера WARP, который стоит за шлюзом
// NAT64 и идёт через detour: шлюзу нужен IPv6, и его даёт другой WARP, а полный пакет
// с обычным MTU в тот туннель не помещается — рукопожатие проходит, сайты не
// открываются. Запись сервера не меняется.
func fitWarpInsideDetour(body map[string]interface{}) {
	raw, err := json.Marshal(body)
	if err != nil {
		return
	}
	at, ok := WarpServerOf(raw)
	if !ok || warp.Nat64Of(at.Host) == nil {
		return
	}
	limit := warp.MTUInsideWarp(at.Masque)
	var now struct {
		MTU int `json:"mtu"`
	}
	if json.Unmarshal(raw, &now) == nil && (now.MTU == 0 || now.MTU > limit) {
		body["mtu"] = limit
	}
}

// TunnelHasIPv6 — есть ли у узла свой IPv6-адрес; known == false — по телу не узнать:
// у протокола нет адресов туннеля.
func TunnelHasIPv6(raw []byte) (has, known bool) {
	var body map[string]interface{}
	if json.Unmarshal(raw, &body) != nil {
		return false, false
	}
	var list []string
	for _, key := range []string{"address", "ip", "ipv6"} {
		switch v := body[key].(type) {
		case string:
			list = append(list, v)
		case []interface{}:
			for _, a := range v {
				list = append(list, fmt.Sprint(a))
			}
		}
	}
	for _, a := range list {
		known = known || a != ""
		has = has || strings.Contains(a, ":")
	}
	return has, known
}
