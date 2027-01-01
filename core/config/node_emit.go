package config

// Эмиссия одного узла: outbound или endpoint из его тела, хопы, группы.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/debuglog"
)

// Полевого гейта tls.reality.key_share здесь БОЛЬШЕ НЕТ (SPEC 131 W2c):
// частная проба на одно поле заменена табличной проверкой по реестру
// (`min_core` в registry/tls.json, node_build_gate.go). Узловые гейты тоже
// табличные: nodeflow.NodeCoreRefusal по `on_core_unsupported` реестра.

// GenerateNodeJSON returns a single JSON object string for one proxy node (sing-box outbound).
// Field order and presence follow sing-box expectations. Supports: vless, vmess, trojan, shadowsocks, hysteria, hysteria2, tuic, naive, masque, anytls, ssh, socks.
// Includes optional TLS (including reality), transport (ws/http/grpc), and protocol-specific options.
// Returned string ends with a trailing comma and may include a leading comment line (node label) for readability.
func GenerateNodeJSON(node *ParsedNode) (string, error) {
	body, err := GenerateNodeJSONBare(node)
	if err != nil {
		return "", err
	}
	return wrapOutboundForConfig(body, node.Label, node.Scheme != SchemeGroup && !node.EmitRaw), nil
}

// GenerateNodeJSONBare — тот же outbound, но ГОЛЫМ JSON-объектом: без строки
// комментария с именем узла, без обёрточного таба и без хвостовой запятой.
//
// Нужен всем, кто не собирает config.json, а разбирает результат эмиссии
// обратно (подпись содержимого, миграция legacy-ключей). Раньше они звали
// GenerateNodeJSON и резали обёртку строковым поиском первой `{` — а она
// находилась внутри имени узла («SG {премиум} 1») и разбор молча ломался.
// Формой обёртки владеет ТОЛЬКО config build, потребители подписи её не
// видят.
func GenerateNodeJSONBare(node *ParsedNode) (string, error) {
	// SPEC 094 A5: a group imported from a sing-box config is a node in the
	// subscription's own list, not a separate entry in the wizard's outbound
	// configurator. It carries no server/server_port, so it gets its own
	// emitter rather than threading "skip these fields" through the whole
	// per-scheme switch below.
	// SPEC 118 W4: узел из материализованных nodes[] несёт ГОТОВОЕ тело —
	// ровно то, что эмиттер написал в момент материализации, минус tag и
	// detour. Возвращаем их на прежние места и отдаём как есть: второй
	// проход через per-scheme ветку был бы вторым источником правды о форме
	// outbound'а и разъехался бы при первой правке эмиттера.
	if len(node.EmitBody) > 0 {
		return generateCanonicalBodyJSON(node)
	}

	if node.Scheme == SchemeGroup {
		return generateGroupNodeJSON(node)
	}

	// Manual config_json node: the map is the source of truth — serializing
	// it as-is is the whole point (types and fields the per-scheme switch
	// below does not know about must survive). Only tag/detour are restamped.
	if node.EmitRaw {
		return generateRawNodeJSON(node)
	}

	// Всё остальное — НОВЫЙ КОНВЕЙЕР. Здесь стояла цепочка per-scheme веток
	// на 366 строк: второй экземпляр правил, уже описанных реестром
	// (utls_fp_unknown, reality_key_share_invalid, конфликты и enum flow — их
	// копии жили в outbound_tls_emit.go), и вечный источник расхождения с ним.
	// Решение владельца 19.09.2026: «Никаких копий в старых эмиттерах не должно
	// быть — все проверки должны идти по новой схеме» (контракт 1.1.11).
	//
	// Форма тела при этом та же: конвейер пишет ключи в порядке body.order
	// реестра, то есть в порядке структур ядра, — а именно его прежний switch
	// и воспроизводил руками. Отличия там, где реестр ПРАВИЛЬНЕЕ: мусор
	// снимается, дефолты, без которых ядро не собирает outbound,
	// материализуются, регистр приводится (DRIFT §12).
	body, _, drop := materializeParsedNodeBody(node)
	if drop != nil {
		return "", fmt.Errorf("%s: %s", node.Scheme, dropReason(drop))
	}
	// tag и detour владеет МОДЕЛЬ узла, а не тело (SPEC Т2), и конвейер их
	// снимает. Для config.json они обязаны вернуться на свои места — тем же
	// способом, что у узла с готовым телом (generateCanonicalBodyJSON).
	return stampTagAndDetour(body, node)
}

