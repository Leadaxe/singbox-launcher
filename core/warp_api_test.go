package core

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/core/warp"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// warpAPIFacade — настоящий state.json и настоящий шаблон; остального WARP не зовёт.
type warpAPIFacade struct {
	debugapi.ControllerFacade
	path    string
	td      *template.TemplateData
	running bool
}

func (f *warpAPIFacade) IsRunning() bool                               { return f.running }
func (f *warpAPIFacade) GetLayout() paths.Layout                       { return paths.Layout{} }
func (f *warpAPIFacade) GetConfigPath() string                         { return "" }
func (f *warpAPIFacade) LoadState() (*state.State, error)              { return state.Load(f.path) }
func (f *warpAPIFacade) LoadTemplate() (*template.TemplateData, error) { return f.td, nil }
func (f *warpAPIFacade) RebuildConfigIfDirty() error                   { return nil }
func (f *warpAPIFacade) NotifyStateChanged(string, string)             {}
func (f *warpAPIFacade) UpdateState(_ bool, mutate func(*state.State) error) error {
	return state.Update(f.path, mutate)
}

// fakeCloudflare — API регистрации: устройства выдаёт с настоящими ключами,
// лицензию принимает только goodLicense.
type fakeCloudflare struct {
	mu            sync.Mutex
	registrations int
	refuse        bool
}

const goodLicense = "GOOD-LICENSE"

func (c *fakeCloudflare) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.registrations
}

func (c *fakeCloudflare) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.refuse {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var body map[string]string
	_ = json.NewDecoder(r.Body).Decode(&body)
	peer := func(key string) map[string]any {
		return map[string]any{
			"interface": map[string]any{"addresses": map[string]any{"v4": "172.16.0.2", "v6": "2606:4700:110::2"}},
			"peers":     []any{map[string]any{"public_key": key, "endpoint": map[string]any{"v4": "162.159.198.2:0", "ports": []int{443}}}},
		}
	}
	var out map[string]any
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/reg"):
		c.registrations++
		_, pub, _ := warp.GenerateKeypair()
		out = map[string]any{"id": fmt.Sprintf("dev%d", c.registrations), "token": "tok", "account": map[string]any{"id": "acc", "account_type": "free"}, "config": peer(pub)}
	case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/account"):
		if body["license"] != goodLicense {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		out = map[string]any{"account_type": "limited"}
	case r.Method == http.MethodPatch:
		_, pub, _ := warp.GenerateECDSAKeypair()
		out = map[string]any{"config": peer(pub)}
	}
	_ = json.NewEncoder(w).Encode(out)
}

