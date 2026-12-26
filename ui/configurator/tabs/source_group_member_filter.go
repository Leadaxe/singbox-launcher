// File source_group_member_filter.go — окно члена «папка / подписка» ручной
// авто-группы с фильтром по имени (SPEC 201, контракт 1.1.201).
//
// Член-контейнер берёт узлы контейнера на каждой сборке; фильтр — тело
// регулярки по итоговому тегу узла (без учёта регистра) и инверсия. Окно
// открывается при добавлении такого члена и при его правке. Счётчик и
// список совпавших считаются по пулу узлов контейнера тем же паттерном, что
// сборка (config.ContainerMemberPattern), — число в окне и в конфиге одно.
package tabs

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/configurator/outbounds_configurator"
)

// Длинные тексты окна: ключ = английский текст (SPEC 111).
const (
	memberFilterHintText    = "Empty = all nodes. New matching nodes join on every rebuild."
	memberFilterInvertTip   = "Invert: keep nodes that do NOT match"
	memberFilterDupText     = "This folder or subscription is already in the group with the same filter."
	memberFilterLoadingText = "Loading nodes…"
	memberFilterPlaceholder = "regex, e.g. 🇳🇱|NL — empty takes all nodes"
)

// memberFilterListRows — сколько совпавших узлов видно без прокрутки.
const memberFilterListRows = 8

// containerPool — узлы контейнера folderID, которые член-контейнер может
// взять: включённые узлы пула без групп и цепочек, в порядке контейнера.
// known == false — пул ещё не собран («загружается», а не «узлов нет»).
func (f *groupForm) containerPool(folderID string) (nodes []*config.ParsedNode, known bool) {
	m := f.model
	if m == nil || !f.nodesKnown {
		return nil, false
	}
	folderID = strings.TrimSpace(folderID)
	for i := range m.Sources {
		if m.Sources[i].ID != folderID {
			continue
		}
		for _, n := range m.NodePoolBySource[i] {
			if n == nil || n.Tag == "" || n.Scheme == configtypes.SchemeGroup || n.Scheme == "chain" {
				continue
			}
			nodes = append(nodes, n)
		}
		break
	}
	return nodes, true
}

// memberFilterMatch — узлы пула, которые член возьмёт на сборке, тем же
// паттерном, что сборка. valid == false — регулярка не компилируется: член
// выпадет целиком.
func memberFilterMatch(link corestate.NodeLink, pool []*config.ParsedNode) (matched []*config.ParsedNode, valid bool) {
	pattern := config.ContainerMemberPattern(configtypes.NodeLink{Type: link.Type, Filter: link.Filter, Invert: link.Invert})
	if pattern != "" && !configtypes.PatternCompiles(pattern) {
		return nil, false
	}
	for _, n := range pool {
		if pattern == "" || configtypes.MatchesPattern(n.Tag, pattern) {
			matched = append(matched, n)
		}
	}
	return matched, true
}

// containerMemberSummary — правая подпись строки члена-контейнера:
// «Subscription · only 🇳🇱|NL · 14», «… · except …», «… · all nodes».
func containerMemberSummary(link corestate.NodeLink, count int, known bool) string {
	kind := locale.T("Folder")
	if link.Type == configtypes.LinkTypeSubscription {
		kind = locale.T("Subscription")
	}
	body := strings.TrimSpace(link.Filter)
	what := locale.T("all nodes")
	switch {
	case body != "" && link.Invert:
		what = locale.Tf("except %s", body)
	case body != "":
		what = locale.Tf("only %s", body)
	}
	text := kind + " · " + what
	if known {
		text += fmt.Sprintf(" · %d", count)
	}
	return text
}

