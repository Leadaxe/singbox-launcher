package core

// warp_probe.go — проверка WARP-кандидата быстрого старта (SPEC 191) при
// выключенном VPN: временное ядро без TUN и без входящих, только узел
// кандидата и Clash API на свободном порту loopback; URL-тест через Clash API
// (`/proxies/{tag}/delay`), затем ядро гасится, каталог удаляется.
//
// Почему отдельный процесс, а не `sing-box tools fetch`: tools поднимает ядро
// через PreStart, а endpoint'ы (WireGuard/AWG, MASQUE) в PreStart только
// инициализируются, но не стартуют — проба через них не пройдёт.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"singbox-launcher/api"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// warpProbeDelayTimeout — бюджет одного URL-теста кандидата.
const warpProbeDelayTimeout = 6 * time.Second

// ErrVPNRunning — проверка требует выключенного VPN: иначе трафик пробы
// уйдёт в туннель работающего ядра.
var ErrVPNRunning = errors.New("turn off the VPN to check WARP servers")

// ProbeWARPCandidate проверяет узел по ссылке временным ядром и возвращает
// задержку URL-теста.
func (ac *AppController) ProbeWARPCandidate(ctx context.Context, uri string) (time.Duration, error) {
	if ac == nil || ac.FileService == nil || ac.FileService.SingboxPath == "" {
		return 0, errors.New("core binary is not available")
	}
	if ac.RunningState != nil && ac.RunningState.IsRunning() {
		return 0, ErrVPNRunning
	}
	node, err := subscription.ParseNode(uri, nil)
	if err != nil || node == nil {
		return 0, fmt.Errorf("candidate link: %v", err)
	}
	body, err := config.GenerateNodeJSONBare(node)
	if err != nil {
		return 0, fmt.Errorf("candidate node: %w", err)
	}
	var nodeObj map[string]interface{}
	if err := json.Unmarshal([]byte(body), &nodeObj); err != nil {
		return 0, fmt.Errorf("candidate node: %w", err)
	}
	tag := "warp-probe"
	nodeObj["tag"] = tag
	section := "outbounds"
	if config.IsEndpointScheme(node.Scheme) {
		section = "endpoints"
	}

	port, err := freeLoopbackPort()
	if err != nil {
		return 0, err
	}
	secret := randomHex(16)
	cfg := map[string]interface{}{
		"log": map[string]interface{}{"level": "warn"},
		"experimental": map[string]interface{}{
			"clash_api": map[string]interface{}{
				"external_controller": "127.0.0.1:" + strconv.Itoa(port),
				"secret":              secret,
			},
		},
	}
	if section == "endpoints" {
		cfg["endpoints"] = []interface{}{nodeObj}
		cfg["outbounds"] = []interface{}{map[string]interface{}{"type": "direct", "tag": "direct"}}
	} else {
		cfg["outbounds"] = []interface{}{nodeObj, map[string]interface{}{"type": "direct", "tag": "direct"}}
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return 0, err
	}

	dir, err := os.MkdirTemp("", "lx-warp-probe-")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		return 0, err
	}

	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(pctx, ac.FileService.SingboxPath, "run", "-c", cfgPath, "-D", dir, "--disable-color")
	platform.PrepareCommand(cmd)
	var stderr bytes.Buffer
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("start core: %w", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	defer func() {
		cancel()
		<-exited
	}()

	base := "http://127.0.0.1:" + strconv.Itoa(port)
	client := &http.Client{Timeout: warpProbeDelayTimeout + 3*time.Second}
	if err := waitClashAPI(pctx, client, base, secret, exited, &stderr); err != nil {
		return 0, err
	}

	q := url.Values{}
	q.Set("url", api.GetPingTestURL())
	q.Set("timeout", strconv.Itoa(int(warpProbeDelayTimeout/time.Millisecond)))
	req, _ := http.NewRequestWithContext(pctx, http.MethodGet, base+"/proxies/"+url.PathEscape(tag)+"/delay?"+q.Encode(), nil)
	req.Header.Set("Authorization", "Bearer "+secret)
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("delay request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Delay   int    `json:"delay"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
	if resp.StatusCode != http.StatusOK || out.Delay <= 0 {
		msg := strings.TrimSpace(out.Message)
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return 0, errors.New(msg)
	}
	return time.Duration(out.Delay) * time.Millisecond, nil
}

// waitClashAPI ждёт, пока временное ядро поднимет Clash API; ядро, вышедшее
// раньше, возвращает свой stderr как причину.
func waitClashAPI(ctx context.Context, client *http.Client, base, secret string, exited <-chan error, stderr *bytes.Buffer) error {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-exited:
			msg := strings.TrimSpace(lastLine(stderr.String()))
			debuglog.WarnLog("warp probe: core exited: %v: %s", err, msg)
			if msg == "" && err != nil {
				msg = err.Error()
			}
			return fmt.Errorf("core refused the node: %s", msg)
		case <-time.After(100 * time.Millisecond):
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/version", nil)
		req.Header.Set("Authorization", "Bearer "+secret)
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
	}
	return errors.New("core did not start in time")
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		return s[i+1:]
	}
	return s
}

func freeLoopbackPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
