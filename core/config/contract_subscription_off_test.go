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
				Hop     json.RawMessage
			}
			Fresh       map[string]any
			Hop         map[string]any
			Enabled     bool
			Warned      bool
			HopInConfig bool `json:"hop_in_config"`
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
			lists := map[string][]any{list: {c.Fresh}}
			if c.Hop != nil {
				c.Hop["tag"], c.Fresh["detour"] = "h", "h"
				hopList := "outbounds"
				if c.Hop["type"] == "tailscale" {
					hopList = "endpoints"
				}
				lists[hopList] = append(lists[hopList], c.Hop)
			}
			doc, _ := json.Marshal(lists)
			got, err := MaterializeSubscriptionBody("01SUBSCRIPTION000000000000", doc, nil, 0)
			if err != nil || len(got.Nodes) == 0 {
				t.Fatalf("fetch: %v, %+v", err, got)
			}
			sub := state.NewSubscriptionSource("S", url)
			folder := state.NewFolderSource("F")
			if c.Saved != nil {
				n := state.Node{Kind: state.SourceKindServer, Tag: "n", Enabled: c.Saved.Enabled, Body: c.Saved.Body}
				sub.Nodes = []state.Node{n}
				if c.Saved.Hop != nil {
					h := state.Node{Kind: state.SourceKindServer, Tag: "n · relay", Enabled: true, Service: true, Body: c.Saved.Hop}
					n.Detour = &state.NodeLink{FolderID: sub.ID, Tag: h.Tag}
					sub.Nodes = []state.Node{n, h}
					h.Origin = &state.Origin{Kind: state.OriginKindSingbox, SubURL: url}
					folder.Nodes = append(folder.Nodes, h)
				}
				n.Origin = &state.Origin{Kind: state.OriginKindSingbox, SubURL: url}
				folder.Nodes = append([]state.Node{n}, folder.Nodes...)
			}
			state.MergeSubscriptionNodes(&sub, &state.SubFetchMaterial{Nodes: got.Nodes}, true)
			state.MergeFolderNodesFromSubscription(&folder, url, &state.SubFetchMaterial{Nodes: got.Nodes}, true)
			for where, src := range map[string]*state.Source{"subscription": &sub, "folder": &folder} {
				if len(src.Nodes) == 0 || src.Nodes[0].Tag != "n" || src.Nodes[0].Enabled != c.Enabled {
					t.Errorf("%s: %+v, want enabled=%v", where, src.Nodes, c.Enabled)
				}
				if off := src.OffByDefault(); off["n"] != c.Warned || len(off) > 1 {
					t.Errorf("%s: off_by_default at %v, want %v", where, off, c.Warned)
				}
				if c.Hop == nil {
					continue
				}
				in := false
				for _, cn := range src.ToProxySourceV4().Canonical.Nodes {
					in = in || cn.Service && cn.Enabled
				}
				if in != c.HopInConfig {
					t.Errorf("%s: hop in the config = %v, want %v", where, in, c.HopInConfig)
				}
			}
		})
	}
}
