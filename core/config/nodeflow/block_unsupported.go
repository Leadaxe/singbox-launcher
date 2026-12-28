package nodeflow

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/config/registry"
)

// BlockUnsupported заменяет блокирующим выходом с тем же тегом узел готового
// конфига, чьё поле с `on_core_unsupported` ядру версии version не по силам. Так
// бывает, когда ядро откатили после сборки: сам конфиг оно бы не загрузило, а без
// поля узел работал бы иначе (WARP с handshake_detour вышел бы со своей страной).
// То же с узлом, вписанным сразу в новой форме, который старой не выразить.
// Группы и правила ссылаются на тег, поэтому узел не удаляется, а блокируется.
// Версия неизвестна — то же. Возвращаются теги и причины.
func BlockUnsupported(root map[string]json.RawMessage, version string) []SuccessorDrop {
	core := CoreInfo{Version: strings.TrimSpace(version)}
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	refusal := func(body map[string]interface{}) *CoreRefusal {
		if r := NewFormRefusal(body, core); r != nil {
			if r.Code != "" {
				return r
			}
			old, ok := DemoteNode(body)
			if !ok {
				return r // старой формы у узла нет, а один такой тип не даёт загрузить весь конфиг
			}
			body = old
		}
		t, _ := body["type"].(string)
		scheme, ok := reg.NodeSchemeForSingboxType(t)
		if !ok {
			return nil
		}
		schema, ok := reg.Body(scheme)
		if !ok {
			return nil
		}
		for path, f := range schema.Fields {
			if _, set := body[path]; !set || f == nil || !f.Managed || !dropsNode(f.OnCoreUnsupported) {
				continue
			}
			if core.Version != "" && CoreAtLeast(core.Version, f.MinCore) {
				continue
			}
			return &CoreRefusal{Code: f.OnCoreUnsupported.Code, Path: path, Reason: t + "." + path + " needs sing-box core " + f.MinCore + " or newer"}
		}
		return nil
	}
	var out []SuccessorDrop
	outbounds := rawList(root["outbounds"])
	for _, section := range []string{"endpoints", "outbounds"} {
		list := rawList(root[section])
		if section == "outbounds" {
			list = outbounds
		}
		left := make([]json.RawMessage, 0, len(list))
		hit := false
		for _, raw := range list {
			body, ok := decodeObject(raw)
			var r *CoreRefusal
			if ok {
				r = refusal(body)
			}
			if r == nil {
				left = append(left, raw)
				continue
			}
			tag, _ := body["tag"].(string)
			stub, _ := json.Marshal(map[string]string{"type": "block", "tag": tag})
			hit = true
			out = append(out, SuccessorDrop{Tag: tag, Reason: r.Reason})
			if section == "outbounds" {
				left = append(left, stub)
			} else {
				outbounds = append(outbounds, stub)
			}
		}
		if hit {
			setList(root, section, left)
			if section == "endpoints" {
				setList(root, "outbounds", outbounds)
			}
		}
	}
	return out
}

// KnownVersion — версия ядра, по которой можно судить: начинается с числа.
// Прочее («unknown», «dev») — "", версия неизвестна: иначе такое ядро сошло бы за
// самое старое и лишилось бы ключей, которые знает.
func KnownVersion(version string) string {
	version = strings.TrimSpace(version)
	digits := strings.TrimPrefix(version, "v")
	if i := strings.IndexByte(digits, '.'); i <= 0 || strings.Trim(digits[:i], "0123456789") != "" {
		return ""
	}
	return version
}

// PairRefusal — пара «поле сборки и сосед», которую знает только ядро новее
// (`conflicts` с `max_core`): конфиг собран под него, а исполнит его старшее. nil —
// ядру core тело годится.
func PairRefusal(scheme string, body map[string]interface{}, core CoreInfo) *CoreRefusal {
	reg, err := registry.Get()
	if err != nil {
		return nil
	}
	schema, ok := reg.Body(scheme)
	if !ok {
		return nil
	}
	for path, f := range schema.Fields {
		if f == nil || !f.Managed {
			continue
		}
		if c := reg.ManagedConflict(scheme, path, body, CoreReached(core.Version)); c != nil && c.MaxCore != "" {
			return &CoreRefusal{Code: c.Code, Path: path, Reason: c.ReasonEn}
		}
	}
	return nil
}
