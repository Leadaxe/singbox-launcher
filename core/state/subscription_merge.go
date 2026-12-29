// File subscription_merge.go — merge свежеразобранного тела подписки в
// материализованные nodes[] контейнера (SPEC 118 W3, PLAN §3.1; SPEC 116 W1;
// правила — features/sources.md «Подписка: fetch» / «Наполнение папки»,
// features/state.md «Материализация»).
//
// Merge живёт в state, а не в fetch-сервисе: правила принадлежат модели
// (тот же уровень, что normalizeSourceShape), а fetch-сервис лишь скачал и
// разобрал тело. Ключ merge — СЫРОЙ (уникализированный парсером) тег: на нём
// висят enabled, detour и все ссылки NodeLink, поэтому обновление подписки
// их не рвёт.
//
// Ядро merge одно на два контейнера — разница только в ПОЛИТИКЕ исчезнувшего
// узла и в том, какие старые узлы вообще участвуют в сопоставлении:
//
//   - подписка (MergeSubscriptionNodes): участвуют все узлы; исчезнувший
//     УДАЛЯЕТСЯ — состав подписки принадлежит провайдеру;
//   - папка (MergeFolderNodesFromSubscription): участвуют только узлы с
//     origin.subUrl == залитого URL; исчезнувший РАЗЫМЕНОВЫВАЕТСЯ (origin.subUrl
//     обнуляется), но остаётся на своём месте — папка территория пользователя,
//     подписка из неё не удаляет (features/sources.md §«Наполнение папки»).
package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/config/configtypes"
)

// SubFetchMaterial — материализованный итог одного достоверного разбора тела:
// узлы в порядке тела провайдера + признак обрезки капом.
type SubFetchMaterial struct {
	Nodes []Node
	// Truncated — разбор упёрся в кап max_nodes: обновлять и добавлять можно,
	// удалять «исчезнувших» — запрещено (SPEC 113-A: «исчез» неотличим от
	// «остался за капом»). Для папки тем же запретом закрыто разыменование.
	Truncated bool
	// SourceID — id подписки, чьи это узлы. Нужен заливке в папку: ссылки
	// узлов материала на соседей по той же подписке (`{folder_id: SourceID,
	// tag}`) переуказываются на их копии в папке (repointFolderDetours).
	// Пусто — такие ссылки не трогаются. Обновлению самой подписки не нужен.
	SourceID string
	// RuleDisabled — итог правил импорта по сырому тегу (SPEC 213): true —
	// выключить, false — включить. Узла нет в карте — правила его не касались.
	RuleDisabled map[string]bool
}

// applyRuleVerdicts ставит итог enable/disable правил импорта поверх отметок
// узлов: правило сильнее ручного выбора, как в L×Box.
//
// Узел, отвергнутый ядром, правило не включает: тело то же, ядро отвергло бы
// его снова, и каждое обновление подписки ломало бы следующую сборку.
func applyRuleVerdicts(nodes []Node, verdicts map[string]bool) {
	for i := range nodes {
		n := &nodes[i]
		off, ok := verdicts[n.Tag]
		if !ok || n.IsUnsupported() {
			continue
		}
		switch {
		case off && n.Enabled:
			n.Enabled = false
			n.DisabledByRule = true
		case !off && n.CoreRejectedReason() == "":
			n.Enabled = true
		}
	}
}

// refreshMergedNode переносит пользовательские пометки со старого узла на
// свежий: enabled и (только у Server) detour. Общая половина обоих merge.
//
// Возвращает warning, если detour потерян сменой вида узла у провайдера.
//
// newlyOff — узел приезжает выключенным, а прежний под этим именем таким не
// был (вид сменил сам узел или его звено): включали не его.
func refreshMergedNode(fresh *Node, old *Node, newlyOff bool) string {
	if old.IsUnsupported() && !fresh.IsUnsupported() {
		// Запись починилась у провайдера: узел оживает ОБЫЧНЫМ, на своём
		// месте. `enabled=false` неразобранной записи — не выбор пользователя,
		// а её собственная невозможность (включение у неё запрещено), и
		// перенести эту отметку на живой узел значило бы выключить его за
		// пользователя. Свежий узел приходит включённым — как всякий новый.
		return ""
	}
	fresh.Enabled = old.Enabled && !newlyOff
	// Вердикт ядра (SPEC 132, PARSING_PRINCIPLES §9.4) привязан к ТЕЛУ узла: то же тело —
	// вердикт держится и узел остаётся выключенным С объяснением; другое
	// тело — вердикт недействителен, запись стирается и узел включается
	// обратно, чтобы следующая сборка проверила его заново. Метод правит
	// Enabled, поэтому зовётся ПОСЛЕ его переноса.
	fresh.CarryCoreVerdict(old)
	if fresh.IsUnsupported() {
		// Обратный случай: узел сломался у провайдера. Включённой
		// неразобранная запись не бывает — модель этой формы не держит.
		fresh.Enabled = false
	}
	if old.Detour == nil && old.HandshakeDetour == nil {
		return ""
	}
	if fresh.Kind == SourceKindServer {
		fresh.Detour = clonePtr(old.Detour)
		fresh.HandshakeDetour = clonePtr(old.HandshakeDetour)
		return ""
	}
	// detour существует только у Server (SPEC Т2): узел сменил вид у
	// провайдера — пометка теряется, но не молча.
	return fmt.Sprintf("node %q: detour dropped — node kind changed to %q", fresh.Tag, fresh.Kind)
}

