package business

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// TestSavedDirectionNotice — окно говорит о сервере папки, показанной одной
// группой, и пул узлов собирает само; негодное выражение строка списка видит и без
// пула.
func TestSavedDirectionNotice(t *testing.T) {
	node := func(tag string) corestate.Node {
		return corestate.NewServerSource(tag, json.RawMessage(`{"type":"socks","server":"1.2.3.4","server_port":1080}`)).Node
	}
	work := corestate.NewFolderSource("Work")
	work.ID, work.Nodes = "WORK", []corestate.Node{node("w1")}
	work.Replace = &corestate.FolderReplace{Mode: corestate.FolderReplaceManual, Tag: "Work group"}
	m := wizardmodels.NewWizardModel()
	m.Sources = []corestate.Source{{ID: "A", Node: node("a")}, work}
	m.GlobalOutbounds = []configtypes.Direction{
		{Tag: "folded", Type: "selector", Filters: map[string]interface{}{"tag": "/w1/i"}},
		{Tag: "bad", Type: "selector", Filters: map[string]interface{}{"tag": "/(b/i"}},
		{Tag: "good", Type: "selector", Filters: map[string]interface{}{"tag": "/a|w1/i"}},
	}
	if got := ModelDirectionIssues(m); len(got["bad"]) != 1 || len(got["folded"]) != 0 {
		t.Errorf("before the pool is built: %v", got)
	}
	want := `Direction "folded" takes no servers: "w1" is in "Work", which is shown as one group. Choose the group "Work group" in the node filter. Now the traffic of this Direction is blocked.`
	if got := SavedDirectionNotice(m, "folded"); got != want {
		t.Errorf("notice: %q", got)
	}
	if got := SavedDirectionNotice(m, "good"); got != "" {
		t.Errorf("a Direction with servers has a notice: %q", got)
	}
}
