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
	const tag = "warp-probe"
	core, err := ac.startWARPProbe(ctx, func(port int, secret, version string) ([]byte, error) {
		return BuildWARPProbeConfig(uri, tag, port, secret, version)
	})
	if err != nil {
		return 0, err
	}
	defer core.stop()
	q := url.Values{}
	q.Set("url", api.GetPingTestURL())
	q.Set("timeout", strconv.Itoa(int(warpProbeDelayTimeout/time.Millisecond)))
	req, _ := http.NewRequestWithContext(core.ctx, http.MethodGet, core.base+"/proxies/"+url.PathEscape(tag)+"/delay?"+q.Encode(), nil)
	req.Header.Set("Authorization", "Bearer "+core.secret)
	resp, err := core.client.Do(req)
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

const (
	// warpTraceURL — без DNS: адрес в сертификате сайта есть.
	warpTraceURL = "https://1.1.1.1/cdn-cgi/trace"
	// warpTraceTimeout — серверу за шлюзом нужно открыть два-три туннеля подряд.
	warpTraceTimeout = 12 * time.Second
)

// TraceWARP спрашивает страну и узел Cloudflare на выходе узлов targets, которые идут
// друг через друга: одно временное ядро на всю цепочку, у каждого targets свой вход на
// loopback с паролем.
func (ac *AppController) TraceWARP(ctx context.Context, nodes []warp.TraceNode, targets []int) (map[int]warp.Trace, error) {
	inbounds := make([]warpTraceInbound, len(targets))
	for i, at := range targets {
		port, err := freeLoopbackPort()
		if err != nil {
			return nil, warp.NotStarted(err)
		}
		inbounds[i] = warpTraceInbound{node: at, port: port, password: randomHex(16)}
	}
	core, err := ac.startWARPProbe(ctx, func(port int, secret, version string) ([]byte, error) {
		return BuildWARPTraceConfig(nodes, inbounds, port, secret, version)
	})
	if err != nil {
		return nil, err
	}
	defer core.stop()
	answers := make([]warp.Trace, len(inbounds))
	var wg sync.WaitGroup
	for i := range inbounds {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			answers[i] = traceThrough(core.ctx, inbounds[i])
		}(i)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := map[int]warp.Trace{}
	for i, at := range targets {
		out[at] = answers[i]
	}
	return out, nil
}

// NoWARPHandshake — ядро этого компьютера не умеет открывать WARP через другой сервер
// (handshake_detour): проверить и использовать такой сервер нечем.
func (ac *AppController) NoWARPHandshake() bool {
	return !config.HandshakeKnownToCore(ac.coreVersionForBuildGate())
}

// WARPHandshakeOverUDP — то же ядро открывает его и по UDP того сервера.
func (ac *AppController) WARPHandshakeOverUDP() bool {
	return config.HandshakeOverUDP(ac.coreVersionForBuildGate(), config.HandshakeAuto)
}

func traceThrough(ctx context.Context, in warpTraceInbound) warp.Trace {
	proxy := &url.URL{Scheme: "http", User: url.UserPassword(warpTraceUser, in.password), Host: "127.0.0.1:" + strconv.Itoa(in.port)}
	tr := &http.Transport{Proxy: http.ProxyURL(proxy)}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: warpTraceTimeout}
	ask := func() (string, time.Duration, error) {
		start := time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, warpTraceURL, nil)
		if err != nil {
			return "", 0, err
		}
		resp, err := client.Do(req)
		if err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				err = errors.New("timeout")
			}
			return "", 0, err
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		if err == nil && resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return string(body), time.Since(start), err
	}
	body, delay, err := ask()
	if err != nil {
		return warp.Trace{Err: err}
	}
	loc, colo := warp.ParseTrace(body)
	if loc == "" || colo == "" {
		return warp.Trace{Err: errors.New("unexpected answer")}
	}
	// Туннель уже открыт: задержка — новым соединением, как у обычной проверки.
	tr.CloseIdleConnections()
	if _, d, err := ask(); err == nil {
		delay = d
	}
	return warp.Trace{Loc: loc, Colo: colo, Delay: delay}
}

