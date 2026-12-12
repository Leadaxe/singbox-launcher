package business

import (
	"encoding/json"
	"testing"

	"github.com/muhammadmuzzammil1998/jsonc"

	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// TestRuleOwnActionSurvivesSaveReopenBuild — правило со своим действием
// (`route-options` + `override_address`, не маршрут) проходит весь путь
// «модель → state → открытие → сборка» как написано: действие не
// подменяется выходом Direction, в конфиг уходит без `outbound`.
func TestRuleOwnActionSurvivesSaveReopenBuild(t *testing.T) {
	execDir := findProjectRoot(t)
	templateData, err := wizardtemplate.LoadTemplateData(paths.Layout{App: paths.AppDir(execDir), Data: paths.DataDir(execDir)})
	if err != nil {
		t.Fatalf("load template: %v", err)
	}
	newModel := func() *wizardmodels.WizardModel {
		m := wizardmodels.NewWizardModel()
		m.TemplateData = templateData
		m.DataDir = paths.DataDir(execDir)
		m.RulesLibraryMerged = true
		m.Sources = append(m.Sources, wizardmodels.Source{
			ID:   "01TESTOWNACTION00000000000",
			Node: wizardmodels.Node{Kind: wizardmodels.SourceKindSubscription, Enabled: true},
			URL:  "https://example.com/sub.txt",
		})
		return m
	}

	body := map[string]interface{}{
		"ip_cidr":          []interface{}{"10.10.0.0/16"},
		"action":           "route-options",
		"override_address": "192.0.2.7",
	}
	// Так правило пишет окно правила (вкладка JSON): тело с действием,
	// выхода нет.
	rs := &wizardmodels.RuleState{
		Rule:    wizardtemplate.TemplateSelectableRule{Label: "Override", Rule: body, IsDefault: true},
		Enabled: true,
	}

	// Сохранение: модель → state.
	stRules := wizardmodels.EmitStateRulesWithoutOrder(nil, []*wizardmodels.RuleState{rs})
	if len(stRules) != 1 {
		t.Fatalf("state rules = %d", len(stRules))
	}
	var stored map[string]interface{}
	if err := json.Unmarshal(stRules[0].Body, &stored); err != nil {
		t.Fatal(err)
	}
	if stored["action"] != "route-options" || stored["override_address"] != "192.0.2.7" || stored["outbound"] != nil {
		t.Fatalf("в state действие потеряно: %s", stRules[0].Body)
	}

	// Открытие: state → модель.
	st := &corestate.State{Rules: stRules}
	st.CustomRules = corestate.LegacyCustomRulesFromRules(stRules)
	model := newModel()
	for i := range st.CustomRules {
		model.CustomRules = append(model.CustomRules, wizardmodels.PersistedCustomRuleToRuleState(&st.CustomRules[i]))
	}
	model.RuleOrder = wizardmodels.RuleOrderFromAxis(st.Rules, nil, model.CustomRules)
	wizardmodels.ReconcileRuleOrder(model)
	if len(model.CustomRules) != 1 {
		t.Fatalf("правило не открылось")
	}
	reopened := model.CustomRules[0]
	if reopened.Rule.HasOutbound || reopened.SelectedOutbound != "" || reopened.Rule.Rule["action"] != "route-options" {
		t.Fatalf("после открытия: has=%v sel=%q rule=%v", reopened.Rule.HasOutbound, reopened.SelectedOutbound, reopened.Rule.Rule)
	}
	// Цель по умолчанию строке списка такого правила не подставляется.
	wizardmodels.EnsureDefaultOutbound(reopened, []string{"direct-out"})
	if reopened.SelectedOutbound != "" {
		t.Fatalf("строке со своим действием подставлен выход %q", reopened.SelectedOutbound)
	}

	options := EnsureDefaultAvailableOutbounds(GetAvailableOutbounds(model))
	EnsureFinalSelected(model, options)
	ApplyWizardDNSTemplate(model)
	text, err := BuildPreviewConfig(model)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var cfg struct {
		Route struct {
			Rules []map[string]interface{} `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(jsonc.ToJSON([]byte(text)), &cfg); err != nil {
		t.Fatalf("config: %v", err)
	}
	found := false
	for _, r := range cfg.Route.Rules {
		if r["override_address"] == "192.0.2.7" {
			found = true
			if r["action"] != "route-options" || r["outbound"] != nil {
				t.Errorf("в конфиге правило переписано: %v", r)
			}
		}
	}
	if !found {
		t.Errorf("правило со своим действием не дошло до конфига: %v", cfg.Route.Rules)
	}
}
