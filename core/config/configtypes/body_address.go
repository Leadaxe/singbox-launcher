package configtypes

import (
	"encoding/json"
	"strconv"
)

// BodyAddress — адрес и порт узла по телу: поля корня `server` /
// `server_port`, а у тела со списком `servers[]` (openvpn-client с
// несколькими remote) — первый сервер списка: с него ядро и начинает.
// Пусто — адреса в этих полях нет.
//
// Одна функция на показ, фильтр `host` и переменные тега: читай каждый поле
// корня сам, и узел со списком серверов остался бы для них без адреса.
func BodyAddress(body map[string]interface{}) (string, int) {
	if s, _ := body["server"].(string); s != "" {
		return s, bodyPort(body["server_port"])
	}
	switch list := body["servers"].(type) {
	case []interface{}:
		if len(list) > 0 {
			if m, ok := list[0].(map[string]interface{}); ok {
				s, _ := m["server"].(string)
				return s, bodyPort(m["server_port"])
			}
		}
	case []map[string]interface{}:
		if len(list) > 0 {
			s, _ := list[0]["server"].(string)
			return s, bodyPort(list[0]["server_port"])
		}
	}
	return "", bodyPort(body["server_port"])
}

// AddressText — адрес узла для показа: `host:port`, без порта — только адрес
// (openconnect держит порт внутри `server`, поля server_port у него нет), без
// адреса — пусто (tailscale). Порт 0 значит «не задан» и на экран не выходит.
func AddressText(server string, port int) string {
	if server == "" || port <= 0 {
		return server
	}
	return server + ":" + strconv.Itoa(port)
}

func bodyPort(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	}
	return 0
}
