// File fold_targets.go — свёрнутая папка или подписка как цель правила и
// DNS-сервера (SPEC 205 §14): что предлагает список и куда переходят цели, когда
// группа исчезает. Цель — `replace.tag`, корневое имя; за переименованием ведёт
// RenameFoldRefs.
package business

import (
	"strconv"
	"strings"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/icons"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// FoldRuleTarget — группа источника, которую можно выбрать целью.
type FoldRuleTarget struct {
	// Tag — имя группы; у режима both — селектора, TwinTag — его автогруппы, она
	// целью не предлагается.
	Tag, TwinTag string
	Source       *wizardmodels.Source
}

// FoldRuleTargets — группы включённых источников в порядке Sources. Не
// предлагаются: группа, которую сборка не построит (имя занято), и источник без
// включённых серверов.
func FoldRuleTargets(model *wizardmodels.WizardModel) []FoldRuleTarget {
	var out []FoldRuleTarget
	for _, g := range ReplaceGroupTargets(model, LinkHolder{}) {
		if src := &model.Sources[g.Source]; stateedit.FoldServers(src) > 0 {
			out = append(out, FoldRuleTarget{Tag: g.Tag, TwinTag: g.TwinTag, Source: src})
		}
	}
	return out
}

// foldTargetName — имя в строке и в закрытом поле: выбирают саму папку, а имя её
// группы бывает вида «3:select».
func foldTargetName(t FoldRuleTarget) string {
	if name := strings.TrimSpace(SourceDisplayName(*t.Source)); name != "" {
		return name
	}
	return t.Tag
}

// foldTargetDetail — вид группы справа: режим и число серверов, как у авто-группы;
// имя группы — следом, если источник зовётся иначе.
func foldTargetDetail(t FoldRuleTarget) string {
	r := t.Source.Replace
	mark, mode := icons.MarkManual, "selector" // l10n-exempt: group type, as in the Servers list
	switch r.Mode {
	case corestate.FolderReplaceAuto:
		raw := ""
		if r.Strategy != nil {
			raw = r.Strategy.Mode
		}
		mark, mode = autoModeLabel(raw)
	case corestate.FolderReplaceBoth:
		mode = "selector + auto" // l10n-exempt: group type
	}
	detail := mark + " " + mode + " · " + strconv.Itoa(stateedit.FoldServers(t.Source))
	if foldTargetName(t) != t.Tag {
		detail += " · " + t.Tag
	}
	return detail
}

// GoneTargets — имена целей, которых не станет: Tags — все, Root — корневые из
// них: на них бывает и маршрут по умолчанию.
type GoneTargets struct {
	Tags, Root map[string]bool
}

// FoldTargetsGone — цели группы источника at, если его свёртка станет after; nil —
// её снимают или источник удаляют.
func FoldTargetsGone(m *wizardmodels.WizardModel, at int, after *corestate.FolderReplace) GoneTargets {
	if m == nil {
		return GoneTargets{}
	}
	gone := stateedit.FoldTagsGone(m.Sources, m.GlobalOutbounds, m.TemplateData, at, after)
	return GoneTargets{Tags: gone, Root: gone}
}

// ContainerTargetsGone — цели, которые уходят с удалением источника at вместе с его
// узлами: его группа и, у папки, её серверы.
func ContainerTargetsGone(m *wizardmodels.WizardModel, at int) GoneTargets {
	gone := FoldTargetsGone(m, at, nil)
	if m == nil || at < 0 || at >= len(m.Sources) || m.Sources[at].Kind != corestate.SourceKindFolder {
		return gone
	}
	all := FolderServerTargets(m, strings.TrimSpace(m.Sources[at].ID), "")
	for tag := range gone.Root {
		all[tag] = true
	}
	return GoneTargets{Tags: all, Root: gone.Root}
}

// Named — правила, маршрут по умолчанию и DNS-серверы, чья цель уходит. Модель не
// меняется.
func (g GoneTargets) Named(m *wizardmodels.WizardModel) (rules []string, final bool, dns []string) {
	rules, dns = TargetsNamed(m, g.Tags)
	if m != nil && len(g.Root) > 0 {
		_, final, _ = editDirectionTargets(m, namedOnly(g.Root))
	}
	return rules, final, dns
}

// Switch переводит их на target.
func (g GoneTargets) Switch(m *wizardmodels.WizardModel, target string) {
	SwitchTargets(m, g.Tags, target)
	target = strings.TrimSpace(target)
	if m == nil || target == "" || g.Root[target] {
		return
	}
	editDirectionTargets(m, func(name string) (string, rootRefAction) {
		if g.Root[name] {
			return target, rootRefRename
		}
		return name, rootRefMiss
	})
}
