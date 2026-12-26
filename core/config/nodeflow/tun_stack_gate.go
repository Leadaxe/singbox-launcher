package nodeflow

import (
	"encoding/json"
	"strings"
)

// Собственный стек TUN: ядро 1.15 зовёт его `go`, ядро 1.14 такого имени не
// знает и конфиг отвергает, а `gvisor` принимают обе линии (SPEC 215).
const (
	TunStackGoMinCore = "1.15.0"
	tunStackGo        = "go"
	tunStackBoth      = "gvisor"
)

// LowerTunStack пишет `gvisor` вместо `go` в готовом конфиге для ядра младше
// 1.15 или неизвестной версии; true — изменено.
func LowerTunStack(root map[string]json.RawMessage, version string) bool {
	version = strings.TrimSpace(version)
	if version != "" && CoreAtLeast(version, TunStackGoMinCore) {
		return false
	}
	list := rawList(root["inbounds"])
	changed := false
	for i, raw := range list {
		body, ok := decodeObject(raw)
		if !ok || body["type"] != "tun" || body["stack"] != tunStackGo {
			continue
		}
		body["stack"] = tunStackBoth
		if enc, err := json.Marshal(body); err == nil {
			list[i] = enc
			changed = true
		}
	}
	return changed && setList(root, "inbounds", list)
}
