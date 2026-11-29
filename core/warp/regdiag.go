package warp

// regdiag.go — регистрация с перебором хостов, разбором сбоя по стадиям и
// повтором с ClientHello, разбитым на две TLS-записи (SPEC 191 §P23–P24).
//
// Порядок попыток: все хосты обычным путём; если ни один не дал HTTP-ответа —
// второй круг с разбиением, только по хостам, где обычная попытка сорвалась на
// стадии TLS при установленном TCP. Любой HTTP-ответ окончателен. Ответивший
// хост обслуживает остаток регистрации (привязка MASQUE, лицензия) в том же
// режиме — это обеспечивает один Client на попытку.
//
// Способ обхода пишется только в лог: пользователю отдаётся флаг Bypassed без
// названия способа.

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Стадии сбоя регистрации.
const (
	StageDNS      = "DNS"
	StageTCP      = "TCP"
	StageTLS      = "TLS"
	StageHTTP     = "HTTP"
	StageResponse = "Response"
)

// APIHosts — хосты API регистрации в порядке перебора.
var APIHosts = []string{
	"https://api.devices.cloudflare.com",
	"https://api.cloudflareclient.com",
}

// Бюджеты одной попытки. TLS-таймаут короткий: блокировка в поле выглядит как
// «тишина после ClientHello», и ждать её дольше нескольких секунд незачем.
var (
	regAttemptTimeout = 20 * time.Second
	regTCPTimeout     = 6 * time.Second
	regTLSTimeout     = 8 * time.Second
)

// RegAttempt — одна попытка регистрации на одном хосте.
type RegAttempt struct {
	Host     string        // имя хоста без схемы
	Addr     string        // адрес, к которому шло TCP-соединение ("" — до TCP не дошло)
	Split    bool          // попытка с разбиением ClientHello (только для лога)
	Stage    string        // стадия сбоя; "" — попытка удалась
	Err      string        // причина как есть (без секретов: тела запросов сюда не попадают)
	Duration time.Duration // длительность попытки
}

// OK — попытка удалась.
func (a RegAttempt) OK() bool { return a.Stage == "" }

// Line — строка для пользователя: хост, стадия, причина. Способ (разбиение)
// не называется.
func (a RegAttempt) Line() string {
	if a.OK() {
		return a.Host + " — OK"
	}
	return fmt.Sprintf("%s — %s: %s", a.Host, a.Stage, a.Err)
}

// LogLine — строка для лога: всё, включая адрес, режим и длительность.
func (a RegAttempt) LogLine() string {
	mode := "normal"
	if a.Split {
		mode = "split"
	}
	stage := a.Stage
	if stage == "" {
		stage = "ok"
	}
	return fmt.Sprintf("host=%s addr=%s mode=%s stage=%s dur=%s err=%q",
		a.Host, a.Addr, mode, stage, a.Duration.Round(time.Millisecond), a.Err)
}

// RegReport — итог регистрации одного аккаунта.
type RegReport struct {
	Attempts []RegAttempt
	// Bypassed — регистрация прошла только благодаря разбиению.
	Bypassed bool
	// AllTLS — все попытки, включая круг с разбиением, сорвались на стадии TLS:
	// сеть режет именно регистрацию.
	AllTLS bool
}

// RegisterViaHosts выполняет fn с клиентом на каждом хосте по порядку P24 и
// возвращает отчёт. fn — сам сценарий регистрации (Register или
// RegisterMasque) на переданном клиенте.
func RegisterViaHosts(ctx context.Context, hosts []string, fn func(ctx context.Context, c *Client) error) (RegReport, error) {
	if len(hosts) == 0 {
		hosts = APIHosts
	}
	var rep RegReport
	tlsFailed := map[string]bool{}
	var lastErr error

	for _, split := range []bool{false, true} {
		for _, base := range hosts {
			if split && !tlsFailed[base] {
				continue
			}
			if err := ctx.Err(); err != nil {
				return rep, err
			}
			att, responded, err := registerOnce(ctx, base, split, fn)
			rep.Attempts = append(rep.Attempts, att)
			if err == nil {
				rep.Bypassed = split
				return rep, nil
			}
			lastErr = err
			if responded {
				// Любой HTTP-ответ окончателен (P2 мобильной спеки).
				return rep, err
			}
			if att.Stage == StageTLS && att.Addr != "" {
				tlsFailed[base] = true
			}
		}
	}
	rep.AllTLS = len(rep.Attempts) > 0
	for _, a := range rep.Attempts {
		if a.Stage != StageTLS {
			rep.AllTLS = false
		}
	}
	if lastErr == nil {
		lastErr = errors.New("warp: registration failed")
	}
	return rep, lastErr
}