// wrapOutboundForConfig одевает голый outbound в форму строки config.json:
// таб, необязательная строка-комментарий с именем узла и хвостовая запятая для
// сборки массива.
//
// alwaysComment сохраняет исторический вид per-scheme узлов: у них комментарий
// печатался даже при пустом имени (пустая `// `-строка), а у групп и ручного
// JSON — только когда имя есть. Формат конфига руками правят и глазами читают,
// поэтому расхождение оставлено как было.
func wrapOutboundForConfig(body, label string, alwaysComment bool) string {
	comment := sanitizeOutboundLineComment(label)
	if comment == "" && !alwaysComment {
		return "\t" + body + ","
	}
	return fmt.Sprintf("\t// %s\n\t%s,", comment, body)
}

// GenerateEndpointJSON returns a single JSON object string for one endpoint-scheme
// node (sing-box endpoints array): wireguard or tailscale, see IsEndpointScheme.
// node.Outbound must contain the full endpoint map built by the parser.
// Uses node.Tag (with tag_prefix applied by source) for the endpoint "tag" so selectors can reference it.
// Returned string is pretty-printed (multi-line); trailing comma is added by the caller when inserting into the array.
//
// SPEC 122: only this (config-bound) form stamps `state_directory` onto a
// tailnet node — the Bare form must not, because its callers write the node's
// canonical BODY (materialisation, identity hash), and a filesystem path of
// THIS machine has no place in a body that travels to backups and to another
// machine's config.
func GenerateEndpointJSON(node *ParsedNode) (string, error) {
	return GenerateEndpointJSONFor(node, "")
}

// GenerateEndpointJSONFor — GenerateEndpointJSON для сборки конфига чужой
// машины: remoteRoot — корень состояния tailnet НА НЕЙ (пусто = своя машина,
// локальный корень). SPEC 178: корень едет параметром от цели сборки.
func GenerateEndpointJSONFor(node *ParsedNode, remoteRoot string) (string, error) {
	body, err := generateEndpointJSONBare(node, true, remoteRoot)
	if err != nil {
		return "", err
	}
	if node.Comment != "" {
		return "// " + sanitizeOutboundLineComment(node.Comment) + "\n" + body, nil
	}
	return body, nil
}

// GenerateEndpointJSONBare — endpoint ГОЛЫМ JSON-объектом, без строки
// комментария. Парная к GenerateNodeJSONBare: подпись содержимого и миграция
// legacy-ключей разбирают эмиссию обратно и обёртку видеть не должны.
func GenerateEndpointJSONBare(node *ParsedNode) (string, error) {
	return generateEndpointJSONBare(node, false, "")
}

func generateEndpointJSONBare(node *ParsedNode, forConfig bool, remoteRoot string) (string, error) {
	if node == nil || !IsEndpointScheme(node.Scheme) || node.Outbound == nil {
		return "", fmt.Errorf("GenerateEndpointJSON requires an endpoint-scheme node with Outbound set")
	}
	// Use node.Tag (includes tag_prefix, e.g. "4:wg-parnas") so endpoint tag matches outbound references
	endpoint := make(map[string]interface{})
	for k, v := range node.Outbound {
		endpoint[k] = v
	}
	if node.Tag != "" {
		endpoint["tag"] = node.Tag
	}
	if forConfig {
		applyTailscaleStateDirectory(endpoint, node.Scheme, TailscaleStateDirNameFor(node.StateDirID, node.Tag), remoteRoot)
		applyDirectViaDetour(endpoint, node)
	}
	jsonBytes, err := json.MarshalIndent(endpoint, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal %s endpoint: %w", node.Scheme, err)
	}
	if !forConfig {
		// Голая форма пишет КАНОНИЧЕСКОЕ тело узла (материализация, подпись
		// содержимого): гейт по ядру ей противопоказан — тело не должно
		// зависеть от того, какое ядро стояло в момент сохранения, ровно как
		// и state_directory этой машины (SPEC 122).
		return string(jsonBytes), nil
	}
	// Полевой гейт ядра для endpoint'ов (SPEC 131 §3.4): у wireguard добрая
	// половина AWG-полей несёт min_core и build_tag, и на ядре постарше любое
	// из них отвергает ВЕСЬ конфиг.
	//
	// Форма секции endpoints — pretty-printed (сборка кеширует её строками,
	// core/build/build.go:472), а гейт возвращает компактный JSON, поэтому
	// отступы восстанавливаются: иначе на ядре постарше endpoints уезжал бы
	// в конфиг одной строкой — рабочей, но нечитаемой человеку, который в
	// этот конфиг и заглядывает, когда что-то не так.
	gated, changed := gateBodyForCore(node.Scheme, node.Tag, jsonBytes, node.BuildTarget)
	if !changed {
		return string(jsonBytes), nil
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, gated, "", "  "); err != nil {
		return string(gated), nil
	}
	return buf.String(), nil
}

