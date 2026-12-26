package nettools

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// DNSRecord — one record of an answer; TTL nil — the system does not tell it.
type DNSRecord struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
	TTL   *int64 `json:"ttl"`
}

const (
	typeHTTPS = dnsmessage.Type(65)
	typeCAA   = dnsmessage.Type(257)
)

// dnsTypes — the types the tool asks for, by name.
var dnsTypes = map[string]dnsmessage.Type{
	"A": dnsmessage.TypeA, "AAAA": dnsmessage.TypeAAAA, "CNAME": dnsmessage.TypeCNAME,
	"MX": dnsmessage.TypeMX, "TXT": dnsmessage.TypeTXT, "NS": dnsmessage.TypeNS, "SOA": dnsmessage.TypeSOA,
	"HTTPS": typeHTTPS, "CAA": typeCAA, "PTR": dnsmessage.TypePTR,
}

// DefaultDNSTypes — what is asked of a domain when nothing is chosen.
var DefaultDNSTypes = []string{"A", "AAAA", "CNAME", "MX", "TXT", "NS", "SOA", "HTTPS", "CAA"}

func typeName(t dnsmessage.Type) string {
	for name, known := range dnsTypes {
		if known == t {
			return name
		}
	}
	return "TYPE" + strconv.Itoa(int(t))
}

// rcodeError — the server answered that it will not answer.
type rcodeError string

func (e rcodeError) Error() string { return string(e) }

const rcodeNXDomain = rcodeError("NXDOMAIN")

var rcodeNames = map[dnsmessage.RCode]rcodeError{
	dnsmessage.RCodeFormatError: "FORMERR", dnsmessage.RCodeServerFailure: "SERVFAIL",
	dnsmessage.RCodeNameError: rcodeNXDomain, dnsmessage.RCodeNotImplemented: "NOTIMP", dnsmessage.RCodeRefused: "REFUSED",
}

// DNSServer — a server to ask: https://…, tls://host[:port], IP[:port].
type DNSServer struct {
	// Text — as it is shown.
	Text string
	// Plain — an ordinary request to port 53, the kind a working VPN takes over.
	Plain   bool
	network string // udp, tls, https
	address string // host:port or the link
	host    string // tls: the name of the certificate
	client  *http.Client
}

// ErrDNSServer — the text does not name a DNS server.
var ErrDNSServer = errors.New("server must be https://…, tls://name or an IP address, with a port if it is unusual")

// ParseDNSServer reads the address of a DNS server.
func ParseDNSServer(text string) (*DNSServer, error) {
	text = strings.TrimSpace(text)
	s := &DNSServer{Text: text, network: "udp"}
	rest := text
	switch lower := strings.ToLower(text); {
	case strings.HasPrefix(lower, "https://"):
		u, err := url.Parse(text)
		if err != nil || u.Hostname() == "" {
			return nil, ErrDNSServer
		}
		if u.Path == "" || u.Path == "/" {
			u.Path = "/dns-query"
		}
		s.network, s.address = "https", u.String()
		s.client = &http.Client{Transport: &http.Transport{
			Proxy: nil, ForceAttemptHTTP2: true, MaxConnsPerHost: 4, IdleConnTimeout: 5 * time.Second,
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		}}
		return s, nil
	case strings.HasPrefix(lower, "tls://"):
		s.network, rest = "tls", text[len("tls://"):]
	case strings.HasPrefix(lower, "udp://"):
		rest = text[len("udp://"):]
	}
	host, port, err := net.SplitHostPort(rest)
	if err != nil {
		host, port = strings.Trim(rest, "[]"), "53"
		if s.network == "tls" {
			port = "853"
		}
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return nil, ErrDNSServer
	}
	target, err := ParseTarget(host)
	if err != nil || (s.network == "udp" && target.Kind() != KindIP) {
		return nil, ErrDNSServer
	}
	s.host, s.address = target.String(), net.JoinHostPort(target.String(), port)
	s.Plain = s.network == "udp" && port == "53"
	return s, nil
}

// Close lets the connections go.
func (s *DNSServer) Close() {
	if s.client != nil {
		s.client.CloseIdleConnections()
	}
}

// dnsQuery — a question in the wire form.
func dnsQuery(name string, t dnsmessage.Type, id uint16) ([]byte, error) {
	fqdn, err := dnsmessage.NewName(name + ".")
	if err != nil {
		return nil, fmt.Errorf("%q is not a DNS name: %w", name, err)
	}
	return (&dnsmessage.Message{
		Header:    dnsmessage.Header{ID: id, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: fqdn, Type: t, Class: dnsmessage.ClassINET}},
	}).Pack()
}