// warpProbeCore — запущенное временное ядро. ctx кончается вместе с ним.
type warpProbeCore struct {
	ctx          context.Context
	client       *http.Client
	base, secret string
	stop         func()
}

// startWARPProbe запускает временное ядро с конфигом build и ждёт его Clash API;
// погасить его — stop, каталог уходит вместе с ним.
func (ac *AppController) startWARPProbe(ctx context.Context, build func(port int, secret, coreVersion string) ([]byte, error)) (*warpProbeCore, error) {
	if ac == nil || ac.FileService == nil || ac.FileService.SingboxPath == "" {
		return nil, warp.NotStarted(errors.New("core binary is not available"))
	}
	if ac.RunningState != nil && ac.RunningState.IsRunning() {
		return nil, ErrVPNRunning
	}
	port, err := freeLoopbackPort()
	if err != nil {
		return nil, warp.NotStarted(err)
	}
	secret := randomHex(16)
	raw, err := build(port, secret, ac.coreVersionForBuildGate())
	if err != nil {
		return nil, warp.NotStarted(err)
	}

	dir, err := os.MkdirTemp("", "lx-warp-probe-")
	if err != nil {
		return nil, warp.NotStarted(err)
	}
	started := false
	defer func() {
		if !started {
			_ = os.RemoveAll(dir)
		}
	}()
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		return nil, warp.NotStarted(err)
	}

	pctx, cancel := context.WithCancel(ctx)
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
		cancel()
		return nil, warp.NotStarted(fmt.Errorf("start core: %w", err))
	}
	started = true
	pid := cmd.Process.Pid
	warpProbePIDs.Store(pid, true)
	// Канал закрывается, а не отдаёт одно значение: выхода ждут и waitClashAPI, и
	// stop, и второй ждал бы вечно, если ядро вышло само.
	exited := make(chan struct{})
	var exitErr error
	go func() {
		exitErr = cmd.Wait()
		warpProbePIDs.Delete(pid)
		close(exited)
	}()
	core := &warpProbeCore{
		ctx: pctx, client: &http.Client{Timeout: warpProbeDelayTimeout + 3*time.Second},
		base: "http://127.0.0.1:" + strconv.Itoa(port), secret: secret,
		stop: func() {
			cancel()
			<-exited
			_ = os.RemoveAll(dir)
		},
	}
	if err := waitClashAPI(pctx, core.client, core.base, secret, exited, &exitErr, &stderr); err != nil {
		if pctx.Err() == nil {
			err = warp.NotStarted(err)
		}
		core.stop()
		return nil, err
	}
	return core, nil
}

// BuildWARPProbeConfig — конфиг временного ядра пробы: узел по ссылке под
// тегом tag, direct и Clash API на 127.0.0.1:port с секретом. Без входящих и
// без TUN.
func BuildWARPProbeConfig(uri, tag string, port int, secret, coreVersion string) ([]byte, error) {
	node, endpoint, err := warpProbeNode(uri, tag, coreVersion)
	if err != nil {
		return nil, err
	}
	cfg := warpProbeBase(port, secret)
	cfg.place(node, endpoint)
	return cfg.json()
}

// warpTraceInbound — вход пробы, чей трафик целиком идёт в узел node.
type warpTraceInbound struct {
	node, port int
	password   string
}

const warpTraceUser = "probe"

