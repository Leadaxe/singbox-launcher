package nettools

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// ClockLimit — a bigger difference breaks a part of the servers: Shadowsocks
// 2022 takes 30 seconds.
const ClockLimit = 30 * time.Second

// Sources of the exact time.
const (
	ClockNTP   = "ntp"
	ClockHTTPS = "https"
)

// NTPServers — who is asked for the exact time; the first valid answer counts.
var NTPServers = []string{"time.cloudflare.com", "time.google.com", "pool.ntp.org"}

// ClockSites — asked by the Date header of HTTPS when no NTP server answered.
var ClockSites = []string{"https://www.cloudflare.com/cdn-cgi/trace", "https://www.google.com/generate_204", "https://yandex.ru/"}

const (
	ntpTimeout        = 3 * time.Second
	clockHTTPSTimeout = 6 * time.Second
	// httpsPrecision — the Date header has whole seconds.
	httpsPrecision = time.Second
)

// Clock — the answer of the exact time tool. nil — not known.
type Clock struct {
	Outcome    string  `json:"outcome"`
	DeviceTime string  `json:"device_time"`
	ExactTime  *string `json:"exact_time"`
	// OffsetMs — the device minus the exact time: below zero the clock is slow.
	OffsetMs    *int64 `json:"offset_ms"`
	PrecisionMs *int64 `json:"precision_ms"`
	Source      string `json:"source"`
	Server      string `json:"server"`
	Zone        string `json:"zone"`
	ZoneOffsetS int    `json:"zone_offset_s"`
	LimitMs     int64  `json:"limit_ms"`
	WithinLimit *bool  `json:"within_limit"`
	Advice      string `json:"advice"`
	Error       string `json:"error"`
}

// ClockCheck — whom to ask; the zero value asks NTPServers and ClockSites.
type ClockCheck struct {
	// Server — an own NTP server instead of the list; the sites are not asked then.
	Server string

	ntp, sites []string
	roots      *x509.CertPool
	now        func() time.Time
}

type clockReading struct {
	source, server    string
	offset, precision time.Duration
	at                time.Time // the device clock at the reading
}

// Run asks for the exact time. It never sets the clock.
func (c ClockCheck) Run(ctx context.Context) Clock {
	if c.now == nil {
		c.now = time.Now
	}
	if c.ntp == nil {
		c.ntp = NTPServers
	}
	if c.sites == nil {
		c.sites = ClockSites
	}
	if c.Server = strings.TrimSpace(c.Server); c.Server != "" {
		c.ntp, c.sites = []string{c.Server}, nil
	}

	r, err := firstReading(ctx, ntpTimeout, c.ntp, c.askNTP)
	if err != nil && len(c.sites) > 0 {
		var httpsErr error
		if r, httpsErr = firstReading(ctx, clockHTTPSTimeout, c.sites, c.askHTTPS); httpsErr != nil {
			err = fmt.Errorf("NTP: %v; HTTPS: %w", err, httpsErr)
		} else {
			err = nil
		}
	}

	device := r.at
	if err != nil {
		device = c.now()
	}
	const layout = "2006-01-02T15:04:05.000Z07:00"
	out := Clock{Outcome: outcomeOf(ctx, err), DeviceTime: device.Format(layout), LimitMs: ClockLimit.Milliseconds()}
	out.Zone, out.ZoneOffsetS = device.Zone()
	if err != nil {
		out.Outcome, out.Error = OutcomeFailed, err.Error()
		out.Advice = "No time server answered. Check the network and repeat the check."
		return out
	}
	exact := device.Add(-r.offset).Format(layout)
	offset, precision := r.offset.Milliseconds(), r.precision.Milliseconds()
	within := r.offset <= ClockLimit && r.offset >= -ClockLimit
	out.ExactTime, out.OffsetMs, out.PrecisionMs, out.WithinLimit = &exact, &offset, &precision, &within
	out.Source, out.Server = r.source, r.server
	out.Advice = "The clock is right."
	if !within {
		out.Advice = "A part of the servers will not connect with this clock: Shadowsocks 2022 allows 30 seconds. " + ClockFix(runtime.GOOS)
	}
	return out
}

// ClockFix — how to set the clock right on the system.
func ClockFix(goos string) string {
	switch goos {
	case "darwin":
		return "Open System Settings → General → Date & Time and turn on “Set time and date automatically”. On macOS 12 and older: System Preferences → Date & Time."
	case "windows":
		return "Open Settings → Time & language → Date & time, turn on “Set time automatically” and press “Sync now”. On Windows 7: Control Panel → Date and Time → Internet Time."
	}
	return "Turn on time synchronization: timedatectl set-ntp true."
}