// EmitNodeJSONsFor renders one parsed node exactly as the final config carries
// it: endpoint scheme (IsEndpointScheme) → a single endpoints entry, everything
// else → one or more outbounds entries (SPEC 094 B3: detour-chain hops first,
// then the main outbound with "detour" stamped onto a copy of its map).
//
// Shared by the generation pipeline and the Source edit window's JSON tab — one
// emission point, so what the tab shows is byte-for-byte what the build writes.
//
// remoteRoot — корень
// состояния tailnet на машине-исполнителе (пусто = своя машина). Превью окна
// машины обязано звать её с тем же корнем, что и сборка этой машины, иначе
// вкладка JSON показала бы не то, что уедет в конфиг.
func EmitNodeJSONsFor(node *ParsedNode, remoteRoot string) (outboundJSONs []string, endpointJSON string, err error) {
	if node == nil {
		return nil, "", fmt.Errorf("nil node")
	}

	if IsEndpointScheme(node.Scheme) {
		ep, err := GenerateEndpointJSONFor(node, remoteRoot)
		if err != nil {
			return nil, "", err
		}
		return nil, ep, nil
	}

	// Chain — источник правды; Jump продолжает работать для узлов из
	// Xray-пути и из state.json, написанного до SPEC 094.
	chain := chainOfNode(node)

	var jsons []string
	for _, hop := range chain {
		hopJSON, hopErr := generateWithDetourYield(hop)
		if hopErr != nil {
			return nil, "", fmt.Errorf("chain hop %s: %w", hop.Tag, hopErr)
		}
		jsons = append(jsons, hopJSON)
	}

	origOutbound := node.Outbound
	if len(chain) > 0 {
		cp := make(map[string]interface{}, len(node.Outbound)+1)
		for k, v := range node.Outbound {
			cp[k] = v
		}
		cp["detour"] = chain[0].Tag
		node.Outbound = cp
		yieldChainDetour(node)
	}
	mainJSON, err := GenerateNodeJSON(node)
	if len(chain) > 0 {
		node.Outbound = origOutbound
	}
	if err != nil {
		return nil, "", err
	}
	return append(jsons, mainJSON), "", nil
}

// generateWithDetourYield эмитит звено цепочки, снимая поля, уступающие его
// собственному detour (звено Xray-цепочки несёт detour в теле с разбора).
func generateWithDetourYield(hop *ParsedNode) (string, error) {
	if _, has := hop.Outbound[buildDetourField]; !has {
		return GenerateNodeJSON(hop)
	}
	orig := hop.Outbound
	cp := make(map[string]interface{}, len(orig))
	for k, v := range orig {
		cp[k] = v
	}
	hop.Outbound = cp
	yieldChainDetour(hop)
	out, err := GenerateNodeJSON(hop)
	hop.Outbound = orig
	return out, err
}

