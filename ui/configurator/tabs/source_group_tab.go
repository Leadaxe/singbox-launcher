// File source_group_tab.go — форма ручной авто-группы (SPEC 201).
//
// Группа — корневой узел `kind: auto`: своего сервера у неё нет, состав — это
// ССЫЛКИ с видом (node | direction | folder | subscription). Узел остаётся
// там, где лежит; группа на него указывает. Порядок членов — порядок
// `outbounds` в конфиге, у режима priority failover он же приоритет.
//
// Форма устроена как форма цепочки (source_chain_tab.go): имя = тег узла,
// список ссылок с перетаскиванием, выбор только из существующих целей.
// Параметры автовыбора — общий виджет autogroupform, тот же, что у двойника
// Направления и свёртки папки.
package tabs

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/configurator/autogroupform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	"singbox-launcher/ui/configurator/treepick"
	wizardutils "singbox-launcher/ui/configurator/utils"
)

// groupMemberCandidate — на что группа может сослаться.
type groupMemberCandidate struct {
	// Link — то, что уедет в модель: ссылка с видом.
	Link corestate.NodeLink
	// Name — как член называется в списке: финальный тег узла, тег
	// Направления, имя папки или подписки.
	Name string
	// Kind — подпись вида, уже локализованная.
	Kind string
	// Where — имя контейнера, в котором лежит узел; пусто у корневых целей.
	Where string
	// Loop — цель ведёт обратно в эту группу: видна, выбрать нельзя.
	Loop bool
}

// groupMemberKey — ключ члена для равенства: один и тот же член второй раз в
// группу не встаёт. У члена-контейнера в ключ входит фильтр (контракт
// 1.1.201): один контейнер бывает членом несколько раз с разными фильтрами.
func groupMemberKey(l corestate.NodeLink) string {
	key := groupMemberTargetKey(l)
	if l.IsContainerLink() {
		if body := strings.TrimSpace(l.Filter); body != "" {
			key += "\x02" + body
			if l.Invert {
				key += "\x03"
			}
		}
	}
	return key
}

// groupMemberTargetKey — ключ ЦЕЛИ члена (без фильтра): по нему член
// находит своего кандидата. Вид входит в ключ только у ссылки на весь
// контейнер: тег у неё пуст, и без вида она совпала бы с «никем» в том же
// контейнере. Узел и Направление в корне делят одно пространство имён, их
// различает сам тег.
func groupMemberTargetKey(l corestate.NodeLink) string {
	if l.IsContainerLink() {
		return "\x01" + strings.TrimSpace(l.FolderID)
	}
	return hopLinkKey(corestate.NodeLink{FolderID: strings.TrimSpace(l.FolderID), Tag: strings.TrimSpace(l.Tag)})
}

