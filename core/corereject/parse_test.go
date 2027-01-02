package corereject

import "testing"

// TestParseCanonTable — таблица примеров PARSING_PRINCIPLES §9.2 целиком плюс формы, о
// которых норма говорит отдельно: `endpoint`, теги с эмодзи, пробелами,
// двоеточиями и `]`, строка без тега (ядра до lx.7), ошибки не про узел.
//
// Таблица данных, а не форматирования: проверяется РЕШЕНИЕ разбора («назван
// ли узел и какой»), от которого зависит, выключит ли страховка чужой узел.
func TestParseCanonTable(t *testing.T) {
	cases := []struct {
		name string
		line string
		tags []string

		wantOK    bool
		wantKind  Kind
		wantIndex int
		wantType  string
		wantTag   string
		wantText  string
	}{
		{
			name:      "CANON: эмодзи в теге",
			line:      "initialize outbound[3] vless[🇩🇪 Frankfurt]: parse encryption: bad",
			tags:      []string{"🇩🇪 Frankfurt"},
			wantOK:    true,
			wantKind:  KindOutbound,
			wantIndex: 3,
			wantType:  "vless",
			wantTag:   "🇩🇪 Frankfurt",
			wantText:  "parse encryption: bad",
		},
		{
			name: "CANON: `]: ` внутри ТЕГА — побеждает длинный кандидат",
			line: "initialize outbound[0] vless[A]: B]: c",
			// В конфиге есть ровно тег `A]: B`, короткого `A` нет.
			tags:      []string{"A]: B"},
			wantOK:    true,
			wantKind:  KindOutbound,
			wantIndex: 0,
			wantType:  "vless",
			wantTag:   "A]: B",
			wantText:  "c",
		},
		{
			name: "CANON: та же строка, но в конфиге короткий тег",
			line: "initialize outbound[0] vless[A]: B]: c",
			tags: []string{"A"},

			wantOK:    true,
			wantKind:  KindOutbound,
			wantIndex: 0,
			wantType:  "vless",
			wantTag:   "A",
			wantText:  "B]: c",
		},
		{
			name:      "CANON: endpoint, двоеточие в теге",
			line:      "initialize endpoint[1] wireguard[wg: home]: bad key",
			tags:      []string{"wg: home"},
			wantOK:    true,
			wantKind:  KindEndpoint,
			wantIndex: 1,
			wantType:  "wireguard",
			wantTag:   "wg: home",
			wantText:  "bad key",
		},
		{
			name:   "CANON: форма без тега (ядра до lx.7) — узел не назван",
			line:   "initialize outbound[26]: unknown uTLS fingerprint",
			tags:   []string{"any"},
			wantOK: false,
		},
		{
			name:   "CANON: ошибка не про узел — inbound",
			line:   "initialize inbound[0] tun: permission denied",
			tags:   []string{"tun"},
			wantOK: false,
		},
		{
			name:   "не про узел: dns",
			line:   "initialize dns server[2]: unknown scheme",
			tags:   []string{"dns-remote"},
			wantOK: false,
		},
		{
			name:   "не про узел: route",
			line:   "initialize route rule[7]: missing action",
			tags:   []string{"proxy"},
			wantOK: false,
		},
		{
			name:   "тег в строке есть, но в конфиге его нет — не сопоставлен",
			line:   "initialize outbound[4] vmess[Ghost]: bad uuid",
			tags:   []string{"Frankfurt", "Amsterdam"},
			wantOK: false,
		},
		{
			name:      "оба кандидата существуют — побеждает правый (длинный тег)",
			line:      "initialize outbound[0] vless[A]: B]: c",
			tags:      []string{"A", "A]: B"},
			wantOK:    true,
			wantTag:   "A]: B",
			wantText:  "c",
			wantKind:  KindOutbound,
			wantIndex: 0,
			wantType:  "vless",
		},
		{
			name:      "скобка в теге без `]: `",
			line:      "initialize outbound[9] trojan[NL [2]]: parse: nope",
			tags:      []string{"NL [2]"},
			wantOK:    true,
			wantKind:  KindOutbound,
			wantIndex: 9,
			wantType:  "trojan",
			wantTag:   "NL [2]",
			wantText:  "parse: nope",
		},
		{
			name:      "текст-цепочка обёрток через `: `",
			line:      "initialize outbound[12] hysteria2[HK 01]: create service: parse config: bad up_mbps",
			tags:      []string{"HK 01"},
			wantOK:    true,
			wantKind:  KindOutbound,
			wantIndex: 12,
			wantType:  "hysteria2",
			wantTag:   "HK 01",
			wantText:  "create service: parse config: bad up_mbps",
		},
		{
			name:   "мусор вместо индекса",
			line:   "initialize outbound[x] vless[A]: bad",
			tags:   []string{"A"},
			wantOK: false,
		},
		{
			name:   "нет фиксированного префикса",
			line:   "FATAL start service: something else entirely",
			tags:   []string{"A"},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			set := make(map[string]bool, len(tc.tags))
			for _, tag := range tc.tags {
				set[tag] = true
			}
			got, ok := Parse(tc.line, TagsOf(set))
			if ok != tc.wantOK {
				t.Fatalf("Parse(%q) ok=%v, ожидалось %v (получено %+v)", tc.line, ok, tc.wantOK, got)
			}
			if !tc.wantOK {
				return
			}
			if got.Kind != tc.wantKind {
				t.Errorf("Kind = %q, ожидалось %q", got.Kind, tc.wantKind)
			}
			if got.Index != tc.wantIndex {
				t.Errorf("Index = %d, ожидалось %d", got.Index, tc.wantIndex)
			}
			if got.Type != tc.wantType {
				t.Errorf("Type = %q, ожидалось %q", got.Type, tc.wantType)
			}
			if got.Tag != tc.wantTag {
				t.Errorf("Tag = %q, ожидалось %q", got.Tag, tc.wantTag)
			}
			if got.Text != tc.wantText {
				t.Errorf("Text = %q, ожидалось %q", got.Text, tc.wantText)
			}
		})
	}
}

