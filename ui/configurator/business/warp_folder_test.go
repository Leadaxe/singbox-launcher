package business

import (
	"encoding/json"
	"strings"
	"testing"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/warp"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Папка WARP с группой «WARP auto» живёт дальше: сервер переименовали, удалили,
// запустили Auto снова.
func TestWarpFolderLater(t *testing.T) {
	priv, pub, _ := warp.GenerateKeypair()
	node := func(name, detour, handshake string, auto bool) warp.QuickNode {
		uri, err := (&warp.Account{PrivateKey: priv, PeerPublic: pub, ClientV4: "172.16.0.2", ClientV6: "fd01::2", Name: name}).ToWireguardURI()
		if err != nil {
			t.Fatal(err)
		}
		return warp.QuickNode{Name: name, URI: uri, Detour: detour, Handshake: handshake, InAuto: auto}
	}
	five := []warp.QuickNode{
		node("WARP MASQUE 🇳🇱", "", "WARP NAT64 🇳🇱", true), node("WARP WireGuard", "", "", true), node("WARP MASQUE", "", "", true),
		node("WARP NAT64 🇳🇱", "WARP WireGuard", "", false), node("WARP MASQUE + NAT64 🇳🇱", "WARP MASQUE", "", false),
	}
	view := func(s *corestate.Source) string {
		var out []string
		for _, n := range s.Nodes {
			line := n.Tag
			if n.Group != nil {
				var in []string
				for _, m := range n.Group.Members {
					in = append(in, m.Tag)
				}
				line += "[" + strings.Join(in, ",") + "]"
			}
			if n.Detour != nil {
				line += ">" + n.Detour.Tag
			}
			if n.HandshakeDetour != nil {
				line += "~" + n.HandshakeDetour.Tag
			}
			out = append(out, line)
		}
		return s.Replace.Mode + ": " + strings.Join(out, "; ")
	}
	expect := func(what string, s *corestate.Source, want string) {
		t.Helper()
		if got := view(s); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", what, got, want)
		}
	}

	// Окно и API: имя сервера переписывается в группе и у тех, кто через него идёт.
	const renamed = "manual: WARP auto[WARP MASQUE 🇳🇱,Home,WARP MASQUE]; WARP MASQUE 🇳🇱~WARP NAT64 🇳🇱; Home; WARP MASQUE; WARP NAT64 🇳🇱>Home; WARP MASQUE + NAT64 🇳🇱>WARP MASQUE"
	const deleted = "manual: WARP auto[WARP MASQUE 🇳🇱,WARP MASQUE]; WARP MASQUE 🇳🇱~WARP NAT64 🇳🇱; WARP MASQUE; WARP NAT64 🇳🇱; WARP MASQUE + NAT64 🇳🇱>WARP MASQUE"
	m := &wizardmodels.WizardModel{}
	id, _, err := AddWarpQuickStartNodes(m, "", five)
	if err != nil {
		t.Fatal(err)
	}
	m.Sources[0].Nodes[2].Tag = "Home"
	RepointContainerNodeLinks(m, id, "WARP WireGuard", "Home")
	expect("renamed in the window", &m.Sources[0], renamed)
	if err := removeNodeFromSource(m, 0, "Home"); err != nil {
		t.Fatal(err)
	}
	ClearContainerNodeLinks(m, id, "Home")
	expect("deleted in the window", &m.Sources[0], deleted)

	st := corestate.New()
	folder, _, _, err := stateedit.AddWarpServers(st, nil, "", five)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RenameNodeInState(st, nil, 0, "WARP WireGuard", "Home"); err != nil {
		t.Fatal(err)
	}
	expect("renamed by the API", &st.Sources[0], renamed)
	if _, err := stateedit.DeleteServer(st, "Home", folder.ID); err != nil {
		t.Fatal(err)
	}
	expect("deleted by the API", &st.Sources[0], deleted)

	// Новый прогон Auto — новая папка; прежние, с автовыбором и чужими серверами,
	// остаются байт в байт.
	old := &wizardmodels.WizardModel{Sources: []corestate.Source{stateedit.NewWarpFolder("WARP")}}
	if _, err := AppendNodesToFolder(old, old.Sources[0].ID, node("mine", "", "", true).URI, ""); err != nil {
		t.Fatal(err)
	}
	for i := 2; i <= 3; i++ {
		before, _ := json.Marshal(old.Sources)
		if _, _, err := AddWarpQuickStartNodes(old, "", five); err != nil {
			t.Fatal(err)
		}
		after, _ := json.Marshal(old.Sources[:len(old.Sources)-1])
		if len(old.Sources) != i || string(before) != string(after) {
			t.Fatalf("run %d touched the folders that were there", i)
		}
	}
	expect("the second folder", &old.Sources[1], strings.Replace("manual: WARP auto[WARP MASQUE 🇳🇱,WARP WireGuard,WARP MASQUE]; WARP MASQUE 🇳🇱~WARP NAT64 🇳🇱; WARP WireGuard; WARP MASQUE; WARP NAT64 🇳🇱>WARP WireGuard; WARP MASQUE + NAT64 🇳🇱>WARP MASQUE", "WARP auto", "WARP 2 auto", 1))
	t.Log(view(&old.Sources[2]))
}
