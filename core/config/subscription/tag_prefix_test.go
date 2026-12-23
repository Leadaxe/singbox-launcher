package subscription

import "testing"

// TestTagPrefixFromURL — префикс тегов новой подписки из `#имя` её адреса.
func TestTagPrefixFromURL(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"https://xray.example/v/126.json#abvpn", "abvpn:"},
		{"https://xray.example/v/126.json#my%20label", "my label:"},
		{"https://xray.example/v/126.json", ""},
		{"https://xray.example/v/126.json#", ""},
		{"https://xray.example/v/126.json#%09trim%09", "trim:"},
		{"vless://uuid@host:443#nope", ""},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			got := TagPrefixFromURL(tt.raw)
			if got != tt.want {
				t.Errorf("TagPrefixFromURL(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
