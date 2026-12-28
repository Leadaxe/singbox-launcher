package business

import (
	"strings"
	"testing"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Список предлагает группу строкой её папки, во всех режимах одним пунктом, а
// снятие и удаление называют и переводят ровно те цели, которые уходят.
func TestFoldRuleTargets(t *testing.T) {
	model := func(mode string) *wizardmodels.WizardModel {
		m := folderTargetsModel()
		m.Sources[0].Replace = &corestate.FolderReplace{Mode: mode, Tag: "Work group", Strategy: &corestate.AutoStrategy{}}
		m.Sources = append(m.Sources, wizardmodels.Source{ID: "01SUB", Name: "Sub",
			Node:    corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true},
			Nodes:   []corestate.Node{m.Sources[0].Nodes[0]},
			Replace: &corestate.FolderReplace{Mode: mode, Tag: "Sub"}})
		m.CustomRules[0].SelectedOutbound = "Work group"
		return m
	}
	for _, mode := range []string{corestate.FolderReplaceManual, corestate.FolderReplaceAuto, corestate.FolderReplaceBoth} {
		m := model(mode)
		if got := strings.Join(GetRuleTargetOptions(m), ", "); got != "direct-out, reject, drop, Work group, W-DE, W-NL, FR, Sub" {
			t.Errorf("%s: offered %q", mode, got)
		}
		c := RuleTargetChoices(m)["Work group"]
		if !c.Head || c.Branch != "01WORK" || c.Display != "Work" || !strings.HasSuffix(c.Detail, "· 2 · Work group") {
			t.Errorf("%s: choice = %+v", mode, c)
		}
		if _, ok := FinalTargetChoices(m)["Work group"]; ok {
			t.Errorf("%s: Default direction shows the group as a folder", mode)
		}
		for _, tag := range FinalTargetOptions(m) {
			if tag == "Work group" {
				t.Errorf("%s: Default direction offers the group", mode)
			}
		}

		// Снятие: группа уходит, серверы папки остаются.
		gone := FoldTargetsGone(m, 0, nil)
		gone.Switch(m, "vpn-1")
		if rule, dns := folderTargetsNow(t, m); rule != "vpn-1" || dns != "W-DE" {
			t.Errorf("%s: turned off: rule → %q, dns → %q", mode, rule, dns)
		}
		// Удаление с узлами уносит и их, и маршрут по умолчанию на группу.
		m = model(mode)
		m.SelectedFinalOutbound = "Work group"
		all := ContainerTargetsGone(m, 0)
		if rules, final, dns := all.Named(m); len(rules) != 1 || !final || len(dns) != 1 {
			t.Errorf("%s: named %v, %v, %v", mode, rules, final, dns)
		}
		all.Switch(m, "vpn-1")
		if rule, dns := folderTargetsNow(t, m); rule != "vpn-1" || dns != "vpn-1" || m.SelectedFinalOutbound != "vpn-1" {
			t.Errorf("%s: deleted: rule → %q, dns → %q, final → %q", mode, rule, dns, m.SelectedFinalOutbound)
		}
		// Новое имя — не потеря.
		if gone := FoldTargetsGone(m, 0, &corestate.FolderReplace{Mode: mode, Tag: "Other"}); len(gone.Tags) != 0 {
			t.Errorf("%s: renamed: gone %v", mode, gone.Tags)
		}
	}

	m := model(corestate.FolderReplaceAuto)
	m.Sources[0].Enabled = false
	m.Sources[2].Nodes[0].Enabled = false
	if got := FoldRuleTargets(m); len(got) != 0 {
		t.Errorf("a folder that is off and an empty one are offered: %+v", got)
	}
}
