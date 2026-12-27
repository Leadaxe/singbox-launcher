package aichat

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// TestBuiltConfigKeysAreLabels — собранный конфиг этого компьютера уходит
// помощнице с метками вместо ключей, так же, как конфиг машины.
func TestBuiltConfigKeysAreLabels(t *testing.T) {
	const password, key = "Built-Config-Passw0rd", "YNXtAzepDqRv9H52osJVDQnznT5AM11eCK3ESpwSt04="
	raw := []byte(`{"dns":{"strategy":"ipv4_only"},"outbounds":[{"type":"trojan","tag":"DE","server":"192.0.2.1","password":"` + password +
		`"}],"endpoints":[{"type":"wireguard","tag":"wg","private_key":"` + key + `"}]}`)
	r := &batchRunner{labels: newSecretLabels(), collect: func() {}}
	read := func(api string) CallResult {
		if got := kindsOf(api); !reflect.DeepEqual(got, []DataKind{KindConfig}) {
			t.Errorf("%s: kinds %v, want the settings", api, got)
		}
		return r.settle(Call{Method: http.MethodGet, API: api, class: ClassRead}, callAnswer{status: 200, raw: raw})
	}
	here, machine := read("/config/built"), read("/remote/machines/m1/config/built")
	text := string(marshalText(here.Body))
	if strings.Contains(text, password) || strings.Contains(text, key) || !strings.Contains(text, "ipv4_only") {
		t.Errorf("the config for the assistant: %s", text)
	}
	if !reflect.DeepEqual(here.Body, machine.Body) {
		t.Errorf("this computer: %v\nmachine: %v", here.Body, machine.Body)
	}
}
