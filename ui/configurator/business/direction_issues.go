// File direction_issues.go — настройки Направлений модели, которые сборка не
// выполнит (config.DirectionIssues): строке списка и окну Направления.
package business

import (
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/stateedit"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// HasFolded — есть ли включённая папка или подписка, показанная одной группой:
// только ради неё судить Направления нужно по собранному пулу узлов.
func HasFolded(model *wizardmodels.WizardModel) bool {
	if model == nil {
		return false
	}
	for i := range model.Sources {
		if s := &model.Sources[i]; s.Enabled && len(replaceTagsOf(s)) > 0 {
			return true
		}
	}
	return false
}

// ModelDirectionIssues — по тегу Направления. Пул узлов ещё не собран — судятся
// только выражения.
func ModelDirectionIssues(model *wizardmodels.WizardModel) map[string][]config.DirectionIssue {
	if model == nil {
		return nil
	}
	return directionIssuesOf(model, build.ResolveDirections(model.GlobalOutbounds, model.TemplateData, model.Target))
}

// SavedDirectionNotice — что сказать после сохранения Направления tag: его отбор
// или сервер по умолчанию называет сервер папки, показанной одной группой. Пусто —
// нечего. Пул узлов при нужде собирается.
func SavedDirectionNotice(model *wizardmodels.WizardModel, tag string) string {
	if !HasFolded(model) {
		return ""
	}
	if model.NodePool == nil {
		if _, err := RebuildNodePool(model); err != nil {
			return ""
		}
	}
	for _, issue := range ModelDirectionIssues(model)[tag] {
		if issue.Folded() {
			return issue.Text(true)
		}
	}
	return ""
}

// EmptyDirectionIssues — используемые Направления снимка модели, в которых сборка не
// оставит серверов. Собирает состав групп: звать не из UI-потока.
func EmptyDirectionIssues(snapshot *wizardmodels.WizardModel) map[string]config.DirectionIssue {
	if snapshot == nil || snapshot.TemplateData == nil {
		return nil
	}
	return stateedit.EmptyDirectionIssues(linkState(snapshot), snapshot.TemplateData)
}

func directionIssuesOf(model *wizardmodels.WizardModel, dirs []config.Direction) map[string][]config.DirectionIssue {
	var proxies []config.ProxySource
	var nodes []*config.ParsedNode
	if model.NodePool != nil && HasFolded(model) {
		nodes, proxies = model.NodePool, model.AsParserConfig().ParserConfig.Proxies
	}
	out := map[string][]config.DirectionIssue{}
	for i := range dirs {
		if !dirs[i].Disabled {
			out[dirs[i].Tag] = config.DirectionIssues(dirs[i], nodes, proxies)
		}
	}
	return out
}