// TestParseMultiline — вывод `check` многострочный: баннер ядра, WARN-строки,
// и нужная строка где-то внутри. Привязки к началу строки нет: ядро
// заворачивает отказ в свою рамку.
func TestParseMultiline(t *testing.T) {
	out := "sing-box version 1.14.0-lx.33\n" +
		"WARN[0000] deprecated: legacy DNS\n" +
		"FATAL[0000] initialize outbound[7] vless[SE Stockholm]: parse encryption: unknown appearance\n"
	got, ok := Parse(out, TagsOf(map[string]bool{"SE Stockholm": true}))
	if !ok {
		t.Fatalf("многострочный вывод: узел не найден")
	}
	if got.Tag != "SE Stockholm" {
		t.Errorf("Tag = %q", got.Tag)
	}
	if got.Text != "parse encryption: unknown appearance" {
		t.Errorf("Text = %q", got.Text)
	}
}

// TestParseEmptyInputs — пустой вход и отсутствующее множество тегов дают
// «узел не назван», а не панику: страховка при этом не действует, и это
// правильный дефолт.
func TestParseEmptyInputs(t *testing.T) {
	if _, ok := Parse("", TagsOf(map[string]bool{"A": true})); ok {
		t.Error("пустой вывод не должен называть узел")
	}
	if _, ok := Parse("initialize outbound[0] vless[A]: bad", nil); ok {
		t.Error("nil TagSet не должен называть узел")
	}
	if _, ok := Parse("initialize outbound[0] vless[A]: bad", TagsOf(nil)); ok {
		t.Error("пустое множество тегов не должно называть узел")
	}
}

