// File source_group_tab.go — форма ручной авто-группы (SPEC 198).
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
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/ui/configurator/autogroupform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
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

// groupMemberKey — ключ ссылки члена для сравнения и карт. Вид входит в ключ
// только у ссылки на весь контейнер: тег у неё пуст, и без вида она совпала
// бы с «никем» в том же контейнере. Узел и Направление в корне делят одно
// пространство имён, их различает сам тег.
func groupMemberKey(l corestate.NodeLink) string {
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
			containerNames[s.ID] = wizardbusiness.SourceDisplayName(*s)
		}
	}
	loops := groupLoopTargets(model, selfTag)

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
		cand.Loop = link.FolderID == "" && loops[link.Tag]
		nodes = append(nodes, cand)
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
				Name: wizardbusiness.SourceDisplayName(*s),
				Kind: locale.T("whole folder"),
			})
		case corestate.SourceKindSubscription:
			containers = append(containers, groupMemberCandidate{
				Link: corestate.NodeLink{Type: configtypes.LinkTypeSubscription, FolderID: s.ID},
				Name: wizardbusiness.SourceDisplayName(*s),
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
	parent   fyne.Window
	onChange func()

	tagEntry   *widget.Entry
	membersBox *fyne.Container
	autoForm   *autogroupform.Form
	built      fyne.CanvasObject

	members []corestate.NodeLink
	cands   []groupMemberCandidate
	lookup  map[string]groupMemberCandidate
	// nodesKnown — пул узлов собран; до этого узловой член без кандидата —
	// «загружается», а не «не найден».
	nodesKnown bool
}

func newGroupForm(model *wizardmodels.WizardModel, cands []groupMemberCandidate, onChange func()) *groupForm {
	f := &groupForm{onChange: onChange, membersBox: container.NewVBox()}
	f.autoForm = autogroupform.New(replaceAutoChoices(model))
	f.setCandidates(cands)
	return f
}

func (f *groupForm) setCandidates(cands []groupMemberCandidate) {
	f.cands = cands
	f.lookup = make(map[string]groupMemberCandidate, len(cands))
	for _, c := range cands {
		f.lookup[groupMemberKey(c.Link)] = c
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

// Content — содержимое вкладки.
func (f *groupForm) Content() fyne.CanvasObject {
	f.tagEntry = widget.NewEntry()
	f.tagEntry.SetPlaceHolder(locale.T("Directions and rules reference this name"))
	f.tagEntry.OnChanged = func(string) { f.changed() }

	hint := widget.NewLabel(locale.T("Members are links: a node stays where it is, the group only points at it. The order matters in priority failover — the first live member is used."))
	hint.Wrapping = fyne.TextWrapWord

	addBtn := widget.NewButtonWithIcon(locale.T("Add member"), theme.ContentAddIcon(), func() {
		f.pickMember()
	})
	addBtn.Importance = widget.LowImportance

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

	return container.NewVBox(
		chainFormRow(locale.T("Group name"), f.tagEntry),
		widget.NewSeparator(),
		hint,
		f.membersBox,
		container.NewCenter(addBtn),
		widget.NewSeparator(),
		autoContent,
	)
}

// describe — как член выглядит в списке; missing — цели больше нет.
func (f *groupForm) describe(link corestate.NodeLink) (cand groupMemberCandidate, missing, pending bool) {
	if c, ok := f.lookup[groupMemberKey(link)]; ok {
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
		name := widget.NewLabel(cand.Name)
		// Длинное имя подписки или узла не должно задавать окну ширину
		// (fyne-label-minwidth-trap).
		name.Truncation = fyne.TextTruncateEllipsis
		if missing {
			// Сломанная ссылка показывается, а не выбрасывается молча: на
			// сборке этот член выпадет, и пользователь должен видеть, какой.
			name.SetText("⚠️ " + cand.Name)
			name.Importance = widget.DangerImportance
		}
		kindText := cand.Kind
		if cand.Where != "" {
			kindText += " · " + cand.Where
		}
		kind := widget.NewLabel(kindText)
		kind.Importance = widget.LowImportance

		del := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			f.members = append(f.members[:idx:idx], f.members[idx+1:]...)
			f.rebuildMembers()
			f.changed()
		})
		del.Importance = widget.LowImportance

		handle := fynewidget.NewDragHandle(dragGroup, idx, nil)
		row := container.NewBorder(nil, nil,
			container.NewHBox(handle, num),
			container.NewHBox(kind, del),
			name)
		dragGroup.Register(idx, row)
		f.membersBox.Add(row)
	}
	if len(f.members) == 0 {
		empty := widget.NewLabel(locale.T("No members yet — add at least one. An empty group is not put into the config."))
		empty.Importance = widget.LowImportance
		empty.Wrapping = fyne.TextWrapWord
		f.membersBox.Add(empty)
	}
	f.membersBox.Refresh()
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

// pickMember — выбор члена из существующих целей: Направления, контейнеры
// целиком, узлы. Уже стоящие в составе не предлагаются.
func (f *groupForm) pickMember() {
	chosen := make(map[string]bool, len(f.members))
	for _, m := range f.members {
		chosen[groupMemberKey(m)] = true
	}
	var options []string
	byLabel := make(map[string]groupMemberCandidate, len(f.cands))
	for _, c := range f.cands {
		if chosen[groupMemberKey(c.Link)] {
			continue
		}
		base := c.Name + "   —   " + c.Kind
		if c.Where != "" {
			base += " · " + c.Where
		}
		label := base
		if c.Loop {
			label += "   ⚠ " + locale.Tf("leads back here (%q)", f.Tag())
		}
		for n := 2; ; n++ {
			if _, dup := byLabel[label]; !dup {
				break
			}
			label = base + " (" + strconv.Itoa(n) + ")"
		}
		options = append(options, label)
		byLabel[label] = c
	}
	if len(options) == 0 {
		dialog.ShowInformation(locale.T("Add member"),
			locale.T("Nothing left to add: every available target is already in the group."), f.parent)
		return
	}
	sel := widget.NewSelect(options, nil)
	sel.SetSelected(options[0])
	dialog.ShowCustomConfirm(
		locale.T("Add member"),
		locale.T("Save"),
		locale.T("Cancel"),
		sel,
		func(ok bool) {
			if !ok || sel.Selected == "" {
				return
			}
			c, exists := byLabel[sel.Selected]
			if !exists {
				return
			}
			if c.Loop {
				dialog.ShowInformation(locale.T("Add member"),
					locale.Tf("%q cannot be a member of %q: it links back to this group, so the path would loop.", c.Name, f.Tag()), f.parent)
				return
			}
			f.members = append(f.members, c.Link)
			f.rebuildMembers()
			f.changed()
		}, f.parent)
}

func (f *groupForm) changed() {
	if f.onChange != nil {
		f.onChange()
	}
}
