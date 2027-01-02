package lxdclient

import "regexp"

// RefusedSetting — настройка конфига, которую служба выключила: администратор
// машины её не разрешил (security.allowed_features в daemon.json). Конфиг при
// этом работает.
type RefusedSetting struct {
	// Node — тег узла; "" — настройка не узла (ntp).
	Node string `json:"node,omitempty"`
	// Name — имя для списка разрешённого: `tailscale.ssh_server`.
	Name string `json:"name"`
}

// refusedLine — строка поля `warning` ответа на apply, по отказу на строку.
var refusedLine = regexp.MustCompile(`(?m)^(?:node \[(.*)\]: )?.* is not allowed by this daemon; to allow it, the administrator adds "([^"]+)" to `)

// parseRefused — отказы из `warning`; прочие предупреждения в список не идут.
func parseRefused(warning string) []RefusedSetting {
	var out []RefusedSetting
	for _, m := range refusedLine.FindAllStringSubmatch(warning, -1) {
		out = append(out, RefusedSetting{Node: m[1], Name: m[2]})
	}
	return out
}
