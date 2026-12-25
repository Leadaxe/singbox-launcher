// File source_node_row.go — ОДИН шаблон строки для корня списка Sources и для
// содержимого папки и подписки: «шаблон строки внутри папки и на root-уровне
// должен быть один и правиться из одного места».
//
// Вид задаёт общая строка списков fynewidget.ListRow: значок или эмодзи
// сервера, имя, одна строка подробностей (предупреждения в ней первыми,
// цветом, и нажимаются), справа переключатель. Кнопки действий и захват
// порядка видны под мышью, у выделенной строки и с клавиатуры; всё, что они
// делают, есть и в меню правой кнопки.
//
// Здесь остаётся то, чего ListRow не знает: выделение, линия между строками,
// подсветка новой строки и права — у узла подписки нет ни захвата, ни корзины:
// состав принадлежит провайдеру.
package tabs

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// sourceRowAction — кнопка строки, видимая под мышью.
type sourceRowAction struct {
	Icon fyne.Resource
	Tip  string
	Do   func()
}

// sourceRowSpec — всё, что отличает одну строку от другой.
type sourceRowSpec struct {
	// Key — адрес строки для выделения; "" — не выделяется.
	Key string
	// Icon — nil у сервера: на месте значка эмодзи из его имени.
	Icon    fyne.Resource
	IconTip string
	Name    string
	Details []fynewidget.RowPart
	// ToolTip — подсказка под полным именем.
	ToolTip string

	On, SwitchDisabled bool
	// OnSwitch возвращает false, если переключить нельзя: переключатель
	// встаёт как был.
	OnSwitch func(on bool) bool

	Actions []sourceRowAction
	OnOpen  func()
	OnMenu  func(*fyne.PointEvent)

	// Drag — группа перетаскивания; nil — порядок не меняется.
	Drag  *fynewidget.DragReorderGroup
	Index int

	CopyKey rowKey
}

// rowSelection — выделенная строка списка. Строки пересоздаются на каждой
// перерисовке, поэтому помнит адрес, а не виджет.
type rowSelection struct {
	key string
	row *fynewidget.ListRow
}

func (s *rowSelection) set(key string, row *fynewidget.ListRow) {
	if key == "" || (s.key == key && s.row == row) {
		return
	}
	old := s.row
	s.key, s.row = key, row
	if old != nil && old != row {
		old.Selected = false
		old.Refresh()
	}
	row.Selected = true
	row.Refresh()
}

// newSourceRow собирает строку по спецификации.
func newSourceRow(spec sourceRowSpec, sel *rowSelection) fyne.CanvasObject {
	row := fynewidget.NewListRow()
	if spec.Icon == nil {
		row.SetServer(spec.Name, "")
	} else {
		row.SetName(spec.Icon, spec.Name, "")
	}
	row.SetLead(spec.IconTip, nil)
	row.SetDetails(spec.Details...)
	row.ToolTip = strings.TrimSpace(spec.Name + "\n" + spec.ToolTip)
	row.Off = !spec.On || spec.SwitchDisabled
	if spec.Key != "" && spec.Key == sel.key {
		row.Selected = true
		sel.row = row
	}

	for _, a := range spec.Actions {
		row.AddAction("", a.Icon, a.Tip, a.Do)
	}
	if spec.Drag != nil {
		row.SetGrip(fynewidget.NewDragHandle(spec.Drag, spec.Index, nil))
	}

	sw := fynewidget.NewSwitch(nil)
	sw.Checked = spec.On
	if spec.SwitchDisabled {
		sw.Disable()
	} else if spec.OnSwitch != nil {
		sw.OnChanged = func(on bool) {
			if !spec.OnSwitch(on) {
				sw.Checked = !on // SetChecked позвал бы этот же обработчик
				sw.Refresh()
			}
		}
	}
	row.AddAlways(sw)

	pick := func() { sel.set(spec.Key, row) }
	row.OnTapped = func(fyne.KeyModifier) {
		pick()
		if spec.OnOpen != nil {
			spec.OnOpen()
		}
	}
	// Промах мимо переключателя только выделяет строку.
	row.OnTappedAside = pick
	row.OnSecondary = func(e *fyne.PointEvent) {
		pick()
		if spec.OnMenu != nil {
			spec.OnMenu(e)
		}
	}

	out := withCopyHighlight(row, spec.CopyKey)
	if spec.Index > 0 {
		out = container.New(rowLineLayout{}, out, widget.NewSeparator())
	}
	markCopyHighlightRow(out, spec.CopyKey)
	return out
}

