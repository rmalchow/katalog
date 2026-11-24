package httpx

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

// InternalOnly guards h with a shared secret sent as "Authorization: Bearer <secret>".
// Both sides are hashed so the comparison is constant-time regardless of length.
func InternalOnly(secret string, h http.Handler) http.Handler {
	want := sha256.Sum256([]byte(secret))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		sum := sha256.Sum256([]byte(got))
		if !ok || subtle.ConstantTimeCompare(sum[:], want[:]) != 1 {
			Error(w, http.StatusUnauthorized, "unauthorized", "internal endpoint: missing or wrong secret")
			return
		}
		h.ServeHTTP(w, r)
	})
}
