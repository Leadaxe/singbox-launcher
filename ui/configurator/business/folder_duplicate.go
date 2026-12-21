package business

import (
	"fmt"
	"strings"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// DuplicateFolder — копия папки с её серверами (паритет L×Box, задача 806;
// решение владельца 12.12.2026: «копирования папок с узлами — это просят
// юзеры»). Копия встаёт сразу под оригиналом и возвращается её индекс.
//
// Что в копии:
//   - серверы и авто-узлы — все, по порядку, со всеми полями записи
//     (включённость, тег, origin, тело, личный detour, флаги);
//   - имена серверов — свободные: при той же политике «DE» становится «DE-2»
//     (NODE_LINK.md §3: имя одно на всех своих, выключенных
//     тоже); ссылки внутри копии идут за новым именем;
//   - тег-политика и detour папки — как у оригинала; префикс — тот, что
//     передан в DuplicateFolderWithPrefix (из окна — «X #2», 21.12.2026);
//   - ссылки ВНУТРЬ папки (detour узла или папки на соседа, явный состав и
//     умолчание авто-узла, член «вся папка») указывают на копию; ссылки
//     наружу остаются как были.
//
// Чего в копии нет:
//   - включённости: копия ВЫКЛЮЧЕНА — включённая сразу встала бы во все
//     Направления и группы рядом с оригиналом;
//   - свёртки в группу (replace): имя группы в конфиге одно на группу;
//   - цепочек, стоящих в папке: у цепочки своё имя в конфиге;
//   - каталога Tailscale (state_dir_id): общий каталог сделал бы два узла
//     одной машиной — узел копии входит как новая машина.
//
// Оригинал и внешние ссылки на его серверы не меняются.
func DuplicateFolder(m *wizardmodels.WizardModel, folderID, name string) (int, error) {
	return DuplicateFolderWithPrefix(m, folderID, name, FolderTagPrefix(m, folderID))
}

// DuplicateFolderWithPrefix — то же, с префиксом тегов копии prefix (окно
// «Duplicate folder» подставляет NextFolderCopyPrefix: «X» → «X #2»). С другим
// префиксом имена серверов копии свободны и остаются как у оригинала.
func DuplicateFolderWithPrefix(m *wizardmodels.WizardModel, folderID, name, prefix string) (int, error) {
	if m == nil {
		return -1, fmt.Errorf("duplicate folder: no model")
	}
	idx, err := lookupFolderIndex(m, folderID)
	if err != nil {
		return -1, err
	}
	orig := &m.Sources[idx]
	if orig.Kind != corestate.SourceKindFolder {
		return -1, fmt.Errorf("duplicate folder: %q is not a folder", SourceDisplayName(*orig))
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = orig.Name
	}

	cp := corestate.NewFolderSource(name)
	cp.Enabled = false
	newID := cp.ID
	oldID := orig.ID
	tp := corestate.TagPolicy{}
	if orig.TagPolicy != nil {
		tp = *orig.TagPolicy
	}
	tp.Prefix = prefix
	if !tp.IsZero() {
		cp.TagPolicy = &tp
	}
	// Имена — до ссылок: сосед, на которого ведёт ссылка, может стоять ниже.
	names := autoNamesForServer(m, -1, -1)
	names.policy = cp.TagPolicy
	for _, n := range orig.Nodes {
		if n.Kind != corestate.SourceKindServer && n.Kind != corestate.SourceKindChain {
			names.raw[n.Tag] = NameHolder{Name: n.Tag} // группа имя не меняет
		}
	}
	renamed := map[string]string{}
	for _, n := range orig.Nodes {
		if n.Kind == corestate.SourceKindServer {
			renamed[n.Tag] = names.forNode(&n).Free(n.Tag)
		}
	}
	// own — ссылка без folder_id ведёт в саму папку (член группы, §5.1 № 8).
	follow := func(l corestate.NodeLink, own bool) corestate.NodeLink {
		inside := oldID != "" && strings.TrimSpace(l.FolderID) == oldID
		if inside {
			l.FolderID = newID
		}
		if tag := renamed[l.Tag]; tag != "" && (inside || own && strings.TrimSpace(l.FolderID) == "") {
			l.Tag = tag
		}
		return l
	}
	if orig.Detour != nil {
		d := follow(*orig.Detour, false)
		cp.Detour = &d
	}
	for _, n := range orig.Nodes {
		if n.Kind == corestate.SourceKindChain {
			continue // у цепочки своё имя в конфиге — остаётся в оригинале
		}
		c := cloneCanonicalNodeForMove(n)
		if tag := renamed[n.Tag]; tag != "" {
			c.Tag = tag
		}
		c.StateDirID = ""
		if NodeIsTailscale(&c) {
			reseedTailscaleStateDir(&c)
		}
		if c.Detour != nil {
			d := follow(*c.Detour, false)
			c.Detour = &d
		}
		if c.Group != nil {
			for i := range c.Group.Members {
				c.Group.Members[i] = follow(c.Group.Members[i], true)
			}
			if c.Group.Default != nil {
				d := follow(*c.Group.Default, true)
				c.Group.Default = &d
			}
		}
		cp.Nodes = append(cp.Nodes, c)
	}

	pos := idx + 1
	m.Sources = append(m.Sources, corestate.Source{})
	copy(m.Sources[pos+1:], m.Sources[pos:])
	m.Sources[pos] = cp
	InvalidateNodePool(m)
	return pos, nil
}
