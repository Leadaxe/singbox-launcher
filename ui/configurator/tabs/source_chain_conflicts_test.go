package tabs

import (
	"encoding/json"
	"reflect"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// TestChainFormConflicts — что окно цепочки говорит о составе: сначала то, с чем
// Save откажет, за ним предупреждения в своём порядке. Проверки общие с Debug API.
func TestChainFormConflicts(t *testing.T) {
	test.NewTempApp(t)
	root := func(tag string) corestate.NodeLink { return corestate.NodeLink{Tag: tag} }
	cand := func(tag, kind string, below bool) chainHopCandidate {
		return chainHopCandidate{Link: root(tag), Tag: tag, Kind: kind, Below: below}
	}
	inFolder := chainHopCandidate{Link: corestate.NodeLink{FolderID: "F", Tag: "d"}, Tag: "[F] d", Kind: hopKindNode}
	form := func(tag string, hops ...corestate.NodeLink) *chainForm {
		f := newChainForm(nil, []chainHopCandidate{
			cand("a", hopKindNode, false), cand("b", hopKindNode, false), inFolder,
			cand("inner", hopKindChain, false), cand("later", hopKindChain, true),
		}, map[string]bool{"b": true, "[F] d": true}, nil, "", nil)
		f.tagEntry = widget.NewEntry()
		f.tagEntry.SetText(tag)
		f.originalTag, f.nodesKnown, f.hops = "self", true, hops
		f.referencedBy = map[string][]string{"self": {"outer"}}
		f.graph = func() []map[string]interface{} {
			return []map[string]interface{}{
				{"tag": "x", "type": "socks"}, {"tag": "[F] d", "type": "socks"},
				{"tag": "other", "type": "chain", "outbounds": []interface{}{"x", "[F] d"}},
			}
		}
		return f
	}

	f := form("a", root("b"), root("inner"), root("later"), inFolder.Link, root("gone"))
	blocking := f.blockingProblems()
	if len(blocking) != 1 {
		t.Fatalf("a server taken by another chain does not stop Save: %q", blocking)
	}
	want := append(blocking,
		"A nested chain (inner, later) is only allowed at the first position — move it to the top or remove it.",
		"Chains later are declared below this one in the sources list — a chain may only reference chains above it. Drag them higher, or this chain will not build.",
		"The name “a” is already taken by another node, Direction or chain — two outbounds with one tag cannot coexist, this chain will be dropped at build.",
		"Chain self is used as a position by: outer. After renaming, their position will point nowhere — fix those too.",
		"The first position (b) dials through its own detour — the real path is longer than shown: one more hop precedes it that is not in this list.",
		"Positions [F] d have their own detour — it does not apply inside a chain: a link always dials through the previous position. The path is exactly as shown.",
		"These positions are no longer among the available targets: gone. A chain with such a reference will not reach the config.",
	)
	if got := f.conflicts(); !reflect.DeepEqual(got, want) {
		t.Errorf("conflicts:\n%q\nwant:\n%q", got, want)
	}

	f = form("self", root("inner"), root("a"), root("gone"))
	f.nodesKnown = false
	if got := f.conflicts(); len(got) != 0 {
		t.Errorf("a good chain while the servers are being read: %q", got)
	}
}

// TestChainFromAPIIsChainFromWindow — Debug API пишет ту же запись, что Save окна.
func TestChainFromAPIIsChainFromWindow(t *testing.T) {
	test.NewTempApp(t)
	hops := []corestate.NodeLink{{FolderID: "F", Tag: "d"}, {Tag: "a"}}
	for _, set := range []bool{false, true} {
		f := newChainForm(nil, nil, nil, nil, "", nil)
		f.built = f.Content()
		f.SetTag("C")
		f.Load(nil, hops)
		tag := "C"
		req := stateedit.ChainRequest{Tag: &tag, Hops: &hops}
		if set {
			f.interrupt.SetChecked(true)
			f.rewrite.rows = []rewriteRow{{Type: "vless", Key: "packet_encoding", Value: "null"}, {Type: "vless", Key: "tls", Value: `{"utls":{"fingerprint":"safari"}}`}}
			rewrite := map[string]interface{}{"vless": map[string]interface{}{"packet_encoding": nil, "tls": map[string]interface{}{"utls": map[string]interface{}{"fingerprint": "safari"}}}}
			req.Interrupt, req.Rewrite = &set, &rewrite
		}
		byWindow := corestate.Source{Node: corestate.Node{Kind: corestate.SourceKindChain, Enabled: true, Tag: f.Tag()}}
		applyChainFormToSource(&byWindow, f.Collect(), f.CollectLinks())

		body := json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`)
		folder := corestate.NewFolderSource("Work")
		folder.ID, folder.Nodes = "F", []corestate.Node{{Kind: corestate.SourceKindServer, Tag: "d", Enabled: true, Body: body}}
		st := corestate.New()
		st.Sources = []corestate.Source{corestate.NewServerSource("a", body), folder}
		if _, err := stateedit.AddChain(st, nil, req); err != nil {
			t.Fatal(err)
		}
		byWindow.ID = st.Sources[2].ID
		got, _ := json.Marshal(st.Sources[2])
		want, _ := json.Marshal(byWindow)
		if string(got) != string(want) {
			t.Errorf("record of the API:\n%s\nof the window:\n%s", got, want)
		}
	}
}
