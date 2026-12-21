// Поведенческие критерии SPEC 118 §4.E (1–9): эмиссия из материализованных
// nodes[], единый резолв NodeLink, свёртка папки, пул кандидатов, гард тегов.
//
// Тесты гоняют ВЕСЬ конвейер генерации (GenerateOutboundsFromParserConfig) на
// канонической проекции: проверять эмиссию по кускам значило бы проверять не
// то, что реально уезжает в config.json.
package config

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
)

// ── строительные леса ────────────────────────────────────────────────

// canonBody — тело server-узла в форме канона (ключи в порядке эмиттера,
// без tag и detour).
func canonBody(scheme, server string, port int) json.RawMessage {
	return json.RawMessage(`{"type":"` + scheme + `","server":"` + server + `","server_port":` + itoa(port) + `}`)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// canonServerNode — server-узел канона с происхождением-URI (подпись и вход
// тег-политики восстанавливаются из него, как на боевом пути).
func canonServerNode(rawTag, label, server string, port int) configtypes.CanonicalNode {
	return configtypes.CanonicalNode{
		Kind:       "server",
		Tag:        rawTag,
		Enabled:    true,
		Body:       canonBody("trojan", server, port),
		OriginKind: "uri",
		OriginRaw:  "trojan://pw@" + server + ":" + itoa(port) + "#" + label,
	}
}

// canonFolder — источник-папка (подписка) с тег-политикой.
func canonFolder(id, prefix, postfix string, nodes ...configtypes.CanonicalNode) ProxySource {
	return ProxySource{
		ID:    id,
		Label: id,
		Canonical: &configtypes.CanonicalSource{
			FolderID:    id,
			IsContainer: true,
			TagPrefix:   prefix,
			TagPostfix:  postfix,
			Nodes:       nodes,
		},
	}
}

// canonRoot — корневой узел (вне папки).
func canonRoot(id, tag string, node configtypes.CanonicalNode) ProxySource {
	node.Tag = tag
	return ProxySource{
		ID:        id,
		Label:     tag,
		Canonical: &configtypes.CanonicalSource{Nodes: []configtypes.CanonicalNode{node}},
	}
}

// runCanonicalBuild гоняет генерацию по каноническим источникам. loadNodes не
// зовётся вовсе — если он сработал, значит сборка полезла разбирать тела, и
// это провал критерия Т5.
func runCanonicalBuild(t *testing.T, proxies []ProxySource, directions []Direction) *OutboundGenerationResult {
	t.Helper()
	pc := &ParserConfig{}
	pc.ParserConfig.Version = ParserConfigVersion
	pc.ParserConfig.Proxies = proxies
	pc.ParserConfig.Outbounds = directions

	// SPEC Т5: парсер тел конвейеру сборки больше не передаётся вовсе —
	// сигнатура GenerateOutboundsFromParserConfig его не принимает, и
	// «сборка полезла разбирать тела» стало невыразимо по построению.
	res, err := GenerateOutboundsFromParserConfig(pc, map[string]int{}, nil, DirectionBuildOptions{})
	if err != nil {
		t.Fatalf("GenerateOutboundsFromParserConfig: %v", err)
	}
	return res
}

// emittedTags — теги всех эмитированных outbound'ов.
func emittedTags(res *OutboundGenerationResult) []string {
	var out []string
	for _, line := range res.OutboundsJSON {
		body := line
		if i := strings.Index(body, "{"); i >= 0 {
			body = body[i:]
		}
		body = strings.TrimRight(strings.TrimSpace(body), ",")
		var m map[string]interface{}
		if json.Unmarshal([]byte(body), &m) != nil {
			continue
		}
		if tag, _ := m["tag"].(string); tag != "" {
			out = append(out, tag)
		}
	}
	return out
}

func emittedObject(t *testing.T, res *OutboundGenerationResult, tag string) map[string]interface{} {
	t.Helper()
	for _, line := range res.OutboundsJSON {
		body := line
		if i := strings.Index(body, "{"); i >= 0 {
			body = body[i:]
		}
		body = strings.TrimRight(strings.TrimSpace(body), ",")
		var m map[string]interface{}
		if json.Unmarshal([]byte(body), &m) != nil {
			continue
		}
		if got, _ := m["tag"].(string); got == tag {
			return m
		}
	}
	return nil
}

func hasTag(tags []string, want string) bool {
	for _, t := range tags {
		if t == want {
			return true
		}
	}
	return false
}

func joinWarnings(res *OutboundGenerationResult) string {
	return strings.Join(EmissionWarningTexts(res.EmissionWarnings), " | ")
}

// ── §4.E.1 — тег-политика на эмиссии ─────────────────────────────────

// Правка prefix меняет ФИНАЛЬНЫЕ теги и не трогает сырые: ни merge-ключи, ни
// enabled, ни ссылки (они адресуют сырой тег).
func TestEmitE1_TagPolicyChangesOnlyFinalTags(t *testing.T) {
	nodes := []configtypes.CanonicalNode{
		canonServerNode("NL-1", "NL-1", "nl.example", 443),
		canonServerNode("DE-2", "DE-2", "de.example", 443),
	}

	before := runCanonicalBuild(t, []ProxySource{canonFolder("F1", "[A] ", "", nodes...)}, nil)
	after := runCanonicalBuild(t, []ProxySource{canonFolder("F1", "[B] ", " •", nodes...)}, nil)

	if !hasTag(emittedTags(before), "[A] NL-1") || !hasTag(emittedTags(after), "[B] NL-1 •") {
		t.Fatalf("политика не применилась: before=%v after=%v", emittedTags(before), emittedTags(after))
	}
	// Сырые теги источника не тронуты — на них живут merge-ключ, enabled и
	// ссылки NodeLink.
	for _, n := range nodes {
		if n.Tag != "NL-1" && n.Tag != "DE-2" {
			t.Fatalf("сырой тег изменён эмиссией: %q", n.Tag)
		}
	}
}

// Выключенный узел не эмитится вовсе (роль прежней disabled-карты).
func TestEmitE1_DisabledNodeNotEmitted(t *testing.T) {
	off := canonServerNode("DE-2", "DE-2", "de.example", 443)
	off.Enabled = false
	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "", "", canonServerNode("NL-1", "NL-1", "nl.example", 443), off),
	}, nil)
	tags := emittedTags(res)
	if hasTag(tags, "DE-2") {
		t.Errorf("выключенный узел уехал в конфиг: %v", tags)
	}
	if !hasTag(tags, "NL-1") {
		t.Errorf("включённый узел потерян: %v", tags)
	}
}

// ── §4.E.2 — недоступный detour: хоп снят, узел живёт (1.1.171) ─────

// detourUnavailableFor — запись detour_unavailable про цель target.
func detourUnavailableFor(res *OutboundGenerationResult, target string) *EmissionWarning {
	for i := range res.EmissionWarnings {
		w := &res.EmissionWarnings[i]
		if w.Code == codeDetourUnavailable && w.Params["target"] == target {
			return w
		}
	}
	return nil
}

