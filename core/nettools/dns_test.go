package nettools

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// fakeZone answers a question in the wire form; nil — says nothing.
func fakeZone(query []byte) []byte {
	var m dnsmessage.Message
	if m.Unpack(query) != nil || len(m.Questions) != 1 {
		return nil
	}
	q := m.Questions[0]
	m.Response = true
	name := func(s string) dnsmessage.Name { return dnsmessage.MustNewName(s) }
	add := func(body dnsmessage.ResourceBody) {
		m.Answers = append(m.Answers, dnsmessage.Resource{
			Header: dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: dnsmessage.ClassINET, TTL: 300}, Body: body,
		})
	}
	unknown := func(data string) { add(&dnsmessage.UnknownResource{Type: q.Type, Data: []byte(data)}) }
	switch q.Name.String() {
	case "gone.example.":
		m.RCode = dnsmessage.RCodeNameError
	case "silent.example.":
		return nil
	case "1.2.0.192.in-addr.arpa.":
		add(&dnsmessage.PTRResource{PTR: name("host.example.")})
	default:
		switch q.Type {
		case dnsmessage.TypeA:
			// The alias comes with the address, as real servers do.
			m.Answers = append(m.Answers, dnsmessage.Resource{
				Header: dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET, TTL: 60},
				Body:   &dnsmessage.CNAMEResource{CNAME: name("edge.example.")},
			})
			add(&dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}})
		case dnsmessage.TypeAAAA:
			add(&dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2001:db8::1").As16()})
		case dnsmessage.TypeMX:
			add(&dnsmessage.MXResource{Pref: 10, MX: name("mx.example.")})
		case dnsmessage.TypeTXT:
			long := strings.Repeat("x", 250)
			add(&dnsmessage.TXTResource{TXT: []string{long, long, long, long}}) // more than a UDP answer
		case dnsmessage.TypeNS:
			add(&dnsmessage.NSResource{NS: name("ns.example.")})
		case dnsmessage.TypeSOA:
			add(&dnsmessage.SOAResource{NS: name("ns.example."), MBox: name("hostmaster.example."), Serial: 7, Refresh: 1, Retry: 2, Expire: 3, MinTTL: 4})
		case typeHTTPS:
			unknown("\x00\x01\x00" + "\x00\x01\x00\x06\x02h2\x02h3" + "\x00\x04\x00\x04\xc0\x00\x02\x01")
		case typeCAA:
			unknown("\x00\x05issueletsencrypt.org")
		case dnsmessage.TypeCNAME:
			m.RCode = dnsmessage.RCodeServerFailure
		}
	}
	out, err := m.Pack()
	if err != nil {
		panic(err)
	}
	return out
}

// fakeDNS serves fakeZone over UDP, cutting long answers, and over TCP.
func fakeDNS(t *testing.T) string {
	t.Helper()
	var pc net.PacketConn
	var ln net.Listener
	// The same port for both: the one free for UDP may be taken for TCP and the other
	// way round. Windows gives ports in a row and reserves whole ranges for one of the
	// two, so the one to choose the port alternates.
	for try := 0; ln == nil || pc == nil; try++ {
		var err error
		if try%2 == 0 {
			if pc, err = net.ListenPacket("udp", "127.0.0.1:0"); err != nil {
				t.Fatal(err)
			}
			if ln, err = net.Listen("tcp", pc.LocalAddr().String()); err != nil {
				_ = pc.Close()
				ln, pc = nil, nil
			}
		} else {
			if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
				t.Fatal(err)
			}
			if pc, err = net.ListenPacket("udp", ln.Addr().String()); err != nil {
				_ = ln.Close()
				ln, pc = nil, nil
			}
		}
		if err != nil && try == 40 {
			t.Fatal(err)
		}
	}

	t.Cleanup(func() { _ = pc.Close(); _ = ln.Close() })
	go func() {
		buf := make([]byte, 4096)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			a := fakeZone(buf[:n])
			if len(a) > 512 {
				a = append([]byte(nil), a[:12]...)
				a[2] |= 2
				copy(a[4:], make([]byte, 8))
			}
			if a != nil {
				_, _ = pc.WriteTo(a, from)
			}
		}
	}()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				var size [2]byte
				if _, err := io.ReadFull(c, size[:]); err != nil {
					return
				}
				q := make([]byte, binary.BigEndian.Uint16(size[:]))
				if _, err := io.ReadFull(c, q); err != nil {
					return
				}
				a := fakeZone(q)
				binary.BigEndian.PutUint16(size[:], uint16(len(a)))
				_, _ = c.Write(append(size[:], a...))
			}()
		}
	}()
	return pc.LocalAddr().String()
}