// collectGroupMemberCandidates — всё, на что группа selfTag может сослаться:
// Направления, контейнеры целиком, узлы контейнеров и корня (включая цепочки,
// свёртки и другие группы). Узловые цели берутся тем же списком, что у
// позиций цепочки, — адресует их тот же резолв сборки.
func collectGroupMemberCandidates(model *wizardmodels.WizardModel, selfTag string) []groupMemberCandidate {
	if model == nil {
		return nil
	}
	containerNames := make(map[string]string, len(model.Sources))
	for i := range model.Sources {
		s := &model.Sources[i]
		if (s.Kind == corestate.SourceKindFolder || s.Kind == corestate.SourceKindSubscription) && s.ID != "" {
			containerNames[s.ID] = containerShortName(s)
		}
	}
	loops := groupLoopTargets(model, selfTag)
	links, self := wizardbusiness.NewLinkLoops(model), wizardbusiness.LinkHolder{}
	for i := range model.Sources {
		if s := &model.Sources[i]; s.Kind == corestate.SourceKindAuto && s.NodeTagOrLabel() == selfTag {
			self.SourceID = s.ID
			break
		}
	}

	// Направления и их двойники — по самой модели, а не по виду позиции
	// цепочки: вид ссылки обязан совпасть с тем, что сборка считает
	// Направлением (тег включённого Направления и `<tag>-auto` при автовыборе),
	// иначе строгий резолв такого члена выбросит.
	var directions, nodes []groupMemberCandidate
	directionNames := map[string]bool{}
	for i := range model.GlobalOutbounds {
		d := &model.GlobalOutbounds[i]
		if d.Disabled || strings.TrimSpace(d.Tag) == "" {
			continue
		}
		names := []string{d.Tag}
		if d.Auto != nil {
			names = append(names, d.AutoTag())
		}
		for n, name := range names {
			if directionNames[name] || name == selfTag {
				continue
			}
			directionNames[name] = true
			kind := locale.T("direction")
			if n == 1 {
				kind = locale.T("direction, auto-pick")
			}
			directions = append(directions, groupMemberCandidate{
				Link: corestate.NodeLink{Type: configtypes.LinkTypeDirection, Tag: name},
				Name: name, Kind: kind,
			})
		}
	}
	for _, c := range collectChainHopCandidates(model, selfTag) {
		if c.Known || c.Kind == hopKindDirection || (c.Link.FolderID == "" && directionNames[c.Link.Tag]) {
			continue
		}
		link := corestate.NodeLink{Type: configtypes.LinkTypeNode, FolderID: c.Link.FolderID, Tag: c.Link.Tag}
		cand := groupMemberCandidate{Name: c.Tag, Kind: c.KindText(), Where: containerNames[c.Link.FolderID]}
		cand.Link = link
		cand.Loop = (link.FolderID == "" && loops[link.Tag]) || links.LeadsBack(self, link)
		nodes = append(nodes, cand)
	}

	// Узлы СВЁРНУТЫХ папок и подписок. Список позиций цепочки их не даёт
	// (там свёрнутый контейнер представлен только тегом свёртки), но членом
	// группы такой узел законен: в конфиге он есть, и сборка ссылку на него
	// разрешает (NODE_LINK.md §5.2). Владелец ждёт в ветке контейнера именно
	// его соединения.
	folded := map[int]string{}
	for i := range model.Sources {
		src := &model.Sources[i]
		if (src.Kind == corestate.SourceKindFolder || src.Kind == corestate.SourceKindSubscription) &&
			src.Replace != nil && src.ID != "" {
			folded[i] = src.ID
		}
	}
	if len(folded) > 0 {
		seen := map[string]bool{}
		for _, n := range model.NodePool {
			if n == nil {
				continue
			}
			folderID, ok := folded[n.SourceIndex]
			if !ok || n.Scheme == "chain" {
				continue
			}
			raw := strings.TrimSpace(n.IdentityTag)
			if raw == "" {
				raw = strings.TrimSpace(n.Tag)
			}
			link := corestate.NodeLink{Type: configtypes.LinkTypeNode, FolderID: folderID, Tag: raw}
			if raw == "" || seen[groupMemberKey(link)] {
				continue
			}
			seen[groupMemberKey(link)] = true
			kind := locale.T("node")
			if n.Scheme == configtypes.SchemeGroup {
				kind = locale.T("group")
			}
			nodes = append(nodes, groupMemberCandidate{
				Link: link, Name: n.Tag, Kind: kind, Where: containerNames[folderID], Loop: links.LeadsBack(self, link),
			})
		}
	}

	var containers []groupMemberCandidate
	for i := range model.Sources {
		s := &model.Sources[i]
		if s.ID == "" || !s.Enabled {
			continue
		}
		switch s.Kind {
		case corestate.SourceKindFolder:
			containers = append(containers, groupMemberCandidate{
				Link: corestate.NodeLink{Type: configtypes.LinkTypeFolder, FolderID: s.ID},
				Name: containerShortName(s),
				Kind: locale.T("whole folder"),
			})
		case corestate.SourceKindSubscription:
			containers = append(containers, groupMemberCandidate{
				Link: corestate.NodeLink{Type: configtypes.LinkTypeSubscription, FolderID: s.ID},
				Name: containerShortName(s),
				Kind: locale.T("whole subscription"),
			})
		}
	}
	out := make([]groupMemberCandidate, 0, len(directions)+len(containers)+len(nodes))
	out = append(out, directions...)
	out = append(out, containers...)
	out = append(out, nodes...)
	return out
}

