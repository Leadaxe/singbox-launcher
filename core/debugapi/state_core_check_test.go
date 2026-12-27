package debugapi_test

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/mixin"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/ui/configurator/business"
)

// TestEveryStateChangeIsShownToTheCore — каждая изменяющая команда /state этого
// компьютера показывает правку ядру до записи: его отказ — 422, файл прежний. Новой
// команде нужен здесь пример запроса либо строка в coreCheckExempt с причиной.
func TestEveryStateChangeIsShownToTheCore(t *testing.T) {
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	f := &editFacade{data: t.TempDir()}
	f.path, f.td = filepath.Join(t.TempDir(), "state.json"), td
	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableStateEdits(func() debugapi.StateEdits {
		return debugapi.StateEdits{Container: business.PatchContainerInState, FinalTargets: business.FinalTargetsInState}
	})
	srv.EnableStateCopies(func() debugapi.StateCopies {
		return debugapi.StateCopies{Server: business.DuplicateNodeInState, Folder: business.DuplicateFolderInState, ServerTo: business.CopyNodeInState,
			Rename: business.RenameNodeInState, Move: business.MoveNodeInState, Extract: business.ExtractFolderInState, Fill: business.FillFolderInState}
	})
	asked := 0
	srv.EnableEditCheck(func(func() (*state.State, error), *state.State, func(state.NodeLink) bool) debugapi.EditVerdict {
		asked++
		return debugapi.EditVerdict{Refusal: &debugapi.EditRefusal{Reason: "the core said no"}}
	})

	off := func(n state.Node) state.Node { n.Enabled = false; return n }
	if err := state.UpdateOrCreate(f.path, func(st *state.State) error {
		folder := func(id string, on bool, nodes ...state.Node) state.Source {
			src := state.NewFolderSource(id)
			src.ID, src.Enabled, src.Nodes = id, on, nodes
			return src
		}
		sub := state.NewSubscriptionSource("Sub", "https://sub.example/a")
		sub.ID, sub.Enabled, sub.Nodes = "SUB", false, []state.Node{editServer("s1")}
		chain := state.NewChainSource("C", []state.NodeLink{{Tag: "a"}, {Tag: "b"}})
		chainOff := state.NewChainSource("C-off", []state.NodeLink{{Tag: "a"}, {Tag: "d"}})
		chainOff.Node = off(chainOff.Node)
		chainOff.ID, chain.ID = "C2", "C1"
		oc := editServer("oc")
		oc.Body = json.RawMessage(`{"type":"openconnect","server":"vpn.example","server_port":443,"username":"u","password":"p","tls":{"enabled":true}}`)
		st.Sources = []state.Source{{Node: editServer("a"), ID: "A"}, {Node: editServer("b"), ID: "B"}, {Node: off(editServer("c")), ID: "CC"}, {Node: oc, ID: "OC"}, {Node: editServer("d"), ID: "D"}, {Node: editServer("e"), ID: "E"},
			folder("F", true, editServer("f1")), folder("F-off", false, editServer("f2")), sub, chain, chainOff}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}, {Tag: "mine", Type: "selector", AddOutbounds: []string{"direct-out"}},
			{Tag: "mine-off", Type: "selector", AddOutbounds: []string{"direct-out"}, Disabled: true}}
		rule := editRule("r-off", "direct-out", 1001)
		rule.Enabled = false
		num := 900
		st.Rules = append(state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets)), editRule("r", "direct-out", 1000), rule,
			state.Rule{Kind: state.RuleKindPreset, Ref: "local-lan-domains", Enabled: true, Num: &num})
		st.DNS.Servers = []state.DNSServer{{Kind: state.DNSServerKindUser, Tag: "own", Enabled: true, Body: map[string]interface{}{"type": "udp", "server": "1.1.1.1"}},
			{Kind: state.DNSServerKindUser, Tag: "own-off", Body: map[string]interface{}{"type": "udp", "server": "1.1.1.1"}}}
		st.DNS.Rules = []state.DNSRule{{Kind: state.DNSRuleKindUser, Name: "d", Enabled: true, Body: map[string]interface{}{"domain": "x", "server": "own"}},
			{Kind: state.DNSRuleKindUser, Name: "d-off", Body: map[string]interface{}{"domain": "y", "server": "own"}}}
		st.Mixins = []mixin.Mixin{{ID: "M", Name: "m", Enabled: true, Target: "dns", Op: "merge", Value: json.RawMessage(`{"strategy":"prefer_ipv4"}`)}}
		decls := template.RecordVarDeclsFor(td, nil, template.TargetSpec{})
		_ = stateedit.NewDNSEditor(st, td, decls) // серверы шаблона
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	send := func(method, target, body string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(method, target, strings.NewReader(body)))
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if err := state.Update(f.path, func(st *state.State) error { // свой сервер шаблона удалён: есть что вернуть
		kept := st.DNS.Servers[:0]
		for _, s := range st.DNS.Servers {
			if s.Tag != "quad9_doh" {
				kept = append(kept, s)
			}
		}
		st.DNS.Servers = kept
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	file, err := backup.RulesFileFor([]state.Rule{editRule("by-link", "direct-out", 1)}, nil, "test")
	if err != nil {
		t.Fatal(err)
	}
	link, err := backup.EncodeRuleLink(file)
	if err != nil {
		t.Fatal(err)
	}
	_, plan := send("POST", "/state/rules/import/preview", `{"link":"`+link+`"}`)
	planID, _ := plan["plan"].(string)

	const on, newRule = `{"enabled":true}`, `{"kind":"inline","name":"n","enabled":true,"body":{"domain":["n.example"],"outbound":"direct-out"}}`
	samples := map[string][2]string{ // запрос и тело
		"PATCH /state/rules":                 {"", `{"mode":"append","rules":[` + newRule + `]}`},
		"POST /state/rules":                  {"", newRule},
		"PATCH /state/rule":                  {"name=r", `{"body":{"domain":["z.example"]}}`},
		"PATCH /state/rules/enabled":         {"name=r-off", on},
		"POST /state/rules/convert":          {"ref=local-lan-domains", ``},
		"POST /state/rules/import":           {"", `{"link":"` + link + `","plan":"` + planID + `"}`},
		"PATCH /state/dns":                   {"", `{"servers":[],"rules":[]}`},
		"POST /state/dns/servers":            {"", `{"tag":"x","body":{"type":"udp","server":"1.1.1.1"}}`},
		"PATCH /state/dns/servers":           {"tag=own", `{"body":{"server":"9.9.9.9"}}`},
		"PATCH /state/dns/servers/enabled":   {"tag=own-off", on},
		"POST /state/dns/servers/template":   {"", `{"tags":["quad9_doh"]}`},
		"PATCH /state/dns/rules":             {"", `{"text":""}`},
		"POST /state/dns/rules":              {"", `{"rule":{"domain":["q"],"server":"own"}}`},
		"PATCH /state/dns/rule":              {"key=d", `{"body":{"domain":["q"]}}`},
		"PATCH /state/dns/rules/enabled":     {"key=d-off", on},
		"POST /state/servers":                {"", `{"input":"trojan://p@t.example:443#T"}`},
		"PATCH /state/servers":               {"tag=a", `{"body":{"server_port":1}}`},
		"PATCH /state/servers/enabled":       {"tag=c", on},
		"PATCH /state/servers/certificate":   {"tag=oc", `{"insecure":true}`},
		"POST /state/servers/copy":           {"tag=a", `{"to":"F"}`},
		"POST /state/servers/move":           {"tag=a", `{"to":"F"}`},
		"POST /state/folders":                {"", `{"name":"N"}`},
		"PATCH /state/folders":               {"folder=F", `{"tag_prefix":"P "}`},
		"PATCH /state/folders/enabled":       {"folder=F-off", on},
		"POST /state/folders/fill":           {"folder=F", `{"subscription":"SUB"}`},
		"POST /state/folders/copy":           {"folder=F", `{}`},
		"POST /state/subscriptions":          {"", `{"url":"https://sub.example/b"}`},
		"PATCH /state/subscriptions":         {"subscription=SUB", `{"tag_prefix":"P "}`},
		"PATCH /state/subscriptions/enabled": {"subscription=SUB", on},
		"POST /state/chains":                 {"", `{"tag":"D","hops":[{"tag":"a"},{"tag":"e"}]}`},
		"PATCH /state/chains":                {"tag=C", `{"rewrite":{"socks":{"version":"4"}}}`},
		"PATCH /state/chains/enabled":        {"tag=C-off", on},
		"POST /state/groups":                 {"", `{"tag":"G","members":[{"type":"node","tag":"a"}]}`},
		"PATCH /state/groups":                {"tag=G0", `{"tag":"G1"}`},
		"PATCH /state/groups/enabled":        {"tag=G0", on},
		"POST /state/directions":             {"", `{"tag":"nd","options":{"zzz_key":1}}`},
		"PATCH /state/directions":            {"tag=mine", `{"options":{"zzz_key":1}}`},
		"PATCH /state/directions/enabled":    {"tag=mine-off", on},
		"POST /state/directions/restore":     {"", `{}`},
		"PATCH /state/route":                 {"", `{"final":"direct-out"}`},
		"PATCH /state/vars":                  {"", `{"vars":{"tun_address":"abc"}}`},
		"POST /state/mixins":                 {"", `{"target":"dns","op":"merge","value":{}}`},
		"PATCH /state/mixins":                {"id=M", `{"value":{"strategy":"ipv4_only"}}`},
	}
	// Группа заводится командой: у неё своя запись участников.
	srv.EnableEditCheck(nil)
	if code, out := send("POST", "/state/groups", `{"tag":"G0","enabled":false,"members":[{"type":"node","tag":"a"}]}`); code != 200 {
		t.Fatalf("group: %d %v", code, out)
	}
	srv.EnableEditCheck(func(func() (*state.State, error), *state.State, func(state.NodeLink) bool) debugapi.EditVerdict {
		asked++
		return debugapi.EditVerdict{Refusal: &debugapi.EditRefusal{Reason: "the core said no"}}
	})

	routes := map[string]bool{}
	for _, r := range srv.HelpRoutes() {
		key := r.Method + " " + r.Path
		routes[key] = true
		if r.Method == "GET" || r.Method == "DELETE" || !strings.HasPrefix(r.Path, "/state") {
			continue
		}
		sample, has := samples[key]
		switch exempt := debugapi.CoreCheckExempt[key] != ""; {
		case exempt && has:
			t.Errorf("%s: both exempt and with a sample", key)
			continue
		case exempt:
			continue
		case !has:
			t.Errorf("%s: a new changing call: add a sample request here, or a line with the reason to coreCheckExempt", key)
			continue
		}
		was, _ := os.ReadFile(f.path)
		asked = 0
		target := r.Path
		if q, err := url.ParseQuery(sample[0]); err == nil && len(q) > 0 {
			target += "?" + q.Encode()
		}
		code, out := send(r.Method, target, sample[1])
		now, _ := os.ReadFile(f.path)
		if text, _ := out["error"].(string); code != 422 || asked != 1 || !strings.Contains(text, "the core said no") || string(was) != string(now) {
			t.Errorf("%s: %d %v; the core was asked %d time(s), the file is the same: %v", key, code, out, asked, string(was) == string(now))
		}
	}
	for key := range debugapi.CoreCheckExempt {
		if !routes[key] {
			t.Errorf("coreCheckExempt names %s, there is no such call", key)
		}
	}
	// Выключение не спрашивает: негодную запись выключить можно всегда.
	asked = 0
	if code, out := send("PATCH", "/state/rules/enabled?name=r", `{"enabled":false}`); code != 200 || asked != 0 {
		t.Errorf("switching off: %d %v, the core was asked %d time(s)", code, out, asked)
	}
	if code, out := send("PATCH", "/state/rules/enabled?name=r&dry_run=1", on); code != 200 || asked != 0 {
		t.Errorf("dry run: %d %v, the core was asked %d time(s)", code, out, asked)
	}
}

// TestRuleListJudgesNewRules — PATCH /state/rules: новое правило проверяется, как у
// POST, а то, что уже стояло, — нет, каким бы оно ни было.
func TestRuleListJudgesNewRules(t *testing.T) {
	b := newEditBench(t, func(st *state.State) {
		bare := editRule("bare", "direct-out", 1001)
		bare.Body = json.RawMessage(`{"outbound":"direct-out"}`)
		st.Rules = []state.Rule{editRule("r", "direct-out", 1000), bare}
	})
	field := func(mode, rules, want string) {
		t.Helper()
		was, _ := os.ReadFile(b.f.path)
		out := b.call(422, "PATCH", "/state/rules", `{"mode":"`+mode+`","rules":[`+rules+`]}`)
		if now, _ := os.ReadFile(b.f.path); out["field"] != want || string(was) != string(now) {
			t.Errorf("%s %s: %v", mode, rules, out)
		}
	}
	rule := func(name, body string) string {
		return `{"kind":"inline","name":"` + name + `","enabled":true,"body":` + body + `}`
	}
	const good, none = `{"domain":["a"],"outbound":"direct-out"}`, `{"outbound":"direct-out"}`
	field("append", rule("n", none), "rules[0].body")
	field("append", rule("n", good)+","+rule("r", good), "rules[1].name")
	raw, _ := json.Marshal(b.call(200, "GET", "/state/rules", "")["rules"])
	old := strings.TrimSuffix(strings.TrimPrefix(string(raw), "["), "]")
	b.call(200, "PATCH", "/state/rules", `{"mode":"replace","rules":[`+old+`]}`)
	count := strings.Count(old, `"kind"`)
	field("replace", old+","+rule("r", good), "rules["+string(rune('0'+count))+"].name")
	b.call(200, "PATCH", "/state/rules", `{"mode":"replace","rules":[`+old+","+rule("n", good)+`]}`)
}