// Контракт 1.1.171, D-148: недоступная цель detour — узел остаётся без хопа,
// источник получает detour_unavailable (одна запись на пару источник × цель).
// Три вида недоступности — нет тега, выключенный узел, выключенное
// Направление — дают один исход.
func TestEmitE2_UnavailableDetourStripsHopKeepsNode(t *testing.T) {
	offNode := canonServerNode("NL-1", "NL-1", "nl.example", 443)
	offNode.Enabled = false
	ghost := canonServerNode("Tokyo", "Tokyo", "h.example", 443)
	ghost.Detour = &configtypes.NodeLink{Tag: "ghost"}
	viaOff := canonServerNode("Osaka", "Osaka", "o.example", 443)
	viaOff.Detour = &configtypes.NodeLink{FolderID: "F1", Tag: "NL-1"}
	viaDir := canonServerNode("Kyoto", "Kyoto", "k.example", 443)
	viaDir.Detour = &configtypes.NodeLink{Tag: "paused-out"}
	// Узел, ходящий через узел без хопа, свой хоп сохраняет: цель жива.
	chained := canonServerNode("Nara", "Nara", "n.example", 443)
	chained.Detour = &configtypes.NodeLink{Tag: "Tokyo"}

	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "", "", offNode, canonServerNode("SE-1", "SE-1", "se.example", 443)),
		canonRoot("S1", "Tokyo", ghost),
		canonRoot("S2", "Osaka", viaOff),
		canonRoot("S3", "Kyoto", viaDir),
		canonRoot("S4", "Nara", chained),
	}, []Direction{{Tag: "paused-out", Type: "selector", Disabled: true}})

	for _, c := range []struct{ node, target, source string }{
		{"Tokyo", "ghost", "S1"},
		{"Osaka", "NL-1", "S2"},
		{"Kyoto", "paused-out", "S3"},
	} {
		obj := emittedObject(t, res, c.node)
		if obj == nil {
			t.Errorf("%s: узел с недоступной целью detour выпал, а должен остаться: %v", c.node, emittedTags(res))
			continue
		}
		if _, has := obj["detour"]; has {
			t.Errorf("%s: detour на недоступную цель не снят: %v", c.node, obj["detour"])
		}
		w := detourUnavailableFor(res, c.target)
		if w == nil {
			t.Errorf("%s: нет записи detour_unavailable про %q: %v", c.node, c.target, res.EmissionWarnings)
			continue
		}
		if w.SourceID != c.source || w.Params["count"] != "1" || w.Params["tags"] != c.node {
			t.Errorf("%s: запись detour_unavailable = %+v, ждали источник %s, count 1, tags %s", c.node, *w, c.source, c.node)
		}
	}
	if nara := emittedObject(t, res, "Nara"); nara == nil || nara["detour"] != "Tokyo" {
		t.Errorf("узел через узел без хопа потерял свой detour: %v", nara)
	}
}

// Самоссылка — вырожденное кольцо длины 1, и исход тот же.
func TestEmitE2_SelfDetourDropsCarrier(t *testing.T) {
	a := canonServerNode("A", "A", "a.example", 443)
	a.Detour = &configtypes.NodeLink{Tag: "A"}
	res := runCanonicalBuild(t, []ProxySource{
		canonRoot("S1", "A", a),
		canonRoot("S2", "C", canonServerNode("C", "C", "c.example", 443)),
	}, nil)
	if hasTag(emittedTags(res), "A") {
		t.Errorf("самоссылка detour не поймана: %v", emittedTags(res))
	}
}

func TestEmitE2_DetourCycleIsFailClosed(t *testing.T) {
	a := canonServerNode("A", "A", "a.example", 443)
	a.Detour = &configtypes.NodeLink{Tag: "B"}
	b := canonServerNode("B", "B", "b.example", 443)
	b.Detour = &configtypes.NodeLink{Tag: "A"}

	res := runCanonicalBuild(t, []ProxySource{
		canonRoot("S1", "A", a),
		canonRoot("S2", "B", b),
		// Третий узел — чтобы сборка не свалилась в «узлов нет вовсе».
		canonRoot("S3", "C", canonServerNode("C", "C", "c.example", 443)),
	}, nil)

	tags := emittedTags(res)
	if hasTag(tags, "A") || hasTag(tags, "B") {
		t.Errorf("участники кольца detour остались в конфиге: %v", tags)
	}
	// Кольцо названо пользователю кодом реестра (SPEC 142 волна 10b):
	// текст берётся из warnings.json и перефразируется, код — нет.
	named := map[string]bool{}
	for _, w := range res.EmissionWarnings {
		if w.Code == codeSourceDetourCycle {
			named[w.Params["tag"]] = true
		}
	}
	if !named["A"] || !named["B"] {
		t.Errorf("кольцо не названо пользователю кодом %s: %v", codeSourceDetourCycle, res.EmissionWarnings)
	}
}

// WireGuard берёт detour как любой другой узел — исключения больше нет.
func TestEmitE2_WireGuardTakesDetourLikeAnyNode(t *testing.T) {
	// Ядро (1.14.0-lx.28) принимает `detour` у endpoint/wireguard — проверено
	// запуском. Поэтому WG идёт ОБЩИМ путём резолва: рабочая цель
	// проставляется, висячая роняет узел fail-closed, как у всех остальных.
	//
	// Раньше здесь стояло исключение «WireGuard detour не получает», и
	// настройка из формы молча пропадала между состоянием и конфигом.
	wg := configtypes.CanonicalNode{
		Kind:    "server",
		Tag:     "wg-1",
		Enabled: true,
		Body:    json.RawMessage(`{"type":"wireguard","address":["10.0.0.2/32"],"private_key":"k"}`),
		Detour:  &configtypes.NodeLink{Tag: "C"},
	}
	res := runCanonicalBuild(t, []ProxySource{
		canonRoot("S1", "wg-1", wg),
		canonRoot("S2", "C", canonServerNode("C", "C", "c.example", 443)),
	}, nil)

	found := false
	for _, ep := range res.EndpointsJSON {
		if strings.Contains(ep, `"wg-1"`) {
			found = true
			if !strings.Contains(ep, `"detour"`) {
				t.Errorf("WireGuard остался без detour: %s", ep)
			}
		}
	}
	if !found {
		t.Fatalf("wireguard-узел не эмитирован: %v", res.EndpointsJSON)
	}
}

