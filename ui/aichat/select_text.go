package aichat

import (
	"image/color"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
)

// selectText — a message whose text can be selected with the mouse from end to
// end: Fyne selects only in a Label, and a Label has one style. The message
// stays what it is, a tree of RichText; what is on the screen is read back from
// the drawn lines, and the selection is painted under them.
type selectText struct {
	widget.BaseWidget
	page    *talkPage
	whole   string // the message as it was written: what Copy and Quote take without a selection
	content fyne.CanvasObject
	parts   []*textPart
	layer   *selectLayer

	text     []rune // the message as it is seen, without the markup
	from, to int    // the selection in text; from is where it was begun
}

func (p *talkPage) newSelectText(whole string, content fyne.CanvasObject, parts []*textPart) *selectText {
	t := &selectText{page: p, whole: whole, content: content, parts: parts}
	for i, part := range parts {
		if i > 0 {
			t.text = append(t.text, '\n')
		}
		part.start = len(t.text)
		var b strings.Builder
		plainText(&b, part.Segments)
		t.text = append(t.text, []rune(strings.TrimRight(b.String(), "\n"))...)
	}
	t.layer = &selectLayer{owner: t}
	t.layer.ExtendBaseWidget(t.layer)
	t.ExtendBaseWidget(t)
	return t
}

// plainText — the text of segments; what stands on a line of its own ends with
// a line break.
func plainText(b *strings.Builder, segs []widget.RichTextSegment) {
	for _, s := range segs {
		if block, ok := s.(widget.RichTextBlock); ok {
			plainText(b, block.Segments())
		} else {
			b.WriteString(s.Textual())
		}
		if !s.Inline() && !strings.HasSuffix(b.String(), "\n") {
			b.WriteString("\n")
		}
	}
}

func (t *selectText) CreateRenderer() fyne.WidgetRenderer { return &selectRenderer{t} }

type selectRenderer struct{ t *selectText }

func (r *selectRenderer) Destroy()           {}
func (r *selectRenderer) MinSize() fyne.Size { return r.t.content.MinSize() }
func (r *selectRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.t.content, r.t.layer}
}

func (r *selectRenderer) Layout(size fyne.Size) {
	r.t.content.Resize(size)
	r.t.layer.Resize(size)
	r.t.paint() // another width wraps the lines at other places
}

func (r *selectRenderer) Refresh() {
	r.t.content.Refresh()
	r.t.paint()
}

// ─── the selection ───

// selected — the selected text; empty — nothing is.
func (t *selectText) selected() string {
	from, to := t.bounds()
	return strings.TrimSpace(string(t.text[from:to]))
}

func (t *selectText) bounds() (from, to int) {
	if t.from > t.to {
		return t.to, t.from
	}
	return t.from, t.to
}

func (t *selectText) selectRange(from, to int) {
	if old := t.page.selection; old != nil && old != t {
		old.from, old.to = 0, 0
		old.paint()
	}
	t.page.selection = t
	t.from, t.to = from, to
	t.paint()
}

// paint puts the marks under the selected letters.
func (t *selectText) paint() {
	from, to := t.bounds()
	for _, part := range t.parts {
		var marks, over []fyne.CanvasObject
		if from < to {
			for _, l := range part.lines(t.text) {
				a, b := from-l.start, to-l.start
				if a < 0 {
					a = 0
				}
				if b > len(l.text) {
					b = len(l.text)
				}
				if a >= b {
					continue
				}
				mark := canvas.NewRectangle(theme.Color(theme.ColorNameSelection))
				x := l.width(a)
				mark.Move(l.pos.AddXY(x, 0))
				mark.Resize(fyne.NewSize(l.width(b)-x, l.height))
				if l.boxed {
					over = append(over, mark)
				} else {
					marks = append(marks, mark)
				}
			}
		}
		if len(marks)+len(over)+len(part.marks)+len(part.over) > 0 {
			part.marks, part.over = marks, over
			canvas.Refresh(part)
		}
	}
}

