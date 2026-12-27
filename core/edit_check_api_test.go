package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/config"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// fakeCore — ядро теста: отвергает то же и теми же словами, что 1.14.11-lx.61.
type fakeCore struct {
	checks  int
	timeout bool
	// during — что происходит, пока ядро проверяет; один раз.
	during func()
}

func (f *fakeCore) check(_, path string) error {
	f.checks++
	if run := f.during; run != nil {
		f.during = nil
		run()
	}
	if f.timeout {
		return &CoreCheckTimeoutError{After: coreCheckTimeout}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	type object = map[string]any
	var cfg struct {
		DNS struct {
			Servers  []object `json:"servers"`
			Rules    []object `json:"rules"`
			Strategy string   `json:"strategy"`
		} `json:"dns"`
		Inbounds  []object `json:"inbounds"`
		Outbounds []object `json:"outbounds"`
		Route     struct {
			Rules []object `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	fatal := func(format string, args ...any) error {
		return errors.New("WARN[0000] something old is used\nFATAL[0000] " + fmt.Sprintf(format, args...))
	}
	for _, list := range []struct {
		name string
		rows []object
	}{{"dns.servers", cfg.DNS.Servers}, {"dns.rules", cfg.DNS.Rules}, {"outbounds", cfg.Outbounds}, {"route.rules", cfg.Route.Rules}} {
		for i, row := range list.rows {
			for _, key := range []string{"servr", "domian", "domian_suffix", "foo_unknown", "zzz_key"} {
				if _, bad := row[key]; bad {
					return fatal("decode config at %s: %s[%d].%s: json: unknown field %q", path, list.name, i, key, key)
				}
			}
		}
	}
	for i, in := range cfg.Inbounds {
		if in["type"] == "tun" && strings.Contains(fmt.Sprint(in["address"]), "abc") {
			return fatal("decode config at %s: inbounds[%d].address: netip.ParsePrefix(\"abc\"): no '/'", path, i)
		}
	}
	if cfg.DNS.Strategy == "zzz" {
		return fatal("decode config at %s: dns.strategy: unknown domain strategy: zzz", path)
	}
	methods := map[string]string{}
	for _, o := range cfg.Outbounds {
		if o["type"] == "shadowsocks" {
			methods[o["tag"].(string)], _ = o["method"].(string)
		}
	}
	for _, o := range cfg.Outbounds {
		rewrite, _ := o["rewrite"].(object)
		patch, _ := rewrite["shadowsocks"].(object)
		hops, _ := o["outbounds"].([]any)
		for at, hop := range hops {
			tag := hop.(string)
			if _, isSS := methods[tag]; o["type"] != "chain" || at == 0 || !isSS {
				continue
			}
			if port, sent := patch["server_port"]; sent {
				return fatal("create service: chain %s: position %d: %s: decode shadowsocks options: server_port: json: cannot unmarshal %T", o["tag"], at, tag, port)
			}
			if m, sent := patch["method"].(string); sent {
				methods[tag] = m
			}
		}
	}
	for i, o := range cfg.Outbounds {
		tag, _ := o["tag"].(string)
		if methods[tag] == "zzz" {
			return fatal("create service: initialize outbound[%d] shadowsocks[%s]: unknown method: zzz", i, tag)
		}
	}
	return nil
}

type editLab struct {
	*testing.T
	*spec129Launcher
	core *fakeCore
	api  *debugapi.Server
}

func newEditLab(t *testing.T) *editLab {
	t.Helper()
	l := &editLab{T: t, spec129Launcher: newSpec129Launcher(t), core: &fakeCore{}}
	prevRun, prevVer, prevChain := coreCheckRun, config.CoreVersionProbe, config.ChainSupportProbe
	coreCheckRun = l.core.check
	config.CoreVersionProbe = func() string { return "1.14.11-lx.61" }
	config.ChainSupportProbe = nil
	t.Cleanup(func() { coreCheckRun, config.CoreVersionProbe, config.ChainSupportProbe = prevRun, prevVer, prevChain })
	l.ac.FileService.SingboxPath = filepath.Join(t.TempDir(), "sing-box")
	if err := os.WriteFile(l.ac.FileService.SingboxPath, []byte("not a program"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, err := debugapi.NewServer(&debugAPIFacade{ac: l.ac})
	if err != nil {
		t.Fatal(err)
	}
	l.ac.enableDebugAPIGroups(srv)
	l.api = srv
	st := state.New()
	ss := func(tag, method string) state.Source {
		src := state.NewServerSource(tag, json.RawMessage(`{"type":"shadowsocks","server":"192.0.2.7","server_port":8388,"method":"`+method+`","password":"p"}`))
		src.ID = state.MakeULID()
		return src
	}
	st.Sources = []state.Source{ss("n1", "aes-128-gcm"), ss("q-ss", "aes-256-gcm")}
	st.Directions = realCoreDirections()
	num := 1000
	st.Rules = append(state.SeedRequiredRules(nil, template.RuleOrderSpecs(l.td.Presets)), state.Rule{
		Kind: state.RuleKindInline, Name: "Steam", Enabled: true, Num: &num, Body: json.RawMessage(`{"domain_suffix":["steam.example"],"outbound":"proxy-out"}`)})
	if err := st.Save(l.statePath); err != nil {
		t.Fatal(err)
	}
	return l
}

func (l *editLab) call(method, path, body string) (int, map[string]any) {
	l.Helper()
	rec := httptest.NewRecorder()
	l.api.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	out := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		l.Fatalf("%s %s: %v: %s", method, path, err, rec.Body)
	}
	return rec.Code, out
}

func (l *editLab) ok(method, path, body string) map[string]any {
	l.Helper()
	code, out := l.call(method, path, body)
	if code != 200 && code != 201 || out["config_rebuild_error"] != nil {
		l.Fatalf("%s %s %s: %d %v", method, path, body, code, out)
	}
	return out
}

func (l *editLab) file() []byte {
	l.Helper()
	data, err := os.ReadFile(l.statePath)
	if err != nil {
		l.Fatal(err)
	}
	return data
}

func (l *editLab) refused(method, path, body, field string, words ...string) {
	l.Helper()
	was := l.file()
	code, out := l.call(method, path, body)
	text, _ := out["error"].(string)
	if named, _ := out["field"].(string); code != 422 || named != field || !strings.Contains(text, "Nothing was changed") {
		l.Errorf("%s %s %s: %d %v, want 422 on %s", method, path, body, code, out, field)
	}
	for _, w := range words {
		if !strings.Contains(text, w) {
			l.Errorf("%s %s: %q does not say %q", method, path, text, w)
		}
	}
	if strings.Contains(text, "candidate") || strings.Contains(text, "FATAL") {
		l.Errorf("%s %s: the text of the core is not cleaned: %q", method, path, text)
	}
	if !bytes.Equal(was, l.file()) {
		l.Errorf("%s %s %s: the file was written", method, path, body)
	}
	l.Logf("%s %s %s → %d %s", method, path, body, code, text)
}

// TestEditRejectedByCoreIsNotSaved — правка, из-за которой ядро отвергло бы весь
// конфиг, получает 422 со словами ядра, а файл остаётся прежним.
func TestEditRejectedByCoreIsNotSaved(t *testing.T) {
	l := newEditLab(t)
	l.ok("POST", "/state/dns/servers", `{"tag":"brk","body":{"type":"udp","server":"1.1.1.1"}}`)
	key := l.ok("POST", "/state/dns/rules", `{"rule":{"domain":["x"],"server":"brk"}}`)["key"].(string)
	l.ok("POST", "/state/chains", `{"tag":"c9","hops":[{"tag":"n1"},{"tag":"q-ss"}]}`)

	for _, c := range []struct{ name, method, path, body, field, words string }{
		{"dns server added", "POST", "/state/dns/servers", `{"tag":"b2","body":{"type":"udp","servr":"1.1.1.1"}}`, "body", `unknown field "servr"`},
		{"dns server changed", "PATCH", "/state/dns/servers?tag=brk", `{"body":{"servr":"9.9.9.9"}}`, "body", `unknown field "servr"`},
		{"dns rule added", "POST", "/state/dns/rules", `{"rule":{"domian":["x"],"server":"brk"}}`, "rule", `unknown field "domian"`},
		{"dns rule changed", "PATCH", "/state/dns/rule?key=" + key, `{"body":{"domian":["x"]}}`, "body", `unknown field "domian"`},
		{"dns rules replaced", "PATCH", "/state/dns/rules", `{"text":"[{\"domian\":[\"x\"],\"server\":\"brk\"}]"}`, "text", `unknown field "domian"`},
		{"dns replaced", "PATCH", "/state/dns", `{"servers":[{"kind":"user","tag":"b3","enabled":true,"body":{"type":"udp","servr":"1.1.1.1"}}],"rules":[]}`, "dns", `unknown field "servr"`},
		{"rule changed", "PATCH", "/state/rule?name=Steam", `{"body":{"domian_suffix":["a"]}}`, "body", `unknown field "domian_suffix"`},
		{"rule added", "POST", "/state/rules", `{"kind":"inline","name":"R","body":{"domain":["a"],"domian_suffix":["a"],"outbound":"proxy-out"}}`, "body", `unknown field "domian_suffix"`},
		{"rules appended", "PATCH", "/state/rules", `{"mode":"append","rules":[{"kind":"inline","name":"R","enabled":true,"body":{"domain":["a"],"domian_suffix":["a"],"outbound":"proxy-out"}}]}`, "rules", `unknown field "domian_suffix"`},
		{"chain rewrite, a value", "PATCH", "/state/chains?tag=c9", `{"rewrite":{"shadowsocks":{"method":"zzz"}}}`, "rewrite", "unknown method: zzz"},
		{"chain rewrite, a type", "PATCH", "/state/chains?tag=c9", `{"rewrite":{"shadowsocks":{"server_port":"abc"}}}`, "rewrite", "server_port"},
		{"direction added", "POST", "/state/directions", `{"tag":"nd","addOutbounds":["direct-out"],"options":{"zzz_key":1}}`, "", `unknown field "zzz_key"`},
		{"direction changed", "PATCH", "/state/directions?tag=proxy-out", `{"options":{"zzz_key":1}}`, "options", `unknown field "zzz_key"`},
		{"setting", "PATCH", "/state/vars", `{"vars":{"tun_address":"abc"}}`, "vars.tun_address", "ParsePrefix"},
		{"server body", "PATCH", "/state/servers?tag=q-ss", `{"body":{"type":"shadowsocks","server":"192.0.2.7","server_port":8388,"method":"aes-256-gcm","password":"p","foo_unknown":1},"replace_body":true}`, "body", "foo_unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			at := *l
			at.T = t
			at.refused(c.method, c.path, c.body, c.field, c.words)
		})
	}
	st, err := state.Load(l.statePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range st.Sources {
		if !src.Enabled {
			t.Errorf("%s is off: %v", src.Tag, src.Warnings)
		}
	}
	// Отказ ничего не запер: следующая правка доходит до конфига.
	l.ok("PATCH", "/state/vars", `{"vars":{"tun_mtu":"1400"}}`)
	if cfg, _ := os.ReadFile(l.configPath); !strings.Contains(string(cfg), "1400") {
		t.Error("the next edit did not reach the config")
	}
}

// TestEditCheckBlamesOnlyTheEdit — ядро спрашивают один раз на вызов, а правка не
// виновата, если прежний конфиг тоже отвергался, ядра нет или оно не ответило.
func TestEditCheckBlamesOnlyTheEdit(t *testing.T) {
	l := newEditLab(t)
	l.ok("PATCH", "/state/vars", `{"vars":{"tun_mtu":"1400"}}`)
	l.core.checks = 0
	out := l.ok("POST", "/state/dns/servers", `{"tag":"one","body":{"type":"udp","server":"1.1.1.1"}}`)
	if out["config_rebuilt"] != true || l.core.checks != 1 {
		t.Errorf("accepted edit: %d checks, %v", l.core.checks, out)
	}

	// Настройки сохранили, пока ядро проверяло: целы обе правки.
	l.core.during = func() {
		if err := state.Update(l.statePath, func(st *state.State) error {
			st.Sources = append(st.Sources, state.NewFolderSource("made meanwhile"))
			return nil
		}); err != nil {
			t.Error(err)
		}
	}
	l.ok("POST", "/state/dns/servers", `{"tag":"two","body":{"type":"udp","server":"1.1.1.1"}}`)
	if raw := string(l.file()); !strings.Contains(raw, "made meanwhile") || !strings.Contains(raw, `"two"`) {
		t.Error("an edit made during the check is lost")
	}

	bad := `{"tag":"%s","body":{"type":"udp","servr":"1.1.1.1"}}`
	saved := func(when, tag string) {
		t.Helper()
		if code, out := l.call("POST", "/state/dns/servers", fmt.Sprintf(bad, tag)); code != 200 || out["tag"] != tag {
			t.Errorf("%s: %d %v", when, code, out)
		}
	}
	path := l.ac.FileService.SingboxPath
	l.ac.FileService.SingboxPath = ""
	saved("no core", "b1")
	l.ac.FileService.SingboxPath = path
	saved("the previous config was rejected too", "b2")
	_, out = l.call("PATCH", "/state/vars", `{"vars":{"tun_mtu":"1300"}}`)
	if text, _ := out["config_rebuild_error"].(string); !strings.Contains(text, `servr: json: unknown field "servr"`) || strings.Contains(text, "WARN") || strings.Contains(text, "FATAL") {
		t.Errorf("the reason of the build: %q", text)
	}
	l.call("DELETE", "/state/dns/servers?tag=b1", "")
	l.ok("DELETE", "/state/dns/servers?tag=b2", "")
	l.core.timeout = true
	saved("the core does not answer", "b3")
}

// TestChainRewriteCostsTheChain — значение из rewrite ядро отвергает по тегу
// сервера; выключается цепочка с причиной, сервер остаётся. Негодный сам по себе
// сервер выключается, а цепочка — нет.
func TestChainRewriteCostsTheChain(t *testing.T) {
	for _, c := range []struct {
		name, method, rewrite, off string
	}{
		{"bad rewrite", "aes-256-gcm", `{"shadowsocks":{"method":"zzz"}}`, "c9"},
		{"bad type", "aes-256-gcm", `{"shadowsocks":{"server_port":"abc"}}`, "c9"},
		{"bad server", "zzz", `{"shadowsocks":{"multiplex":{"enabled":true}}}`, "q-ss"},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newEditLab(t)
			if err := state.Update(l.statePath, func(st *state.State) error {
				st.Sources[1].Body = json.RawMessage(strings.Replace(string(st.Sources[1].Body), "aes-256-gcm", c.method, 1))
				chain := state.NewChainSource("c9", []state.NodeLink{{Tag: "n1"}, {Tag: "q-ss"}})
				chain.ID, chain.Body = state.MakeULID(), json.RawMessage(`{"type":"chain","rewrite":`+c.rewrite+`}`)
				st.Sources = append(st.Sources, chain)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := l.ac.RebuildConfigIfDirty(true); err != nil {
				t.Fatal(err)
			}
			st, err := state.Load(l.statePath)
			if err != nil {
				t.Fatal(err)
			}
			for i := range st.Sources {
				n := &st.Sources[i].Node
				if n.Enabled == (n.Tag == c.off) {
					t.Errorf("%s: enabled %v, reason %q", n.Tag, n.Enabled, n.CoreRejectedReason())
				}
				if n.Tag == c.off && !strings.Contains(n.CoreRejectedReason(), "q-ss") && !strings.Contains(n.CoreRejectedReason(), "zzz") {
					t.Errorf("%s: reason %q", n.Tag, n.CoreRejectedReason())
				}
			}
		})
	}
}

// TestDNSValuesAndRecordsReadBack — негодные значения DNS отклоняются до записи, а
// прочитанное принимается обратно и файла не меняет.
func TestDNSValuesAndRecordsReadBack(t *testing.T) {
	l := newEditLab(t)
	l.ok("POST", "/state/dns/servers", `{"tag":"own","body":{"type":"udp","server":"1.1.1.1"}}`)
	l.ok("POST", "/state/dns/servers", `{"tag":"asleep","enabled":false,"body":{"type":"udp","server":"1.1.1.2"}}`)
	key := l.ok("POST", "/state/dns/rules", `{"rule":{"domain":["x"],"server":"own"}}`)["key"].(string)
	l.ok("PATCH", "/state/dns/servers/enabled?tag=google_udp", `{"enabled":true}`)

	l.refused("PATCH", "/state/dns/servers?tag=google_udp", `{"vars":{"outbound":"zzz"}}`, "vars.outbound", "zzz", "proxy-out")
	l.refused("PATCH", "/state/dns/servers?tag=google_udp", `{"vars":{"dns_ip":"1.2.3.4"}}`, "vars.dns_ip", "8.8.4.4")
	if out := l.ok("PATCH", "/state/dns/servers?tag=google_udp", `{"vars":{"outbound":"proxy-out","dns_ip":"8.8.4.4"}}`); out["changed"] != true {
		t.Errorf("good vars: %v", out)
	}

	_, section := l.call("GET", "/state/dns", "")
	with := func(key string, value any) string {
		next := map[string]any{}
		for k, v := range section {
			next[k] = v
		}
		next[key] = value
		raw, _ := json.Marshal(next)
		return string(raw)
	}
	l.refused("PATCH", "/state/dns", with("final", "zzz"), "final", `"zzz"`)
	l.refused("PATCH", "/state/dns", with("final", "asleep"), "final", "switched off")
	l.refused("PATCH", "/state/dns", with("default_domain_resolver", "zzz"), "default_domain_resolver", `"zzz"`)
	l.refused("PATCH", "/state/dns", with("strategy", "zzz"), "strategy", "prefer_ipv4")

	same := func(path, body string) {
		t.Helper()
		was := l.file()
		if out := l.ok("PATCH", path, body); out["changed"] != false || !bytes.Equal(was, l.file()) {
			t.Errorf("PATCH %s %s: %v, file the same: %v", path, body, out["changed"], bytes.Equal(was, l.file()))
		}
	}
	same("/state/dns", with("final", section["final"]))
	_, list := l.call("GET", "/state/dns/servers", "")
	for _, row := range list["servers"].([]any) {
		srv := row.(map[string]any)
		raw, _ := json.Marshal(srv["record"])
		same("/state/dns/servers?tag="+srv["tag"].(string), string(raw))
	}
	same("/state/dns/servers?tag=google_udp", `{"enabled":true,"tag":"google_udp"}`)
	_, rule := l.call("GET", "/state/dns/rule?key="+key, "")
	raw, _ := json.Marshal(rule["rule"].(map[string]any)["record"])
	same("/state/dns/rule?key="+key, string(raw))
	l.refused("PATCH", "/state/dns/servers?tag=own", `{"kind":"template"}`, "kind")

	// Прежнее значение, чей сервер пропал, списку не мешает.
	if err := state.Update(l.statePath, func(st *state.State) error {
		st.DNS.Final = "gone"
		for i := range st.Vars {
			if st.Vars[i].Name == "dns_final" {
				st.Vars[i].Value = "gone"
				return nil
			}
		}
		st.Vars = append(st.Vars, state.SettingVar{Name: "dns_final", Value: "gone"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if code, out := l.call("PATCH", "/state/dns", with("final", "gone")); code != 200 {
		t.Errorf("the value that stood before: %d %v", code, out)
	}
	code, out := l.call("DELETE", "/state/dns/servers?tag=quad9_doh&target=own", "")
	if text, _ := out["error"].(string); code != 409 || !strings.Contains(text, `"dns_shield"`) || !strings.Contains(text, "/state/dns/servers/enabled") {
		t.Errorf("a server of a template group: %d %v", code, out)
	}
}

// TestCoreCheckOfSwitchingOnAndAdding — включение записи, миксин и правила ссылкой
// проверяются ядром до записи; из новых и включаемых разом серверов негодный не
// мешает остальным. Удачный вызов спрашивает ядро не чаще, чем одна сборка.
func TestCoreCheckOfSwitchingOnAndAdding(t *testing.T) {
	l := newEditLab(t)
	l.ok("PATCH", "/state/vars", `{"vars":{"tun_mtu":"1400"}}`)

	l.ok("POST", "/state/dns/servers", `{"tag":"asleep","enabled":false,"body":{"type":"udp","servr":"1.1.1.1"}}`)
	l.refused("PATCH", "/state/dns/servers/enabled?tag=asleep", `{"enabled":true}`, "enabled", `unknown field "servr"`)
	l.ok("POST", "/state/rules", `{"kind":"inline","name":"Off","enabled":false,"body":{"domain":["a"],"domian":["a"],"outbound":"proxy-out"}}`)
	l.refused("PATCH", "/state/rules/enabled?name=Off", `{"enabled":true}`, "enabled", `unknown field "domian"`)
	l.refused("POST", "/state/mixins", `{"name":"m","target":"dns","op":"merge","value":{"strategy":"zzz"}}`, "value", "zzz")
	id := l.ok("POST", "/state/mixins", `{"name":"m","target":"dns","op":"merge","value":{"strategy":"prefer_ipv4"}}`)["mixin"].(map[string]any)["id"].(string)
	l.refused("PATCH", "/state/mixins?id="+id, `{"value":{"strategy":"zzz"}}`, "value", "zzz")

	file, err := backup.RulesFileFor([]state.Rule{{Kind: state.RuleKindInline, Name: "By link", Enabled: true,
		Body: json.RawMessage(`{"domain":["a"],"domian":["a"],"outbound":"proxy-out"}`)}}, nil, "test")
	if err != nil {
		t.Fatal(err)
	}
	link, err := backup.EncodeRuleLink(file)
	if err != nil {
		t.Fatal(err)
	}
	_, plan := l.call("POST", "/state/rules/import/preview", fmt.Sprintf(`{"link":%q}`, link))
	if plan["plan"] == nil {
		t.Fatalf("preview: %v", plan)
	}
	l.refused("POST", "/state/rules/import", fmt.Sprintf(`{"link":%q,"plan":%q}`, link, plan["plan"]), "link", `unknown field "domian"`)

	const good = `{"type":"shadowsocks","tag":"g1","server":"192.0.2.8","server_port":1,"method":"aes-128-gcm","password":"p"}`
	const bad = `{"type":"shadowsocks","tag":"b1","server":"192.0.2.9","server_port":1,"method":"aes-128-gcm","password":"p","foo_unknown":1}`
	add := func(list, folder string) map[string]any {
		body, _ := json.Marshal(map[string]string{"input": list, "folder": folder})
		return l.ok("POST", "/state/servers", string(body))
	}
	l.core.checks = 0
	out := add("["+good+","+bad+"]", "")
	added, skipped := fmt.Sprint(out["added"]), fmt.Sprint(out["skipped"])
	if !strings.Contains(added, "g1") || strings.Contains(added, "b1") || !strings.Contains(skipped, "b1") || !strings.Contains(skipped, "foo_unknown") {
		t.Errorf("added %s, skipped %s", added, skipped)
	}
	if out["config_rebuilt"] != true || l.core.checks != 2 { // отказ и чистый круг, как у одной сборки
		t.Errorf("%d checks, %v", l.core.checks, out["config_rebuilt"])
	}
	was := l.file()
	if out := add(bad, ""); out["config_rebuilt"] != false || !strings.Contains(fmt.Sprint(out["skipped"]), "foo_unknown") || !bytes.Equal(was, l.file()) {
		t.Errorf("only a bad one: %v", out)
	}

	if err := state.Update(l.statePath, func(st *state.State) error {
		f := state.NewFolderSource("Work")
		f.ID, f.Enabled = "WORK", false
		for tag, method := range map[string]string{"f-good": "aes-128-gcm", "f-bad": "zzz"} {
			f.Nodes = append(f.Nodes, state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true,
				Body: json.RawMessage(`{"type":"shadowsocks","server":"192.0.2.10","server_port":1,"method":"` + method + `","password":"p"}`)})
		}
		st.Sources = append(st.Sources, f)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	l.core.checks = 0
	out = l.ok("PATCH", "/state/folders/enabled?folder=WORK", `{"enabled":true}`)
	if named := fmt.Sprint(out["core_rejected"]); !strings.Contains(named, "f-bad") || strings.Contains(named, "f-good") || out["config_rebuilt"] != true || l.core.checks != 2 {
		t.Errorf("folder on: %d checks, %v", l.core.checks, out)
	}
	cfg, _ := os.ReadFile(l.configPath)
	if !strings.Contains(string(cfg), `"f-good"`) || strings.Contains(string(cfg), `"f-bad"`) || !strings.Contains(string(cfg), `"g1"`) {
		t.Error("the config does not have the good servers alone")
	}
	l.refused("PATCH", "/state/servers/enabled?tag=f-bad&folder=WORK", `{"enabled":true}`, "enabled", "unknown method: zzz")

	// reject и drop — не выходы: сервер DNS шаблона с ними сборка убирает.
	if err := state.Update(l.statePath, func(st *state.State) error {
		for i := range st.DNS.Servers {
			if srv := &st.DNS.Servers[i]; srv.Tag == "google_udp" || srv.Tag == "cloudflare_udp" {
				srv.Enabled, srv.Vars = true, map[string]string{"outbound": map[string]string{"google_udp": "reject", "cloudflare_udp": "drop"}[srv.Tag]}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := l.ac.RebuildConfigIfDirty(true); err != nil {
		t.Fatal(err)
	}
	cfg, _ = os.ReadFile(l.configPath)
	if s := string(cfg); strings.Contains(s, `"google_udp"`) || strings.Contains(s, `"cloudflare_udp"`) {
		t.Error("a DNS server through reject or drop is in the config: the window may offer them")
	}
}

// TestReasonBeforeWarnings — причина отказа стоит перед предупреждениями ядра.
func TestReasonBeforeWarnings(t *testing.T) {
	const old = "WARN[0000] legacy one is deprecated\nWARN[0000] legacy two is deprecated"
	for in, want := range map[string]string{
		old + "\nFATAL[0000] decode config: bad\nline two": "FATAL[0000] decode config: bad\nline two\n" + old,
		"FATAL[0000] bad": "FATAL[0000] bad",
		"killed":          "killed",
	} {
		if got := reasonFirst(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
