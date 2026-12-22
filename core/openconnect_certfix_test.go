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
		if json.Unmarshal(n.Body, &body); body.Server != want {
			t.Errorf("%q → сервер %q, нужен %q", tag, body.Server, want)
		}
	}
	// Тег достался узлу подписки: свой сервер с тем же именем ядро назвало иначе.
	if _, err := findCertFixNode(st, "S vpn"); !errors.Is(err, ErrCertFixNodeSubscription) {
		t.Errorf("узел подписки: %v", err)
	}
	for _, tag := range []string{"numbered", "1 numbered"} {
		if _, err := findCertFixNode(st, tag); !errors.Is(err, ErrCertFixNodeNotFound) {
			t.Errorf("%q: %v", tag, err)
		}
	}
}
