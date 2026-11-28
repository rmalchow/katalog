package ai

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"log/slog"
)

// sealVersion is the format byte in front of every ciphertext.
const sealVersion = 0x01

// sealAAD binds a ciphertext to its purpose: copied into another column it would not open.
var sealAAD = []byte("katalog/ai_api_key/v1")

var errSealed = errors.New("ai: stored key cannot be opened with KATALOG_SECRETS_KEY")

// Seal encrypts plaintext with AES-256-GCM under key (32 bytes): 0x01 ‖ nonce(12) ‖ ciphertext+tag.
// A fresh random nonce per call makes two seals of one plaintext differ (ai-provider design.md Decision 5).
func Seal(key, plaintext []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 1+gcm.NonceSize(), 1+gcm.NonceSize()+len(plaintext)+gcm.Overhead())
	out[0] = sealVersion
	if _, err := rand.Read(out[1:]); err != nil {
		return nil, err
	}
	return gcm.Seal(out, out[1:1+gcm.NonceSize()], plaintext, sealAAD), nil
}

// Open decrypts a Seal output; a wrong key, another format or a tampered ciphertext fail.
func Open(key, sealed []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < 1+gcm.NonceSize()+gcm.Overhead() || sealed[0] != sealVersion {
		return nil, errSealed
	}
	n := 1 + gcm.NonceSize()
	pt, err := gcm.Open(nil, sealed[1:n], sealed[n:], sealAAD)
	if err != nil {
		return nil, errSealed
	}
	return pt, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("ai: secrets key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// secret holds a provider key in memory; every way of printing it shows [redacted].
type secret string

const redacted = "[redacted]"

func (secret) String() string               { return redacted }
func (secret) GoString() string             { return redacted }
func (secret) LogValue() slog.Value         { return slog.StringValue(redacted) }
func (secret) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }
func (s secret) reveal() string             { return string(s) }

// last4 is what responses and history show of a key.
func last4(key string) string {
	r := []rune(key)
	if len(r) < 8 { // a key this short would be half revealed
		return ""
	}
	return string(r[len(r)-4:])
}
