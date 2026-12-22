package business

import (
	"encoding/json"
	"strings"
	"testing"

	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// folderTargetsModel — папка Work с префиксом «W-» и серверами DE, NL, папка
// Home без префикса; правило и DNS-сервер смотрят на «W-DE».
func folderTargetsModel() *wizardmodels.WizardModel {
	node := func(tag string) corestate.Node {
		return corestate.Node{Kind: corestate.SourceKindServer, Tag: tag, Enabled: true, Body: json.RawMessage(`{"type":"vless"}`)}
	}
	return &wizardmodels.WizardModel{
		Sources: []wizardmodels.Source{
			{ID: "01WORK", Name: "Work", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
				TagPolicy: &corestate.TagPolicy{Prefix: "W-"}, Nodes: []corestate.Node{node("DE"), node("NL")}},
			{ID: "01HOME", Name: "Home", Node: corestate.Node{Kind: corestate.SourceKindFolder, Enabled: true},
				Nodes: []corestate.Node{node("FR")}},
		},
		CustomRules: []*wizardmodels.RuleState{{SelectedOutbound: "W-DE",
			Rule: wizardtemplate.TemplateSelectableRule{Label: "Corp", HasOutbound: true}}},
		DNSServers:            []json.RawMessage{json.RawMessage(`{"tag":"corp_dns","type":"udp","server":"1.1.1.1","detour":"W-DE"}`)},
		SelectedFinalOutbound: "direct-out",
	}
}

func folderTargetsNow(t *testing.T, m *wizardmodels.WizardModel) (rule, dns string) {
	t.Helper()
	var srv struct{ Detour string }
	if err := json.Unmarshal(m.DNSServers[0], &srv); err != nil {
		t.Fatal(err)
	}
	return m.CustomRules[0].SelectedOutbound, srv.Detour
}

// SPEC 205 §13: правило и DNS-сервер идут за сервером папки при каждой
// операции, которая меняет его финальный тег, и остаются на месте, когда
// вести некуда или неясно за кем.
func TestFolderServerTargetsFollowTheServer(t *testing.T) {
	setPrefix := func(m *wizardmodels.WizardModel, prefix string) {
		RetargetAfterFolderTagPolicy(m, func() { m.Sources[0].TagPolicy = &corestate.TagPolicy{Prefix: prefix} })
	}
	cases := []struct {
		name string
		op   func(t *testing.T, m *wizardmodels.WizardModel)
		want string
	}{
		{"rename", func(_ *testing.T, m *wizardmodels.WizardModel) {
			m.Sources[0].Nodes[0].Tag = "DE2"
			RepointContainerNodeLinks(m, "01WORK", "DE", "DE2")
		}, "W-DE2"},
		{"rename of a disabled server", func(_ *testing.T, m *wizardmodels.WizardModel) {
			m.Sources[0].Nodes[0].Enabled = false
			m.Sources[0].Nodes[0].Tag = "DE2"
			RepointContainerNodeLinks(m, "01WORK", "DE", "DE2")
		}, "W-DE2"},
		{"folder prefix", func(_ *testing.T, m *wizardmodels.WizardModel) { setPrefix(m, "X-") }, "X-DE"},
		{"to another folder", func(t *testing.T, m *wizardmodels.WizardModel) {
			if _, err := MoveNodeToFolder(m, 0, "DE", "01HOME"); err != nil {
				t.Fatal(err)
			}
		}, "DE"},
		{"to the root", func(t *testing.T, m *wizardmodels.WizardModel) {
			if _, err := MoveNodeToRoot(m, 0, "DE"); err != nil {
				t.Fatal(err)
			}
		}, "DE"},
		{"ungroup", func(_ *testing.T, m *wizardmodels.WizardModel) { ExtractFolderNodesToRoot(m, 0) }, "DE"},
		{"there and back from the root", func(t *testing.T, m *wizardmodels.WizardModel) {
			if _, err := MoveNodeToRoot(m, 0, "DE"); err != nil {
				t.Fatal(err)
			}
			if _, err := MoveNodeToFolder(m, 1, "DE", "01WORK"); err != nil {
				t.Fatal(err)
			}
		}, "W-DE"},
		{"the new tag belongs to another server", func(_ *testing.T, m *wizardmodels.WizardModel) {
			m.Sources[1].Nodes[0].Tag = "X-DE"
			setPrefix(m, "X-")
		}, "X-DE #2"},
		{"the old tag had a namesake", func(_ *testing.T, m *wizardmodels.WizardModel) {
			m.Sources[1].Nodes[0].Tag = "W-DE"
			setPrefix(m, "X-")
		}, "W-DE"},
		{"a subscription above takes the new tag", func(_ *testing.T, m *wizardmodels.WizardModel) {
			sub := wizardmodels.Source{ID: "01SUB", Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true},
				Nodes: []corestate.Node{{Kind: corestate.SourceKindServer, Tag: "X-DE", Enabled: true, Body: json.RawMessage(`{"type":"vless"}`)}}}
			m.Sources = append([]wizardmodels.Source{sub}, m.Sources...)
			RetargetAfterFolderTagPolicy(m, func() { m.Sources[1].TagPolicy = &corestate.TagPolicy{Prefix: "X-"} })
		}, "W-DE"},
		{"delete with a replacement", func(_ *testing.T, m *wizardmodels.WizardModel) {
			gone := FolderServerTargets(m, "01WORK", "")
			if rules, dns := TargetsNamed(m, gone); len(rules) != 1 || len(dns) != 1 {
				t.Fatalf("named: rules %v, dns %v", rules, dns)
			}
			SwitchTargets(m, gone, "vpn-1")
		}, "vpn-1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := folderTargetsModel()
			c.op(t, m)
			if rule, dns := folderTargetsNow(t, m); rule != c.want || dns != c.want {
				t.Errorf("rule → %q, dns → %q, want %q", rule, dns, c.want)
			}
			if m.SelectedFinalOutbound != "direct-out" {
				t.Errorf("route.final moved to %q", m.SelectedFinalOutbound)
			}
		})
	}
}

