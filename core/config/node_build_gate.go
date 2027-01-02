// File node_build_gate.go — полевой гейт сборки по версии ядра и платформе
// (SPEC 131 §3.4, W2c).
//
// Тело узла в state ЗАМОРОЖЕНО и от запущенного ядра не зависит: узел,
// добавленный на ядре lx.4, остаётся тем же телом после отката на lx.3. Но
// ключ, которого это ядро не знает, — не «поле похуже», а отказ ВСЕГО
// config.json («unknown field»), то есть человек остаётся без VPN целиком.
// Поэтому на сборке тело проходит табличную проверку по реестру: ключ с
// `min_core` выше версии ядра или с `platform`, не совпадающей с целевой ОС,
// опускается, и это пишется в лог сборки WARN-строкой.
//
// ⚠ на узле от этого гейта НЕ ставится (§3.4): тело узла верное, ограничен
// рантайм. Узловой гейт — другой класс: он выбрасывает узел целиком
// (nodeflow.NodeCoreRefusal по `on_core_unsupported` реестра, SPEC 142
// волна 5; цепочки — отдельно, ChainSupportProbe).
//
// До W2c ту же работу делала ОДНА частная проба на одно поле
// (RealityKeyShareSupportProbe → tls.reality.key_share), зашитая внутрь
// эмиттера TLS. Каждый следующий пин ядра требовал новой пробы, нового хука
// и новой ветки в эмиттере; теперь достаточно записи `min_core` в реестре.
package config

import (
	"bytes"
	"encoding/json"
	"runtime"
	"strings"
	"sync"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/debuglog"
)

// CoreVersionProbe — версия ядра, под которое собирается config.json
// ("1.14.1-lx.4"). Ставится слоем приложения (core.AppController) тем же
// приёмом, что и пробы возможностей.
//
// nil-хук или пустая строка = «версия неизвестна»: гейт по версии не
// применяется вовсе. Деградировать по догадке нельзя — это та же политика,
// что у соседних проб, и последним рубежом остаётся `sing-box check`.
var CoreVersionProbe func() string

// CoreBuildTagsProbe — теги сборки ядра и теги, которые в сборке есть, но
// возможности не дают (тег → причина), для узлового гейта сборки
// (nodeflow.NodeCoreRefusal). Ставится слоем приложения тем же приёмом.
//
// nil-хук или nil-теги = «теги неизвестны»: гейт по тегу не применяется.
var CoreBuildTagsProbe func() (tags []string, issues map[string]string)

// coreInfoForBuild — ядро и ОС текущей сборки.
func coreInfoForBuild() nodeflow.CoreInfo {
	version := ""
	if CoreVersionProbe != nil {
		version = strings.TrimSpace(CoreVersionProbe())
	}
	return nodeflow.CoreInfo{Version: version, GOOS: runtime.GOOS}
}

// coreCapabilitiesForBuild — coreInfoForBuild плюс теги сборки ядра: для
// узлового гейта, один раз на прогон сборки (полевому гейту теги не нужны,
// и спрашивать их на каждый узел незачем).
func coreCapabilitiesForBuild() nodeflow.CoreInfo {
	info := coreInfoForBuild()
	if CoreBuildTagsProbe != nil {
		info.Tags, info.TagIssues = CoreBuildTagsProbe()
	}
	return info
}

// coreInfoFor — ядро и ОС машины, для которой идёт сборка (SPEC 186): у чужой
// машины — её ОС и версия ядра из паспорта, у своей (nil) — локальные пробы.
func coreInfoFor(target *configtypes.BuildTarget) nodeflow.CoreInfo {
	if target == nil {
		return coreInfoForBuild()
	}
	return nodeflow.CoreInfo{Version: strings.TrimSpace(target.CoreVersion), GOOS: target.GOOS}
}

// coreCapabilitiesFor — coreInfoFor плюс теги сборки ядра. Теги ядра чужой
// машины неизвестны (паспорт демона их не несёт), и гейт по тегу для неё не
// применяется: теги локального ядра — догадка о другом бинаре.
func coreCapabilitiesFor(target *configtypes.BuildTarget) nodeflow.CoreInfo {
	if target == nil {
		return coreCapabilitiesForBuild()
	}
	return coreInfoFor(target)
}