// containerShortName — имя папки или подписки для строки списка. У подписки
// без имени подписью служит её URL — от него берётся только хост: полный
// адрес с токеном в списке не читается и раздувает строку.
func containerShortName(s *wizardmodels.Source) string {
	// Подписка без своего имени зовётся заголовком провайдера (Profile-Title).
	if strings.TrimSpace(s.Name) == "" && s.Meta != nil {
		if title := strings.TrimSpace(s.Meta.ProfileTitle); title != "" {
			return title
		}
	}
	name := strings.TrimSpace(wizardbusiness.SourceDisplayName(*s))
	if strings.HasPrefix(name, "http://") || strings.HasPrefix(name, "https://") {
		if u, err := url.Parse(name); err == nil && u.Host != "" {
			return u.Host
		}
	}
	return name
}

// groupLoopTargets — корневые группы и цепочки, от которых путь ведёт обратно
// в группу selfTag: членом их брать нельзя (ядро отвергает кольцо). Считается
// по ссылкам модели; то, чего форма не увидела, рвёт сборка — член выпадает
// с предупреждением.
func groupLoopTargets(model *wizardmodels.WizardModel, selfTag string) map[string]bool {
	if model == nil || selfTag == "" {
		return nil
	}
	edges := map[string][]string{}
	for i := range model.Sources {
		s := &model.Sources[i]
		tag := s.NodeTagOrLabel()
		if tag == "" {
			continue
		}
		switch s.Kind {
		case corestate.SourceKindAuto:
			if s.Group != nil {
				for _, m := range s.Group.Members {
					if m.FolderID == "" && m.Tag != "" {
						edges[tag] = append(edges[tag], m.Tag)
					}
				}
			}
		case corestate.SourceKindChain:
			for _, h := range s.Hops {
				if h.FolderID == "" && h.Tag != "" {
					edges[tag] = append(edges[tag], h.Tag)
				}
			}
		}
	}
	out := map[string]bool{}
	var reaches func(from string, seen map[string]bool) bool
	reaches = func(from string, seen map[string]bool) bool {
		if seen[from] {
			return false
		}
		seen[from] = true
		for _, to := range edges[from] {
			if to == selfTag || reaches(to, seen) {
				return true
			}
		}
		return false
	}
	for tag := range edges {
		if tag != selfTag && reaches(tag, map[string]bool{}) {
			out[tag] = true
		}
	}
	return out
}

// groupForm — вкладка «Group» окна ручной авто-группы.
type groupForm struct {
	model    *wizardmodels.WizardModel
	parent   fyne.Window
	onChange func()

	tagEntry   *widget.Entry
	addBtn     *widget.Button
	popup      *treepick.Modal
	membersBox *fyne.Container
	autoForm   *autogroupform.Form
	// settingsView / membersView — две вкладки окна группы (Settings и
	// Members · N, решение владельца 04.12.2026): одна форма, одно
	// сохранение, правки при переключении вкладок живут в самой форме.
	settingsView fyne.CanvasObject
	membersView  fyne.CanvasObject
	// onMembersCount — число членов сменилось: окно переписывает заголовок
	// вкладки «Members · N».
	onMembersCount func(n int)

	members []corestate.NodeLink
	cands   []groupMemberCandidate
	lookup  map[string]groupMemberCandidate
	// nodesKnown — пул узлов собран; до этого узловой член без кандидата —
	// «загружается», а не «не найден».
	nodesKnown bool
}

func newGroupForm(model *wizardmodels.WizardModel, cands []groupMemberCandidate, onChange func()) *groupForm {
	f := &groupForm{model: model, onChange: onChange, membersBox: container.NewVBox()}
	f.autoForm = autogroupform.New(replaceAutoChoices(model))
	f.setCandidates(cands)
	return f
}

func (f *groupForm) setCandidates(cands []groupMemberCandidate) {
	f.cands = cands
	f.lookup = make(map[string]groupMemberCandidate, len(cands))
	for _, c := range cands {
		f.lookup[groupMemberTargetKey(c.Link)] = c
	}
}

// SetCandidates — кандидаты досчитаны в фоне: список перерисовывается.
func (f *groupForm) SetCandidates(cands []groupMemberCandidate, nodesKnown bool) {
	f.setCandidates(cands)
	f.nodesKnown = nodesKnown
	f.rebuildMembers()
}

// Tag — имя группы = тег её узла.
func (f *groupForm) Tag() string {
	if f.tagEntry == nil {
		return ""
	}
	return strings.TrimSpace(f.tagEntry.Text)
}

