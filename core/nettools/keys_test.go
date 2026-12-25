package nettools

import (
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
)

// TestKeys — the known pair of RFC 7748 §6.1, a new pair, a UUID; an error never
// quotes what was given.
func TestKeys(t *testing.T) {
	b64 := func(h string) string {
		raw, err := hex.DecodeString(h)
		if err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(raw)
	}
	got, err := WireGuardPublicKey(b64("77076d0a7318a57d3c16c17251b26645df4c2f92ebc0992ac177fba51db92c2a"))
	if want := b64("8520f0098930a754748b7ddcb43ef75a0dbf3a0d26381af4eba4a98eaa9b4e6a"); err != nil || got != want {
		t.Errorf("public key %q, %v, want %q", got, err, want)
	}

	pair, err := NewWireGuardKeys()
	if err != nil {
		t.Fatal(err)
	}
	if public, err := WireGuardPublicKey(pair.PrivateKey); err != nil || public != pair.PublicKey {
		t.Errorf("the pair does not match: %q, %v", public, err)
	}
	raw, _ := base64.StdEncoding.DecodeString(pair.PrivateKey)
	if len(raw) != 32 || raw[0]&7 != 0 || raw[31]&0xc0 != 0x40 {
		t.Error("the private key is not clamped as wg genkey does")
	}
	for _, bad := range []string{"not a key", pair.PrivateKey[:20], pair.PrivateKey + pair.PrivateKey} {
		if _, err := WireGuardPublicKey(bad); err == nil || strings.Contains(err.Error(), bad) {
			t.Errorf("bad key: %v", err)
		}
	}

	id, err := NewUUID()
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id.UUID) {
		t.Errorf("uuid %q, %v", id.UUID, err)
	}
}