// gateLoggedOnce снимает повтор WARN-строки: одна подписка приносит сотни
// узлов одного провайдера, и снятое у всех поле дало бы сотни одинаковых
// строк в логе сборки. Ключ — пара (тег поля, версия ядра), не тег узла:
// человеку важно, ЧТО снято и почему, а не у скольких узлов.
var gateLoggedOnce sync.Map

// gateBodyForCore — тело узла, пропущенное через полевой гейт. Второе
// значение — снял ли гейт хоть что-нибудь: вызывающему это нужно, чтобы не
// переформатировать тело, которого гейт не касался.
//
// Ошибка гейта не отменяет узел: тело возвращается как есть. Реестр здесь
// последний рубеж перед `sing-box check`, а не первый, и потеря узла из-за
// сбоя разбора собственного тела была бы хуже, чем ключ, который ядро и так
// отвергнет с внятным сообщением.
func gateBodyForCore(scheme, tag string, body []byte, target *configtypes.BuildTarget) ([]byte, bool) {
	if len(body) == 0 {
		return body, false
	}
	core := coreInfoFor(target)
	out, dropped, err := nodeflow.GateForCore(scheme, body, core)
	if err != nil {
		debuglog.WarnLog("Build gate: node %q (%s): the body is not readable (%v), left as is", tag, scheme, err)
		return body, false
	}
	if len(dropped) == 0 {
		return body, false
	}
	for _, path := range dropped {
		key := scheme + "." + path + "@" + core.Version
		if _, seen := gateLoggedOnce.LoadOrStore(key, true); seen {
			continue
		}
		debuglog.WarnLog(
			"Build gate: %s.%s removed: core %s does not know it (min_core/platform of the registry); the node stays",
			scheme, path, coreVersionLabel(core.Version))
	}
	return out, true
}

// GateConfigJSONForCore — готовый config.json (JSONC), из которого сняты
// ключи вне тел узлов, которых ядро версии version не знает
// (registry/core_config.json). Для путей, где исполнитель — не то ядро, под
// которое конфиг собран: служба со своей копией ядра. Снимать нечего или
// конфиг не разобрался — возвращается как есть; при неизвестной версии
// снимаются запрещённые ключи и ключи мгновенного отказа.
func GateConfigJSONForCore(config []byte, version string) []byte {
	version = nodeflow.KnownVersion(version)
	// Пустая версия не выход: запрещённые ключи (forbidden) снимаются и при
	// неизвестной версии ядра.
	var root map[string]json.RawMessage
	if err := json.Unmarshal(jsonc.ToJSON(config), &root); err != nil {
		return config
	}
	dropped, err := nodeflow.GateConfigForCore(root, version)
	if err != nil {
		dropped = nil
	}
	var lowered, adapted bool
	var lines []string
	// Правила судят плоские ключи узла; блок — только у ядра, которое его знает.
	reshaped := nodeflow.WithFlatKeys(root, version, func() {
		// SPEC 195: режимы urltest — старыми именами для ядра старше lx.40.
		lowered = downgradeGroupModesInRoot(root, version)
		blocked := blockUnsupportedInRoot(root, version)
		lines = nodeflow.StripLinesForCore(root, version)
		if len(lines) > 0 {
			debuglog.WarnLog("Config gate: lines the core %s cannot read are not sent: %s", coreVersionLabel(version), strings.Join(lines, "; "))
		}
		// Ключи мгновенного отказа — парой и только ядру, которое их знает; при
		// неизвестной версии снимаются.
		if !nodeflow.FastFailSupported(version) && nodeflow.StripFastFail(root) {
			dropped = append(dropped, "lx."+nodeflow.FastFailKey, nodeflow.TCPLookaheadKey)
		}
		// Узлы новой формы — обратно в старую, если ядро её не знает.
		demoted := stripNewFormInRoot(root, version)
		demoted = nodeflow.DemoteNodes(root, version) || demoted
		// Дефолты, без которых это ядро конфиг не загрузит.
		restored := nodeflow.RestoreDefaults(root, version)
		restored = nodeflow.LowerTunStack(root, version) || restored
		raised := raiseRoot(root, version)
		adapted = adaptSectionsInRoot(root, version) || demoted || restored || raised || blocked || len(lines) > 0
	})
	adapted = adapted || reshaped
	adapted = dnsByDomainsInRoot(root, version) || adapted
	if len(dropped) == 0 && !lowered && !adapted {
		return config
	}
	out, err := json.Marshal(root)
	if err != nil {
		return config
	}
	if len(dropped) > 0 {
		debuglog.WarnLog("Config gate: keys %s dropped — core %q does not accept them (registry core_config)",
			strings.Join(dropped, ", "), version)
	}
	return out
}

