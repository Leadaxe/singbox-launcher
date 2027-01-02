package warp

// getwarp.go — WARP вручную: регистрация (или сохранённая) и готовая ссылка
// узла. Один ход у окна «Get WARP» и у Debug API; куда лечь узлу и где лежат
// сохранённые регистрации, решает вызывающий.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"singbox-launcher/core/config/registry"
	"singbox-launcher/internal/debuglog"
)

// manualTimeout — срок одной регистрации вручную.
const manualTimeout = 2 * time.Minute

// Accounts — сохранённые регистрации. WG и Masque возвращают nil, когда нужна
// новая; Save* зовутся только с новой, до проверки и добавления узла: она
// остаётся, даже если узла не вышло, и второй раз в Cloudflare за ней не ходят.
type Accounts struct {
	WG         func() *Account
	SaveWG     func(*Account) error
	Masque     func() *MasqueAccount
	SaveMasque func(*MasqueAccount) error
}

// Node — итог: ссылка узла и регистрация, на которой он собран (Account или
// Masque).
type Node struct {
	URI     string
	Account *Account
	Masque  *MasqueAccount
	// Saved — взята сохранённая регистрация, в Cloudflare не ходили.
	Saved bool
	// RegFailed — ошибка пришла от регистрации; Report — её попытки по хостам.
	RegFailed bool
	Report    RegReport
	// LicenseRefused — лицензию Cloudflare не принял: узел на бесплатном WARP.
	LicenseRefused bool
}

// GetWireguard — узел WireGuard (с обфускацией AmneziaWG или без). forceNew —
// новая регистрация вместо сохранённой. Лицензию привязывают при регистрации,
// поэтому и к сохранённой без неё нужна новая; не принял её Cloudflare —
// сохранённая остаётся: за опечатку не платят прежней WARP+.
func GetWireguard(ctx context.Context, accs Accounts, opts RegisterOptions, forceNew bool) (Node, error) {
	var n Node
	endpoint, err := WireguardEndpoint(opts.Endpoint) // до похода в Cloudflare
	if err != nil {
		return n, err
	}
	opts.Endpoint = endpoint
	if !forceNew {
		n.Account = accs.WG()
	}
	key := strings.TrimSpace(opts.LicenseKey)
	kept := false
	if a := n.Account; a != nil && key != "" && !(a.WarpPlus && a.License == key) {
		n.Account, kept = nil, true
	}
	if n.Account != nil {
		n.Saved = true
		// Endpoint и поля обфускации — параметры узла, их задают на каждую сборку.
		NewClient(nil).ApplyNodeOptions(n.Account, opts)
	} else {
		ctx, cancel := context.WithTimeout(ctx, manualTimeout)
		defer cancel()
		if n.Account, n.Report, err = registerWG(ctx, opts); err != nil {
			n.RegFailed = true
			return n, err
		}
		n.LicenseRefused = key != "" && !n.Account.WarpPlus
		if !kept || !n.LicenseRefused {
			if err := accs.SaveWG(n.Account); err != nil {
				return n, err
			}
		}
	}
	n.URI, err = n.Account.ToWireguardURI()
	return n, err
}

// MasqueOptions — параметры узла MASQUE. Пустое поле — умолчание: SNI случайный
// из пула, таймауты 5m и 30s. Таймауты — длительности Go, как в записи узла.
type MasqueOptions struct {
	VHTTP, SNI, IdleTimeout, KeepAlive string
	// Endpoint — адрес сервера; пусто — тот, что назвал Cloudflare.
	Endpoint string
}

var masqueLists = ServerLists{Masque: true}

// MasqueEndpoint — адрес и порт сервера MASQUE, без порта 443; вместо адреса может
// стоять блок из списка, тогда адрес случайный. Пусто — "", 0.
func MasqueEndpoint(endpoint string) (host string, port int, err error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return "", 0, nil
	}
	host, port = TrimHost(endpoint), 443
	if !ValidHost(host) && masqueLists.RandomInBlock(host, nil) == "" {
		if host, port, err = splitHostPort(endpoint); err != nil {
			return "", 0, err
		}
	}
	if picked := masqueLists.RandomInBlock(host, nil); picked != "" {
		host = picked
	}
	if !ValidHost(host) || !ValidPort(port) {
		return "", 0, fmt.Errorf("warp: %q is not host:port", endpoint)
	}
	return host, port, nil
}

// MasqueTimeouts — поля формы (минуты и секунды) в длительности узла; пусто —
// умолчание, 0 выключает: ноль keep-alive ядро читает как своё умолчание, а
// выключает отрицательным.
func MasqueTimeouts(idleMinutes, keepAliveSeconds string) (idle, keepAlive string, err error) {
	number := func(s, unit string) (string, error) {
		if s = strings.TrimSpace(s); s == "" {
			return "", nil
		}
		n, err := strconv.ParseUint(s, 10, 31)
		if err != nil {
			return "", fmt.Errorf("warp: %q is not a whole number", s)
		}
		return strconv.FormatUint(n, 10) + unit, nil
	}
	if idle, err = number(idleMinutes, "m"); err != nil {
		return "", "", err
	}
	if keepAlive, err = number(keepAliveSeconds, "s"); err != nil {
		return "", "", err
	}
	if keepAlive == "0s" {
		keepAlive = "-1s"
	}
	return idle, keepAlive, nil
}

