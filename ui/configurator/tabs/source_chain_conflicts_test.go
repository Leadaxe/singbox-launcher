package tabs

import (
	"reflect"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	corestate "singbox-launcher/core/state"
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
