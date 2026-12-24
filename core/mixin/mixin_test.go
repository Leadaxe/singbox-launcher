package mixin

import (
	"encoding/json"
	"strings"
	"testing"
)

const testConfig = `{
  "log": {"level": "info"},
  "dns": {"servers": [{"tag": "g", "type": "udp"}]},
  "inbounds": [{"type": "tun", "tag": "tun-in"}],
  "outbounds": [
    // node name
    {"tag": "A 1", "type": "vless", "port": 443, "tls": {"enabled": true, "utls": {"enabled": true}}},
    {"tag": "B", "type": "vless", "tls": {"enabled": false}},
    {"tag": "direct-out", "type": "direct"}
  ],
  "endpoints": [{"tag": "wg", "type": "wireguard"}],
  "route": {"rules": [
    {"action": "sniff", "inbound": ["tun-in", "x"]},
    {"rule_set": ["Ads", "T"], "action": "reject"},
    {"action": "hijack-dns"},
    {"rule_set": "Ads", "outbound": "B"}
  ]}
}`

func mx(target, op, value string) Mixin {
	return Mixin{ID: "1", Name: "m", Enabled: true, Target: target, Op: op, Value: json.RawMessage(value)}
}

// Правила общие с L×Box: действия × число совпадений, цель, отказы.
func TestMixinActions(t *testing.T) {
	for _, tc := range []struct {
		m Mixin
		// path — что проверить после; want — его JSON. reason — ожидаемый отказ.
		path, want, reason string
	}{
		{mx("inbounds", OpAppend, `[{"tag":"a"},{"tag":"b"}]`), "inbounds[2].tag", `"b"`, ""},
		{mx("inbounds", OpPrepend, `{"tag":"a"}`), "inbounds[0].tag", `"a"`, ""},
		{mx("route.rules[rule_set=Ads]", OpBefore, `{"n":1}`), "route.rules[1]", `{"n":1}`, ""},
		{mx("route.rules[rule_set=Ads]", OpAfter, `{"n":1}`), "route.rules[4]", `{"n":1}`, ""},
		{mx("outbounds[type=vless]", OpMerge, `{"tls":{"alpn":["h2"]}}`), "outbounds[1].tls", `{"enabled":false,"alpn":["h2"]}`, ""},
		{mx("outbounds[tag=A 1]", OpRemove, `["port","tls.utls","none"]`), "outbounds[0]", `{"tag":"A 1","type":"vless","tls":{"enabled":true}}`, ""},
		{mx("route.rules[rule_set=Ads]", OpRemove, `true`), "route.rules[1].action", `"hijack-dns"`, ""},
		{mx("outbounds[tls.enabled=true,port=443.0]", OpSet, `{"tag":"Z"}`), "outbounds.0", `{"tag":"Z"}`, ""},
		{mx("log.level", OpSet, `"warn"`), "log", `{"level":"warn"}`, ""},
		{mx("", OpMerge, `{"services":[]}`), "services", `[]`, ""},
		{mx("log.none", OpSet, `1`), "", "", "no match"},
		{mx("outbounds[99999999999999999999]", OpSet, `1`), "", "", "syntax: index is too large"},
		{mx("outbounds[type=vless]", OpAppend, `1`), "", "", "needs a single list"},
		{mx("inbounds", OpBefore, `{}`), "", "", "not a list element"},
		{mx("log.level", OpMerge, `{}`), "", "", "not an object"},
		{mx("log", OpMerge, `[]`), "", "", "merge needs an object value"},
		{mx("", OpSet, `1`), "", "", "the root can only be set to an object"},
		{mx("", OpRemove, `true`), "", "", "cannot remove the root"},
		{mx("log", OpRemove, `5`), "", "", "remove expects true or a list of keys"},
		{mx("a[", OpSet, `1`), "", "", `syntax: "]" expected`},
		{mx("$.log", OpSet, `1`), "", "", `syntax: paths starting with "$" are reserved (JSONPath)`},
		{mx("outbounds", OpAppend, `{"tag":"wg"}`), "", "", `duplicate tag "wg" in endpoints`},
	} {
		c, err := ParseConfig([]byte(testConfig))
		if err != nil {
			t.Fatal(err)
		}
		name := tc.m.Op + " " + tc.m.Target
		preview := c.PreviewMixin(tc.m)
		issues := c.Apply([]Mixin{tc.m})
		if tc.reason != "" {
			if len(issues) != 1 || issues[0].Reason != tc.reason || preview.Issue == nil || preview.Issue.Reason != tc.reason {
				t.Errorf("%s: issues %+v, preview %+v; want %q", name, issues, preview.Issue, tc.reason)
			}
			continue
		}
		if len(issues) > 0 || preview.Issue != nil || preview.Fragment == nil {
			t.Errorf("%s: issues %+v, preview %+v", name, issues, preview)
			continue
		}
		p, _ := ParsePath(tc.path)
		got := p.resolve(c.root)
		if len(got) != 1 || string(compact(got[0].value)) != tc.want {
			t.Errorf("%s: %s = %+v, want %s", name, tc.path, got, tc.want)
		}
	}
}

