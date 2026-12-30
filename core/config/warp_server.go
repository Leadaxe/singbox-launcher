package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

// WarpServer — адрес и порт сервера Cloudflare WARP в теле узла.
type WarpServer struct {
	Masque bool
	// HTTP2Only — у MASQUE выбран HTTP/2.
	HTTP2Only bool
	Host      string
	Port      int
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
		s.Masque, s.HTTP2Only = true, body["vhttp"] == "h2"
	case typ == "masque-client" && profile == warpProfileValue:
		s.Masque, s.HTTP2Only = true, fmt.Sprint(body["version"]) == "2"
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