// MergeSubscriptionNodes сливает свежий материал в sub.Nodes по сырому тегу:
//
//   - совпавший тег — body/origin/состав группы освежаются из свежего тела,
//     а пользовательские enabled и detour живут;
//   - новый тег — узел добавляется включённым, а вида off_in_subscription —
//     выключенным (arrivingOff);
//   - исчезнувший тег — удаляется (состав подписки принадлежит провайдеру),
//     НО при truncated удаление запрещено — узел остаётся как был;
//   - порядок nodes[] после merge = порядок свежего тела (выжившие занимают
//     позицию тела, а не старую); удержанные truncated-узлы — в хвосте в
//     прежнем относительном порядке.
//
// trusted=false — недостоверный ответ (ошибка сети, пустое тело, обрыв
// разбора): nodes[] не трогаются ВООБЩЕ (SPEC 113-A), вызывающий пишет
// только updateStatus.
//
// PendingDisabled (вердикт O2): одноразовые отметки выключения импорта
// бэкапа применяются по сырым тегам на первом достоверном fetch и стираются;
// при truncated несматченные теги переживают до следующего fetch.
//
// Возвращает (changed, warnings): changed — состав/содержимое nodes[]
// реально изменились (сигнал «конфиг устарел»), warnings — деградации merge
// (потерянный detour при смене вида узла, несматченные pending-отметки).
func MergeSubscriptionNodes(sub *Source, res *SubFetchMaterial, trusted bool) (bool, []string) {
	if sub == nil || sub.Kind != SourceKindSubscription {
		return false, nil
	}
	if !trusted || res == nil {
		return false, nil
	}

	var warns []string
	before, _ := json.Marshal(sub.Nodes)

	oldByTag := make(map[string]*Node, len(sub.Nodes))
	for i := range sub.Nodes {
		oldByTag[sub.Nodes[i].Tag] = &sub.Nodes[i]
	}

	offNow, offBefore := arrivingOff(res.Nodes), arrivingOff(sub.Nodes)
	merged := make([]Node, 0, len(res.Nodes))
	freshTags := make(map[string]bool, len(res.Nodes))
	for _, fresh := range res.Nodes {
		// Копия ПОВЕРХНОСТНАЯ: Origin/Detour/Hops/Group — указатели и слайсы,
		// общие с материалом вызывающего. Писать по ним на месте нельзя;
		// merge и не пишет — refreshMergedNode сажает detour на клон, а
		// setNodeSubURL — origin.
		n := fresh
		freshTags[n.Tag] = true
		if old, ok := oldByTag[n.Tag]; ok {
			// Совпавший: пользовательские пометки живут, содержимое — свежее.
			// Отметка правила импорта — не выбор пользователя: она снимается
			// здесь и ставится заново итогом правил ниже.
			if old.DisabledByRule {
				o := *old
				o.Enabled = true
				old = &o
			}
			if w := refreshMergedNode(&n, old, offNow[n.Tag] && !offBefore[n.Tag]); w != "" {
				warns = append(warns, w)
			}
		}
		merged = append(merged, n)
	}

	// Исчезнувшие: удаляются; при truncated — удерживаются в хвосте.
	if res.Truncated {
		for i := range sub.Nodes {
			if !freshTags[sub.Nodes[i].Tag] {
				merged = append(merged, sub.Nodes[i])
			}
		}
	}

	sub.Nodes = merged

	// Одноразовые отметки выключения импорта бэкапа (O2).
	if len(sub.PendingDisabled) > 0 {
		var remaining []string
		for _, tag := range sub.PendingDisabled {
			matched := false
			for i := range sub.Nodes {
				if sub.Nodes[i].Tag == tag {
					sub.Nodes[i].Enabled = false
					matched = true
				}
			}
			if matched {
				continue
			}
			if res.Truncated {
				// Узел мог остаться за капом — отметку не выбрасываем.
				remaining = append(remaining, tag)
			} else {
				warns = append(warns, fmt.Sprintf("pending disable mark %q matched no node — dropped", tag))
			}
		}
		sub.PendingDisabled = remaining
	}

	applyRuleVerdicts(sub.Nodes, res.RuleDisabled)

	after, _ := json.Marshal(sub.Nodes)
	return !bytes.Equal(before, after), warns
}