// Load заполняет форму из группы узла.
func (f *groupForm) Load(tag string, g *corestate.AutoGroup) {
	handler := f.tagEntry.OnChanged
	f.tagEntry.OnChanged = nil
	f.tagEntry.SetText(tag)
	f.tagEntry.OnChanged = handler

	f.members = nil
	var strategy *corestate.AutoStrategy
	if g != nil {
		f.members = append([]corestate.NodeLink(nil), g.Members...)
		s := g.Strategy
		strategy = &s
	}
	f.autoForm.Load(strategy)
	f.rebuildMembers()
}

// Collect читает форму в группу. Ручная группа — всегда urltest: ручной
// selector — это Направление.
func (f *groupForm) Collect() *corestate.AutoGroup {
	g := &corestate.AutoGroup{
		GroupType: "urltest",
		Members:   append([]corestate.NodeLink(nil), f.members...),
	}
	if a := f.autoForm.Collect(); a != nil {
		g.Strategy = *a
	}
	return g
}

// MembersTabTitle — заголовок вкладки состава: «Members · N».
func MembersTabTitle(n int) string {
	return locale.T("Members") + " · " + strconv.Itoa(n)
}

// MemberCount — сколько членов сейчас в форме.
func (f *groupForm) MemberCount() int { return len(f.members) }

// Build создаёт виджеты обеих вкладок: Settings — имя и параметры
// автовыбора, Members — порядок, список и Add member.
func (f *groupForm) Build() {
	f.tagEntry = widget.NewEntry()
	f.tagEntry.SetPlaceHolder(locale.T("Directions and rules reference this name"))
	f.tagEntry.OnChanged = func(string) { f.changed() }

	hint := widget.NewLabel(locale.T("Members are links: a node stays where it is, the group only points at it. The order matters in priority failover — the first live member is used."))
	hint.Wrapping = fyne.TextWrapWord

	f.addBtn = widget.NewButtonWithIcon(locale.T("Add member"), theme.ContentAddIcon(), func() {
		f.pickMember()
	})
	f.addBtn.Importance = widget.LowImportance
	addBtn := f.addBtn

	// Content формы автовыбора ставит на селект режима СВОЙ обработчик
	// (видимость блока пула) — наш вешается после и зовёт его первым.
	autoContent := f.autoForm.Content(nil, widget.NewLabel(locale.T("Auto-select mode")))
	syncMode := f.autoForm.ModeSelect.OnChanged
	f.autoForm.ModeSelect.OnChanged = func(s string) {
		if syncMode != nil {
			syncMode(s)
		}
		f.changed()
	}

	f.settingsView = container.NewVBox(
		chainFormRow(locale.T("Group name"), f.tagEntry),
		widget.NewSeparator(),
		autoContent,
	)
	f.membersView = container.NewVBox(
		hint,
		f.membersBox,
		container.NewCenter(addBtn),
	)
}

// describe — как член выглядит в списке; missing — цели больше нет.
func (f *groupForm) describe(link corestate.NodeLink) (cand groupMemberCandidate, missing, pending bool) {
	if c, ok := f.lookup[groupMemberTargetKey(link)]; ok {
		// Вид ссылки обязан совпасть с видом цели: под тегом Направления
		// теперь может стоять узел — сборка такую ссылку не разрешит.
		typ := link.Type
		if typ == "" {
			typ = c.Link.Type
		}
		if typ == c.Link.Type {
			return c, false, false
		}
	}
	cand = groupMemberCandidate{Link: link, Name: strings.TrimSpace(link.Tag), Kind: locale.T("not found")}
	if link.IsContainerLink() {
		cand.Name = strings.TrimSpace(link.FolderID)
		return cand, true, false
	}
	if !f.nodesKnown && link.Type != configtypes.LinkTypeDirection {
		cand.Kind = locale.T("loading…")
		return cand, false, true
	}
	return cand, true, false
}