// Папочный общий detour: Server-узлам без личного, пропуская Auto.
func TestEmitE2_FolderDetourSkipsGroups(t *testing.T) {
	auto := configtypes.CanonicalNode{
		Kind: "auto", Tag: "grp", Enabled: true,
		Group: &configtypes.CanonicalAutoGroup{
			GroupType: "urltest",
			Members:   []configtypes.NodeLink{{FolderID: "F1", Tag: "NL-1"}},
		},
	}
	src := canonFolder("F1", "", "", canonServerNode("NL-1", "NL-1", "nl.example", 443), auto)
	src.Canonical.FolderDetour = &configtypes.NodeLink{Tag: "Hop"}

	res := runCanonicalBuild(t, []ProxySource{
		src,
		canonRoot("S1", "Hop", canonServerNode("Hop", "Hop", "hop.example", 443)),
	}, nil)

	if obj := emittedObject(t, res, "NL-1"); obj == nil {
		t.Fatal("server-узел папки потерян")
	} else if obj["detour"] != "Hop" {
		t.Errorf("общий detour папки не применён к server-узлу: %v", obj["detour"])
	}
	if obj := emittedObject(t, res, "grp"); obj == nil {
		t.Fatal("Auto-узел папки потерян")
	} else if _, has := obj["detour"]; has {
		t.Error("общий detour папки применён к Auto — selector/urltest dial-полей не принимают")
	}
}

// ── §4.E.3 — цепочки: хоп на replace-тег и на верхний узел ───────────

func TestEmitE3_ChainHopsToReplaceTagAndRootNode(t *testing.T) {
	folder := canonFolder("F1", "", "",
		canonServerNode("NL-1", "NL-1", "nl.example", 443),
		canonServerNode("NL-2", "NL-2", "nl2.example", 443))
	folder.Canonical.Replace = &configtypes.FolderReplace{Mode: configtypes.FolderReplaceManual, Tag: "F1-pick"}

	chainNode := configtypes.CanonicalNode{
		Kind: "chain", Tag: "chain-1", Enabled: true,
		Hops: []configtypes.NodeLink{{Tag: "Hop"}, {Tag: "F1-pick"}},
	}
	chainSrc := ProxySource{
		ID: "C1", Label: "chain-1",
		Canonical: &configtypes.CanonicalSource{Nodes: []configtypes.CanonicalNode{chainNode}},
	}

	res := runCanonicalBuild(t, []ProxySource{
		folder,
		canonRoot("S1", "Hop", canonServerNode("Hop", "Hop", "hop.example", 443)),
		chainSrc,
	}, nil)

	obj := emittedObject(t, res, "chain-1")
	if obj == nil {
		t.Fatalf("цепочка не собралась: broken=%+v warnings=%v", res.BrokenChains, res.EmissionWarnings)
	}
	members, _ := obj["outbounds"].([]interface{})
	if len(members) != 2 || members[0] != "Hop" || members[1] != "F1-pick" {
		t.Errorf("позиции цепочки = %v, want [Hop F1-pick]", members)
	}
}

func TestEmitE3_DanglingChainHopIsFailClosed(t *testing.T) {
	chainNode := configtypes.CanonicalNode{
		Kind: "chain", Tag: "chain-1", Enabled: true,
		Hops: []configtypes.NodeLink{{Tag: "Hop"}, {Tag: "ghost"}},
	}
	res := runCanonicalBuild(t, []ProxySource{
		canonRoot("S1", "Hop", canonServerNode("Hop", "Hop", "hop.example", 443)),
		{ID: "C1", Label: "chain-1",
			Canonical: &configtypes.CanonicalSource{Nodes: []configtypes.CanonicalNode{chainNode}}},
	}, nil)

	if emittedObject(t, res, "chain-1") != nil {
		t.Error("цепочка с висячей позицией уехала в конфиг — маршрут без хопа это другой маршрут")
	}
	if len(res.BrokenChains) == 0 && !strings.Contains(joinWarnings(res), "ghost") {
		t.Errorf("потеря цепочки молчалива: broken=%+v warnings=%v", res.BrokenChains, res.EmissionWarnings)
	}
}

// NODE_LINK.md §9.3 п. 2: две цепочки одной папки — два outbound'а, каждый со
// своими позициями. Одна запись цепочки на источник собирала их в один: тег
// первой, позиции последней, а вторая пропадала без предупреждения. Тег
// цепочки папки тег-политику не проходит, позиции — финальные теги членов.
func TestEmitE3_TwoChainsInOneFolderAreTwoOutbounds(t *testing.T) {
	folder := canonFolder("F1", "[P] ", "",
		canonServerNode("A", "A", "a.example", 443),
		canonServerNode("B", "B", "b.example", 443),
		configtypes.CanonicalNode{Kind: "chain", Tag: "via-a", Enabled: true,
			Hops: []configtypes.NodeLink{{FolderID: "F1", Tag: "A"}, {FolderID: "F1", Tag: "B"}}},
		configtypes.CanonicalNode{Kind: "chain", Tag: "via-b", Enabled: true,
			Hops: []configtypes.NodeLink{{FolderID: "F1", Tag: "B"}, {FolderID: "F1", Tag: "A"}}},
	)

	res := runCanonicalBuild(t, []ProxySource{folder}, nil)

	for tag, want := range map[string][]interface{}{
		"via-a": {"[P] A", "[P] B"},
		"via-b": {"[P] B", "[P] A"},
	} {
		obj := emittedObject(t, res, tag)
		if obj == nil {
			t.Errorf("цепочка %q не собралась: tags=%v broken=%+v", tag, emittedTags(res), res.BrokenChains)
			continue
		}
		if got, _ := obj["outbounds"].([]interface{}); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("позиции %q = %v, want %v", tag, obj["outbounds"], want)
		}
	}
	if len(res.BrokenChains) != 0 || len(res.EmissionWarnings) != 0 {
		t.Errorf("сборка без ошибок дала деградации: broken=%+v warnings=%v", res.BrokenChains, res.EmissionWarnings)
	}
}

// ── §4.E.4 — Auto: фильтр enabled, пустая не эмитится, default ───────

func TestEmitE4_AutoFiltersDisabledMembers(t *testing.T) {
	off := canonServerNode("DE-2", "DE-2", "de.example", 443)
	off.Enabled = false
	auto := configtypes.CanonicalNode{
		Kind: "auto", Tag: "grp", Enabled: true,
		Group: &configtypes.CanonicalAutoGroup{
			GroupType: "urltest",
			Members: []configtypes.NodeLink{
				{FolderID: "F1", Tag: "NL-1"},
				{FolderID: "F1", Tag: "DE-2"},
			},
		},
	}
	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "", "", canonServerNode("NL-1", "NL-1", "nl.example", 443), off, auto),
	}, nil)

	obj := emittedObject(t, res, "grp")
	if obj == nil {
		t.Fatal("группа не эмитирована")
	}
	members, _ := obj["outbounds"].([]interface{})
	if len(members) != 1 || members[0] != "NL-1" {
		t.Errorf("состав группы = %v, want [NL-1] (выключенный член отфильтрован)", members)
	}
	var lost *EmissionWarning
	for i := range res.EmissionWarnings {
		if res.EmissionWarnings[i].Code == "group_member_dropped" {
			lost = &res.EmissionWarnings[i]
		}
	}
	if lost == nil {
		t.Fatalf("выпавший член группы ушёл в отчёт без кода group_member_dropped: %v", res.EmissionWarnings)
	}
	if lost.Params["tag"] != "grp" || lost.Params["member"] != "DE-2" {
		t.Errorf("params кода = %v, want tag=grp member=DE-2", lost.Params)
	}
}

