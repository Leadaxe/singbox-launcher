// Package business — отказ сохранить ссылку, которая увела бы трафик не туда:
// круг, сервер через цепочку, основное Направление без серверов, цепочка,
// которую сборка снимет. Проверка — та же, что у Debug API
// (stateedit.LinkGuard), по текущей, ещё не сохранённой модели.
package business

import (
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// MainDirectionTags — главные Направления модели: обязательные по шаблону и
// включённые.
func MainDirectionTags(model *wizardmodels.WizardModel) []string {
	if model == nil || model.TemplateData == nil {
		return nil
	}
	required := model.TemplateData.RequiredOutboundTags()
	var out []string
	for i := range model.GlobalOutbounds {
		d := &model.GlobalOutbounds[i]
		if !d.Disabled && required[d.Tag] {
			out = append(out, d.Tag)
		}
	}
	return out
}

// linkState — модель окна формой состояния для проверки ссылок. На диск не идёт.
func linkState(model *wizardmodels.WizardModel) *corestate.State {
	wizardmodels.ReconcileRuleOrder(model)
	view := rootRefsView(model)
	if t := model.Target.Normalized(); t.IsRemote() {
		view.Target, view.TargetPlatform, view.TargetArch = t.Target, t.GOOS, t.GOARCH
	}
	return view
}

// LinkRefusal — почему правку before → after сохранять нельзя, на языке окна;
// пусто — можно. sets — правка ставит ссылки, а не только включает запись.
func LinkRefusal(before, after *wizardmodels.WizardModel, sets bool) string {
	if before == nil || after == nil || before.TemplateData == nil {
		return ""
	}
	field := ""
	if sets {
		field = stateedit.DetourField
	}
	r := stateedit.WatchLinks(linkState(before), before.TemplateData, field).Refusal(linkState(after))
	if r == nil {
		return ""
	}
	return r.Text(true)
}

// SwitchOnRefusal — LinkRefusal для галки: turnOn включает запись в копии
// модели, сама модель не меняется.
func SwitchOnRefusal(m *wizardmodels.WizardModel, turnOn func(after *wizardmodels.WizardModel)) string {
	if m == nil {
		return ""
	}
	after := modelCopyForEdit(m)
	turnOn(after)
	return LinkRefusal(m, after, false)
}

// RelinkRefusal — LinkRefusal для правки, которая переносит или добавляет записи
// вместе с их ссылками: edit делается над снимком модели. Круг, который в модели
// уже есть, под новыми именами читался бы новым, поэтому при нём отказа нет.
func RelinkRefusal(m *wizardmodels.WizardModel, edit func(after *wizardmodels.WizardModel)) string {
	if m == nil {
		return ""
	}
	after := m.Snapshot()
	edit(after)
	return relinkRefusal(m, after)
}

func relinkRefusal(before, after *wizardmodels.WizardModel) string {
	refusal := LinkRefusal(before, after, false)
	if refusal == "" {
		return ""
	}
	empty := modelCopyForEdit(before)
	empty.Sources, empty.GlobalOutbounds = nil, nil
	if LinkRefusal(empty, before, false) != "" {
		return ""
	}
	return refusal
}

// DirectionRefusal — LinkRefusal для сохранения Направления d, открытого под
// тегом originalTag (пусто — новое). Судится под прежним тегом: ссылки на новый
// перепишет само переименование.
func DirectionRefusal(m *wizardmodels.WizardModel, originalTag string, d configtypes.Direction) string {
	if m == nil {
		return ""
	}
	after := modelCopyForEdit(m)
	at := -1
	for i := range after.GlobalOutbounds {
		if originalTag != "" && after.GlobalOutbounds[i].Tag == originalTag {
			at = i
		}
	}
	if at < 0 {
		after.GlobalOutbounds = append(after.GlobalOutbounds, d)
	} else {
		d.Tag = originalTag
		after.GlobalOutbounds[at] = d
	}
	return LinkRefusal(m, after, true)
}

// WatchFolds запоминает модель до правки. Ответ — функция: что по её итогам станет с
// группами папок и подписок, чьи серверы подключаются через Направление или группу с
// этой же группой (stateedit.FoldWatch), на языке окна; пусто — говорить не о чем.
func WatchFolds(before *wizardmodels.WizardModel) func(after *wizardmodels.WizardModel) string {
	if before == nil || before.TemplateData == nil {
		return func(*wizardmodels.WizardModel) string { return "" }
	}
	was := modelCopyForEdit(before)
	return func(after *wizardmodels.WizardModel) string {
		if after == nil {
			return ""
		}
		folded := false
		for i := range after.Sources {
			folded = folded || after.Sources[i].Replace != nil
		}
		if !folded {
			return ""
		}
		return strings.Join(stateedit.WatchFolds(linkState(was), was.TemplateData).Notices(linkState(after), true), "\n\n")
	}
}

// ChainGraphEntries — граф текущей модели в форме конфига для проверки цепочки в
// редакторе (config.ChainEditProblems).
func ChainGraphEntries(m *wizardmodels.WizardModel) []map[string]interface{} {
	if m == nil || m.TemplateData == nil {
		return nil
	}
	return build.NewLinkGraph(linkState(m), m.TemplateData, false).ChainEntries()
}

func modelCopyForEdit(m *wizardmodels.WizardModel) *wizardmodels.WizardModel {
	after := *m
	after.Sources = append([]corestate.Source(nil), m.Sources...)
	for i := range after.Sources {
		after.Sources[i].Nodes = append([]corestate.Node(nil), after.Sources[i].Nodes...)
	}
	after.GlobalOutbounds = append([]configtypes.Direction(nil), m.GlobalOutbounds...)
	return &after
}

// ModelWithSourceEdit — копия модели для проверки до сохранения: запись idx
// заменена на edited. Исходная модель не меняется (срез записей свой).
func ModelWithSourceEdit(m *wizardmodels.WizardModel, idx int, edited corestate.Source) *wizardmodels.WizardModel {
	if m == nil || idx < 0 || idx >= len(m.Sources) {
		return nil
	}
	after := *m
	after.Sources = append([]corestate.Source(nil), m.Sources...)
	after.Sources[idx] = edited
	return &after
}

// ModelWithNodeEdit — то же для узла по ссылке link (узел контейнера или
// верхний узел). nil — узла нет.
func ModelWithNodeEdit(m *wizardmodels.WizardModel, link corestate.NodeLink, node corestate.Node) *wizardmodels.WizardModel {
	if m == nil {
		return nil
	}
	after := modelCopyForEdit(m)
	live := NodeByLink(after, link)
	if live == nil {
		return nil
	}
	*live = node
	return after
}