// rebuildMembers перерисовывает список членов.
func (f *groupForm) rebuildMembers() {
	if f.membersBox == nil {
		return
	}
	f.membersBox.Objects = f.membersBox.Objects[:0]
	dragGroup := fynewidget.NewDragReorderGroup(func(from, to int) { f.moveMember(from, to) })

	for i, link := range f.members {
		idx := i
		cand, missing, _ := f.describe(link)

		num := widget.NewLabel(fmt.Sprintf("%d.", idx+1))
		name := fynewidget.NewIconLabel(nil, cand.Name)
		// Длинное имя подписки или узла не должно задавать окну ширину
		// (fyne-label-minwidth-trap).
		name.Label.Truncation = fyne.TextTruncateEllipsis
		if missing {
			// Сломанная ссылка показывается, а не выбрасывается молча: на
			// сборке этот член выпадет, и пользователь должен видеть, какой.
			name.SetIcon(icons.Warning)
			name.Label.Importance = widget.DangerImportance
		}
		kindText := cand.Kind
		if cand.Where != "" {
			kindText += " · " + cand.Where
		}
		kind := fynewidget.NewLabel(kindText)
		kind.Importance = widget.LowImportance
		var edit *ttwidget.Button
		if link.IsContainerLink() && !missing {
			// Член-контейнер: справа — что он берёт и сколько узлов сейчас;
			// фильтр правится тем же окном, что при добавлении.
			pool, known := f.containerPool(link.FolderID)
			matched, valid := memberFilterMatch(link, pool)
			switch {
			case !valid:
				name.SetIcon(icons.Warning)
				name.Label.Importance = widget.DangerImportance
				kind.SetText(locale.T("Invalid filter"))
				kind.Importance = widget.DangerImportance
			case known && len(matched) == 0:
				name.SetIcon(icons.Warning)
				name.Label.Importance = widget.WarningImportance
				kind.SetText(containerMemberSummary(link, 0, true) + " · " + locale.T("No nodes match now"))
				kind.Importance = widget.WarningImportance
			default:
				kind.SetText(containerMemberSummary(link, len(matched), known))
			}
			edit = fynewidget.NewIconButton(theme.DocumentCreateIcon(), locale.T("Edit"), func() {
				f.editContainerMember(f.members[idx], idx)
			})
			edit.Importance = widget.LowImportance
		}

		del := fynewidget.NewIconButton(theme.DeleteIcon(), locale.T("Delete"), func() {
			f.members = append(f.members[:idx:idx], f.members[idx+1:]...)
			f.rebuildMembers()
			f.changed()
		})
		del.Importance = widget.LowImportance

		handle := fynewidget.NewDragHandle(dragGroup, idx, nil)
		right := container.NewHBox(kind, del)
		if edit != nil {
			right = container.NewHBox(kind, edit, del)
		}
		row := container.NewBorder(nil, nil,
			container.NewHBox(handle, num),
			right,
			name)
		dragGroup.Register(idx, row)
		f.membersBox.Add(row)
	}
	if len(f.members) == 0 {
		empty := fynewidget.NewLabel(locale.T("No members yet — add at least one. An empty group is not put into the config."))
		empty.Importance = widget.LowImportance
		empty.Wrapping = fyne.TextWrapWord
		f.membersBox.Add(empty)
	}
	f.membersBox.Refresh()
	if f.onMembersCount != nil {
		f.onMembersCount(len(f.members))
	}
}

func (f *groupForm) moveMember(from, to int) {
	if from == to || from < 0 || to < 0 || from >= len(f.members) || to >= len(f.members) {
		return
	}
	moved := f.members[from]
	rest := append(f.members[:from:from], f.members[from+1:]...)
	out := make([]corestate.NodeLink, 0, len(f.members))
	out = append(out, rest[:to]...)
	out = append(out, moved)
	out = append(out, rest[to:]...)
	f.members = out
	f.rebuildMembers()
	f.changed()
}

// Ветки выбора члена. Папка и подписка — каждая своя ветка (ключ — её id).
const (
	groupBranchDirections = "\x00directions"
	groupBranchNodes      = "\x00nodes"
)

// groupPickRow — строка попапа выбора: ветка или цель.
type groupPickRow struct {
	branch string // непусто — строка-ветка
	cand   *groupMemberCandidate
	top    bool // цель вне веток: стоит на уровне веток, без отступа
}

// candBranch — в какой ветке стоит цель.
func candBranch(c *groupMemberCandidate) string {
	switch {
	case c.Link.Type == configtypes.LinkTypeDirection:
		return groupBranchDirections
	case strings.TrimSpace(c.Link.FolderID) != "":
		return strings.TrimSpace(c.Link.FolderID)
	}
	return groupBranchNodes
}

