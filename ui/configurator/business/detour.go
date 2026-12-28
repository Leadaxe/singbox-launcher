// Package business — SPEC 077 → SPEC 118: выбор цели дозвона (detour) для
// окна источника.
//
// В модели v7 у цели ОДНА форма — `NodeLink` (features/directions.md §6):
// либо ссылка корневого пространства финальных тегов (Направление, replace-тег
// свёрнутой папки, верхний узел), либо пара «id папки + сырой тег узла в ней».
// Прежней тройни detour_tag / detour_node_source_id / detour_node_hash
// больше нет — здесь остался один выбор с одним значением.
package business

import (
	"strconv"
	"strings"

	"singbox-launcher/core/config"
	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// detourExcludedBuiltins are service/auto outbounds that make no sense as a
// proxy-chain hop and are never offered as detour targets (SPEC 077):
//   - direct-out / reject / drop — built-in service outbounds;
//   - auto-proxy-out — the default template's urltest auto-select group.
//
// Note: auto-proxy-out is the default template's tag; a custom template that
// renames its auto group would have that group leak in (acceptable — chaining
// through an urltest group still works, it just isn't filtered).
var detourExcludedBuiltins = map[string]struct{}{
	wizardmodels.DefaultOutboundTag: {}, // direct-out
	wizardmodels.RejectActionName:   {}, // reject
	"drop":                          {},
	"auto-proxy-out":                {},
}

// DetourChoice — что означает одна опция пикера: готовая ссылка модели.
//
// Финальный конфиговый тег в выборе не хранится: он вычисляется на каждой
// сборке (тег-политика папки), и хранимый протухал бы от её правки — ровно
// тот класс багов, ради которого SPEC 112 снёс контент-хеш.
type DetourChoice struct {
	// Link — ссылка, которая уедет в Source.Detour. nil = «без detour».
	Link *corestate.NodeLink
	// Label — подпись выбранного узла для текстов формы.
	Label string
	// Kind — ветка пикера-дерева: Направление или узел.
	Kind DetourKind
	// Display — строка внутри ветки: без маркера узла, с номером дубля.
	Display string
	// Missing — действующий выбор, цели которого больше нет в конфиге
	// (удалена, выключена, папка пропала). Показывается, чтобы его было
	// видно и можно было сменить.
	Missing bool
	// MissingNote — что стало с выбором вместо «(missing)»; у Default direction
	// трафик не пропадает, а идёт в основное Направление.
	MissingNote string
	// Loop — группа свёртки, из которой переходы ведут обратно к носителю:
	// показывается, но выбрать её нельзя (SPEC 182).
	Loop bool
	// System — системная цель (direct-out, block-out, reject, drop). Есть
	// хоть одна — пикер цели правила раскладывает листья по несворачиваемым
	// ветвям System и Directions (решение владельца 03.12.2026).
	System bool
	// Detail — вид цели справа от имени («VLESS», «Tailscale», «auto · 3»);
	// в закрытом поле — «имя · вид» (SPEC 205). Пусто — без колонки.
	Detail string
	// Branch / BranchTitle — у узла папки (DetourKindFolder): ULID папки,
	// своя ветка на папку, и её заголовок (имя папки). В закрытом поле узел
	// папки показывается Label: у detour — «папка / тег», у цели правила —
	// финальный тег.
	Branch, BranchTitle string
	// Head — опция и есть строка своей ветки: группа свёрнутой папки или подписки
	// (SPEC 205 §14). Уголок раскрывает серверы, сама строка выбирается.
	Head bool
	// Subscription — ветка Head принадлежит подписке, а не папке: другой значок.
	Subscription bool
}

// DetourKind — ветка дерева, в которой стоит опция.
type DetourKind int

const (
	// DetourKindNone — «без detour», стоит вне веток.
	DetourKindNone DetourKind = iota
	// DetourKindDirection — Направление или группа пресета.
	DetourKindDirection
	// DetourKindNode — конкретный узел.
	DetourKindNode
	// DetourKindReplaceGroup — группа свёртки источника (SPEC 182).
	DetourKindReplaceGroup
	// DetourKindServer — корневой узел Sources (сервер, цепочка, авто-группа)
	// как цель правила или detour DNS-сервера (SPEC 205).
	DetourKindServer
	// DetourKindSystem — системные цели правила (direct-out, block-out,
	// reject, drop): своя несворачиваемая ветка.
	DetourKindSystem
	// DetourKindFolder — узел папки: по ветке на папку (DetourChoice.Branch)
	// после корневых узлов (решение владельца 11.12.2026).
	DetourKindFolder
)

// detourNodeMarker prefixes single-node option keys so a node labelled like a
// Direction tag never collides with it. The tree picker shows nodes without
// it (DetourChoice.Display) — the branch tells them apart.
const detourNodeMarker = "» "

// DetourOptionsWithNodes строит опции пикера «Detour server» и текущий выбор.
//
// Предлагаются только устойчивые, осмысленные цели:
//   - Направления и активные группы пресетов (GetAvailableOutbounds), кроме
//     служебных (detourExcludedBuiltins);
//   - группы свёртки чужих источников (ReplaceGroupTargets, SPEC 182);
//   - верхние узлы-серверы (кроме самого источника).
//
// options[0] — всегда noneLabel (сбрасывает detour). Повисший прежний выбор
// (цели больше нет) дописывается в конец, чтобы остаться видимым и стираемым.
//
// choices — карта «показанная строка → её смысл».
func DetourOptionsWithNodes(model *wizardmodels.WizardModel, source *corestate.Source, noneLabel string) (options []string, selected string, choices map[string]DetourChoice) {
	h := detourHolder{}
	if source != nil {
		h.cur = source.Detour
		h.selfID = source.ID
		if source.Replace != nil {
			h.replaceTag = source.Replace.Tag
		}
	}
	return detourOptionsFor(model, h, noneLabel)
}

// DetourOptionsForNode — тот же пикер для узла ВНУТРИ контейнера (папка,
// подписка).
//
// Отдельного резолва здесь нет и быть не должно: ссылка (NodeLink) у всех
// носителей одна и та же — пара «id папки + сырой тег», где пустой FolderID
// означает корневое пространство (features/directions.md). Разными были лишь
// три входа — текущая ссылка, свои replace-теги и собственный ID для
// самоисключения, — и они вынесены в detourHolder. Вторая реализация пикера
// разъехалась бы с первой на первой же правке правил fail-closed.
//
// folderID — контейнер, в котором лежит узел (его ID); rawTag — сырой тег
// самого узла: через себя цепочку не строят.
func DetourOptionsForNode(model *wizardmodels.WizardModel, node *corestate.Node, folderID, rawTag, noneLabel string) (options []string, selected string, choices map[string]DetourChoice) {
	h := detourHolder{selfFolderID: folderID, selfRawTag: rawTag}
	if node != nil {
		h.cur = node.Detour
	}
	return detourOptionsFor(model, h, noneLabel)
}

// detourHolder — носитель detour глазами пикера: всё, что ему нужно знать о
// том, КТО выбирает цель. Источник и узел контейнера различаются только этим.
type detourHolder struct {
	// cur — действующая ссылка носителя.
	cur *corestate.NodeLink
	// selfID — ID носителя-источника (пусто у узла контейнера).
	selfID string
	// replaceTag — тег свёртки носителя-папки (пусто у остальных).
	replaceTag string
	// selfFolderID / selfRawTag — адрес носителя-узла внутри контейнера.
	selfFolderID, selfRawTag string
}

func detourOptionsFor(model *wizardmodels.WizardModel, holder detourHolder, noneLabel string) (options []string, selected string, choices map[string]DetourChoice) {
	return detourOptionsWithout(model, holder, noneLabel, nil)
}

// detourOptionsWithout — тот же список без корневых имён skip: действующий выбор,
// который в него попал, показывается как пропавшая цель.
func detourOptionsWithout(model *wizardmodels.WizardModel, holder detourHolder, noneLabel string, skip map[string]bool) (options []string, selected string, choices map[string]DetourChoice) {
	options = []string{noneLabel}
	choices = map[string]DetourChoice{}
	inOptions := map[string]struct{}{noneLabel: {}}

	// Свои replace-теги: свёрнутая папка не может ходить через собственную
	// же замену — это ссылка на саму себя.
	own := map[string]struct{}{}
	if holder.replaceTag != "" {
		own[holder.replaceTag] = struct{}{}
		own[holder.replaceTag+"-auto"] = struct{}{}
	}

	// Системные outbound'ы шаблона (`direct-out`, `block-out`) хопом цепочки
	// не бывают: через блокировку дозвона нет, через direct — это «без
	// detour». Список выше их не знает: имя блокировки задаёт шаблон.
	system := map[string]struct{}{}
	if model != nil && model.TemplateData != nil {
		for _, tag := range model.TemplateData.SystemOutboundTags() {
			system[tag] = struct{}{}
		}
	}

	// Группы свёртки — отдельной веткой, общим с цепочкой списком. Их теги
	// могут прийти и через опции Направлений (GetAvailableOutbounds отдаёт
	// объявленные имена из addOutbounds) — там они пропускаются, чтобы
	// группа не оказалась в двух ветках.
	groups := ReplaceGroupTargets(model, LinkHolder{
		SourceID: holder.selfID, FolderID: holder.selfFolderID, RawTag: holder.selfRawTag,
	})
	groupTags := map[string]struct{}{}
	twinOf := map[string]ReplaceGroupTarget{}
	for _, g := range groups {
		groupTags[g.Tag] = struct{}{}
		if g.TwinTag != "" {
			groupTags[g.TwinTag] = struct{}{}
			twinOf[g.TwinTag] = g
		}
	}

	for _, tag := range GetAvailableOutbounds(model) {
		if _, isGroup := groupTags[tag]; isGroup {
			continue
		}
		if _, isBuiltin := detourExcludedBuiltins[tag]; isBuiltin {
			continue // service/auto outbound — never a chain hop
		}
		if _, isSystem := system[tag]; isSystem {
			continue
		}
		if _, isOwn := own[tag]; isOwn || skip[tag] {
			continue
		}
		options = append(options, tag)
		inOptions[tag] = struct{}{}
		choices[tag] = DetourChoice{Link: &corestate.NodeLink{Tag: tag}, Label: tag, Kind: DetourKindDirection, Display: tag}
	}

	for _, g := range groups {
		if _, dup := inOptions[g.Tag]; dup {
			continue
		}
		options = append(options, g.Tag)
		inOptions[g.Tag] = struct{}{}
		choices[g.Tag] = DetourChoice{Link: &corestate.NodeLink{Tag: g.Tag}, Label: g.Tag,
			Kind: DetourKindReplaceGroup, Display: g.Tag, Loop: g.Loop}
	}

	cur := holder.cur
	selectedDisplay := ""
	graph := newDetourGraph(model)
	linkHolder := LinkHolder{SourceID: holder.selfID, FolderID: holder.selfFolderID, RawTag: holder.selfRawTag}

	// Верхние узлы-серверы: они тоже законные цели (SPEC 112-A) — их тег
	// корневой, уникализация ему не нужна.
	if model != nil {
		for i := range model.Sources {
			s := &model.Sources[i]
			if s.Kind != wizardmodels.SourceKindServer {
				continue
			}
			// Выключенный узел в конфиг не идёт, и целью detour быть не может:
			// выбор указал бы в пустоту, а сборка уронила бы носителя
			// fail-closed. Список целей обязан совпадать с тем, что реально
			// попадёт в config.json — то же правило, что у Направлений
			// (GetAvailableOutbounds пропускает Disabled).
			//
			// Действующий выбор при этом не теряется: ветка ниже показывает
			// его отдельной строкой, даже если цель погасла, — иначе человек
			// не узнал бы, куда ведёт fail-closed на сборке.
			if !s.Enabled {
				continue
			}
			if holder.selfID != "" && s.ID == holder.selfID {
				continue // цепочка через самого себя
			}
			// Узел контейнера тоже не ходит через себя: у корневого узла
			// адрес — пустой FolderID и его сырой тег.
			if holder.selfFolderID == "" && holder.selfRawTag != "" &&
				strings.TrimSpace(s.NodeTagOrLabel()) == holder.selfRawTag {
				continue
			}
			nodeTag := strings.TrimSpace(s.NodeTagOrLabel())
			if nodeTag == "" {
				continue // безымянный узел адресовать нечем
			}
			if skip != nil && config.IsTerminalBody(s.Body) {
				continue // прямой или блокирующий выход
			}
			label := s.Label
			if label == "" {
				label = nodeTag
			}
			display := uniqueNodeDisplay(choices, label)
			options = append(options, display)
			link := &corestate.NodeLink{Tag: nodeTag}
			choices[display] = DetourChoice{Link: link, Label: label,
				Kind: DetourKindNode, Display: strings.TrimPrefix(display, detourNodeMarker),
				Loop: graph.leadsBack(linkHolder, link)}
			if selectedDisplay == "" && cur != nil && cur.FolderID == "" && cur.Tag == nodeTag {
				selectedDisplay = display
			}
		}

		// Узлы папок — по ветке на включённую папку (решение владельца
		// 11.12.2026: «detour выбрать как стендэлон так и из папки»).
		// Ссылка — пара «id папки + сырой тег», сборка её разрешает у любого
		// носителя (NODE_LINK.md §5.1 № 1). Подписки не предлагаются: их
		// состав меняется с каждым обновлением. Папке, которая выбирает
		// общий detour, своя ветка не показывается: её узлы без личного
		// detour получили бы ссылку на самих себя.
		for i := range model.Sources {
			f := &model.Sources[i]
			if f.Kind != wizardmodels.SourceKindFolder || !f.Enabled || f.ID == "" {
				continue
			}
			if holder.selfID != "" && f.ID == holder.selfID {
				continue
			}
			name := strings.TrimSpace(f.Name)
			if name == "" {
				name = strings.TrimSpace(f.Label)
			}
			if name == "" {
				name = f.ID
			}
			for j := range f.Nodes {
				n := &f.Nodes[j]
				tag := strings.TrimSpace(n.Tag)
				if !n.Enabled || n.Kind != wizardmodels.SourceKindServer || tag == "" {
					continue
				}
				if skip != nil && config.IsTerminalBody(n.Body) {
					continue
				}
				if holder.selfFolderID == f.ID && holder.selfRawTag == tag {
					continue // через себя цепочку не строят
				}
				label := name + " / " + tag
				display := uniqueNodeDisplay(choices, label)
				options = append(options, display)
				link := &corestate.NodeLink{FolderID: f.ID, Tag: tag}
				choices[display] = DetourChoice{Link: link, Label: label, Kind: DetourKindFolder,
					Display: tag, Branch: f.ID, BranchTitle: name,
					Loop: graph.leadsBack(linkHolder, link)}
				if selectedDisplay == "" && cur != nil && cur.FolderID == f.ID && cur.Tag == tag {
					selectedDisplay = display
				}
			}
		}
	}

	selected = noneLabel
	switch {
	case cur == nil || strings.TrimSpace(cur.Tag) == "":
		// без detour
	case selectedDisplay != "":
		selected = selectedDisplay
	case cur.FolderID == "":
		// Ссылка корневого пространства: либо живая опция выше, либо повисшая.
		selected = cur.Tag
		if _, ok := inOptions[selected]; !ok {
			options = append(options, selected) // dangling — keep visible/clearable
			// Ветку повисшей цели определяет то, чем тег был: выключенный
			// верхний узел остаётся в «Узлах», остальное — Направление.
			// Двойник `<tag>-auto` живой группы целью не предлагается, но
			// ссылка на него рабочая — «пропавшей» она не помечается.
			kind, missing, loop := DetourKindDirection, true, false
			if g, isTwin := twinOf[cur.Tag]; isTwin {
				kind, missing, loop = DetourKindReplaceGroup, false, g.Loop
			} else if modelHasRootNodeTag(model, cur.Tag) {
				kind = DetourKindNode
			} else if modelHasReplaceTag(model, cur.Tag) {
				kind = DetourKindReplaceGroup
			}
			choices[selected] = DetourChoice{Link: &corestate.NodeLink{Tag: cur.Tag}, Label: cur.Tag,
				Kind: kind, Display: cur.Tag, Missing: missing, Loop: loop}
		}
	default:
		// Ссылка на узел ПАПКИ. Узлы папок пикер не перечисляет (их сотни),
		// но повисший/действующий выбор обязан остаться видимым и стираемым:
		// иначе пользователь не узнал бы, куда ведёт fail-closed на сборке.
		label := cur.Tag
		if model != nil {
			if folder := findSourceByID(model, cur.FolderID); folder != nil && folder.Name != "" {
				label = folder.Name + " / " + cur.Tag
			}
		}
		display := uniqueNodeDisplay(choices, label)
		options = append(options, display)
		link := *cur
		choices[display] = DetourChoice{Link: &link, Label: label, Kind: DetourKindNode,
			Display: strings.TrimPrefix(display, detourNodeMarker), Missing: !folderHasNode(model, cur)}
		selected = display
	}
	return options, selected, choices
}

// uniqueNodeDisplay — строка опции узла: маркер + подпись, дубль подписи
// получает номер.
func uniqueNodeDisplay(choices map[string]DetourChoice, label string) string {
	display := detourNodeMarker + label
	for n := 2; ; n++ {
		if _, dup := choices[display]; !dup {
			return display
		}
		display = detourNodeMarker + label + " (" + strconv.Itoa(n) + ")"
	}
}

// modelHasRootNodeTag — есть ли среди верхних узлов-серверов узел с таким
// тегом (включённый или нет).
func modelHasRootNodeTag(model *wizardmodels.WizardModel, tag string) bool {
	if model == nil {
		return false
	}
	for i := range model.Sources {
		s := &model.Sources[i]
		if s.Kind == wizardmodels.SourceKindServer && strings.TrimSpace(s.NodeTagOrLabel()) == tag {
			return true
		}
	}
	return false
}

// modelHasReplaceTag — носит ли это имя свёртка какого-либо источника
// (включённого или нет), считая двойник режима both.
func modelHasReplaceTag(model *wizardmodels.WizardModel, tag string) bool {
	for _, t := range ModelReplaceTags(model) {
		if strings.TrimSpace(t) == tag {
			return true
		}
	}
	return false
}

// folderHasNode — жива ли цель «папка + сырой тег»: папка есть, включена и
// держит узел с этим тегом.
//
// Пустой список узлов — не «узла нет»: у подписки он может быть ещё не
// загружен (ленивый кэш), и пометка «пропала» там была бы ложной.
func folderHasNode(model *wizardmodels.WizardModel, link *corestate.NodeLink) bool {
	folder := findSourceByID(model, link.FolderID)
	if folder == nil || !folder.Enabled {
		return false
	}
	if len(folder.Nodes) == 0 {
		return true
	}
	for i := range folder.Nodes {
		if folder.Nodes[i].Tag == link.Tag {
			return true
		}
	}
	return false
}

// findSourceByID — источник модели по ULID (nil, если такого нет).
func findSourceByID(model *wizardmodels.WizardModel, id string) *corestate.Source {
	if model == nil || id == "" {
		return nil
	}
	for i := range model.Sources {
		if model.Sources[i].ID == id {
			return &model.Sources[i]
		}
	}
	return nil
}
