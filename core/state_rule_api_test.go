package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/platform"
)

// debugAPI сохраняет s настройками этого компьютера и машины router и отдаёт
// вызов Debug API над ними.
func (l *spec129Launcher) debugAPI(t *testing.T, s *state.State) func(want int, method, path, body string) map[string]any {
	t.Helper()
	if err := s.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	registry := services.NewRemoteRegistry(l.ac.FileService.Layout.Data)
	if err := os.WriteFile(filepath.Join(l.ac.FileService.Layout.Data.Bin(), "remote-daemons.json"),
		[]byte(`[{"id":"router","name":"router","addr":"192.0.2.9:19091"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(platform.GetWizardStatePathFor(l.ac.FileService.Layout.Data, constants.ConfigTargetRemote, "router")); err != nil {
		t.Fatal(err)
	}
	server, err := debugapi.NewServer(&debugAPIFacade{ac: l.ac})
	if err != nil {
		t.Fatal(err)
	}
	server.EnableRemote(&debugapi.RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: l.ac.FileService.Layout.Data})
	api := localAPI{server: server, handler: server.Handler()}
	return func(want int, method, path, body string) map[string]any {
		t.Helper()
		status, _, raw := api.Call(context.Background(), method, path, []byte(body))
		if status != want {
			t.Fatalf("%s %s %s: %d %s, want %d", method, path, body, status, raw, want)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
}

// TestStateRuleChangeAndMove — одно правило через API: меняется только
// присланное, порядок доходит до config.json, отказ ничего не пишет, а замена
// списка целиком спотыкается только о новую негодную цель.
func TestStateRuleChangeAndMove(t *testing.T) {
	l := newSpec129Launcher(t)
	num := func(n int) *int { return &n }
	preset := func(ref string, n int, on bool) state.Rule {
		r := state.NewPresetRule(ref, nil)
		r.Num, r.Enabled = num(n), on
		return r
	}
	own := func(name string, n int, body string) state.Rule {
		r := state.Rule{Kind: state.RuleKindInline, Name: name, Enabled: true, Num: num(n), Body: json.RawMessage(body)}
		state.NormalizeRuleRecord(&r)
		return r
	}
	const setURL = "https://sets.example/x.srs"
	s := state.New()
	s.Sources = []state.Source{spec129ServerSource(`{"type":"socks","tag":"srv-1","server":"192.0.2.1","server_port":1080}`)}
	s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
	s.Rules = []state.Rule{
		preset("traffic-processing", 0, true), preset("private-ips", 950, true),
		own("A", 1000, `{"domain_suffix":["a.example"],"outbound":"proxy-out"}`),
		own("B", 1001, `{"domain_suffix":["b.example"],"outbound":"direct-out"}`),
		own("D", 1002, `{"domain_suffix":["d.example"],"outbound":"direct-out"}`),
		own("S", 1003, `{"refs":["`+setURL+`"],"outbound":"direct-out"}`),
		own("L", 1004, `{"domain_suffix":["l.example"],"outbound":"gone"}`),
		own("P", 1005, `[{"port":[1],"outbound":"direct-out"},{"port":[2],"outbound":"direct-out"}]`),
		preset("russian", 1120, false),
	}
	call := l.debugAPI(t, s)
	full := func() map[string]any {
		t.Helper()
		out := call(200, "GET", "/state/full", "")
		delete(out, "meta") // время записи
		return out
	}
	ruleIn := func(st map[string]any, key string) map[string]any {
		t.Helper()
		for _, r := range st["rules"].([]any) {
			if r := r.(map[string]any); r["name"] == key || r["ref"] == key {
				return r
			}
		}
		t.Fatalf("no rule %s", key)
		return nil
	}
	// config — место в route.rules первого правила с каждой из строк.
	places := func(marks ...string) []int {
		t.Helper()
		raw, err := os.ReadFile(l.configPath)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Route struct {
				Rules []map[string]any `json:"rules"`
			} `json:"route"`
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		out := make([]int, len(marks))
		for k, mark := range marks {
			out[k] = -1
			for i, r := range cfg.Route.Rules {
				if text, _ := json.Marshal(r); out[k] < 0 && strings.Contains(string(text), mark) {
					out[k] = i
				}
			}
			if out[k] < 0 {
				t.Fatalf("config: no route rule with %s in %v", mark, cfg.Route.Rules)
			}
		}
		return out
	}
	inOrder := func(what string, marks ...string) {
		t.Helper()
		at := places(marks...)
		for i := 1; i < len(at); i++ {
			if at[i-1] >= at[i] {
				t.Errorf("%s: %v stand at %v in route.rules", what, marks, at)
			}
		}
	}
	const sniff, private, a, b = `"action":"sniff"`, `"ip_is_private":true`, "a.example", "b.example"

	// Пересохранение само досевает каталог DNS и записи пресетов; до замера.
	call(200, "PATCH", "/state/rules/enabled?ref=private-ips", `{"enabled":false}`)
	call(200, "PATCH", "/state/rules/enabled?ref=private-ips", `{"enabled":true}`)
	inOrder("start", sniff, private, a, b)

	// Одно поле — одно изменение во всём состоянии и в конфиге.
	change := func(key, selector, body string, want map[string]any, mark string) {
		t.Helper()
		expected := full()
		r := ruleIn(expected, key)
		for name, value := range want {
			if value == nil {
				delete(r, name)
			} else {
				r[name] = value
			}
		}
		if out := call(200, "PATCH", "/state/rule?"+selector, body); out["changed"] != true || out["config_rebuilt"] != true {
			t.Errorf("%s: %v", body, out)
		}
		if got := full(); !reflect.DeepEqual(got, expected) {
			x, _ := json.Marshal(got)
			y, _ := json.Marshal(expected)
			t.Errorf("%s: state\n%s\nwant\n%s", body, x, y)
		}
		if raw, err := os.ReadFile(l.configPath); err != nil || !strings.Contains(string(raw), mark) {
			t.Errorf("%s: no %s in config.json (%v)", body, mark, err)
		}
	}
	suffix := func(d string) []any { return []any{d} }
	change("A", "name=A", `{"body":{"outbound":"direct-out"}}`, map[string]any{"body": map[string]any{"domain_suffix": suffix(a), "outbound": "direct-out"}}, a)
	change("B", "num=1001", `{"body":{"action":"reject"}}`, map[string]any{"body": map[string]any{"domain_suffix": suffix(b), "action": "reject"}}, b)
	change("B", "name=B", `{"body":{"outbound":"direct-out"}}`, map[string]any{"body": map[string]any{"domain_suffix": suffix(b), "outbound": "direct-out"}}, b)
	change("private-ips", "ref=private-ips", `{"vars":{"outbound":"proxy-out"}}`, map[string]any{"vars": map[string]any{"outbound": "proxy-out"}}, "proxy-out")
	if text, _ := json.Marshal(call(200, "GET", "/state/rule?ref=private-ips", "")); !strings.Contains(string(text), `"value":"proxy-out"`) {
		t.Errorf("window fields of private-ips: %s", text)
	}
	change("private-ips", "ref=private-ips", `{"vars":{"outbound":null}}`, map[string]any{"vars": nil}, "ip_is_private")
	change("D", "name=D", `{"dns":{"fixedIps":["192.0.2.77"]}}`, map[string]any{"dns": map[string]any{"enabled": false, "serverTag": "", "fixedIps": []any{"192.0.2.77"}}}, "192.0.2.77")
	change("D", "name=D", `{"dns":null,"resolve":{"strategy":"ipv6_only"}}`, map[string]any{"dns": nil, "resolve": map[string]any{"strategy": "ipv6_only"}}, "ipv6_only")
	change("S", "name=S", `{"srs_mode":"remote","update_interval_hours":24}`, map[string]any{"srs_mode": "remote", "update_interval_hours": 24.0}, setURL)
	change("S", "name=S", `{"srs_mode":null,"update_interval_hours":null,"name":"S2"}`, map[string]any{"srs_mode": nil, "update_interval_hours": nil, "name": "S2"}, a)
	// Прочитанное принимается обратно и ничего не меняет.
	for _, selector := range []string{"name=D", "name=S2", "name=L", "name=P", "ref=private-ips"} {
		record, _ := json.Marshal(call(200, "GET", "/state/rule?"+selector, "")["rule"])
		if out := call(200, "PATCH", "/state/rule?"+selector, string(record)); out["changed"] != false {
			t.Errorf("%s: the same record changed the rule: %v", selector, out)
		}
	}

	// Порядок: за другим правилом, первым и без перемещения.
	if out := call(200, "POST", "/state/rules/move", `{"rule":"A","after":"B"}`); out["changed"] != true {
		t.Errorf("move: %v", out)
	}
	inOrder("A after B", sniff, private, b, a)
	if out := call(200, "POST", "/state/rules/move", `{"rule":"A","after":"B"}`); out["changed"] != false {
		t.Errorf("move to the same place: %v", out)
	}
	first := call(200, "POST", "/state/rules/move", `{"rule":"A","after":null}`)["order"].([]any)
	if first[0].(map[string]any)["ref"] != "traffic-processing" || first[1].(map[string]any)["name"] != "A" {
		t.Errorf("order: %v", first)
	}
	inOrder("A first", sniff, a, private, b)
	// Закреплённое правило двигается, только когда это разрешили, как в окне.
	call(422, "POST", "/state/rules/move", `{"rule":0,"after":"A"}`)
	call(200, "PATCH", "/state/rule?ref=traffic-processing", `{"vars":{"move_enabled":"true"}}`)
	call(200, "POST", "/state/rules/move", `{"rule":"traffic-processing","after":"A"}`)
	inOrder("traffic processing after A", a, sniff, private)
	call(200, "PATCH", "/state/rule?ref=traffic-processing", `{"vars":{"move_enabled":null}}`)
	inOrder("traffic processing is back", sniff, a, private)

	before, err := os.ReadFile(l.statePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status             int
		method, path, body string
		field, want        string
	}{
		{404, "GET", "/state/rule?name=nope", ``, "", "rule: not found"},
		{404, "PATCH", "/state/rule?name=nope", `{"enabled":false}`, "", "rule: not found"},
		{404, "POST", "/state/rules/move", `{"rule":"A","after":"nope"}`, "", "after: rule: not found"},
		{400, "POST", "/state/rules/move", `{"rule":"A"}`, "", "invalid body: after is required"},
		{400, "PATCH", "/state/rule?name=A", `{"outbound":"proxy-out"}`, "", `invalid body: json: unknown field "outbound"`},
		{400, "PATCH", "/state/rule?name=A", `{"dns":{"server":"x"}}`, "", `invalid body: dns: json: unknown field "server"`},
		{422, "PATCH", "/state/rule?name=A", `{"body":{"outbound":"nowhere"}}`, "body.outbound", `unknown outbound "nowhere"; known: `},
		{422, "PATCH", "/state/rule?name=A", `{"body":{"domain_suffix":null}}`, "body", "add at least one condition"},
		{422, "PATCH", "/state/rule?name=A", `{"body":{"outbound":null}}`, "body", "body must carry outbound or action"},
		{422, "PATCH", "/state/rule?name=A", `{"body":{"refs":["/no/such.srs"]}}`, "body.refs", "body.refs: rule-set file not found"},
		{422, "PATCH", "/state/rule?name=A", `{"name":"B"}`, "name", `the name conflicts with the rule "B"`},
		{422, "PATCH", "/state/rule?name=A", `{"num":5}`, "num", "num of a rule is not changed here: move the rule"},
		{422, "PATCH", "/state/rule?name=A", `{"srs_mode":"remote"}`, "srs_mode", "the rule has no rule sets"},
		{422, "PATCH", "/state/rule?name=A", `{"dns":{"enabled":true,"serverTag":"nowhere"}}`, "dns.serverTag", `unknown dns server "nowhere"`},
		{422, "PATCH", "/state/rule?name=A", `{"dns":{"fixedIps":["x"]}}`, "dns.fixedIps[0]", `dns.fixedIps[0]: "x" is not an IPv4 or IPv6 address`},
		{422, "PATCH", "/state/rule?name=P", `{"body":{"outbound":"proxy-out"}}`, "body", "the rule holds 2 parts"},
		{422, "PATCH", "/state/rule?ref=private-ips", `{"body":{"port":[1]}}`, "body", `"private-ips" is a ready rule of the template`},
		{422, "PATCH", "/state/rule?ref=private-ips", `{"vars":{"geoip":"true"}}`, "vars.geoip", `preset "private-ips" has no field "geoip"; it has: outbound`},
		{422, "PATCH", "/state/rule?ref=private-ips", `{"vars":{"outbound":"nowhere"}}`, "vars.outbound", `vars.outbound: unknown outbound "nowhere"`},
		{422, "PATCH", "/state/rule?ref=russian", `{"vars":{"dns_ip":"1.1.1.1"}}`, "vars.dns_ip", "vars.dns_ip must be one of 77.88.8.8"},
		{422, "PATCH", "/state/rule?ref=russian", `{"vars":{"use_dns_override":"false","dns_ip":"77.88.8.1"}}`, "vars.dns_ip", "vars.dns_ip does not work now: it depends on use_dns_override"},
		{422, "PATCH", "/state/rule?ref=traffic-processing", `{"enabled":false}`, "selector", `preset "traffic-processing" is a fixed head`},
		{422, "POST", "/state/rules/move", `{"rule":"traffic-processing","after":"B"}`, "rule", `"traffic-processing" is fixed at the head of the list: allow moving it first`},
		{422, "PATCH", "/state/rules", `{"mode":"append","rules":[{"kind":"inline","name":"N","body":{"port":[1],"outbound":"gone"}}]}`, "rules[0].body.outbound", `rules[0] "N": unknown outbound "gone"`},
	} {
		out := call(tc.status, tc.method, tc.path, tc.body)
		field, _ := out["field"].(string)
		if msg, _ := out["error"].(string); !strings.HasPrefix(msg, tc.want) || field != tc.field {
			t.Errorf("%s %s %s: field %q, %q; want %q, %q", tc.method, tc.path, tc.body, field, msg, tc.field, tc.want)
		}
	}

	// Весь список: прочитанный возвращается вместе с давно пропавшей целью, а
	// новая негодная — отказ.
	list, _ := json.Marshal(call(200, "GET", "/state/rules", "")["rules"])
	broken := strings.Replace(string(list), `"outbound":"direct-out"`, `"outbound":"gone"`, 1)
	if out := call(422, "PATCH", "/state/rules", `{"mode":"replace","rules":`+broken+`}`); !strings.HasSuffix(out["field"].(string), "outbound") {
		t.Errorf("a new lost target: %v", out)
	}
	if after, err := os.ReadFile(l.statePath); err != nil || string(after) != string(before) {
		t.Errorf("state.json changed by a refused edit (%v)", err)
	}
	same := full()
	call(200, "PATCH", "/state/rules", `{"mode":"replace","rules":`+string(list)+`}`)
	if got := full(); !reflect.DeepEqual(got, same) {
		t.Error("the list sent back as it was read changed the state")
	}

	// Машина: тот же путь, свой файл.
	const machine = "/remote/machines/router/state"
	call(200, "PATCH", machine+"/rule?name=A", `{"body":{"outbound":"direct-out"}}`)
	if out := call(200, "POST", machine+"/rules/move", `{"rule":"A","after":"B"}`); out["changed"] != true || out["config_rebuilt"] != false {
		t.Errorf("machine: %v", out)
	}
	rules := call(200, "GET", machine+"/rules", "")
	if at := ruleIn(rules, "A"); at["body"].(map[string]any)["outbound"] != "direct-out" || at["num"].(float64) <= ruleIn(rules, "B")["num"].(float64) {
		t.Errorf("machine rules: %v", rules)
	}
	if got := full(); !reflect.DeepEqual(got, same) {
		t.Error("a change on the machine reached this computer")
	}
}