func TestEmitE4_EmptyAutoNotEmittedWithWarning(t *testing.T) {
	auto := configtypes.CanonicalNode{
		Kind: "auto", Tag: "grp", Enabled: true,
		Group: &configtypes.CanonicalAutoGroup{
			GroupType: "urltest",
			Members:   []configtypes.NodeLink{{FolderID: "F1", Tag: "ghost"}},
		},
	}
	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "", "", canonServerNode("NL-1", "NL-1", "nl.example", 443), auto),
	}, nil)

	if emittedObject(t, res, "grp") != nil {
		t.Error("пустая группа уехала в конфиг — ядро на ней не стартует")
	}
	if !strings.Contains(joinWarnings(res), "grp") {
		t.Errorf("потеря группы молчалива: %v", res.EmissionWarnings)
	}
}

func TestEmitE4_SelectorKeepsTypeAndDefaultDropsForeign(t *testing.T) {
	auto := configtypes.CanonicalNode{
		Kind: "auto", Tag: "grp", Enabled: true,
		Group: &configtypes.CanonicalAutoGroup{
			GroupType: "selector",
			Default:   &configtypes.NodeLink{FolderID: "F1", Tag: "NL-1"},
			Members:   []configtypes.NodeLink{{FolderID: "F1", Tag: "NL-1"}},
		},
	}
	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "[P] ", "", canonServerNode("NL-1", "NL-1", "nl.example", 443), auto),
	}, nil)
	obj := emittedObject(t, res, "[P] grp")
	if obj == nil {
		t.Fatalf("selector не эмитирован: %v", emittedTags(res))
	}
	if obj["type"] != "selector" {
		t.Errorf("импортированный selector сменил тип: %v", obj["type"])
	}
	if obj["default"] != "[P] NL-1" {
		t.Errorf("default не переведён в финальный тег: %v", obj["default"])
	}

	// default вне состава — снимается с предупреждением.
	auto.Group.Default = &configtypes.NodeLink{FolderID: "F1", Tag: "ghost"}
	res2 := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "[P] ", "", canonServerNode("NL-1", "NL-1", "nl.example", 443), auto),
	}, nil)
	obj2 := emittedObject(t, res2, "[P] grp")
	if obj2 == nil {
		t.Fatal("selector пропал после чужого default")
	}
	if _, has := obj2["default"]; has {
		t.Errorf("умолчание вне состава уехало в конфиг: %v", obj2["default"])
	}
	if !strings.Contains(joinWarnings(res2), "default") {
		t.Errorf("снятие умолчания молчаливо: %v", res2.EmissionWarnings)
	}
}

// ── §4.E.5 — FolderReplace ───────────────────────────────────────────

func replaceFixture(t *testing.T, mode string) *OutboundGenerationResult {
	t.Helper()
	auto := configtypes.CanonicalNode{
		Kind: "auto", Tag: "grp", Enabled: true,
		Group: &configtypes.CanonicalAutoGroup{
			GroupType: "urltest",
			Members:   []configtypes.NodeLink{{FolderID: "F1", Tag: "NL-1"}},
		},
	}
	folder := canonFolder("F1", "", "",
		canonServerNode("NL-1", "NL-1", "nl.example", 443),
		canonServerNode("NL-2", "NL-2", "nl2.example", 443),
		auto)
	folder.Canonical.Replace = &configtypes.FolderReplace{
		Mode: mode, Tag: "F1-pick", Strategy: &configtypes.DirectionAuto{Interval: "5m"},
	}
	return runCanonicalBuild(t, []ProxySource{folder}, nil)
}

func TestEmitE5_ReplaceManualCoversWholeFolder(t *testing.T) {
	res := replaceFixture(t, configtypes.FolderReplaceManual)
	obj := emittedObject(t, res, "F1-pick")
	if obj == nil {
		t.Fatalf("селектор замены не эмитирован: %v", emittedTags(res))
	}
	if obj["type"] != "selector" {
		t.Errorf("режим manual дал %v, want selector", obj["type"])
	}
	members, _ := obj["outbounds"].([]interface{})
	if len(members) != 3 {
		t.Errorf("пул замены не вся папка: %v", members)
	}
	// Узлы свёрнутой папки живут в outbounds и легальны целями ссылок.
	if !hasTag(emittedTags(res), "NL-1") {
		t.Error("узлы свёрнутой папки исчезли из конфига")
	}
}

func TestEmitE5_ReplaceAutoExcludesGroupNodes(t *testing.T) {
	res := replaceFixture(t, configtypes.FolderReplaceAuto)
	obj := emittedObject(t, res, "F1-pick")
	if obj == nil {
		t.Fatalf("авто-группа замены не эмитирована: %v", emittedTags(res))
	}
	if obj["type"] != "urltest" {
		t.Errorf("режим auto дал %v, want urltest", obj["type"])
	}
	members, _ := obj["outbounds"].([]interface{})
	for _, m := range members {
		if m == "grp" {
			t.Error("Auto-узел папки попал в авто-состав замены — измерялся бы чужой выбор")
		}
	}
	if len(members) != 2 {
		t.Errorf("авто-состав = %v, want [NL-1 NL-2]", members)
	}
}

func TestEmitE5_ReplaceBothMakesTwinDefault(t *testing.T) {
	res := replaceFixture(t, configtypes.FolderReplaceBoth)
	sel := emittedObject(t, res, "F1-pick")
	twin := emittedObject(t, res, "F1-pick-auto")
	if sel == nil || twin == nil {
		t.Fatalf("пара «селектор + двойник» не собралась: %v", emittedTags(res))
	}
	if twin["type"] != "urltest" {
		t.Errorf("двойник = %v, want urltest", twin["type"])
	}
	if sel["default"] != "F1-pick-auto" {
		t.Errorf("двойник не стал умолчанием селектора: %v", sel["default"])
	}
}

// ── §4.E.6 — пул кандидатов Направлений ──────────────────────────────

func TestEmitE6_PoolShowsReplaceTagInsteadOfFolderNodes(t *testing.T) {
	folder := canonFolder("F1", "", "",
		canonServerNode("NL-1", "NL-1", "nl.example", 443),
		canonServerNode("NL-2", "NL-2", "nl2.example", 443))
	folder.Canonical.Replace = &configtypes.FolderReplace{Mode: configtypes.FolderReplaceManual, Tag: "F1-pick"}

	dir := Direction{Tag: "proxy-out", Type: "selector"}
	res := runCanonicalBuild(t, []ProxySource{
		folder,
		canonRoot("S1", "Top", canonServerNode("Top", "Top", "top.example", 443)),
	}, []Direction{dir})

	obj := emittedObject(t, res, "proxy-out")
	if obj == nil {
		t.Fatalf("Направление не эмитировано: %v", emittedTags(res))
	}
	members, _ := obj["outbounds"].([]interface{})
	got := map[string]bool{}
	for _, m := range members {
		got[m.(string)] = true
	}
	if !got["F1-pick"] {
		t.Errorf("свёрнутая папка не представлена тегом замены: %v", members)
	}
	if got["NL-1"] || got["NL-2"] {
		t.Errorf("узлы свёрнутой папки остались в пуле: %v", members)
	}
	if !got["Top"] {
		t.Errorf("верхний узел выпал из пула: %v", members)
	}
}