// at — the place in the text nearest to a point of the message.
func (t *selectText) at(pos fyne.Position) int {
	best, bestY, bestX := 0, float32(-1), float32(0)
	for _, part := range t.parts {
		shift := placeIn(t.content, part)
		for _, l := range part.lines(t.text) {
			top, left := shift.Y+l.pos.Y, shift.X+l.pos.X
			dy := outside(pos.Y, top, top+l.height)
			dx := outside(pos.X, left, left+l.width(len(l.text)))
			if bestY < 0 || dy < bestY || (dy == bestY && dx < bestX) {
				best, bestY, bestX = l.start+l.column(pos.X-left), dy, dx
			}
		}
	}
	return best
}

// outside — how far v is from the segment a…b; 0 — inside.
func outside(v, a, b float32) float32 {
	switch {
	case v < a:
		return a - v
	case v > b:
		return v - b
	}
	return 0
}

// placeIn — where o stands in root; both are made of containers here.
func placeIn(root, o fyne.CanvasObject) fyne.Position {
	place, _ := findIn(root, o)
	return place
}

func findIn(root, o fyne.CanvasObject) (fyne.Position, bool) {
	if root == o {
		return fyne.Position{}, true
	}
	if c, ok := root.(*fyne.Container); ok {
		for _, child := range c.Objects {
			if place, ok := findIn(child, o); ok {
				return place.Add(child.Position()), true
			}
		}
	}
	return fyne.Position{}, false
}

// word — the bounds of the word at a place of the text.
func (t *selectText) word(at int) (from, to int) {
	if at >= len(t.text) {
		at = len(t.text) - 1
	}
	if at < 0 {
		return 0, 0
	}
	same := func(r rune) bool { return unicode.IsSpace(r) == unicode.IsSpace(t.text[at]) && r != '\n' }
	from, to = at, at+1
	for from > 0 && same(t.text[from-1]) {
		from--
	}
	for to < len(t.text) && same(t.text[to]) {
		to++
	}
	return from, to
}

// ─── the drawn lines ───

// textPart — a piece of a message with the marks of the selection under it.
type textPart struct {
	widget.RichText
	start int // in selectText.text
	inner fyne.WidgetRenderer
	marks []fyne.CanvasObject
	over  []fyne.CanvasObject // on the code inside a line: it has a ground of its own
}

func newTextPart(wrap fyne.TextWrap, segs ...widget.RichTextSegment) *textPart {
	p := &textPart{}
	p.Segments, p.Wrapping = segs, wrap
	p.Scroll = fyne.ScrollNone // the zero value scrolls both ways
	p.ExtendBaseWidget(p)
	return p
}

func (p *textPart) CreateRenderer() fyne.WidgetRenderer {
	p.inner = p.RichText.CreateRenderer()
	return partRenderer{p.inner, p}
}

type partRenderer struct {
	fyne.WidgetRenderer
	p *textPart
}

func (r partRenderer) Objects() []fyne.CanvasObject {
	out := append([]fyne.CanvasObject(nil), r.p.marks...)
	return append(append(out, r.WidgetRenderer.Objects()...), r.p.over...)
}

// drawnText — a run of letters of one style on one line of the screen.
type drawnText struct {
	text   []rune
	start  int // in selectText.text
	pos    fyne.Position
	height float32
	size   float32
	style  fyne.TextStyle
	link   *widget.Hyperlink
	boxed  bool // code inside a line
}

func (d drawnText) width(runes int) float32 {
	return fyne.MeasureText(string(d.text[:runes]), d.size, d.style).Width
}

// column — the border between letters nearest to x.
func (d drawnText) column(x float32) int {
	low, high := 0, len(d.text)
	for low < high {
		mid := (low + high) / 2
		if x < (d.width(mid)+d.width(mid+1))/2 {
			high = mid
		} else {
			low = mid + 1
		}
	}
	return low
}