// pickMember — выбор члена деревом (вид утверждён владельцем 01.12.2026, тот
// же приём, что у выбора detour — detour_tree_picker.go): ветка Направлений,
// по ветке на каждую папку и подписку (первой строкой — «все узлы», ссылка
// на контейнер целиком), ветка корневых узлов. Уже стоящий в составе член
// помечен галкой и повторно не берётся; цель, ведущая обратно в группу,
// приглушена.
func (f *groupForm) pickMember() {
	if f.parent == nil || f.addBtn == nil {
		return
	}
	chosen := make(map[string]bool, len(f.members))
	for _, m := range f.members {
		chosen[groupMemberKey(m)] = true
	}
	children := map[string][]*groupMemberCandidate{}
	titles := map[string]string{
		groupBranchDirections: locale.T("Directions"),
		groupBranchNodes:      locale.T("Nodes"),
	}
	var containerOrder []string
	// standalone — встроенные цели шаблона (direct-out): не узлы, поэтому
	// стоят отдельными строками под ветками, а не внутри «Nodes» (решение
	// владельца 01.12.2026).
	var standalone []*groupMemberCandidate
	builtin := locale.T("built-in")
	for i := range f.cands {
		c := &f.cands[i]
		if c.Kind == builtin && c.Link.Type == configtypes.LinkTypeNode && c.Link.FolderID == "" {
			standalone = append(standalone, c)
			continue
		}
		b := candBranch(c)
		if c.Link.IsContainerLink() {
			// Строка «все узлы» открывает ветку своего контейнера.
			kind := locale.T("folder")
			if c.Link.Type == configtypes.LinkTypeSubscription {
				kind = locale.T("subscription")
			}
			titles[b] = c.Name + " (" + kind
			containerOrder = append(containerOrder, b)
			children[b] = append([]*groupMemberCandidate{c}, children[b]...)
			continue
		}
		children[b] = append(children[b], c)
	}
	branches := append([]string{groupBranchDirections}, containerOrder...)
	branches = append(branches, groupBranchNodes)
	title := func(b string) string {
		n := len(children[b])
		if b == groupBranchDirections || b == groupBranchNodes {
			return titles[b] + " (" + strconv.Itoa(n) + ")"
		}
		// У контейнера строка «все узлы» в счёт узлов не идёт.
		return titles[b] + ", " + strconv.Itoa(n-1) + ")"
	}
	leafText := func(c *groupMemberCandidate) string {
		text := c.Name
		switch {
		case c.Link.Type == configtypes.LinkTypeFolder:
			text = locale.T("Nodes of this folder…")
		case c.Link.Type == configtypes.LinkTypeSubscription:
			text = locale.T("Nodes of this subscription…")
		case c.Link.Type == configtypes.LinkTypeNode && c.Kind != locale.T("node"):
			text += "   —   " + c.Kind
		}
		if c.Loop {
			text += " · " + locale.T("leads back here")
		}
		return text
	}

	open := map[string]bool{groupBranchDirections: true}
	// query — строка поиска окна выбора (нижний регистр): видны только
	// совпавшие строки, их ветки раскрыты; совпало имя ветки — видна вся.
	query := ""
	candMatches := func(c *groupMemberCandidate) bool {
		return treepick.Matches(query, leafText(c), c.Name, c.Kind)
	}
	var rows []groupPickRow
	rebuild := func() {
		rows = rows[:0]
		for _, b := range branches {
			if len(children[b]) == 0 {
				continue
			}
			if query == "" {
				rows = append(rows, groupPickRow{branch: b})
				if open[b] {
					for _, c := range children[b] {
						rows = append(rows, groupPickRow{cand: c})
					}
				}
				continue
			}
			whole := treepick.Matches(query, titles[b])
			var hit []groupPickRow
			for _, c := range children[b] {
				if whole || candMatches(c) {
					hit = append(hit, groupPickRow{cand: c})
				}
			}
			if len(hit) > 0 {
				rows = append(rows, groupPickRow{branch: b})
				rows = append(rows, hit...)
			}
		}
		for _, c := range standalone {
			if candMatches(c) {
				rows = append(rows, groupPickRow{cand: c, top: true})
			}
		}
	}
	rebuild()
	if len(rows) == 0 {
		dialog.ShowInformation(locale.T("Add member"),
			locale.T("Nothing left to add: every available target is already in the group."), f.parent)
		return
	}

	indentW := float32(detourIconSize) + theme.Padding()
	list := widget.NewList(
		func() int { return len(rows) },
		func() fyne.CanvasObject {
			label := fynewidget.NewIconLabel(nil, "")
			label.Label.Truncation = fyne.TextTruncateEllipsis
			_, iconBox := detourSmallIcon(nil)
			left := container.NewHBox(detourSpacer(indentW), iconBox)
			return container.NewBorder(nil, nil, left, nil, label)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(rows) {
				return
			}
			row := rows[id]
			c := obj.(*fyne.Container)
			label := c.Objects[0].(*fynewidget.IconLabel)
			left := c.Objects[1].(*fyne.Container)
			indent := left.Objects[0]
			icon := left.Objects[1].(*fyne.Container).Objects[0].(*fyne.Container).Objects[0].(*widget.Icon)
			if row.branch != "" {
				indent.Hide()
				if open[row.branch] || query != "" {
					icon.SetResource(detourChevronDown)
				} else {
					icon.SetResource(detourChevronRight)
				}
				label.Label.TextStyle = uitheme.Heading
				label.Label.Importance = widget.MediumImportance
				label.Set(nil, title(row.branch))
				return
			}
			if row.top {
				indent.Hide()
			} else {
				indent.Show()
			}
			// Контейнер не «занят»: его можно добавить ещё раз с другим
			// фильтром.
			taken := !row.cand.Link.IsContainerLink() && chosen[groupMemberKey(row.cand.Link)]
			if taken {
				icon.SetResource(detourCheck)
			} else {
				icon.SetResource(nil)
			}
			label.Label.TextStyle = fyne.TextStyle{}
			label.Label.Importance = widget.MediumImportance
			if taken || row.cand.Loop {
				label.Label.Importance = widget.LowImportance
			}
			var mark fyne.Resource
			if row.cand.Loop {
				mark = icons.Warning
			}
			label.Set(mark, leafText(row.cand))
		},
	)

	// takeRow — выбор листа; false — строка видна, но не выбирается.
	takeRow := func(row groupPickRow) bool {
		if row.cand.Link.IsContainerLink() {
			// Член-контейнер добавляется через окно с фильтром.
			f.hidePopup()
			f.editContainerMember(row.cand.Link, -1)
			return true
		}
		if row.cand.Loop || chosen[groupMemberKey(row.cand.Link)] {
			return false
		}
		f.hidePopup()
		f.members = append(f.members, row.cand.Link)
		f.rebuildMembers()
		f.changed()
		return true
	}

	list.OnSelected = func(id widget.ListItemID) {
		list.Unselect(id)
		if id < 0 || id >= len(rows) {
			return
		}
		row := rows[id]
		if row.branch != "" {
			if query != "" {
				return // при поиске ветки раскрыты все
			}
			open[row.branch] = !open[row.branch]
			rebuild()
			list.Refresh()
			return
		}
		takeRow(row)
	}

	// Окно выбора — модальное, с поиском (то же, что у выбора detour,
	// treepick/modal.go): попап под кнопкой обрезался краем окна.
	f.hidePopup()
	f.popup = treepick.ShowModal(f.parent.Canvas(), locale.T("Add member"), list, func(q string) {
		query = q
		rebuild()
		list.Refresh()
		list.ScrollToTop()
	}, func() {
		// Enter — единственная выбираемая строка среди совпадений.
		var only *groupPickRow
		for i := range rows {
			r := rows[i]
			if r.branch != "" || (!r.cand.Link.IsContainerLink() &&
				(r.cand.Loop || chosen[groupMemberKey(r.cand.Link)])) {
				continue
			}
			if only != nil {
				return
			}
			only = &rows[i]
		}
		if only != nil {
			takeRow(*only)
		}
	})
}

