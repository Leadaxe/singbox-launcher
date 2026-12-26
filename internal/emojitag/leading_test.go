package emojitag

import "testing"

func TestLeadingEmojiOfName(t *testing.T) {
	for _, c := range []struct{ name, emoji, rest string }{
		{"🇳🇱 NL-1", "🇳🇱", "NL-1"},
		{"👨‍👩‍👧 Family", "👨‍👩‍👧", "Family"},
		{"👍🏽 Good", "👍🏽", "Good"},
		{"⭐️Star", "⭐️", "Star"},
		{"🏠🇳🇱 Home", "", "🏠🇳🇱 Home"},
		{"🔥⛈️ WARP", "", "🔥⛈️ WARP"},
		{"🇩🇪 Berlin 🇩🇪", "", "🇩🇪 Berlin 🇩🇪"},
		{"Berlin 🇩🇪", "", "Berlin 🇩🇪"},
		{"A 🔥 B", "", "A 🔥 B"},
		{"🇳🇱", "", "🇳🇱"},
		{"Tokyo", "", "Tokyo"},
		{"", "", ""},
	} {
		emoji, rest, ok := Leading(c.name)
		if emoji != c.emoji || rest != c.rest || ok != (c.emoji != "") {
			t.Errorf("%q: %q %q %v", c.name, emoji, rest, ok)
		}
	}
}
