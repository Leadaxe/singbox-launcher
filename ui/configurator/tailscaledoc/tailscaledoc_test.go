package tailscaledoc

import (
	"strings"
	"testing"
)

// Ссылки ведут только на официальную документацию Tailscale.
func TestURLsAreOfficialTailscaleDocs(t *testing.T) {
	for _, u := range []string{
		AuthKeyURL, ControlURLURL, HostnameURL, EphemeralURL, SubnetRoutesURL,
		TaildropURL, AdvertiseExitURL, UseExitNodeURL, TagsURL,
	} {
		if !strings.HasPrefix(u, "https://tailscale.com/") {
			t.Errorf("%q: not a tailscale.com address", u)
		}
	}
}
