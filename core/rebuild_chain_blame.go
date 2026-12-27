// File rebuild_chain_blame.go — чей отказ: сервера или цепочки, которая его
// переписывает.
//
// Цепочка собственной копии сервера не держит: ядро до создания узлов меняет
// настройки самого сервера — ставит detour на позицию ниже и накладывает
// `rewrite` цепочки, — а отказ называет по его тегу. Сервер при этом исправен, и
// выключать надо цепочку.
package core

import (
	"encoding/json"
	"errors"

	"singbox-launcher/core/corereject"
)

// chainOver — включённая в конфиг цепочка, которая переписывает узел tag: он
// стоит в ней не первым, сам или в группе. rewrites — она меняет и его настройки,
// а не только detour. "" — такой нет.
func chainOver(cfg []byte, tag string) (chain string, rewrites bool) {
	var doc struct {
		Outbounds []struct {
			Tag       string                     `json:"tag"`
			Type      string                     `json:"type"`
			Outbounds []string                   `json:"outbounds"`
			Rewrite   map[string]json.RawMessage `json:"rewrite"`
		} `json:"outbounds"`
		Endpoints []struct {
			Tag  string `json:"tag"`
			Type string `json:"type"`
		} `json:"endpoints"`
	}
	if json.Unmarshal(cfg, &doc) != nil {
		return "", false
	}
	groups, nodeType := map[string][]string{}, ""
	for _, o := range doc.Outbounds {
		if o.Type == "selector" || o.Type == "urltest" {
			groups[o.Tag] = o.Outbounds
		}
		if o.Tag == tag {
			nodeType = o.Type
		}
	}
	for _, e := range doc.Endpoints {
		if e.Tag == tag {
			nodeType = e.Type
		}
	}
	for _, o := range doc.Outbounds {
		if o.Type != "chain" || o.Tag == tag || len(o.Outbounds) < 2 {
			continue
		}
		seen, queue := map[string]bool{}, append([]string(nil), o.Outbounds[1:]...)
		for len(queue) > 0 {
			next := queue[0]
			queue = queue[1:]
			if next == tag {
				_, rewrites = o.Rewrite[nodeType]
				return o.Tag, rewrites
			}
			if !seen[next] {
				seen[next] = true
				queue = append(queue, groups[next]...)
			}
		}
	}
	return "", false
}

// withoutChain — тот же конфиг, где на месте цепочки стоит direct с её тегом:
// ссылки на неё целы, а её серверы остаются такими, какими их задали.
func withoutChain(cfg []byte, chain string) ([]byte, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(cfg, &doc); err != nil {
		return nil, err
	}
	var list []json.RawMessage
	if err := json.Unmarshal(doc["outbounds"], &list); err != nil {
		return nil, err
	}
	for i, raw := range list {
		var head struct {
			Tag string `json:"tag"`
		}
		if json.Unmarshal(raw, &head) != nil || head.Tag != chain {
			continue
		}
		direct, err := json.Marshal(map[string]string{"type": "direct", "tag": chain})
		if err != nil {
			return nil, err
		}
		list[i] = direct
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return nil, err
	}
	doc["outbounds"] = raw
	return json.Marshal(doc)
}

// blameChain — отказ rej, приписанный тому, кто его вызвал. Узел, которого
// цепочка не касается, виноват сам. Иначе ядро спрашивают о том же конфиге без
// неё: узел снова отвергнут — дело в нём. proven — отказ на cfg дало это же ядро;
// без этого (отказ пришёл от службы) одного detour для обвинения мало.
func blameChain(ask func(cfg []byte) error, cfg []byte, rej corereject.Rejection, tags corereject.TagSet, proven bool) corereject.Rejection {
	chain, rewrites := chainOver(cfg, rej.Tag)
	if chain == "" || !proven && !rewrites {
		return rej
	}
	clean, err := withoutChain(cfg, chain)
	if err != nil {
		return rej
	}
	if err := ask(clean); err != nil {
		var timeout *CoreCheckTimeoutError
		if errors.As(err, &timeout) && !rewrites {
			return rej
		}
		if again, ok := corereject.ParseSent(err.Error(), tags, corereject.SentConfigFromJSON(clean)); ok && again.Tag == rej.Tag {
			return rej
		}
	}
	return corereject.Rejection{Kind: corereject.KindOutbound, Index: -1, Type: "chain", Tag: chain, Text: rej.Tag + ": " + rej.Text}
}
