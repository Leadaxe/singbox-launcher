package debugapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/paths"
)

// TestParamsInBody — параметр из тела действует как параметр адреса: потерянный
// молча, он оставлял вызывающего в уверенности, что его учли, а DELETE без
// folder стёр бы одноимённый корневой сервер. Значение в адресе важнее,
// неизвестное поле и неверное значение — 400, и команда не выполняется.
func TestParamsInBody(t *testing.T) {
	st := state.New()
	server := func(tag string) state.Node {
		return state.Node{Kind: state.SourceKindServer, Tag: tag, Enabled: true, Body: []byte(`{"type":"socks","server":"192.0.2.1","server_port":1080}`)}
	}
	st.Sources = []state.Source{
		{ID: "01ROOT0000000000000000000A", Node: server("same")},
		{ID: "01FOLDER00000000000000000A", Name: "Work", Node: state.Node{Kind: state.SourceKindFolder, Enabled: true}, Nodes: []state.Node{server("same")}},
	}
	s, err := NewServer(&fakeFacade{stateValue: st})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	seedMachine(t, dir, "router", "192.0.2.9:19091")
	dataDir := paths.DataDir(dir)
	registry := services.NewRemoteRegistry(dataDir)
	var runs []bool
	s.EnableRemote(&RemoteAPI{
		Registry: registry, Pool: services.NewTransportPool(registry), DataDir: dataDir,
		AutoDeployRun: func(_ services.RemoteDaemon, force bool) services.MachineAutoDeployOutcome {
			runs = append(runs, force)
			return services.MachineAutoDeployOutcome{}
		},
	})
	handler := s.Handler()
	call := func(want int, method, path, body, has string) {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		if rec.Code != want || !strings.Contains(rec.Body.String(), has) {
			t.Errorf("%s %s %s: %d %s, want %d with %q", method, path, body, rec.Code, rec.Body, want, has)
		}
	}

	const run = "/remote/machines/router/auto-deploy/run"
	for _, c := range []struct {
		query, body string
		force       bool
	}{
		{"", "", false}, {"", "{}", false}, {"?force_refresh=1", "", true},
		{"", `{"force_refresh":true}`, true}, {"", `{"force_refresh":1}`, true}, {"", `{"force_refresh":"1"}`, true},
		{"?force_refresh=0", `{"force_refresh":true}`, false},
	} {
		runs = nil
		call(200, http.MethodPost, run+c.query, c.body, "result")
		if len(runs) != 1 || runs[0] != c.force {
			t.Errorf("%s %s: runs %v, want one with force %v", c.query, c.body, runs, c.force)
		}
	}
	runs = nil
	call(400, http.MethodPost, run, `{"force":true}`, "this command takes force_refresh")
	call(400, http.MethodPost, run, `{"force_refresh":"maybe"}`, "force_refresh")
	call(400, http.MethodPost, run+"?force_refresh=yes", "", "force_refresh")
	call(400, http.MethodPost, run, `[1]`, "JSON object")
	if len(runs) != 0 {
		t.Errorf("a refused call ran: %v", runs)
	}

	call(200, http.MethodPost, "/action/start", `{"wait":5}`, "waited_ms")
	call(200, http.MethodPost, "/action/reconnect", `{"wait":"5"}`, "waited_ms")
	call(200, http.MethodPost, "/action/reconnect?wait=5", `{"wait":99}`, "waited_ms")
	call(200, http.MethodPost, "/action/stop", "", "waited_ms")
	call(400, http.MethodPost, "/action/stop", `{"wait":61}`, "1..60")
	call(400, http.MethodPost, "/action/start", `{"timeout":5}`, "this command takes wait")
	call(400, http.MethodPost, "/remote/machines/router/core/stop", `{"wait":5}`, "takes no parameters")

	call(200, http.MethodDelete, "/state/servers?tag=same", `{"folder":"Work"}`, "deleted")
	if len(st.Sources) != 2 || len(st.Sources[1].Nodes) != 0 {
		t.Errorf("the server of the folder was to be deleted, not the root one: %+v", st.Sources)
	}
}
