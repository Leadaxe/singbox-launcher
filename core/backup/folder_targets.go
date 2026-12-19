// File folder_targets.go — сервер папки как цель правила и detour DNS-сервера
// на импорте (BACKUP.md §3, SPEC 205 §13).
package backup

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/state"
)

// importRuleTargets — известные цели правила и detour DNS-сервера: корневые
// (importKnownTags) и серверы папок результата под финальными тегами,
// выключенные тоже. Корневых нет — проверять нечем.
func importRuleTargets(root []string, s *state.State) tagSet {
	if len(root) == 0 {
		return newTagSet(nil)
	}
	all := append([]string(nil), root...)
	for _, o := range state.OwnServers(s.Sources) {
		if o.InFolder() {
			all = append(all, o.Tag)
		}
	}
	return newTagSet(all)
}

// retargetFileFolderServers ведёт цели файла за серверами его папок. Цель
// названа именем из ФАЙЛА, а здесь сервер мог получить другое: слияние
// уникализировало его, узнало по телу или оставило папке свой префикс. Имя
// ищется так же, как у ссылок (normalizeMemberLinks10, NODE_LINK.md §7.3):
// корневое имя сильнее, в файле его носит ровно один член папки.
func retargetFileFolderServers(s *state.State, dec *decodedFile, merged *mergedInfo, root []string) {
	here := map[state.NodeLink]string{}
	for _, o := range state.OwnServers(s.Sources) {
		if o.InFolder() {
			here[o.Link] = o.Tag
		}
	}
	renames := map[string]string{}
	known := newTagSet(root)
	for was, hits := range merged.landed.fileFinals {
		if len(hits) != 1 || known.has(was) || reservedTargetLiteral(was) {
			continue
		}
		if now := here[hits[0]]; now != "" && now != was {
			renames[was] = now
		}
	}
	if len(renames) == 0 {
		return
	}
	for i := range dec.Rules {
		r := &dec.Rules[i]
		retargetVars(r.Vars, renames)
		r.Body = retargetRuleBody(r.Body, renames)
	}
	if dec.DNS == nil {
		return
	}
	for i := range dec.DNS.Servers {
		srv := &dec.DNS.Servers[i]
		retargetVars(srv.Vars, renames)
		if det, _ := srv.Body["detour"].(string); renames[det] != "" {
			srv.Body["detour"] = renames[det]
		}
	}
}

func retargetVars(vars, renames map[string]string) {
	for name, v := range vars {
		if now := renames[strings.TrimSpace(v)]; now != "" {
			vars[name] = now
		}
	}
}

// retargetRuleBody — `outbound` тела-объекта или каждой части тела-массива.
// Тело без таких целей возвращается теми же байтами.
func retargetRuleBody(raw json.RawMessage, renames map[string]string) json.RawMessage {
	var body interface{}
	if len(raw) == 0 || json.Unmarshal(raw, &body) != nil {
		return raw
	}
	parts, ok := body.([]interface{})
	if !ok {
		parts = []interface{}{body}
	}
	hit := false
	for _, p := range parts {
		m, _ := p.(map[string]interface{})
		if out, _ := m["outbound"].(string); renames[out] != "" {
			m["outbound"] = renames[out]
			hit = true
		}
	}
	if !hit {
		return raw
	}
	out, err := json.Marshal(body)
	if err != nil {
		return raw
	}
	return out
}
