package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"singbox-launcher/core/state"
)

// TestContractCorpusOwnOnly — contract/corpus/own_only (контракт 1.1.296): поля
// своего сервера у узла подписки снимают загрузка, чтение состояния и сборка.
func TestContractCorpusOwnOnly(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(contractCorpusRelPath, "own_only", "own_only.json"))
	if err != nil {
		t.Fatal(err)
	}
	type warning struct{ Code, Path string }
	var corpus struct {
		Cases []struct {
			Name             string
			FromSubscription bool `json:"from_subscription"`
			Body             json.RawMessage
			Expect           struct {
				Body     json.RawMessage
				Warnings []warning
			}
		}
	}
	if err := json.Unmarshal(raw, &corpus); err != nil || len(corpus.Cases) == 0 {
		t.Fatalf("corpus: %v", err)
	}
	for _, c := range corpus.Cases {
		t.Run(c.Name, func(t *testing.T) {
			check := func(where string, body json.RawMessage) {
				t.Helper()
				if !bodiesEquivalent(body, c.Expect.Body) {
					t.Errorf("%s: %s\nwant %s", where, body, c.Expect.Body)
				}
			}
			codes := func(where string, in []state.NodeWarning) {
				t.Helper()
				got := []warning{}
				for _, w := range in {
					if w.Code == "field_own_server_only" {
						got = append(got, warning{w.Code, w.Path})
					}
				}
				if !reflect.DeepEqual(got, c.Expect.Warnings) {
					t.Errorf("%s: codes %v, want %v", where, got, c.Expect.Warnings)
				}
			}
			// «Собрать заново» берёт исходный текст: снятое не возвращается и у копии.
			rebuilt := func(where string, n *state.Node) {
				t.Helper()
				if n.Origin == nil || n.Origin.Raw == "" {
					t.Fatalf("%s: no source text", where)
				}
				copied := *n
				copied.Origin = &state.Origin{Kind: n.Origin.Kind, Raw: n.Origin.Raw}
				mat, err := MaterializeServerNode(copied.Origin.Raw, nil)
				if err != nil {
					t.Fatalf("%s: rebuild: %v", where, err)
				}
				check(where+", rebuilt", mat.Body)
			}
			var head struct{ Type string }
			_ = json.Unmarshal(c.Body, &head)
			list := "endpoints"
			if head.Type == "trojan" {
				list = "outbounds"
			}
			if c.FromSubscription {
				var tagged map[string]any
				_ = json.Unmarshal(c.Body, &tagged)
				tagged["tag"] = "n"
				doc, _ := json.Marshal(map[string]any{list: []any{tagged}})
				got, err := MaterializeSubscriptionBody("01SUBSCRIPTION000000000000", doc, nil, 0)
				if err != nil || len(got.Nodes) != 1 {
					t.Fatalf("fetch: %v, %+v", err, got)
				}
				check("fetch", got.Nodes[0].Body)
				rebuilt("fetch", &got.Nodes[0])
				codes("fetch", got.Nodes[0].Warnings)
			}
			// Сохранённое прежней версией: в подписке и в папке, которую она наполняет.
			node := state.Node{Kind: state.SourceKindServer, Tag: "n", Enabled: true, Body: c.Body, Warnings: []state.NodeWarning{{Code: "type_invalid", Path: "mtu"}}}
			places := map[string]state.Source{
				"root":   {Node: node},
				"folder": {Node: state.Node{Kind: state.SourceKindFolder, Enabled: true}, Nodes: []state.Node{node}},
			}
			if c.FromSubscription {
				linked := node
				linked.Origin = &state.Origin{Kind: state.OriginKindSingbox, Raw: string(c.Body), SubURL: "https://example.com/sub"}
				places = map[string]state.Source{
					"subscription": {Node: state.Node{Kind: state.SourceKindSubscription, Enabled: true}, Nodes: []state.Node{node}},
					"folder":       {Node: state.Node{Kind: state.SourceKindFolder, Enabled: true}, Nodes: []state.Node{linked}},
					"document": {Node: state.Node{Kind: state.SourceKindSubscription, Enabled: true}, Nodes: []state.Node{func() state.Node {
						d := linked
						d.Origin = &state.Origin{Kind: state.OriginKindSingbox, Raw: "// a note\n{\"" + list + "\": [" + string(c.Body) + "]}"}
						return d
					}()}},
				}
			}
			for name, src := range places {
				src.ID, src.Label = "01SOURCE000000000000000000", "s"
				s := state.New()
				s.Sources = append(s.Sources, src)
				if built := src.ToProxySourceV4().Canonical; built == nil || len(built.Nodes) != 1 {
					t.Fatalf("%s: nothing to build", name)
				} else {
					check("build from "+name, built.Nodes[0].Body)
				}
				path := filepath.Join(t.TempDir(), "state.json")
				if err := s.Save(path); err != nil {
					t.Fatal(err)
				}
				loaded, err := state.Load(path)
				if err != nil || len(loaded.Sources) != 1 {
					t.Fatalf("%s: load: %v", name, err)
				}
				n := &loaded.Sources[0].Node
				if len(loaded.Sources[0].Nodes) > 0 {
					n = &loaded.Sources[0].Nodes[0]
				}
				check("load from "+name, n.Body)
				codes("load from "+name, n.Warnings)
				if n.Origin != nil {
					rebuilt("load from "+name, n)
				}
			}
		})
	}
}