// Exchange asks for one type. An answer without records is an empty list; a
// refusal of the server is an rcodeError.
func (s *DNSServer) Exchange(ctx context.Context, name string, t dnsmessage.Type) ([]DNSRecord, error) {
	var b [2]byte
	if s.network != "https" { // RFC 8484: the number is zero there, for the caches
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
	}
	id := binary.BigEndian.Uint16(b[:])
	query, err := dnsQuery(name, t, id)
	if err != nil {
		return nil, err
	}
	var answer []byte
	switch s.network {
	case "https":
		answer, err = s.exchangeHTTPS(ctx, query)
	case "tls":
		answer, err = s.exchangeStream(ctx, query, true)
	default:
		answer, err = s.exchangeUDP(ctx, query, id)
		if err == nil && len(answer) > 2 && answer[2]&2 != 0 { // cut: the whole answer is given by TCP
			answer, err = s.exchangeStream(ctx, query, false)
		}
	}
	if err != nil {
		return nil, err
	}
	return parseDNSAnswer(answer, id)
}

func (s *DNSServer) exchangeHTTPS(ctx context.Context, query []byte) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.address, bytes.NewReader(query))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/dns-message")
	request.Header.Set("Accept", "application/dns-message")
	response, err := s.client.Do(request)
	if err != nil {
		return nil, bareErr(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the DNS server answered HTTP %d", response.StatusCode)
	}
	return io.ReadAll(io.LimitReader(response.Body, 1<<16))
}

// guard closes the connection when the time is over or the check is cancelled.
func guard(ctx context.Context, conn net.Conn) (release func()) {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	return func() { close(done); _ = conn.Close() }
}

// ctxErr — the reason of a failure is the end of the time, not a closed connection.
func ctxErr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (s *DNSServer) exchangeUDP(ctx context.Context, query []byte, id uint16) ([]byte, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "udp", s.address)
	if err != nil {
		return nil, err
	}
	defer guard(ctx, conn)()
	buf := make([]byte, 1<<16)
	for {
		if _, err := conn.Write(query); err != nil {
			return nil, ctxErr(ctx, err)
		}
		// A lost packet is asked again.
		if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
			return nil, ctxErr(ctx, err)
		}
		for {
			n, err := conn.Read(buf)
			if err != nil {
				if ctx.Err() == nil && isTimeout(err) {
					break
				}
				return nil, ctxErr(ctx, err)
			}
			if n >= 12 && binary.BigEndian.Uint16(buf) == id {
				return buf[:n], nil
			}
		}
	}
}

func (s *DNSServer) exchangeStream(ctx context.Context, query []byte, secure bool) ([]byte, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.address)
	if err != nil {
		return nil, err
	}
	defer guard(ctx, conn)()
	if secure {
		c := tls.Client(conn, &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12})
		if err := c.HandshakeContext(ctx); err != nil {
			return nil, ctxErr(ctx, err)
		}
		conn = c
	}
	packet := make([]byte, 2, 2+len(query))
	binary.BigEndian.PutUint16(packet, uint16(len(query)))
	if _, err := conn.Write(append(packet, query...)); err != nil {
		return nil, ctxErr(ctx, err)
	}
	var size [2]byte
	if _, err := io.ReadFull(conn, size[:]); err != nil {
		return nil, ctxErr(ctx, err)
	}
	answer := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err = io.ReadFull(conn, answer); err != nil {
		return nil, ctxErr(ctx, err)
	}
	return answer, nil
}

func parseDNSAnswer(message []byte, id uint16) ([]DNSRecord, error) {
	var p dnsmessage.Parser
	header, err := p.Start(message)
	if err != nil {
		return nil, fmt.Errorf("an unreadable DNS answer: %w", err)
	}
	if !header.Response || header.ID != id {
		return nil, errors.New("an answer to another question")
	}
	if header.RCode != dnsmessage.RCodeSuccess {
		if e, ok := rcodeNames[header.RCode]; ok {
			return nil, e
		}
		return nil, rcodeError("RCODE " + strconv.Itoa(int(header.RCode)))
	}
	if err := p.SkipAllQuestions(); err != nil {
		return nil, fmt.Errorf("an unreadable DNS answer: %w", err)
	}
	out := []DNSRecord{}
	for {
		h, err := p.AnswerHeader()
		if err == dnsmessage.ErrSectionDone {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("an unreadable DNS answer: %w", err)
		}
		value, err := recordValue(&p, h.Type)
		if err != nil {
			return nil, fmt.Errorf("an unreadable DNS answer: %w", err)
		}
		ttl := int64(h.TTL)
		out = append(out, DNSRecord{Type: typeName(h.Type), Name: noDot(h.Name.String()), Value: value, TTL: &ttl})
	}
}

func noDot(name string) string {
	if name == "." {
		return name
	}
	return strings.TrimSuffix(name, ".")
}

