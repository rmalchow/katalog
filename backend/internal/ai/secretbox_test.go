package ai

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

var serverKey = bytes.Repeat([]byte{7}, 32)

const plainKey = "test-key-not-real-4f2a"

func TestSealOpenRoundTrip(t *testing.T) {
	t.Parallel()
	a, err := Seal(serverKey, []byte(plainKey))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Seal(serverKey, []byte(plainKey))
	if bytes.Equal(a, b) {
		t.Fatal("two seals of one key are equal")
	}
	if a[0] != 0x01 || bytes.Contains(a, []byte(plainKey)) {
		t.Fatal("format or plaintext visible")
	}
	pt, err := Open(serverKey, a)
	if err != nil || string(pt) != plainKey {
		t.Fatal(err, string(pt))
	}
}

func TestOpenFails(t *testing.T) {
	t.Parallel()
	sealed, _ := Seal(serverKey, []byte(plainKey))
	other := bytes.Repeat([]byte{8}, 32)
	if _, err := Open(other, sealed); err == nil {
		t.Fatal("opened with a wrong server key")
	}
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 1
	if _, err := Open(serverKey, tampered); err == nil {
		t.Fatal("opened a tampered ciphertext")
	}
	wrongVersion := append([]byte{0x02}, sealed[1:]...)
	if _, err := Open(serverKey, wrongVersion); err == nil {
		t.Fatal("opened another format")
	}
	if _, err := Open(serverKey, sealed[:5]); err == nil {
		t.Fatal("opened a short ciphertext")
	}
	if _, err := Seal([]byte("short"), []byte(plainKey)); err == nil {
		t.Fatal("sealed with a short server key")
	}
}

func TestSecretNeverPrinted(t *testing.T) {
	t.Parallel()
	s := secret(plainKey)
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	log.Info("x", "key", s, "struct", struct{ K secret }{s})
	out := buf.String() + fmt.Sprintf("%v %+v %#v %s", s, s, s, s) + fmt.Sprint(struct{ K secret }{s})
	if strings.Contains(out, plainKey) {
		t.Fatalf("secret printed: %s", out)
	}
	if s.reveal() != plainKey {
		t.Fatal("reveal")
	}
	if last4(plainKey) != "4f2a" || last4("abc") != "" {
		t.Fatal("last4")
	}
}