// StubNodesForCheck — конфиг, собранный под чужое ядро, для проверки своим ядром
// версии version: узел, который своему ядру не по силам (узловой гейт реестра),
// заменён заглушкой с тем же тегом. Судить о таком узле своё ядро не может, а его
// отказ выключил бы рабочий узел машины. Тег остаётся, поэтому ссылки групп,
// правил и DNS проверяются как есть. Узлу tailscale без state_directory (каталог
// ставит демон машины) вписан свой: с общим каталогом по умолчанию ядро от
// 1.15.0-lx.1-rc.16 не принимает второй такой узел.
func StubNodesForCheck(config []byte, version string) []byte {
	reg, err := registry.Get()
	var root map[string]json.RawMessage
	if err != nil || json.Unmarshal(jsonc.ToJSON(config), &root) != nil {
		return config
	}
	unfolded := nodeflow.UnfoldKeyBlocksInRoot(root)
	// Строку и поле, незнакомые своему ядру, чужое может знать: для проверки их нет.
	lines, fields := nodeflow.StripLinesForCore(root, version), nodeflow.StripNewFormFields(root, version)
	if len(lines)+len(fields) > 0 || unfolded {
		if out, err := json.Marshal(root); err == nil {
			config = out
		}
	}
	core := nodeflow.CoreInfo{Version: strings.TrimSpace(version)}
	sections := map[string][]json.RawMessage{}
	for _, key := range []string{"outbounds", "endpoints"} {
		var list []json.RawMessage
		if len(root[key]) > 0 && json.Unmarshal(root[key], &list) != nil {
			return config
		}
		sections[key] = list
	}
	var stubs []json.RawMessage
	ownDirs := false
	for key, list := range sections {
		kept := make([]json.RawMessage, 0, len(list))
		for _, raw := range list {
			var body map[string]interface{}
			if json.Unmarshal(raw, &body) != nil {
				kept = append(kept, raw)
				continue
			}
			tag, _ := body["tag"].(string)
			// Реестр описывает узел старой формой; новую, которую в старую не
			// вернуть, судит её собственный порог.
			refusal := nodeflow.NewFormRefusal(body, core)
			if old, ok := nodeflow.DemoteNode(body); ok {
				body, refusal = old, nil
			}
			typ, _ := body["type"].(string)
			if scheme, known := reg.NodeSchemeForSingboxType(typ); known && refusal == nil {
				if refusal = nodeflow.NodeCoreRefusal(scheme, body, core); refusal == nil {
					refusal = nodeflow.PairRefusal(scheme, body, core)
				}
			}
			if refusal == nil {
				if _, present := body["state_directory"]; typ == SchemeTailscale && !present {
					body["state_directory"] = "tailscale/" + sanitizeStateDirName(tag)
					if own, err := json.Marshal(body); err == nil {
						raw, ownDirs = own, true
					}
				}
				kept = append(kept, raw)
				continue
			}
			debuglog.InfoLog("Local check: node %q is not checked — %s", tag, refusal.Reason)
			stub, _ := json.Marshal(map[string]interface{}{"type": "socks", "tag": tag, "server": "127.0.0.1", "server_port": 1})
			stubs = append(stubs, stub)
		}
		sections[key] = kept
	}
	if len(stubs) == 0 && !ownDirs {
		return config
	}
	sections["outbounds"] = append(sections["outbounds"], stubs...)
	for key, list := range sections {
		if root[key] == nil && len(list) == 0 {
			continue
		}
		enc, err := json.Marshal(list)
		if err != nil {
			return config
		}
		root[key] = enc
	}
	out, err := json.Marshal(root)
	if err != nil {
		return config
	}
	return out
}