func recordValue(p *dnsmessage.Parser, t dnsmessage.Type) (string, error) {
	switch t {
	case dnsmessage.TypeA:
		r, err := p.AResource()
		return netip.AddrFrom4(r.A).String(), err
	case dnsmessage.TypeAAAA:
		r, err := p.AAAAResource()
		return netip.AddrFrom16(r.AAAA).String(), err
	case dnsmessage.TypeCNAME:
		r, err := p.CNAMEResource()
		return noDot(r.CNAME.String()), err
	case dnsmessage.TypeNS:
		r, err := p.NSResource()
		return noDot(r.NS.String()), err
	case dnsmessage.TypePTR:
		r, err := p.PTRResource()
		return noDot(r.PTR.String()), err
	case dnsmessage.TypeMX:
		r, err := p.MXResource()
		return fmt.Sprintf("%d %s", r.Pref, noDot(r.MX.String())), err
	case dnsmessage.TypeTXT:
		r, err := p.TXTResource()
		return strings.Join(r.TXT, ""), err
	case dnsmessage.TypeSOA:
		r, err := p.SOAResource()
		return fmt.Sprintf("%s %s %d %d %d %d %d", noDot(r.NS.String()), noDot(r.MBox.String()), r.Serial, r.Refresh, r.Retry, r.Expire, r.MinTTL), err
	}
	r, err := p.UnknownResource()
	if err != nil {
		return "", err
	}
	switch t {
	case typeCAA:
		return caaValue(r.Data)
	case typeHTTPS:
		return httpsValue(r.Data)
	}
	return hex.EncodeToString(r.Data), nil
}

var errShortRecord = errors.New("a record is cut")

// caaValue — RFC 8659: flags, the length of the tag, the tag, the value.
func caaValue(b []byte) (string, error) {
	if len(b) < 2 || len(b) < 2+int(b[1]) {
		return "", errShortRecord
	}
	tag := b[2 : 2+int(b[1])]
	return fmt.Sprintf("%d %s %q", b[0], tag, b[2+len(tag):]), nil
}

// svcParams — names of the parameters of an HTTPS record (RFC 9460).
var svcParams = map[uint16]string{0: "mandatory", 1: "alpn", 2: "no-default-alpn", 3: "port", 4: "ipv4hint", 5: "ech", 6: "ipv6hint"}

// httpsValue — `1 . alpn=h2,h3 ipv4hint=192.0.2.1`. The name inside is never
// compressed.
func httpsValue(b []byte) (string, error) {
	if len(b) < 3 {
		return "", errShortRecord
	}
	priority := binary.BigEndian.Uint16(b)
	b = b[2:]
	var labels []string
	for {
		if len(b) == 0 || len(b) < 1+int(b[0]) {
			return "", errShortRecord
		}
		n := int(b[0])
		label := string(b[1 : 1+n])
		b = b[1+n:]
		if n == 0 {
			break
		}
		labels = append(labels, label)
	}
	name := strings.Join(labels, ".")
	if name == "" {
		name = "."
	}
	out := fmt.Sprintf("%d %s", priority, name)
	for len(b) > 0 {
		if len(b) < 4 || len(b) < 4+int(binary.BigEndian.Uint16(b[2:])) {
			return "", errShortRecord
		}
		key := binary.BigEndian.Uint16(b)
		value := b[4 : 4+int(binary.BigEndian.Uint16(b[2:]))]
		b = b[4+len(value):]
		text, known := svcParams[key]
		if !known {
			text = "key" + strconv.Itoa(int(key))
		}
		if v := svcValue(key, value); v != "" {
			text += "=" + v
		}
		out += " " + text
	}
	return out, nil
}

func svcValue(key uint16, b []byte) string {
	var list []string
	switch {
	case key == 1:
		for len(b) > 0 && len(b) >= 1+int(b[0]) {
			list = append(list, string(b[1:1+int(b[0])]))
			b = b[1+int(b[0]):]
		}
	case key == 3 && len(b) == 2:
		return strconv.Itoa(int(binary.BigEndian.Uint16(b)))
	case key == 4 || key == 6:
		size := 4
		if key == 6 {
			size = 16
		}
		for len(b) >= size {
			ip, _ := netip.AddrFromSlice(b[:size])
			list = append(list, ip.String())
			b = b[size:]
		}
	case key == 0:
		for len(b) >= 2 {
			list = append(list, svcParams[binary.BigEndian.Uint16(b)])
			b = b[2:]
		}
	case len(b) > 0:
		return hex.EncodeToString(b)
	}
	return strings.Join(list, ",")
}

// reverseName — the name a PTR record of the address stands at.
func reverseName(ip netip.Addr) string {
	if ip.Is4() {
		b := ip.As4()
		return fmt.Sprintf("%d.%d.%d.%d.in-addr.arpa", b[3], b[2], b[1], b[0])
	}
	b := ip.As16()
	const digits = "0123456789abcdef"
	out := make([]byte, 0, 72)
	for i := len(b) - 1; i >= 0; i-- {
		out = append(out, digits[b[i]&15], '.', digits[b[i]>>4], '.')
	}
	return string(out) + "ip6.arpa"
}