// GetMasque — узел MASQUE.
func GetMasque(ctx context.Context, accs Accounts, opts MasqueOptions, forceNew bool) (Node, error) {
	var n Node
	if _, _, err := MasqueEndpoint(opts.Endpoint); err != nil { // до похода в Cloudflare
		return n, err
	}
	if !forceNew {
		n.Masque = accs.Masque()
	}
	if n.Masque != nil {
		n.Saved = true
	} else {
		ctx, cancel := context.WithTimeout(ctx, manualTimeout)
		defer cancel()
		var err error
		if n.Masque, n.Report, err = registerMasque(ctx, opts.VHTTP, opts.SNI); err != nil {
			n.RegFailed = true
			return n, err
		}
		if err := accs.SaveMasque(n.Masque); err != nil {
			return n, err
		}
	}
	// Транспорт, SNI и таймауты — параметры узла, не регистрации: именно поэтому
	// H2 и H3 собираются из одной сохранённой записи.
	n.Masque.ApplyNodeOptions(opts.VHTTP, opts.SNI)
	if host, port, err := MasqueEndpoint(opts.Endpoint); err != nil {
		return n, err
	} else if host != "" { // копия: сохранённая регистрация держит свой адрес
		masque := *n.Masque
		n.Masque = &masque
		n.Masque.Server, n.Masque.Port = host, port
	}
	if opts.IdleTimeout != "" {
		n.Masque.IdleTimeout = opts.IdleTimeout
	}
	if opts.KeepAlive != "" {
		n.Masque.KeepAlive = opts.KeepAlive
	}
	var err error
	n.URI, err = n.Masque.ToMasqueURI()
	return n, err
}

func registerWG(ctx context.Context, opts RegisterOptions) (*Account, RegReport, error) {
	var acc *Account
	rep, err := registerLogged(ctx, "wireguard", func(ctx context.Context, c *Client) error {
		a, rerr := c.Register(ctx, opts)
		if rerr == nil {
			acc = a
		}
		return rerr
	})
	if err == nil && acc == nil {
		err = errors.New("warp: registration failed")
	}
	return acc, rep, err
}

func registerMasque(ctx context.Context, vhttp, sni string) (*MasqueAccount, RegReport, error) {
	var acc *MasqueAccount
	rep, err := registerLogged(ctx, "masque", func(ctx context.Context, c *Client) error {
		a, rerr := c.RegisterMasque(ctx, time.Now().UTC(), vhttp, sni)
		if rerr == nil {
			acc = a
		}
		return rerr
	})
	if err == nil && acc == nil {
		err = errors.New("warp masque: registration failed")
	}
	return acc, rep, err
}

// Attempt — одна регистрация: когда, чья и что ответили хосты.
type Attempt struct {
	Kind                  string // wireguard | masque
	StartedAt, FinishedAt time.Time
	OK                    bool
	Report                RegReport
}

var lastAttempt struct {
	mu sync.Mutex
	a  *Attempt
}

// LastAttempt — последняя регистрация этого запуска, из окна или через API; nil
// — не было.
func LastAttempt() *Attempt {
	lastAttempt.mu.Lock()
	defer lastAttempt.mu.Unlock()
	return lastAttempt.a
}

// registerLogged — RegisterViaHosts, попытка которой остаётся в логе и в
// LastAttempt: хосты, адреса, режим, стадии; без ключей и токенов.
func registerLogged(ctx context.Context, kind string, fn func(ctx context.Context, c *Client) error) (RegReport, error) {
	a := &Attempt{Kind: kind, StartedAt: time.Now()}
	rep, err := RegisterViaHosts(ctx, nil, fn)
	a.FinishedAt, a.OK, a.Report = time.Now(), err == nil, rep
	lastAttempt.mu.Lock()
	lastAttempt.a = a
	lastAttempt.mu.Unlock()

	mode := "normal"
	if rep.Bypassed {
		mode = "split"
	}
	debuglog.InfoLog("warp registration (%s): final_mode=%s ok=%v", kind, mode, err == nil)
	for _, h := range rep.Attempts {
		debuglog.InfoLog("warp registration (%s): %s", kind, h.LogLine())
	}
	return rep, err
}

// manualSNI — домен маскировки, с которым открывается ручная форма (решение
// владельца 29.11 — не www.google.com).
const manualSNI = "www.microsoft.com"

// ManualQuicParams — параметры обфускации, с которыми открывается ручная форма.
func ManualQuicParams() QuicParams { return awgQuickParams(manualSNI) }

// DefaultVHTTP — версия HTTP, с которой открывается ручная форма MASQUE:
// умолчание реестра, без него auto (h3 с откатом на h2).
func DefaultVHTTP() string {
	if reg, err := registry.Get(); err == nil {
		if f, ok := reg.Field(masqueScheme, "vhttp"); ok {
			if s, ok := f.Default.(string); ok && s != "" {
				return s
			}
		}
	}
	return "auto"
}

// WireguardEndpoint — host:port узла WireGuard, без порта 2408; вместо адреса может
// стоять блок из списка, тогда адрес случайный. Пусто — "".
func WireguardEndpoint(endpoint string) (string, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return "", nil
	}
	if host := TrimHost(endpoint); net.ParseIP(host) != nil { // IPv6 без скобок — тоже адрес без порта
		return net.JoinHostPort(host, "2408"), nil
	}
	host, port, err := splitHostPort(endpoint)
	if err != nil {
		return "", err
	}
	if picked := (ServerLists{}).RandomInBlock(host, nil); picked != "" {
		return net.JoinHostPort(picked, strconv.Itoa(port)), nil
	}
	if host == "" || strings.Contains(host, "/") || !ValidPort(port) {
		return "", fmt.Errorf("warp: %q is not host:port", endpoint)
	}
	return endpoint, nil
}
