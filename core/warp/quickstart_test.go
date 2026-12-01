package warp

import (
	"context"
	"encoding/binary"
	"io"
	"math/rand"
	"net"
	"strings"
	"testing"
	"time"
)

// TestWarpQuickStartRegistrationAndCandidates — SPEC 191: кандидаты (10, №1 —
// умолчания, без повторов), разрез ClientHello на две записи без потери байт и
// порядок попыток регистрации P24 с разбором по стадиям.
func TestWarpQuickStartRegistrationAndCandidates(t *testing.T) {
	rng := rand.New(rand.NewSource(1))

	wg := &Account{PrivateKey: "cHJpdmF0ZWtleXByaXZhdGVrZXlwcml2YXRla2V5MDA=", PeerPublic: "cGVlcg==", ClientV4: "172.16.0.2"}
	awg, err := AWGCandidates(wg, rng)
	if err != nil {
		t.Fatal(err)
	}
	mq := &MasqueAccount{PrivateKeyDER: "cHJpdg==", ServerPubDER: "cHVi", ClientV4: "172.16.0.2/32"}
	masque, err := MasqueCandidates(mq, rng)
	if err != nil {
		t.Fatal(err)
	}
	for name, cands := range map[string][]Candidate{"awg": awg, "masque": masque} {
		if len(cands) != CandidatesPerTransport {
			t.Fatalf("%s: %d candidates, want %d", name, len(cands), CandidatesPerTransport)
		}
		seen := map[string]bool{}
		for i, c := range cands {
			if c.Index != i+1 {
				t.Fatalf("%s: index %d at %d", name, c.Index, i)
			}
			k := c.Addr + "|" + c.Domain
			if seen[k] {
				t.Fatalf("%s: duplicate candidate %s", name, k)
			}
			seen[k] = true
		}
	}
	if awg[0].Addr != "162.159.192.1:2408" || awg[0].Domain != "www.microsoft.com" {
		t.Fatalf("awg #1 = %s %s", awg[0].Addr, awg[0].Domain)
	}
	if !strings.Contains(awg[0].URI, "keepalive=25") || !strings.Contains(awg[0].URI, "jc=4") {
		t.Fatalf("awg #1 uri lacks keepalive/junk: %s", awg[0].URI)
	}
	if masque[0].Addr != "162.159.198.2:443" || masque[0].Domain != "www.microsoft.com" {
		t.Fatalf("masque #1 = %s %s", masque[0].Addr, masque[0].Domain)
	}

	// Разрез ClientHello: две записи, содержимое то же.
	hello := []byte{0x16, 0x03, 0x01, 0, 0}
	payload := []byte("\x01\x00\x00\x30...api.cloudflareclient.com...rest-of-hello")
	binary.BigEndian.PutUint16(hello[3:5], uint16(len(payload)))
	hello = append(hello, payload...)
	out, ok := splitClientHello(hello, "api.cloudflareclient.com")
	if !ok {
		t.Fatal("split refused")
	}
	recs := readRecords(t, out)
	if len(recs) != 2 || string(recs[0])+string(recs[1]) != string(payload) {
		t.Fatalf("split records = %q", recs)
	}

	// P24: хост 1 — TCP отказ (закрытый порт), хост 2 — TCP есть, после
	// ClientHello тишина → второй круг только по хосту 2, с разбиением.
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedAddr := closed.Addr().String()
	_ = closed.Close()
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()
	firstRecords := make(chan int, 4)
	go func() {
		for {
			c, err := silent.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
				buf := make([]byte, 64<<10)
				n, _ := io.ReadAtLeast(c, buf, 5)
				firstRecords <- countRecords(buf[:n])
				time.Sleep(2 * time.Second)
			}(c)
		}
	}()

	oldTLS := regTLSTimeout
	regTLSTimeout = 500 * time.Millisecond
	defer func() { regTLSTimeout = oldTLS }()

	hosts := []string{"https://" + closedAddr, "https://" + silent.Addr().String()}
	rep, err := RegisterViaHosts(context.Background(), hosts, func(ctx context.Context, c *Client) error {
		_, e := c.Register(ctx, RegisterOptions{})
		return e
	})
	if err == nil {
		t.Fatal("registration unexpectedly succeeded")
	}
	if len(rep.Attempts) != 3 {
		t.Fatalf("attempts = %+v", rep.Attempts)
	}
	want := []struct {
		split bool
		stage string
	}{{false, StageTCP}, {false, StageTLS}, {true, StageTLS}}
	for i, w := range want {
		a := rep.Attempts[i]
		if a.Split != w.split || a.Stage != w.stage {
			t.Fatalf("attempt %d = %+v, want split=%v stage=%s", i, a, w.split, w.stage)
		}
	}
	if rep.Attempts[2].Host != rep.Attempts[1].Host {
		t.Fatalf("split round went to %s", rep.Attempts[2].Host)
	}
	if rep.AllTLS || rep.Bypassed {
		t.Fatalf("AllTLS=%v Bypassed=%v", rep.AllTLS, rep.Bypassed)
	}
	if got := []int{<-firstRecords, <-firstRecords}; got[0] != 1 || got[1] != 2 {
		t.Fatalf("records in first write: normal=%d split=%d, want 1 and 2", got[0], got[1])
	}
}

func readRecords(t *testing.T, b []byte) [][]byte {
	t.Helper()
	var out [][]byte
	for len(b) >= 5 {
		n := int(binary.BigEndian.Uint16(b[3:5]))
		if len(b) < 5+n {
			t.Fatalf("short record")
		}
		out = append(out, b[5:5+n])
		b = b[5+n:]
	}
	return out
}

// countRecords — число целых TLS-записей handshake в начале буфера.
func countRecords(b []byte) int {
	n := 0
	for len(b) >= 5 && b[0] == 0x16 {
		l := int(binary.BigEndian.Uint16(b[3:5]))
		if len(b) < 5+l {
			break
		}
		n++
		b = b[5+l:]
	}
	return n
}
