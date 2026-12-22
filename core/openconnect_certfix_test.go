package core

import (
	"encoding/json"
	"errors"
	"testing"

	"singbox-launcher/core/state"
)

// Кнопки правки сертификата получают финальный тег работающего ядра: сервер
// папки с префиксом находится по нему, тёзка по сырому тегу — нет.
func TestFindCertFixNodeByFinalTag(t *testing.T) {
	node := func(tag, server string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true,
			Body: json.RawMessage(`{"type":"openconnect","server":"` + server + `"}`)}
	}
	box := func(kind state.SourceKind, id, prefix string, nodes ...state.Node) state.Source {
		return state.Source{Node: state.Node{Kind: kind, Enabled: true}, ID: id,
			TagPolicy: &state.TagPolicy{Prefix: prefix}, Nodes: nodes}
	}
	st := &state.State{Sources: []state.Source{
		box(state.SourceKindSubscription, "S", "S ", node("vpn", "sub")),
		box(state.SourceKindFolder, "F1", "W ", node("vpn", "w")),
		box(state.SourceKindFolder, "F2", "", node("vpn", "plain"), node("S vpn", "own-namesake")),
		box(state.SourceKindFolder, "F3", "{$num} ", node("numbered", "n")),
		{Node: node("root", "root")},
	}}
	for tag, want := range map[string]string{"W vpn": "w", "vpn": "plain", "root": "root"} {
		n, err := findCertFixNode(st, tag)
		if err != nil {
			t.Errorf("%q: %v", tag, err)
			continue
		}
		var body struct{ Server string }
		if err := json.Unmarshal(n.Body, &body); err != nil {
			t.Fatal(err)
		}
		if body.Server != want {
			t.Errorf("%q → сервер %q, нужен %q", tag, body.Server, want)
		}
	}
	// Тег достался узлу подписки: свой сервер с тем же именем ядро назвало иначе.
	if _, err := findCertFixNode(st, "S vpn"); !errors.Is(err, ErrCertFixNodeSubscription) {
		t.Errorf("узел подписки: %v", err)
	}
	if n, err := findCertFixNode(st, "1 numbered"); err != nil || n.Tag != "numbered" {
		t.Errorf("переменная в префиксе: %v, %v", n, err)
	}
	if _, err := findCertFixNode(st, "numbered"); !errors.Is(err, ErrCertFixNodeNotFound) {
		t.Errorf("сырой тег: %v", err)
	}
}

// «X #2» — собственное имя одного сервера и суффикс другого: правка обязана
// лечь на тот, который так назвала сборка.
func TestFindNodeByFinalTagFollowsUniqueSuffix(t *testing.T) {
	node := func(tag, server string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true,
			Body: json.RawMessage(`{"type":"openconnect","server":"` + server + `"}`)}
	}
	off := node("X", "disabled source")
	off.Enabled = false
	st := &state.State{Sources: []state.Source{
		{Node: off},
		{Node: state.Node{Kind: state.SourceKindSubscription, Enabled: true}, ID: "S", Nodes: []state.Node{node("X", "sub")}},
		{Node: node("X", "own X")},
		{Node: node("X #2", "own X #2")},
		{Node: state.Node{Kind: state.SourceKindFolder, Enabled: true}, ID: "F", Nodes: []state.Node{node("fold", "folder")},
			Replace: &state.FolderReplace{Mode: state.FolderReplaceManual, Tag: "fold"}},
	}}
	for tag, want := range map[string]string{"X": "sub", "X #2": "own X", "X #3": "own X #2", "fold #2": "folder", "fold": ""} {
		_, n := findNodeByFinalTag(st, tag)
		var body struct{ Server string }
		if n != nil {
			_ = json.Unmarshal(n.Body, &body)
		}
		if body.Server != want {
			t.Errorf("%q → %q, нужен %q", tag, body.Server, want)
		}
	}
}