func registerOnce(ctx context.Context, base string, split bool, fn func(ctx context.Context, c *Client) error) (RegAttempt, bool, error) {
	host := strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	tr := newDiagTransport(split)
	defer tr.rt.CloseIdleConnections()
	c := NewClient(&http.Client{Transport: tr, Timeout: regAttemptTimeout}).WithBase(base)

	actx, cancel := context.WithTimeout(ctx, regAttemptTimeout)
	defer cancel()
	start := time.Now()
	err := fn(actx, c)
	att := RegAttempt{Host: host, Split: split, Duration: time.Since(start)}
	st := tr.snapshot()
	att.Addr = st.addr
	if err == nil {
		return att, true, nil
	}
	switch {
	case st.status != 0 && st.status != http.StatusOK:
		att.Stage = StageHTTP
		att.Err = fmt.Sprintf("HTTP %d", st.status)
	case st.status == http.StatusOK && st.transportErr == nil:
		att.Stage = StageResponse
		att.Err = err.Error()
	case st.stage != "":
		att.Stage = st.stage
		att.Err = describeStageErr(st.stage, st.transportErr)
	default:
		att.Stage = StageHTTP
		att.Err = err.Error()
	}
	return att, st.status != 0, err
}

// describeStageErr — короткая причина по стадии.
func describeStageErr(stage string, err error) string {
	if err == nil {
		return "failed"
	}
	var ne net.Error
	timeout := errors.As(err, &ne) && ne.Timeout() || errors.Is(err, context.DeadlineExceeded)
	switch stage {
	case StageDNS:
		return "name did not resolve"
	case StageTCP:
		if timeout {
			return "connection timed out"
		}
		return "connection refused or reset"
	case StageTLS:
		if timeout {
			return "no answer after ClientHello"
		}
		return "handshake broken: " + shortErr(err)
	}
	if timeout {
		return "no response"
	}
	return shortErr(err)
}

func shortErr(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 && i+2 < len(s) {
		s = s[i+2:]
	}
	return s
}

// diagTransport — HTTP-транспорт, который сам ведёт соединение по стадиям
// DNS → TCP → TLS и запоминает, где сорвалось и пришёл ли ответ.
type diagTransport struct {
	split bool
	rt    *http.Transport

	mu           sync.Mutex
	stage        string // последняя начатая стадия соединения
	addr         string
	transportErr error
	status       int
}

type diagState struct {
	stage        string
	addr         string
	transportErr error
	status       int
}

func newDiagTransport(split bool) *diagTransport {
	d := &diagTransport{split: split}
	var roots = rootCAsFromDefault()
	d.rt = &http.Transport{
		DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return d.dialTLS(ctx, addr, roots)
		},
		MaxIdleConnsPerHost: 1,
		IdleConnTimeout:     30 * time.Second,
	}
	return d
}

// rootCAsFromDefault — корни из http.DefaultTransport: на macOS лаунчер
// подкладывает туда свой пул (обход SecTrust на Big Sur).
func rootCAsFromDefault() *tls.Config {
	if t, ok := http.DefaultTransport.(*http.Transport); ok && t.TLSClientConfig != nil {
		return t.TLSClientConfig
	}
	return nil
}

func (d *diagTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := d.rt.RoundTrip(req)
	d.mu.Lock()
	defer d.mu.Unlock()
	if err != nil {
		if d.transportErr == nil {
			d.transportErr = err
		}
		if d.stage == "" {
			d.stage = StageHTTP
		}
		return nil, err
	}
	d.status = resp.StatusCode
	d.transportErr = nil
	d.stage = ""
	return resp, nil
}

func (d *diagTransport) snapshot() diagState {
	d.mu.Lock()
	defer d.mu.Unlock()
	return diagState{stage: d.stage, addr: d.addr, transportErr: d.transportErr, status: d.status}
}

