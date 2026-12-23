package importrules

import (
	"encoding/json"
	"strings"
	"testing"
)

// create_missing: false — set меняет поле только там, где оно есть; без ключа
// отсутствующее поле создаётся, как раньше.
func TestCreateMissing(t *testing.T) {
	const with = `{"type":"vless","tls":{"enabled":true,"server_name":"old.example"}}`
	const without = `{"type":"vless","tls":{"enabled":true}}`
	apply := func(key, body string) string {
		t.Helper()
		var r Rule
		if err := json.Unmarshal([]byte(`{"conditions":[{"path":"type","op":"equals","pattern":"vless"}],
			"action":"replace","target_path":"tls.server_name","replacement":"new.example"`+key+`}`), &r); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(raw), "create_missing"); got != (key != "") {
			t.Errorf("запись правила %s", raw)
		}
		out, err := Compile([]Rule{r}).Apply(NodeInput{Tag: "n", Body: json.RawMessage(body)})
		if err != nil {
			t.Fatal(err)
		}
		return string(out.Body)
	}
	const off = `,"create_missing":false`
	if got := apply("", without); !strings.Contains(got, "new.example") {
		t.Errorf("по умолчанию поле не создано: %s", got)
	}
	if got := apply(off, without); got != "" {
		t.Errorf("без галки узел без поля изменён: %s", got)
	}
	if got := apply(off, with); !strings.Contains(got, "new.example") {
		t.Errorf("без галки существующее поле не заменено: %s", got)
	}
}
