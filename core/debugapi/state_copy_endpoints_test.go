package debugapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/paths"
	"singbox-launcher/ui/configurator/business"
)

// copyFacade — настоящий state.json и настоящий шаблон; остального копирование
// не зовёт.
type copyFacade struct {
	debugapi.ControllerFacade
	path string
	td   *template.TemplateData
}

func (f *copyFacade) GetLayout() paths.Layout                       { return paths.Layout{} }
func (f *copyFacade) GetConfigPath() string                         { return "" }
func (f *copyFacade) LoadState() (*state.State, error)              { return state.Load(f.path) }
func (f *copyFacade) LoadTemplate() (*template.TemplateData, error) { return f.td, nil }
func (f *copyFacade) RebuildConfigIfDirty() error                   { return nil }
func (f *copyFacade) NotifyStateChanged(target, machineID string)   {}
func (f *copyFacade) UpdateState(_ bool, mutate func(*state.State) error) error {
	return state.Update(f.path, mutate)
}

// TestStateCopiesAddOneRecord — копия сервера и папки добавляет ровно одну
// запись, выключенную, сразу под оригиналом; ключа в ответе нет; отказ не
// меняет ничего.
func TestStateCopiesAddOneRecord(t *testing.T) {
	const key = "secret-key-0123456789"
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	f := &copyFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}
	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableStateCopies(func() debugapi.StateCopies {
		return debugapi.StateCopies{Server: business.DuplicateNodeInState, Folder: business.DuplicateFolderInState}
	})
	api := srv.Handler()

	body := json.RawMessage(`{"type":"trojan","server":"1.2.3.4","server_port":443,"password":"` + key + `"}`)
	node := func(tag string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: body}
	}
	folder := state.NewFolderSource("Work")
	folder.TagPolicy = &state.TagPolicy{Prefix: "W "}
	folder.Nodes = []state.Node{node("f1"), node("f2")}
	folder.Nodes[1].Detour = &state.NodeLink{FolderID: folder.ID, Tag: "f1"}
	sub := state.NewSubscriptionSource("Provider", "https://sub.example/abc")
	sub.Nodes = []state.Node{node("s1")}
	if err := state.UpdateOrCreate(f.path, func(st *state.State) error {
		st.Sources = []state.Source{state.NewServerSource("root", body), folder, sub, state.NewServerSource("last", body)}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Загрузка доводит заготовку до формы файла (id записей): сделать до замера.
	if err := state.Update(f.path, func(*state.State) error { return nil }); err != nil {
		t.Fatal(err)
	}
	load := func() []state.Source {
		t.Helper()
		st, err := state.Load(f.path)
		if err != nil {
			t.Fatal(err)
		}
		return st.Sources
	}
	call := func(path, reqBody string) (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(reqBody)))
		if strings.Contains(rec.Body.String(), key) {
			t.Errorf("%s: the key is in the answer: %s", path, rec.Body)
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return rec.Code, out
	}
	want := func(path string, out map[string]any, fields map[string]any) {
		t.Helper()
		for k, v := range fields {
			if !reflect.DeepEqual(out[k], v) {
				t.Errorf("%s: %s = %v, want %v", path, k, out[k], v)
			}
		}
	}
	// added — запись по индексу at новая, остальные прежние; возвращает её.
	added := func(before []state.Source, at int) state.Source {
		t.Helper()
		after := load()
		if len(after) != len(before)+1 {
			t.Fatalf("records: %d, want %d", len(after), len(before)+1)
		}
		rest := append(append([]state.Source(nil), after[:at]...), after[at+1:]...)
		if !reflect.DeepEqual(rest, before) {
			t.Errorf("other records changed")
		}
		return after[at]
	}
	start := load()

	for _, tc := range []struct {
		path, body string
		code       int
	}{
		{"/state/servers/copy?tag=nowhere", ``, 404},
		{"/state/servers/copy?tag=f1", ``, 404},
		{"/state/servers/copy?tag=root", `{"name":"last"}`, 409},
		{"/state/servers/copy?tag=root", `{"name":"W f1"}`, 409}, // имя узла папки в конфиге
		{"/state/servers/copy?tag=f1&folder=Work", `{"name":"f2"}`, 409},
		{"/state/servers/copy?tag=root", `{"name":" "}`, 400},
		{"/state/servers/copy?tag=root", `{"name":5}`, 400},
		{"/state/folders/copy?folder=nowhere", ``, 404},
		{"/state/folders/copy?folder=Provider", ``, 422},
		{"/state/folders/copy?folder=Work", `{"name":"Provider"}`, 409},
		{"/state/folders/copy?folder=Work", `{"tag_prefix":"W"}`, 409},
		{"/state/folders/copy?folder=Work", `{"tag_prefix":5}`, 400},
	} {
		if code, out := call(tc.path, tc.body); code != tc.code || out["error"] == nil {
			t.Errorf("%s %s: %d %v, want %d", tc.path, tc.body, code, out, tc.code)
		}
		if !reflect.DeepEqual(load(), start) {
			t.Fatalf("%s %s: a refusal changed the settings", tc.path, tc.body)
		}
	}

	// Корневой сервер: имя по умолчанию.
	path := "/state/servers/copy?tag=root"
	code, out := call(path, ``)
	if code != http.StatusCreated {
		t.Fatalf("%s: %d %v", path, code, out)
	}
	want(path, out, map[string]any{"ok": true, "from": "root", "tag": "root #2", "folder": nil, "enabled": false})
	if cp := added(start, 1); cp.Tag != "root #2" || cp.Enabled || !strings.Contains(string(cp.Body), key) {
		t.Errorf("copy of a root server: %+v", cp.Node)
	}

	// Узел подписки: одиночный сервер под ней, с заданным именем.
	before := load()
	path = "/state/servers/copy?tag=s1&folder=Provider"
	if code, out = call(path, `{"name":"mine"}`); code != http.StatusCreated {
		t.Fatalf("%s: %d %v", path, code, out)
	}
	want(path, out, map[string]any{"from": "s1", "tag": "mine", "folder": nil})
	if cp := added(before, 4); cp.Kind != state.SourceKindServer || cp.Tag != "mine" || cp.Enabled {
		t.Errorf("copy of a subscription node: %+v", cp.Node)
	}

	// Папка: имя и префикс по умолчанию, ссылка внутри ведёт в копию.
	before = load()
	path = "/state/folders/copy?folder=Work"
	if code, out = call(path, ``); code != http.StatusCreated {
		t.Fatalf("%s: %d %v", path, code, out)
	}
	cp := added(before, 3)
	want(path, out, map[string]any{"ok": true, "from": folder.ID, "folder": cp.ID, "name": "Work #2",
		"tag_prefix": "W #2 ", "servers": float64(2), "enabled": false})
	if cp.Enabled || len(cp.Nodes) != 2 || cp.Nodes[1].Detour == nil || cp.Nodes[1].Detour.FolderID != cp.ID {
		t.Errorf("copy of a folder: %+v", cp)
	}

	// Сервер папки: следующей строкой в той же папке.
	path = "/state/servers/copy?tag=f1&folder=Work"
	if code, out = call(path, ``); code != http.StatusCreated {
		t.Fatalf("%s: %d %v", path, code, out)
	}
	want(path, out, map[string]any{"tag": "f1 #2", "folder": folder.ID})
	if nodes := load()[2].Nodes; len(nodes) != 3 || nodes[1].Tag != "f1 #2" || nodes[1].Enabled || nodes[2].Tag != "f2" {
		t.Errorf("folder after the copy: %+v", nodes)
	}
}
