package certpin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"singbox-launcher/core/config/registry"
)

// TestFetchPinMatchesRegistry — отпечаток из рукопожатия = SHA-256 от SPKI
// листа и проходит item_pattern `tls.peer_fingerprint` openconnect; адрес
// разбирается во всех формах поля `server`.
func TestFetchPinMatchesRegistry(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	leaf := srv.Certificate()
	sum := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
	want := "pin-sha256:" + base64.StdEncoding.EncodeToString(sum[:])

	addr := srv.Listener.Addr().String()
	for _, server := range []string{addr, "https://" + addr + "/remote/login"} {
		info, err := Fetch(context.Background(), server, "example.com")
		if err != nil {
			t.Fatalf("Fetch(%q): %v", server, err)
		}
		if info.Pin != want {
			t.Fatalf("Fetch(%q) pin = %q, want %q", server, info.Pin, want)
		}
		if !info.NotAfter.Equal(leaf.NotAfter) {
			t.Fatalf("NotAfter = %v, want %v", info.NotAfter, leaf.NotAfter)
		}
	}

	reg, err := registry.Load()
	if err != nil {
		t.Fatal(err)
	}
	f, ok := reg.Field("openconnect", "tls.peer_fingerprint")
	if !ok || f.ItemPattern == "" {
		t.Fatal("openconnect tls.peer_fingerprint: no item_pattern in registry")
	}
	if !regexp.MustCompile(f.ItemPattern).MatchString(want) {
		t.Fatalf("pin %q does not match registry item_pattern", want)
	}

	if _, err := Fetch(context.Background(), "  ", ""); KindOf(err) != KindNoAddress {
		t.Fatalf("empty server: kind %v, err %v", KindOf(err), err)
	}

	for in, exp := range map[string]Target{
		"vpn.example.com":               {"vpn.example.com", 443},
		"vpn.example.com:8443":          {"vpn.example.com", 8443},
		"https://vpn.example.com/login": {"vpn.example.com", 443},
		"https://vpn.example.com:4443":  {"vpn.example.com", 4443},
		"[2001:db8::1]:444":             {"2001:db8::1", 444},
		"2001:db8::1":                   {"2001:db8::1", 443},
		"vpn.example.com:42319/remote":  {"vpn.example.com", 42319},
	} {
		got, ok := ParseTarget(in)
		if !ok || got != exp {
			t.Fatalf("ParseTarget(%q) = %v %v, want %v", in, got, ok, exp)
		}
	}
	for _, bad := range []string{"", "host:0", "host:abc", "https://", "a b"} {
		if _, ok := ParseTarget(bad); ok {
			t.Fatalf("ParseTarget(%q) accepted", bad)
		}
	}
}
