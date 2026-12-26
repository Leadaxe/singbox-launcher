package aichat

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	chatcore "singbox-launcher/core/aichat"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

const (
	// tightPadding — the inner padding of the lines of what was done and of the
	// buttons under a message.
	tightPadding = 3
	smallIcon    = 16
)

// smallButton — a button under a message: an icon, sometimes with a caption. An
// ordinary button in a ThemeOverride looks the same, but every override makes
// Fyne look for its fonts anew, and a long conversation took seconds to open.
type smallButton struct {
	widget.BaseWidget
	ttwidget.ToolTipWidgetExtend
	icon     fyne.Resource
	text     string
	onTapped func() // nil — nothing to press

	image *fynewidget.Icon
	label *canvas.Text
	back  *canvas.Rectangle

	hovered, focused bool
}

func newSmallButton(icon fyne.Resource, text, tooltip string, tapped func()) *smallButton {
	b := &smallButton{icon: icon, text: text, onTapped: tapped}
	b.ExtendToolTipWidget(b)
	b.ExtendBaseWidget(b)
	b.SetToolTip(tooltip)
	return b
}

func (b *smallButton) CreateRenderer() fyne.WidgetRenderer {
	b.back = canvas.NewRectangle(color.Transparent)
	b.image = fynewidget.NewIcon(b.icon)
	b.label = canvas.NewText(b.text, color.Transparent)
	b.label.TextStyle.Bold = true
	r := &smallButtonRenderer{b}
	r.Refresh()
	return r
}

func (b *smallButton) setIcon(icon fyne.Resource) {
	b.icon = icon
	b.Refresh()
}

func (b *smallButton) Tapped(*fyne.PointEvent) {
	if b.onTapped != nil {
		b.onTapped()
	}
}

func (b *smallButton) MouseIn(ev *desktop.MouseEvent) {
	b.ToolTipWidgetExtend.MouseIn(ev)
	b.hovered = true
	b.Refresh()
}

func (b *smallButton) MouseMoved(ev *desktop.MouseEvent) { b.ToolTipWidgetExtend.MouseMoved(ev) }

func (b *smallButton) MouseOut() {
	b.ToolTipWidgetExtend.MouseOut()
	b.hovered = false
	b.Refresh()
}

func (b *smallButton) FocusGained() {
	b.focused = true
	b.Refresh()
}

func (b *smallButton) FocusLost() {
	b.focused = false
	b.Refresh()
}

func (b *smallButton) TypedRune(rune) {}

func (b *smallButton) TypedKey(ev *fyne.KeyEvent) {
	if ev.Name == fyne.KeySpace {
		b.Tapped(nil)
	}
}

type smallButtonRenderer struct{ b *smallButton }

func (r *smallButtonRenderer) Destroy() {}

func (r *smallButtonRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.b.back, r.b.image, r.b.label}
}

func (r *smallButtonRenderer) MinSize() fyne.Size {
	size := fyne.NewSquareSize(smallIcon)
	if r.b.text != "" {
		text := r.b.label.MinSize()
		size = fyne.NewSize(size.Width+theme.Padding()+text.Width, fyne.Max(size.Height, text.Height))
	}
	return size.Add(fyne.NewSquareSize(2 * tightPadding))
}

func (r *smallButtonRenderer) Layout(size fyne.Size) {
	r.b.back.Resize(size)
	r.b.image.Resize(fyne.NewSquareSize(smallIcon))
	r.b.image.Move(fyne.NewPos(tightPadding, (size.Height-smallIcon)/2))
	text := r.b.label.MinSize()
	r.b.label.Resize(text)
	r.b.label.Move(fyne.NewPos(tightPadding+smallIcon+theme.Padding(), (size.Height-text.Height)/2))
}

func (r *smallButtonRenderer) Refresh() {
	b := r.b
	b.back.CornerRadius = theme.InputRadiusSize()
	b.back.FillColor = color.Transparent
	switch {
	case b.focused:
		b.back.FillColor = theme.Color(theme.ColorNameFocus)
	case b.hovered && b.onTapped != nil:
		b.back.FillColor = theme.Color(theme.ColorNameHover)
	}
	b.back.Refresh()
	b.image.SetResource(b.icon)
	b.label.Color = theme.Color(theme.ColorNameForeground)
	b.label.TextSize = theme.TextSize()
	b.label.Refresh()
}

func (p *talkPage) copyButton(text string) *smallButton {
	b := newSmallButton(theme.ContentCopyIcon(), "", locale.T("Copy"), nil)
	b.onTapped = func() {
		fynewidget.SetClipboard(text)
		b.setIcon(theme.ConfirmIcon())
		time.AfterFunc(fynewidget.CopyFeedbackDelay, func() {
			fyne.Do(func() { b.setIcon(theme.ContentCopyIcon()) })
		})
	}
	return b
}

// createdKeys — a button for every key made in this conversation that the text
// names: to take the key alone; nil — there are none.
func (p *talkPage) createdKeys(keys []chatcore.CreatedKey) fyne.CanvasObject {
	if len(keys) == 0 {
		return nil
	}
	row := container.NewHBox()
	for _, k := range keys {
		name := locale.T("Copy the private key")
		if k.Field == "uuid" {
			name = locale.T("Copy the UUID")
		}
		value := k.Value
		row.Add(newSmallButton(theme.ContentCopyIcon(), name, "", func() {
			fynewidget.SetClipboard(value)
			p.w.tell(locale.T("Copied"))
		}))
	}
	return row
}

func (p *talkPage) quoteButton(t *selectText) *smallButton {
	if p.view.Closed || p.view.ReadOnly != "" { // there is no field any more
		return newSmallButton(theme.NewDisabledResource(iconQuote), "", locale.T("Quote"), nil)
	}
	return newSmallButton(iconQuote, "", locale.T("Quote"), func() { p.quote(t) })
}
