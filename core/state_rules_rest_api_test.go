package core

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
)

// TestStateRulesConvertLinkAndTemplateDNS — готовое правило превращается в свои,
// правила приходят ссылкой, серверы DNS шаблона удаляются и возвращаются: вызов,
// сохранённые настройки, собранный config.json; новое правило проверяется как в
// окне.
func TestStateRulesConvertLinkAndTemplateDNS(t *testing.T) {
	l := newSpec129Launcher(t)
	num := func(n int) *int { return &n }
	s := state.New()
	s.Sources = []state.Source{spec129ServerSource(`{"type":"socks","tag":"srv-1","server":"192.0.2.1","server_port":1080}`)}
	s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
	s.Rules = []state.Rule{
		{Kind: state.RuleKindPreset, Ref: "traffic-processing", Enabled: true, Num: num(0)},
		{Kind: state.RuleKindPreset, Ref: "private-ips", Enabled: true, Num: num(950)},
		{Kind: state.RuleKindInline, Name: "A", Enabled: true, Num: num(1000), Body: json.RawMessage(`{"domain_suffix":["a.example"],"outbound":"proxy-out"}`)},
		{Kind: state.RuleKindPreset, Ref: "ru-inside", Num: num(1115)},
	}
	call := l.debugAPI(t, s)
	configFile := func() (raw string, rules []any) {
		t.Helper()
		data, err := os.ReadFile(l.configPath)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Route struct {
				Rules []any `json:"rules"`
			} `json:"route"`
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			t.Fatal(err)
		}
		return string(data), cfg.Route.Rules
	}
	text := func(v any) string { raw, _ := json.Marshal(v); return string(raw) }

	call(200, "PATCH", "/state/rules/enabled?name=A", `{"enabled":false}`)
	call(200, "PATCH", "/state/rules/enabled?name=A", `{"enabled":true}`)
	brief := call(200, "GET", "/state/rules?brief=1", "")["rules"].([]any)
	for i, want := range []string{
		`{"dns":false,"enabled":true,"goes_to":[],"kind":"preset","num":0,"ref":"traffic-processing"}`,
		`{"dns":false,"enabled":true,"goes_to":["direct-out"],"kind":"preset","num":950,"ref":"private-ips"}`,
		`{"dns":false,"enabled":true,"goes_to":["proxy-out"],"kind":"inline","name":"A","num":1000}`,
		`{"dns":true,"enabled":false,"goes_to":["ru VPN 🇷🇺"],"kind":"preset","num":1115,"ref":"ru-inside"}`,
	} {
		if got := text(brief[i]); got != want {
			t.Errorf("brief %d: %s, want %s", i, got, want)
		}
	}

	// Превращение: предпросмотр ничего не пишет, маршрут остаётся тем же.
	_, routeBefore := configFile()
	stateBefore, _ := os.ReadFile(l.statePath)
	dry := call(200, "POST", "/state/rules/convert?ref=private-ips&dry_run=1", "")
	if after, _ := os.ReadFile(l.statePath); string(after) != string(stateBefore) {
		t.Error("dry_run changed state.json")
	}
	done := call(200, "POST", "/state/rules/convert?ref=private-ips", "")
	if !reflect.DeepEqual(dry["converted"], done["converted"]) {
		t.Errorf("converted: %s, the preview said %s", text(done["converted"]), text(dry["converted"]))
	}
	if _, now := configFile(); !reflect.DeepEqual(now, routeBefore) {
		t.Errorf("the route changed:\n%s\nwas\n%s", text(now), text(routeBefore))
	}
	made := done["converted"].(map[string]any)["rules"].([]any)[0].(map[string]any)
	if got := call(200, "GET", "/state/rule?num=950", "")["rule"]; made["kind"] != "inline" || !reflect.DeepEqual(got, made) {
		t.Errorf("own rule: %s, the answer has %s", text(got), text(made))
	}
	// Выключенный пресет оставляет группу, в которую ведут его правила.
	call(200, "POST", "/state/rules/convert?ref=ru-inside", "")
	if d := call(200, "GET", "/state/directions?tag="+"ru%20VPN%20%F0%9F%87%B7%F0%9F%87%BA", "")["direction"]; d == nil {
		t.Error("the Direction of the converted preset is gone")
	}

	// Правила ссылкой.
	file, err := backup.RulesFileFor([]state.Rule{
		{Kind: state.RuleKindInline, Name: "A", Enabled: true, Body: json.RawMessage(`{"domain_suffix":["link-a.example"],"outbound":"direct-out"}`),
			DNS: &state.RuleDNS{Enabled: true, ServerTag: "linkdns"}},
		{Kind: state.RuleKindInline, Name: "Lost", Enabled: true, Body: json.RawMessage(`{"domain_suffix":["lost.example"],"outbound":"nowhere"}`)},
		{Kind: state.RuleKindPreset, Ref: "games", Enabled: true},
	}, []state.DNSServer{{Kind: state.DNSServerKindUser, Tag: "linkdns", Enabled: true, Body: map[string]interface{}{"type": "udp", "server": "192.0.2.53"}}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	link, err := backup.EncodeRuleLink(file)
	if err != nil {
		t.Fatal(err)
	}
	body := func(plan any, more string) string { return `{"link":"` + link + `","plan":` + text(plan) + more + `}` }
	stateBefore, _ = os.ReadFile(l.statePath)
	plan := call(200, "POST", "/state/rules/import/preview", `{"link":"`+link+`"}`)
	rows := plan["rules"].([]any)
	if text(rows[0].(map[string]any)["added_as"]) != `"A #2"` || !strings.Contains(text(rows[1]), "Direction nowhere does not exist here: set to proxy-out") ||
		!strings.Contains(text(rows[2]), "presets are not transferred") {
		t.Errorf("plan: %s", text(plan))
	}
	call(409, "POST", "/state/rules/import", body("0000", ""))
	call(422, "POST", "/state/rules/import", body(plan["plan"], `,"pick":{"rules":[2]}`))
	call(422, "POST", "/state/rules/import/preview", `{"link":"lxbox://rules/@@"}`)
	call(400, "POST", "/state/rules/import", `{"link":"`+link+`"}`)
	if after, _ := os.ReadFile(l.statePath); string(after) != string(stateBefore) {
		t.Error("a preview or a refusal changed state.json")
	}
	call(200, "POST", "/state/rules/import", body(plan["plan"], ""))
	if r := call(200, "GET", "/state/rule?name=Lost", "")["rule"].(map[string]any); r["enabled"] != false || !strings.Contains(text(r["body"]), "proxy-out") {
		t.Errorf("a rule with a lost target: %s", text(r))
	}
	if raw, _ := configFile(); !strings.Contains(raw, "link-a.example") || !strings.Contains(raw, "192.0.2.53") || strings.Contains(raw, "lost.example") {
		t.Error("config.json does not have the rules of the link")
	}

	// Новое правило проверяется как в окне.
	for _, tc := range []struct{ body, field, want string }{
		{`{"kind":"inline","name":"A","body":{"port":[1],"outbound":"direct-out"}}`, "name", `the name conflicts with the rule "A"`},
		{`{"kind":"inline","name":"N","body":{"outbound":"direct-out"}}`, "body", "add at least one condition"},
		{`{"kind":"inline","name":"N","body":{"port":[1],"outbound":"nowhere"}}`, "body.outbound", `unknown outbound "nowhere"`},
		{`{"kind":"inline","name":"N","body":{"port":[1],"outbound":"direct-out"},"dns":{"enabled":true,"serverTag":"nowhere"}}`, "dns.serverTag", `unknown dns server "nowhere"`},
		{`{"kind":"preset","ref":"games","vars":{"outbound":"nowhere"}}`, "vars.outbound", `vars.outbound: unknown outbound "nowhere"`},
		{`{"kind":"preset","ref":"games","vars":{"speed":"1"}}`, "vars.speed", `preset "games" has no field "speed"`},
	} {
		out := call(422, "POST", "/state/rules", tc.body)
		if msg, _ := out["error"].(string); !strings.HasPrefix(msg, tc.want) || !strings.HasSuffix(msg, "Nothing was changed") || out["field"] != tc.field {
			t.Errorf("POST /state/rules %s: %v", tc.body, out)
		}
	}
	call(200, "POST", "/state/rules", `{"kind":"inline","name":"N","body":{"domain_suffix":["n.example"],"outbound":"direct-out"},"dns":{"enabled":false,"serverTag":"linkdns","blockHttps":true},"resolve":{"strategy":"ipv4_only"}}`)
	if r := text(call(200, "GET", "/state/rule?name=N", "")["rule"]); !strings.Contains(r, `"blockHttps":true`) || !strings.Contains(r, `"strategy":"ipv4_only"`) || !strings.Contains(r, `"serverTag":"linkdns"`) {
		t.Errorf("options of an added rule: %s", r)
	}
	call(200, "POST", "/state/rules", `{"kind":"preset","ref":"games","vars":{"outbound":"proxy-out"}}`)

	// Серверы DNS шаблона.
	tag := ""
	for _, row := range call(200, "GET", "/state/dns/servers", "")["servers"].([]any) {
		srv := row.(map[string]any)
		if srv["kind"] == "template" && srv["required"] == nil && len(srv["used_by"].([]any)) == 0 && tag == "" {
			tag = srv["tag"].(string)
		}
	}
	if tag == "" {
		t.Fatal("no free template server")
	}
	listed := func() any {
		for _, row := range call(200, "GET", "/state/dns/servers/template", "")["servers"].([]any) {
			if row := row.(map[string]any); row["tag"] == tag {
				return row["listed"]
			}
		}
		return nil
	}
	call(200, "PATCH", "/state/dns/servers/enabled?tag="+tag, `{"enabled":true}`)
	inConfig := func(name string) bool { raw, _ := configFile(); return strings.Contains(raw, `"tag": "`+name+`"`) }
	if listed() != true || !inConfig(tag) {
		t.Fatalf("%s: listed %v, in the config %v", tag, listed(), inConfig(tag))
	}
	call(422, "POST", "/state/dns/servers/template", `{"tags":["`+tag+`"]}`)
	call(200, "POST", "/state/dns/servers/template", `{"tags":["`+tag+`"],"copy":true}`)
	if !inConfig(tag + "_2") {
		t.Errorf("no copy %s_2 in the config", tag)
	}
	call(200, "DELETE", "/state/dns/servers?tag="+tag, "")
	call(200, "PATCH", "/state/rules/enabled?name=A", `{"enabled":false}`) // чужая правка его не возвращает
	if listed() != false || inConfig(tag) {
		t.Errorf("%s after the delete: listed %v, in the config %v", tag, listed(), inConfig(tag))
	}
	call(200, "POST", "/state/dns/servers/template", `{"all":true}`)
	if out := call(200, "POST", "/state/dns/servers/template", `{"all":true}`); listed() != true || out["changed"] != false {
		t.Errorf("%s: listed %v, the second time %v", tag, listed(), out)
	}
	call(422, "POST", "/state/dns/servers/template", `{"tags":["nowhere"]}`)
	call(400, "POST", "/state/dns/servers/template", `{}`)

	// Машина.
	const machine = "/remote/machines/router/state"
	call(200, "POST", machine+"/rules/convert?ref=private-ips", "")
	plan = call(200, "POST", machine+"/rules/import/preview", `{"link":"`+link+`"}`)
	call(200, "POST", machine+"/rules/import", body(plan["plan"], `,"pick":{"rules":[0],"dns_servers":[]}`))
	if r := text(call(200, "GET", machine+"/rule?name=A%20%232", "")["rule"]); !strings.Contains(r, "link-a.example") || strings.Contains(r, "linkdns") {
		t.Errorf("machine: %s", r)
	}
	call(200, "DELETE", machine+"/dns/servers?tag="+tag, "")
	call(200, "POST", machine+"/dns/servers/template", `{"tags":["`+tag+`"]}`)
}
