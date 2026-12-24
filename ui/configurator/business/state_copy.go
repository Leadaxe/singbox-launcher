// File state_copy.go — «Duplicate» над файлом состояния, без окна: POST
// /state/servers/copy и /state/folders/copy Debug API. Копирует тот же код, что
// у пунктов меню; здесь только модель, собранная из состояния, и заданные
// вызовом имена. Пакет debugapi получает эти функции хуком
// (AppController.StateCopies): core не импортирует Конфигуратор.
package business

import (
	"fmt"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// namingModel — модель с тем, от чего зависят занятые имена (ServerNames):
// источники, Направления, пресеты, шаблон под цель.
func namingModel(st *corestate.State, td *template.TemplateData) *wizardmodels.WizardModel {
	m := wizardmodels.NewWizardModel()
	m.TemplateData = td
	m.Target = build.TargetSpecFromState(st)
	m.SyncTemplateToTarget()
	m.Sources = append([]corestate.Source(nil), st.Sources...)
	m.GlobalOutbounds = append([]configtypes.Direction(nil), st.Directions...)
	m.PresetRefs = wizardmodels.SyncStateRulesToPresetRefs(st.Rules)
	m.BumpRevision()
	return m
}

// DuplicateNodeInState — DuplicateNodeAs над состоянием. name пусто — «X #2».
func DuplicateNodeInState(st *corestate.State, td *template.TemplateData, at int, tag, name string) (string, error) {
	m := namingModel(st, td)
	copied, err := DuplicateNodeAs(m, at, tag, name)
	if err != nil {
		return "", err
	}
	st.Sources = m.Sources
	return copied, nil
}

// DuplicateFolderInState — DuplicateFolderWithPrefix над состоянием; at —
// индекс папки. name пусто и prefix nil — умолчания окна «Duplicate folder».
// Заданные имя и префикс не должны быть заняты другим источником. Возвращает
// индекс копии.
func DuplicateFolderInState(st *corestate.State, td *template.TemplateData, at int, name string, prefix *string) (int, error) {
	m := namingModel(st, td)
	if at < 0 || at >= len(m.Sources) {
		return -1, fmt.Errorf("duplicate folder: source index %d out of range", at)
	}
	orig := m.Sources[at]
	origPrefix := ""
	if orig.TagPolicy != nil {
		origPrefix = orig.TagPolicy.Prefix
	}
	name = strings.TrimSpace(name)
	for i := range m.Sources {
		s := &m.Sources[i]
		if name != "" && strings.TrimSpace(s.Name) == name {
			return -1, &stateedit.ConflictError{Msg: fmt.Sprintf("name %q is taken by another folder or subscription", name)}
		}
		if prefix == nil || strings.TrimSpace(*prefix) == "" || s.TagPolicy == nil {
			continue // без префикса папок сколько угодно
		}
		if strings.TrimSpace(s.TagPolicy.Prefix) == strings.TrimSpace(*prefix) {
			return -1, &stateedit.ConflictError{Msg: fmt.Sprintf("tag_prefix %q is taken by %q", *prefix, SourceDisplayName(*s))}
		}
	}
	if name == "" {
		name = NextFolderCopyName(m, orig.Name)
	}
	var newPrefix string
	if prefix != nil {
		newPrefix = *prefix
	} else {
		newPrefix = NextFolderCopyPrefix(m, origPrefix)
	}
	pos, err := DuplicateFolderWithPrefix(m, orig.ID, name, newPrefix)
	if err != nil {
		return -1, err
	}
	st.Sources = m.Sources
	return pos, nil
}
