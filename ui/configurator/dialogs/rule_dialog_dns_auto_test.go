package dialogs

import (
	"testing"
)

func TestRuleDNSAutoBlockHTTPS(t *testing.T) {
	for _, tc := range []struct {
		fromDefault, toServer, want bool
	}{
		{true, true, true},   // Default → Dedicated server
		{false, true, false}, // Fixed IP → Dedicated server
		{true, false, false}, // Default → Fixed IP
		{false, false, false},
	} {
		if got := ruleDNSAutoBlockHTTPS(tc.fromDefault, tc.toServer); got != tc.want {
			t.Errorf("fromDefault=%v toServer=%v: %v, want %v", tc.fromDefault, tc.toServer, got, tc.want)
		}
	}
}