// Новый тег занял узел подписки выше, старого больше нет: цель не переписана,
// но правило и DNS-сервер названы.
func TestFolderServerTargetsLeftBehindAreNamed(t *testing.T) {
	m := folderTargetsModel()
	m.Sources = append([]wizardmodels.Source{{ID: "01SUB", Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true},
		Nodes: []corestate.Node{{Kind: corestate.SourceKindServer, Tag: "X-DE", Enabled: true}}}}, m.Sources...)
	affected := RetargetAfterFolderTagPolicy(m, func() { m.Sources[1].TagPolicy = &corestate.TagPolicy{Prefix: "X-"} })
	if len(affected) != 2 {
		t.Errorf("affected = %v, want the rule and the DNS server", affected)
	}
}

// Удаляемый сервер носит тег, который держит ещё один свой сервер: вопрос о
// замене не задаётся, цель остаётся за ним.
func TestFolderServerTargetsSharedTagIsNotGone(t *testing.T) {
	m := folderTargetsModel()
	m.Sources[1].Nodes[0].Tag = "W-DE"
	if gone := FolderServerTargets(m, "01WORK", "DE"); len(gone) != 0 {
		t.Errorf("gone = %v, want none", gone)
	}
}

// Список предлагает серверы папок под финальными тегами и не предлагает
// выключенных, тёзок и носителей чужого корневого имени.
func TestFolderRuleTargetsOffered(t *testing.T) {
	m := folderTargetsModel()
	m.Sources[0].Nodes[1].Enabled = false // W-NL
	m.Sources = append(m.Sources, wizardmodels.Source{ID: "01NL", Node: corestate.Node{
		Kind: corestate.SourceKindServer, Tag: "FR", Enabled: true, Body: json.RawMessage(`{"type":"vless"}`)}})
	got := FolderRuleTargets(m)
	if len(got) != 1 || got[0].Tag != "W-DE" {
		t.Fatalf("offered %+v, want only W-DE", got)
	}
	if c := RuleTargetChoices(m)["W-DE"]; c.Kind != DetourKindFolder || c.Branch != "01WORK" || c.BranchTitle != "Work" {
		t.Errorf("choice = %+v", c)
	}
}

// Правило действовало через одиночный сервер: цель идёт за ним в папку, а не
// остаётся тёзке из папки ниже.
func TestRootServerTargetIgnoresAFolderNamesake(t *testing.T) {
	m := folderTargetsModel()
	root := m.Sources[0].Nodes[0]
	root.Tag = "W-DE"
	m.Sources[0].TagPolicy.Prefix = ""
	m.Sources[0].Nodes[0].Tag = "W-DE"
	home := m.Sources[1]
	home.TagPolicy = &corestate.TagPolicy{Prefix: "H-"}
	m.Sources = []wizardmodels.Source{{ID: "01ROOT", Node: root}, m.Sources[0], home}
	if _, err := MoveNodeToFolder(m, 0, "W-DE", "01HOME"); err != nil {
		t.Fatal(err)
	}
	if rule, dns := folderTargetsNow(t, m); rule != "H-W-DE" || dns != "H-W-DE" {
		t.Errorf("targets = %q, %q; want the moved server", rule, dns)
	}
}

