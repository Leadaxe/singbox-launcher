package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// Без выбора человека действует тело, но ключ, вписанный рядом с заголовками,
// которых WARP не понимает, на сборке снимается; чужому серверу тело не меняют.
func TestWarpProfileOfTheBody(t *testing.T) {
	const warp, other = "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", "BBBB"
	for _, c := range []struct {
		key, extra string
		want       bool
	}{{warp, "", true}, {warp, `"s1":0,"h1":"1",`, true}, {warp, `"s1":20,`, false}, {warp, `"h2":"7",`, false}, {other, `"s1":20,`, true}} {
		raw := `{"type":"wireguard",` + c.extra + `"profile":"cloudflare","peers":[{"public_key":"` + c.key + `"}]}`
		if got := string(withWarpProfile(json.RawMessage(raw), nil)); strings.Contains(got, `"profile"`) != c.want {
			t.Errorf("%s: %s", raw, got)
		}
	}
}