// MergeFolderNodesFromSubscription заливает свежий материал подписки subURL в
// nodes[] ПАПКИ (SPEC 116 §Д1, критерий A5). Тот же merge по сырому тегу, но
// с политикой папки:
//
//   - участвуют только узлы папки с origin.subUrl == subURL; узлы с другим
//     subUrl или без него не сопоставляются, не двигаются и не трогаются
//     вовсе — папка может держать вручную созданные узлы и заливки из
//     нескольких подписок;
//   - совпал → body/origin.raw освежены, enabled/detour/ПОЗИЦИЯ сохранены
//     (порядок папки задаёт пользователь, а не провайдер);
//   - новый → добавлен включённым в хвост, origin.subUrl проставлен;
//   - исчезнувший у провайдера → НЕ удаляется: origin.subUrl обнуляется
//     (узел становится ручным) + warning;
//   - Truncated=true → разыменование не выполняется вовсе («исчез»
//     неотличим от «остался за капом», SPEC 113-A);
//   - trusted=false → nodes[] не трогаются вообще (как у подписки);
//   - Auto, приехавший заливкой, переуказывает members на узлы ПАПКИ
//     (repointFolderAutoMembers); член без копии в папке — prune с warning;
//   - detour узла, приехавшего заливкой, на соседа по подписке (релей
//     BYPASS) переуказывается на копию соседа в папке
//     (repointFolderDetours); копии нет — detour остаётся на подписке.
//
// PendingDisabled у папки не существует (поле подписочное) — не трогается.
//
// Возвращает (changed, warnings) в том же смысле, что MergeSubscriptionNodes.
func MergeFolderNodesFromSubscription(folder *Source, subURL string, res *SubFetchMaterial, trusted bool) (bool, []string) {
	if folder == nil || folder.Kind != SourceKindFolder || subURL == "" {
		return false, nil
	}
	if !trusted || res == nil {
		return false, nil
	}

	var warns []string
	before, _ := json.Marshal(folder.Nodes)

	// Индекс участвующих: только узлы этой заливки. Тег уникален в рамках
	// контейнера, но узел с тем же тегом и ЧУЖИМ subUrl участником не
	// становится — переписать его заливкой значило бы украсть чужой узел.
	ownedIdx := make(map[string]int, len(folder.Nodes))
	for i := range folder.Nodes {
		if nodeSubURL(&folder.Nodes[i]) == subURL {
			ownedIdx[folder.Nodes[i].Tag] = i
		}
	}

	nodes := folder.Nodes
	freshTags := make(map[string]bool, len(res.Nodes))
	// touched — сырые теги узлов, реально приехавших ЭТОЙ заливкой (совпавшие
	// освежены + добавленные). Отвергнутые коллизией сюда не попадают: чужой
	// узел с тем же тегом заливка не трогает и его members не переписывает.
	touched := make(map[string]bool, len(res.Nodes))
	var added []Node
	offNow, offBefore := arrivingOff(res.Nodes), arrivingOff(nodes)
	for _, fresh := range res.Nodes {
		// Поверхностная копия — см. MergeSubscriptionNodes. Здесь это особенно
		// важно: материал заливки — живые узлы подписки-источника, и правка
		// origin на месте отвязала бы их от провайдера.
		n := fresh
		// След правил импорта остаётся у подписки (SPEC 213).
		n.NodeRuleMarks = NodeRuleMarks{}
		freshTags[n.Tag] = true
		if idx, ok := ownedIdx[n.Tag]; ok {
			// Совпавший: содержимое свежее, пометки и ПОЗИЦИЯ старые.
			if w := refreshMergedNode(&n, &nodes[idx], offNow[n.Tag] && !offBefore[n.Tag]); w != "" {
				warns = append(warns, w)
			}
			setNodeSubURL(&n, subURL)
			nodes[idx] = n
			touched[n.Tag] = true
			continue
		}
		if nodeTagTaken(nodes, n.Tag) || nodeTagTaken(added, n.Tag) {
			// Тег занят чужим узлом папки (ручным или заливкой другой
			// подписки): подменять его нельзя, а второй узел с тем же сырым
			// тегом порвал бы идентичность в контейнере. Узел деградирует
			// с warning — перенос решает пользователь.
			warns = append(warns, fmt.Sprintf("node %q: raw tag already taken in folder by another node — not merged", n.Tag))
			continue
		}
		// Новый: включён, помечен родной подпиской, в хвост. Узел вида,
		// который подписка приносит выключенным, — как был в материале.
		n.Enabled = n.Enabled || !offNow[n.Tag]
		setNodeSubURL(&n, subURL)
		touched[n.Tag] = true
		added = append(added, n)
	}

	// Исчезнувшие у провайдера: разыменование, не удаление. При truncated
	// не выполняется вовсе.
	if !res.Truncated {
		for i := range nodes {
			if nodeSubURL(&nodes[i]) != subURL {
				continue
			}
			if freshTags[nodes[i].Tag] {
				continue
			}
			setNodeSubURL(&nodes[i], "")
			warns = append(warns, fmt.Sprintf("node %q: disappeared at provider — kept in folder, unlinked from subscription", nodes[i].Tag))
		}
	}

	if len(added) > 0 {
		nodes = append(nodes, added...)
	}
	folder.Nodes = nodes

	// Auto приехал из ЧУЖОГО контейнера: его members адресуют подписку-источник
	// (features/sources.md §Auto — «Auto при копии/заливке в папку переуказывает
	// members на узлы папки»). Пройти обязательно ПОСЛЕ того, как состав папки
	// сложился целиком: член мог приехать этой же заливкой и лечь в хвост позже
	// самой группы.
	warns = append(warns, repointFolderAutoMembers(folder, subURL, touched)...)
	repointFolderDetours(folder, subURL, res.SourceID, touched)

	after, _ := json.Marshal(folder.Nodes)
	return !bytes.Equal(before, after), warns
}

