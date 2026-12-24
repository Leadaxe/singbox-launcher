package core

import (
	"encoding/json"
	"strings"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
)

// Узел WARP с handshake_detour из бэкапа L×Box (контракт 1.1.261): ссылка живёт в
// состоянии и в экспорте, а без помощника узла в конфиге нет — со своей страной
// он не включается ни на старом ядре, ни при выключенном или удалённом помощнике.
func TestHandshakeDetourFromBackupToConfig(t *testing.T) {
	const old, fresh = "1.14.10-lx.60", "1.15.0-lx.1-rc.10"
	const warp = `{"type":"masque","server":"162.159.198.2","server_port":443,"private_key":"cHJpdmF0ZS1rZXk=","public_key":"cHVibGljLWtleQ==","ip":"172.16.0.2/32","profile":"cloudflare","vhttp":"h3"}`
	sources := json.RawMessage(`[
		{"kind":"folder","id":"01FLDHANDSHAKE000000000000","name":"DE","enabled":true,"tag_policy":{"prefix":"[W] "},"nodes":[
			{"kind":"server","tag":"de-1","enabled":true,"body":{"type":"trojan","server":"example-1.com","server_port":443,"password":"testpass123"}}]},
		{"kind":"server","tag":"warp","enabled":true,"body":` + warp + `,"handshake_detour":{"folder_id":"01FLDHANDSHAKE000000000000","tag":"de-1"}},
		{"kind":"server","tag":"nl","enabled":true,"body":{"type":"trojan","server":"example-2.com","server_port":443,"password":"testpass123"}}]`)
	td := nodeBuildTemplate(t)

	s, nodes, codes := buildNodesForCore(t, td, old, sources, nil)
	if nodes["warp"] != nil || nodes["[W] de-1"] == nil || len(codes) != 1 || codes[0].Code != "handshake_detour_core_unsupported" {
		t.Fatalf("core 1.14: warp=%v codes=%+v", nodes["warp"], codes)
	}
	link := func(s *state.State) *state.NodeLink {
		for i := range s.Sources {
			if s.Sources[i].Tag == "warp" {
				return s.Sources[i].HandshakeDetour
			}
		}
		return nil
	}
	want := state.NodeLink{FolderID: "01FLDHANDSHAKE000000000000", Tag: "de-1"}
	if l := link(s); l == nil || l.FolderID != want.FolderID || l.Tag != want.Tag {
		t.Fatalf("state link = %+v", l)
	}
	doc, _, err := backup.Export10(s, backup.ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(doc)
	if !strings.Contains(string(raw), `"handshake_detour":{"folder_id":"01FLDHANDSHAKE000000000000","tag":"de-1"}`) {
		t.Errorf("export lost the link: %s", raw)
	}

	// Повторный импорт своего же файла копий не плодит.
	again, _, err := backup.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backup.ImportFile(s, again, backup.ImportOptions{}); err != nil || len(s.Sources) != 3 || len(s.Sources[0].Nodes) != 1 {
		t.Fatalf("second import: %v, %d sources", err, len(s.Sources))
	}

	_, nodes, codes = buildStateForCore(t, td, fresh, s)
	if n := nodes["warp"]; n == nil || n["type"] != "masque-client" || n["handshake_detour"] != "[W] de-1" || len(codes) != 0 {
		t.Fatalf("core rc.10: warp=%v codes=%+v", n, codes)
	}
	// Ссылка masque:// тега чужого списка не несёт; обратный ход в старую форму
	// ключ не теряет — конфиг не превращается в прямой выход.
	uri, err := config.ShareProxyURIForOutboundTagFromRoot(map[string]interface{}{"outbounds": []interface{}{}, "endpoints": []interface{}{nodes["warp"]}}, "warp")
	if err != nil || !strings.HasPrefix(uri, "masque://") || strings.Contains(uri, "de-1") || strings.Contains(uri, "handshake") {
		t.Errorf("share link %q, %v", uri, err)
	}
	if back, ok := nodeflow.DemoteNode(nodes["warp"]); !ok || back["handshake_detour"] != "[W] de-1" {
		t.Errorf("old form: %v", back)
	}

	// Помощник — Направление, в которое узел попал бы фильтром: узел выходит из
	// его состава и остаётся в конфиге. У proxy-out рядом с серверами стоит прямой
	// выход, селектор может взять его — узел в конфиг не идёт.
	viaDirection, directions := s.Sources, s.Directions
	s.Directions = append(append([]config.Direction(nil), directions...), config.Direction{Tag: "servers", Type: "selector"})
	for target, stays := range map[string]bool{"servers": true, "proxy-out": false} {
		s.Sources = append([]state.Source(nil), viaDirection...)
		for i := range s.Sources {
			if s.Sources[i].Tag == "warp" {
				s.Sources[i].HandshakeDetour = &state.NodeLink{Tag: target}
			}
		}
		_, nodes, codes := buildStateForCore(t, td, fresh, s)
		if (nodes["warp"] != nil) != stays {
			t.Errorf("via %s: %v %+v", target, nodes["warp"], codes)
		}
		if members, _ := json.Marshal(nodes[target]["outbounds"]); strings.Contains(string(members), `"warp"`) || !strings.Contains(string(members), `"nl"`) {
			t.Errorf("members of %s: %s", target, members)
		}
	}
	s.Directions = directions
	s.Sources = viaDirection

	leftOut := func(what string) {
		t.Helper()
		_, nodes, codes := buildStateForCore(t, td, fresh, s)
		if nodes["warp"] != nil || len(codes) != 1 || codes[0].Code != "handshake_detour_unavailable" ||
			codes[0].Params["tag"] != "warp" || codes[0].Params["target"] != "de-1" {
			t.Errorf("%s: warp=%v codes=%+v", what, nodes["warp"], codes)
		}
	}
	s.Sources[0].Nodes[0].SetNodeEnabled(false)
	leftOut("helper switched off")
	s.Sources[0].Nodes[0].SetNodeEnabled(true)
	del, err := stateedit.DeleteServer(s, "de-1", "DE")
	if err != nil {
		t.Fatal(err)
	}
	if len(del.LinksRemoved) != 0 || len(del.Dangling) != 1 || !strings.Contains(del.Dangling[0], "warp") {
		t.Errorf("deleting the helper names removed %v, dangling %v", del.LinksRemoved, del.Dangling)
	}
	if l := link(s); l == nil || l.Tag != "de-1" {
		t.Errorf("deleting the helper cleared the link: %+v", l)
	}
	leftOut("helper deleted")
	// Восстановление из своего бэкапа возвращает помощника и копии узла не даёт —
	// и когда удалён один помощник, и когда удалена вся папка.
	restore := func(what string, src int) {
		t.Helper()
		for range [2]int{} {
			file, _, err := backup.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := backup.ImportFile(s, file, backup.ImportOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		_, nodes, codes := buildStateForCore(t, td, fresh, s)
		if n := nodes["warp"]; len(s.Sources) != src || nodes["warp #2"] != nil || n == nil || n["handshake_detour"] != "[W] de-1" || len(codes) != 0 {
			t.Errorf("%s: %d sources, warp=%v codes=%+v", what, len(s.Sources), n, codes)
		}
	}
	restore("helper restored", 3)
	if _, err := stateedit.DeleteFolder(s, "DE", true); err != nil {
		t.Fatal(err)
	}
	s.Sources = append(s.Sources, state.Source{ID: "01FLDOTHER0000000000000000", Name: "DE",
		TagPolicy: &state.TagPolicy{Prefix: "[W] "}, Node: state.Node{Kind: state.SourceKindFolder, Enabled: true}})
	restore("folder restored under another id", 3)
}
