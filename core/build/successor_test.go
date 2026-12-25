package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/template"
)

// Раннер contract/corpus/successor: новая форма узла под ядро цели и обратный
// ход для ядра, которое её не знает.
func TestContractCorpusSuccessor(t *testing.T) {
	cases, _ := filepath.Glob("../../contract/corpus/successor/*.config.json")
	if len(cases) == 0 {
		t.Fatal("corpus is empty")
	}
	for _, path := range cases {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".config.json"), func(t *testing.T) {
			var in struct {
				Core   string                     `json:"core"`
				Notes  [][3]string                `json:"notes"`
				Config map[string]json.RawMessage `json:"config"`
			}
			readJSONFile(t, path, &in)
			var want interface{}
			readJSONFile(t, strings.Replace(path, ".config.json", ".expected.json", 1), &want)

			native := strings.Contains(string(in.Config["endpoints"]), "masque-client")
			notes := [][3]string{}
			for _, n := range promoteRoot(t, in.Config, in.Core) {
				notes = append(notes, [3]string{n.Tag, n.Path, n.Code})
			}
			if len(notes)+len(in.Notes) > 0 && !reflect.DeepEqual(notes, in.Notes) {
				t.Fatalf("notes %v\nwant  %v", notes, in.Notes)
			}
			if got := plainJSON(t, in.Config); !reflect.DeepEqual(got, want) {
				t.Fatalf("got  %v\nwant %v", got, want)
			}

			if native {
				return // вписанный узел таблицей не выразить — обратный ход не о нём
			}
			nodeflow.DemoteNodes(in.Config, "1.14.10-lx.57")
			if strings.Contains(string(in.Config["endpoints"]), "masque-client") {
				t.Fatalf("core 1.14 still gets the new form: %s", in.Config["endpoints"])
			}
			if nodeflow.CoreAtLeast(in.Core, "1.15.0-lx.1-rc.6") && in.Core != "" {
				promoteRoot(t, in.Config, in.Core)
				got, exp := plainJSON(t, in.Config).(map[string]interface{}), want.(map[string]interface{})
				if !reflect.DeepEqual(got["endpoints"], exp["endpoints"]) || !reflect.DeepEqual(got["lx"], exp["lx"]) {
					t.Fatalf("there and back again: got %v\nwant %v", got, want)
				}
			}
		})
	}
}

// Полная сборка: узел меняет секцию, ссылка на него и фрагментация остаются,
// служба со старым ядром получает старую форму.
func TestBuildConfigSuccessor(t *testing.T) {
	prev := CoreVersionForTarget
	defer func() { CoreVersionForTarget = prev }()
	build := func(version string) string {
		CoreVersionForTarget = func(template.TargetSpec) string { return version }
		res, err := BuildConfig(BuildContext{
			Template: minimalTemplateData(t, `{"outbounds":[{"type":"direct","tag":"direct-out"}],"route":{"final":"vpn"}}`),
			Vars:     map[string]string{"tls_record_fragment": "true"},
			Cache: &ParsedCache{Outbounds: []json.RawMessage{
				json.RawMessage(`{"type":"masque","tag":"w","server":"162.159.198.2","server_port":443,"private_key":"cA==","public_key":"cA==","ip":"172.16.0.2/32","vhttp":"h2","idle_timeout":"5m","tls":{"enabled":true}}`),
				json.RawMessage(`{"type":"masque","tag":"unknown-key","server":"162.159.198.2","server_port":443,"private_key":"cA==","public_key":"cA==","ip":"172.16.0.2/32","new_key":1}`),
				json.RawMessage(`{"type":"selector","tag":"vpn","outbounds":["w"]}`),
			}},
		})
		if err != nil {
			t.Fatalf("core %q: %v", version, err)
		}
		return string(res.ConfigJSON)
	}
	section := func(cfg, key string) string {
		var root map[string]json.RawMessage
		if err := json.Unmarshal([]byte(cfg), &root); err != nil {
			t.Fatalf("%v in %s", err, cfg)
		}
		return string(root[key])
	}
	full := build("1.15.0-lx.1-rc.6")
	if ep := section(full, "endpoints"); !strings.Contains(ep, "masque-client") || !strings.Contains(ep, "record_fragment") {
		t.Errorf("rc.6 endpoints: %s", ep)
	}
	if lx := section(full, "lx"); !strings.Contains(lx, "5m") {
		t.Errorf("rc.6 lx: %s", lx)
	}
	if ob := section(full, "outbounds"); !strings.Contains(ob, `"w"`) || strings.Contains(ob, `"masque"`) || strings.Contains(full, "unknown-key") {
		t.Errorf("rc.6 outbounds: %s", ob)
	}
	for _, v := range []string{"1.14.10-lx.57", "1.15.0-lx.1-rc.5", ""} {
		if cfg := build(v); strings.Contains(cfg, "masque-client") || !strings.Contains(cfg, `"masque"`) {
			t.Errorf("core %q gets the new form: %s", v, cfg)
		}
		back, changed := config.ConfirmConfigForCore([]byte(full), v)
		if !changed || strings.Contains(string(back), "masque-client") {
			t.Errorf("config sent to core %q: changed=%v %s", v, changed, back)
		}
	}
	if gated := string(config.GateConfigJSONForCore([]byte(full), "1.14.10-lx.57")); strings.Contains(gated, "masque-client") {
		t.Errorf("service on 1.14: %s", gated)
	}
}