func TestEmitE6_UnfoldedFolderShowsNodesUnderFinalTags(t *testing.T) {
	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "[P] ", "", canonServerNode("NL-1", "NL-1", "nl.example", 443)),
	}, []Direction{{Tag: "proxy-out", Type: "selector"}})

	obj := emittedObject(t, res, "proxy-out")
	if obj == nil {
		t.Fatal("Направление не эмитировано")
	}
	members, _ := obj["outbounds"].([]interface{})
	if len(members) != 1 || members[0] != "[P] NL-1" {
		t.Errorf("несвёрнутая папка = %v, want [[P] NL-1] (финальные теги)", members)
	}
}

func TestEmitE6_TwinExcludesGroupCandidates(t *testing.T) {
	auto := configtypes.CanonicalNode{
		Kind: "auto", Tag: "grp", Enabled: true,
		Group: &configtypes.CanonicalAutoGroup{
			GroupType: "urltest",
			Members:   []configtypes.NodeLink{{FolderID: "F1", Tag: "NL-1"}},
		},
	}
	folder := canonFolder("F1", "", "", canonServerNode("NL-1", "NL-1", "nl.example", 443), auto)
	folderWithReplace := canonFolder("F2", "", "", canonServerNode("SE-1", "SE-1", "se.example", 443))
	folderWithReplace.Canonical.Replace = &configtypes.FolderReplace{Mode: configtypes.FolderReplaceManual, Tag: "F2-pick"}

	dir := Direction{Tag: "proxy-out", Type: "selector", Auto: &configtypes.DirectionAuto{Interval: "3m"}}
	res := runCanonicalBuild(t, []ProxySource{folder, folderWithReplace}, []Direction{dir})

	twin := emittedObject(t, res, "proxy-out-auto")
	if twin == nil {
		t.Fatalf("твин Направления не эмитирован: %v", emittedTags(res))
	}
	members, _ := twin["outbounds"].([]interface{})
	for _, m := range members {
		if m == "grp" {
			t.Error("твин принял Auto-узел — мерил бы чужой выбор, а не маршрут")
		}
		if m == "F2-pick" {
			t.Error("твин принял replace-тег — мерил бы чужой выбор, а не маршрут")
		}
	}
}

// ── §4.E.7 — единый гард занятости тегов ─────────────────────────────

func TestEmitE7_GuardCatchesDirectionVersusReplaceCollision(t *testing.T) {
	folder := canonFolder("F1", "", "", canonServerNode("NL-1", "NL-1", "nl.example", 443))
	folder.Canonical.Replace = &configtypes.FolderReplace{Mode: configtypes.FolderReplaceManual, Tag: "x"}

	res := runCanonicalBuild(t, []ProxySource{folder},
		[]Direction{{Tag: "x", Type: "selector", Auto: &configtypes.DirectionAuto{Interval: "3m"}}})

	// Контракт 1.1.80: столкновение ловится ДО гарда — свёртка не собирается,
	// источник идёт несвёрнутым, в отчёте код replace_tag_conflict {tag, other}.
	found := false
	for _, w := range res.EmissionWarnings {
		if w.Code == codeReplaceTagConflict && w.Params["tag"] == "x" && w.Params["other"] == replaceConflictDirection {
			found = true
		}
	}
	if !found {
		t.Errorf("столкновение «Направление x + замена x» не названо кодом %s: %v", codeReplaceTagConflict, res.EmissionWarnings)
	}
	if strings.Contains(joinWarnings(res), "claimed twice") {
		t.Errorf("гард не должен видеть тег несобранной свёртки: %v", res.EmissionWarnings)
	}
}

func TestEmitE7_GuardKnowsAllTagKinds(t *testing.T) {
	folder := canonFolder("F1", "", "", canonServerNode("NL-1", "NL-1", "nl.example", 443))
	folder.Canonical.Replace = &configtypes.FolderReplace{Mode: configtypes.FolderReplaceBoth, Tag: "F1-pick"}
	proxies := []ProxySource{folder, canonRoot("S1", "Top", canonServerNode("Top", "Top", "top.example", 443))}
	dirs := []Direction{{Tag: "proxy-out", Auto: &configtypes.DirectionAuto{}}}

	guard := BuildTagGuard(dirs, proxies, []string{"Top"}, []string{"direct-out", "block-out"})
	for _, want := range []string{"proxy-out", "proxy-out-auto", "F1-pick", "F1-pick-auto", "Top", "direct-out", "block-out"} {
		if !guard.Taken(want) {
			t.Errorf("гард не знает тега %q — переименование смогло бы его занять", want)
		}
	}
	if len(guard.Conflicts()) != 0 {
		t.Errorf("ложное столкновение: %v", guard.Conflicts())
	}

	// Известные цели ссылок = гард + addOutbounds.
	known := KnownTargetTags(guard, []Direction{{Tag: "proxy-out", AddOutbounds: []string{"extra-out"}}})
	if !hasTag(known, "F1-pick") || !hasTag(known, "extra-out") {
		t.Errorf("реестр известных целей неполон: %v", known)
	}
}

// ── §4.E.9 — выключенное Направление ─────────────────────────────────

func TestEmitE9_DisabledDirectionNotEmittedButKnown(t *testing.T) {
	proxies := []ProxySource{canonRoot("S1", "Top", canonServerNode("Top", "Top", "top.example", 443))}
	dirs := []Direction{
		{Tag: "live-out", Type: "selector"},
		{Tag: "paused-out", Type: "selector", Disabled: true},
	}
	res := runCanonicalBuild(t, proxies, dirs)

	tags := emittedTags(res)
	if hasTag(tags, "paused-out") {
		t.Errorf("выключенное Направление уехало в конфиг: %v", tags)
	}
	if !hasTag(tags, "live-out") {
		t.Errorf("включённое Направление потеряно: %v", tags)
	}

	// Тег остаётся в множестве известных целей — правила на него не
	// сбрасываются (SPEC §4.E.9).
	guard := BuildTagGuard(dirs, proxies, []string{"Top"}, nil)
	if !guard.Taken("paused-out") {
		t.Error("тег выключенного Направления выпал из гарда — правило было бы сброшено на direct")
	}
}

// ── Фикс-раунд W4: выключенный узел не сдвигает соседей ──────────────

