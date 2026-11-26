package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const (
	prefixAccess  = "katalog_at_"
	prefixRefresh = "katalog_rt_"
	prefixPAT     = "katalog_pat_"
	prefixDevice  = "katalog_dc_"
)

// newSecret returns prefix + 32 random bytes (base64url, no padding) and the SHA-256 hash that is stored.
func newSecret(prefix string) (token string, hash []byte) {
	token = prefix + randomString()
	return token, hashSecret(token)
}

// newCode returns an unprefixed authorization code and its hash.
func newCode() (code string, hash []byte) { return newSecret("") }

func hashSecret(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func randomString() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	return base64.RawURLEncoding.EncodeToString(b)
}