// Ядро знает только новую форму, а узел ею не выразить: гейт снимает его до
// сборки групп.
func TestNodeCoreRefusalSuccessor(t *testing.T) {
	body := func(extra string) map[string]interface{} {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(`{"type":"masque","server":"162.159.198.2","server_port":443,"private_key":"cA==","public_key":"cA==","ip":"172.16.0.2/32"`+extra+`}`), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	refusal := func(extra, version string) *nodeflow.CoreRefusal {
		return nodeflow.NodeCoreRefusal("masque", body(extra), nodeflow.CoreInfo{Version: version})
	}
	if r := refusal(`,"new_key":1`, "1.15.0-lx.1-rc.9"); r == nil || r.Code != "masque_core_unsupported" {
		t.Errorf("unknown key on rc.9: %+v", r)
	}
	for _, extra := range []string{`,"network_list":["udp"]`, `,"keep_alive_period":"-1s"`, `,"sni":"cover.example"`} {
		if r := refusal(extra, "1.15.0-lx.1-rc.9"); r != nil {
			t.Errorf("%s on rc.9: %+v", extra, r)
		}
	}
	if r := refusal(`,"idle_timeout":"7m"`, "1.15.0-lx.1-rc.9"); r != nil {
		t.Errorf("own idle timeout on rc.9: %+v", r)
	}
	for _, v := range []string{"1.14.10-lx.59", ""} {
		if r := refusal(`,"new_key":1`, v); r != nil {
			t.Errorf("core %q: %+v", v, r)
		}
	}
}

func promoteRoot(t *testing.T, root map[string]json.RawMessage, core string) []nodeflow.SuccessorNote {
	t.Helper()
	var outbounds, endpoints []json.RawMessage
	if err := json.Unmarshal(root["outbounds"], &outbounds); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(root["endpoints"], &endpoints); err != nil {
		t.Fatal(err)
	}
	keep, moved, _, notes := nodeflow.PromoteNodes(root, outbounds, endpoints, core)
	root["outbounds"], _ = json.Marshal(append([]json.RawMessage{}, keep...))
	root["endpoints"], _ = json.Marshal(append(append([]json.RawMessage{}, endpoints...), moved...))
	return notes
}

func readJSONFile(t *testing.T, path string, dst interface{}) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func plainJSON(t *testing.T, v interface{}) interface{} {
	t.Helper()
	enc, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out interface{}
	if err := json.Unmarshal(enc, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
