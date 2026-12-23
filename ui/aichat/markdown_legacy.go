//go:build !go1.22

package aichat

import "fyne.io/fyne/v2/widget"

// The Windows 7 build uses a Fyne without code-block and table segments: a
// code block comes there as styled text and a table as plain lines, both are
// shown as they are.

func codeBlockText(widget.RichTextSegment) (string, bool) { return "", false }

func tableSegments(widget.RichTextSegment) ([]widget.RichTextSegment, bool) { return nil, false }