// TestParseSentDecodeForm — таблица формы декодирования PARSING_PRINCIPLES
// §9.2 (контракт 1.1.121): индекс → тег по ОТПРАВЛЕННОМУ конфигу, reason без
// префикса `outbounds[i].`, индекс вне массива и ошибки вне outbounds/endpoints
// узла не называют.
func TestParseSentDecodeForm(t *testing.T) {
	outs := make([]string, 13)
	for i := range outs {
		outs[i] = "o" + string(rune('a'+i))
	}
	outs[12] = "🇩🇪 masque"
	sent := SentConfig{Outbounds: outs, Endpoints: []string{"wg: home"}}
	all := map[string]bool{"wg: home": true}
	for _, o := range outs {
		all[o] = true
	}
	cases := []struct {
		name     string
		line     string
		sent     SentConfig
		tags     map[string]bool
		wantOK   bool
		wantKind Kind
		wantTag  string
		wantPath string
		wantText string
	}{
		{
			name: "outbounds + path, обёртки Go и libbox",
			line: `start or reload service: decode config: outbounds[12].network: json: unknown field "network"`,
			sent: sent, tags: all, wantOK: true,
			wantKind: KindOutbound, wantTag: "🇩🇪 masque", wantPath: "network",
			wantText: `network: json: unknown field "network"`,
		},
		{
			name: "endpoints + вложенный путь",
			line: "decode config: endpoints[0].peers[1].public_key: json: cannot unmarshal number into string",
			sent: sent, tags: all, wantOK: true,
			wantKind: KindEndpoint, wantTag: "wg: home", wantPath: "peers[1].public_key",
			wantText: "peers[1].public_key: json: cannot unmarshal number into string",
		},
		{
			name: "ошибка на самой записи, без path",
			line: "decode config: outbounds[3]: unknown outbound type: openconnect",
			sent: sent, tags: all, wantOK: true,
			wantKind: KindOutbound, wantTag: "od",
			wantText: "unknown outbound type: openconnect",
		},
		{
			name: "экранированный ключ с `: ` внутри пути",
			line: `decode config: outbounds[1].["a: b"]: bad`,
			sent: sent, tags: all, wantOK: true,
			wantKind: KindOutbound, wantTag: "ob", wantPath: `["a: b"]`,
			wantText: `["a: b"]: bad`,
		},
		{
			name: "не про узел: route",
			line: "decode config: route.rules[3].outbound: json: cannot unmarshal",
			sent: sent, tags: all,
		},
		{
			name: "индекс вне массива",
			line: "decode config: outbounds[99].foo: json: unknown field",
			sent: SentConfig{Outbounds: []string{"a", "b", "c", "d", "e"}}, tags: map[string]bool{"a": true},
		},
		{
			name: "тег служебной записи — не наш узел",
			line: "decode config: outbounds[0].foo: bad",
			sent: SentConfig{Outbounds: []string{"direct-out"}}, tags: map[string]bool{"x": true},
		},
		{
			name: "форма initialize имеет приоритет",
			line: "initialize outbound[5] vless[oa]: bad",
			sent: sent, tags: all, wantOK: true,
			wantKind: KindOutbound, wantTag: "oa", wantText: "bad",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, ok := ParseSent(tc.line, TagsOf(tc.tags), tc.sent)
			if ok != tc.wantOK {
				t.Fatalf("ok=%v, want %v (%+v)", ok, tc.wantOK, r)
			}
			if !ok {
				return
			}
			if r.Kind != tc.wantKind || r.Tag != tc.wantTag || r.Path != tc.wantPath || r.Text != tc.wantText {
				t.Fatalf("got %+v, want kind=%s tag=%q path=%q text=%q", r, tc.wantKind, tc.wantTag, tc.wantPath, tc.wantText)
			}
		})
	}
	got := SentConfigFromJSON([]byte(`{"outbounds":[{"tag":"x"},{"type":"direct"}],"endpoints":[{"tag":"w"}]}`))
	if len(got.Outbounds) != 2 || got.Outbounds[0] != "x" || got.Outbounds[1] != "" || len(got.Endpoints) != 1 {
		t.Fatalf("SentConfigFromJSON: %+v", got)
	}
}

// TestParseStart — отказ запуска называет узел; ключи из текста ядра в причину не
// попадают, тег с `]: ` внутри и чужой тег разбираются как у Parse.
func TestParseStart(t *testing.T) {
	const dump = "setup wireguard: \nprivate_key=00aa\ni3=<c>\npublic_key=01\nallowed_ip=0.0.0.0/0: IPC error -22: failed to parse I3: unknown tag <c>"
	for _, c := range []struct{ line, tags, tag, text string }{
		{"start service: post-start endpoint: post-start endpoint/wireguard[My ]: AWG]: " + dump, "My ]: AWG", "My ]: AWG", "failed to parse I3: unknown tag <c>"},
		{"start service: start outbound/ssh[a]: address already in use", "a", "a", "address already in use"},
		{"start service: post-start endpoint: post-start endpoint/wireguard[ghost]: " + dump, "a", "", ""},
		{"start service: start inbound/tun[a]: permission denied", "a", "", ""},
		{"initialize outbound[0] vless[start endpoint/wireguard]: bad", "a", "", ""},
	} {
		r, ok := ParseStart(c.line, TagsOf(map[string]bool{c.tags: true}))
		if ok != (c.tag != "") || r.Tag != c.tag || r.Text != c.text {
			t.Errorf("%q: %+v, %v", c.line, r, ok)
		}
	}
}