func (f *groupForm) hidePopup() {
	if f.popup != nil {
		f.popup.Hide()
		f.popup = nil
	}
}

func (f *groupForm) changed() {
	if f.onChange != nil {
		f.onChange()
	}
}

// groupRowSubtitle — вторая строка группы в списке Sources: значок и подпись
// режима, число членов и их имена по порядку (порядок = приоритет в
// failover). Тот же вид, что у группы в списке серверов, только вместо
// текущего выбора ядра — состав: в визарде ядро не спрашивается.
func groupRowSubtitle(src *wizardmodels.Source, sources []wizardmodels.Source) string {
	if src == nil || src.Group == nil {
		return ""
	}
	// Режим хранится именами состояния; значок берётся по форме ядра
	// («держать» = fastest + tolerance:false).
	raw := strings.TrimSpace(src.Group.Strategy.Mode)
	var tolerance interface{}
	if raw == "hold" {
		raw, tolerance = "fastest", false
	}
	mark, mode := icons.MarkManual, ""
	if src.Group.GroupType != "selector" {
		mark, mode = wizardbusiness.GroupModeLabel(raw, tolerance)
	}
	label := fmt.Sprintf("%s [%d]", mark, len(src.Group.Members))
	if mode != "" {
		label += " " + mode
	}
	const maxNames = 4
	names := make([]string, 0, maxNames)
	for i, m := range src.Group.Members {
		if i == maxNames {
			names = append(names, "…")
			break
		}
		name := strings.TrimSpace(m.Tag)
		if m.IsContainerLink() {
			name = strings.TrimSpace(m.FolderID)
			for j := range sources {
				if sources[j].ID == name {
					name = containerShortName(&sources[j])
					break
				}
			}
			// Фильтр — частью имени: один контейнер бывает членом дважды.
			if body := strings.TrimSpace(m.Filter); body != "" {
				if m.Invert {
					name += " !/" + body + "/"
				} else {
					name += " /" + body + "/"
				}
			}
		}
		names = append(names, wizardutils.TruncateStringEllipsis(name, 24, "…"))
	}
	if len(names) > 0 {
		label += " ‣ " + strings.Join(names, ", ")
	}
	return label
}