// BuildWARPTraceConfig — конфиг временного ядра для узлов, которые идут друг через
// друга; вход из inbounds ведёт в свой узел.
func BuildWARPTraceConfig(nodes []warp.TraceNode, inbounds []warpTraceInbound, port int, secret, coreVersion string) ([]byte, error) {
	cfg := warpProbeBase(port, secret)
	tag := func(i int) string { return "node-" + strconv.Itoa(i) }
	for i, n := range nodes {
		node, endpoint, err := warpProbeNode(n.URI, tag(i), coreVersion)
		if err != nil {
			return nil, err
		}
		if n.Detour != warp.NoLink {
			node["detour"] = tag(n.Detour)
		}
		if n.Handshake != warp.NoLink {
			node["handshake_detour"] = tag(n.Handshake)
			nodeflow.FoldKeyBlocks(node, coreVersion)
		}
		cfg.place(node, endpoint)
	}
	var in, rules []interface{}
	for _, t := range inbounds {
		name := "in-" + strconv.Itoa(t.node)
		in = append(in, map[string]interface{}{
			"type": "http", "tag": name, "listen": "127.0.0.1", "listen_port": t.port,
			"users": []interface{}{map[string]interface{}{"username": warpTraceUser, "password": t.password}},
		})
		rules = append(rules, map[string]interface{}{"inbound": []interface{}{name}, "action": "route", "outbound": tag(t.node)})
	}
	cfg.root["inbounds"] = in
	cfg.root["route"] = map[string]interface{}{"rules": rules, "final": "direct"}
	return cfg.json()
}

type warpProbeConfig struct {
	root                 map[string]interface{}
	outbounds, endpoints []interface{}
}

func warpProbeBase(port int, secret string) *warpProbeConfig {
	return &warpProbeConfig{root: map[string]interface{}{
		"log": map[string]interface{}{"level": "warn"},
		"experimental": map[string]interface{}{
			"clash_api": map[string]interface{}{
				"external_controller": "127.0.0.1:" + strconv.Itoa(port),
				"secret":              secret,
			},
		},
	}}
}

func (c *warpProbeConfig) place(node map[string]interface{}, endpoint bool) {
	if endpoint {
		c.endpoints = append(c.endpoints, node)
	} else {
		c.outbounds = append(c.outbounds, node)
	}
}

func (c *warpProbeConfig) json() ([]byte, error) {
	if len(c.endpoints) > 0 {
		c.root["endpoints"] = c.endpoints
	}
	c.root["outbounds"] = append(c.outbounds, map[string]interface{}{"type": "direct", "tag": "direct"})
	return json.MarshalIndent(c.root, "", "  ")
}

// warpProbeNode — узел по ссылке в форме, которую знает ядро coreVersion. Туннель
// новой формы поднимается по запросу и запрос его ждёт: проба спрашивает сразу
// после старта ядра.
func warpProbeNode(uri, tag, coreVersion string) (body map[string]interface{}, endpoint bool, err error) {
	node, err := subscription.ParseNode(uri, nil)
	if err != nil || node == nil {
		// Ссылка несёт приватный ключ — в ошибку она не попадает.
		return nil, false, errors.New("candidate link did not parse")
	}
	text, err := config.GenerateNodeJSONBare(node)
	if err != nil {
		return nil, false, fmt.Errorf("candidate node: %w", err)
	}
	if err := json.Unmarshal([]byte(text), &body); err != nil {
		return nil, false, fmt.Errorf("candidate node: %w", err)
	}
	body["tag"] = tag
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, false, fmt.Errorf("candidate node: %w", err)
	}
	_, moved, dropped, _ := nodeflow.PromoteNodes(map[string]json.RawMessage{}, []json.RawMessage{raw}, nil, coreVersion)
	if len(dropped) > 0 {
		return nil, false, fmt.Errorf("candidate node: %s", dropped[0].Reason)
	}
	if len(moved) == 0 {
		return body, config.IsEndpointScheme(node.Scheme), nil
	}
	body = nil
	if err := json.Unmarshal(moved[0], &body); err != nil {
		return nil, false, fmt.Errorf("candidate node: %w", err)
	}
	// Up to 1.15.0-lx.1-rc.15 only an on_demand node makes the delay check wait
	// for its tunnel; since rc.16 the check waits by itself.
	body["on_demand"] = true
	return body, true, nil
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
