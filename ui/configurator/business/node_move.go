// File node_move.go — перенос узла между контейнерами (SPEC 116 этап 3, W2).
//
// Контейнер узла — это папка, подписка или корневое пространство sources[].
// Перенос узла из одного контейнера в другой МЕНЯЕТ ЕГО ФИНАЛЬНЫЙ ТЕГ: у
// каждой папки своя тег-политика (prefix/postfix), а у корня политики нет
// вовсе. Значит перенос — это переименование, и по features/directions.md §9
// он обязан идти через реестр ссылок: все NodeLink на прежнюю идентичность
// переписываются атомарно, а пользователю говорят, что выбор в селекторах
// живого ядра (cache.db адресован СТАРЫМИ тегами) протухнет.
//
// Адрес узла в модели — это пара (контейнер, СЫРОЙ тег):
//
//   - узел папки/подписки: NodeLink{FolderID: <ULID контейнера>, Tag: сырой};
//   - верхний узел: NodeLink{FolderID: "", Tag: финальный} — у корня политики
//     нет, поэтому финальный тег там равен сырому.
//
// Отсюда правило переписи: move меняет ОБЕ половины адреса разом, и ссылка,
// совпавшая с прежней парой, получает новую. Copy прежний узел на месте
// оставляет — переписывать нечего, старые ссылки продолжают вести к
// оригиналу; список переписи у copy пуст по построению, а не «забыт».
//
// Целей у переноса две, и корень — полноправная из них: MoveNodeToRoot /
// CopyNodeToRoot делают с ОДНИМ узлом то же, что ExtractFolderNodesToRoot со
// всей папкой, и механика у них общая (promoteNodeToRoot) — две реализации
// одного выноса разъехались бы на первой же правке уникализации тега.
//
// Побочки, ВИДИМЫЕ пользователю (BumpRevision / MarkAsChanged / диалоги),
// делает ВЫЗЫВАЮЩИЙ UI: одна пользовательская операция может звать несколько
// функций отсюда (удаление папки = вынос узлов + удаление источника), и
// ревизия обязана дёрнуться один раз в конце, а не по разу на каждый шаг.
//
// А вот инвалидация кэшей (пул узлов и выведенные из него счётчики строк) —
// ЗДЕСЬ, у самой мутации: кэш переживший смену состава показывает числа и
// теги от прошлого состояния, и «забытый сброс = вечный 0 nodes» уже стоил
// нам бага (ловушка cache-invalidation-pairs). InvalidateNodePool
// идемпотентен, поэтому повторный вызов из UI ничего не ломает.
package business

