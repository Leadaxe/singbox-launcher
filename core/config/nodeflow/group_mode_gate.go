// File group_mode_gate.go — понижение режимов urltest для ядра старше lx.40
// (SPEC 195, SPEC 168 форка).
//
// Ядро lx.40 переименовало режимы: least_test → fastest, round_robin →
// balancer; прежний failover («держать до отказа») стал fastest +
// tolerance:false, а имя failover отдано режиму «первый живой по порядку».
// Ядро до lx.40 новых имён не знает («unknown urltest mode») и
// tolerance:false не читает (uint16) — конфиг для удалённой машины или
// службы на старом ядре обязан нести старые имена.
package nodeflow

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/configtypes"
)

// GroupModesMinCore — первая сборка ядра с новыми именами режимов urltest.
// Пре-релиз младше своего релиза, поэтому граница — на rc.1.
const GroupModesMinCore = "1.14.4-lx.40-rc.1"

// GroupModeDowngrade — одна понижённая группа: тег и что с ней сделано.
type GroupModeDowngrade struct {
	Tag  string
	From string // режим в новой записи ("fastest", "fastest+tolerance:false", …)
	To   string // режим старого ядра ("" = умолчание least_test)
	// Lossy — у старого ядра нет точного аналога (failover по порядку
	// уходит в «держать до отказа», решение владельца 30.11.2026).
	Lossy bool
}

// groupModesNeedDowngrade — ядро версии version не знает новых имён.
// Пустая версия — полного понижения нет: не деградируем по догадке (та же
// политика, что у гейта ключей по min_core); см. unknownCoreSafeMode.
func groupModesNeedDowngrade(version string) bool {
	version = strings.TrimSpace(version)
	return version != "" && compareCoreVersions(version, GroupModesMinCore) < 0
}

// DowngradeGroupModeForCore переписывает режим одной группы urltest под ядро
// версии version. ob правится на месте; nil — правок нет.
//
// Версия неизвестна (машина без паспорта, ядро ещё не установлено): balancer
// пишется round_robin — это имя грузят и старое ядро, и lx.40 (с
// предупреждением), а balancer старое ядро отвергло бы вместе со всем
// конфигом. У «держать до отказа» и «по порядку» общей записи нет — они
// остаются в форме lx.40.
func DowngradeGroupModeForCore(ob map[string]interface{}, version string) *GroupModeDowngrade {
	if ob == nil {
		return nil
	}
	if t, _ := ob["type"].(string); t != "urltest" {
		return nil
	}
	mode, _ := ob["mode"].(string)
	tag, _ := ob["tag"].(string)
	if strings.TrimSpace(version) == "" {
		if mode != configtypes.CoreGroupModeBalancer {
			return nil
		}
		ob["mode"] = configtypes.LegacyAutoModeRoundRobin
		return &GroupModeDowngrade{Tag: tag, From: mode, To: configtypes.LegacyAutoModeRoundRobin}
	}
	if !groupModesNeedDowngrade(version) {
		return nil
	}
	holdUntilFailure := false
	if b, ok := ob["tolerance"].(bool); ok && !b {
		holdUntilFailure = true
	}
	d := &GroupModeDowngrade{Tag: tag, From: mode}
	switch {
	case (mode == configtypes.CoreGroupModeFastest || mode == "") && holdUntilFailure:
		d.From = configtypes.CoreGroupModeFastest + "+tolerance:false"
		ob["mode"] = configtypes.LegacyAutoModeFailover
		delete(ob, "tolerance")
		d.To = configtypes.LegacyAutoModeFailover
	case mode == configtypes.CoreGroupModeFastest:
		delete(ob, "mode")
		d.To = ""
	case mode == configtypes.CoreGroupModeBalancer:
		ob["mode"] = configtypes.LegacyAutoModeRoundRobin
		d.To = configtypes.LegacyAutoModeRoundRobin
	case mode == configtypes.CoreGroupModeFailover:
		// По порядку старое ядро не умеет; его failover — «держать до
		// отказа», ближайшее к резерву. Имя то же, смысл другой.
		d.To = configtypes.LegacyAutoModeFailover
		d.Lossy = true
		return d
	default:
		return nil
	}
	return d
}

// DowngradeGroupModesRaw — то же для списка тел outbound'ов в JSON.
// Непонятые и нетронутые тела возвращаются байт-в-байт; nil в ответе —
// правок нет и исходный срез годен как есть.
func DowngradeGroupModesRaw(outbounds []json.RawMessage, version string) ([]json.RawMessage, []GroupModeDowngrade) {
	version = strings.TrimSpace(version)
	if len(outbounds) == 0 || (version != "" && !groupModesNeedDowngrade(version)) {
		return nil, nil
	}
	var out []json.RawMessage
	var done []GroupModeDowngrade
	for i, raw := range outbounds {
		var ob map[string]interface{}
		if json.Unmarshal(raw, &ob) != nil {
			continue
		}
		d := DowngradeGroupModeForCore(ob, version)
		if d == nil {
			continue
		}
		done = append(done, *d)
		if d.Lossy {
			continue // тело не менялось
		}
		enc, err := json.Marshal(ob)
		if err != nil {
			continue
		}
		if out == nil {
			out = make([]json.RawMessage, len(outbounds))
			copy(out, outbounds)
		}
		out[i] = enc
	}
	return out, done
}
