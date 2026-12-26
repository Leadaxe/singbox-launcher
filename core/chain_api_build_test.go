package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

// builtOutbounds — outbound'ы config.json, собранного из сохранённого состояния.
func builtOutbounds(t *testing.T, st *state.State, td *template.TemplateData) map[string]string {
	t.Helper()
	out, _ := buildState(t, st, td)
	return out
}

func buildState(t *testing.T, st *state.State, td *template.TemplateData) (map[string]string, []build.GraphWarning) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := st.Save(path); err != nil {
		t.Fatal(err)
	}
	st, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
	snap, _, err := buildSnapshotFromState(st, layout, nil, td)
	if err != nil {
		t.Fatal(err)
	}
	res, err := build.Build(stateBuildInputs(st, snap, td, layout.Data))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(res.ConfigJSON, &cfg); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, o := range cfg.Outbounds {
		raw, _ := json.Marshal(o)
		tag, _ := o["tag"].(string)
		out[tag] = string(raw)
	}
	return out, res.GraphWarnings
}

// chainState — серверы n1…n4 в корне и w в папке, основное Направление.
func chainState(t *testing.T) (*state.State, *template.TemplateData) {
	t.Helper()
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.10-lx.60" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })
	raw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatal(err)
	}
	st := state.New()
	st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
	st.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
	body := json.RawMessage(`{"type":"vless","server":"a.example.com","server_port":443,"uuid":"11111111-2222-4333-8444-555555555555"}`)
	for _, tag := range []string{"n1", "n2", "n3", "n4"} {
		st.Sources = append(st.Sources, state.NewServerSource(tag, body))
	}
	work := state.NewFolderSource("Work")
	work.ID, work.TagPolicy = "WORK", &state.TagPolicy{Prefix: "[W] "}
	work.Nodes = []state.Node{{Kind: state.SourceKindServer, Tag: "w", Enabled: true, Body: body}}
	st.Sources = append(st.Sources, work)
	return st, td
}

// TestNestedChainReachesConfig — цепочка первой позицией другой цепочки, как её
// предлагает окно, попадает в конфиг.
func TestNestedChainReachesConfig(t *testing.T) {
	st, td := chainState(t)
	st.Sources = append(st.Sources,
		state.NewChainSource("inner", []state.NodeLink{{Tag: "n1"}, {Tag: "n2"}}),
		state.NewChainSource("outer", []state.NodeLink{{Tag: "inner"}, {Tag: "n3"}}))
	built := builtOutbounds(t, st, td)
	if want := `{"outbounds":["inner","n3"],"tag":"outer","type":"chain"}`; built["outer"] != want {
		t.Errorf("outer chain in the config: %q, want %s", built["outer"], want)
	}
}

// TestChainWithBrokenRewriteIsLeftOut — rewrite из импорта или из JSON, где под типом
// сервера не объект: ядро отвергло бы весь конфиг, поэтому цепочка снимается с
// причиной. Тип, которого в цепочке нет, ей не мешает.
func TestChainWithBrokenRewriteIsLeftOut(t *testing.T) {
	st, td := chainState(t)
	chain := func(tag, rewrite, first, second string) state.Source {
		src := state.NewChainSource(tag, []state.NodeLink{{Tag: first}, {Tag: second}})
		src.Body = json.RawMessage(`{"type":"chain","rewrite":` + rewrite + `}`)
		return src
	}
	st.Sources = append(st.Sources, chain("bad", `{"vless":"x"}`, "n1", "n2"), chain("other", `{"trojan":"x"}`, "n1", "n3"))
	built, report := buildState(t, st, td)
	if built["bad"] != "" || built["other"] == "" || built["n2"] == "" {
		t.Errorf("bad %q, other %q, n2 %q", built["bad"], built["other"], built["n2"])
	}
	raw, _ := json.Marshal(report)
	if s := string(raw); !strings.Contains(s, `"chain_invalid"`) || !strings.Contains(s, "rewrite.vless must be an object") {
		t.Errorf("the build does not say why: %s", s)
	}
}

// TestChainFromAPIReachesConfig — цепочка, созданная и изменённая Debug API,
// собирается в config.json такой, как её задали.
func TestChainFromAPIReachesConfig(t *testing.T) {
	st, td := chainState(t)
	tag, on := "C", true
	hops := []state.NodeLink{{FolderID: "WORK", Tag: "w"}, {Tag: "n1"}, {Tag: "n2"}}
	rewrite := map[string]interface{}{"vless": map[string]interface{}{"packet_encoding": nil}}
	if _, err := stateedit.AddChain(st, td, stateedit.ChainRequest{Tag: &tag, Hops: &hops, Interrupt: &on, Rewrite: &rewrite}); err != nil {
		t.Fatal(err)
	}
	const want = `{"interrupt_exist_connections":true,"outbounds":["[W] w","n1","n2"],"rewrite":{"vless":{"packet_encoding":null}},"tag":"C","type":"chain"}`
	if got := builtOutbounds(t, st, td)["C"]; got != want {
		t.Errorf("new chain in the config:\n%s\nwant:\n%s", got, want)
	}

	tag, on = "D", false
	hops, rewrite = []state.NodeLink{{Tag: "n2"}, {FolderID: "WORK", Tag: "w"}}, nil
	if _, _, err := stateedit.PatchChain(st, td, "C", "", stateedit.ChainRequest{Tag: &tag, Hops: &hops, Interrupt: &on, Rewrite: &rewrite}); err != nil {
		t.Fatal(err)
	}
	built := builtOutbounds(t, st, td)
	if want := `{"outbounds":["n2","[W] w"],"tag":"D","type":"chain"}`; built["D"] != want || built["C"] != "" {
		t.Errorf("changed chain in the config:\n%s\nwant:\n%s\nthe old name: %q", built["D"], want, built["C"])
	}
}
