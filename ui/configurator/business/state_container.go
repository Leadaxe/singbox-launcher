// File state_container.go — правка папки и подписки над файлом состояния, без
// окна: PATCH /state/folders и /state/subscriptions Debug API. Последствия те же,
// что у Save окна источника (tabs.mergeEditedSourceIntoModel): каталоги узлов
// Tailscale остаются на месте, ссылки на свёртку и цели правил идут за новым
// именем, занятые имена серверов папки заменяются свободными.
package business

import (
	"fmt"
	"strconv"
	"strings"

	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// DefaultReplaceTag — тег замены по умолчанию для источника: его префикс
// тегов плюс `select`, а при пустом префиксе — позиционный `<номер>:`.
//
// Формула та же, что материализовала миграция v6→v7: у пользователя,
// пришедшего со свёрткой, тег остаётся прежним, и его правила не теряют цель.
func DefaultReplaceTag(p *wizardmodels.Source, sourceIndex int) string {
	prefix := ""
	if p != nil && p.TagPolicy != nil {
		prefix = strings.TrimSpace(p.TagPolicy.Prefix)
	}
	if prefix == "" {
		prefix = strconv.Itoa(sourceIndex+1) + ":"
	}
	return prefix + "select"
}

// PatchContainerInState меняет присланные поля папки или подписки — записи at.
// affected — где переписаны ссылки, warnings — что сохранено, но не подействует.
func PatchContainerInState(st *corestate.State, td *template.TemplateData, at int, fields stateedit.Fields) (affected, warnings []string, err error) {
	m := namingModel(st, td)
	if at < 0 || at >= len(m.Sources) {
		return nil, nil, fmt.Errorf("source index %d out of range", at)
	}
	live := &m.Sources[at]
	edited := live.Clone()
	warnings, err = stateedit.PatchContainer(stateedit.ContainerFrom{
		State: st, Template: td, At: at, DefaultFoldTag: DefaultReplaceTag,
	}, &edited, fields)
	if err != nil {
		return nil, nil, err
	}
	before := live.Replace
	if err := foldTagsFree(m, at, before, edited.Replace); err != nil {
		return nil, nil, err
	}
	targets := func(decide rootRefDecide) (rules, dns []string) {
		rules, _, dns = corestate.EditTargetNames(st, false, decide)
		return rules, dns
	}
	affected = retargetAfterFolderTagPolicy(m, targets, func() {
		FreezeTailscaleStateDirsForTagPolicy(live, live.TagPolicy, edited.TagPolicy)
		edited.Nodes = live.Nodes
		m.Sources[at] = edited
	})
	st.Sources = m.Sources
	return appendUniqueAll(affected, corestate.RenameRootNames(st, corestate.FoldRenames(before, edited.Replace))), warnings, nil
}

// FinalTargetsInState — FinalTargetOptions над состоянием: что окно предлагает в
// списке Default direction.
func FinalTargetsInState(st *corestate.State, td *template.TemplateData) []string {
	return FinalTargetOptions(namingModel(st, td))
}

// foldTagsFree — новые теги свёртки никто другой не носит. Окно о занятом теге
// предупреждает у поля; здесь поля нет, поэтому отказ.
func foldTagsFree(m *wizardmodels.WizardModel, at int, before, after *corestate.FolderReplace) error {
	had := map[string]bool{}
	for _, tag := range replaceTagsOf(&corestate.Source{Replace: before}) {
		had[tag] = true
	}
	for _, tag := range replaceTagsOf(&corestate.Source{Replace: after}) {
		if had[tag] {
			continue
		}
		if err := stateedit.AutoNameRefusal(m.GlobalOutbounds, tag, "replace.tag"); err != nil {
			return err
		}
		if owner := ReplaceTagOwner(m, at, tag); owner != "" {
			return &stateedit.FieldError{Field: "replace.tag", Msg: fmt.Sprintf(
				"tag %q is already used by a %s: choose another replace.tag. Nothing was changed", tag, owner)}
		}
	}
	return nil
}
