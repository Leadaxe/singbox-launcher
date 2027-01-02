package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
)

func nodeBuildTemplate(t *testing.T) *template.TemplateData {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatal(err)
	}
	return td
}

type nodeBuildCode struct {
	Code   string            `json:"code"`
	Params map[string]string `json:"params"`
}

// buildNodesForCore — импорт sources[] в пустое состояние, запись на диск,
// чтение и полная сборка под ядро core: узлы конфига по тегам и коды отчёта.
func buildNodesForCore(t *testing.T, td *template.TemplateData, core string, sources, directions json.RawMessage) (*state.State, map[string]map[string]interface{}, []nodeBuildCode) {
	t.Helper()
	in := map[string]interface{}{"lx_backup": 4, "sources": sources}
	if len(directions) > 0 {
		in["directions"] = directions
	}
	doc, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	file, _, err := backup.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	s := state.New()
	s.Directions = []config.Direction{{Tag: "proxy-out", Ref: config.RefTemplate}}
	s.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
	res, err := backup.ImportFile(s, file, backup.ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range res.Warnings {
		t.Errorf("import warning: %+v", w)
	}
	return buildStateForCore(t, td, core, s)
}

func buildStateForCore(t *testing.T, td *template.TemplateData, core string, s *state.State) (*state.State, map[string]map[string]interface{}, []nodeBuildCode) {
	t.Helper()
	prevProbe, prevTarget := config.CoreVersionProbe, build.CoreVersionForTarget
	defer func() { config.CoreVersionProbe, build.CoreVersionForTarget = prevProbe, prevTarget }()
	config.CoreVersionProbe = func() string { return core }
	build.CoreVersionForTarget = func(template.TargetSpec) string { return core }

	path := filepath.Join(t.TempDir(), "state.json")
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	s, err := state.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	snap, gen, err := buildSnapshotFromState(s, paths.Layout{Data: paths.DataDir(t.TempDir())}, nil, td)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	out, err := build.Build(stateBuildInputs(s, snap, td, paths.DataDir(t.TempDir())))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var codes []nodeBuildCode
	for _, w := range gen.EmissionWarnings {
		codes = append(codes, nodeBuildCode{w.Code, w.Params})
	}
	for _, c := range gen.CoreSkips {
		codes = append(codes, nodeBuildCode{c.Code, c.Params()})
	}
	for _, w := range out.GraphWarnings {
		codes = append(codes, nodeBuildCode{w.Code, w.Params})
	}
	var cfg struct {
		Outbounds []map[string]interface{} `json:"outbounds"`
		Endpoints []map[string]interface{} `json:"endpoints"`
	}
	if err := json.Unmarshal(config.GateConfigJSONForCore(out.ConfigJSON, core), &cfg); err != nil {
		t.Fatal(err)
	}
	nodes := map[string]map[string]interface{}{}
	for _, e := range append(cfg.Outbounds, cfg.Endpoints...) {
		tag, _ := e["tag"].(string)
		nodes[tag] = e
	}
	return s, nodes, codes
}

// Раннер contract/corpus/node_build: записи sources[] → узлы конфига под ядро
// цели и коды отчёта сборки.
func TestContractCorpusNodeBuild(t *testing.T) {
	cases, _ := filepath.Glob("../contract/corpus/node_build/*.sources.json")
	if len(cases) == 0 {
		t.Fatal("corpus is empty")
	}
	td := nodeBuildTemplate(t)
	read := func(path string, dst interface{}) {
		raw, err := os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(raw, dst)
		}
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	for _, path := range cases {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".sources.json"), func(t *testing.T) {
			var in struct {
				Core    string          `json:"core"`
				Sources json.RawMessage `json:"sources"`

				Directions json.RawMessage `json:"directions"`
			}
			var want struct {
				Nodes   map[string]map[string]interface{} `json:"nodes"`
				LeftOut []string                          `json:"left_out"`
				Report  []nodeBuildCode                   `json:"report"`
			}
			read(path, &in)
			read(strings.Replace(path, ".sources.json", ".expected.json", 1), &want)
			_, nodes, codes := buildNodesForCore(t, td, in.Core, in.Sources, in.Directions)

			for tag, keys := range want.Nodes {
				got := nodes[tag]
				if got == nil {
					t.Errorf("node %q is not in the config", tag)
					continue
				}
				for _, link := range []string{"detour", "handshake_detour", "handshake"} {
					if _, listed := keys[link]; !listed && got[link] != nil {
						t.Errorf("node %q: unexpected %s %v", tag, link, got[link])
					}
				}
				for k, v := range keys {
					if !reflect.DeepEqual(got[k], v) {
						t.Errorf("node %q: %s = %v, want %v", tag, k, got[k], v)
					}
				}
			}
			for _, tag := range want.LeftOut {
				if nodes[tag] != nil {
					t.Errorf("node %q must be left out: %v", tag, nodes[tag])
				}
			}
			var gotCodes, wantCodes []string
			for _, c := range codes {
				gotCodes = append(gotCodes, c.Code)
			}
			for _, w := range want.Report {
				wantCodes = append(wantCodes, w.Code)
				found := false
				for _, c := range codes {
					match := c.Code == w.Code
					for k, v := range w.Params {
						match = match && c.Params[k] == v
					}
					found = found || match
				}
				if !found {
					t.Errorf("no %s %v in the report: %+v", w.Code, w.Params, codes)
				}
			}
			sort.Strings(gotCodes)
			sort.Strings(wantCodes)
			if !reflect.DeepEqual(gotCodes, wantCodes) {
				t.Errorf("codes %v, want %v", gotCodes, wantCodes)
			}
		})
	}
}
