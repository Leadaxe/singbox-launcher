//go:build cgo

package presentation

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// readAllGenerator — генератор, который читает и правит весь вход, как боевой.
type readAllGenerator struct {
	wizardbusiness.ConfigService
	interval string
}

func (g *readAllGenerator) GenerateOutboundsFromParserConfig(pc *config.ParserConfig, _ map[string]int, _ func(float64, string), opts config.DirectionBuildOptions) (*config.OutboundGenerationResult, error) {
	if _, err := json.Marshal(pc); err != nil {
		return nil, err
	}
	for _, ob := range pc.ParserConfig.Outbounds {
		if ob.Options != nil {
			ob.Options["interval"] = "generated"
		}
	}
	if opts.Vars != nil { // модель без шаблона значений не даёт
		v, _ := opts.Vars("urltest_interval")
		g.interval, _ = v.(string)
	}
	return &config.OutboundGenerationResult{OutboundsJSON: []string{`{"type":"direct","tag":"OWN"}`}}, nil
}

// TestBackgroundWorkLeavesModelToItsThread — пока владелец правит модель на
// месте, фоновые запись состояния, пул узлов, разбор и сборка её не трогают.
// Смысл — под -race. Заодно: разбор получает настройку из окна, а не с диска.
func TestBackgroundWorkLeavesModelToItsThread(t *testing.T) {
	t.Cleanup(config.ResetBuildReport)
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	m := newCanonicalCRUDModel()
	if m.TemplateData, err = wizardtemplate.ParseTemplateData(raw); err != nil {
		t.Fatal(err)
	}
	m.Target = wizardtemplate.LocalTarget()
	m.Sources[0].Nodes = []corestate.Node{{Kind: corestate.SourceKindServer, Tag: "N1", Enabled: true, Body: m.Sources[1].Body}}
	m.GlobalOutbounds = []configtypes.Direction{{Tag: "proxy-out", Type: "selector", Options: map[string]interface{}{"interval": "@urltest_interval"}}}
	m.CustomRules = []*wizardmodels.RuleState{{Enabled: true, SelectedOutbound: "proxy-out",
		Rule: wizardtemplate.TemplateSelectableRule{Label: "R", HasOutbound: true, Rule: map[string]interface{}{"domain_suffix": []interface{}{"a.example"}}}}}
	m.PresetRefs = []*wizardmodels.PresetRefState{{Ref: "russian", Enabled: true, Vars: map[string]string{}}}
	m.DNSUserRules = []wizardmodels.DNSUserRule{{Enabled: true, Body: map[string]interface{}{"domain": []interface{}{"b.example"}, "server": "s"}}}
	m.SettingsVars["urltest_interval"] = "7m"
	m.SelectedFinalOutbound = "direct-out" // подставной разбор Направлений не даёт
	p := NewWizardPresenter(m, &GUIState{}, nil)

	// Этот поток — владелец модели: исполняет заявки и между ними правит её.
	calls := make(chan func())
	onModel := func(fn func()) {
		done := make(chan struct{})
		calls <- func() { fn(); close(done) }
		<-done
	}
	gen := &readAllGenerator{}
	work := func() error {
		var state *wizardmodels.WizardStateFile
		var pool *wizardbusiness.NodePoolInput
		var perr error
		onModel(func() {
			state = p.CreateStateFromModel("", "")
			pool, perr = wizardbusiness.SnapshotNodePool(m)
		})
		if perr != nil {
			return perr
		}
		if err := state.Save(filepath.Join(t.TempDir(), "state.json")); err != nil {
			return err
		}
		pool.Build()
		if err := wizardbusiness.ParseAndPreviewOn(p, gen, onModel); err != nil {
			return err
		}
		var snap *wizardmodels.WizardModel
		onModel(func() { snap = wizardbusiness.SnapshotForBuild(m) })
		_, err := wizardbusiness.BuildRemoteConfig(snap)
		return err
	}
	finished := make(chan error, 1)
	go func() {
		var err error
		for i := 0; i < 5 && err == nil; i++ {
			err = work()
		}
		finished <- err
	}()

	for n := 0; ; n++ {
		select {
		case fn := <-calls:
			fn()
			continue
		case err := <-finished:
			if err != nil {
				t.Fatal(err)
			}
			if gen.interval != "7m" {
				t.Errorf("urltest_interval в разборе = %q, в окне 7m", gen.interval)
			}
			if got := m.GlobalOutbounds[0].Options["interval"]; got == "generated" {
				t.Error("разбор переписал Направление модели")
			}
			return
		default:
		}
		text := fmt.Sprint(n)
		on := n%2 == 0
		m.Sources[0].Nodes[0].Enabled = on
		m.Sources[1].Node.SetNodeEnabled(on)
		m.Sources[1].Origin.Raw = text
		m.GlobalOutbounds[0].Options["interval"] = text
		m.CustomRules[0].Enabled = on
		m.CustomRules[0].Rule.Rule["domain_suffix"].([]interface{})[0] = text
		m.PresetRefs[0].Vars["x"] = text
		m.DNSUserRules[0].Body["domain"].([]interface{})[0] = text
		m.SettingsVars["scratch"] = text
		wizardbusiness.InvalidateNodePool(m)
	}
}
