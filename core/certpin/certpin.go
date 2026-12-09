// Package certpin снимает отпечаток сертификата сервера для закрепления
// (SPEC 194 §2, LxBox 763): TCP+TLS к адресу из поля `server` узла, цепочка
// не проверяется, берётся лист. Отпечаток — `pin-sha256:<base64 SHA-256 от
// DER SubjectPublicKeyInfo>`: переживает перевыпуск сертификата с тем же
// ключом и проходит pattern `tls.peer_fingerprint` реестра.
//
// Без Fyne. go1.20-совместимо.
package certpin

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultPort — порт, если в адресе его нет (ядро так же дописывает https).
const DefaultPort = 443

// Таймауты этапов (как в LxBox).
const (
	dialTimeout      = 10 * time.Second
	handshakeTimeout = 10 * time.Second
)

// Target — куда подключаться.
type Target struct {
	Host string
	Port int
}

// Addr — host:port для net.Dial.
func (t Target) Addr() string { return net.JoinHostPort(t.Host, strconv.Itoa(t.Port)) }

// Info — что показать пользователю перед закреплением.
type Info struct {
	Subject  string
	Issuer   string
	NotAfter time.Time
	Pin      string
}

// Kind — вид ошибки для текста под кнопкой.
type Kind int

const (
	KindOther Kind = iota
	KindNoAddress
	KindNotFound
	KindTimeout
	KindNotTLS
)

// Error — ошибка снятия отпечатка с видом.
type Error struct {
	Kind Kind
	Err  error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return "certpin: failed"
	}
	return e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// KindOf — вид ошибки (KindOther для чужих).
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindOther
}

// ParseTarget — адрес из поля `server`: host, host:port,
// scheme://host[:port][/path], [v6]:port, голый IPv6. ok=false — пусто или
// негодно.
func ParseTarget(server string) (Target, bool) {
	s := strings.TrimSpace(server)
	if s == "" {
		return Target{}, false
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
			return Target{}, false
		}
		port := DefaultPort
		if p := u.Port(); p != "" {
			n, err := strconv.Atoi(p)
			if err != nil || n <= 0 || n > 65535 {
				return Target{}, false
			}
			port = n
		}
		return Target{Host: u.Hostname(), Port: port}, true
	}
	// Хвост пути без схемы: host:port/path.
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	// Голый IPv6 (больше одного двоеточия без скобок).
	if !strings.HasPrefix(s, "[") && strings.Count(s, ":") > 1 {
		if net.ParseIP(s) == nil {
			return Target{}, false
		}
		return Target{Host: s, Port: DefaultPort}, true
	}
	if host, p, err := net.SplitHostPort(s); err == nil {
		n, err := strconv.Atoi(p)
		if host == "" || err != nil || n <= 0 || n > 65535 {
			return Target{}, false
		}
		return Target{Host: host, Port: n}, true
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		h := s[1 : len(s)-1]
		if net.ParseIP(h) == nil {
			return Target{}, false
		}
		return Target{Host: h, Port: DefaultPort}, true
	}
	if strings.ContainsAny(s, ":[] ") {
		return Target{}, false
	}
	return Target{Host: s, Port: DefaultPort}, true
}

// PinOf — `pin-sha256:` от SPKI сертификата (исходные байты DER).
func PinOf(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return "pin-sha256:" + base64.StdEncoding.EncodeToString(sum[:])
}

// InfoOf — данные листа для диалога.
func InfoOf(cert *x509.Certificate) Info {
	return Info{
		Subject:  nameOf(cert.Subject.CommonName, cert.Subject.String()),
		Issuer:   nameOf(cert.Issuer.CommonName, cert.Issuer.String()),
		NotAfter: cert.NotAfter,
		Pin:      PinOf(cert),
	}
}

func nameOf(cn, dn string) string {
	if strings.TrimSpace(cn) != "" {
		return cn
	}
	return dn
}

// Fetch подключается к server (поле `server` узла) и возвращает данные листа.
// sni пустой — хост адреса (у IP SNI не шлётся, как в crypto/tls).
func Fetch(ctx context.Context, server, sni string) (Info, error) {
	certs, err := FetchChain(ctx, server, sni)
	if err != nil {
		return Info{}, err
	}
	return InfoOf(certs[0]), nil
}

// FetchChain — то же рукопожатие, но вся присланная сервером цепочка (лист
// первым). Нужна разбору ошибки сертификата (SPEC 196 §1).
func FetchChain(ctx context.Context, server, sni string) ([]*x509.Certificate, error) {
	t, ok := ParseTarget(server)
	if !ok {
		return nil, &Error{Kind: KindNoAddress, Err: errors.New("no server address")}
	}
	name := strings.TrimSpace(sni)
	if name == "" {
		name = t.Host
	}
	d := net.Dialer{Timeout: dialTimeout}
	raw, err := d.DialContext(ctx, "tcp", t.Addr())
	if err != nil {
		return nil, classifyDial(err)
	}
	defer func() { _ = raw.Close() }()

	conn := tls.Client(raw, &tls.Config{
		ServerName: name,
		// Закрепление при первом подключении: цепочку проверять нечем и
		// незачем — пользователь видит CN/issuer/срок в диалоге.
		InsecureSkipVerify: true, //nolint:gosec // SPEC 194 §2: TOFU, лист показывается пользователю
	})
	hctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	if err := conn.HandshakeContext(hctx); err != nil {
		if isTimeout(err) || errors.Is(err, context.DeadlineExceeded) {
			return nil, &Error{Kind: KindTimeout, Err: err}
		}
		return nil, &Error{Kind: KindNotTLS, Err: err}
	}
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return nil, &Error{Kind: KindNotTLS, Err: errors.New("server sent no certificate")}
	}
	return certs, nil
}

func classifyDial(err error) error {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		if dnsErr.IsTimeout {
			return &Error{Kind: KindTimeout, Err: err}
		}
		return &Error{Kind: KindNotFound, Err: err}
	}
	if isTimeout(err) || errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: KindTimeout, Err: err}
	}
	return &Error{Kind: KindOther, Err: err}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
