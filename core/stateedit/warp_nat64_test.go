package stateedit

import (
	"encoding/json"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/warp"
)

// Папка WARP с серверами через шлюз, смена адреса сервера и подсказка у Detour.
func TestWarpFolderWithGateways(t *testing.T) {
	priv, pub, _ := warp.GenerateKeypair()
	mpriv, mpub, _ := warp.GenerateECDSAKeypair()
	wg := func(name, endpoint, v6 string) string {
		uri, err := (&warp.Account{PrivateKey: priv, PeerPublic: "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", ClientV4: "172.16.0.2", ClientV6: v6, Endpoint: endpoint, Name: name}).ToWireguardURI()
		if err != nil {
			t.Fatal(err)
		}
		return uri
	}
	masque := func(name string) string {
		uri, err := (&warp.MasqueAccount{PrivateKeyDER: mpriv, ServerPubDER: mpub, ClientV4: "172.16.0.2", ClientV6: "fd01::2", Server: "162.159.198.2", Port: 443, SNI: "www.apple.com", Name: name}).ToMasqueURI()
		if err != nil {
			t.Fatal(err)
		}
		return uri
	}
	_ = pub
	gateway := warp.ServerLists{}.Gateways()[0].Host

	st := state.New()
	folder, added, tags, err := AddWarpServers(st, nil, "", []warp.QuickNode{
		{Name: "WARP MASQUE 🇳🇱", URI: masque("WARP MASQUE 🇳🇱"), Handshake: "WARP NAT64 🇳🇱", InAuto: true},
		{Name: "WARP WireGuard", URI: wg("WARP WireGuard", "162.159.192.1:2408", "fd01::2"), InAuto: true},
		{Name: "WARP NAT64 🇳🇱", URI: wg("WARP NAT64 🇳🇱", "["+gateway+"]:2408", "fd01::2"), Detour: "WARP WireGuard"},
		{Name: "lost", URI: masque("lost"), Detour: "gone", InAuto: true},
	})
	if err != nil || len(added) != 3 || strings.Join(tags, "|") != "WARP MASQUE 🇳🇱|WARP WireGuard|WARP NAT64 🇳🇱|" {
		t.Fatalf("%v %+v %q", err, added, tags)
	}
	f := &st.Sources[0]
	if f.Replace.Mode != state.FolderReplaceManual || f.Replace.Tag != "WARP" || f.Nodes[0].Tag != "WARP auto" || f.Nodes[0].Kind != state.SourceKindAuto {
		t.Fatalf("the folder: %+v, first %q", f.Replace, f.Nodes[0].Tag)
	}
	var in []string
	for _, m := range f.Nodes[0].Group.Members {
		if m.FolderID != folder.ID || m.Type != "node" {
			t.Errorf("member %+v", m)
		}
		in = append(in, m.Tag)
	}
	if strings.Join(in, "|") != "WARP MASQUE 🇳🇱|WARP WireGuard" {
		t.Errorf("auto-select takes %q", in)
	}
	if n := nodeInFolder(f, "WARP MASQUE 🇳🇱"); n.HandshakeDetour == nil || n.HandshakeDetour.Tag != "WARP NAT64 🇳🇱" || n.HandshakeDetour.FolderID != folder.ID {
		t.Errorf("handshake: %+v", n.HandshakeDetour)
	}

	// Повтор досыпает в ту же группу; ссылка — на уже лежащий сервер.
	_, _, tags, err = AddWarpServers(st, nil, folder.ID, []warp.QuickNode{
		{Name: "WARP MASQUE", URI: masque("WARP MASQUE"), InAuto: true},
		{Name: "WARP MASQUE + NAT64 🇳🇱", URI: masque("WARP MASQUE + NAT64 🇳🇱"), Detour: "WARP WireGuard"},
	})
	f = &st.Sources[0]
	if err != nil || tags[1] != "WARP MASQUE + NAT64 🇳🇱" || len(st.Sources) != 1 || len(f.Nodes[0].Group.Members) != 3 || nodeInFolder(f, tags[1]).Detour.Tag != "WARP WireGuard" {
		t.Fatalf("repeat: %v %q %+v", err, tags, f.Nodes[0].Group.Members)
	}
	// Без серверов через шлюз папка остаётся «Auto».
	if _, _, _, err := AddWarpServers(st, nil, "", []warp.QuickNode{{Name: "WARP WireGuard", URI: wg("WARP WireGuard", "162.159.192.1:2408", "fd01::2"), InAuto: true}}); err != nil ||
		st.Sources[1].Replace.Mode != state.FolderReplaceAuto || len(st.Sources[1].Nodes) != 1 {
		t.Errorf("plain folder: %v %+v", err, st.Sources[1].Replace)
	}

	// Адрес и порт меняются вместе и порознь, остальное тело прежнее.
	fields := func(s string) (f Fields) { _ = json.Unmarshal([]byte(s), &f); return f }
	body := func(tag string) map[string]interface{} {
		m, _ := NodeBodyMap(nodeInFolder(&st.Sources[0], tag).Body)
		return m
	}
	for _, tag := range []string{"WARP WireGuard", "WARP MASQUE"} {
		was := body(tag)
		if _, changed, err := PatchServerSettings(st, tag, folder.ID, fields(`{"server":"[`+gateway+`]"}`)); err != nil || !changed {
			t.Fatalf("%s: %v", tag, err)
		}
		at, _ := config.WarpServerOf(nodeInFolder(&st.Sources[0], tag).Body)
		if at.Host != gateway || at.Port != map[bool]int{true: 443, false: 2408}[at.Masque] {
			t.Errorf("%s: %+v", tag, at)
		}
		if _, _, err := PatchServerSettings(st, tag, folder.ID, fields(`{"server":"162.159.193.1","port":500}`)); err != nil {
			t.Fatal(err)
		}
		config.SetWarpServer(was, "162.159.193.1", 500)
		w, _ := json.Marshal(was)
		n, _ := json.Marshal(body(tag))
		if string(w) != string(n) {
			t.Errorf("%s: something else has changed:\n%s\n%s", tag, w, n)
		}
		for _, bad := range []string{`{"port":0}`, `{"port":70000}`, `{"server":"1.2.3"}`, `{"server":"a:1"}`} {
			if _, _, err := PatchServerSettings(st, tag, folder.ID, fields(bad)); err == nil {
				t.Errorf("%s: %s is accepted", tag, bad)
			}
		}
	}

	// Подсказка у Detour.
	hint := func(tag string, machine, ipv6 bool) *Nat64Hint {
		_, h, err := WarpServerFacts(st, tag, folder.ID, machine, func() bool { return ipv6 })
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	const three = "WARP NAT64 🇳🇱"
	if h := hint("WARP WireGuard", false, false); h != nil {
		t.Errorf("a direct server: %+v", h)
	}
	if h := hint(three, false, false); h.Kind != HintDetour || h.Text() != "IPv6 comes from WARP WireGuard." || h.Warning() {
		t.Errorf("detour: %+v", h)
	}
	n := nodeInFolder(&st.Sources[0], three)
	n.Detour = nil
	if h := hint(three, false, true); h.Kind != HintNetwork || h.Bridge != nil {
		t.Errorf("network: %+v", h)
	}
	if h := hint(three, false, false); h.Kind != HintNoIPv6 || !h.Warning() || h.Bridge == nil || h.Bridge.Tag != "WARP WireGuard" {
		t.Errorf("no IPv6: %+v", h)
	}
	if h := hint(three, true, true); h.Kind != HintMachine || h.Warning() || h.Bridge == nil {
		t.Errorf("machine: %+v", h)
	}
	if _, err := AddServers(st, nil, AddServersRequest{Input: wg("v4only", "162.159.192.1:2408", "")}); err != nil {
		t.Fatal(err)
	}
	nodeInFolder(&st.Sources[0], three).Detour = &state.NodeLink{Tag: "v4only"}
	if h := hint(three, false, true); h.Kind != HintDetourNoIPv6 || h.Server != "v4only" || !h.Warning() {
		t.Errorf("detour without IPv6: %+v", h)
	}
}