func (d *diagTransport) fail(stage string, err error) error {
	d.mu.Lock()
	d.stage = stage
	d.transportErr = err
	d.mu.Unlock()
	return err
}

func (d *diagTransport) dialTLS(ctx context.Context, addr string, base *tls.Config) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.stage, d.transportErr = StageDNS, nil
	d.mu.Unlock()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		if err == nil {
			err = errors.New("no addresses")
		}
		return nil, d.fail(StageDNS, err)
	}
	// IPv4 первым: IPv6 в туннелях и у провайдеров режется чаще.
	ordered := make([]net.IPAddr, 0, len(ips))
	for _, ip := range ips {
		if ip.IP.To4() != nil {
			ordered = append(ordered, ip)
		}
	}
	for _, ip := range ips {
		if ip.IP.To4() == nil {
			ordered = append(ordered, ip)
		}
	}

	var raw net.Conn
	dialer := &net.Dialer{Timeout: regTCPTimeout}
	for _, ip := range ordered {
		target := net.JoinHostPort(ip.IP.String(), port)
		d.mu.Lock()
		d.stage, d.addr = StageTCP, target
		d.mu.Unlock()
		raw, err = dialer.DialContext(ctx, "tcp", target)
		if err == nil {
			break
		}
	}
	if raw == nil {
		return nil, d.fail(StageTCP, err)
	}

	d.mu.Lock()
	d.stage = StageTLS
	d.mu.Unlock()
	conn := raw
	if d.split {
		conn = &splitHelloConn{Conn: raw, host: host}
	}
	cfg := &tls.Config{ServerName: host, NextProtos: []string{"http/1.1"}}
	if base != nil {
		cfg.RootCAs = base.RootCAs
	}
	tc := tls.Client(conn, cfg)
	hctx, cancel := context.WithTimeout(ctx, regTLSTimeout)
	defer cancel()
	if err := tc.HandshakeContext(hctx); err != nil {
		_ = raw.Close()
		return nil, d.fail(StageTLS, err)
	}
	d.mu.Lock()
	d.stage = StageHTTP
	d.mu.Unlock()
	return tc, nil
}

// splitHelloConn режет первую TLS-запись handshake (ClientHello) на две
// записи и отправляет их одним Write: TCP-сегменты не режутся, меняется только
// разметка записей. Точка разреза — середина имени сервера (SNI), а если его
// не нашлось — после первого байта сообщения.
type splitHelloConn struct {
	net.Conn
	host string
	done bool
}

func (c *splitHelloConn) Write(b []byte) (int, error) {
	if c.done {
		return c.Conn.Write(b)
	}
	c.done = true
	out, ok := splitClientHello(b, c.host)
	if !ok {
		return c.Conn.Write(b)
	}
	if _, err := c.Conn.Write(out); err != nil {
		return 0, err
	}
	return len(b), nil
}

// splitClientHello — b целиком одна или несколько TLS-записей, первая из
// которых handshake (0x16). Возвращает те же байты с первой записью, разбитой
// на две.
func splitClientHello(b []byte, host string) ([]byte, bool) {
	if len(b) < 6 || b[0] != 0x16 {
		return nil, false
	}
	n := int(binary.BigEndian.Uint16(b[3:5]))
	if n < 2 || len(b) < 5+n {
		return nil, false
	}
	payload := b[5 : 5+n]
	cut := sniCutPoint(payload, host)
	if cut <= 0 || cut >= n {
		cut = 1
	}
	out := make([]byte, 0, len(b)+5)
	out = append(out, b[0], b[1], b[2], byte(cut>>8), byte(cut))
	out = append(out, payload[:cut]...)
	out = append(out, b[0], b[1], b[2], byte((n-cut)>>8), byte(n-cut))
	out = append(out, payload[cut:]...)
	out = append(out, b[5+n:]...)
	return out, true
}

// sniCutPoint — середина имени сервера в ClientHello (поиск по байтам: для
// выбора точки разреза разбор расширений не нужен).
func sniCutPoint(payload []byte, host string) int {
	if host == "" {
		return 0
	}
	if i := bytes.Index(payload, []byte(host)); i >= 0 {
		return i + len(host)/2
	}
	return 0
}
