package debugapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/warp"
	"singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// TestWarpFolderIsFolderFromWindow — папка быстрого старта через API — та же
// запись, что из окна «Get WARP»: имя мимо занятого, свёртка, узлы и их теги.
func TestWarpFolderIsFolderFromWindow(t *testing.T) {
	priv, pub, err := warp.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	cands, err := warp.AWGCandidates(&warp.Account{PrivateKey: priv, PeerPublic: pub, ClientV4: "172.16.0.2"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	nodes := []warp.QuickNode{
		{Name: "a", URI: named(cands[0].URI, "a"), InAuto: true},
		{Name: "b", URI: named(cands[1].URI, "b"), Detour: "a"},
	}
	sources := func() []state.Source { return []state.Source{state.NewFolderSource("WARP")} }

	model := &wizardmodels.WizardModel{Sources: sources()}
	if _, _, err := business.AddWarpQuickStartNodes(model, "", nodes); err != nil {
		t.Fatal(err)
	}
	st := state.New()
	st.Sources = sources()
	folder, added, _, err := stateedit.AddWarpServers(st, nil, "", nodes)
	if err != nil || folder.Name != "WARP 2" || len(added) != 2 {
		t.Fatalf("%+v %+v %v", folder, added, err)
	}
	byWindow, byAPI := model.Sources[1], st.Sources[1]
	w, _ := json.Marshal(byWindow)
	a, _ := json.Marshal(byAPI)
	// id папки у каждой свой, и на него ссылаются её узлы.
	if strings.ReplaceAll(string(w), byWindow.ID, "ID") != strings.ReplaceAll(string(a), byAPI.ID, "ID") {
		t.Errorf("by the window:\n%s\nby the API:\n%s", w, a)
	}
}

func named(uri, name string) string { return uri[:strings.Index(uri, "#")] + "#" + name }
