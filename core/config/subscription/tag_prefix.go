package subscription

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TagPrefixFromURL returns a tag_prefix derived from the URL fragment (part after #),
// e.g. https://host/sub.json#abvpn → "abvpn:". Empty string if there is no usable fragment.
func TagPrefixFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if !IsSubscriptionURL(raw) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	frag := strings.TrimSpace(u.Fragment)
	if frag == "" {
		return ""
	}
	if dec, err := url.PathUnescape(frag); err == nil {
		frag = strings.TrimSpace(dec)
	}
	frag = sanitizeTagPrefixFromURLFragment(frag)
	if frag == "" {
		return ""
	}
	if !strings.HasSuffix(frag, ":") {
		frag += ":"
	}
	return frag
}

const maxURLFragmentTagPrefixRunes = 120

// sanitizeTagPrefixFromURLFragment strips control characters and limits length for a safe tag_prefix.
func sanitizeTagPrefixFromURLFragment(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(utf8.RuneCountInString(s))
	n := 0
	for _, r := range s {
		if n >= maxURLFragmentTagPrefixRunes {
			break
		}
		if r == '\t' || r == '\n' || r == '\r' {
			r = ' '
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}
