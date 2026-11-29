package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	argonSaltLen = 16
	argonKeyLen  = 32
)

// argonParams are the argon2id cost parameters of new hashes.
type argonParams struct {
	memory  uint32 // KiB
	time    uint32
	threads uint8
}

// productionArgon is the OWASP baseline.
var productionArgon = argonParams{memory: 19456, time: 2, threads: 1}

// argon holds the parameters HashPassword uses: always productionArgon, except that this package's
// own tests (main_test.go) lower them so that hashing does not dominate their run time.
var argon = func() *atomic.Pointer[argonParams] {
	var p atomic.Pointer[argonParams]
	p.Store(&productionArgon)
	return &p
}()

var b64 = base64.RawStdEncoding

// DummyHash is checked when the account does not exist, so a miss costs the same as a wrong password.
var DummyHash = func() string {
	h, err := HashPassword("dummy password for timing")
	if err != nil {
		panic(err)
	}
	return h
}()

// HashPassword returns a PHC-format argon2id string.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	p := argon.Load()
	key := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memory, p.time, p.threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// CheckPassword verifies password against a PHC string, using the parameters stored in it.
// It errors on a malformed or unsupported hash.
func CheckPassword(hash, password string) (bool, error) {
	errBad := errors.New("invalid password hash")
	p := strings.Split(hash, "$") // "", argon2id, v=19, m=..,t=..,p=.., salt, key
	if len(p) != 6 || p[1] != "argon2id" {
		return false, errBad
	}
	var version int
	var m, t uint32
	var th uint8
	if n, err := fmt.Sscanf(p[2], "v=%d", &version); n != 1 || err != nil || version != argon2.Version {
		return false, errBad
	}
	if n, err := fmt.Sscanf(p[3], "m=%d,t=%d,p=%d", &m, &t, &th); n != 3 || err != nil || m == 0 || t == 0 || th == 0 {
		return false, errBad
	}
	salt, err := b64.DecodeString(p[4])
	if err != nil {
		return false, errBad
	}
	want, err := b64.DecodeString(p[5])
	if err != nil || len(want) == 0 {
		return false, errBad
	}
	got := argon2.IDKey([]byte(password), salt, t, m, th, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// ValidPassword enforces length only (10-256 characters), per NIST SP 800-63B.
func ValidPassword(password string) bool {
	n := utf8.RuneCountInString(password)
	return n >= 10 && n <= 256
}
