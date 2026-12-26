package aichat

import (
	"net/url"
	"testing"
)

func TestPlusInNames(t *testing.T) {
	for api, want := range map[string]string{
		"/state/groups?tag=Alpha + Beta":       "Alpha + Beta",
		"/state/groups?tag=Alpha%20+%20Beta":   "Alpha + Beta",
		"/state/groups?tag=Alpha%20%2B%20Beta": "Alpha + Beta",
		"/state/groups?tag=Alpha+Beta":         "Alpha Beta",
	} {
		u, err := url.Parse(plusInNames(api))
		if err != nil {
			t.Fatal(err)
		}
		if got := u.Query().Get("tag"); got != want {
			t.Errorf("%s: %q, want %q", api, got, want)
		}
	}
}