// repointFolderAutoMembers переуказывает members Auto-узлов, приехавших этой
// заливкой, на узлы ПАПКИ (совпадение по сырому тегу); член, чьей копии в
// папке не оказалось, — prune с warning (features/sources.md §Auto).
//
// Почему это ядро merge, а не отдельный проход UI: решение «член не попал»
// принимается ровно тем знанием, которым владеет merge — состав папки ПОСЛЕ
// заливки. Пересчитывать его снаружи значило бы завести вторую копию правил
// коллизии тега, а с ней и расхождение.
//
// Трогаются только узлы `touched` — приехавшие этой заливкой. Ручной Auto
// папки и заливка другой подписки свои members уже настроили, и «поправить»
// их здесь означало бы стереть чужое решение.
//
// Копией члена считается узел папки, принадлежащий ЭТОЙ ЖЕ заливке
// (`origin.subUrl == subURL`), а не любой одноимённый: тег, отбитый коллизией,
// занят ЧУЖИМ узлом (ручным или заливкой другой подписки), и увести член на
// него значило бы молча подменить состав группы соседним узлом пользователя.
// Такой член — как раз тот, «чья копия в папку не попала».
//
// Prune, а не fail-closed: битый член выпадает, группа живёт (features/
// sources.md §Auto). Группа, потерявшая всех членов, здесь НЕ удаляется —
// пустую группу отбрасывает эмиссия с собственным warning, а узел из папки
// молча вынести нельзя: папка территория пользователя.
func repointFolderAutoMembers(folder *Source, subURL string, touched map[string]bool) []string {
	if folder == nil || len(touched) == 0 {
		return nil
	}
	inFolder := fillCopyTags(folder, subURL)

	var warns []string
	for i := range folder.Nodes {
		n := &folder.Nodes[i]
		if n.Kind != SourceKindAuto || n.Group == nil || !touched[n.Tag] {
			continue
		}
		if nodeSubURL(n) != subURL {
			continue
		}
		kept := make([]NodeLink, 0, len(n.Group.Members))
		for _, mem := range n.Group.Members {
			if !inFolder[mem.Tag] {
				warns = append(warns, fmt.Sprintf(
					"group %q: member %q has no copy in the folder — pruned", n.Tag, mem.Tag))
				continue
			}
			kept = append(kept, NodeLink{Type: configtypes.LinkTypeNode, FolderID: folder.ID, Tag: mem.Tag})
		}
		// Members копируются в НОВЫЙ слайс: узел — поверхностная копия материала
		// вызывающего, и правка на месте переписала бы состав группы САМОЙ
		// подписки (тот же довод, что у setNodeSubURL).
		g := *n.Group
		g.Members = kept
		// Умолчание селектора — тоже ссылка на члена: снявшийся с состава
		// default роняет селектор, поэтому он снимается вместе с членом
		// (features/sources.md §Auto — «обязан входить в состав»), а
		// оставшийся переуказывается на копию в папке, как и члены. Новый
		// экземпляр: указатель общий с группой САМОЙ подписки.
		if g.Default != nil {
			if !inFolder[g.Default.Tag] {
				warns = append(warns, fmt.Sprintf(
					"group %q: default %q has no copy in the folder — cleared", n.Tag, g.Default.Tag))
				g.Default = nil
			} else {
				g.Default = &NodeLink{FolderID: folder.ID, Tag: g.Default.Tag}
			}
		}
		n.Group = &g
	}
	return warns
}

