// File folder_targets.go — какой сервер назван целью правила и detour
// DNS-сервера файла (BACKUP.md §3, SPEC 205 §13).
package backup

import (
	"encoding/json"
	"strings"

	"singbox-launcher/core/state"
	"singbox-launcher/internal/textnorm"
)

// landedFolderServer — сервер папки файла и то, чем он стал здесь.
type landedFolderServer struct {
	forms []string       // имена сервера в файле (fileFinalForms)
	here  state.NodeLink // адрес здесь
	on    bool           // в файле включены и он, и его папка
}

// fileFinalForms — финальные теги, под которыми сервер папки мог стоять в
// файле: лаунчер склеивает префикс с тегом вплотную, LxBox — через пробел.
// Политика с переменными имён не даёт (state.NodeLinkFinalTag).
func fileFinalForms(policy *state.TagPolicy, raw string) []string {
	tight, ok := state.NodeLinkFinalTag(policy, raw)
	if !ok {
		return nil
	}
	if policy == nil || policy.Prefix == "" {
		return []string{tight}
	}
	spaced := *policy
	spaced.Prefix += " "
	if form, ok := state.NodeLinkFinalTag(&spaced, raw); ok && form != tight {
		return []string{tight, form}
	}
	return []string{tight}
}

// targetResult — чем кончился поиск цели файла.
type targetResult int

const (
	targetFound     targetResult = iota
	targetUnknown                // такого имени здесь нет
	targetAmbiguous              // сервер папки файла, но неясно какой
)

// reason — Warning.Reason кода backup_unknown_outbound.
func (r targetResult) reason() string {
	if r == targetAmbiguous {
		return TargetReasonAmbiguous
	}
	return TargetReasonNotFound
}

// importTargets ищет цель файла: корневые имена файла, серверы его папок,
// имена приёмника — в этом порядке (BACKUP.md §3). Найденный в файле сервер
// называется здешним именем. Имена приёмника последние:
// иначе правило молча ушло бы на здешний сервер, случайно названный так же.
type importTargets struct {
	fileRoot map[string]bool
	// rootServer — корневой сервер файла: его тег там → тег здесь.
	rootServer map[string]string
	// folder — имя сервера папки в файле → финальный тег здесь; "" — неясно,
	// какой это сервер.
	folder map[string]string
	known  tagSet
}

func newImportTargets(opts ImportOptions, s *state.State, dec *decodedFile, merged *mergedInfo, root []string) *importTargets {
	t := &importTargets{folder: map[string]string{}, rootServer: map[string]string{}}

	// Корневые имена файла — по самому файлу, без имён приёмника.
	var fileSources state.State
	for i := range dec.Sources {
		fileSources.Sources = append(fileSources.Sources, dec.Sources[i].Src)
	}
	t.fileRoot = importRootNames(opts, dec, &fileSources)
	for _, item := range dec.Sources {
		if item.Folder == "" && (item.Kind == decodedServer || item.Kind == decodedChain) {
			tag := strings.TrimSpace(item.Src.NodeTagOrLabel())
			if tag == "" || t.fileRoot[tag] {
				continue // имя объявлено Направлением, свёрткой или узлом выше
			}
			t.fileRoot[tag] = true
			if here := merged.landed.roots[item.Src.NodeTagOrLabel()]; here != "" {
				t.rootServer[tag] = here
			}
		}
	}

	own := state.OwnServers(s.Sources)
	at := map[state.NodeLink]int{}
	var all []string
	for _, name := range root {
		// Имя, которое узлу файла дало слияние, файлу не принадлежит.
		if !merged.landed.renamedRoots[name] {
			all = append(all, name)
		}
	}
	for i, o := range own {
		if !o.InFolder() {
			continue
		}
		at[o.Link] = i
		if !merged.landed.renamed[o.Link] {
			all = append(all, o.Tag)
		}
	}
	if len(root) > 0 { // корневых имён нет — проверять нечем
		t.known = newTagSet(all)
	}

	hereRoot := importRootNames(opts, dec, s)
	for i := range s.Sources {
		if k := s.Sources[i].Kind; k == state.SourceKindChain || k == state.SourceKindAuto {
			hereRoot[strings.TrimSpace(s.Sources[i].NodeTagOrLabel())] = true
		}
	}
	byForm := map[string][]landedFolderServer{}
	for _, srv := range merged.landed.folderServers {
		for _, form := range srv.forms {
			byForm[form] = append(byForm[form], srv)
		}
	}
	for form, hits := range byForm {
		t.folder[form] = ""
		hit, ok := onlyFileServer(hits)
		if !ok {
			continue
		}
		i, ok := at[hit.here]
		if ok && !hereRoot[own[i].Tag] && !state.HasNamesake(own, i) {
			t.folder[form] = own[i].Tag
		}
	}
	return t
}

// onlyFileServer — единственный сервер под именем файла. Выключенные рядом с
// единственным включённым не считаются, как и у тёзок (NODE_LINK.md §9.2):
// так в файле стоит копия папки. Один выключенный — он и есть; несколько, и
// все выключены, — неясно какой.
func onlyFileServer(hits []landedFolderServer) (landedFolderServer, bool) {
	if len(hits) == 1 {
		return hits[0], true
	}
	var on []landedFolderServer
	for _, h := range hits {
		if h.on {
			on = append(on, h)
		}
	}
	if len(on) != 1 {
		return landedFolderServer{}, false
	}
	return on[0], true
}

// resolve — имя цели файла здесь.
func (t *importTargets) resolve(name string) (string, targetResult) {
	if here := t.rootServer[strings.TrimSpace(name)]; here != "" && !reservedTargetLiteral(name) {
		return here, targetFound
	}
	key := textnorm.NormalizeProxyDisplay(strings.TrimSpace(name))
	if !t.fileRoot[strings.TrimSpace(name)] && !reservedTargetLiteral(name) {
		if here, ok := t.folder[key]; ok {
			if here == "" {
				return name, targetAmbiguous
			}
			return here, targetFound
		}
	}
	if !t.isKnown(name) {
		return name, targetUnknown
	}
	return name, targetFound
}

// isKnown — есть ли такая цель у приёмника; проверять нечем — есть.
func (t *importTargets) isKnown(name string) bool {
	return t.known.empty() || t.known.has(name)
}

// retargetRuleBody ставит здешние имена в `outbound` тела-объекта или каждой
// части тела-массива. Тело без таких целей возвращается теми же байтами;
// ambiguous — первая цель, по которой не понять, какой сервер выбран.
func retargetRuleBody(raw json.RawMessage, targets *importTargets) (out json.RawMessage, ambiguous string) {
	var body interface{}
	if len(raw) == 0 || json.Unmarshal(raw, &body) != nil {
		return raw, ""
	}
	parts, ok := body.([]interface{})
	if !ok {
		parts = []interface{}{body}
	}
	changed := false
	for _, p := range parts {
		m, _ := p.(map[string]interface{})
		name, _ := m["outbound"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}
		switch now, found := targets.resolve(name); {
		case found == targetAmbiguous && ambiguous == "":
			ambiguous = name
		case found == targetFound && now != name:
			m["outbound"] = now
			changed = true
		}
	}
	if !changed {
		return raw, ambiguous
	}
	enc, err := json.Marshal(body)
	if err != nil {
		return raw, ambiguous
	}
	return enc, ambiguous
}
