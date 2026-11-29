package oauth

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"
)

func TestNewSecret(t *testing.T) {
	t.Parallel()
	for _, p := range []string{prefixAccess, prefixRefresh, prefixPAT, ""} {
		tok, hash := newSecret(p)
		if !strings.HasPrefix(tok, p) || len(tok) != len(p)+43 {
			t.Errorf("%q: bad token %q", p, tok)
		}
		if want := sha256.Sum256([]byte(tok)); !bytes.Equal(hash, want[:]) {
			t.Errorf("%q: hash is not sha256 of the whole token", p)
		}
	}
	a, _ := newSecret(prefixAccess)
	b, _ := newSecret(prefixAccess)
	if a == b {
		t.Error("two secrets equal")
	}
	c, h := newCode()
	if len(c) != 43 || !bytes.Equal(h, hashSecret(c)) {
		t.Errorf("bad code %q", c)
	}
}
