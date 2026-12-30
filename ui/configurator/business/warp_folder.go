package business

// warp_folder.go — папка WARP быстрого старта (SPEC 191): новая папка на
// прогон, свёрнутая в группу автовыбора; «Try again» досыпает узел в ту же
// папку.

import (
	"fmt"
	"strings"

	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/warp"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// AddWarpQuickStartNodes кладёт узлы прогона в папку folderID; пусто или такой папки
// уже нет — новая папка «WARP» (« 2», « 3»… если имя или тег заняты). Возвращает ID
// папки и имена узлов в ней по порядку, "" — не лёг (stateedit.WarpNodesThatFit).
func AddWarpQuickStartNodes(m *wizardmodels.WizardModel, folderID string, nodes []warp.QuickNode) (string, []string, error) {
	if m == nil {
		return "", nil, fmt.Errorf("warp: model is nil")
	}
	idx, created := -1, false
	for i := range m.Sources {
		if folderID != "" && m.Sources[i].ID == folderID && m.Sources[i].Kind == wizardmodels.SourceKindFolder {
			idx = i
		}
	}
	if idx < 0 {
		m.Sources = append(m.Sources, stateedit.NewWarpFolder(stateedit.WarpFolderName(m.Sources, func(tag string) bool {
			return ReplaceTagOwner(m, len(m.Sources), tag) != ""
		})))
		idx, created = len(m.Sources)-1, true
		folderID = m.Sources[idx].ID
	}
	fit, uris := stateedit.WarpNodesThatFit(&m.Sources[idx], nodes)
	if len(uris) > 0 {
		res, err := AppendNodesToFolder(m, folderID, strings.Join(uris, "\n"), "")
		if err == nil && res.Added != len(uris) {
			err = fmt.Errorf("warp: %d of %d nodes were added", res.Added, len(uris))
		}
		if err != nil {
			// Папка, заведённая этим вызовом, без узлов не остаётся: «Try again»
			// заведёт её заново, а не «WARP 2» рядом с пустой.
			if created && res.Added == 0 {
				m.Sources = m.Sources[:len(m.Sources)-1]
				return "", nil, err
			}
			return folderID, nil, err
		}
	}
	names := autoNamesForServer(m, idx, -1)
	tags := stateedit.ArrangeWarpFolder(&m.Sources[idx], nodes, fit, func(tag string) bool { return names.Suggest(tag) != tag })
	return folderID, tags, nil
}
