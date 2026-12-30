package dialogs

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
	"singbox-launcher/core/warp"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

const fakeCoreEnv = "WARP_TEST_FAKE_CORE"

// Пробу окно ведёт настоящим кодом, ядро — этот же тестовый файл, запущенный с
// fakeCoreEnv: second — у WireGuard молчит первый адрес, silent — молчат все,
// hang — ответа нет, пока ядро не погасят.
func init() {
	mode := os.Getenv(fakeCoreEnv)
	if mode == "" {
		return
	}
	cfgPath := ""
	for i, a := range os.Args {
		if a == "version" {
			fmt.Println("sing-box version 1.14.10-lx.60")
			os.Exit(0)
		}
		if a == "-c" {
			cfgPath = os.Args[i+1]
		}
	}
	if cfgPath == "" {
		return
	}
	raw, _ := os.ReadFile(cfgPath)
	var cfg struct {
		Experimental struct {
			Clash struct {
				Addr string `json:"external_controller"`
			} `json:"clash_api"`
		} `json:"experimental"`
	}
	_ = json.Unmarshal(raw, &cfg)
	_ = http.ListenAndServe(cfg.Experimental.Clash.Addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			return
		}
		if mode == "hang" {
			time.Sleep(time.Hour)
		}
		if mode == "silent" || strings.Contains(string(raw), "162.159.192.1\"") {
			w.WriteHeader(http.StatusGatewayTimeout)
			_, _ = w.Write([]byte(`{"message":"Timeout"}`))
			return
		}
		_, _ = w.Write([]byte(`{"delay":42}`))
	}))
	os.Exit(1)
}