// yieldChainDetour — связи реестра `conflicts {with: detour}` для detour,
// который цепочка проставляет на эмите (контракт 1.1.84): тот же вопрос
// реестру, что у yieldToBuildDetour после detour Направлений. Отчёта сборки
// у эмита нет — снятие пишется в лог. Тело заменяется копией: вызывающий
// восстанавливает исходное.
func yieldChainDetour(n *ParsedNode) {
	for _, y := range yieldToBuildDetour(n) {
		target, _ := n.Outbound[buildDetourField].(string)
		debuglog.WarnLog("chain: %s (%s, applied=%t)", fmt.Sprintf(emitDetourFieldYieldText, n.Tag, y.Path, target), y.Code, y.Applied)
	}
}

// generateGroupNodeJSON emits a selector/urltest node imported from a sing-box
// config (SPEC 094 A5).
//
// Unlike every other scheme this node has no server/server_port; its payload is
// the member list plus the group's own options (url/interval/tolerance/…),
// already validated at parse time.
//
// Emitting an empty group is not allowed: sing-box refuses to start on an
// urltest with no outbounds, so a group that lost all its members must have
// been dropped earlier. Returning an error here is the last line of defence.
//
// Возвращает ГОЛЫЙ объект: комментарий и запятую добавляет
// wrapOutboundForConfig, когда эмиссия идёт в config.json.
func generateGroupNodeJSON(node *ParsedNode) (string, error) {
	if node.Outbound == nil {
		return "", fmt.Errorf("group node %q has no outbound data", node.Tag)
	}

	groupType, _ := node.Outbound["type"].(string)
	groupType = strings.TrimSpace(groupType)
	if groupType == "" {
		return "", fmt.Errorf("group node %q has no type", node.Tag)
	}

	members := groupMemberTags(node)
	if len(members) == 0 {
		return "", fmt.Errorf("group node %q has no members", node.Tag)
	}

	var parts []string
	parts = append(parts, fmt.Sprintf(`"tag":%s`, marshalJSONString(node.Tag)))
	parts = append(parts, fmt.Sprintf(`"type":%s`, marshalJSONString(groupType)))

	quoted := make([]string, 0, len(members))
	for _, m := range members {
		quoted = append(quoted, marshalJSONString(m))
	}
	parts = append(parts, fmt.Sprintf(`"outbounds":[%s]`, strings.Join(quoted, ",")))

	// Остальные поля группы эмитятся в отсортированном порядке: детерминизм
	// нужен и golden-тестам, и хешу идентичности узла.
	extraKeys := make([]string, 0, len(node.Outbound))
	for k := range node.Outbound {
		switch k {
		case "tag", "type", GroupMembersKey:
			continue
		}
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)

	for _, k := range extraKeys {
		encoded, err := json.Marshal(node.Outbound[k])
		if err != nil {
			debuglog.WarnLog("GenerateNodeJSON: group %q: dropping unencodable field %q: %v", node.Tag, k, err)
			continue
		}
		parts = append(parts, fmt.Sprintf(`%s:%s`, marshalJSONString(k), string(encoded)))
	}

	return "{" + strings.Join(parts, ",") + "}", nil
}

// generateRawNodeJSON emits a manual config_json node (ParsedNode.EmitRaw):
// the Outbound map goes into the config verbatim, except tag (restamped with
// the node's final tag — label/mask/uniquify already applied) and detour
// (stamped into the map itself by the canonical link resolve / chain logic).
//
// tag and type lead for readability, the rest is sorted: determinism is
// needed by the node identity hash, which is computed from the emitted JSON.
//
// Возвращает ГОЛЫЙ объект — обёртку для config.json ставит
// wrapOutboundForConfig.
func generateRawNodeJSON(node *ParsedNode) (string, error) {
	if node.Outbound == nil {
		return "", fmt.Errorf("manual node %q has no outbound data", node.Tag)
	}

	typ, _ := node.Outbound["type"].(string)
	typ = strings.TrimSpace(typ)
	if typ == "" {
		return "", fmt.Errorf("manual node %q has no type", node.Tag)
	}
	// Правила-починки реестра (REALITY без uTLS, random под REALITY) — и у
	// ручного объекта: это свойство ядра, а не входа. Остальное — как есть.
	ob, notes := nodeflow.RepairsFor(node.Scheme, node.Authored, node.Outbound)
	logBuildRepairs(node.Scheme, node.Tag, notes)

	var parts []string
	parts = append(parts, fmt.Sprintf(`"tag":%s`, marshalJSONString(node.Tag)))
	parts = append(parts, fmt.Sprintf(`"type":%s`, marshalJSONString(typ)))

	extraKeys := make([]string, 0, len(ob))
	for k := range ob {
		if k == "tag" || k == "type" {
			continue
		}
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)

	for _, k := range extraKeys {
		encoded, err := json.Marshal(ob[k])
		if err != nil {
			debuglog.WarnLog("GenerateNodeJSON: manual node %q: dropping unencodable field %q: %v", node.Tag, k, err)
			continue
		}
		parts = append(parts, fmt.Sprintf(`%s:%s`, marshalJSONString(k), string(encoded)))
	}

	return "{" + strings.Join(parts, ",") + "}", nil
}

