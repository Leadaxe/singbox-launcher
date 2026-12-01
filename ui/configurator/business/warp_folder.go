package business

// warp_folder.go — папка WARP быстрого старта (SPEC 191): новая папка на
// прогон, свёрнутая в группу автовыбора; «Try again» досыпает узел в ту же
// папку.

import (
	"fmt"
	"strconv"
	"strings"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// AddWarpQuickStartNodes кладёт узлы по ссылкам uris в папку folderID; пустой
// folderID — новая папка «WARP» (« 2», « 3»… если имя или тег заняты) с видом
// Auto. Возвращает ID папки.
func AddWarpQuickStartNodes(m *wizardmodels.WizardModel, folderID string, uris []string) (string, error) {
	if m == nil {
		return "", fmt.Errorf("warp: model is nil")
	}
	if len(uris) == 0 {
		return folderID, nil
	}
	created := false
	if strings.TrimSpace(folderID) == "" {
		name := nextWarpFolderName(m)
		folder := corestate.NewFolderSource(name)
		folder.Replace = &corestate.FolderReplace{Mode: corestate.FolderReplaceAuto, Tag: name}
		m.Sources = append(m.Sources, folder)
		folderID = folder.ID
		created = true
	}
	res, err := AppendNodesToFolder(m, folderID, strings.Join(uris, "\n"), "")
	if err == nil && res.Added != len(uris) {
		err = fmt.Errorf("warp: %d of %d nodes were added", res.Added, len(uris))
	}
	if err != nil {
		// Папка, заведённая этим вызовом, без узлов не остаётся: «Try again»
		// заведёт её заново, а не «WARP 2» рядом с пустой.
		if created && res.Added == 0 {
			m.Sources = m.Sources[:len(m.Sources)-1]
			return "", err
		}
		return folderID, err
	}
	return folderID, nil
}

// nextWarpFolderName — «WARP», затем «WARP 2»…: свободно и имя контейнера, и
// тег свёртки (он живёт в корневом пространстве тегов).
func nextWarpFolderName(m *wizardmodels.WizardModel) string {
	used := map[string]bool{}
	for _, s := range m.Sources {
		if n := strings.TrimSpace(s.Name); n != "" {
			used[n] = true
		}
	}
	for i := 1; ; i++ {
		name := "WARP"
		if i > 1 {
			name += " " + strconv.Itoa(i)
		}
		if used[name] || ReplaceTagOwner(m, len(m.Sources), name) != "" {
			continue
		}
		return name
	}
}