// TestWarpAutoTabRun — вкладка Auto от нажатия до итога: строки шагов, что
// отдано папке, что осталось в черновике и что предлагает повтор.
func TestWarpAutoTabRun(t *testing.T) {
	test.NewTempApp(t)
	registrations, refuse := 0, false
	cloud := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuse {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		key := ""
		if r.Method == http.MethodPost {
			registrations++
			_, key, _ = warp.GenerateKeypair()
		} else {
			_, key, _ = warp.GenerateECDSAKeypair()
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "dev", "token": "tok", "config": map[string]any{
			"interface": map[string]any{"addresses": map[string]any{"v4": "172.16.0.2"}},
			"peers":     []any{map[string]any{"public_key": key}},
		}})
	}))
	defer cloud.Close()
	hosts, transport := warp.APIHosts, http.DefaultTransport
	roots := x509.NewCertPool()
	roots.AddCert(cloud.Certificate())
	warp.APIHosts = []string{cloud.URL}
	http.DefaultTransport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
	defer func() { warp.APIHosts, http.DefaultTransport = hosts, transport }()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var added [][]string
	newTab := func() (*warpQuickStartTab, *wizardmodels.WizardModel) {
		added = nil
		m := &wizardmodels.WizardModel{}
		p := wizardpresentation.NewWizardPresenter(m, &wizardpresentation.GUIState{}, nil)
		tab := newWarpQuickStartTab(p, func(folder string, nodes []warp.QuickNode) (string, []string, error) {
			call, tags := []string{folder}, []string{}
			for _, n := range nodes {
				call, tags = append(call, n.URI), append(tags, n.Name)
			}
			added = append(added, call)
			return "F", tags, nil
		}, nil, nil)
		tab.ac = &core.AppController{FileService: &services.FileService{SingboxPath: exe}}
		return tab, m
	}
	both := map[warp.Transport]bool{warp.TransportAWG: true, warp.TransportMasque: true}
	wait := func(tab *warpQuickStartTab) {
		t.Helper()
		for end := time.Now().Add(90 * time.Second); tab.isRunning() || !tab.okBtn.Visible(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the run did not finish")
			}
		}
	}
	// screen — всё, что видно на вкладке.
	screen := func(tab *warpQuickStartTab) string {
		var out []string
		for _, r := range []*warpStepRow{tab.regWG, tab.regMasque, tab.testing, tab.gateways, tab.adding} {
			line := r.icon.Resource.Name()
			if r.spin.Visible() {
				line = "spin"
			}
			line += strings.TrimPrefix(r.title.Text, r.name)
			if r.detail.Visible() {
				line += " " + r.detail.Text
			}
			out = append(out, line)
		}
		if tab.awgLine.Visible() {
			out = append(out, tab.awgLine.Text)
		}
		if tab.masqueLine.Visible() {
			out = append(out, tab.masqueLine.Text)
		}
		if tab.nat64Line.Visible() {
			out = append(out, tab.nat64Line.Text)
		}
		out = append(out, tab.result.Text)
		if tab.hint.Visible() {
			out = append(out, tab.hint.Text)
		}
		if tab.retryBtn.Visible() {
			out = append(out, "["+tab.retryBtn.Text+"]")
		}
		return strings.ReplaceAll(strings.Join(out, "\n"), strings.TrimPrefix(cloud.URL, "https://"), "HOST")
	}
	expect := func(what string, tab *warpQuickStartTab, want ...string) {
		t.Helper()
		if got := screen(tab); got != strings.Join(want, "\n") {
			t.Errorf("%s:\n%s\nwant:\n%s", what, got, strings.Join(want, "\n"))
		}
	}
	const done, failed, skipped = "foreground_check.svg", "foreground_error.svg", "foreground_content-remove.svg"

	t.Setenv(fakeCoreEnv, "second")
	tab, m := newTab()
	tab.run(both)
	wait(tab)
	expect("second address", tab, done, done, done, done, done,
		"AWG: #2 answered (42 ms), #1 silent", "MASQUE: #1 answered (42 ms)",
		"WARP NAT64 not added: no WARP server works on this network", "WARP MASQUE + NAT64 not added: no WARP server works on this network",
		"WARP MASQUE (NAT64) not added: no WARP server works on this network", "Ready", "Save the configuration to use the new servers.")
	if len(added) != 1 || len(added[0]) != 3 || added[0][0] != "" || !strings.HasPrefix(added[0][1], "wireguard://") || !strings.HasPrefix(added[0][2], "masque://") {
		t.Errorf("added: %q", added)
	}
	if m.WarpAccounts == nil || m.WarpAccounts.WG == nil || m.WarpAccounts.Masque == nil || registrations != 2 {
		t.Errorf("accounts: %+v, %d registrations", m.WarpAccounts, registrations)
	}
	tab.run(map[warp.Transport]bool{warp.TransportMasque: true})
	wait(tab)
	if len(added) != 2 || added[1][0] != "F" || registrations != 2 || !strings.HasPrefix(screen(tab), skipped+"\n"+done+" (saved account)") {
		t.Errorf("repeat: %q, %d registrations\n%s", added, registrations, screen(tab))
	}

	t.Setenv(fakeCoreEnv, "silent")
	tab, m = newTab()
	tab.run(both)
	wait(tab)
	expect("silent", tab, done, done, done, skipped, skipped,
		"AWG: none of 15 answered", "MASQUE: none of 15 answered", "Not ready: no working WARP server on this network",
		"Try another network, or add your own servers.", "[Try again]")
	if len(added) != 0 || m.WarpAccounts == nil {
		t.Errorf("silent: added %q, accounts %+v", added, m.WarpAccounts)
	}

	t.Setenv(fakeCoreEnv, "hang")
	tab, _ = newTab()
	tab.run(both)
	time.Sleep(time.Second)
	tab.stop(false)
	wait(tab)
	if s := screen(tab); len(added) != 0 || !strings.Contains(s, "\nStopped\n[Try again]") {
		t.Errorf("stopped: added %q\n%s", added, s)
	}

	refuse = true
	tab, m = newTab()
	tab.run(both)
	wait(tab)
	expect("refused", tab, failed+" HOST — HTTP: HTTP 403", failed+" HOST — HTTP: HTTP 403", skipped, skipped, skipped,
		"Not ready: couldn't register with Cloudflare", "[Try again]")
	if m.WarpAccounts != nil {
		t.Errorf("refused: %+v", m.WarpAccounts)
	}
}

