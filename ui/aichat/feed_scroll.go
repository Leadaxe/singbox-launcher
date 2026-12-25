package aichat

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
)

// feedScroll — the lines of a chat, one under another, that stay scrolled down to
// the last one.
type feedScroll struct {
	scroll *container.Scroll
	feed   *fyne.Container
}

func newFeedScroll() feedScroll {
	f := feedScroll{feed: newColumn(feedGap)}
	f.scroll = container.NewScroll(sided(f.feed))
	f.scroll.SetMinSize(fyne.NewSize(minPageWidth, 0))
	return f
}

// put shows the lines; stick — with the last one.
func (p *feedScroll) put(objects []fyne.CanvasObject, stick bool) {
	if sameObjects(p.feed.Objects, objects) {
		return
	}
	p.feed.Objects = objects
	if stick {
		p.toBottom()
	} else {
		p.relayout()
	}
}

// relayout puts the rows at their places and tells the scroll their height.
func (p *feedScroll) relayout() {
	p.settleRows()
	// The bar is measured anew only when the place changes. Refresh would redraw
	// every text of the conversation, and that is felt at every click.
	at := p.scroll.Offset
	p.scroll.Offset.Y++
	p.scroll.ScrollToOffset(at)
}

// settleRows measures the texts at the width of the window; a row that did not
// change is only moved.
func (p *feedScroll) settleRows() {
	width := p.scroll.Size().Width
	if width == 0 {
		return // not on the screen yet
	}
	p.feed.Layout.Layout(p.feed.Objects, p.feed.Size())
	settle(p.scroll.Content, width)
	canvas.Refresh(p.feed)
}

func (p *feedScroll) atBottom() bool {
	return p.scroll.Offset.Y+p.scroll.Size().Height >= p.scroll.Content.MinSize().Height-bottomSlack
}

// stickLayout — a conversation scrolled down stays so when the window or the
// input changes its size: at another width the texts take another height.
type stickLayout struct{ p *feedScroll }

func (stickLayout) MinSize(objects []fyne.CanvasObject) fyne.Size { return objects[0].MinSize() }

func (l stickLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	stick := l.p.atBottom()
	objects[0].Move(fyne.Position{})
	objects[0].Resize(size)
	if stick && objects[0] == fyne.CanvasObject(l.p.scroll) {
		l.p.toBottom()
	}
}

func (p *feedScroll) toBottom() {
	p.settleRows()
	p.scroll.ScrollToBottom()
}