// blockUnsupportedInRoot — узлы, которые ядру версии version не по силам и без
// своего поля работать не должны, заблокированы (nodeflow.BlockUnsupported).
func blockUnsupportedInRoot(root map[string]json.RawMessage, version string) bool {
	blocked := nodeflow.BlockUnsupported(root, version)
	for _, d := range blocked {
		debuglog.WarnLog("Config gate: node %q is blocked: %s, the core is %s", d.Tag, d.Reason, coreVersionLabel(version))
	}
	return len(blocked) > 0
}

// stripNewFormInRoot — поля, которых ядро версии version не знает, а узел без них
// работает, сняты (nodeflow.StripNewFormFields); true — конфиг изменён.
func stripNewFormInRoot(root map[string]json.RawMessage, version string) bool {
	fields := nodeflow.StripNewFormFields(root, version)
	if len(fields) > 0 {
		debuglog.WarnLog("Config gate: settings the core %s does not know are not sent: %s", coreVersionLabel(version), strings.Join(fields, "; "))
	}
	return len(fields) > 0
}

// raiseRoot — готовый конфиг, собранный под ядро старше, в форме для ядра
// версии version (nodeflow.RaiseForCore); true — что-то изменено.
func raiseRoot(root map[string]json.RawMessage, version string) bool {
	raised, kept, notes := nodeflow.RaiseForCore(root, version)
	if raised {
		debuglog.WarnLog("Config gate: config built for another core is written in the form of core %q", version)
	}
	for _, d := range kept {
		debuglog.WarnLog("Config gate: node %q has no form for core %q: %s", d.Tag, version, d.Reason)
	}
	for _, n := range notes {
		debuglog.WarnLog("Config gate: node %q goes to core %q without %s (%s): the core has no such setting", n.Tag, version, n.Path, n.Code)
	}
	return raised
}

// adaptSectionsInRoot — секции готового конфига под ядро версии version
// (nodeflow.AdaptSectionForCore); true — что-то изменено.
func adaptSectionsInRoot(root map[string]json.RawMessage, version string) bool {
	changed := false
	for key, raw := range root {
		out, notes := nodeflow.AdaptSectionForCore(key, raw, version)
		if len(notes) == 0 {
			continue
		}
		root[key] = out
		changed = true
		debuglog.WarnLog("Config gate: section %s for core %q: %s", key, version, strings.Join(notes, "; "))
	}
	return changed
}

// dnsByDomainsInRoot — DNS-правила без IP-адресов, если этого требует ядро версии
// version (nodeflow.DNSRulesByDomains); true — секция изменена.
func dnsByDomainsInRoot(root map[string]json.RawMessage, version string) bool {
	out, changes := nodeflow.DNSRulesByDomains(root["dns"], root["route"], version)
	for _, c := range changes {
		debuglog.WarnLog("Config gate: DNS rule %d for core %q: %s", c.Index, version, c.What)
	}
	if bytes.Equal(out, root["dns"]) {
		return false
	}
	root["dns"] = out
	return true
}