// TestWarpManualLicenseAndTimeouts — введённое вручную доходит до узла: лицензия
// при сохранённой регистрации, отказ в лицензии назван в сообщении, а прежняя
// WARP+ остаётся; таймауты MASQUE.
func TestWarpManualLicenseAndTimeouts(t *testing.T) {
	test.NewTempApp(t)
	registrations := 0
	cloud := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.HasSuffix(r.URL.Path, "/account") {
			if body["license"] != "GOOD" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"account_type":"limited"}`))
			return
		}
		key := ""
		if r.Method == http.MethodPost {
			registrations++
			_, key, _ = warp.GenerateKeypair()
		} else {
			_, key, _ = warp.GenerateECDSAKeypair()
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "dev", "token": "tok", "config": map[string]any{
			"interface": map[string]any{"addresses": map[string]any{"v4": "172.16.0.2"}},
			"peers":     []any{map[string]any{"public_key": key}},
		}})
	}))
	defer cloud.Close()
	hosts, transport := warp.APIHosts, http.DefaultTransport
	roots := x509.NewCertPool()
	roots.AddCert(cloud.Certificate())
	warp.APIHosts = []string{cloud.URL}
	http.DefaultTransport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
	defer func() { warp.APIHosts, http.DefaultTransport = hosts, transport }()

	m := &wizardmodels.WizardModel{}
	p := wizardpresentation.NewWizardPresenter(m, &wizardpresentation.GUIState{}, nil)
	// get — сообщение окна и ссылка узла.
	get := func(run func(win fyne.Window, onURI func(string))) (message, uri string) {
		t.Helper()
		win := test.NewTempWindow(t, widget.NewLabel(""))
		got := make(chan string, 1)
		run(win, func(uri string) { got <- uri })
		select {
		case uri = <-got:
		case <-time.After(20 * time.Second):
			t.Fatal("no server")
		}
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			top := win.Canvas().Overlays().Top()
			if top == nil {
				continue
			}
			message = ""
			for _, o := range test.LaidOutObjects(top) {
				if l, ok := o.(*widget.Label); ok {
					message += l.Text + "\n"
				}
			}
			if strings.Contains(message, "WARP added") {
				return message, uri
			}
		}
		t.Fatalf("no message, on screen: %q", message)
		return "", ""
	}
	wireguard := func(license string) string {
		t.Helper()
		text, _ := get(func(win fyne.Window, onURI func(string)) {
			runWarpRegistration(win, p, onURI, warpRegParams{obfuscate: true, randomEndpoint: true, quic: warp.ManualQuicParams(), license: license}, false)
		})
		return text
	}
	const refused = "Cloudflare did not accept the license key"
	wireguard("")
	if text := wireguard("GOOD"); registrations != 2 || !m.WarpAccounts.WG.WarpPlus || strings.Contains(text, refused) {
		t.Errorf("license over a saved registration: %d registrations, %+v, %q", registrations, m.WarpAccounts.WG, text)
	}
	if text := wireguard("BAD"); !strings.Contains(text, refused) || m.WarpAccounts.WG.License != "GOOD" {
		t.Errorf("refused license: %q, saved %+v", text, m.WarpAccounts.WG)
	}

	for _, tc := range []struct{ idle, keep, want string }{
		{"", "", "idle_timeout=5m&keep_alive=30s"},
		{"7", "15", "idle_timeout=7m&keep_alive=15s"},
		{"0", "0", "idle_timeout=0m&keep_alive=-1s"},
	} {
		idle, keep, err := warp.MasqueTimeouts(tc.idle, tc.keep)
		if err != nil {
			t.Fatal(err)
		}
		if _, uri := get(func(win fyne.Window, onURI func(string)) {
			runMasqueRegistration(win, p, onURI, warp.MasqueOptions{VHTTP: "auto", IdleTimeout: idle, KeepAlive: keep}, false)
		}); !strings.Contains(uri, tc.want) {
			t.Errorf("%q, %q: %s", tc.idle, tc.keep, uri)
		}
	}
	if _, _, err := warp.MasqueTimeouts("5m", ""); err == nil {
		t.Error("not a number was accepted")
	}
}