// Выключенный узел ПРОХОДИТ тег-машину и выбрасывается после неё — ровно как
// в старом движке (filterDisabledNodes шёл после раздачи тегов). Иначе третий
// узел подписки [A, выключенный B, B] получил бы «B» вместо «B #2», и у
// пользователя разом протухли бы выборы в cache.db ядра и ссылки на финальный
// тег.
func TestEmitDisabledNodeStillConsumesUniqueSlot(t *testing.T) {
	off := canonServerNode("B", "B", "b1.example", 443)
	off.Enabled = false
	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "", "",
			canonServerNode("A", "A", "a.example", 443),
			off,
			canonServerNode("B", "B", "b2.example", 443),
		),
	}, nil)

	tags := emittedTags(res)
	if !hasTag(tags, "B #2") {
		t.Errorf("выключенный узел не съел слот уникализации — теги сдвинулись против старого движка: %v", tags)
	}
	if hasTag(tags, "B") {
		t.Errorf("живой узел занял слот выключенного (%v): финальные теги разъехались со старым движком", tags)
	}
	// Выключенный именно выброшен, а не переименован: узла с адресом
	// выключенной записи в конфиге быть не должно.
	if obj := emittedObject(t, res, "B #2"); obj == nil || obj["server"] != "b2.example" {
		t.Errorf("под тегом B #2 оказался не тот узел: %v", obj)
	}
	if len(tags) != 2 {
		t.Errorf("ожидались ровно два узла (A и B #2), получено %v", tags)
	}
}

// {$num} тоже считается по узлам, прошедшим машину: выключенный номер
// потребляет (старый nodesFromThisSource рос до фильтрации).
func TestEmitDisabledNodeConsumesNumVariable(t *testing.T) {
	off := canonServerNode("mid", "mid", "mid.example", 443)
	off.Enabled = false
	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "", " #{$num}",
			canonServerNode("first", "first", "a.example", 443),
			off,
			canonServerNode("last", "last", "c.example", 443),
		),
	}, nil)

	tags := emittedTags(res)
	if !hasTag(tags, "last #3") {
		t.Errorf("{$num} не учёл выключенный узел: %v", tags)
	}
}

// Тег-маска упразднена ВМЕСТЕ С ПОЛЕМ (SPEC 118 W5): в сборочной форме её
// больше нет, и warning о ней стал невыразим по построению. Проверки
// TestEmitRetiredMaskIsReported / TestEmitRootNodeTagIsNotReportedAsMask
// удалены вместе с предметом.

// ── Фикс-раунд W4: WG с висячим detour не молчит ─────────────────────

// Висячий detour у WG снимается ровно так же, как у любого другого узла
// (1.1.171): узел остаётся без хопа, исключений по типу нет.
func TestEmitWireguardDanglingDetourStripsHop(t *testing.T) {
	wg := configtypes.CanonicalNode{
		Kind:       "server",
		Tag:        "WG",
		Enabled:    true,
		Body:       json.RawMessage(`{"type":"wireguard","server":"wg.example","server_port":51820}`),
		OriginKind: "uri",
		OriginRaw:  "wireguard://wg.example:51820#WG",
		Detour:     &configtypes.NodeLink{Tag: "ghost"},
	}
	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "", "", canonServerNode("NL-1", "NL-1", "nl.example", 443)),
		canonRoot("S1", "WG", wg),
	}, nil)

	eps := strings.Join(res.EndpointsJSON, "\n")
	if !strings.Contains(eps, `"WG"`) {
		t.Errorf("WG с висячим detour выпал, а должен остаться: %v", res.EndpointsJSON)
	}
	if strings.Contains(eps, `"detour"`) {
		t.Errorf("висячий detour у WG не снят: %v", res.EndpointsJSON)
	}
	if w := detourUnavailableFor(res, "ghost"); w == nil || w.Params["tags"] != "WG" {
		t.Errorf("висячий detour у WG снят молча: %v", res.EmissionWarnings)
	}
}

// Разрешившаяся цель у WG — не повод шуметь: detour просто не применяется,
// про это говорят features/directions.md, а не отчёт каждой сборки.
func TestEmitWireguardResolvableDetourStaysQuiet(t *testing.T) {
	wg := configtypes.CanonicalNode{
		Kind:       "server",
		Tag:        "WG",
		Enabled:    true,
		Body:       json.RawMessage(`{"type":"wireguard","server":"wg.example","server_port":51820}`),
		OriginKind: "uri",
		OriginRaw:  "wireguard://wg.example:51820#WG",
		Detour:     &configtypes.NodeLink{FolderID: "F1", Tag: "NL-1"},
	}
	res := runCanonicalBuild(t, []ProxySource{
		canonFolder("F1", "", "", canonServerNode("NL-1", "NL-1", "nl.example", 443)),
		canonRoot("S1", "WG", wg),
	}, nil)

	for _, w := range EmissionWarningTexts(res.EmissionWarnings) {
		if strings.Contains(w, "wireguard") {
			t.Errorf("рабочая конфигурация названа деградацией: %q", w)
		}
	}
	// И сам detour обязан доехать: тишина без результата означала бы, что
	// настройка снова теряется молча.
	if !strings.Contains(strings.Join(res.EndpointsJSON, "\n"), `"detour"`) {
		t.Errorf("рабочий detour не проставлен: %v", res.EndpointsJSON)
	}
}

// NODE_LINK.md §5.2, §9.3 п. 3: провайдерская группа адресуется СЫРЫМ тегом,
// как всякий узел контейнера, — позиция цепочки и detour на неё переживают
// смену tag_policy. Позиция, записанная ФИНАЛЬНЫМ тегом группы, по нему не
// разрешается (форма, которую норма запрещает), но предупреждение называет
// группу, чтобы позицию выбрали заново.
func TestEmitProviderGroupAddressedByRawTag(t *testing.T) {
	build := func(prefix string, hop configtypes.NodeLink) *OutboundGenerationResult {
		auto := configtypes.CanonicalNode{
			Kind: "auto", Tag: "Best", Enabled: true,
			Group: &configtypes.CanonicalAutoGroup{
				GroupType: "urltest",
				Members:   []configtypes.NodeLink{{FolderID: "SUB", Tag: "US-1"}, {FolderID: "SUB", Tag: "US-2"}},
			},
		}
		chain := configtypes.CanonicalNode{
			Kind: "chain", Tag: "via-best", Enabled: true,
			Hops: []configtypes.NodeLink{{Tag: "relay"}, hop},
		}
		tokyo := canonServerNode("tokyo", "tokyo", "tokyo.example", 443)
		tokyo.Detour = &configtypes.NodeLink{FolderID: "SUB", Tag: "Best"}
		return runCanonicalBuild(t, []ProxySource{
			canonFolder("SUB", prefix, "",
				canonServerNode("US-1", "US-1", "us1.example", 443),
				canonServerNode("US-2", "US-2", "us2.example", 443),
				auto),
			canonRoot("R1", "relay", canonServerNode("relay", "relay", "relay.example", 443)),
			canonRoot("R2", "tokyo", tokyo),
			{ID: "C1", Label: "via-best",
				Canonical: &configtypes.CanonicalSource{Nodes: []configtypes.CanonicalNode{chain}}},
		}, nil)
	}

	for _, prefix := range []string{"nl:", "p:"} {
		res := build(prefix, configtypes.NodeLink{FolderID: "SUB", Tag: "Best"})
		obj := emittedObject(t, res, "via-best")
		if obj == nil {
			t.Fatalf("prefix %q: цепочка на группу не собралась: broken=%+v warnings=%v", prefix, res.BrokenChains, res.EmissionWarnings)
		}
		if hops, _ := obj["outbounds"].([]interface{}); len(hops) != 2 || hops[1] != prefix+"Best" {
			t.Errorf("prefix %q: позиции = %v, want [relay %sBest]", prefix, obj["outbounds"], prefix)
		}
		if tokyo := emittedObject(t, res, "tokyo"); tokyo == nil || tokyo["detour"] != prefix+"Best" {
			t.Errorf("prefix %q: detour на группу = %v, want %sBest", prefix, tokyo, prefix)
		}
		if len(res.EmissionWarnings) != 0 {
			t.Errorf("prefix %q: сборка без ошибок дала деградации: %v", prefix, res.EmissionWarnings)
		}
	}

	res := build("nl:", configtypes.NodeLink{FolderID: "SUB", Tag: "nl:Best"})
	if emittedObject(t, res, "via-best") != nil {
		t.Error("позиция финальным тегом группы разрешилась — ссылка протухла бы от правки префикса")
	}
	if w := joinWarnings(res); !strings.Contains(w, `"nl:Best"`) || !strings.Contains(w, `group "Best"`) {
		t.Errorf("предупреждение не называет группу: %v", res.EmissionWarnings)
	}
}

