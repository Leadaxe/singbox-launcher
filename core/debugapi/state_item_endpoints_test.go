package debugapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// fileFacade — fakeFacade над настоящим state.json и настоящим шаблоном: отказ
// команды виден только на файле, в памяти правка до него уже сделана.
type fileFacade struct {
	fakeFacade
	path string
}

func (f *fileFacade) LoadState() (*state.State, error) { return state.Load(f.path) }
func (f *fileFacade) UpdateState(create bool, mutate func(*state.State) error) error {
	return state.Update(f.path, mutate)
}

// TestStateItemEditsTouchOneRecord — выключение и включение каждой вещи меняет
// в state.json ровно её поле, отказ не меняет ничего, а замена занятого
// переводит только ссылки на него (SPEC 223, волна A).
func TestStateItemEditsTouchOneRecord(t *testing.T) {
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	ff := &fileFacade{path: filepath.Join(t.TempDir(), "state.json")}
	ff.templateValue = td
	srv, err := NewServer(ff)
	if err != nil {
		t.Fatal(err)
	}
	api := srv.Handler()

	folder := state.NewFolderSource("Work")
	folder.Nodes = []state.Node{{Kind: state.SourceKindServer, Tag: "f1", Enabled: true, Body: json.RawMessage(`{"type":"socks","server":"5.6.7.8","server_port":1080}`)}}
	sub := state.NewSubscriptionSource("Provider", "https://sub.example/abc")
	sub.Nodes = []state.Node{{Kind: state.SourceKindServer, Tag: "s1", Enabled: true, Body: json.RawMessage(`{"type":"socks","server":"9.9.9.9","server_port":1080}`)}}
	group := state.Source{ID: state.MakeULID(), Node: state.Node{Kind: state.SourceKindAuto, Tag: "grp", Enabled: true,
		Group: &state.AutoGroup{GroupType: "urltest", Members: []state.NodeLink{{Tag: "root"}}}}}
	n1000, n1001 := 1000, 1001
	dnsBody := func(ip string) map[string]interface{} { return map[string]interface{}{"type": "udp", "server": ip} }
	if err := state.UpdateOrCreate(ff.path, func(st *state.State) error {
		st.Sources = []state.Source{
			state.NewServerSource("root", json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`)),
			folder, sub, state.NewChainSource("ch", []state.NodeLink{{Tag: "root"}}), group,
		}
		st.Directions = []configtypes.Direction{
			{Tag: "proxy-out", Ref: configtypes.RefTemplate},
			{Tag: "mine", Type: "selector", AddOutbounds: []string{"direct-out"}},
			{Tag: "other", Type: "selector", AddOutbounds: []string{"mine", "direct-out"}},
		}
		st.Rules = []state.Rule{
			{Kind: state.RuleKindInline, Name: "r1", Enabled: true, Num: &n1000, Body: json.RawMessage(`{"domain_suffix":["a.example"],"outbound":"mine"}`)},
			{Kind: state.RuleKindInline, Name: "r2", Enabled: true, Num: &n1001, Body: json.RawMessage(`{"domain_suffix":["b.example"],"outbound":"proxy-out"}`)},
		}
		st.DNS.Servers = []state.DNSServer{
			{Kind: state.DNSServerKindUser, Tag: "used", Enabled: true, Body: dnsBody("1.1.1.1")},
			{Kind: state.DNSServerKindUser, Tag: "free", Enabled: true, Body: dnsBody("8.8.8.8")},
		}
		st.DNS.Rules = []state.DNSRule{
			{Kind: state.DNSRuleKindUser, Name: "d1", Enabled: true, Body: map[string]interface{}{"domain_suffix": []interface{}{"a.example"}, "server": "used"}},
			{Kind: state.DNSRuleKindUser, Name: "d2", Enabled: true, Body: map[string]interface{}{"domain_suffix": []interface{}{"b.example"}, "server": "used"}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Загрузка доводит заготовку до формы файла (id, вид члена группы), правка
	// досевает каталог DNS. Оба — штатная часть любой записи; сделать до замера.
	if err := state.Update(ff.path, func(st *state.State) error {
		state.ApplyRecordVars(st, srv.recordVarDeclsFor(st))
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	call := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		return rec.Code, out
	}
	file := func() map[string]any {
		t.Helper()
		raw, err := os.ReadFile(ff.path)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		delete(out["meta"].(map[string]any), "updated_at") // время записи
		return out
	}
	mustChange := func(before map[string]any, want ...string) {
		t.Helper()
		if got := jsonDiff("", before, file()); !reflect.DeepEqual(got, want) {
			t.Errorf("changed in state.json: %v, want %v", got, want)
		}
	}
	index := func(list any, key, want string) int {
		t.Helper()
		for i, item := range list.([]any) {
			if item.(map[string]any)[key] == want {
				return i
			}
		}
		t.Fatalf("no %s=%s", key, want)
		return -1
	}
	initial := file()
	dns := initial["dns"].(map[string]any)
	free, used := index(dns["servers"], "tag", "free"), index(dns["servers"], "tag", "used")
	catalog := index(dns["servers"], "tag", "cloudflare_udp") // выключен в шаблоне

	for _, tc := range []struct{ path, field string }{
		{"/state/rules/enabled?name=r1", "/rules/0/enabled"},
		{"/state/servers/enabled?tag=root", "/sources/0/enabled"},
		{"/state/servers/enabled?tag=f1&folder=Work", "/sources/1/nodes/0/enabled"},
		{"/state/servers/enabled?tag=s1&folder=Provider", "/sources/2/nodes/0/enabled"},
		{"/state/folders/enabled?folder=Work", "/sources/1/enabled"},
		{"/state/subscriptions/enabled?subscription=Provider", "/sources/2/enabled"},
		{"/state/chains/enabled?tag=ch", "/sources/3/enabled"},
		{"/state/groups/enabled?tag=grp", "/sources/4/enabled"},
		{"/state/directions/enabled?tag=mine", "/directions/1/disabled"},
		{"/state/dns/servers/enabled?tag=free", fmt.Sprintf("/dns/servers/%d/enabled", free)},
		{"/state/dns/rules/enabled?key=d1", "/dns/rules/0/enabled"},
	} {
		if code, out := call("PATCH", tc.path, `{"enabled":false}`); code != http.StatusOK || out["changed"] != true {
			t.Errorf("off %s: %d %v", tc.path, code, out)
		}
		mustChange(initial, tc.field)
		if code, out := call("PATCH", tc.path, `{"enabled":true}`); code != http.StatusOK || out["changed"] != true {
			t.Errorf("on %s: %d %v", tc.path, code, out)
		}
		mustChange(initial)
	}
	if code, out := call("PATCH", "/state/dns/servers/enabled?tag=cloudflare_udp", `{"enabled":true}`); code != http.StatusOK {
		t.Errorf("catalog DNS server on: %d %v", code, out)
	}
	mustChange(initial, fmt.Sprintf("/dns/servers/%d/enabled", catalog))
	call("PATCH", "/state/dns/servers/enabled?tag=cloudflare_udp", `{"enabled":false}`)

	off := `{"enabled":false}`
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{
		{"PATCH", "/state/directions/enabled?tag=proxy-out", off, 409},
		{"DELETE", "/state/directions?tag=proxy-out", "", 409},
		{"DELETE", "/state/directions?tag=mine&target=nowhere", "", 422},
		{"PATCH", "/state/dns/servers/enabled?tag=used", off, 409},
		{"PATCH", "/state/dns/servers/enabled?tag=used&target=cloudflare_udp", off, 422}, // замена выключена
		{"PATCH", "/state/dns/servers/enabled?tag=local_dns_resolver", off, 409},         // required
		{"DELETE", "/state/dns/servers?tag=used", "", 409},
		{"DELETE", "/state/dns/servers?tag=local_dns_resolver", "", 422},
		{"PATCH", "/state/dns/servers?tag=free", `{"tag":"used","body":{"server":"4.4.4.4"}}`, 422},
		{"PATCH", "/state/dns/rule?key=d1", `{"name":"x","body":{"server":"nowhere"}}`, 422},
		{"POST", "/state/dns/rules/move", `{"rule":"d1","after":"nowhere"}`, 404},
		{"POST", "/state/subscriptions", `{"url":"https://sub.example/abc"}`, 422},
		{"PATCH", "/state/chains/enabled?tag=root", off, 404},
		{"PATCH", "/state/rules/enabled?name=r1", `{}`, 400},
	} {
		if code, out := call(tc.method, tc.path, tc.body); code != tc.code || out["error"] == "" {
			t.Errorf("%s %s: %d %v, want %d", tc.method, tc.path, code, out, tc.code)
		}
		mustChange(initial)
	}

	// Занятый DNS-сервер с заменой: уходят ссылки на него и он сам.
	if code, out := call("PATCH", "/state/dns/servers/enabled?tag=used&target=free", off); code != http.StatusOK {
		t.Fatalf("DNS server off with target: %d %v", code, out)
	}
	mustChange(initial, "/dns/rules/0/body/server", "/dns/rules/1/body/server", fmt.Sprintf("/dns/servers/%d/enabled", used))

	// Удаление Направления: правило переходит на основное, опция другого уходит.
	if code, out := call("DELETE", "/state/directions?tag=mine", ""); code != http.StatusOK {
		t.Fatalf("delete direction: %d %v", code, out)
	}
	after := file()
	if got := after["rules"].([]any)[0].(map[string]any)["body"].(map[string]any)["outbound"]; got != "proxy-out" {
		t.Errorf("rule target after delete: %v, want proxy-out", got)
	}
	dirs := after["directions"].([]any)
	if len(dirs) != 2 || !reflect.DeepEqual(dirs[1].(map[string]any)["addOutbounds"], []any{"direct-out"}) {
		t.Errorf("directions after delete: %v", dirs)
	}
}

// jsonDiff — пути, по которым расходятся два разобранных JSON.
func jsonDiff(path string, a, b any) []string {
	var out []string
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok {
			return []string{path}
		}
		keys := map[string]bool{}
		for k := range av {
			keys[k] = true
		}
		for k := range bv {
			keys[k] = true
		}
		for k := range keys {
			out = append(out, jsonDiff(path+"/"+k, av[k], bv[k])...)
		}
		sort.Strings(out)
		return out
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return []string{path}
		}
		for i := range av {
			out = append(out, jsonDiff(fmt.Sprintf("%s/%d", path, i), av[i], bv[i])...)
		}
		return out
	}
	if !reflect.DeepEqual(a, b) {
		return []string{path}
	}
	return nil
}
