package aichat

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Помощница читает запись сервера с метками вместо ключей и возвращает её правкой
// (PATCH /state/servers, body и raw): ключи снова настоящие, прочее — как прислано.
func TestServerBodyRoundTrip(t *testing.T) {
	const uuid, pbk = "7d1f3c52-9a4e-4b0c-8f6d-2e5a1b9c3d47", "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0"
	const wgKey, tsKey = "2BfWIBWcDEZnpn/iMT272pAFH0lmX+ix1xHP4QDM+28=", "tskey-auth-k3Jd8sLq0ZpWm"
	record := func(tag, body, raw string) map[string]any {
		var b map[string]any
		if err := json.Unmarshal([]byte(body), &b); err != nil {
			t.Fatal(err)
		}
		return map[string]any{"record": map[string]any{"kind": "server", "tag": tag, "body": b, "origin": map[string]any{"raw": raw}}}
	}
	for _, tc := range []struct {
		doc  map[string]any
		keys []string
	}{
		{record("V", `{"type":"vless","server":"a.example.com","uuid":"`+uuid+`","tls":{"enabled":true,"reality":{"enabled":true,"public_key":"`+pbk+`"}}}`,
			"vless://"+uuid+"@a.example.com:443?security=reality&pbk="+pbk+"#V"), []string{uuid}},
		{record("W", `{"type":"wireguard","private_key":"`+wgKey+`","peers":[{"address":"198.51.100.7","port":51820}]}`,
			"[Interface]\nPrivateKey = "+wgKey+"\nAddress = 10.2.0.2/32\n\n[Peer]\nEndpoint = 198.51.100.7:51820\n"), []string{wgKey}},
		{record("TS", `{"type":"tailscale","auth_key":"`+tsKey+`","hostname":"mac"}`, `{"auth_key":"`+tsKey+`","hostname":"mac","type":"tailscale"}`), []string{tsKey}},
	} {
		l := newSecretLabels()
		seen := l.mask(tc.doc).(map[string]any)["record"].(map[string]any)
		text, _ := json.Marshal(seen)
		for _, key := range tc.keys {
			if strings.Contains(string(text), key) {
				t.Errorf("the key is in %s", text)
			}
		}
		was := tc.doc["record"].(map[string]any)
		back, err := l.restoreBody(map[string]any{"body": seen["body"], "raw": seen["origin"].(map[string]any)["raw"]})
		if err != nil {
			t.Fatal(err)
		}
		if want := (map[string]any{"body": was["body"], "raw": was["origin"].(map[string]any)["raw"]}); !reflect.DeepEqual(back, want) {
			t.Errorf("came back as %v, want %v", back, want)
		}
	}
}
