package widget

import (
	"context"
	"errors"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"github.com/dweymouth/fyne-tooltip/internal"
)

type toolTipContext struct {
	toolTipHandle        *internal.ToolTipHandle
	absoluteMousePos     fyne.Position
	pendingToolTipCtx    context.Context
	pendingToolTipCancel context.CancelFunc
}

// ToolTipWidget is a base struct for building new tool tip supporting widgets.
// Inherit from this struct instead of from `widget.BaseWidget` to automatically
// add tool tip support to your widget.
type ToolTipWidget struct {
	widget.BaseWidget
	toolTipContext

	wid     fyne.Widget
	toolTip string
}

func (t *ToolTipWidget) ExtendBaseWidget(wid fyne.Widget) {
	t.wid = wid
	t.BaseWidget.ExtendBaseWidget(wid)
}

func (t *ToolTipWidget) SetToolTip(toolTip string) {
	t.toolTip = toolTip
}

func (t *ToolTipWidget) ToolTip() string {
	return t.toolTip
}

func (t *ToolTipWidget) MouseIn(e *desktop.MouseEvent) {
	if t.toolTip != "" {
		t.absoluteMousePos = e.AbsolutePosition
		if t.wid == nil {
			fyne.LogError("", errors.New("missing ExtendBaseWidget call for ToolTipWidget"))
			return
		}
		t.setPendingToolTip(t.wid, t.toolTip)
	}
}

func (t *ToolTipWidget) MouseOut() {
	t.cancelToolTip()
}

func (t *ToolTipWidget) MouseMoved(e *desktop.MouseEvent) {
	t.absoluteMousePos = e.AbsolutePosition
}

// ToolTipWidgetExtend is a struct for extending existing widgets for tool tip support.
// Use this to extend existing widgets for tool tip support. When creating an extended
// widget with ToolTipWidgetExtend you must override ExtendBaseWidget to call both the
// ExtendBaseWidget implementation of the parent widget, and ExtendToolTipWidget.
type ToolTipWidgetExtend struct {
	toolTipContext

	// Obj is the widget this ToolTipWidgetExtend is embedded in; set by ExtendToolTipWidget
	Obj fyne.CanvasObject

	toolTip string
}

func (t *ToolTipWidgetExtend) SetToolTip(toolTip string) {
	t.toolTip = toolTip
}

func (t *ToolTipWidgetExtend) ToolTip() string {
	return t.toolTip
}

// ExtendToolTipWidget sets up a tool tip extended widget.
func (t *ToolTipWidgetExtend) ExtendToolTipWidget(wid fyne.Widget) {
	t.Obj = wid
}

func (t *ToolTipWidgetExtend) MouseIn(e *desktop.MouseEvent) {
	if t.toolTip != "" {
		t.absoluteMousePos = e.AbsolutePosition
		t.setPendingToolTip(t.Obj, t.toolTip)
	}
}

func (t *ToolTipWidgetExtend) MouseOut() {
	t.cancelToolTip()
}

func (t *ToolTipWidgetExtend) MouseMoved(e *desktop.MouseEvent) {
	t.absoluteMousePos = e.AbsolutePosition
}

// toolTipWatchInterval is how often a shown tool tip checks that its widget is
// still where it was.
const toolTipWatchInterval = 300 * time.Millisecond

func (t *toolTipContext) setPendingToolTip(wid fyne.CanvasObject, toolTipText string) {
	// singbox-launcher: a second MouseIn without a MouseOut must not leave the
	// first tool tip behind.
	t.cancelToolTip()

	ctx, cancel := context.WithCancel(context.Background())
	t.pendingToolTipCtx, t.pendingToolTipCancel = ctx, cancel
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(wid)

	delay := internal.NextToolTipDelayTime()
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		fyne.Do(func() {
			// singbox-launcher: the mouse may have left while this call was
			// queued, and a row of a list may be gone without a MouseOut.
			if ctx.Err() != nil {
				return
			}
			t.cancelToolTip() // don't leak ctx resources
			if fyne.CurrentApp().Driver().AbsolutePositionForObject(wid) != pos {
				return
			}
			t.showToolTip(wid, toolTipText)
			if t.toolTipHandle != nil {
				t.watchToolTip(wid, pos, t.toolTipHandle)
			}
		})
	}()
}

// watchToolTip hides the tool tip when its widget moves or leaves the window:
// the driver sends no MouseOut until the mouse moves.
func (t *toolTipContext) watchToolTip(wid fyne.CanvasObject, pos fyne.Position, handle *internal.ToolTipHandle) {
	time.AfterFunc(toolTipWatchInterval, func() {
		fyne.Do(func() {
			if t.toolTipHandle != handle {
				return
			}
			if fyne.CurrentApp().Driver().AbsolutePositionForObject(wid) != pos {
				t.cancelToolTip()
				return
			}
			t.watchToolTip(wid, pos, handle)
		})
	})
}

func (t *toolTipContext) showToolTip(wid fyne.CanvasObject, toolTipText string) {
	canvas := fyne.CurrentApp().Driver().CanvasForObject(wid)
	t.toolTipHandle = internal.ShowToolTipAtMousePosition(canvas, t.absoluteMousePos, toolTipText)
}

func (t *toolTipContext) cancelToolTip() {
	if t.pendingToolTipCancel != nil {
		t.pendingToolTipCancel()
		t.pendingToolTipCancel = nil
		t.pendingToolTipCtx = nil
	}
	if t.toolTipHandle != nil {
		internal.HideToolTip(t.toolTipHandle)
		t.toolTipHandle = nil
	}
}
