package nettools

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// Kinds of keys.
const (
	KeyWireGuard = "wireguard"
	KeyUUID      = "uuid"
)

// Keys — the answer of the key tool. The names private_key and uuid are those
// of node bodies: the AI chat hides them from the model by the name.
type Keys struct {
	Kind       string `json:"kind"`
	PrivateKey string `json:"private_key,omitempty"`
	PublicKey  string `json:"public_key,omitempty"`
	UUID       string `json:"uuid,omitempty"`
}

// ErrPrivateKey — the text is not a WireGuard private key. It never quotes the
// text: errors go to the log and to the chat.
var ErrPrivateKey = errors.New("this is not a WireGuard private key: it must be 32 bytes in base64")

// NewWireGuardKeys makes a pair, the private key clamped as `wg genkey` does.
func NewWireGuardKeys() (Keys, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Keys{}, fmt.Errorf("random numbers: %w", err)
	}
	raw[0] &= 248
	raw[31] = raw[31]&127 | 64
	private := base64.StdEncoding.EncodeToString(raw)
	public, err := WireGuardPublicKey(private)
	return Keys{Kind: KeyWireGuard, PrivateKey: private, PublicKey: public}, err
}

// WireGuardPublicKey — the public key of a private one, both base64.
func WireGuardPublicKey(private string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(private))
	if err != nil || len(raw) != 32 {
		return "", ErrPrivateKey
	}
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", ErrPrivateKey
	}
	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

// NewUUID makes a random UUID, version 4.
func NewUUID() (Keys, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return Keys{}, fmt.Errorf("random numbers: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return Keys{Kind: KeyUUID, UUID: fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])}, nil
}