// foldGroupTags — узлы, которыми свёрнутая папка или подписка стоит в
// конфиге: тег свёртки, а в режиме both ещё и двойник `<tag>-auto`.
func foldGroupTags(s *wizardmodels.Source) []string {
	if s == nil || s.Replace == nil || strings.TrimSpace(s.Replace.Tag) == "" {
		return nil
	}
	if s.Kind != corestate.SourceKindFolder && s.Kind != corestate.SourceKindSubscription {
		return nil
	}
	tag := strings.TrimSpace(s.Replace.Tag)
	if s.Replace.Mode == "both" {
		return []string{tag, tag + "-auto"}
	}
	return []string{tag}
}

// sourceRowSubtitle — вторая строка источника в списке Sources, в том же
// виде, что подзаголовок в списке серверов: у сервера — «протокол·транспорт·
// защита», у группы — режим и состав, у папки — что это папка, у свёрнутой
// папки или подписки — какими узлами она стоит в конфиге.
func sourceRowSubtitle(src *wizardmodels.Source, sources []wizardmodels.Source) string {
	if src == nil {
		return ""
	}
	text := ""
	switch src.Kind {
	case corestate.SourceKindServer:
		var body map[string]interface{}
		if len(src.Body) == 0 || json.Unmarshal(src.Body, &body) != nil {
			return ""
		}
		scheme, _ := body["type"].(string)
		text = previewNodeSubtitle(&config.ParsedNode{Scheme: scheme, Outbound: body})
	case corestate.SourceKindAuto:
		text = groupRowSubtitle(src, sources)
	case corestate.SourceKindFolder, corestate.SourceKindSubscription:
		if src.Kind == corestate.SourceKindFolder {
			text = "\U0001F4C1 " + locale.T("folder")
		}
		if tags := foldGroupTags(src); len(tags) > 0 {
			if text != "" {
				text += " · "
			}
			text += locale.Tf("folded into %d node(s): %s", len(tags), strings.Join(tags, ", "))
		}
	}
	// Обрезка по числу знаков: строка рисуется canvas.Text без переноса, и
	// длинный состав иначе задал бы окну ширину (fyne-label-minwidth-trap).
	return wizardutils.TruncateStringEllipsis(text, 110, "…")
}
