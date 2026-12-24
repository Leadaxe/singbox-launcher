package debugapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"singbox-launcher/core/services"
	"singbox-launcher/internal/paths"
)

// TestEveryEndpointHasClass — по классу команды AI-чат решает, спросить ли
// человека (SPEC 223): команда без класса, запись на два метода или удаление,
// помеченное обратимым, — это действие, которое выполнится не так, как обещано.
// Проверяется вся таблица, со всеми опциональными группами.
func TestEveryEndpointHasClass(t *testing.T) {
	s, err := NewServer(&fakeFacade{})
	if err != nil {
		t.Fatal(err)
	}
	dataDir := paths.DataDir(t.TempDir())
	registry := services.NewRemoteRegistry(dataDir)
	s.EnableRemote(&RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: dataDir})
	s.EnableDaemon(&fakeDaemonFacade{mode: "classic"})
	s.EnableUI(&fakeUI{})

	methods := map[string]bool{"GET": true, "POST": true, "PATCH": true, "PUT": true, "DELETE": true}
	classes := map[string]bool{ClassRead: true, ClassChange: true, ClassDangerous: true}
	// Пути машины, которые меняют только этот компьютер.
	localOnly := map[string]bool{
		"POST /remote/machines/{id}/ui/connect":                true,
		"POST /remote/machines/{id}/resources/{name}/download": true,
	}
	seen := map[string]bool{}
	for _, e := range s.endpoints() {
		key := e.Method + " " + e.Path
		if !methods[e.Method] {
			t.Errorf("%s: a row must name exactly one method", key)
		}
		if seen[key] {
			t.Errorf("%s: listed twice", key)
		}
		seen[key] = true
		if !classes[e.Class] {
			t.Errorf("%s: no class (%q)", key, e.Class)
		}
		if e.Method == http.MethodGet && e.Class != ClassRead {
			t.Errorf("%s: a GET must be read, got %s", key, e.Class)
		}
		if e.Method == http.MethodDelete && e.Class != ClassDangerous {
			t.Errorf("%s: a DELETE must be dangerous, got %s", key, e.Class)
		}
		if strings.HasPrefix(e.Path, remoteMachinePrefix) && e.Class == ClassChange && !localOnly[key] {
			t.Errorf("%s: a change on a remote machine must be dangerous", key)
		}
	}
	for key := range endpointDocs {
		if key != "GET /help" && !seen[key] {
			t.Errorf("help_docs.go describes %s, which does not exist", key)
		}
	}

	// Та же таблица глазами вызывающего: без порта и без токена.
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/help?format=json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /help?format=json: %d %s", rec.Code, rec.Body)
	}
	var help struct {
		Endpoints []struct {
			Method, Path, Class, Description string
			Params                           []helpParam
			Body                             *helpBody
			Screens                          []string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &help); err != nil {
		t.Fatal(err)
	}
	if want := len(s.endpoints()) + len(discoveryRows()); len(help.Endpoints) != want || len(s.HelpRoutes()) != want {
		t.Errorf("full help: %d entries over HTTP, %d in HelpRoutes, want %d", len(help.Endpoints), len(s.HelpRoutes()), want)
	}
	for _, e := range help.Endpoints {
		if !classes[e.Class] || e.Description == "" || e.Screens == nil {
			t.Errorf("full help: incomplete entry %+v", e)
		}
		if e.Body != nil && (len(e.Body.Fields) == 0 || len(e.Body.Example) == 0) {
			t.Errorf("%s %s: body without fields or example", e.Method, e.Path)
		}
		for _, p := range e.Params {
			if p.Description == "" {
				t.Errorf("%s %s: parameter %s has no description", e.Method, e.Path, p.Name)
			}
		}
	}
}
