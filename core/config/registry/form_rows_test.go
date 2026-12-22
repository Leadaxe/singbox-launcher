package registry

import (
	"encoding/json"
	"testing"
)

// Массив серверов через строки формы: подъём и обратная запись не теряют
// серверов и их протоколов, один сервер остаётся полями корня.
func TestFormRowsRoundTrip(t *testing.T) {
	reg := MustGet()
	const scheme = "openvpn-client"
	f, ok := reg.Field(scheme, "servers")
	if !ok {
		t.Fatal("нет поля servers")
	}
	for _, c := range []struct{ name, body, lifted, text, lowered string }{
		{"один сервер", `{"server":"a","server_port":1,"network":"tcp"}`, `{"network":"tcp","server":"a","server_port":1}`, "", `{"network":"tcp","server":"a","server_port":1}`},
		{"умолчание корня достаётся прочим", `{"network":"tcp","servers":[{"server":"a","server_port":1,"network":"udp"},{"server":"b","server_port":2}],"x":1}`,
			`{"network":"udp","server":"a","server_port":1,"servers":[{"network":"tcp","server":"b","server_port":2}],"x":1}`, "b 2 tcp",
			`{"servers":[{"network":"udp","server":"a","server_port":1},{"network":"tcp","server":"b","server_port":2}],"x":1}`},
		{"массив из одного", `{"servers":[{"server":"a","server_port":1}]}`, `{"server":"a","server_port":1}`, "", `{"server":"a","server_port":1}`},
	} {
		var body map[string]interface{}
		if err := json.Unmarshal([]byte(c.body), &body); err != nil {
			t.Fatal(err)
		}
		lifted := reg.LiftFormRows(scheme, body)
		if got := jsonText(lifted); got != c.lifted {
			t.Errorf("%s: подъём %s, ждали %s", c.name, got, c.lifted)
		}
		if got := FormRowsText(f, lifted["servers"]); got != c.text {
			t.Errorf("%s: строки %q, ждали %q", c.name, got, c.text)
		}
		if got := jsonText(reg.LowerFormRows(scheme, lifted)); got != c.lowered {
			t.Errorf("%s: запись %s, ждали %s", c.name, got, c.lowered)
		}
		var again map[string]interface{}
		_ = json.Unmarshal([]byte(c.body), &again)
		if jsonText(again) != jsonText(body) {
			t.Errorf("%s: вход изменён", c.name)
		}
	}
	if _, err := ParseFormRows(f, "a 1 udp\nb x"); err == nil {
		t.Error("негодный порт прошёл")
	}
}

func jsonText(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}