// Пул узлов ещё не построен: имя сервера папки, которое сборка отдала суффиксом
// («W-DE #2») или свёртке, целью не предлагается, и цель за ним не идёт.
func TestFolderRuleTargetsFollowUniqueSuffix(t *testing.T) {
	m := folderTargetsModel()
	two := m.Sources[0].Nodes[0]
	two.Tag = "DE #2"
	m.Sources[0].Nodes = append(m.Sources[0].Nodes, two)
	own := func(tag string) wizardmodels.Source {
		n := two
		n.Tag = tag
		return wizardmodels.Source{ID: "01" + tag, Node: n}
	}
	offered := func(m *wizardmodels.WizardModel) string {
		var tags []string
		for _, target := range FolderRuleTargets(m) {
			tags = append(tags, target.Tag)
		}
		return strings.Join(tags, ", ")
	}
	if got := offered(m); got != "W-DE, W-NL, W-DE #2, FR" {
		t.Fatalf("без тёзок предложены %q", got)
	}
	sub := wizardmodels.Source{ID: "01SUB", Node: corestate.Node{Kind: corestate.SourceKindSubscription, Enabled: true},
		Nodes: []corestate.Node{own("W-DE").Node}}
	m.Sources = append([]wizardmodels.Source{sub}, m.Sources...)
	if got := offered(m); got != "W-NL, FR" {
		t.Errorf("под подпиской с «W-DE» предложены %q", got)
	}

	// Перенос в папку «W-» даёт серверу имя «W-X #2», занятое суффиксом.
	m = folderTargetsModel()
	twice := sub
	twice.Nodes = []corestate.Node{own("W-X").Node, own("W-X").Node}
	m.Sources = append([]wizardmodels.Source{twice}, m.Sources...)
	m.CustomRules[0].SelectedOutbound = "FR"
	m.Sources[2].Nodes[0].Tag = "X #2"
	m.Sources[2].TagPolicy = &corestate.TagPolicy{Prefix: "W-"}
	retargetOwnServers(m, []corestate.OwnServer{{Link: corestate.NodeLink{FolderID: "01HOME", Tag: "X #2"}, Tag: "FR",
		On: true, Source: 2}}, nil)
	if got := m.CustomRules[0].SelectedOutbound; got != "FR" {
		t.Errorf("цель ушла на %q — это узел подписки", got)
	}
}

// Свёртка занимает имя раньше узлов, но спор с системным тегом шаблона
// проигрывает — тогда имя остаётся узлу.
func TestFinalTagHoldersFoldAgainstSystemTag(t *testing.T) {
	m := folderTargetsModel()
	m.Sources[1].Nodes[0].Tag = "sys"
	m.Sources[0].Replace = &corestate.FolderReplace{Mode: corestate.FolderReplaceManual, Tag: "sys"}
	if at := finalTagHolders(m)["sys"]; at.Source != -1 {
		t.Errorf("имя свёртки держит источник %d", at.Source)
	}
	m.TemplateData = &wizardtemplate.TemplateData{Config: map[string]json.RawMessage{
		"outbounds": json.RawMessage(`[{"type":"direct","tag":"sys"}]`)}}
	if at := finalTagHolders(m)["sys"]; at.Source != 1 {
		t.Errorf("свёртка не собрана, а имя держит источник %d", at.Source)
	}
}

// Память раздачи имён видит переключение пресета, хотя ревизию оно не поднимает.
func TestFinalTagHoldersMemoFollowsPresets(t *testing.T) {
	m := folderTargetsModel()
	m.Revision = 1
	m.Sources[1].Nodes[0].Tag = "ptag"
	m.Sources[0].Replace = &corestate.FolderReplace{Mode: corestate.FolderReplaceManual, Tag: "ptag"}
	ref := &wizardmodels.PresetRefState{Ref: "p"}
	m.PresetRefs = []*wizardmodels.PresetRefState{ref}
	m.TemplateData = &wizardtemplate.TemplateData{Presets: []wizardtemplate.Preset{{ID: "p",
		Outbounds: []wizardtemplate.PresetOutbound{{Mode: "add", Tag: "ptag", Type: "direct"}}}}}
	own := corestate.OwnServer{Link: corestate.NodeLink{FolderID: "01HOME", Tag: "ptag"}, Tag: "ptag", On: true, Source: 1}
	for _, on := range []bool{false, true, false} {
		ref.Enabled = on
		if got := emittedUnder(m)(own); got != on {
			t.Errorf("пресет включён: %v, имя у сервера: %v", on, got)
		}
	}
}