// editContainerMember — окно «Nodes from <имя>». idx < 0 — новый член
// (кнопка Add), иначе правка члена idx (кнопка Save).
func (f *groupForm) editContainerMember(link corestate.NodeLink, idx int) {
	if f.parent == nil {
		return
	}
	name := strings.TrimSpace(link.FolderID)
	if c, ok := f.lookup[groupMemberTargetKey(link)]; ok {
		name = c.Name
	}
	pool, known := f.containerPool(link.FolderID)

	entry := widget.NewEntry()
	entry.SetPlaceHolder(locale.T(memberFilterPlaceholder))
	entry.SetText(link.Filter)
	invert := link.Invert && strings.TrimSpace(link.Filter) != ""

	invertBtn := ttwidget.NewButton("!", nil)
	invertBtn.SetToolTip(locale.T(memberFilterInvertTip))
	syncInvert := func() {
		if invert {
			invertBtn.Importance = widget.HighImportance
		} else {
			invertBtn.Importance = widget.LowImportance
		}
		invertBtn.Refresh()
	}
	syncInvert()

	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	var matched []*config.ParsedNode
	list := widget.NewList(
		func() int { return len(matched) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.ListItemID, o fyne.CanvasObject) {
			if id >= 0 && id < len(matched) {
				o.(*widget.Label).SetText(matched[id].Tag)
			}
		},
	)
	list.HideSeparators = true
	rowH := list.CreateItem().MinSize().Height
	listBox := container.NewGridWrap(fyne.NewSize(420, rowH*memberFilterListRows), list)

	hint := fynewidget.NewLabel(locale.T(memberFilterHintText))
	hint.Wrapping = fyne.TextWrapWord
	hint.Importance = widget.LowImportance

	okText := locale.T("Add")
	if idx >= 0 {
		okText = locale.T("Save")
	}
	var d dialog.Dialog
	okBtn := widget.NewButton(okText, nil)
	okBtn.Importance = widget.HighImportance
	cancelBtn := widget.NewButton(locale.T("Cancel"), func() { d.Hide() })

	current := func() corestate.NodeLink {
		next := corestate.NodeLink{Type: link.Type, FolderID: link.FolderID, Filter: strings.TrimSpace(entry.Text)}
		next.Invert = invert && next.Filter != ""
		return next
	}
	duplicate := func(next corestate.NodeLink) bool {
		key := groupMemberKey(next)
		for i, m := range f.members {
			if i != idx && groupMemberKey(m) == key {
				return true
			}
		}
		return false
	}
	recompute := func() {
		next := current()
		var valid bool
		matched, valid = memberFilterMatch(next, pool)
		status.Importance = widget.MediumImportance
		switch {
		case !valid:
			matched = nil
			status.Importance = widget.DangerImportance
			status.SetText(locale.T("Invalid regex"))
			okBtn.Disable()
		case duplicate(next):
			status.Importance = widget.WarningImportance
			status.SetText(locale.T(memberFilterDupText))
			okBtn.Disable()
		case !known:
			status.SetText(locale.T(memberFilterLoadingText))
			okBtn.Enable()
		default:
			if len(matched) == 0 {
				status.Importance = widget.WarningImportance
			}
			status.SetText(locale.Tf("matched: %d / %d nodes", len(matched), len(pool)))
			okBtn.Enable()
		}
		status.Refresh()
		list.Refresh()
	}
	entry.OnChanged = func(string) { recompute() }
	invertBtn.OnTapped = func() {
		invert = !invert
		syncInvert()
		recompute()
	}

	flagBtn := ttwidget.NewButtonWithIcon("", icons.Globe, func() {
		outbounds_configurator.ShowFlagPicker(f.parent, pool, entry.Text, invert, func(body string, inv bool) {
			invert = inv
			syncInvert()
			entry.SetText(body) // OnChanged пересчитает
			recompute()
		})
	})
	flagBtn.Importance = widget.LowImportance
	flagBtn.SetToolTip(locale.T("Pick by country"))
	helpBtn := ttwidget.NewButtonWithIcon("", icons.Help, func() {
		if err := platform.OpenURL(outbounds_configurator.FilterDocURL); err != nil {
			dialog.ShowError(fmt.Errorf("%s: %w", locale.T("failed to open documentation"), err), f.parent)
		}
	})
	helpBtn.Importance = widget.LowImportance
	helpBtn.SetToolTip(locale.T("Filter syntax and examples"))

	okBtn.OnTapped = func() {
		next := current()
		if _, valid := memberFilterMatch(next, pool); !valid || duplicate(next) {
			return
		}
		d.Hide()
		if idx >= 0 && idx < len(f.members) {
			f.members[idx] = next
		} else {
			f.members = append(f.members, next)
		}
		f.rebuildMembers()
		f.changed()
	}

	filterRow := container.NewBorder(nil, nil,
		container.NewHBox(widget.NewLabel(locale.T("Regex")), invertBtn),
		container.NewHBox(flagBtn, helpBtn), entry)
	content := container.NewBorder(
		container.NewVBox(filterRow, status),
		container.NewVBox(hint, container.NewHBox(layout.NewSpacer(), cancelBtn, okBtn)),
		nil, nil,
		listBox)

	d = dialog.NewCustomWithoutButtons(locale.Tf("Nodes from %s", name), content, f.parent)
	recompute()
	d.Show()
	f.parent.Canvas().Focus(entry)
}
