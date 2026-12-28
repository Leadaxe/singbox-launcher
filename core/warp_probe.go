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
	"sync"
	"time"

	"singbox-launcher/api"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/warp"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// warpProbeDelayTimeout — бюджет одного URL-теста кандидата.
const warpProbeDelayTimeout = 6 * time.Second

// warpProbePIDs — PID временных ядер пробы: детект «уже запущенного
// sing-box» их не считает.
var warpProbePIDs sync.Map

func isWARPProbePID(pid int) bool {
	_, ok := warpProbePIDs.Load(pid)
	return ok
}

// ErrVPNRunning — проверка требует выключенного VPN: иначе трафик пробы
// уйдёт в туннель работающего ядра.
var ErrVPNRunning = errors.New("turn off the VPN to check WARP servers")

// ProbeWARPCandidate проверяет узел по ссылке временным ядром и возвращает
// задержку URL-теста.
func (ac *AppController) ProbeWARPCandidate(ctx context.Context, uri string) (time.Duration, error) {
	if ac == nil || ac.FileService == nil || ac.FileService.SingboxPath == "" {
		return 0, warp.NotStarted(errors.New("core binary is not available"))
	}
	if ac.RunningState != nil && ac.RunningState.IsRunning() {
		return 0, ErrVPNRunning
	}
	port, err := freeLoopbackPort()
	if err != nil {
		return 0, warp.NotStarted(err)
	}
	secret := randomHex(16)
	tag := "warp-probe"
	raw, err := BuildWARPProbeConfig(uri, tag, port, secret, ac.coreVersionForBuildGate())
	if err != nil {
		return 0, warp.NotStarted(err)
	}

	dir, err := os.MkdirTemp("", "lx-warp-probe-")
	if err != nil {
		return 0, warp.NotStarted(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		return 0, warp.NotStarted(err)
	}

	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Глобальные флаги ДО подкоманды: командная строка не содержит
	// «sing-box run», и детект чужого ядра на macOS (pgrep -f по шаблону
	// privileged pkill) пробу не видит и не гасит. На Windows/Linux детект по
	// имени процесса — там PID пробы исключается явно (isWARPProbePID).
	cmd := exec.CommandContext(pctx, ac.FileService.SingboxPath, "-c", cfgPath, "-D", dir, "--disable-color", "run")
	platform.PrepareCommand(cmd)
	var stderr bytes.Buffer
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return 0, warp.NotStarted(fmt.Errorf("start core: %w", err))
	}
	pid := cmd.Process.Pid
	warpProbePIDs.Store(pid, true)
	// Канал закрывается, а не отдаёт одно значение: выхода ждут и waitClashAPI, и
	// defer ниже, и второй ждал бы вечно, если ядро вышло само.
	exited := make(chan struct{})
	var exitErr error
	go func() {
		exitErr = cmd.Wait()
		warpProbePIDs.Delete(pid)
		close(exited)
	}()
	defer func() {
		cancel()
		<-exited
	}()

	base := "http://127.0.0.1:" + strconv.Itoa(port)
	client := &http.Client{Timeout: warpProbeDelayTimeout + 3*time.Second}
	if err := waitClashAPI(pctx, client, base, secret, exited, &exitErr, &stderr); err != nil {
		if pctx.Err() == nil {
			err = warp.NotStarted(err)
		}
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

// BuildWARPProbeConfig — конфиг временного ядра пробы: узел по ссылке под
// тегом tag, direct и Clash API на 127.0.0.1:port с секретом. Без входящих и
// без TUN. Узел пишется в форме, которую знает ядро coreVersion. Туннель новой
// формы поднимается по запросу и запрос его ждёт: проба спрашивает задержку сразу
// после старта ядра.
func BuildWARPProbeConfig(uri, tag string, port int, secret, coreVersion string) ([]byte, error) {
	node, err := subscription.ParseNode(uri, nil)
	if err != nil || node == nil {
		// Ссылка несёт приватный ключ — в ошибку она не попадает.
		return nil, errors.New("candidate link did not parse")
	}
	body, err := config.GenerateNodeJSONBare(node)
	if err != nil {
		return nil, fmt.Errorf("candidate node: %w", err)
	}
	var nodeObj map[string]interface{}
	if err := json.Unmarshal([]byte(body), &nodeObj); err != nil {
		return nil, fmt.Errorf("candidate node: %w", err)
	}
	nodeObj["tag"] = tag
	direct := map[string]interface{}{"type": "direct", "tag": "direct"}
	cfg := map[string]interface{}{
		"log": map[string]interface{}{"level": "warn"},
		"experimental": map[string]interface{}{
			"clash_api": map[string]interface{}{
				"external_controller": "127.0.0.1:" + strconv.Itoa(port),
				"secret":              secret,
			},
		},
	}
	rawNode, err := json.Marshal(nodeObj)
	if err != nil {
		return nil, fmt.Errorf("candidate node: %w", err)
	}
	_, moved, dropped, _ := nodeflow.PromoteNodes(map[string]json.RawMessage{}, []json.RawMessage{rawNode}, nil, coreVersion)
	if len(dropped) > 0 {
		return nil, fmt.Errorf("candidate node: %s", dropped[0].Reason)
	}
	if len(moved) > 0 {
		nodeObj = nil
		if err := json.Unmarshal(moved[0], &nodeObj); err != nil {
			return nil, fmt.Errorf("candidate node: %w", err)
		}
		nodeObj["on_demand"] = true
	}
	if len(moved) > 0 || config.IsEndpointScheme(node.Scheme) {
		cfg["endpoints"] = []interface{}{nodeObj}
		cfg["outbounds"] = []interface{}{direct}
		// Since 1.15.0-lx.1-rc.16 an on_demand node works only while the routing
		// leads to it; the delay check alone does not wake it.
		cfg["route"] = map[string]interface{}{"final": tag}
	} else {
		cfg["outbounds"] = []interface{}{nodeObj, direct}
	}
	return json.MarshalIndent(cfg, "", "  ")
}

// waitClashAPI ждёт, пока временное ядро поднимет Clash API; ядро, вышедшее
// раньше, возвращает свой stderr как причину.
func waitClashAPI(ctx context.Context, client *http.Client, base, secret string, exited <-chan struct{}, exitErr *error, stderr *bytes.Buffer) error {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-exited:
			err := *exitErr
			msg := strings.TrimSpace(lastLine(stderr.String()))
			debuglog.WarnLog("warp probe: core exited: %v: %s", err, msg)
			if msg == "" && err != nil {
				msg = err.Error()
			}
			return fmt.Errorf("core exited: %s", msg)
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
