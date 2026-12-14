package tabs

import (
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	wizardtemplate "singbox-launcher/core/template"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Save окна источника: отказ сохранения, оставляющего главное Направление
// без серверов (контракт 1.1.221), — для узла в папке и позиции цепочки.
func TestMainDirectionRefusalForSave(t *testing.T) {
	td, err := wizardtemplate.LoadTemplateData(repoRootLayout())
	if err != nil {
		t.Fatal(err)
	}
	server := func(tag, host string) wizardmodels.Node {
		mat, err := config.MaterializeServerNode("vless://b831381d-6324-4d53-ad4f-8cda48b30811@"+host+":443?encryption=none&security=tls&sni="+host+"#"+tag, nil)
		if err != nil {
			t.Fatal(err)
		}
		return wizardmodels.Node{Kind: wizardmodels.SourceKindServer, Enabled: true, Tag: tag,
			Body: mat.Body, Origin: &wizardmodels.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw}}
	}
	model := func(sources ...wizardmodels.Source) *wizardmodels.WizardModel {
		m := wizardmodels.NewWizardModel()
		m.TemplateData = td
		m.Target = wizardtemplate.LocalTarget()
		m.Sources = sources
		m.GlobalOutbounds = []configtypes.Direction{{Tag: "proxy-out", Type: "selector",
			AddOutbounds: []string{"direct-out"}, Auto: &configtypes.DirectionAuto{}}}
		return m
	}
	const refusal = "This would leave proxy-out without servers: every server in it would go through it. " +
		"Keep at least one server in proxy-out that does not use it as detour."
	viaMain := &wizardmodels.NodeLink{Tag: "proxy-out"}

	t.Run("node in folder", func(t *testing.T) {
		folder := wizardmodels.Source{ID: "01F", Name: "Work",
			Node:  wizardmodels.Node{Kind: wizardmodels.SourceKindFolder, Enabled: true},
			Nodes: []wizardmodels.Node{server("a", "a.example.com")}}
		m := model(folder)
		edited := wizardmodels.Source{Node: server("a", "a.example.com")}
		edited.Node.Detour = viaMain
		link := wizardmodels.NodeLink{FolderID: "01F", Tag: "a"}
		if got := mainDirectionRefusalForSave(m, true, link, -1, &edited, nil); got != refusal {
			t.Fatalf("отказ: %q", got)
		}
		if m.Sources[0].Nodes[0].Detour != nil {
			t.Fatal("проверка изменила живую модель")
		}
		m.Sources[0].Nodes = append(m.Sources[0].Nodes, server("b", "b.example.com"))
		if got := mainDirectionRefusalForSave(m, true, link, -1, &edited, nil); got != "" {
			t.Fatalf("отказ при втором сервере: %q", got)
		}
	})

	t.Run("chain position", func(t *testing.T) {
		// Фильтр proxy-out отбирает только цепочку: поставленная позицией
		// proxy-out, она выпадает из его состава (T9), и в нём не остаётся
		// ничего. Серверы a и b в proxy-out не входят — их тут судить не за что.
		chain := wizardmodels.Source{ID: "01C", Node: wizardmodels.Node{Kind: wizardmodels.SourceKindChain,
			Enabled: true, Tag: "via", Body: configtypes.ChainBody(&configtypes.SourceChain{}),
			Hops: []wizardmodels.NodeLink{{Tag: "a"}, {Tag: "b"}}}}
		m := model(wizardmodels.Source{ID: "01A", Node: server("a", "a.example.com")},
			wizardmodels.Source{ID: "01B", Node: server("b", "b.example.com")}, chain)
		m.GlobalOutbounds[0].Filters = map[string]interface{}{"tag": "/^via$/"}
		edited := chain
		edited.Hops = []wizardmodels.NodeLink{*viaMain, {Tag: "b"}}
		if got := mainDirectionRefusalForSave(m, false, wizardmodels.NodeLink{}, 2, &edited, nil); got != refusal {
			t.Fatalf("отказ цепочки: %q", got)
		}
	})
}