// generateCanonicalBodyJSON эмитит узел из материализованного тела канона v7
// (SPEC 118 W4).
//
// Тело хранится БЕЗ ключей tag и detour — их владелец модель, а не тело
// (SPEC Т2: «body чист от detour»). Здесь они возвращаются на прежние места:
// `tag` первым, `detour` последним — ровно там, где их писал per-scheme
// эмиттер, из которого тело и получилось. Порядок остальных ключей не
// трогается вовсе, поэтому байты совпадают со старым движком.
func generateCanonicalBodyJSON(node *ParsedNode) (string, error) {
	// Полевой гейт ядра (SPEC 131 §3.4): тело заморожено и от ядра не
	// зависит, но ключ, которого ЭТО ядро не знает, отвергает весь конфиг.
	// Здесь единственное место, где сохранённое тело становится outbound'ом
	// config.json, — значит и гейту место здесь, одной табличной проверкой
	// по реестру вместо частной пробы на каждое поле.
	gated, _ := gateBodyForCore(node.Scheme, node.Tag, repairBodyForBuild(node.Scheme, node.Tag, node.Authored, node.EmitBody), node.BuildTarget)
	return stampTagAndDetour(gated, node)
}

// stampTagAndDetour возвращает `tag` и `detour` на их места в теле.
//
// Тело узла ими не владеет — владеет МОДЕЛЬ узла (SPEC Т2), и конвейер их
// снимает как managed-ключи сборки. Но outbound в config.json без тега не
// существует, а detour приезжает резолвом Направлений (проход 2), поэтому
// ровно здесь, на границе «тело → outbound», они дописываются обратно:
// tag первым ключом, detour последним — так их писал и прежний per-scheme
// эмиттер, и так их ждут глаза читающего config.json.
func stampTagAndDetour(body []byte, node *ParsedNode) (string, error) {
	obj, err := decodeOrderedJSONObject(body)
	if err != nil {
		return "", fmt.Errorf("node %q: %w", node.Tag, err)
	}
	obj.setFirst("tag", marshalJSONStringRaw(node.Tag))
	// Detour приезжает резолвом (проход 2) через ту же карту Outbound, что
	// и у остальных узлов: единая точка, а не отдельный канал.
	if node.Outbound != nil {
		if d, ok := node.Outbound["detour"].(string); ok {
			if d = strings.TrimSpace(d); d != "" {
				obj.setLast("detour", marshalJSONStringRaw(d))
				yieldBodyToDetour(obj, node.Scheme, node.Authored)
			}
		}
		if d, _ := node.Outbound[buildHandshakeDetourField].(string); strings.TrimSpace(d) != "" {
			obj.setLast(buildHandshakeDetourField, marshalJSONStringRaw(strings.TrimSpace(d)))
		}
	}
	return string(obj.encode()), nil
}

