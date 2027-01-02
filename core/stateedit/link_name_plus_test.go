package stateedit

import (
	"testing"

	"singbox-launcher/core/state"
)

// TestLinkNameKeepsPlus — a plus in the name of a pasted link is a plus, %20 is a space.
func TestLinkNameKeepsPlus(t *testing.T) {
	for frag, want := range map[string]string{
		"WARP%20MASQUE%20+%20NAT64": "WARP MASQUE + NAT64", "C++": "C++", "a%2Bb": "a+b", "50%": "50%",
	} {
		s, err := state.Parse([]byte(`{"meta":{"version":10},"sources":[]}`))
		if err != nil {
			t.Fatal(err)
		}
		res, err := AddServers(s, nil, AddServersRequest{Input: "trojan://secret@example-1.com:443?security=tls#" + frag})
		if err != nil || len(res.Added) != 1 || res.Added[0].Tag != want {
			t.Errorf("%s: %+v, %v", frag, res, err)
		}
	}
}
