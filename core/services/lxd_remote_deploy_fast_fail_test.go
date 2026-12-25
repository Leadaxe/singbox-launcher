package services

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
		oldWARP  = `{"outbounds":[{"type":"masque","tag":"w","server":"162.159.198.2","server_port":443,"private_key":"cA==","public_key":"cA==","ip":"172.16.0.2/32"}],"endpoints":[]}`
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

			_, err := r.Deploy("m1", nil)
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
