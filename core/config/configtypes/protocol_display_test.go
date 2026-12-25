package configtypes

import "testing"

// Подпись HTTPS — только у http с включённым TLS.
func TestBodyProtocolDisplay(t *testing.T) {
	tls := func(on bool) map[string]interface{} {
		return map[string]interface{}{"tls": map[string]interface{}{"enabled": on}}
	}
	for _, c := range []struct {
		typ  string
		body map[string]interface{}
		want string
	}{
		{"http", tls(true), "HTTPS"},
		{"http", tls(false), "HTTP"},
		{"http", nil, "HTTP"},
		{"vless", tls(true), "VLESS"},
	} {
		if got := BodyProtocolDisplay(c.typ, c.body); got != c.want {
			t.Errorf("%s %v: %q, ожидалось %q", c.typ, c.body, got, c.want)
		}
	}
}
