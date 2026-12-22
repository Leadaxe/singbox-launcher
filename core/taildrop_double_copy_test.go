package core

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/state"
)

// Двойное копирование идёт через тот узел, который ядро зовёт этим тегом: у
// второго «ts» в конфиге имя «ts #2».
func TestDoubleCopyTargetsFollowUniqueSuffix(t *testing.T) {
	node := func(tag, peer string) state.Node {
		n := state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true,
			Body: json.RawMessage(`{"type":"tailscale","disable_taildrop":false}`)}
		if peer != "" {
			n.TaildropDoubleCopy = &state.TaildropPeer{PeerID: peer}
		}
		return n
	}
	off := func(tag, peer string) state.Source {
		n := node(tag, peer)
		n.Enabled = false
		return state.Source{Node: n}
	}
	s := &state.State{Sources: []state.Source{
		off("ts", "clash"),
		off("lone", "off"),
		{Node: state.Node{Kind: state.SourceKindSubscription, Enabled: true}, ID: "S", Nodes: []state.Node{node("ts", "")}},
		{Node: node("ts", "second")},
		{Node: state.Node{Kind: state.SourceKindFolder, Enabled: true}, ID: "F", Nodes: []state.Node{node("ts #2", "third")}},
	}}
	got := map[string]string{}
	for _, target := range doubleCopyTargetsOf(s) {
		got[target.Tag] = target.PeerID
	}
	want := map[string]string{"ts #2": "second", "ts #3": "third", "lone": "off"}
	if len(got) != len(want) {
		t.Fatalf("цели %v, нужны %v", got, want)
	}
	for tag, peer := range want {
		if got[tag] != peer {
			t.Errorf("%q → %q, нужен %q", tag, got[tag], peer)
		}
	}
}