// ── тело подписки → материализация → эмиссия ─────────────────────────
//
// Сквозной путь данных подписки в приложении: fetch отдаёт декодированное
// тело в MaterializeSubscriptionBody (ParseSubscriptionBody → nodes[]),
// источник проецируется в сборочную форму (state.Source.ToProxySourceV4), и
// тег-политику применяет эмиссия. Проверки, которым нужен префикс или
// глобальная уникализация финальных тегов, живут здесь, а не в пакете
// subscription: разбор тела тег-политики не знает.

// subscriptionFromBody — источник-подписка из тела тем путём, каким его
// получает приложение.
func subscriptionFromBody(t *testing.T, id, body, prefix string) (ProxySource, []state.Node) {
	t.Helper()
	mat, err := MaterializeSubscriptionBody(id, []byte(body), nil, 0)
	if err != nil {
		t.Fatalf("MaterializeSubscriptionBody(%s): %v", id, err)
	}
	src := &state.Source{ID: id, Nodes: mat.Nodes}
	src.Kind = state.SourceKindSubscription
	src.Enabled = true
	if prefix != "" {
		src.TagPolicy = &state.TagPolicy{Prefix: prefix}
	}
	return src.ToProxySourceV4(), mat.Nodes
}

// emittedEverything — все эмитированные объекты (outbounds и endpoints) по
// финальному тегу.
func emittedEverything(res *OutboundGenerationResult) map[string]map[string]interface{} {
	out := map[string]map[string]interface{}{}
	for _, line := range append(append([]string(nil), res.OutboundsJSON...), res.EndpointsJSON...) {
		i, j := strings.Index(line, "{"), strings.LastIndex(line, "}")
		if i < 0 || j < i {
			continue
		}
		var m map[string]interface{}
		if json.Unmarshal([]byte(line[i:j+1]), &m) != nil {
			continue
		}
		if tag, _ := m["tag"].(string); tag != "" {
			out[tag] = m
		}
	}
	return out
}

// Группы переживают переименование узлов префиксом: состав и default группы
// эмитятся ФИНАЛЬНЫМИ тегами, а не висят на исходных.
func TestBodyEmit_GroupsRebindAfterTagPrefix(t *testing.T) {
	body, err := os.ReadFile("subscription/testdata/singbox_full_config.json")
	if err != nil {
		t.Fatal(err)
	}
	ps, nodes := subscriptionFromBody(t, "SUB", string(body), "NL-")
	res := runCanonicalBuild(t, []ProxySource{ps}, nil)
	all := emittedEverything(res)

	if len(all) == 0 {
		t.Fatal("no nodes emitted")
	}
	for tag := range all {
		if !strings.HasPrefix(tag, "NL-") {
			t.Fatalf("node %q did not receive the tag prefix", tag)
		}
	}

	groups := 0
	for _, n := range nodes {
		if n.Kind != state.SourceKindAuto {
			continue
		}
		groups++
		obj := all["NL-"+n.Tag]
		if obj == nil {
			t.Fatalf("group %q not emitted (%v)", n.Tag, emittedTags(res))
		}
		members, _ := obj["outbounds"].([]interface{})
		if len(members) == 0 {
			t.Fatalf("group %q lost all members", n.Tag)
		}
		for _, m := range members {
			if all[m.(string)] == nil {
				t.Fatalf("group %q references %q, which is not an emitted node tag (%v)", n.Tag, m, members)
			}
		}
		if def, ok := obj["default"].(string); ok && all[def] == nil {
			t.Fatalf("group %q default %q is not an emitted node tag", n.Tag, def)
		}
	}
	if groups != 2 {
		t.Fatalf("got %d group nodes, want 2", groups)
	}
}

// Цепочка провайдера после тег-политики остаётся связной: хопы — отдельные
// узлы с уникальными тегами, узел идёт через первый хоп, хоп — через
// следующий, последний — напрямую.
func TestBodyEmit_ChainStaysConsistentAfterTagPrefix(t *testing.T) {
	body := `{
	  "outbounds":[
	    {"type":"trojan","tag":"main","server":"m.com","server_port":443,"password":"p","detour":"hopA"},
	    {"type":"socks","tag":"hopA","server":"a.com","server_port":1080,"detour":"hopB"},
	    {"type":"socks","tag":"hopB","server":"b.com","server_port":1080}
	  ]
	}`
	ps, _ := subscriptionFromBody(t, "SUB", body, "X-")
	res := runCanonicalBuild(t, []ProxySource{ps}, nil)
	all := emittedEverything(res)

	main := all["X-main"]
	if main == nil {
		t.Fatalf("main node not emitted: %v", emittedTags(res))
	}
	hop1, _ := main["detour"].(string)
	if all[hop1] == nil {
		t.Fatalf("node detour = %q — not an emitted tag (%v)", hop1, emittedTags(res))
	}
	hop2, _ := all[hop1]["detour"].(string)
	if all[hop2] == nil {
		t.Fatalf("hop[0] detour = %q — not an emitted tag (%v)", hop2, emittedTags(res))
	}
	if hop1 == hop2 || hop1 == "X-main" || hop2 == "X-main" {
		t.Fatalf("chain hops must have distinct tags: main=X-main hop1=%q hop2=%q", hop1, hop2)
	}
	if _, present := all[hop2]["detour"]; present {
		t.Fatal("last hop must not carry a detour")
	}
	if all[hop1]["server"] != "a.com" || all[hop2]["server"] != "b.com" {
		t.Fatalf("hops out of order: %v → %v", all[hop1]["server"], all[hop2]["server"])
	}
}

