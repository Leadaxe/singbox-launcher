//go:build go1.22

package aichat

import "fyne.io/fyne/v2/widget"

// codeBlockText — the text of a fenced code block. The Windows 7 build has an
// older Fyne without this segment, see markdown_legacy.go.
func codeBlockText(s widget.RichTextSegment) (string, bool) {
	code, ok := s.(*widget.CodeBlockSegment)
	if !ok {
		return "", false
	}
	return code.Text, true
}

// tableSegments — a table turned into lines.
func tableSegments(s widget.RichTextSegment) ([]widget.RichTextSegment, bool) {
	t, ok := s.(*widget.TableSegment)
	if !ok {
		return nil, false
	}
	return tableRows(t), true
}

// tableRows — a table as lines, cells through a dot: the columns of a table do
// not wrap and would not fit the window.
func tableRows(t *widget.TableSegment) []widget.RichTextSegment {
	rows := t.Rows
	if len(t.Headers) > 0 {
		rows = append([][][]widget.RichTextSegment{t.Headers}, rows...)
	}
	out := make([]widget.RichTextSegment, 0, len(rows))
	for _, row := range rows {
		for i, cell := range row {
			if i > 0 {
				out = append(out, &widget.TextSegment{Style: widget.RichTextStyleInline, Text: "  ·  "})
			}
			out = append(out, cleanSegments(cell)...)
		}
		out = append(out, &widget.TextSegment{Style: widget.RichTextStyleParagraph})
	}
	return out
}