import (
	"fmt"
	"strings"

	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// nodeContainerRef — куда узел приехал/откуда уехал в терминах NodeLink.
//
// folderID == "" означает корневое пространство: у верхнего узла ссылка
// адресуется одним лишь финальным тегом.
type nodeContainerRef struct {
	folderID string
	tag      string
}

func (r nodeContainerRef) link() corestate.NodeLink {
	return corestate.NodeLink{FolderID: r.folderID, Tag: r.tag}
}

// CopyNodeToFolder кладёт КОПИЮ узла (srcIndex, rawTag) в папку dstFolderID.
//
// Оригинал не тронут. origin.subUrl копии СОХРАНЯЕТСЯ — это прямое правило
// features/sources.md §«Наполнение папки» п.3: копия узла подписки участвует
// в будущей merge-заливке той же подписки, и обнулить связь здесь значило бы
// сделать копию неотличимой от узла, созданного руками.
//
// Копия с занятым именем получает «X #2», «X #3»… (решение владельца
// 21.12.2026; раньше — суффикс -2): сырой тег один в папке,
// финальный — среди всех своих узлов (NODE_LINK.md §3, ServerNames).
//
// Возвращает список задетых переписью источников (для окна-предупреждения) —
// у copy он ПУСТ по построению: оригинал остался на месте, ни одна живая
// ссылка адреса не сменила. Список возвращается всё равно, чтобы вызывающий
// UI обрабатывал copy и move одинаково.
func CopyNodeToFolder(m *wizardmodels.WizardModel, srcIndex int, rawTag, dstFolderID string) ([]string, error) {
	_, err := copyNodeToFolder(m, srcIndex, rawTag, dstFolderID, "")
	return nil, err
}

// copyNodeToFolder — CopyNodeToFolder с заданным именем копии (пусто — прежнее
// или «X #2»); занятое — stateedit.ConflictError. Возвращает имя копии.
func copyNodeToFolder(m *wizardmodels.WizardModel, srcIndex int, rawTag, dstFolderID, name string) (string, error) {
	_, node, err := lookupNodeForMove(m, srcIndex, rawTag)
	if err != nil {
		return "", err
	}
	dstIndex, err := lookupFolderIndex(m, dstFolderID)
	if err != nil {
		return "", err
	}
	copied := cloneNodeForMove(*node)
	reseedTailscaleStateDir(&copied)
	names := autoNames(m, dstIndex, func(int, int) bool { return false })
	if copied.Kind == corestate.SourceKindChain {
		names.policy = nil
	}
	if copied.Tag, err = tagForCopy(copied.Tag, name, names.forNode(&copied)); err != nil {
		return "", err
	}
	tag, err := placeNodeIntoFolder(m, dstIndex, copied, nil)
	if err != nil {
		return "", err
	}
	InvalidateNodePool(m)
	return tag, nil
}

// tagForCopy — имя копии в другом месте: заданное, если свободно; не задано —
// прежнее, а занятое — «X #2», как у «Duplicate» (решение владельца 21.12.2026).
func tagForCopy(raw, asked string, names *ServerNames) (string, error) {
	if _, taken := names.Holder(raw); !taken && strings.TrimSpace(asked) == "" {
		return raw, nil
	}
	return nameForCopy(raw, asked, names)
}

// MoveNodeToFolder переносит узел (srcIndex, rawTag) в папку dstFolderID:
// копия кладётся в целевую папку, оригинал удаляется из исходного контейнера,
// а все ссылки на прежний адрес переписываются на новый.
//
// enabled, detour, hops, состав группы и origin (включая subUrl) едут с узлом:
// перенос — это смена места, а не правка узла. Разыменование здесь НЕ
// выполняется — это отдельное событие (Д5, DereferenceNodeOrigin), которое
// наступает от правки содержимого, а не от переезда.
//
// ОТКАЗ, если исходный контейнер — подписка: состав подписки принадлежит
// провайдеру (features/sources.md §«Свобода и несвобода узлов»), убрать из
// неё узел лаунчер не вправе — следующий fetch всё равно вернёт его обратно.
// Из подписки существует только copy.
//
// Возвращает имена того, что задето переносом: источники, чьи NodeLink
// переписаны, и — при переносе ИЗ КОРНЯ — имена ссылок корневого
// пространства, переписать которые нельзя (см. rootOnlyRefsToTag).
func MoveNodeToFolder(m *wizardmodels.WizardModel, srcIndex int, rawTag, dstFolderID string) ([]string, error) {
	_, affected, err := moveNodeToFolder(m, modelRefs(m), srcIndex, rawTag, dstFolderID)
	return affected, err
}

// MoveNode — MoveNodeToFolder или, при пустом dstFolderID, MoveNodeToRoot; oldName и
// newName — имя узла в конфиге до и после: префикс новой папки свой.
func MoveNode(m *wizardmodels.WizardModel, srcIndex int, rawTag, dstFolderID string) (oldName, newName string, affected []string, err error) {
	src, node, err := lookupNodeForMove(m, srcIndex, rawTag)
	if err != nil {
		return "", "", nil, err
	}
	oldName = NodeConfigName(src, node)
	if dstFolderID == "" {
		newName, affected, err = moveNodeToRoot(m, modelTargets(m), srcIndex, rawTag)
		return oldName, newName, affected, err
	}
	raw, affected, err := moveNodeToFolder(m, modelRefs(m), srcIndex, rawTag, dstFolderID)
	if err != nil {
		return oldName, "", affected, err
	}
	link := corestate.NodeLink{FolderID: dstFolderID, Tag: raw}
	if dst, moved := corestate.FindNodeByLink(m.Sources, link); moved != nil {
		raw = NodeConfigName(dst, moved)
	}
	return oldName, raw, affected, nil
}

// NodeConfigName — имя узла в конфиге: у члена папки и подписки — с её префиксом и
// постфиксом. Префикс с переменными знает только сборка, тогда имя сырое.
func NodeConfigName(src *corestate.Source, node *corestate.Node) string {
	if src.Kind != corestate.SourceKindFolder && src.Kind != corestate.SourceKindSubscription || node.Kind == corestate.SourceKindChain {
		return strings.TrimSpace(node.Tag)
	}
	if final, ok := corestate.NodeLinkFinalTag(src.TagPolicy, src.NodeEmitTag(node)); ok {
		return final
	}
	return node.Tag
}

// moveRefs — ссылки по имени, которые перенос переписывает или называет. NodeLink
// лежат в sources[] и едут с моделью; имена же у окна в модели, а у Debug API —
// в состоянии.
type moveRefs struct {
	targets targetNames
	// left — ссылки корня, которые за узлом в папку не пойдут.
	left func(from nodeContainerRef) []string
}

func modelRefs(m *wizardmodels.WizardModel) moveRefs {
	return moveRefs{targets: modelTargets(m), left: func(from nodeContainerRef) []string { return rootOnlyRefsToTag(m, from) }}
}

// moveNodeToFolder — MoveNodeToFolder; возвращает ещё и имя узла на новом месте.
func moveNodeToFolder(m *wizardmodels.WizardModel, refs moveRefs, srcIndex int, rawTag, dstFolderID string) (string, []string, error) {
	srcSource, node, err := lookupNodeForMove(m, srcIndex, rawTag)
	if err != nil {
		return "", nil, err
	}
	if srcSource.Kind == corestate.SourceKindSubscription {
		return "", nil, fmt.Errorf("move: node %q belongs to a subscription — its content is owned by the provider (copy only)", rawTag)
	}
	dstIndex, err := lookupFolderIndex(m, dstFolderID)
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(srcSource.ID) == strings.TrimSpace(dstFolderID) && srcSource.Kind == corestate.SourceKindFolder {
		return node.Tag, nil, nil // переезд в самого себя — no-op, а не «переименование»
	}

	from := containerRefOf(srcSource, node)
	moved := cloneNodeForMove(*node)

	// SPEC 122 норма 2, половина «откуда»: ПРЕЖНИЙ финальный тег узла
	// считается ДО правки модели — после переноса исходного контейнера в
	// модели может уже не быть (корневой узел уезжает элементом Sources).
	oldStateDirTag := tailscaleFinalTagOfSource(srcSource, node.Tag)

	// Ссылки, которые переписать НЕЛЬЗЯ, считаем ДО правки модели: узел ещё
	// на месте, и его прежний корневой тег читается однозначно.
	orphans := refs.left(from)
	own := captureOwnServers(m)

	// Кладём ДО удаления: если целевая папка откажет (её больше нет), узел не
	// должен пропасть из исходной.
	newTag, err := placeNodeIntoFolder(m, dstIndex, moved, node)
	if err != nil {
		return "", nil, err
	}
	if err := removeNodeFromSource(m, srcIndex, rawTag); err != nil {
		return "", nil, err
	}

	// SPEC 122 норма 2: перенос между контейнерами — это смена финального
	// тега (у каждой папки своя тег-политика), значит каталог состояния
	// tailnet переезжает вместе с узлом.
	moved.Tag = newTag
	freezeTailscaleStateDirTo(m, oldStateDirTag, dstFolderID, &moved)

	to := nodeContainerRef{folderID: strings.TrimSpace(dstFolderID), tag: newTag}
	affected := append(repointNodeLinks(m, from, to), orphans...)
	affected = appendUniqueAll(affected, retargetOwnServersIn(m, refs.targets, own, map[ownServerKey]ownServerKey{from.key(): to.key()}))
	InvalidateNodePool(m)
	return newTag, affected, nil
}

// rootOnlyRefsToTag — ссылки КОРНЕВОГО пространства на тег уезжающего узла,
// которые переписать невозможно: маршрут по умолчанию, опции и литеральное
// умолчание Направлений адресуют только имена корня, и узел, уехавший В
// ПАПКУ, для них перестаёт существовать. Цели правил и detour DNS-серверов
// за сервером идут (retargetOwnServers), но здесь тоже названы: они задеты.
//
// Молча потерять их нельзя (критерий A3: всякая ссылка, чья цель сменила
// финальный тег, либо переписана реестром, либо НАЗВАНА в предупреждении),
// поэтому здесь их только перечисляют — правки не делают (rootRefName в общем
// обходе root_name_refs.go). Осиротевшая цель правила сбросится на direct
// штатным путём загрузки, но узнать об этом пользователь обязан в момент
// операции, а не из лога следующего запуска.
//
// Пусто, когда узел уезжает не из корня (from.folderID != ""): ссылка на узел
// папки в этих классах невозможна по построению.
func rootOnlyRefsToTag(m *wizardmodels.WizardModel, from nodeContainerRef) []string {
	if m == nil || from.folderID != "" || from.tag == "" {
		return nil
	}
	names, _ := editRootNameRefs(m, rootNameIs(from.tag, rootRefName))
	return names
}

// firstNonEmptyRefName — первое непустое имя из перечисленных.
func firstNonEmptyRefName(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// ExtractFolderNodesToRoot выносит все узлы папки folderIndex в корень
// sources[]: каждый узел становится верхним Source со своим ULID.
//
// Порядок узлов и личные enabled сохранены (критерий A7): верхние Source
// встают подряд на место папки в списке, ровно в том порядке, в каком лежали
// в Nodes. Папка остаётся в модели ПУСТОЙ — удалять её (или нет) решает
// вызывающий: «вынести узлы» и «удалить папку» — два разных действия
// пользователя, и склеивать их здесь значило бы отнимать у UI второй исход
// диалога С7.
//
// Тег узла при выносе теряет тег-политику папки (у корня политики нет), то
// есть финальный тег меняется — ссылки переписываются, имена задетых
// источников возвращаются для предупреждения о протухшем выборе.
//
// Имя, которое уже носит корневая запись или узел другой папки, получает
// суффикс.
func ExtractFolderNodesToRoot(m *wizardmodels.WizardModel, folderIndex int) []string {
	_, affected := extractFolderNodesToRoot(m, modelTargets(m), folderIndex)
	return affected
}

// extractFolderNodesToRoot — ExtractFolderNodesToRoot; moved — пары «имя в папке →
// имя в корне» в порядке узлов.
func extractFolderNodesToRoot(m *wizardmodels.WizardModel, targets targetNames, folderIndex int) (moved [][2]string, affected []string) {
	if m == nil || folderIndex < 0 || folderIndex >= len(m.Sources) {
		return nil, nil
	}
	folder := &m.Sources[folderIndex]
	if folder.Kind != corestate.SourceKindFolder || len(folder.Nodes) == 0 {
		return nil, nil
	}
	folderID := strings.TrimSpace(folder.ID)
	own := captureOwnServers(m)
	relinked := make(map[ownServerKey]ownServerKey, len(folder.Nodes))

	names := autoNames(m, -1, func(i, _ int) bool { return i == folderIndex })
	promoted := make([]corestate.Source, 0, len(folder.Nodes))
	repoints := make([][2]nodeContainerRef, 0, len(folder.Nodes))

	for i := range folder.Nodes {
		// SPEC 122 норма 2: прежний финальный тег — с политикой ПАПКИ,
		// новый — сырой (у корня политики нет). Считается до folder.Nodes=nil.
		oldStateDirTag := tailscaleFinalTagOfSource(folder, folder.Nodes[i].Tag)
		src, from, to := promoteNodeToRoot(folder.Nodes[i], folderID, names)
		FreezeTailscaleStateDirForNode(nil, oldStateDirTag, nil, &src.Node)
		promoted = append(promoted, src)
		repoints = append(repoints, [2]nodeContainerRef{from, to})
		relinked[from.key()] = to.key()
		moved = append(moved, [2]string{from.tag, to.tag})
	}

	folder.Nodes = nil

	// Вставляем сразу ЗА папкой: в списке Sources вынесенные узлы окажутся
	// там, где пользователь их и оставил, а не в конце за подписками. Свой
	// цикл, а не insertSourceAfter по разу на узел: пакетная вставка обязана
	// быть одной — поштучная переливала бы слайс на каждом узле и требовала
	// поправки индекса на уже вставленных.
	//
	// go1.20-гард: без slices.Insert — ручная сборка нового слайса.
	rest := append([]corestate.Source(nil), m.Sources[folderIndex+1:]...)
	m.Sources = append(m.Sources[:folderIndex+1], promoted...)
	m.Sources = append(m.Sources, rest...)

	// Перепись — ПОСЛЕ вставки: repointNodeLinks обходит живую модель, и
	// ссылки самих вынесенных узлов (хопы цепочки на соседа по папке) обязаны
	// переписаться тоже.
	seen := map[string]bool{}
	for _, pair := range repoints {
		for _, name := range repointNodeLinks(m, pair[0], pair[1]) {
			if !seen[name] {
				seen[name] = true
				affected = append(affected, name)
			}
		}
	}
	affected = appendUniqueAll(affected, retargetOwnServersIn(m, targets, own, relinked))
	InvalidateNodePool(m)
	return moved, affected
}

// promoteNodeToRoot готовит ОДИН узел контейнера к жизни верхним Source:
// клонирует его, даёт свободное имя (занимая его в names, чтобы следующий вызов
// с тем же набором не повторил его) и заворачивает в новый Source со своим ULID.
//
// Общая механика выноса для обеих операций «папка → корень»: пакетной
// (ExtractFolderNodesToRoot) и поштучной (MoveNodeToRoot). Держится одной
// функцией именно потому, что расхождение здесь незаметно: две реализации
// уникализации разошлись бы на первой же правке суффикса, и вынесенный поштучно
// узел встал бы в корень под именем, которое пакетный вынос считает занятым.
//
// Модель НЕ трогает: вставку в m.Sources и удаление оригинала делает
// вызывающий — у пакетного выноса это одна вставка на все узлы разом.
// Возвращает готовый Source и пару адресов для переписи ссылок.
func promoteNodeToRoot(node corestate.Node, folderID string, names *ServerNames) (corestate.Source, nodeContainerRef, nodeContainerRef) {
	n := cloneNodeForMove(node)
	oldTag := n.Tag
	n.Tag = names.forNode(&n).Free(n.Tag)
	return corestate.Source{Node: n, ID: corestate.MakeULID()},
		nodeContainerRef{folderID: folderID, tag: oldTag},
		nodeContainerRef{folderID: "", tag: n.Tag}
}

// insertSourceAfter вставляет источник сразу ЗА позицией at.
//
// Сразу за исходным контейнером, а не в хвост списка: узел обязан остаться там,
// где пользователь его видел, а не уехать под подписки в конец. Побочное
// свойство, на которое опирается UI: индекс самого контейнера НЕ меняется —
// сдвигаются только источники ПОСЛЕ него, поэтому открытое окно источника и
// drill-down списка продолжают адресовать свой контейнер прежним индексом.
//
// go1.20-гард: без slices.Insert — ручная сборка нового слайса.
func insertSourceAfter(m *wizardmodels.WizardModel, at int, src corestate.Source) {
	rest := append([]corestate.Source(nil), m.Sources[at+1:]...)
	m.Sources = append(m.Sources[:at+1], src)
	m.Sources = append(m.Sources, rest...)
}

// MoveNodeToRoot выносит ОДИН узел (srcIndex, rawTag) из папки в корень
// sources[]: узел становится верхним Source со своим ULID, встающим сразу за
// папкой-источником.
//
// То же, что ExtractFolderNodesToRoot делает со всем составом папки, но по
// одному узлу — и той же механикой (promoteNodeToRoot).
//
// ОТКАЗ, если исходный контейнер — подписка: её состав принадлежит провайдеру
// (features/sources.md §«Свобода и несвобода узлов») — ровно как у
// MoveNodeToFolder. Из подписки существует только copy.
//
// NO-OP, если исходный Source — не папка: корневой узел уже лежит в корне, и
// «перенести в корень» ему нечего. Возвращается (nil, nil) — вызывающий по
// пустому результату и отсутствию ошибки понимает, что показывать диалог о
// протухшем выборе не за что.
//
// Возвращает имена задетых переписью источников.
func MoveNodeToRoot(m *wizardmodels.WizardModel, srcIndex int, rawTag string) ([]string, error) {
	_, affected, err := moveNodeToRoot(m, modelTargets(m), srcIndex, rawTag)
	return affected, err
}

// moveNodeToRoot — MoveNodeToRoot; возвращает ещё и имя узла в корне.
func moveNodeToRoot(m *wizardmodels.WizardModel, targets targetNames, srcIndex int, rawTag string) (string, []string, error) {
	srcSource, node, err := lookupNodeForMove(m, srcIndex, rawTag)
	if err != nil {
		return "", nil, err
	}
	if srcSource.Kind == corestate.SourceKindSubscription {
		return "", nil, fmt.Errorf("move: node %q belongs to a subscription — its content is owned by the provider (copy only)", rawTag)
	}
	if srcSource.Kind != corestate.SourceKindFolder {
		return node.Tag, nil, nil // узел и так корневой — переносить некуда
	}

	folderID := strings.TrimSpace(srcSource.ID)
	own := captureOwnServers(m)
	// SPEC 122 норма 2: прежний финальный тег — до правки модели (см.
	// MoveNodeToFolder).
	oldStateDirTag := tailscaleFinalTagOfSource(srcSource, node.Tag)
	promotedSrc, from, to := promoteNodeToRoot(*node, folderID, autoNames(m, -1, skipNode(m, node)))
	// У корня тег-политики нет: финальный тег вынесенного узла = его сырой.
	FreezeTailscaleStateDirForNode(nil, oldStateDirTag, nil, &promotedSrc.Node)

	// Кладём ДО удаления — то же правило, что у MoveNodeToFolder: если что-то
	// откажет посередине, узел не должен пропасть из папки.
	insertSourceAfter(m, srcIndex, promotedSrc)
	if err := removeNodeFromSource(m, srcIndex, rawTag); err != nil {
		return "", nil, err
	}

	// Перепись — ПОСЛЕ вставки: repointNodeLinks обходит живую модель, и ссылки
	// самого вынесенного узла (его хопы на соседей по папке) обязаны попасть под
	// обход тоже.
	affected := repointNodeLinks(m, from, to)
	affected = appendUniqueAll(affected, retargetOwnServersIn(m, targets, own, map[ownServerKey]ownServerKey{from.key(): to.key()}))
	InvalidateNodePool(m)
	return to.tag, affected, nil
}

// CopyNodeToRoot кладёт КОПИЮ узла (srcIndex, rawTag) в корень sources[]
// отдельным верхним Source, сразу за исходным источником.
//
// Разрешено из ЛЮБОГО контейнера, включая подписку, — как и CopyNodeToFolder:
// копия ничего в источнике не меняет, это ровно требование «забрать узел
// провайдера себе». origin.subUrl копии СОХРАНЯЕТСЯ (features/sources.md
// §«Наполнение папки» п.2): копия участвует в merge-заливке той же подписки.
//
// Копия узла В СВОЁМ ЖЕ контейнере (корневой узел → корень) законна и даёт
// дубликат с суффиксом в теге — то же поведение, что у copy в собственную
// папку.
//
// Возвращает (nil, nil): переписывать нечего по построению — оригинал остался
// на месте под прежним адресом, ни одна ссылка цели не сменила.
func CopyNodeToRoot(m *wizardmodels.WizardModel, srcIndex int, rawTag string) ([]string, error) {
	_, err := copyNodeToRoot(m, srcIndex, rawTag, "")
	return nil, err
}

// copyNodeToRoot — CopyNodeToRoot с заданным именем копии (как copyNodeToFolder).
func copyNodeToRoot(m *wizardmodels.WizardModel, srcIndex int, rawTag, name string) (string, error) {
	srcSource, node, err := lookupNodeForMove(m, srcIndex, rawTag)
	if err != nil {
		return "", err
	}
	names := autoNamesForServer(m, -1, -1)
	c := *node
	if c.Tag, err = tagForCopy(c.Tag, name, names.forNode(&c)); err != nil {
		return "", err
	}
	copySrc, _, _ := promoteNodeToRoot(c, strings.TrimSpace(srcSource.ID), names)
	if copySrc.Tag == "" {
		return "", fmt.Errorf("node move: node has no tag")
	}
	reseedTailscaleStateDir(&copySrc.Node)
	insertSourceAfter(m, srcIndex, copySrc)
	InvalidateNodePool(m)
	return copySrc.Tag, nil
}

// DereferenceNodeOrigin обнуляет origin.subUrl узла — «разыменование»
// (features/sources.md §«Авторазыменование»).
//
// Общая точка на все поводы разыменования: ручная правка тега/body/Regen
// (Д5), пометка «исчез у провайдера» при заливке (Д1). Узел без origin или
// без subUrl не меняется.
//
// Возвращает true, если связь действительно была снята — вызывающему это
// нужно, чтобы показать уведомление ровно один раз и только по делу.
func DereferenceNodeOrigin(node *corestate.Node) bool {
	if node == nil || node.Origin == nil || node.Origin.SubURL == "" {
		return false
	}
	// Origin ПЕРЕСАЖИВАЕТСЯ на новый экземпляр, а не правится на месте: Node
	// несёт *Origin, и копии узла (буфер формы, материал заливки) делят его с
	// оригиналом — правка на месте отвязала бы от подписки чужой узел. Та же
	// причина, что у state.setNodeSubURL.
	o := *node.Origin
	o.SubURL = ""
	node.Origin = &o
	return true
}

// RepointContainerNodeLinks переписывает ссылки на узел контейнера, чей СЫРОЙ
// ТЕГ сменился на месте (SPEC 116 W5: команда «Rename…» в списке узлов).
//
// Переименование — это смена идентичности узла (SPEC 112), и по
// features/directions.md §9 оно идёт тем же реестром, что и перенос: контейнер
// не меняется, меняется вторая половина адреса. Отдельная функция, а не голый
// вызов repointNodeLinks у UI, потому что реестр — внутренний контракт этого
// файла: новый вид ссылки добавляется сюда, и все входы получают его разом.
//
// Зовётся ПОСЛЕ записи нового тега в узел. Цели правил и DNS на сервер папки
// идут за ним же (SPEC 205 §13).
//
// Возвращает имена задетых источников и правил (для предупреждения
// пользователю).
func RepointContainerNodeLinks(m *wizardmodels.WizardModel, folderID, oldTag, newTag string) []string {
	return repointContainerNodeLinks(m, modelTargets(m), folderID, oldTag, newTag)
}

func repointContainerNodeLinks(m *wizardmodels.WizardModel, targets targetNames, folderID, oldTag, newTag string) []string {
	affected := repointNodeLinks(m,
		nodeContainerRef{folderID: strings.TrimSpace(folderID), tag: oldTag},
		nodeContainerRef{folderID: strings.TrimSpace(folderID), tag: newTag})
	affected = appendUniqueAll(affected, retargetRenamedFolderServer(m, targets, folderID, oldTag, newTag))
	// Переименование = смена идентичности узла (SPEC 112), а значит и его
	// финального тега в пуле: кэш обязан пересобраться.
	InvalidateNodePool(m)
	return affected
}

// ClearContainerNodeLinks гасит ссылки на узел контейнера, которого БОЛЬШЕ НЕТ
// (SPEC 116 W5: команда «Delete» в списке узлов).
//
// Перенаправить их не на что: узел удалён, и подставить вместо него соседа
// нельзя — пользователь выбирал хопом/детуром именно этот. Решение владельца
// (15.09.2026): все ссылки, которые узел использовали, гаснут вместе с ним, и
// пользователь узнаёт об этом в момент удаления, а не из отчёта следующей
// сборки, — поэтому имена задетых источников возвращаются наружу.
//
// Гашение идёт реестром (clearNodeLinks): detour источника снимается совсем,
// позиция выходит из цепочки, член — из группы вместе с умолчанием на нём.
func ClearContainerNodeLinks(m *wizardmodels.WizardModel, folderID, tag string) []string {
	affected := clearNodeLinks(m, nodeContainerRef{folderID: strings.TrimSpace(folderID), tag: tag})
	InvalidateNodePool(m)
	return affected
}

// ClearContainerMemberLinks гасит ссылки членов групп на ВЕСЬ контейнер
// (type folder | subscription, SPEC 201), которого больше нет, и возвращает
// имена задетых групп. Ссылки на отдельные узлы контейнера этим не правятся:
// их судьбу решает перенос или удаление самих узлов.
func ClearContainerMemberLinks(m *wizardmodels.WizardModel, containerID string) []string {
	containerID = strings.TrimSpace(containerID)
	if m == nil || containerID == "" {
		return nil
	}
	affected, hits := editNodeLinks(m, func(link corestate.NodeLink, _ string) (corestate.NodeLink, corestate.LinkAction) {
		if link.IsContainerLink() && strings.TrimSpace(link.FolderID) == containerID {
			return link, corestate.LinkDrop
		}
		return link, corestate.LinkKeep
	})
	if hits > 0 {
		InvalidateNodePool(m)
	}
	return affected
}

// clearNodeLinks гасит все ссылки NodeLink на адрес from и возвращает имена
// задетых источников. Пустой from.folderID — корневой узел.
func clearNodeLinks(m *wizardmodels.WizardModel, from nodeContainerRef) []string {
	if m == nil || from.tag == "" {
		return nil
	}
	affected, _ := editNodeLinks(m, func(link corestate.NodeLink, space string) (corestate.NodeLink, corestate.LinkAction) {
		if !link.Addresses(space, from.link()) {
			return link, corestate.LinkKeep
		}
		return link, corestate.LinkDrop
	})
	return affected
}

// repointNodeLinks переписывает все ссылки NodeLink с адреса from на адрес to
// и возвращает имена задетых источников.
//
// Реестр ссылок на УЗЕЛ (features/directions.md §9): detour источников, хопы
// цепочек, члены Auto и default селектора. Цели правил, route.final, detour
// DNS-серверов и addOutbounds Направлений сюда НЕ входят по построению: они
// адресуют корневое пространство финальных тегов по имени, и их переписывает
// (или называет) вызывающий — root_name_refs.go. Перенос В корень такую
// ссылку создаёт (новый верхний тег), но не переписывает: адресат появился, а
// не переехал.
//
// Правило блока: новый вид ссылки на узел — сначала в corestate.EditNodeLinks,
// потом в модель.
func repointNodeLinks(m *wizardmodels.WizardModel, from, to nodeContainerRef) []string {
	if m == nil || from.tag == "" || (from.folderID == to.folderID && from.tag == to.tag) {
		return nil
	}
	affected, _ := editNodeLinks(m, func(link corestate.NodeLink, space string) (corestate.NodeLink, corestate.LinkAction) {
		if !link.Addresses(space, from.link()) {
			return link, corestate.LinkKeep
		}
		return corestate.NodeLink{FolderID: to.folderID, Tag: to.tag}, corestate.LinkReplace
	})
	return affected
}

// editNodeLinks — corestate.EditNodeLinks над моделью. Возвращает имена
// задетых источников (для окна-предупреждения) и число задетых ссылок.
func editNodeLinks(m *wizardmodels.WizardModel, edit func(link corestate.NodeLink, space string) (corestate.NodeLink, corestate.LinkAction)) ([]string, int) {
	if m == nil {
		return nil, 0
	}
	places := corestate.EditNodeLinks(m.Sources, edit)
	var affected []string
	last := -1
	for _, p := range places {
		if p.Source != last {
			last = p.Source
			affected = append(affected, SourceDisplayName(m.Sources[p.Source]))
		}
	}
	return affected, len(places)
}

// ── внутренняя механика ──────────────────────────────────────────

// lookupNodeForMove находит узел по (индекс источника, сырой тег).
//
// Узел живёт в двух формах: внутри контейнера (Sources[i].Nodes) и как сам
// верхний Source (Sources[i].Node). Обе адресуются одинаково — индексом
// источника и сырым тегом, — поэтому разбор формы живёт здесь, а не
// расползается по вызывающим.
func lookupNodeForMove(m *wizardmodels.WizardModel, srcIndex int, rawTag string) (*corestate.Source, *corestate.Node, error) {
	if m == nil {
		return nil, nil, fmt.Errorf("node move: model is nil")
	}
	if srcIndex < 0 || srcIndex >= len(m.Sources) {
		return nil, nil, fmt.Errorf("node move: source index %d out of range", srcIndex)
	}
	s := &m.Sources[srcIndex]
	switch s.Kind {
	case corestate.SourceKindFolder, corestate.SourceKindSubscription:
		for i := range s.Nodes {
			if s.Nodes[i].Tag == rawTag {
				return s, &s.Nodes[i], nil
			}
		}
		return nil, nil, fmt.Errorf("node move: node %q not found in %q", rawTag, SourceDisplayName(*s))
	default:
		if s.NodeTagOrLabel() != rawTag {
			return nil, nil, fmt.Errorf("node move: node %q not found in %q", rawTag, SourceDisplayName(*s))
		}
		return s, &s.Node, nil
	}
}

// lookupFolderIndex — индекс папки по ULID. Целью *этих* переносов может быть
// только папка: подписка чужая (её состав принадлежит провайдеру), а корень
// адресуется не folderID (там он пуст у всех сразу), а отдельными операциями —
// MoveNodeToRoot / CopyNodeToRoot. Поэтому пустой ULID здесь — ошибка, а не
// «корень»: тихо принять его значило бы положить узел в первую попавшуюся
// папку.
func lookupFolderIndex(m *wizardmodels.WizardModel, folderID string) (int, error) {
	folderID = strings.TrimSpace(folderID)
	if m == nil || folderID == "" {
		return -1, fmt.Errorf("node move: destination folder is not set")
	}
	for i := range m.Sources {
		if m.Sources[i].Kind == corestate.SourceKindFolder && strings.TrimSpace(m.Sources[i].ID) == folderID {
			return i, nil
		}
	}
	return -1, fmt.Errorf("node move: folder %q not found", folderID)
}

// placeNodeIntoFolder кладёт узел в хвост папки под свободным именем и
// возвращает это имя. from — переносимый узел на прежнем месте (имени он не
// занимает), nil — копия.
//
// Хвост, а не сортировка: порядок узлов папки задаёт пользователь
// (features/sources.md §«Наполнение папки»), и приехавший узел не вправе
// раздвигать чужие позиции.
func placeNodeIntoFolder(m *wizardmodels.WizardModel, dstIndex int, node corestate.Node, from *corestate.Node) (string, error) {
	dst := &m.Sources[dstIndex]
	names := autoNames(m, dstIndex, skipNode(m, from))
	if node.Kind == corestate.SourceKindChain {
		names.policy = nil // цепочку политика папки не трогает
	}
	node.Tag = names.forNode(&node).Free(node.Tag)
	if node.Tag == "" {
		return "", fmt.Errorf("node move: node has no tag")
	}
	dst.Nodes = append(dst.Nodes, node)
	return node.Tag, nil
}

// removeNodeFromSource убирает узел из контейнера либо весь верхний Source.
func removeNodeFromSource(m *wizardmodels.WizardModel, srcIndex int, rawTag string) error {
	s := &m.Sources[srcIndex]
	switch s.Kind {
	case corestate.SourceKindFolder, corestate.SourceKindSubscription:
		for i := range s.Nodes {
			if s.Nodes[i].Tag == rawTag {
				s.Nodes = append(s.Nodes[:i], s.Nodes[i+1:]...)
				return nil
			}
		}
		return fmt.Errorf("node move: node %q vanished from %q", rawTag, SourceDisplayName(*s))
	default:
		m.Sources = append(m.Sources[:srcIndex], m.Sources[srcIndex+1:]...)
		return nil
	}
}

// containerRefOf — прежний адрес узла в терминах NodeLink.
func containerRefOf(s *corestate.Source, node *corestate.Node) nodeContainerRef {
	switch s.Kind {
	case corestate.SourceKindFolder, corestate.SourceKindSubscription:
		return nodeContainerRef{folderID: strings.TrimSpace(s.ID), tag: node.Tag}
	default:
		// Верхний узел адресуется корневым пространством: folderID пуст, тег
		// финальный — а он у корня равен сырому (политики нет).
		return nodeContainerRef{folderID: "", tag: s.NodeTagOrLabel()}
	}
}

// skipNode — место узла n в модели для namesExcept; nil — пропускать нечего.
func skipNode(m *wizardmodels.WizardModel, n *corestate.Node) func(i, j int) bool {
	return func(i, j int) bool {
		if j < 0 {
			return n == &m.Sources[i].Node
		}
		return n == &m.Sources[i].Nodes[j]
	}
}

// cloneNodeForMove — копия узла для переноса и дублирования. След правил
// импорта принадлежит подписке: копия живёт без него (SPEC 213).
func cloneNodeForMove(n corestate.Node) corestate.Node {
	c := n.Clone()
	c.NodeRuleMarks = corestate.NodeRuleMarks{}
	return c
}