// rowLineLayout — строка и линия над ней: линия стоит в промежутке между
// строками списка и высоты строке не прибавляет.
type rowLineLayout struct{}

func (rowLineLayout) MinSize(objects []fyne.CanvasObject) fyne.Size { return objects[0].MinSize() }

func (rowLineLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	const inset = 12
	objects[0].Move(fyne.NewPos(0, 0))
	objects[0].Resize(size)
	objects[1].Move(fyne.NewPos(inset, -(theme.Padding()+1)/2))
	objects[1].Resize(fyne.NewSize(size.Width-2*inset, 1))
}

// spacedDots — «VLESS·TCP» в строке подробностей пишется «VLESS · TCP».
func spacedDots(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, " · ", "·"), "·", " · ")
}

// markedPart — текст, начатый знаком ⚠ или ❌: знак становится цветом.
func markedPart(text string) fynewidget.RowPart {
	p := fynewidget.RowPart{Color: theme.ColorNameWarning}
	icon, rest := icons.SplitMark(text)
	if icon == icons.Error {
		p.Color = theme.ColorNameError
	}
	p.Text = rest
	return p
}

// previewRowDetails — значок (nil у сервера) и подробности строки состава.
// description — чем сервер или группа описывает себя, когда эмиссия его не
// выпустила (он выключен).
func previewRowDetails(r previewRow, description string) (icon fyne.Resource, iconTip string, parts []fynewidget.RowPart) {
	add := func(p fynewidget.RowPart) {
		if p.Text != "" {
			parts = append(parts, p)
		}
	}
	if r.Unsupported {
		add(markedPart(previewRowSubtitle(r)))
		return nil, "", parts
	}
	if r.Node != nil {
		description = previewNodeSubtitle(r.Node)
		if r.GroupCounted {
			description = previewGroupSubtitleCounted(r.Node, r.GroupAlive)
			if r.GroupAlive == 0 {
				add(markedPart(previewUnsupportedMark + " " + locale.T("no working members")))
			}
		}
	}
	add(markedPart(nodewarn.Subtitle(r.Warnings)))
	iconTip = icons.MarkTip(description)
	icon, description = icons.SplitMark(description)
	if description == "" && r.Node == nil {
		description = locale.T("off")
	}
	add(fynewidget.RowPart{Text: spacedDots(description)})
	if nodewarn.HasInfo(r.Warnings) {
		add(fynewidget.RowPart{Text: locale.T("has a note")})
	}
	if r.Service {
		icon, iconTip = icons.Settings, ""
	}
	return icon, iconTip, parts
}

// serversText — «2 servers» или, если часть выключена, «2 of 3 servers».
func serversText(on, total int) string {
	switch {
	case on != total:
		return locale.Plural("%[2]d of %[1]d servers", total, on)
	case total == 1:
		return locale.T("1 server")
	}
	return locale.Plural("%d servers", total)
}

func errorsText(n int) string {
	if n == 1 {
		return locale.T("1 error")
	}
	return locale.Plural("%d errors", n)
}

func warningsText(n int) string {
	if n == 1 {
		return locale.T("1 warning")
	}
	return locale.Plural("%d warnings", n)
}

// nodesOn — сколько серверов источника включено.
func nodesOn(src *wizardmodels.Source) int {
	n := 0
	for i := range src.Nodes {
		if src.Nodes[i].Enabled {
			n++
		}
	}
	return n
}