// yieldBodyToDetour снимает с готового тела поля, которые реестр объявил
// уступающими detour (`conflicts {with: detour}`, registry.Registry.YieldsTo).
//
// Отчёт о снятии ставит тот, кто detour проставил (yieldToBuildDetour у
// Направлений, yieldChainDetour у цепочек), но снимает он с карты Outbound, а
// материализованный узел эмитится из замороженного EmitBody. Поэтому
// исполнение правила — здесь, на границе «тело → outbound», где detour и
// встречается с телом (контракт 1.1.84).
//
// Снятие — через точку правки nodeflow.Decide (контракт 1.1.87): у
// авторского тела мягкое правило (tls.fragment) поле оставляет, жёсткое
// (listen_port WireGuard, отказ ядра) снимает.
func yieldBodyToDetour(obj *orderedJSONObject, scheme string, authored bool) {
	reg, err := registry.Get()
	if err != nil {
		return
	}
	var m map[string]interface{}
	if err := json.Unmarshal(obj.encode(), &m); err != nil {
		return
	}
	for _, y := range reg.YieldsTo(scheme, buildDetourField, m) {
		if apply, _ := nodeflow.Decide(scheme, authored, nodeflow.Warning{Code: y.Code, Path: y.Path}); apply {
			deleteOrderedPath(obj, strings.Split(y.Path, "."))
		}
	}
}

// deleteOrderedPath убирает ключ по пути, сохраняя порядок ключей объектов
// на пути к нему.
func deleteOrderedPath(obj *orderedJSONObject, parts []string) {
	if obj == nil || len(parts) == 0 {
		return
	}
	if len(parts) == 1 {
		obj.delete(parts[0])
		return
	}
	raw, ok := obj.values[parts[0]]
	if !ok {
		return
	}
	inner, err := decodeOrderedJSONObject(raw)
	if err != nil {
		return
	}
	deleteOrderedPath(inner, parts[1:])
	obj.values[parts[0]] = inner.encode()
}

// groupMemberTags returns the group's member tags in order.
func groupMemberTags(node *ParsedNode) []string {
	if node == nil || node.Outbound == nil {
		return nil
	}
	raw, ok := node.Outbound[GroupMembersKey].([]interface{})
	if !ok {
		// Уже нормализованный срез строк — форма после round-trip через state.
		if strs, ok := node.Outbound[GroupMembersKey].([]string); ok {
			return strs
		}
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// chainOfNode returns the node's detour chain, nearest hop first (SPEC 094 B3).
//
// Chain is authoritative. When it is empty the legacy single-hop Jump is
// promoted to a one-element chain, so nodes produced by the Xray dialerProxy
// path — and state.json files written before SPEC 094 — keep chaining exactly
// as before.
//
// Each hop is returned as a ready-to-emit ParsedNode; hops carry their own
// detour to the next one, stamped at parse time.
func chainOfNode(node *ParsedNode) []*ParsedNode {
	if node == nil {
		return nil
	}

	if len(node.Chain) > 0 {
		out := make([]*ParsedNode, 0, len(node.Chain))
		for _, hop := range node.Chain {
			if hop == nil {
				continue
			}
			out = append(out, normalizeChainHop(hop, node))
		}
		return out
	}

	if node.Jump == nil {
		return nil
	}
	return []*ParsedNode{normalizeChainHop(&ParsedNode{
		Tag:      node.Jump.Tag,
		Scheme:   node.Jump.Scheme,
		Server:   node.Jump.Server,
		Port:     node.Jump.Port,
		Flow:     node.Jump.Flow,
		Outbound: node.Jump.Outbound,
	}, node)}
}

// normalizeChainHop fills in the defaults a hop needs to emit cleanly.
//
// An empty scheme means SOCKS for backward compatibility (ParsedJump documented
// it that way). A missing SOCKS `version` is NOT filled in: the core treats an
// empty version as 5 (registry socks.json body.version), and PARSING_PRINCIPLES §2.4 does
// not materialize core defaults (SPEC 142 A10).
func normalizeChainHop(hop, owner *ParsedNode) *ParsedNode {
	out := &ParsedNode{
		Tag:      hop.Tag,
		Scheme:   hop.Scheme,
		Server:   hop.Server,
		Port:     hop.Port,
		Flow:     hop.Flow,
		Outbound: hop.Outbound,
		Label:    owner.Label,
		Comment:  owner.Comment,
	}
	if out.Scheme == "" {
		out.Scheme = "socks"
	}
	if out.Outbound == nil {
		out.Outbound = map[string]interface{}{}
	}
	return out
}