func valuesOf(a DNSAnswer) string {
	var out []string
	for _, r := range a.Records {
		v := r.Value
		if len(v) > 100 {
			v = v[:3] + "…"
		}
		out = append(out, r.Type+" "+v)
	}
	return strings.Join(out, "; ")
}

// TestDNSRecords — every type is read, by UDP, by TCP when the answer is cut and
// by HTTPS; a type that failed does not hide the others.
func TestDNSRecords(t *testing.T) {
	address := fakeDNS(t)
	https := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/dns-query" || r.Header.Get("Content-Type") != "application/dns-message" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write(fakeZone(q))
	}))
	defer https.Close()

	const want = "CNAME edge.example; A 192.0.2.1; AAAA 2001:db8::1; MX 10 mx.example; TXT xxx…; NS ns.example; " +
		"SOA ns.example hostmaster.example 7 1 2 3 4; HTTPS 1 . alpn=h2,h3 ipv4hint=192.0.2.1; CAA 0 issue \"letsencrypt.org\""
	for _, text := range []string{address, https.URL} {
		server, err := ParseDNSServer(text)
		if err != nil {
			t.Fatal(err)
		}
		if server.client != nil {
			server.client = https.Client()
		}
		got := askAll(context.Background(), server, "site.example", DefaultDNSTypes)
		if got.Outcome != OutcomeOK || valuesOf(got) != want {
			t.Errorf("%s: %s\n%s\nwant %s", text, got.Outcome, valuesOf(got), want)
		}
		if len(got.Failed) != 1 || got.Failed[0] != (DNSFailure{"CNAME", "SERVFAIL"}) {
			t.Errorf("%s: failed %+v", text, got.Failed)
		}
		if got = askAll(context.Background(), server, "gone.example", []string{"A", "MX"}); got.Outcome != OutcomeFailed || got.Error != "NXDOMAIN" {
			t.Errorf("%s: no such name: %+v", text, got)
		}
		server.Close()
	}

	server, _ := ParseDNSServer(address)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	began := time.Now()
	if got := askAll(ctx, server, "silent.example", DefaultDNSTypes); got.Outcome != OutcomeTimeout || time.Since(began) > 3*time.Second {
		t.Errorf("a silent server: %+v after %v", got, time.Since(began))
	}
	for text, plain := range map[string]bool{"1.1.1.1": true, "1.1.1.1:5353": false, "[2001:db8::1]:53": true, "tls://dns.example": false, "https://dns.example": false} {
		if s, err := ParseDNSServer(text); err != nil || s.Plain != plain {
			t.Errorf("%s: %+v, %v", text, s, err)
		}
	}
	for _, text := range []string{"", "dns.example", "1.1.1.1:0", "https://", "ftp://1.1.1.1"} {
		if _, err := ParseDNSServer(text); err == nil {
			t.Errorf("%q is not a DNS server", text)
		}
	}
}