// firstReading asks everyone at once and takes the first valid answer.
func firstReading(ctx context.Context, limit time.Duration, servers []string, ask func(context.Context, string) (clockReading, error)) (clockReading, error) {
	if len(servers) == 0 {
		return clockReading{}, errors.New("nobody to ask")
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	type answer struct {
		clockReading
		err error
	}
	answers := make(chan answer, len(servers))
	for _, server := range servers {
		go func(server string) {
			r, err := ask(ctx, server)
			answers <- answer{r, err}
		}(server)
	}
	var first error
	for range servers {
		a := <-answers
		if a.err == nil {
			return a.clockReading, nil
		}
		if first == nil {
			first = a.err
		}
	}
	return clockReading{}, first
}

// ntpEpoch — 1970 in the seconds of NTP, which count from 1900.
const ntpEpoch = 2208988800

// ntpTime — a timestamp of NTP. The seconds overflow in 2036: a number from
// before 1970 belongs to the next era.
func ntpTime(b []byte) time.Time {
	sec, frac := int64(binary.BigEndian.Uint32(b)), int64(binary.BigEndian.Uint32(b[4:]))
	if sec < ntpEpoch {
		sec += 1 << 32
	}
	return time.Unix(sec-ntpEpoch, frac*int64(time.Second)>>32)
}

// askNTP — one SNTP exchange (RFC 4330).
func (c ClockCheck) askNTP(ctx context.Context, server string) (clockReading, error) {
	address := server
	if _, _, err := net.SplitHostPort(server); err != nil {
		address = net.JoinHostPort(strings.Trim(server, "[]"), "123")
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "udp", address)
	if err != nil {
		return clockReading{}, err
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return clockReading{}, err
		}
	}
	// A cancelled request does not wait for the deadline of the connection.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()

	request := make([]byte, 48)
	request[0] = 4<<3 | 3 // version 4, client
	// A random number instead of the device time: it comes back in the answer and
	// tells it from a stranger's one.
	if _, err := rand.Read(request[40:48]); err != nil {
		return clockReading{}, err
	}
	sent := c.now()
	began := time.Now()
	if _, err := conn.Write(request); err != nil {
		return clockReading{}, err
	}
	answer := make([]byte, 128)
	for {
		n, err := conn.Read(answer)
		if err != nil {
			return clockReading{}, fmt.Errorf("%s: %w", server, err)
		}
		if n < 48 || string(answer[24:32]) != string(request[40:48]) {
			continue
		}
		break
	}
	// The way there and back is measured by the monotonic clock.
	trip := time.Since(began)
	leap, mode, stratum := answer[0]>>6, answer[0]&7, answer[1]
	if mode != 4 || stratum == 0 || stratum > 15 || leap == 3 {
		return clockReading{}, fmt.Errorf("%s: the server does not know the time", server)
	}
	received, transmitted := ntpTime(answer[32:]), ntpTime(answer[40:])
	got := sent.Add(trip)
	offset := (sent.Sub(received) + got.Sub(transmitted)) / 2
	precision := (trip - transmitted.Sub(received)) / 2
	if precision < time.Millisecond {
		precision = time.Millisecond
	}
	return clockReading{source: ClockNTP, server: server, offset: offset, precision: precision, at: got}, nil
}

// askHTTPS — the Date header of a site.
func (c ClockCheck) askHTTPS(ctx context.Context, site string) (clockReading, error) {
	var leaf *x509.Certificate
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, site, nil)
	if err != nil {
		return clockReading{}, err
	}
	transport := &http.Transport{
		DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			// The usual check goes by the clock of the device: a wrong clock would
			// refuse a right certificate exactly when this is needed.
			InsecureSkipVerify: true,
			VerifyConnection: func(cs tls.ConnectionState) error {
				leaf = cs.PeerCertificates[0]
				// Not cs.ServerName: it is empty for an address without a name.
				return verifyChain(cs.PeerCertificates, request.URL.Hostname(), c.roots)
			},
		},
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	sent := c.now()
	began := time.Now()
	response, err := client.Do(request)
	if err != nil {
		return clockReading{}, err
	}
	trip := time.Since(began)
	_ = response.Body.Close()
	exact, err := http.ParseTime(response.Header.Get("Date"))
	if err != nil {
		return clockReading{}, fmt.Errorf("%s: no Date in the answer", request.URL.Host)
	}
	if leaf == nil || exact.Before(leaf.NotBefore) || exact.After(leaf.NotAfter) {
		return clockReading{}, fmt.Errorf("%s: the certificate is not valid at the time in the answer", request.URL.Host)
	}
	got := sent.Add(trip)
	// Date is written close to the end of the exchange and has no fraction.
	return clockReading{
		source: ClockHTTPS, server: request.URL.Hostname(),
		offset: got.Sub(exact.Add(httpsPrecision / 2)), precision: httpsPrecision, at: got,
	}, nil
}

// verifyChain checks a certificate without the clock of the device: at the middle
// of its own term. roots nil — those of the system.
func verifyChain(chain []*x509.Certificate, name string, roots *x509.CertPool) error {
	if len(chain) == 0 {
		return errors.New("no certificate")
	}
	leaf := chain[0]
	options := x509.VerifyOptions{
		DNSName: name, Roots: roots, Intermediates: x509.NewCertPool(),
		CurrentTime: leaf.NotBefore.Add(leaf.NotAfter.Sub(leaf.NotBefore) / 2),
	}
	for _, c := range chain[1:] {
		options.Intermediates.AddCert(c)
	}
	_, err := leaf.Verify(options)
	return err
}
