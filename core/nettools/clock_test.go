package nettools

import (
	"context"
	"crypto/x509"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeNTP — a server whose clock differs from the device by shift; silent — it
// takes the question and says nothing.
func fakeNTP(t *testing.T, shift time.Duration, silent bool) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	stamp := func(b []byte, at time.Time) {
		binary.BigEndian.PutUint32(b, uint32(at.Unix()+ntpEpoch))
		binary.BigEndian.PutUint32(b[4:], uint32(int64(at.Nanosecond())<<32/int64(time.Second)))
	}
	go func() {
		buf := make([]byte, 128)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 48 || silent {
				continue
			}
			out := make([]byte, 48)
			out[0], out[1] = 4<<3|4, 2
			copy(out[24:32], buf[40:48])
			stamp(out[32:], time.Now().Add(shift))
			stamp(out[40:], time.Now().Add(shift))
			// A stranger's answer first: it must be passed over.
			alien := append([]byte(nil), out...)
			alien[24]++
			stamp(alien[40:], time.Now().Add(100*time.Hour))
			_, _ = pc.WriteTo(alien, from)
			_, _ = pc.WriteTo(out, from)
		}
	}()
	return pc.LocalAddr().String()
}

// TestClock — the difference of the clock by NTP and, without it, by the Date of
// a site; a wrong device clock does not refuse the certificate of the site.
func TestClock(t *testing.T) {
	siteTime := time.Now()
	site := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Date", siteTime.UTC().Format(http.TimeFormat))
	}))
	site.StartTLS()
	defer site.Close()
	roots := x509.NewCertPool()
	roots.AddCert(site.Certificate())

	near := func(t *testing.T, got Clock, want, slack time.Duration) {
		t.Helper()
		if got.Outcome != OutcomeOK || got.OffsetMs == nil {
			t.Fatalf("no reading: %+v", got)
		}
		if d := time.Duration(*got.OffsetMs)*time.Millisecond - want; d > slack || d < -slack {
			t.Errorf("offset %d ms, want about %v", *got.OffsetMs, want)
		}
	}

	t.Run("ntp", func(t *testing.T) {
		got := ClockCheck{Server: fakeNTP(t, 42*time.Second, false)}.Run(context.Background())
		near(t, got, -42*time.Second, 500*time.Millisecond)
		if got.Source != ClockNTP || *got.WithinLimit || got.ExactTime == nil || !strings.Contains(got.Advice, "30 seconds") {
			t.Errorf("a slow clock: %+v", got)
		}
		got = ClockCheck{Server: fakeNTP(t, -2*time.Second, false)}.Run(context.Background())
		near(t, got, 2*time.Second, 500*time.Millisecond)
		if !*got.WithinLimit {
			t.Errorf("two seconds are within the limit: %+v", got)
		}
	})
	t.Run("silent server does not stop the others", func(t *testing.T) {
		began := time.Now()
		got := ClockCheck{ntp: []string{fakeNTP(t, 0, true), fakeNTP(t, 0, false)}, sites: []string{}}.Run(context.Background())
		near(t, got, 0, 500*time.Millisecond)
		if time.Since(began) > ntpTimeout {
			t.Error("the first answer must be enough")
		}
	})
	t.Run("https when the device clock is years behind", func(t *testing.T) {
		behind := -20 * 365 * 24 * time.Hour
		c := ClockCheck{
			ntp: []string{fakeNTP(t, 0, true)}, sites: []string{site.URL}, roots: roots,
			now: func() time.Time { return time.Now().Add(behind) },
		}
		siteTime = time.Now()
		got := c.Run(context.Background())
		near(t, got, behind, ntpTimeout+3*time.Second)
		if got.Source != ClockHTTPS || *got.PrecisionMs != 1000 || *got.WithinLimit {
			t.Errorf("https: %+v", got)
		}
	})
	t.Run("a foreign certificate is not trusted", func(t *testing.T) {
		got := ClockCheck{ntp: []string{fakeNTP(t, 0, true)}, sites: []string{site.URL}, roots: x509.NewCertPool()}.Run(context.Background())
		if got.Outcome != OutcomeFailed || got.OffsetMs != nil || got.WithinLimit != nil || got.Error == "" {
			t.Errorf("nobody answered: %+v", got)
		}
	})
}

// TestNTPTimeAfter2036 — the counter of seconds starts again in 2036.
func TestNTPTimeAfter2036(t *testing.T) {
	b := make([]byte, 8)
	want := time.Date(2040, 1, 2, 3, 4, 5, 0, time.UTC)
	binary.BigEndian.PutUint32(b, uint32(want.Unix()+ntpEpoch))
	if got := ntpTime(b); !got.Equal(want) {
		t.Errorf("got %v, want %v", got.UTC(), want)
	}
}