// lines — what the part shows now, in the order of the text.
func (p *textPart) lines(text []rune) []drawnText {
	if p.inner == nil {
		return nil // not on the screen yet
	}
	var out []drawnText
	at := p.start
	add := func(d drawnText, s string) {
		if d.text = []rune(s); len(d.text) == 0 {
			return
		}
		// Between two lines a space or a line break is not drawn.
		for i := at; i+len(d.text) <= len(text); i++ {
			if hasRunes(text[i:], d.text) {
				d.start, at = i, i+len(d.text)
				out = append(out, d)
				return
			}
		}
	}
	var walk func(objects []fyne.CanvasObject, shift fyne.Position, boxed bool)
	walk = func(objects []fyne.CanvasObject, shift fyne.Position, boxed bool) {
		for _, o := range objects {
			pos := shift.Add(o.Position())
			switch o := o.(type) {
			case *fyne.Container:
				walk(o.Objects, pos, true)
			case *canvas.Text:
				add(drawnText{pos: pos, height: o.MinSize().Height, size: o.TextSize, style: o.TextStyle, boxed: boxed}, o.Text)
			case *widget.Hyperlink:
				size := p.Theme().Size(theme.SizeNameText)
				pad := p.Theme().Size(theme.SizeNameInnerPadding)
				add(drawnText{pos: pos.AddXY(pad, pad), height: o.MinSize().Height - 2*pad, size: size, style: o.TextStyle, link: o}, o.Text)
			}
		}
	}
	walk(p.inner.Objects(), fyne.Position{}, false)
	return out
}

func hasRunes(text, prefix []rune) bool {
	for i, r := range prefix {
		if text[i] != r {
			return false
		}
	}
	return true
}

// ─── the mouse and the keys ───

// selectLayer lies over the message and takes the mouse. The wheel goes past it
// to the conversation; a click on a link is handed to the link.
type selectLayer struct {
	widget.BaseWidget
	owner *selectText

	link    *widget.Hyperlink // under the mouse
	pressed time.Time
	at      fyne.Position
	drags   bool
}

var (
	_ fyne.Draggable         = (*selectLayer)(nil)
	_ fyne.Tappable          = (*selectLayer)(nil)
	_ fyne.SecondaryTappable = (*selectLayer)(nil)
	_ fyne.Focusable         = (*selectLayer)(nil)
	_ fyne.Shortcutable      = (*selectLayer)(nil)
	_ desktop.Mouseable      = (*selectLayer)(nil)
	_ desktop.Hoverable      = (*selectLayer)(nil)
	_ desktop.Cursorable     = (*selectLayer)(nil)
)

func (l *selectLayer) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (l *selectLayer) MouseDown(ev *desktop.MouseEvent) {
	l.page().w.win.Canvas().Focus(l)
	if ev.Button != desktop.MouseButtonPrimary {
		return
	}
	near := outside(ev.Position.X, l.at.X-4, l.at.X+4) == 0 && outside(ev.Position.Y, l.at.Y-4, l.at.Y+4) == 0
	double := near && time.Since(l.pressed) <= fyne.CurrentApp().Driver().DoubleTapDelay()
	l.pressed, l.at = time.Now(), ev.Position
	if double {
		l.owner.selectRange(l.owner.word(l.owner.at(ev.Position)))
		return
	}
	at := l.owner.at(ev.Position)
	l.owner.selectRange(at, at)
}

func (l *selectLayer) MouseUp(*desktop.MouseEvent) {}

func (l *selectLayer) Dragged(ev *fyne.DragEvent) {
	if !l.drags {
		l.drags = true
		at := l.owner.at(l.at)
		l.owner.selectRange(at, at)
	}
	l.owner.selectRange(l.owner.from, l.owner.at(ev.Position))
}

