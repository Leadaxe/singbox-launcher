// File folder_server_targets.go — сервер папки как цель правила и detour
// DNS-сервера (SPEC 205 §13): какие предлагаются и как цели идут за сервером.
//
// Цель — строка с финальным тегом, поэтому её меняет всякая операция над
// финальным тегом: переименование сервера, правка префикса папки, перенос.
// Операция снимает свои серверы ДО правки (captureOwnServers), а после неё
// цели переписываются одним проходом по карте «старый тег → новый».
package business

import (
	"singbox-launcher/internal/textnorm"
	"strings"

	"singbox-launcher/core/config"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// FolderRuleTarget — сервер папки, который можно выбрать целью.
type FolderRuleTarget struct {
	Tag    string
	Folder *wizardmodels.Source
	Node   *corestate.Node
}

// FolderRuleTargets — серверы включённых папок, годные в цели, в порядке
// Sources и состава папки. Не предлагаются: выключенный, группа и цепочка
// папки, носитель имени Направления, свёртки или корневого узла, тёзка
// другого своего сервера, узел, чей тег на сборке получит суффикс.
func FolderRuleTargets(model *wizardmodels.WizardModel) []FolderRuleTarget {
	if model == nil {
		return nil
	}
	targets := corestate.FolderTargets(model.Sources)
	if len(targets) == 0 {
		return nil
	}
	owners := ModelTagOwners(model)
	emitted := emittedUnder(model)
	var out []FolderRuleTarget
	for _, o := range corestate.OwnServers(model.Sources) {
		if !o.InFolder() || !o.On || owners[o.Tag] != "" {
			continue
		}
		if _, ok := targets[o.Tag]; !ok || !emitted(o) {
			continue
		}
		f := &model.Sources[o.Source]
		if len(f.Nodes[o.Node].Body) == 0 {
			continue
		}
		out = append(out, FolderRuleTarget{Tag: o.Tag, Folder: f, Node: &f.Nodes[o.Node]})
	}
	return out
}

// FolderServerTag — тег сервера папки, в том числе выключенного.
func FolderServerTag(model *wizardmodels.WizardModel, tag string) bool {
	tag = strings.TrimSpace(tag)
	if model == nil || tag == "" {
		return false
	}
	for _, o := range corestate.OwnServers(model.Sources) {
		if o.InFolder() && o.Tag == tag {
			return true
		}
	}
	return false
}

// emittedUnder — выпустит ли сборка сервер под его тегом, без суффикса. Пул
// узлов построен — по нему, иначе — по раздаче тегов той же эмиссией.
func emittedUnder(model *wizardmodels.WizardModel) func(corestate.OwnServer) bool {
	if len(model.NodePool) > 0 {
		final := map[ownServerKey]string{}
		for _, n := range model.NodePool {
			if n != nil && n.CanonicalLink.Tag != "" {
				final[ownServerKey{strings.TrimSpace(n.CanonicalLink.FolderID), n.CanonicalLink.Tag}] = n.Tag
			}
		}
		return func(o corestate.OwnServer) bool { return final[keyOfLink(o.Link)] == o.Tag }
	}
	holders := memoTagHolders(model)
	return func(o corestate.OwnServer) bool { return !heldEarlier(holders, o) }
}

// memoTagHolders — finalTagHolders с памятью до следующей правки модели.
func memoTagHolders(model *wizardmodels.WizardModel) map[string]config.FinalNodeTag {
	// Списки целей собирает каждая строка правил, а проход идёт по всем узлам:
	// до следующей правки модели он один. Ревизия 0 — модель ещё без счёта.
	// Теги групп пресетов — в ключе: не всякая правка пресета поднимает
	// ревизию.
	presets := strings.Join(collectActivePresetOutboundTags(model), "\x00")
	holders := model.FinalTagHoldersMemo
	if holders == nil || model.Revision == 0 || model.FinalTagHoldersMemoRev != model.Revision ||
		model.FinalTagHoldersMemoPresets != presets {
		holders = finalTagHolders(model)
		model.FinalTagHoldersMemo, model.FinalTagHoldersMemoRev = holders, model.Revision
		model.FinalTagHoldersMemoPresets = presets
	}
	return holders
}

// templateSystemTags — теги шаблона, с которыми свёртка проигрывает спор за
// имя, — те же, что у сборки. Группы пресетов сюда не входят: они уже стоят
// Направлениями (namingParserConfig).
func templateSystemTags(model *wizardmodels.WizardModel) []string {
	return model.TemplateData.SystemOutboundTags()
}

// finalTagHolders — кому сборка отдаст каждый финальный тег. Построенная
// свёртка стоит раньше всех источников: Source = -1.
func finalTagHolders(model *wizardmodels.WizardModel) map[string]config.FinalNodeTag {
	nodes, replaces := config.FinalNodeTags(namingParserConfig(model), templateSystemTags(model))
	out := make(map[string]config.FinalNodeTag, len(nodes)+len(replaces))
	for _, tag := range replaces {
		out[tag] = config.FinalNodeTag{Tag: tag, Source: -1}
	}
	for _, n := range nodes {
		out[n.Tag] = n
	}
	return out
}

// ownServerKey — адрес сервера для карт.
type ownServerKey struct{ folderID, tag string }

func (r nodeContainerRef) key() ownServerKey { return ownServerKey{r.folderID, r.tag} }

func keyOfLink(l corestate.NodeLink) ownServerKey {
	return ownServerKey{strings.TrimSpace(l.FolderID), l.Tag}
}

// heldEarlier — финальный тег сервера займёт свёртка или узел, стоящий выше.
func heldEarlier(holders map[string]config.FinalNodeTag, o corestate.OwnServer) bool {
	at, ok := holders[o.Tag]
	return ok && (at.Source < o.Source || at.Source == o.Source && o.InFolder() && at.Raw != o.Link.Tag)
}

// captureOwnServers — свои серверы до правки (для retargetOwnServers).
func captureOwnServers(m *wizardmodels.WizardModel) []corestate.OwnServer {
	if m == nil {
		return nil
	}
	return corestate.OwnServers(m.Sources)
}

// retargetOwnServers ведёт цели правил и DNS за серверами, чей финальный тег
// сменила правка; зовётся ПОСЛЕ неё. relinked — серверы, у которых сменился
// адрес: старый → новый. Возвращает имена задетых правил и DNS-серверов.
//
// Цель остаётся на старом теге, когда вести её некуда или неясно за кем:
// прежний тег сервера папки носил ещё один свой сервер, прежний тег носит
// другая цель, новый — занят.
// Не носит прежний тег больше никто — такое правило или DNS-сервер тоже
// называется, с пометкой: правилу без цели список поставит умолчание, и
// узнать об этом пользователь обязан сейчас. Переименование корневого сервера ведёт
// RenameRootNodeRefs: у корневого имени ссылок больше.
func retargetOwnServers(m *wizardmodels.WizardModel, before []corestate.OwnServer, relinked map[ownServerKey]ownServerKey) []string {
	return retargetOwnServersIn(m, modelTargets(m), before, relinked)
}

// targetNames — обход целей правил и DNS-серверов: у окна они в модели, у
// Debug API — в состоянии. Возвращает имена задетых.
type targetNames func(decide rootRefDecide) (rules, dns []string)

func modelTargets(m *wizardmodels.WizardModel) targetNames {
	return func(decide rootRefDecide) (rules, dns []string) { return editRuleAndDNSTargets(m, decide) }
}

func retargetOwnServersIn(m *wizardmodels.WizardModel, targets targetNames, before []corestate.OwnServer, relinked map[ownServerKey]ownServerKey) []string {
	if m == nil || len(before) == 0 {
		return nil
	}
	used := map[string]bool{}
	targets(func(name string) (string, rootRefAction) {
		used[name] = true
		return name, rootRefMiss
	})
	after := captureOwnServers(m)
	byKey := make(map[ownServerKey]int, len(after))
	for i := range after {
		byKey[keyOfLink(after[i].Link)] = i
	}
	var owners map[string]string
	var holders map[string]config.FinalNodeTag
	renames := map[string]string{}
	lost := map[string]bool{}
	for i, was := range before {
		if !used[was.Tag] {
			continue
		}
		key := keyOfLink(was.Link)
		if to, ok := relinked[key]; ok {
			key = to
		}
		at, ok := byKey[key]
		if !ok || after[at].Tag == was.Tag || !was.InFolder() && !after[at].InFolder() {
			continue
		}
		now := after[at]
		if owners == nil {
			owners = ModelTagOwners(m)
			holders = finalTagHolders(m)
		}
		if owners[was.Tag] != "" || !holdsTag(before, i) &&
			(corestate.HasNamesake(before, i) || !was.On && anyNamesake(before, i)) {
			continue
		}
		if heldEarlier(holders, now) ||
			now.InFolder() && (owners[now.Tag] != "" || corestate.HasNamesake(after, at)) {
			lost[was.Tag] = true
			continue
		}
		renames[was.Tag] = now.Tag
	}
	for _, o := range after {
		delete(lost, o.Tag)
	}
	var names []string
	if len(renames) > 0 {
		rules, dns := targets(rootRenames(renames))
		names = append(rules, dns...)
	}
	if len(lost) == 0 {
		return names
	}
	rules, dns := targets(namedOnly(lost))
	for _, name := range append(rules, dns...) {
		names = append(names, locale.Tf("%s (choose a new target)", name))
	}
	return names
}

// retargetRenamedFolderServer — цели за сервером папки, чей сырой тег в
// модели уже новый: прежний состав восстанавливается по старому тегу.
func retargetRenamedFolderServer(m *wizardmodels.WizardModel, targets targetNames, folderID, oldTag, newTag string) []string {
	now := nodeContainerRef{folderID: strings.TrimSpace(folderID), tag: newTag}.key()
	before := captureOwnServers(m)
	for i := range before {
		o := &before[i]
		if !o.InFolder() || keyOfLink(o.Link) != now {
			continue
		}
		tag, ok := corestate.NodeLinkFinalTag(m.Sources[o.Source].TagPolicy, oldTag)
		if !ok {
			return nil
		}
		o.Link.Tag, o.Tag = oldTag, tag
		return retargetOwnServersIn(m, targets, before, map[ownServerKey]ownServerKey{keyOfLink(o.Link): now})
	}
	return nil
}

// holdsTag — одиночный сервер держал свой тег: он шёл в конфиг, и выше него
// тег никто из своих не носил. Правило действовало через него, тёзка в папке
// ему не помеха (NODE_LINK.md §9.2).
func holdsTag(own []corestate.OwnServer, i int) bool {
	if own[i].InFolder() || !own[i].On {
		return false
	}
	for j := 0; j < i; j++ {
		if own[j].Tag == own[i].Tag && own[j].On {
			return false
		}
	}
	return true
}

// anyNamesake — тёзка среди всех своих серверов, выключенных в папках тоже:
// у двух выключенных не понять, за которым идти.
func anyNamesake(own []corestate.OwnServer, i int) bool {
	for j := range own {
		if j != i && own[j].Tag == own[i].Tag {
			return true
		}
	}
	return false
}

// RetargetAfterFolderTagPolicy ведёт цели правил и DNS за серверами папки
// после смены её префикса или постфикса. edit правит модель. Сервер, чьё новое
// финальное имя занято, получает свободное (NODE_LINK.md §3), ссылки идут за
// ним. Возвращает имена задетых источников, правил и DNS-серверов.
func RetargetAfterFolderTagPolicy(m *wizardmodels.WizardModel, edit func()) []string {
	if m == nil {
		edit()
		return nil
	}
	return retargetAfterFolderTagPolicy(m, modelTargets(m), edit)
}

func retargetAfterFolderTagPolicy(m *wizardmodels.WizardModel, targets targetNames, edit func()) []string {
	before := captureOwnServers(m)
	policies := make(map[string]corestate.TagPolicy, len(m.Sources))
	for i := range m.Sources {
		policies[m.Sources[i].ID] = tagPolicyOrZero(m.Sources[i].TagPolicy)
	}
	edit()
	var affected []string
	relinked := map[ownServerKey]ownServerKey{}
	for i := range m.Sources {
		s := &m.Sources[i]
		was, known := policies[s.ID]
		if s.Kind == corestate.SourceKindFolder && known && was != tagPolicyOrZero(s.TagPolicy) {
			affected = appendUniqueAll(affected, freeFolderServerNames(m, i, relinked))
		}
	}
	return appendUniqueAll(affected, retargetOwnServersIn(m, targets, before, relinked))
}

// freeFolderServerNames даёт свободные имена серверам папки sources[at], чьи
// финальные имена заняты вне её; остальные своих имён не меняют. Смены адресов
// пишутся в relinked, возвращаются имена источников с переписанными ссылками.
func freeFolderServerNames(m *wizardmodels.WizardModel, at int, relinked map[ownServerKey]ownServerKey) []string {
	folder := &m.Sources[at]
	names := namesExcept(m, at, func(i, _ int) bool { return i == at })
	var taken []int
	for j := range folder.Nodes {
		if n := &folder.Nodes[j]; n.Kind == corestate.SourceKindServer {
			if _, busy := names.Holder(n.Tag); busy {
				taken = append(taken, j)
			}
		}
	}
	// Узлы подписок повода менять имя не дают, но новое имя их итоговых тегов
	// не берёт (контракт 1.1.246).
	names.withSubscriptionNodes(m)
	// Имена самой папки — после сверки: тёзка внутри не повод менять имя, но
	// суффикс в соседа не попадёт.
	for j := range folder.Nodes {
		n := &folder.Nodes[j]
		names.raw[n.Tag] = NameHolder{Name: n.Tag}
		if final, ok := corestate.NodeLinkFinalTag(folder.TagPolicy, n.Tag); ok {
			names.final[final] = NameHolder{Name: final}
		}
	}
	var affected []string
	for _, j := range taken {
		n := &folder.Nodes[j]
		from := nodeContainerRef{folderID: strings.TrimSpace(folder.ID), tag: n.Tag}
		n.Tag = names.forNode(n).Free(n.Tag)
		to := nodeContainerRef{folderID: from.folderID, tag: n.Tag}
		// Как у ручного переименования: копия узла подписки отвязывается.
		DereferenceNodeOrigin(n)
		FreezeTailscaleStateDirForNode(folder, from.tag, folder, n)
		affected = appendUniqueAll(affected, repointNodeLinks(m, from, to))
		if _, done := relinked[from.key()]; !done { // ссылки ушли за первым тёзкой
			relinked[from.key()] = to.key()
		}
	}
	return affected
}

// ReplacementTargetsFor — цели замены для удаляемых серверов папки.
func ReplacementTargetsFor(m *wizardmodels.WizardModel, tags map[string]bool) []string {
	return replacementTargets(m, tags)
}

// FolderServerTargets — финальные теги серверов папки folderID, которые
// пропадут с их удалением: rawTag — один сервер, "" — все. Тег, который
// носит и другая цель, не называется: правило остаётся за ней.
func FolderServerTargets(m *wizardmodels.WizardModel, folderID, rawTag string) map[string]bool {
	out := map[string]bool{}
	if m == nil {
		return out
	}
	folderID = strings.TrimSpace(folderID)
	own := captureOwnServers(m)
	owners := ModelTagOwners(m)
	gone := func(o corestate.OwnServer) bool {
		return o.InFolder() && o.Link.FolderID == folderID && (rawTag == "" || o.Link.Tag == rawTag)
	}
	for _, o := range own {
		if gone(o) && owners[o.Tag] == "" {
			out[o.Tag] = true
		}
	}
	for _, o := range own {
		if !gone(o) {
			delete(out, o.Tag)
		}
	}
	return out
}

// TargetsNamed — правила и DNS-серверы, чья цель — один из tags. Модель не
// меняется.
func TargetsNamed(m *wizardmodels.WizardModel, tags map[string]bool) (rules, dns []string) {
	if m == nil || len(tags) == 0 {
		return nil, nil
	}
	return editRuleAndDNSTargets(m, namedOnly(tags))
}

// namedOnly — решение «только назвать» для имён tags.
func namedOnly(tags map[string]bool) rootRefDecide {
	return func(name string) (string, rootRefAction) {
		if tags[name] {
			return name, rootRefName
		}
		return name, rootRefMiss
	}
}

// SwitchTargets переводит правила и DNS-серверы с целей tags на target.
func SwitchTargets(m *wizardmodels.WizardModel, tags map[string]bool, target string) {
	target = strings.TrimSpace(target)
	if m == nil || target == "" || len(tags) == 0 || tags[target] {
		return
	}
	editRuleAndDNSTargets(m, func(name string) (string, rootRefAction) {
		if tags[name] {
			return target, rootRefRename
		}
		return name, rootRefMiss
	})
}

// RootServerConfigTag — имя корневого сервера at в собранном конфиге, если
// сборка дала ему не то, что записано (тёзка получает «Имя #2»). Иначе и для
// выключенного источника — пусто.
func RootServerConfigTag(model *wizardmodels.WizardModel, at int) string {
	if model == nil || model.TemplateData == nil || at < 0 || at >= len(model.Sources) {
		return ""
	}
	src := &model.Sources[at]
	if src.Kind != corestate.SourceKindServer || src.ToProxySourceV4().Disabled {
		return ""
	}
	// Раздача сравнивает имена после той же нормализации, что и здесь.
	own := textnorm.NormalizeProxyDisplay(src.NodeTagOrLabel())
	final := ""
	if len(model.NodePool) > 0 {
		// Пул построен — имя из него: узел, который в конфиг не идёт, в пул
		// не попал, и подписи у него нет.
		if nodes := model.NodePoolBySource[at]; len(nodes) == 1 && nodes[0] != nil {
			final = nodes[0].Tag
		}
	} else {
		for _, h := range memoTagHolders(model) {
			if h.Source == at {
				final = h.Tag
				break
			}
		}
	}
	if final == own {
		return ""
	}
	return final
}