// TestParseTaggedForm — форма ядра 1.15 без `initialize`: узел назван в начале
// отказа, а похожее внутри чужого тега или текста узла не называет.
func TestParseTaggedForm(t *testing.T) {
	const why = "profile cloudflare requires private_key"
	for _, c := range []struct {
		line      string
		tags      []string
		tag, text string
	}{
		// Дословно `sing-box check` 1.15.0-lx.1-rc.12.
		{"FATAL[0000] endpoint[bad]: x]: " + why, []string{"bad]: x", "good"}, "bad]: x", why},
		{"endpoint[A]: B]: c", []string{"A"}, "A", "B]: c"},
		{"endpoint[A]: B]: c", []string{"A", "A]: B"}, "A]: B", "c"},
		{"start or reload service: endpoint[🇩🇪 WARP]: " + why, []string{"🇩🇪 WARP"}, "🇩🇪 WARP", why},
		{"+0300 2026-12-25 20:00:00 FATAL create service: outbound[a]: bad", []string{"a"}, "a", "bad"},
		{"WARN[0000] endpoint[good]: deprecated\nFATAL[0000] endpoint[warp]: " + why, []string{"good", "warp"}, "warp", why},
		{"endpoint[warp]: handshake_detour goes through the endpoint itself: de -> warp", []string{"warp", "de"}, "warp", "handshake_detour goes through the endpoint itself: de -> warp"},
		{"endpoint[warp]: handshake.detour goes through the endpoint itself: de -> warp", []string{"warp", "de"}, "warp", "handshake.detour goes through the endpoint itself: de -> warp"},
		// Тег, похожий на вид отказа.
		{"FATAL[0000] endpoint[endpoint[a]: b]: " + why, []string{"endpoint[a]: b", "a"}, "endpoint[a]: b", why},
		{"FATAL[0000] endpoint[outbounds[0]: b]: " + why, []string{"outbounds[0]: b", "first"}, "outbounds[0]: b", why},
		{"FATAL[0000] endpoint[initialize outbound[0] vless[first]: b]: " + why, []string{"initialize outbound[0] vless[first]: b", "first"}, "initialize outbound[0] vless[first]: b", why},
		{"FATAL[0000] initialize outbound[0] vless[endpoint[first]: b]: bad", []string{"endpoint[first]: b", "first"}, "endpoint[first]: b", "bad"},
		{"FATAL[0000] initialize outbound[0] vless[ghost]: endpoint[first]: b", []string{"first"}, "", ""},
		{"FATAL[0000] chain x: endpoint[first]: y: at least 2 outbounds required", []string{"first", "x: endpoint[first]: y"}, "", ""},
		{"FATAL[0000] endpoint[ghost]: outbounds[0].x: bad", []string{"first"}, "", ""},
		// Не этот вид.
		{"FATAL[0000] initialize outbound[26]: unknown uTLS fingerprint", []string{"26"}, "", ""},
		{"FATAL[0000] dependency[nope] not found for outbound[first]", []string{"first", "nope"}, "", ""},
		{"FATAL[0000] http_client[first]: outbound not found", []string{"first"}, "", ""},
		{"endpoint[first]", []string{"first"}, "", ""},
	} {
		set := map[string]bool{}
		for _, tag := range c.tags {
			set[tag] = true
		}
		r, ok := ParseSent(c.line, TagsOf(set), SentConfig{Outbounds: []string{"first"}, Endpoints: []string{"first"}})
		if ok != (c.tag != "") || r.Tag != c.tag || r.Text != c.text {
			t.Errorf("%q: %+v, %v", c.line, r, ok)
		}
	}
}
