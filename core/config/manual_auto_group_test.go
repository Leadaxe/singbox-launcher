package config

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
)

// SPEC 201: ручная авто-группа — корневой узел kind=auto, члены которого
// ссылки с видом. Один прогон сборки проверяет то, от чего зависит маршрут:
// порядок состава (приоритет failover), раскрытие «всей папки» на месте,
// строгость вида ссылки, режим в конфиге, кольца группа↔группа и
// группа↔Направление.
func TestManualAutoGroupBuild(t *testing.T) {
	server := func(tag string, port int, enabled bool) configtypes.CanonicalNode {
		body := `{"type":"socks","server":"10.0.0.1","server_port":` + strconv.Itoa(port) + `}`
		return configtypes.CanonicalNode{Kind: "server", Tag: tag, Enabled: enabled, Body: json.RawMessage(body)}
	}
	container := func(id, kind string, nodes ...configtypes.CanonicalNode) ProxySource {
		return ProxySource{ID: id, Label: id, Canonical: &configtypes.CanonicalSource{
			FolderID: id, IsContainer: true, ContainerKind: kind, Nodes: nodes,
		}}
	}
	root := func(n configtypes.CanonicalNode) ProxySource {
		return ProxySource{ID: "root-" + n.Tag, Label: n.Tag, Canonical: &configtypes.CanonicalSource{
			Nodes: []configtypes.CanonicalNode{n},
		}}
	}
	group := func(tag string, mode string, members ...configtypes.NodeLink) configtypes.CanonicalNode {
		opts := map[string]interface{}{}
		configtypes.ApplyAutoModeOptions(opts, &configtypes.DirectionAuto{Mode: mode})
		return configtypes.CanonicalNode{Kind: "auto", Tag: tag, Enabled: true, Group: &configtypes.CanonicalAutoGroup{
			GroupType: "urltest", Members: members, Options: opts,
		}}
	}
	link := func(typ, folder, tag string) configtypes.NodeLink {
		return configtypes.NodeLink{Type: typ, FolderID: folder, Tag: tag}
	}
	flink := func(typ, folder, filter string, invert bool) configtypes.NodeLink {
		return configtypes.NodeLink{Type: typ, FolderID: folder, Filter: filter, Invert: invert}
	}

	// Цепочка собирается только под ядром, которое её умеет.
	prevProbe := CoreVersionProbe
	CoreVersionProbe = func() string { return "1.14.6-lx.42" }
	t.Cleanup(func() { CoreVersionProbe = prevProbe })
	chain := func(tag string, hops ...configtypes.NodeLink) configtypes.CanonicalNode {
		return configtypes.CanonicalNode{Kind: "chain", Tag: tag, Enabled: true, Hops: hops}
	}
	withInherit := group("inherit", "", link(configtypes.LinkTypeNode, "", "solo"),
		link(configtypes.LinkTypeNode, "", "via"),     // цепочка членом группы
		link(configtypes.LinkTypeNode, "", "through")) // цепочка, идущая через эту же группу
	withInherit.Group.Options["interval"] = "@urltest_interval"

	pc := &ParserConfig{}
	pc.ParserConfig.Version = ParserConfigVersion
	pc.ParserConfig.Proxies = []ProxySource{
		container("F1", "folder", server("a", 1081, true), server("off", 1082, false), server("b", 1083, true)),
		container("S1", "subscription", server("s1", 1084, true), server("s2", 1085, true)),
		root(server("solo", 1086, true)),
		root(group("main", configtypes.AutoModeFailover,
			link(configtypes.LinkTypeNode, "", "solo"),
			link(configtypes.LinkTypeFolder, "F1", ""),
			link(configtypes.LinkTypeDirection, "", "proxy-out"),
			link(configtypes.LinkTypeNode, "S1", "s2"),
			link(configtypes.LinkTypeNode, "F1", "a"),        // уже в составе — второй раз не идёт
			link(configtypes.LinkTypeDirection, "", "solo"),  // имя узла под видом Направления
			link(configtypes.LinkTypeNode, "", "proxy-out"),  // имя Направления под видом узла
			link(configtypes.LinkTypeSubscription, "F1", ""), // вид контейнера не тот
			link(configtypes.LinkTypeNode, "", "inner"),      // группа членом группы; с ответной ссылкой — кольцо
		)),
		root(chain("via", link("", "S1", "s1"), link("", "", "solo"))),
		root(chain("through", link("", "", "inherit"), link("", "", "solo"))),
		root(withInherit),
		// Фильтр члена-контейнера (контракт 1.1.201): матч по итоговому тегу
		// без учёта регистра, повтор — первое вхождение, битая регулярка —
		// член выпадает целиком (и с инверсией тоже), 0 совпадений — выпадает.
		container("F2", "folder", server("🇳🇱 nl-1", 1091, true), server("de-1", 1092, true),
			server("NL-2", 1093, true), server("de-2", 1094, true)),
		root(group("filtered", configtypes.AutoModeFailover,
			flink(configtypes.LinkTypeFolder, "F2", "nl", false),
			flink(configtypes.LinkTypeFolder, "F2", "2", false), // NL-2 уже есть, de-2 — новый
			flink(configtypes.LinkTypeFolder, "F2", "nl", true),
			flink(configtypes.LinkTypeFolder, "F2", "(", false),
			flink(configtypes.LinkTypeFolder, "F2", "(", true),
			flink(configtypes.LinkTypeFolder, "F2", "^zz", false),
		)),
		root(group("inner", configtypes.AutoModeHold,
			link(configtypes.LinkTypeSubscription, "S1", ""),
			link(configtypes.LinkTypeNode, "", "main"), // группа членом группы
		)),
	}
	pc.ParserConfig.Outbounds = []Direction{{Tag: "proxy-out", Type: "selector"}}

	opts := DirectionBuildOptions{BlockTag: "block-out", DirectTag: "direct-out"}
	res, err := GenerateOutboundsFromParserConfig(pc, map[string]int{}, nil, opts)
	if err != nil {
		t.Fatalf("генерация: %v", err)
	}
	byTag := map[string]map[string]interface{}{}
	for _, entry := range res.OutboundsJSON {
		var m map[string]interface{}
		if json.Unmarshal([]byte(decodeCorpusEntry(entry)), &m) == nil {
			if tag, _ := m["tag"].(string); tag != "" {
				byTag[tag] = m
			}
		}
	}
	members := func(tag string) []string {
		raw, _ := byTag[tag]["outbounds"].([]interface{})
		out := make([]string, 0, len(raw))
		for _, v := range raw {
			s, _ := v.(string)
			out = append(out, s)
		}
		return out
	}

	main := byTag["main"]
	if main == nil || main["type"] != "urltest" {
		t.Fatalf("группа main не собралась: %v", main)
	}
	if main["mode"] != configtypes.CoreGroupModeFailover {
		t.Errorf("main: mode = %v, ждали failover", main["mode"])
	}
	if _, has := main["tolerance"]; has {
		t.Errorf("main: tolerance у failover не пишется")
	}
	// Порядок = порядок ссылок; папка раскрыта на своём месте без выключенного.
	// Кольцо main ↔ inner рвётся у первой по списку группы: inner из main
	// выпадает, обратная ссылка остаётся.
	if got, want := members("main"), []string{"solo", "a", "b", "proxy-out", "s2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("main: состав %v, ждали %v", got, want)
	}

	inner := byTag["inner"]
	if inner == nil || inner["mode"] != configtypes.CoreGroupModeFastest || inner["tolerance"] != false {
		t.Errorf("inner: hold пишется как fastest + tolerance:false, получили %v", inner)
	}
	if got, want := members("inner"), []string{"s1", "s2", "main"}; !reflect.DeepEqual(got, want) {
		t.Errorf("inner: состав %v, ждали %v", got, want)
	}

	// Цепочка членом группы; цепочка, идущая через группу, членом не
	// становится (кольцо), но в конфиге остаётся. Ссылка `@urltest_*`
	// подставлена.
	if byTag["via"] == nil || byTag["through"] == nil {
		t.Fatalf("цепочки не собрались: via=%v through=%v", byTag["via"], byTag["through"])
	}
	if got, want := members("inherit"), []string{"solo", "via"}; !reflect.DeepEqual(got, want) {
		t.Errorf("inherit: состав %v, ждали %v", got, want)
	}
	if iv, _ := byTag["inherit"]["interval"].(string); iv == "" || iv[0] == '@' {
		t.Errorf("inherit: interval не подставлен: %v", byTag["inherit"]["interval"])
	}

	// Кольцо с Направлением: main ссылается на proxy-out напрямую, inner —
	// через main. В состав proxy-out не идут обе, и обе названы.
	po := members("proxy-out")
	has := func(list []string, tag string) bool {
		for _, s := range list {
			if s == tag {
				return true
			}
		}
		return false
	}
	if has(po, "main") || has(po, "inner") {
		t.Errorf("proxy-out содержит группу, ведущую обратно в него: %v", po)
	}
	if !has(po, "s1") || !has(po, "solo") {
		t.Errorf("proxy-out потерял законных кандидатов: %v", po)
	}

	if got, want := members("filtered"), []string{"🇳🇱 nl-1", "NL-2", "de-2", "de-1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("filtered: состав %v, ждали %v", got, want)
	}

	lost := map[string]bool{}
	lostText := map[string]string{}
	excluded := map[string]bool{}
	for _, w := range res.EmissionWarnings {
		switch w.Code {
		case codeGroupMemberDropped:
			lost[w.Params["tag"]+"/"+w.Params["member"]] = true
			lostText[w.Params["tag"]+"/"+w.Params["member"]] = w.Text
		case codeGroupCycleThroughDirection:
			excluded[w.Params["group"]] = true
			if w.Params["direction"] != "proxy-out" || w.DirectionTag != "proxy-out" {
				t.Errorf("group_cycle_through_direction: %v (direction %q)", w.Params, w.DirectionTag)
			}
		}
	}
	for _, want := range []string{"main/solo", "main/proxy-out", "main/subscription F1", "main/inner", "inherit/through"} {
		if !lost[want] {
			t.Errorf("нет предупреждения group_member_dropped для %s: %v", want, lost)
		}
	}
	for member, why := range map[string]string{
		"filtered/folder F2 only /(/":   emitLinkFilterInvalidText,
		"filtered/folder F2 except /(/": emitLinkFilterInvalidText,
		"filtered/folder F2 only /^zz/": emitLinkFilterNoMatchText,
	} {
		if !strings.Contains(lostText[member], why) {
			t.Errorf("group_member_dropped для %s: текст %q, ждали причину %q", member, lostText[member], why)
		}
	}
	if len(excluded) != 2 || !excluded["main"] || !excluded["inner"] {
		t.Errorf("group_cycle_through_direction: %v, ждали main и inner", excluded)
	}
}
