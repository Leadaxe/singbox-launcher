// File fast_fail_gate.go — ключи мгновенного отказа туннеля: `lx.fast_fail` и
// `tcp_lookahead` строки sniff. Ядро, которое их не знает, отвергает конфиг
// целиком, а `tcp_lookahead` без `lx.fast_fail` не грузит и новое ядро: ключи
// пишутся и снимаются только вместе.
package nodeflow

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const (
	FastFailKey     = "fast_fail"
	TCPLookaheadKey = "tcp_lookahead"
)

// FastFailMinCore — первая lx-сборка с ключами, по линиям ядра. Одного числа
// мало: 1.15.0-lx.1-rc.5 новее любой 1.14.x, а ключей не знает. Пустое
// значение и линия вне таблицы — ключи не пишутся. ЗАПОЛНИТЬ после выпуска
// ядра с lx.fast_fail, у каждой линии своё.
var FastFailMinCore = map[string]string{
	"1.14": "",
	"1.15": "",
}

// FastFailSupported — ядро версии version знает ключи мгновенного отказа.
// Апстрим (без -lx) и неизвестная версия — нет: лишний ключ не даёт ядру
// стартовать, а без ключей всё работает как раньше.
func FastFailSupported(version string) bool {
	base, lx, _ := splitCoreVersion(version)
	if lx < 0 || len(base) < 2 {
		return false
	}
	minCore := FastFailMinCore[fmt.Sprintf("%d.%d", base[0], base[1])]
	return minCore != "" && CoreAtLeast(version, minCore)
}

// StripFastFail снимает оба ключа из корня готового конфига; true — снято.
// Вторая строка sniff («граница») остаётся: без ключей она ничего не меняет.
func StripFastFail(root map[string]json.RawMessage) bool {
	stripped := deleteRawPath(root, []string{"lx", FastFailKey})

	var route map[string]json.RawMessage
	if !bytes.Contains(root["route"], []byte(TCPLookaheadKey)) || json.Unmarshal(root["route"], &route) != nil {
		return stripped
	}
	var rules []json.RawMessage
	if json.Unmarshal(route["rules"], &rules) != nil {
		return stripped
	}
	changed := false
	for i, raw := range rules {
		var rule map[string]json.RawMessage
		if json.Unmarshal(raw, &rule) != nil {
			continue
		}
		if _, has := rule[TCPLookaheadKey]; !has {
			continue
		}
		delete(rule, TCPLookaheadKey)
		if enc, err := json.Marshal(rule); err == nil {
			rules[i] = enc
			changed = true
		}
	}
	if !changed {
		return stripped
	}
	encRules, err := json.Marshal(rules)
	if err != nil {
		return stripped
	}
	route["rules"] = encRules
	encRoute, err := json.Marshal(route)
	if err != nil {
		return stripped
	}
	root["route"] = encRoute
	return true
}