func (l *selectLayer) DragEnd() {
	l.drags = false
	// Let go beside the message, the button of the mouse took the focus away.
	l.page().w.win.Canvas().Focus(l)
}

func (l *selectLayer) Tapped(ev *fyne.PointEvent) {
	if link, pos := l.linkAt(ev.Position); link != nil {
		link.Tapped(&fyne.PointEvent{AbsolutePosition: ev.AbsolutePosition, Position: pos})
	}
}

func (l *selectLayer) TappedSecondary(ev *fyne.PointEvent) {
	quote := fyne.NewMenuItem(locale.T("Quote"), func() { l.page().quote(l.owner) })
	quote.Disabled = l.page().view.Closed || l.page().view.ReadOnly != ""
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu("", fyne.NewMenuItem(locale.T("Copy"), l.copy), quote),
		l.page().w.win.Canvas(), ev.AbsolutePosition)
}

func (l *selectLayer) page() *talkPage { return l.owner.page }

func (l *selectLayer) copy() { fynewidget.SetClipboard(l.owner.taken()) }

// taken — the selection or, without one, the whole message.
func (t *selectText) taken() string {
	// Everything on the screen is selected — the end that is not shown too.
	if s := t.selected(); s != "" && s != strings.TrimSpace(string(t.text)) {
		return s
	}
	return t.whole
}

func (l *selectLayer) TypedShortcut(s fyne.Shortcut) {
	switch s.(type) {
	case *fyne.ShortcutCopy:
		if l.owner.selected() != "" {
			l.copy()
		}
	case *fyne.ShortcutSelectAll:
		l.owner.selectRange(0, len(l.owner.text))
	}
}

func (l *selectLayer) FocusGained()            {}
func (l *selectLayer) FocusLost()              {}
func (l *selectLayer) TypedRune(rune)          {}
func (l *selectLayer) TypedKey(*fyne.KeyEvent) {}

func (l *selectLayer) Cursor() desktop.Cursor {
	if l.link != nil {
		return desktop.PointerCursor
	}
	return desktop.TextCursor
}

// linkAt — the link at a point and the point in it.
func (l *selectLayer) linkAt(pos fyne.Position) (*widget.Hyperlink, fyne.Position) {
	for _, part := range l.owner.parts {
		shift := placeIn(l.owner.content, part)
		for _, d := range part.lines(l.owner.text) {
			if d.link == nil {
				continue
			}
			at := pos.Subtract(shift.Add(d.pos))
			if at.X >= 0 && at.X <= d.width(len(d.text)) && at.Y >= 0 && at.Y <= d.height {
				pad := part.Theme().Size(theme.SizeNameInnerPadding)
				return d.link, at.AddXY(pad, pad)
			}
		}
	}
	return nil, fyne.Position{}
}

func (l *selectLayer) MouseIn(ev *desktop.MouseEvent) { l.MouseMoved(ev) }

func (l *selectLayer) MouseMoved(ev *desktop.MouseEvent) {
	link, pos := l.linkAt(ev.Position)
	if link != l.link {
		l.MouseOut()
	}
	if l.link = link; link != nil { // the link underlines itself
		inside := *ev
		inside.Position = pos
		link.MouseMoved(&inside)
	}
}

func (l *selectLayer) MouseOut() {
	if l.link != nil {
		l.link.MouseOut()
		l.link = nil
	}
}

// ─── the quote ───

// quoteOf — every line behind "> ".
func quoteOf(text string) string {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight("> "+line, " \t")
	}
	return strings.Join(lines, "\n") + "\n"
}

// quote puts the selection or the whole message into the field after what is
// typed there; the cursor stands after it.
func (p *talkPage) quote(t *selectText) {
	draft := p.message()
	if draft != "" {
		if r, _ := utf8.DecodeLastRuneInString(draft); r != '\n' {
			draft += "\n"
		}
	}
	p.setMessage(draft+quoteOf(t.taken()), draft)
	p.focus()
}