// repointFolderDetours переуказывает detour узлов, приехавших этой заливкой,
// с узла ПОДПИСКИ на его копию в папке (NODE_LINK.md §6, «заливка подписки в
// папку»).
//
// Материал заливки — узлы подписки как есть, и их detour адресует
// подписку-источник: у владельца BYPASS это служебный релей `<тег> · relay`
// той же подписки (core/config/relay_materialize.go). Оставь ссылку как есть
// — и копия в папке дозванивалась бы через узел ПОДПИСКИ, а при выключенной
// или удалённой подписке выпадала бы из конфига, хотя копия релея лежит
// рядом.
//
// Правило то же, что у членов группы (repointFolderAutoMembers): копией цели
// считается узел папки из ЭТОЙ ЖЕ заливки с тем же сырым тегом. Копии нет
// (релей не лёг из-за занятого тега) — ссылка остаётся на подписке:
// подменить цель соседним узлом папки нельзя (NODE_LINK.md §6 правило 3), а
// снять detour значило бы молча пустить узел напрямую. Ссылки не на
// подписку-источник — ручной detour пользователя, переживший merge, — не
// трогаются.
func repointFolderDetours(folder *Source, subURL, subID string, touched map[string]bool) {
	subID = strings.TrimSpace(subID)
	if folder == nil || subID == "" || len(touched) == 0 {
		return
	}
	copies := fillCopyTags(folder, subURL)
	for i := range folder.Nodes {
		n := &folder.Nodes[i]
		if !touched[n.Tag] || nodeSubURL(n) != subURL {
			continue
		}
		for _, l := range []**NodeLink{&n.Detour, &n.HandshakeDetour} {
			if *l == nil || strings.TrimSpace((*l).FolderID) != subID || !copies[(*l).Tag] {
				continue
			}
			// Новый экземпляр, а не правка по указателю: узел — поверхностная
			// копия материала вызывающего (тот же довод, что у setNodeSubURL).
			*l = &NodeLink{FolderID: folder.ID, Tag: (*l).Tag}
		}
	}
}

// fillCopyTags — сырые теги узлов папки, принадлежащих заливке subURL: ими
// адресуются копии узлов подписки.
func fillCopyTags(folder *Source, subURL string) map[string]bool {
	out := make(map[string]bool, len(folder.Nodes))
	for i := range folder.Nodes {
		if nodeSubURL(&folder.Nodes[i]) == subURL {
			out[folder.Nodes[i].Tag] = true
		}
	}
	return out
}

// nodeSubURL — subUrl узла ("" у ручного узла и узла без origin).
func nodeSubURL(n *Node) string {
	if n == nil || n.Origin == nil {
		return ""
	}
	return n.Origin.SubURL
}

// setNodeSubURL проставляет/обнуляет origin.subUrl. Пустой url на узле без
// origin — не повод рождать пустой origin.
//
// Origin ПЕРЕСАЖИВАЕТСЯ на клон, а не правится на месте: Node — структура с
// указателем Origin, поэтому копия узла (`n := fresh`) делит origin с
// оригиналом. Заливка папки работает как раз на таких копиях материала
// вызывающего (SubFetchMaterial.Nodes — живые узлы подписки), и правка на
// месте переписала бы origin.subUrl САМОЙ подписки, отвязав её узлы от
// провайдера. Клон рвёт это разделение; поля Origin — только строки, так что
// поверхностного копирования структуры достаточно.
func setNodeSubURL(n *Node, url string) {
	if n == nil {
		return
	}
	if n.Origin == nil {
		if url == "" {
			return
		}
		n.Origin = &Origin{SubURL: url}
		return
	}
	o := *n.Origin
	o.SubURL = url
	n.Origin = &o
}

// nodeTagTaken — сырой тег уже занят каким-то узлом набора.
func nodeTagTaken(nodes []Node, tag string) bool {
	for i := range nodes {
		if nodes[i].Tag == tag {
			return true
		}
	}
	return false
}
