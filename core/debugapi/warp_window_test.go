package debugapi_test

import (
	"encoding/json"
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
	uris := []string{cands[0].URI, cands[1].URI}
	sources := func() []state.Source { return []state.Source{state.NewFolderSource("WARP")} }

	model := &wizardmodels.WizardModel{Sources: sources()}
	if _, err := business.AddWarpQuickStartNodes(model, "", uris); err != nil {
		t.Fatal(err)
	}
	st := state.New()
	st.Sources = sources()
	folder, added, err := stateedit.AddWarpServers(st, nil, "", uris)
	if err != nil || folder.Name != "WARP 2" || len(added) != 2 {
		t.Fatalf("%+v %+v %v", folder, added, err)
	}
	byWindow, byAPI := model.Sources[1], st.Sources[1]
	byWindow.ID, byAPI.ID = "", ""
	w, _ := json.Marshal(byWindow)
	a, _ := json.Marshal(byAPI)
	if string(w) != string(a) {
		t.Errorf("by the window:\n%s\nby the API:\n%s", w, a)
	}
}
