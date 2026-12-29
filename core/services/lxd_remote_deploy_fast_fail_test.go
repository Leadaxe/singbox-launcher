package services

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// Ядро машины могли откатить или обновить после сборки конфига: Deploy всегда
// спрашивает версию заново и пишет форму этого ядра; без подтверждения ключи мгновенного отказа не отправляет, а
// собранный файл после отправки совпадает с тем, что на машине. Порог в тесте
// условный — настоящий впишут после выпуска ядра.
func TestDeployAsksCoreVersionForFastFailKeys(t *testing.T) {
	prevMin, prevPre := nodeflow.FastFailMinCore, PreDeployFunc
	defer func() { nodeflow.FastFailMinCore, PreDeployFunc = prevMin, prevPre }()
	nodeflow.FastFailMinCore = map[string]string{"1.14": "1.14.99-lx.90"}
	PreDeployFunc = nil

	const (
		withKeys = `{"lx":{"fast_fail":true},"route":{"rules":[{"action":"sniff","tcp_lookahead":{"ip_version":[6]}}]}}`
		plain    = `{ "route": {"rules": [{"action":"sniff"}]} }`
		// Конфиг роутера на 1.14, с пробелами и порядком ключей сборки.
		router = `{
  "lx": {"wg": {"buffers": {"read_datagram_count": 8}, "connected_socket": true}, "sniff_guard": {"tls": {"method": "record_fragment"}}},
  "inbounds": [{"type": "tun", "tag": "tun-in", "stack": "gvisor"}],
  "outbounds": [
    {"type": "masque", "tag": "w", "server": "162.159.198.2", "server_port": 443, "private_key": "cA==", "public_key": "cA==", "ip": "172.16.0.2/32"},
    {"type": "selector", "tag": "vpn", "outbounds": ["w", "wg"]}
  ],
  "endpoints": [{"type": "wireguard", "tag": "wg", "address": ["10.0.0.2/32"], "private_key": "cA==", "peers": [{"address": "198.51.100.1", "port": 51820, "public_key": "cA==", "allowed_ips": ["0.0.0.0/0", "::/0"]}]}],
  "route": {"final": "vpn", "rule_set": [{"tag": "a", "type": "remote", "format": "binary", "url": "https://example.com/a.srs", "download_detour": "vpn"}], "rules": [{"action": "sniff"}]}
}`
		oldWARP = `{"outbounds":[{"type":"masque","tag":"w","server":"162.159.198.2","server_port":443,"private_key":"cA==","public_key":"cA==","ip":"172.16.0.2/32"}],"endpoints":[]}`
	)
	for _, c := range []struct {
		name, config, version string // version "" — машина паспорт не отдаёт
		applyCode             int
		wantKeys, wantAsked   bool
	}{
		{"core knows the keys", withKeys, "1.14.99-lx.90", 200, true, true},
		{"core rolled back", withKeys, "1.14.9-lx.56", 200, false, true},
		{"no passport", withKeys, "", 200, false, true},
		{"apply refused", withKeys, "", 422, false, true},
		{"no keys in the config", plain, "", 200, false, true},
		{"core updated by hand", oldWARP, "1.15.0-lx.1-rc.12", 200, false, true},
		{"router on 1.14", router, "1.14.11-lx.61", 200, false, true},
		{"router on an older 1.14", router, "1.14.10-lx.60", 200, false, true},
		{"router does not answer about its version", router, "", 200, false, true},
		{"version of the router is not readable", router, "unknown", 200, false, true},
		{"core stays old", oldWARP, "1.14.9-lx.56", 200, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var sent []byte
			asked := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch req.URL.Path {
				case "/admin/info":
					asked = true
					if c.version == "" {
						http.NotFound(w, req)
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]string{"version": c.version})
				case "/admin/apply":
					sent, _ = io.ReadAll(req.Body)
					w.WriteHeader(c.applyCode)
					_, _ = w.Write([]byte(`{}`))
				default:
					http.NotFound(w, req)
				}
			}))
			defer srv.Close()

			data := paths.DataDir(t.TempDir())
			r := NewRemoteRegistry(data)
			path := platform.GetRemoteConfigPathFor(data, "m1")
			entry, _ := json.Marshal([]RemoteDaemon{{ID: "m1", Name: "m1", Addr: strings.TrimPrefix(srv.URL, "http://"),
				Passport: &RemotePassport{Version: "1.14.99-lx.90"}}})
			for p, body := range map[string][]byte{r.path(): entry, path: []byte(c.config)} {
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, body, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			var steps []string
			WatchDeploys(func(_ string, p *DeployProgress) {
				if p == nil {
					steps = append(steps, "end")
					return
				}
				steps = append(steps, string(p.Stage))
			})
			defer WatchDeploys(nil)
			_, err := r.Deploy("m1", nil)
			// The wheel in the row stops after a failure too.
			if got := strings.Join(steps, " "); got != "rule_sets apply end" {
				t.Errorf("steps of the deploy: %q", got)
			}
			if (err == nil) != (c.applyCode == 200) {
				t.Fatalf("deploy error: %v", err)
			}
			if asked != c.wantAsked {
				t.Errorf("machine asked for its version: %v", asked)
			}
			for _, key := range []string{`"fast_fail"`, `"tcp_lookahead"`} {
				if bytes.Contains(sent, []byte(key)) != c.wantKeys {
					t.Errorf("%s in the sent config: %s", key, sent)
				}
			}
			if c.config == router && string(sent) != router {
				t.Errorf("the config of a router on 1.14 changed: %s", sent)
			}
			if c.config == oldWARP {
				if got, want := bytes.Contains(sent, []byte(`"masque-client"`)), strings.HasPrefix(c.version, "1.15"); got != want {
					t.Errorf("core %s: new form of WARP = %v: %s", c.version, got, sent)
				}
			}
			want := sent
			if err != nil {
				want = []byte(c.config) // отказ: собранный файл прежний
			}
			if onDisk, _ := os.ReadFile(path); !bytes.Equal(onDisk, want) {
				t.Errorf("built file %s, want %s", onDisk, want)
			}
		})
	}
}

// Соединения с машиной нет — ошибка отправки сразу, без второго ожидания на
// apply. Сервер, который принимает TCP и молчит, — так недоступная машина
// выглядит при включённом TUN: у сопряжённой соединение есть только после TLS.
func TestDeployUnreachableMachineFailsOnce(t *testing.T) {
	prevPre, prevTimeout := PreDeployFunc, deployInfoTimeout
	defer func() { PreDeployFunc, deployInfoTimeout = prevPre, prevTimeout }()
	PreDeployFunc, deployInfoTimeout = nil, 300*time.Millisecond

	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()

	data := paths.DataDir(t.TempDir())
	r := NewRemoteRegistry(data)
	entry, _ := json.Marshal([]RemoteDaemon{{ID: "m1", Name: "m1", Addr: silent.Addr().String(), ServerFingerprint: strings.Repeat("ab", 32)}})
	if err := os.MkdirAll(filepath.Dir(r.path()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.path(), entry, 0o600); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	_, err = r.Deploy("m1", []byte(`{"route":{}}`))
	if err == nil || !strings.HasPrefix(err.Error(), "remote apply: ") || strings.Contains(err.Error(), "/admin/apply") {
		t.Fatalf("deploy error: %v", err)
	}
	if spent := time.Since(started); spent > 10*time.Second {
		t.Fatalf("the unreachable machine took %s", spent)
	}
}