// TestDNSVerdict — different answers alone are not called a replacement; a
// private or a stub address next to a public one and a foreign certificate are.
func TestDNSVerdict(t *testing.T) {
	answer := func(addresses string) DNSAnswer {
		a := absentAnswer(OutcomeOK, "")
		if addresses == "" {
			a.Empty = []string{"A", "AAAA"}
		}
		for _, v := range strings.Fields(addresses) {
			kind := "A"
			if strings.Contains(v, ":") {
				kind = "AAAA"
			}
			a.Records = append(a.Records, DNSRecord{Type: kind, Name: "site.example", Value: v})
		}
		return a
	}
	off := absentAnswer(OutcomeVPNOff, "off")
	cases := []struct {
		about                string
		system, core, server DNSAnswer
		want, signs          string
	}{
		{"the same in another order", answer("192.0.2.1 192.0.2.2"), off, answer("192.0.2.2 192.0.2.1"), VerdictSame, ""},
		{"one family only here", answer("192.0.2.1"), off, answer("192.0.2.1 2001:db8::1"), VerdictSame, ""},
		{"another address of a big site", answer("192.0.2.1"), off, answer("192.0.2.9"), VerdictDifferent, ""},
		{"blocked by an empty answer", answer(""), off, answer("192.0.2.9"), VerdictDifferent, ""},
		{"an office name, private everywhere", answer("10.0.0.1"), off, answer(""), VerdictDifferent, ""},
		{"a private address in place of a public one", answer("10.0.0.1"), off, answer("192.0.2.9"), VerdictSuspicious, "private_address system"},
		{"a stub", answer("127.0.0.1"), off, answer("192.0.2.9"), VerdictSuspicious, "stub_address system"},
		{"a stub everywhere", answer("0.0.0.0"), off, answer("127.0.0.1"), VerdictDifferent, ""},
		{"a foreign certificate", answer("203.0.113.66"), off, answer("192.0.2.9"), VerdictSuspicious, "wrong_certificate system"},
		{"the addresses of the core are its own", answer("198.18.0.4"), answer("198.18.0.4"), answer("192.0.2.9"), VerdictIncomplete, "fakeip system fakeip core"},
		{"one answer", absentAnswer(OutcomeTimeout, "late"), off, answer("192.0.2.9"), VerdictIncomplete, ""},
	}
	for _, c := range cases {
		check := DNSCheck{Target: Target{Name: "site.example"}, cert: func(_ context.Context, _ string, ip netip.Addr) certState {
			if ip.String() == "203.0.113.66" {
				return certWrong
			}
			return certGood
		}}
		r := DNSReport{Name: "site.example"}
		for i, a := range []DNSAnswer{c.system, c.core, c.server} {
			a.Source = []string{SourceSystem, SourceCore, SourceServer}[i]
			r.Answers = append(r.Answers, a)
		}
		check.judge(context.Background(), &r)
		var signs []string
		for _, s := range r.Signs {
			signs = append(signs, s.Code+" "+s.Source)
		}
		if r.Verdict != c.want || strings.Join(signs, " ") != c.signs {
			t.Errorf("%s: %s %v, want %s %q", c.about, r.Verdict, signs, c.want, c.signs)
		}
	}
}

// TestDNSReport — without the VPN the other two answers stay; an address is asked
// by its reverse name; plain requests under the VPN are marked.
func TestDNSReport(t *testing.T) {
	server, err := ParseDNSServer(fakeDNS(t))
	if err != nil {
		t.Fatal(err)
	}
	system := func(ctx context.Context, name string, types []string) DNSAnswer {
		return askAll(ctx, server, name, types)
	}
	target, _ := ParseTarget("site.example")
	check := DNSCheck{
		Target: target, Types: []string{"A"}, Server: server, ServerText: server.Text, ServerPlain: true,
		CoreOutcome: OutcomeVPNOff, CoreError: "off", system: system,
	}
	got := check.Run(context.Background())
	if got.Outcome != OutcomeOK || got.Verdict != VerdictSame || got.Answers[1].Outcome != OutcomeVPNOff || got.Answers[2].Intercepted {
		t.Errorf("VPN off: %+v", got)
	}
	check.VPNTakesDNS = true
	if got = check.Run(context.Background()); !got.Answers[0].Intercepted || !got.Answers[2].Intercepted {
		t.Errorf("the core takes plain requests over: %+v", got.Answers)
	}
	check.SystemPast = true
	if got = check.Run(context.Background()); got.Answers[0].Intercepted || !got.Answers[2].Intercepted {
		t.Errorf("the system is asked past the VPN: %+v", got.Answers)
	}
	// Nothing of the name leaves past the VPN unless it is asked for.
	quiet := check
	quiet.SkipSystem, quiet.SkipCert = true, true
	quiet.system = func(context.Context, string, []string) DNSAnswer { t.Error("the system was asked"); return DNSAnswer{} }
	quiet.cert = func(context.Context, string, netip.Addr) certState {
		t.Error("the site was opened")
		return certUnknown
	}
	quiet.Core = func(context.Context, string, []string) DNSAnswer {
		a := absentAnswer(OutcomeOK, "")
		a.Records = []DNSRecord{{Type: "A", Value: "203.0.113.7"}}
		return a
	}
	if got = quiet.Run(context.Background()); got.Outcome != OutcomeOK || got.Answers[0].Outcome != OutcomeNotAsked || got.Answers[0].Error != "" || got.Verdict != VerdictDifferent {
		t.Errorf("quiet: %+v", got)
	}
	check.Target, _ = ParseTarget("192.0.2.1")
	if got = check.Run(context.Background()); valuesOf(got.Answers[2]) != "PTR host.example" || got.Name != "192.0.2.1" {
		t.Errorf("reverse: %+v", got)
	}
}