// ConfirmConfigForCore — последняя сверка config.json перед отправкой
// исполнителю: между сборкой и отправкой ядро на той стороне могли обновить
// или откатить. Известной версии конфиг приводится целиком, вверх или вниз
// (GateConfigJSONForCore). Неизвестной (пустой) не уходит только то, чего старое
// ядро не загрузит: ключи мгновенного отказа снимаются, узлы новой формы
// пишутся старой, снятые дефолты возвращаются. true — конфиг изменён.
func ConfirmConfigForCore(config []byte, version string) ([]byte, bool) {
	version = nodeflow.KnownVersion(version)
	if version != "" {
		out := GateConfigJSONForCore(config, version)
		return out, !bytes.Equal(out, config)
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(jsonc.ToJSON(config), &root) != nil {
		return config, false
	}
	stripped := !nodeflow.FastFailSupported(version) && nodeflow.StripFastFail(root)
	var blocked, newOnly, demoted, restored bool
	reshaped := nodeflow.WithFlatKeys(root, version, func() {
		blocked = blockUnsupportedInRoot(root, version)
		newOnly = stripNewFormInRoot(root, version)
		demoted = nodeflow.DemoteNodes(root, version)
		restored = nodeflow.RestoreDefaults(root, version)
		restored = nodeflow.LowerTunStack(root, version) || restored
	})
	if !stripped && !newOnly && !demoted && !restored && !blocked && !reshaped {
		return config, false
	}
	out, err := json.Marshal(root)
	if err != nil {
		return config, false
	}
	if stripped {
		debuglog.WarnLog("Config gate: keys lx.%s, %s dropped — core %q is not known to accept them",
			nodeflow.FastFailKey, nodeflow.TCPLookaheadKey, version)
	}
	if demoted {
		debuglog.WarnLog("Config gate: nodes written back in the old form — core %q is not known to accept the new one", version)
	}
	if restored {
		debuglog.WarnLog("Config gate: default node fields written back — core %q is not known to load without them", version)
	}
	return out, true
}

// downgradeGroupModesInRoot переписывает режимы групп urltest в секции
// outbounds под ядро версии version (SPEC 195); true — секция изменена.
func downgradeGroupModesInRoot(root map[string]json.RawMessage, version string) bool {
	raw, ok := root["outbounds"]
	if !ok {
		return false
	}
	var obs []json.RawMessage
	if json.Unmarshal(raw, &obs) != nil {
		return false
	}
	lowered, done := nodeflow.DowngradeGroupModesRaw(obs, version)
	for _, d := range done {
		if d.Lossy {
			debuglog.WarnLog("Config gate: group %q — mode %q (first alive in order) needs core %s+; core %s holds the node until it fails instead",
				d.Tag, d.From, nodeflow.GroupModesMinCore, version)
		}
	}
	if lowered == nil {
		return false
	}
	enc, err := json.Marshal(lowered)
	if err != nil {
		return false
	}
	root["outbounds"] = enc
	return true
}

func coreVersionLabel(v string) string {
	if v == "" {
		return "of an unknown version"
	}
	return v
}

// repairBodyForBuild — правила-починки реестра (`requires … set`,
// `coerce_when`, контракт 1.1.61) поверх замороженного тела состояния: тело
// записано при материализации, и правило, появившееся позже (REALITY без
// uTLS, random под REALITY), иначе доехало бы до ядра только с обновлением
// подписки. Правок нет — тело возвращается байт-в-байт.
//
// Правки идут через точку решения nodeflow.RepairsFor (контракт 1.1.87): у
// авторского тела применяются только жёсткие, мягкие попадают в лог с
// пометкой not applied.
func repairBodyForBuild(scheme, tag string, authored bool, body []byte) []byte {
	if len(body) == 0 {
		return body
	}
	// SPEC 197: тело, по которому починок уже не нашлось, второй раз через
	// реестр не гоняется.
	key := cleanVerdictKey("repairs", []string{scheme, boolKey(authored)}, body)
	if cleanVerdicts.has(key) {
		return body
	}
	var m map[string]interface{}
	if err := json.Unmarshal(body, &m); err != nil {
		return body
	}
	fixed, notes := nodeflow.RepairsFor(scheme, authored, m)
	if len(notes) == 0 {
		cleanVerdicts.add(key)
		return body
	}
	if !anyApplied(notes) {
		logBuildRepairs(scheme, tag, notes)
		return body
	}
	out, err := json.Marshal(fixed)
	if err != nil {
		return body
	}
	logBuildRepairs(scheme, tag, notes)
	return out
}

// logBuildRepairs — коды починок, сделанных на сборке: у замороженного тела
// кодов на узле нет до следующей материализации, поэтому код уходит в лог.
func logBuildRepairs(scheme, tag string, notes []nodeflow.Warning) {
	for _, w := range notes {
		mark := ""
		if !w.IsApplied() {
			mark = " (not applied)"
		}
		debuglog.InfoLog("Build: node %q (%s): %s at %s%s", tag, scheme, w.Code, w.Path, mark)
	}
}

// anyApplied — хоть одна правка применена к телу.
func anyApplied(notes []nodeflow.Warning) bool {
	for _, w := range notes {
		if w.IsApplied() {
			return true
		}
	}
	return false
}
