package dialogs

import (
	"testing"

	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Вкладка JSON окна правила: массив частей (контракт 1.1.215).
func TestRulePartsOfText(t *testing.T) {
	cases := []struct {
		text    string
		isParts bool
		n       int
		err     string
	}{
		{`{"domain":["x"],"outbound":"direct-out"}`, false, 0, ""},
		{`[{"domain":["x"],"outbound":"direct-out"}]`, false, 0, ""},
		{`[{"ip_cidr":["192.0.2.1/32"],"action":"route-options","override_address":"2001:db8::1"},{"ip_cidr":["2001:db8::/32"],"outbound":"warp-v6"}]`, true, 2, ""},
		{`[]`, true, 0, "Enter at least one rule object."},
		{`[{"domain":["x"]}, 42]`, true, 0, "Element 2 is not a JSON object."},
		{`["x"]`, true, 0, "Element 1 is not a JSON object."},
		{`[{"domain":["x"]},{"refs":["https://example.com/a.srs"],"outbound":"direct-out"}]`, true, 0, `Element 2: "refs" works only in a single-rule body.`},
	}
	for _, c := range cases {
		parts, isParts, err := rulePartsOfText(c.text)
		if isParts != c.isParts {
			t.Errorf("%s: isParts=%v", c.text, isParts)
		}
		if c.err != "" {
			if err == nil || err.Error() != c.err {
				t.Errorf("%s: ошибка %v, ожидалась %q", c.text, err, c.err)
			}
			continue
		}
		if err != nil || len(parts) != c.n {
			t.Errorf("%s: parts=%d err=%v", c.text, len(parts), err)
		}
	}
	if obj, ok := ruleObjectOfText(`[{"action":"route-options","ip_cidr":["192.0.2.1/32"]}]`); !ok || obj["action"] != "route-options" {
		t.Errorf("массив из одного объекта не прочитан объектом: %v %v", obj, ok)
	}
}

// Сохранение из окна: правка обычного правила массивом снимает Direction,
// DNS и настройки наборов; новое правило из частей встаёт в модель.
func TestApplyRuleParts(t *testing.T) {
	parts, _, err := rulePartsOfText(`[{"ip_cidr":["192.0.2.1/32"],"action":"route-options","override_address":"2001:db8::1"},{"ip_cidr":["2001:db8::/32"],"outbound":"warp-v6"}]`)
	if err != nil {
		t.Fatal(err)
	}
	model := wizardmodels.NewWizardModel()
	edit := &wizardmodels.RuleState{
		Rule:             wizardtemplate.TemplateSelectableRule{Label: "Old", Rule: map[string]interface{}{"domain": []interface{}{"x"}, "outbound": "direct-out"}, HasOutbound: true},
		Enabled:          true,
		SelectedOutbound: "direct-out",
		DNS:              &corestate.RuleDNS{Enabled: true, ServerTag: "d"},
	}
	applyRuleParts(model, edit, "New", parts, "")
	if !wizardmodels.IsMultiPartRule(edit) || edit.Rule.Label != "New" || edit.SelectedOutbound != "" || edit.DNS != nil || edit.Rule.HasOutbound || len(edit.Rule.Rule) != 0 {
		t.Fatalf("правка: %+v", edit)
	}
	applyRuleParts(model, nil, "Added", parts, "")
	if len(model.CustomRules) != 1 || !wizardmodels.IsMultiPartRule(model.CustomRules[0]) || model.CustomRules[0].Num == nil {
		t.Fatalf("новое правило: %+v", model.CustomRules)
	}
}