func TestMixinOrderTagsAndPreviewRows(t *testing.T) {
	list := []Mixin{
		mx("outbounds", OpAppend, `{"tag":"new","type":"socks"}`),
		mx("nowhere", OpSet, `1`),
		mx("outbounds[tag=new]", OpMerge, `{"server":"h"}`),
		mx("outbounds[tag=B]", OpMerge, `{"tcp_fast_open":true}`),
	}
	res, err := ApplyText([]byte(testConfig), list)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Issues) != 1 || res.Issues[0].Text() != `Mixin "m": nowhere: no match` {
		t.Fatalf("issues: %+v", res.Issues)
	}
	if len(res.ChangedTags) != 2 || !res.ChangedTags["new"] || !res.ChangedTags["B"] || !res.Tags["wg"] {
		t.Fatalf("changed %v, tags %v", res.ChangedTags, res.Tags)
	}
	if !strings.Contains(string(res.JSON), `"server": "h"`) || !strings.HasPrefix(string(res.JSON), "{\n  \"log\"") {
		t.Fatalf("json: %s", res.JSON)
	}
	c, _ := ParseConfig([]byte(testConfig))
	markers := func(m Mixin) string {
		out := ""
		for _, r := range c.PreviewMixin(m).Fragment.Rows {
			out += r.Marker
		}
		return out
	}
	for want, m := range map[string]Mixin{
		" -  ":   mx("route.rules[1]", OpRemove, "true"),
		"  ++  ": mx("route.rules[action=hijack-dns]", OpBefore, `[1,2]`),
		"~~ ":    mx("outbounds[type=vless]", OpMerge, `{"x":1}`),
		"~":      mx("log.level", OpSet, `"warn"`),
	} {
		if got := markers(m); got != want {
			t.Errorf("%s %s: rows %q, want %q", m.Op, m.Target, got, want)
		}
	}
}

func TestMixinSuggestAndValue(t *testing.T) {
	c, _ := ParseConfig([]byte(testConfig))
	for text, want := range map[string]string{
		"lo":                          "log",
		"log":                         "log|log.",
		"route.rules[act":             "action=",
		"route.rules[action=h":        "hijack-dns",
		"route.rules[action=reject,r": "rule_set=",
		"outbounds[tag=A":             "A 1",
		"outbounds[tls.e":             "enabled=",
		"outbounds[0]":                ".",
	} {
		if got := strings.Join(c.Suggest(text, len(text)).Items, "|"); !strings.HasPrefix(got, want) {
			t.Errorf("%q: %q, want prefix %q", text, got, want)
		}
	}
	v, err := ParseValue("{\"a\": \"x,]//\", // c\n \"b\": [1,2,],}")
	if err != nil || string(v) != `{"a":"x,]//","b":[1,2]}` {
		t.Errorf("value: %s, %v", v, err)
	}
	var m Mixin
	if json.Unmarshal([]byte(`{"target":"log","op":"set","name":5}`), &m) != nil || !m.Enabled || string(m.Value) != "null" {
		t.Errorf("tolerant read: %+v", m)
	}
}