// Ловушка «порядок стемпинга тегов»: идентичность (сырой тег узла) снимается
// ДО tag_prefix. Правка политики тегов источника двигает только финальный тег.
func TestBodyEmit_IdentityStampedBeforeTagPolicy(t *testing.T) {
	const uri = "vless://b831381d-6324-4d53-ad4f-8cda48b30811@e.com:443?security=tls&sni=e.com#🇩🇪 DE"

	plainPS, plain := subscriptionFromBody(t, "SUB", uri, "")
	prefixedPS, prefixed := subscriptionFromBody(t, "SUB", uri, "AL:")

	if len(plain) != 1 || len(prefixed) != 1 {
		t.Fatalf("ожидалось по 1 узлу, получено %d и %d", len(plain), len(prefixed))
	}
	plainTags := emittedTags(runCanonicalBuild(t, []ProxySource{plainPS}, nil))
	prefixedTags := emittedTags(runCanonicalBuild(t, []ProxySource{prefixedPS}, nil))
	if !hasTag(prefixedTags, "AL:"+plain[0].Tag) || hasTag(prefixedTags, plain[0].Tag) {
		t.Fatalf("tag_prefix не применился — тест не проверяет заявленное: %v / %v", plainTags, prefixedTags)
	}
	if plain[0].Tag != prefixed[0].Tag {
		t.Fatalf("tag_prefix увёл идентичность: %q → %q", plain[0].Tag, prefixed[0].Tag)
	}
}

// Импорт sing-box конфига тоже штампует идентичность, и тоже до префикса.
func TestBodyEmit_IdentityStampedForSingboxImport(t *testing.T) {
	body := `{
	  "outbounds":[
	    {"type":"vless","tag":"first","server":"e.com","server_port":443,"uuid":"u1"},
	    {"type":"vless","tag":"second","server":"e2.com","server_port":443,"uuid":"u1"}
	  ]
	}`
	ps, nodes := subscriptionFromBody(t, "SUB", body, "AL:")

	if len(nodes) != 2 {
		t.Fatalf("получено %d узлов, ожидалось 2 (серверы разные — дедуп их не трогает)", len(nodes))
	}
	tags := emittedTags(runCanonicalBuild(t, []ProxySource{ps}, nil))
	want := []string{"first", "second"}
	for i, n := range nodes {
		if n.Tag != want[i] {
			t.Errorf("идентичность #%d = %q, ожидалась %q", i+1, n.Tag, want[i])
		}
		if !hasTag(tags, "AL:"+want[i]) {
			t.Errorf("узел %q — префикс не применился (%v)", want[i], tags)
		}
	}
}

// Уникализация идентичностей ведётся на источник, а конфиговых тегов —
// глобально на сборку: идентичность уникальна В ПРЕДЕЛАХ источника.
func TestBodyEmit_IdentityCounterIsPerSource(t *testing.T) {
	const uri = "vless://b831381d-6324-4d53-ad4f-8cda48b30811@e.com:443?security=tls&sni=e.com#🇳🇱 NL"

	firstPS, first := subscriptionFromBody(t, "S1", uri, "")
	secondPS, second := subscriptionFromBody(t, "S2", uri, "")

	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("получено %d и %d узлов, ожидалось по 1", len(first), len(second))
	}
	if first[0].Tag != "🇳🇱 NL" || second[0].Tag != "🇳🇱 NL" {
		t.Fatalf("идентичности разъехались между источниками: %q и %q", first[0].Tag, second[0].Tag)
	}
	// А конфиговые теги обязаны разойтись — они глобальны.
	tags := emittedTags(runCanonicalBuild(t, []ProxySource{firstPS, secondPS}, nil))
	if !hasTag(tags, "🇳🇱 NL") || !hasTag(tags, "🇳🇱 NL #2") {
		t.Fatalf("конфиговые теги не разведены глобальной уникализацией: %v", tags)
	}
}

// Регрессия: с tag_prefix состав Xray-группы (балансировщик) обязан
// ссылаться на ИТОГОВЫЕ теги членов. `sing-box check` висячих членов не
// ловит, а в рантайме такая группа мертва.
func TestBodyEmit_XrayGroupMembersSurviveTagPrefix(t *testing.T) {
	// Форма боевой подписки: пул с балансировщиком впереди, страны следом
	// (тот же сервер и в пуле, и в стране).
	const body = `[
  {
    "remarks": "🇪🇺 Авто | Лучший сервер",
    "outbounds": [
      {"protocol":"vless","tag":"proxy-1-1-1-1-direct","settings":{"vnext":[
        {"address":"1.1.1.1","port":443,"users":[{"id":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}]}]}},
      {"protocol":"vless","tag":"proxy-2-2-2-2-direct","settings":{"vnext":[
        {"address":"2.2.2.2","port":443,"users":[{"id":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}]}]}}
    ],
    "routing": {"balancers": [{"tag":"Auto_Balancer","selector":["proxy"],
      "strategy":{"type":"leastLoad","settings":{"expected":7}}}]},
    "burstObservatory": {"pingConfig":{"destination":"http://www.gstatic.com/generate_204","interval":"2m"}}
  },
  {
    "remarks": "🇩🇪 Германия",
    "outbounds": [{"protocol":"vless","tag":"proxy","settings":{"vnext":[
      {"address":"1.1.1.1","port":443,"users":[{"id":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}]}]}}]
  },
  {
    "remarks": "🇫🇮 Финляндия",
    "outbounds": [{"protocol":"vless","tag":"proxy","settings":{"vnext":[
      {"address":"2.2.2.2","port":443,"users":[{"id":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}]}]}}]
  }
]`
	ps, nodes := subscriptionFromBody(t, "SUB", body, "AL:")
	res := runCanonicalBuild(t, []ProxySource{ps}, nil)
	all := emittedEverything(res)

	var group *state.Node
	for i := range nodes {
		if nodes[i].Kind == state.SourceKindAuto {
			if group != nil {
				t.Fatalf("ожидался 1 узел-группа (%v)", emittedTags(res))
			}
			group = &nodes[i]
		}
	}
	if group == nil {
		t.Fatalf("ожидался 1 узел-группа, получено 0 (%v)", emittedTags(res))
	}
	obj := all["AL:"+group.Tag]
	if obj == nil {
		t.Fatalf("группа %q не эмитирована (%v)", group.Tag, emittedTags(res))
	}
	members, _ := obj["outbounds"].([]interface{})
	if len(members) == 0 {
		t.Fatal("группа осталась без членов после применения префикса")
	}
	for _, m := range members {
		if all[m.(string)] == nil {
			t.Fatalf("группа %q ссылается на %q — такого узла нет (узлы: %v)", group.Tag, m, emittedTags(res))
		}
	}
}