// TestWarpThroughAPI — WARP через API: вызов → сохранённое состояние →
// собранный конфиг. Регистрация идёт настоящим клиентом в подставной сервер,
// проба подставная.
func TestWarpThroughAPI(t *testing.T) {
	prevVer := config.CoreVersionProbe
	config.CoreVersionProbe = func() string { return "1.14.10-lx.60" }
	t.Cleanup(func() { config.CoreVersionProbe = prevVer })

	cf := &fakeCloudflare{}
	cloud := httptest.NewTLSServer(cf)
	t.Cleanup(cloud.Close)
	hosts := warp.APIHosts
	warp.APIHosts = []string{cloud.URL}
	t.Cleanup(func() { warp.APIHosts = hosts })
	roots := x509.NewCertPool()
	roots.AddCert(cloud.Certificate())
	// Корни регистрация берёт у http.DefaultTransport.
	prevTransport := http.DefaultTransport
	http.DefaultTransport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
	t.Cleanup(func() { http.DefaultTransport = prevTransport })

	raw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatal(err)
	}
	seed := func(st *state.State) error {
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
		st.Rules = state.SeedRequiredRules(nil, template.RuleOrderSpecs(td.Presets))
		st.Sources = []state.Source{state.NewFolderSource("Work")}
		return nil
	}

	type probeFunc = func(ctx context.Context, uri string) (time.Duration, error)
	silent := func(context.Context, string) (time.Duration, error) { return 0, errors.New("timeout") }
	type stand struct {
		f       *warpAPIFacade
		probe   probeFunc
		machine string
		call    func(want int, method, path, body string) map[string]any
	}
	newStand := func(t *testing.T) *stand {
		t.Helper()
		s := &stand{f: &warpAPIFacade{path: filepath.Join(t.TempDir(), "state.json"), td: td}, probe: silent}
		if err := state.UpdateOrCreate(s.f.path, seed); err != nil {
			t.Fatal(err)
		}
		srv, err := debugapi.NewServer(s.f)
		if err != nil {
			t.Fatal(err)
		}
		srv.EnableWarp(debugapi.WarpAPI{Probe: func(ctx context.Context, uri string) (time.Duration, error) { return s.probe(ctx, uri) }})
		data := paths.DataDir(t.TempDir())
		if err := os.MkdirAll(data.Bin(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(data.Bin(), "remote-daemons.json"), []byte(`[{"id":"m1","name":"m1","addr":"127.0.0.1:1"}]`), 0o644); err != nil {
			t.Fatal(err)
		}
		registry := services.NewRemoteRegistry(data)
		srv.EnableRemote(&debugapi.RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: data})
		s.machine = platform.GetWizardStatePathFor(data, constants.ConfigTargetRemote, "m1")
		if err := os.MkdirAll(filepath.Dir(s.machine), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := state.UpdateOrCreate(s.machine, seed); err != nil {
			t.Fatal(err)
		}
		api := srv.Handler()
		s.call = func(want int, method, path, body string) map[string]any {
			t.Helper()
			rec := httptest.NewRecorder()
			api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
			var out map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != want {
				t.Fatalf("%s %s %s: %d %s, want %d", method, path, body, rec.Code, rec.Body, want)
			}
			return out
		}
		return s
	}
	load := func(t *testing.T, path string) *state.State {
		t.Helper()
		st, err := state.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	file := func(t *testing.T, path string) []byte {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// built — записи собранного конфига по тегу; сам конфиг — в builtJSON.
	var builtJSON []byte
	built := func(t *testing.T, path string) map[string]map[string]any {
		t.Helper()
		st := load(t, path)
		layout := paths.Layout{Data: paths.DataDir(t.TempDir())}
		snap, _, err := buildSnapshotFromState(st, layout, nil, td)
		if err != nil {
			t.Fatal(err)
		}
		res, err := build.Build(stateBuildInputs(st, snap, td, layout.Data))
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Outbounds []map[string]any `json:"outbounds"`
			Endpoints []map[string]any `json:"endpoints"`
		}
		builtJSON = res.ConfigJSON
		if err := json.Unmarshal(builtJSON, &cfg); err != nil {
			t.Fatal(err)
		}
		out := map[string]map[string]any{}
		for _, o := range append(cfg.Outbounds, cfg.Endpoints...) {
			out[fmt.Sprint(o["tag"])] = o
		}
		return out
	}
	transports := func(out map[string]any) (awg, masque map[string]any) {
		list := out["transports"].([]any)
		return list[0].(map[string]any), list[1].(map[string]any)
	}
	// secondAWG — у WireGuard отвечает второй адрес, у MASQUE — первый.
	secondAWG := func() probeFunc {
		var mu sync.Mutex
		n := 0
		return func(_ context.Context, uri string) (time.Duration, error) {
			mu.Lock()
			defer mu.Unlock()
			if strings.HasPrefix(uri, "wireguard://") {
				if n++; n == 1 {
					return 0, errors.New("timeout")
				}
			}
			return 42 * time.Millisecond, nil
		}
	}

	t.Run("quick start", func(t *testing.T) {
		s := newStand(t)
		for _, target := range []struct{ prefix, path string }{{"", s.f.path}, {"/remote/machines/m1", s.machine}} {
			s.probe = secondAWG()
			out := s.call(200, "POST", target.prefix+"/warp/quick", "")
			awg, masque := transports(out)
			if out["outcome"] != "ready" || out["running"] != false || out["changed"] != true || out["config_rebuilt"] != (target.prefix == "") || out["folder"] != "WARP" ||
				awg["kept"] != 2.0 || len(awg["tested"].([]any)) != 2 || masque["kept"] != 1.0 || awg["kept_type"] != "wireguard" || masque["kept_type"] != "masque" {
				t.Fatalf("%q: %v", target.prefix, out)
			}
			if text := fmt.Sprint(out); strings.Contains(text, "://") {
				t.Errorf("a link with its key is in the answer: %s", text)
			}
			st := load(t, target.path)
			folder := st.Sources[len(st.Sources)-1]
			if folder.Name != "WARP" || folder.Replace == nil || folder.Replace.Mode != state.FolderReplaceAuto || len(folder.Nodes) != 2 {
				t.Fatalf("folder: %+v", folder)
			}
			if st.WarpAccounts == nil || st.WarpAccounts.WG == nil || st.WarpAccounts.Masque == nil {
				t.Fatalf("registrations are not saved: %+v", st.WarpAccounts)
			}
			cfg := built(t, target.path)
			group, _ := json.Marshal(cfg["WARP"]["outbounds"])
			want, _ := json.Marshal([]any{awg["kept_tag"], masque["kept_tag"]})
			if string(group) != string(want) || cfg[fmt.Sprint(awg["kept_tag"])]["type"] != "wireguard" || cfg[fmt.Sprint(masque["kept_tag"])]["type"] != "masque" {
				t.Errorf("config: group %s, want %s", group, want)
			}
		}

		// Повтор одного — в ту же папку и на сохранённой регистрации.
		before := cf.count()
		s.probe = secondAWG()
		out := s.call(200, "POST", "/warp/quick", `{"retry":"masque"}`)
		if out["outcome"] != "ready" || out["folder"] != "WARP" || cf.count() != before {
			t.Errorf("retry: %v, %d new registrations", out, cf.count()-before)
		}
		if st := load(t, s.f.path); len(st.Sources[len(st.Sources)-1].Nodes) != 3 {
			t.Errorf("retry did not add to the folder of the last run")
		}
		if got := s.call(200, "GET", "/warp/quick", ""); got["outcome"] != "ready" || got["folder"] != "WARP" {
			t.Errorf("GET after the run: %v", got)
		}
	})

	t.Run("nothing answers", func(t *testing.T) {
		s := newStand(t)
		before := load(t, s.f.path)
		out := s.call(200, "POST", "/warp/quick", "")
		awg, masque := transports(out)
		if out["outcome"] != "no_working_server" || len(awg["tested"].([]any)) != 15 || len(masque["tested"].([]any)) != 15 || awg["kept"] != nil {
			t.Fatalf("answer: %v", out)
		}
		after := load(t, s.f.path)
		if after.WarpAccounts == nil || len(after.Sources) != len(before.Sources) {
			t.Fatalf("want only the registrations saved: %+v", after)
		}
		// Регистрации уже есть — файл не меняется ни на байт.
		raw := file(t, s.f.path)
		if out := s.call(200, "POST", "/warp/quick", ""); out["changed"] != false || out["outcome"] != "no_working_server" {
			t.Errorf("second run: %v", out)
		}
		if !bytes.Equal(raw, file(t, s.f.path)) {
			t.Error("the state changed without a server")
		}
	})

	t.Run("the test core does not start", func(t *testing.T) {
		s := newStand(t)
		s.probe = func(context.Context, string) (time.Duration, error) {
			return 0, warp.NotStarted(errors.New("core exited: port is busy"))
		}
		out := s.call(200, "POST", "/warp/quick", "")
		if hint, _ := out["hint"].(string); out["outcome"] != "check_not_started" || !strings.Contains(hint, "port is busy") {
			t.Errorf("answer: %v, %v", out["outcome"], out["hint"])
		}
		// Хоть одна проба дошла до сервера — дело в сети, как и раньше.
		var n int32
		s.probe = func(ctx context.Context, uri string) (time.Duration, error) {
			if atomic.AddInt32(&n, 1) > 1 {
				return silent(ctx, uri)
			}
			return 0, warp.NotStarted(errors.New("core exited: port is busy"))
		}
		if out := s.call(200, "POST", "/warp/quick", ""); out["outcome"] != "no_working_server" || out["hint"] != nil {
			t.Errorf("some probes reached the server: %v, %v", out["outcome"], out["hint"])
		}
	})

	t.Run("not registered and VPN on", func(t *testing.T) {
		s := newStand(t)
		raw := file(t, s.f.path)
		s.f.running = true
		n := cf.count()
		if out := s.call(409, "POST", "/warp/quick", ""); out["outcome"] != "vpn_running" || out["ok"] != false || cf.count() != n {
			t.Errorf("VPN on: %v", out)
		}
		s.f.running = false
		cf.mu.Lock()
		cf.refuse = true
		cf.mu.Unlock()
		if out := s.call(200, "POST", "/warp/quick", ""); out["outcome"] != "could_not_register" || out["changed"] != false {
			t.Errorf("refused: %v", out)
		}
		s.call(502, "POST", "/warp", "")
		if a := s.call(200, "GET", "/warp/last-attempt", "")["attempt"].(map[string]any); a["ok"] != false || a["kind"] != "wireguard" {
			t.Errorf("last attempt: %v", a)
		}
		cf.mu.Lock()
		cf.refuse = false
		cf.mu.Unlock()
		if !bytes.Equal(raw, file(t, s.f.path)) {
			t.Error("the state changed")
		}
	})

	t.Run("by hand", func(t *testing.T) {
		s := newStand(t)
		// Отказы — до Cloudflare.
		n, raw := cf.count(), file(t, s.f.path)
		s.call(400, "POST", "/warp", `{"nope":1}`)
		for body, field := range map[string]string{
			`{"transport":"tcp"}`:                                           "transport",
			`{"vhttp":"h2"}`:                                                "vhttp",
			`{"transport":"masque","licenseKey":"x"}`:                       "licenseKey",
			`{"transport":"masque","vhttp":"h9"}`:                           "vhttp",
			`{"preset":"x"}`:                                                "preset",
			`{"idle_timeout":"5m"}`:                                         "idle_timeout",
			`{"transport":"masque","idle_timeout":"5"}`:                     "idle_timeout",
			`{"transport":"masque","keep_alive_period":"0s"}`:               "keep_alive_period",
			`{"transport":"masque","vhttp":"h2","keep_alive_period":"15s"}`: "keep_alive_period",
			`{"obfuscate":false,"preset":"x"}`:                              "preset",
			`{"endpoint":"host:99999"}`:                                     "endpoint",
			`{"quicParams":{"ip":"tcp"}}`:                                   "quicParams.ip",
			`{"quicParams":{"jc":0}}`:                                       "quicParams.jc",
			`{"quicParams":{"ip":"dns","ib":"firefox"}}`:                    "quicParams.ib",
		} {
			if out := s.call(422, "POST", "/warp", body); out["field"] != field {
				t.Errorf("%s: %v", body, out)
			}
		}
		s.call(404, "POST", "/warp", `{"folder":"Nope"}`)
		if cf.count() != n || !bytes.Equal(raw, file(t, s.f.path)) {
			t.Error("a refused call registered or changed the state")
		}

		// Бесплатная регистрация, затем лицензия: сохранённая без неё не годится.
		free := s.call(201, "POST", "/warp", `{"endpoint":"162.159.192.5:500","preset":"Masquerade as DNS","quicParams":{"sni":"example.com"}}`)
		if free["warp_plus"] != false || free["endpoint"] != "162.159.192.5:500" {
			t.Errorf("free: %v", free)
		}
		plus := s.call(201, "POST", "/warp", `{"licenseKey":"`+goodLicense+`","folder":"Work"}`)
		if plus["warp_plus"] != true || plus["warning"] != nil || plus["saved_account"] != false || cf.count() != n+2 {
			t.Errorf("license: %v, %d registrations", plus, cf.count()-n)
		}
		if out := s.call(201, "POST", "/warp", `{"licenseKey":"BAD"}`); out["warp_plus"] != false || out["warning"] == nil {
			t.Errorf("bad license: %v", out)
		}
		if wg := load(t, s.f.path).WarpAccounts.WG; wg.License != goodLicense || !wg.WarpPlus {
			t.Errorf("a refused license replaced the saved WARP+ registration: %+v", wg)
		}
		masque := s.call(201, "POST", "/warp", `{"transport":"masque","vhttp":"h2","sni":"example.org"}`)
		timed := s.call(201, "POST", "/warp", `{"transport":"masque","idle_timeout":"7m","keep_alive_period":"15s"}`)
		off := s.call(201, "POST", "/warp", `{"transport":"masque","vhttp":"h3","idle_timeout":"0s","keep_alive_period":"-1s"}`)
		// Без обфускации адрес один, и второй такой же сервер — повтор.
		s.call(201, "POST", "/warp", `{"obfuscate":false}`)
		s.call(409, "POST", "/warp", `{"obfuscate":false}`)

		st := load(t, s.f.path)
		if len(st.Sources[0].Nodes) != 1 || st.Sources[0].Nodes[0].Tag != plus["server"].(map[string]any)["tag"] {
			t.Errorf("the server is not in its folder: %+v", st.Sources[0].Nodes)
		}
		cfg := built(t, s.f.path)
		tag := func(out map[string]any) string { return fmt.Sprint(out["server"].(map[string]any)["tag"]) }
		if text, _ := json.Marshal(cfg[tag(free)]); !strings.Contains(string(text), "162.159.192.5") || !strings.Contains(string(text), "example.com") || !strings.Contains(string(text), `"dns"`) {
			t.Errorf("config of the free server: %s", text)
		}
		if text, _ := json.Marshal(cfg[tag(masque)]); !strings.Contains(string(text), `"h2"`) || !strings.Contains(string(text), "example.org") {
			t.Errorf("config of the MASQUE server: %s", text)
		}
		if o := cfg[tag(masque)]; o["idle_timeout"] != "5m" || o["keep_alive_period"] != "30s" {
			t.Errorf("default timeouts: %v", o)
		}
		if o := cfg[tag(timed)]; o["idle_timeout"] != "7m" || o["keep_alive_period"] != "15s" {
			t.Errorf("own timeouts: %v", o)
		}
		if o := cfg[tag(off)]; o["idle_timeout"] != "0s" || o["keep_alive_period"] != "-1s" {
			t.Errorf("timeouts switched off: %v", o)
		}
		if cfg[tag(plus)] == nil {
			t.Errorf("no %q in the config", tag(plus))
		}
		// Ядру 1.15 те же серверы уходят в его форме; срок сна там общий.
		var raised struct {
			Endpoints []map[string]any `json:"endpoints"`
			LX        map[string]any   `json:"lx"`
		}
		if err := json.Unmarshal(config.GateConfigJSONForCore(builtJSON, "1.15.0-lx.1-rc.13"), &raised); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, e := range raised.Endpoints {
			if e["tag"] == tag(timed) {
				found = e["type"] == "masque-client" && e["keep_alive_period"] == "15s"
			}
		}
		if !found {
			t.Errorf("core 1.15: no %q with its keep-alive", tag(timed))
		}
		t.Logf("core 1.15: lx = %v", raised.LX)
	})

	t.Run("one at a time and stop", func(t *testing.T) {
		s := newStand(t)
		started := make(chan struct{}, 2)
		s.probe = func(ctx context.Context, _ string) (time.Duration, error) {
			started <- struct{}{}
			<-ctx.Done()
			return 0, ctx.Err()
		}
		if out := s.call(202, "POST", "/warp/quick?wait=0", ""); out["running"] != true || out["outcome"] != nil {
			t.Errorf("start: %v", out)
		}
		<-started
		<-started
		for _, path := range []string{"/warp/quick", "/warp", "/remote/machines/m1/warp/quick"} {
			if out := s.call(409, "POST", path, ""); out["running"] != true {
				t.Errorf("%s: %v", path, out)
			}
		}
		if out := s.call(200, "POST", "/warp/quick/stop", ""); out["outcome"] != "stopped" || out["already_stopped"] != false {
			t.Errorf("stop: %v", out)
		}
		if out := s.call(200, "POST", "/warp/quick/stop", ""); out["already_stopped"] != true {
			t.Errorf("second stop: %v", out)
		}
		if st := load(t, s.f.path); len(st.Sources) != 1 || st.WarpAccounts == nil {
			t.Errorf("after the stop: %+v", st)
		}
		s.probe = secondAWG()
		s.call(200, "POST", "/warp/quick", "")
	})
}
