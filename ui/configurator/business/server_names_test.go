package business

import (
	"testing"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Имя сервера одно на всех своих: корень, папки с префиксом, выключенные.
// Узлы подписок не считаются, своё имя сервер не занимает.
func TestServerNamesAcrossContainers(t *testing.T) {
	srv := func(tag string, on bool) corestate.Node {
		return corestate.Node{Kind: corestate.SourceKindServer, Tag: tag, Enabled: on}
	}
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{
		{ID: "r", Node: srv("W-DE", true)},
		{ID: "w", Name: "Work", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
			TagPolicy: &corestate.TagPolicy{Prefix: "W-"}, Nodes: []corestate.Node{srv("NL", true), srv("FR", false)}},
		{ID: "h", Name: "Home", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
			Nodes: []corestate.Node{srv("DE", false)}},
		{ID: "s", URL: "https://example.com/s", Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true},
			Nodes: []corestate.Node{srv("JP", true)}},
	}}
	for _, c := range []struct {
		what         string
		source, node int
		raw, want    string
		holder       NameHolder
	}{
		{"folder server against a root one", 1, 0, "DE", "DE-2", NameHolder{Name: "W-DE", Server: true}},
		{"root against a disabled folder server", 0, -1, "DE", "DE-2", NameHolder{Name: "DE", Folder: "Home", InFolder: true}},
		{"root against a prefixed disabled one", 0, -1, "W-FR", "W-FR-2", NameHolder{Name: "W-FR", Folder: "Work", InFolder: true}},
		{"neighbour in the same folder", 1, 0, "FR", "FR-2", NameHolder{Name: "FR", Folder: "Work", InFolder: true}},
		{"its own name", 1, 0, "NL", "NL", NameHolder{}},
		{"its own root name", 0, -1, "W-DE", "W-DE", NameHolder{}},
		{"a subscription node", 0, -1, "JP", "JP", NameHolder{}},
		{"a new root server", -1, -1, "W-DE", "W-DE-2", NameHolder{Name: "W-DE", Server: true}},
	} {
		names := NamesForServer(m, c.source, c.node)
		if h, _ := names.Holder(c.raw); h != c.holder {
			t.Errorf("%s: holder = %+v, want %+v", c.what, h, c.holder)
		}
		if got := names.Free(c.raw); got != c.want {
			t.Errorf("%s: free = %q, want %q", c.what, got, c.want)
		}
		if got := names.Free(c.raw); got == c.want {
			t.Errorf("%s: %q was given out twice", c.what, got)
		}
	}
}
