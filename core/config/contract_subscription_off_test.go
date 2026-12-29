package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"singbox-launcher/core/state"
)

// TestContractCorpusSubscriptionOff — contract/corpus/subscription_off (контракт
// 1.1.298): включён ли узел после обновления подписки и папки, которую она
// наполняет.
func TestContractCorpusSubscriptionOff(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(contractCorpusRelPath, "subscription_off", "subscription_off.json"))
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			Name  string
			Saved *struct {
				Enabled bool
				Body    json.RawMessage
			}
			Fresh   map[string]any
			Enabled bool
		}
	}
	if err := json.Unmarshal(raw, &corpus); err != nil || len(corpus.Cases) == 0 {
		t.Fatalf("corpus: %v", err)
	}
	const url = "https://example.com/sub"
	for _, c := range corpus.Cases {
		t.Run(c.Name, func(t *testing.T) {
			list := "endpoints"
			if c.Fresh["type"] == "trojan" {
				list = "outbounds"
			}
			c.Fresh["tag"] = "n"
			doc, _ := json.Marshal(map[string]any{list: []any{c.Fresh}})
			got, err := MaterializeSubscriptionBody("01SUBSCRIPTION000000000000", doc, nil, 0)
			if err != nil || len(got.Nodes) != 1 {
				t.Fatalf("fetch: %v, %+v", err, got)
			}
			sub := state.NewSubscriptionSource("S", url)
			folder := state.NewFolderSource("F")
			if c.Saved != nil {
				n := state.Node{Kind: state.SourceKindServer, Tag: "n", Enabled: c.Saved.Enabled, Body: c.Saved.Body}
				sub.Nodes = []state.Node{n}
				n.Origin = &state.Origin{Kind: state.OriginKindSingbox, SubURL: url}
				folder.Nodes = []state.Node{n}
			}
			state.MergeSubscriptionNodes(&sub, &state.SubFetchMaterial{Nodes: got.Nodes}, true)
			state.MergeFolderNodesFromSubscription(&folder, url, &state.SubFetchMaterial{Nodes: got.Nodes}, true)
			for where, nodes := range map[string][]state.Node{"subscription": sub.Nodes, "folder": folder.Nodes} {
				if len(nodes) != 1 || nodes[0].Enabled != c.Enabled {
					t.Errorf("%s: %+v, want enabled=%v", where, nodes, c.Enabled)
				}
			}
		})
	}
}
