package debugapi

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"singbox-launcher/core/state"
)

// Миксины через Debug API: файл состояния меняется только удачной командой.
func TestMixinEndpoints(t *testing.T) {
	ff := &fileFacade{path: filepath.Join(t.TempDir(), "state.json")}
	if err := state.UpdateOrCreate(ff.path, func(*state.State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	srv, err := NewServer(ff)
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableMixinPreview(func(*state.State) ([]byte, error) { return []byte(`{"log":{"level":"info"}}`), nil })
	call := func(method, path, body string, want int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s %s: %d %s, want %d", method, path, body, rec.Code, rec.Body, want)
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	add := func(body string) string {
		return call("POST", "/state/mixins", body, 201)["mixin"].(map[string]any)["id"].(string)
	}
	a := add(`{"target":"log","op":"merge","value":{"level":"warn"}}`)
	b := add(`{"name":"b","target":"log.level","op":"set","value":"error"}`)
	call("POST", "/state/mixins", `{"target":"log[","op":"set","value":1}`, 422)
	call("POST", "/state/mixins", `{"target":"log","op":"zap","value":1}`, 422)
	call("POST", "/state/mixins", `{"op":"set"}`, 400)

	p := call("GET", "/state/mixins/preview?id="+b, "", 200)
	row := p["fragment"].(map[string]any)["rows"].([]any)[0].(map[string]any)
	if row["text"] != `"warn" → "error"` {
		t.Errorf("preview must see the mixin above: %v", row)
	}

	call("POST", "/state/mixins/reorder", `{"order":["`+b+`"]}`, 422)
	call("POST", "/state/mixins/reorder", `{"order":["`+b+`","`+a+`"]}`, 200)
	call("PATCH", "/state/mixins?id="+a, `{"enabled":false}`, 200)
	call("DELETE", "/state/mixins?id=nope", "", 404)
	st, err := state.Load(ff.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Mixins) != 2 || st.Mixins[0].ID != b || st.Mixins[1].Enabled || st.Mixins[1].Target != "log" {
		t.Fatalf("saved: %+v", st.Mixins)
	}
	call("DELETE", "/state/mixins?id="+b, "", 200)
	if st, _ = state.Load(ff.path); len(st.Mixins) != 1 {
		t.Errorf("after delete: %+v", st.Mixins)
	}
}
