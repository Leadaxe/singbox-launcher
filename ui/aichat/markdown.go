package aichat

import (
	"net/url"
	"regexp"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/lxboxlink"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/urlsafe"
)

// newAnswerText — an answer of the assistant as light Markdown. A block of code
// is a wrapped panel: the one of Fyne scrolls sideways and takes the wheel away
// from the conversation. whole — the answer, text — what is shown of it.
func (p *talkPage) newAnswerText(text, whole string) *selectText {
	column := newColumn(theme.Padding())
	var parts []*textPart
	var run []widget.RichTextSegment
	flush := func() {
		if run = trimTail(run); len(run) == 0 {
			return
		}
		part := newTextPart(fyne.TextWrapWord, run...)
		parts = append(parts, part)
		column.Add(part)
		run = nil
	}
	for _, s := range cleanSegments(widget.NewRichTextFromMarkdown(prepareMarkdown(text)).Segments) {
		code, ok := codeBlockText(s)
		if !ok {
			run = append(run, s)
			continue
		}
		flush()
		style := widget.RichTextStyleInline
		style.SizeName = theme.SizeNameCaptionText
		style.TextStyle.Monospace = true
		part := newTextPart(fyne.TextWrapBreak, &widget.TextSegment{Style: style, Text: code})
		parts = append(parts, part)
		column.Add(newPanel(cardStyle, 0, part))
	}
	flush()
	return p.newSelectText(whole, column, parts)
}

// codeLabel — monospace text that wraps anywhere and can be selected.
func codeLabel(text string) *widget.Label {
	l := widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
	l.SizeName = theme.SizeNameCaptionText
	l.Wrapping = fyne.TextWrapBreak
	l.Selectable = true
	return l
}

// trimTail drops the empty line a paragraph ends with.
func trimTail(segs []widget.RichTextSegment) []widget.RichTextSegment {
	for len(segs) > 0 {
		t, ok := segs[len(segs)-1].(*widget.TextSegment)
		if !ok || strings.TrimSpace(t.Text) != "" {
			break
		}
		segs = segs[:len(segs)-1]
	}
	return segs
}

var bareLinkRe = regexp.MustCompile(`https?://[^\s<>()\[\]"'` + "`" + `*|]+`)

// prepareMarkdown — what the model writes by habit and Markdown reads another
// way: a line break stays a line break, an address without brackets is a link,
// "<" is a character and not a tag.
func prepareMarkdown(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	code := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			code = !code
			continue
		}
		if code || strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "`")
		for n := range parts {
			// Between backticks stands code; an unpaired last one is a character.
			if n%2 == 0 || n == len(parts)-1 {
				parts[n] = prepareInline(parts[n])
			}
		}
		lines[i] = strings.Join(parts, "`") + "  "
	}
	return strings.Join(lines, "\n")
}

func prepareInline(s string) string {
	var out strings.Builder
	at := 0
	for _, m := range bareLinkRe.FindAllStringIndex(s, -1) {
		end := m[0] + len(strings.TrimRight(s[m[0]:m[1]], ".,;:!?"))
		out.WriteString(strings.ReplaceAll(s[at:m[0]], "<", "&lt;"))
		out.WriteString("<" + s[m[0]:end] + ">")
		at = end
	}
	out.WriteString(strings.ReplaceAll(s[at:], "<", "&lt;"))
	return out.String()
}

// cleanSegments leaves nothing in an answer that goes to the network by itself
// or opens something but a site: a picture becomes its caption, a link of
// another scheme a text. A caption never hides the address.
func cleanSegments(segs []widget.RichTextSegment) []widget.RichTextSegment {
	out := make([]widget.RichTextSegment, 0, len(segs))
	for _, s := range segs {
		switch s := s.(type) {
		case *widget.ImageSegment:
			text := s.Title
			if s.Source != nil {
				text = strings.TrimSpace(text + " " + s.Source.String())
			}
			out = append(out, &widget.TextSegment{Style: widget.RichTextStyleInline, Text: text})
		case *widget.HyperlinkSegment:
			out = append(out, cleanLink(s))
		case *widget.ParagraphSegment:
			s.Texts = cleanSegments(s.Texts)
			out = append(out, s)
		case *widget.ListSegment:
			s.Items = cleanSegments(s.Items)
			out = append(out, s)
		default:
			if rows, ok := tableSegments(s); ok {
				out = append(out, rows...)
				continue
			}
			out = append(out, s)
		}
	}
	return out
}

func cleanLink(s *widget.HyperlinkSegment) widget.RichTextSegment {
	if s.URL == nil {
		return &widget.TextSegment{Style: widget.RichTextStyleInline, Text: s.Text}
	}
	address := s.URL.String()
	if shown, err := url.QueryUnescape(s.Text); s.Text != address && (err != nil || shown != address) {
		s.Text += " (" + address + ")"
	}
	if !urlsafe.IsSafeAnnounceURL(address) {
		return &widget.TextSegment{Style: widget.RichTextStyleInline, Text: s.Text}
	}
	s.OnTapped = func() { openURL(address) }
	return s
}

// OpenAppLink opens a link lxbox:// as if it was clicked outside: with a question
// what to add. Set by the main window.
var OpenAppLink func(link string)

func openMessageLink(link string) {
	if !lxboxlink.Is(link) {
		openURL(link)
	} else if OpenAppLink != nil {
		go OpenAppLink(link)
	}
}

func openURL(address string) {
	if err := platform.OpenURL(address); err != nil {
		debuglog.WarnLog("aichat window: open a link: %v", err)
	}
}
