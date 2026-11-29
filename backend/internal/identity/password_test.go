package identity

import (
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	useArgon(t, productionArgon) // TestMain lowers the parameters for the other tests
	h, err := HashPassword("correct horse")
	if err != nil || !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("hash %q, %v", h, err)
	}
	if ok, err := CheckPassword(h, "correct horse"); !ok || err != nil {
		t.Fatalf("right password: %v, %v", ok, err)
	}
	if ok, err := CheckPassword(h, "wrong horse"); ok || err != nil {
		t.Fatalf("wrong password: %v, %v", ok, err)
	}
	h2, _ := HashPassword("correct horse")
	if h == h2 {
		t.Fatal("two hashes of one password are equal")
	}
	if ok, err := CheckPassword(DummyHash, "x"); ok || err != nil {
		t.Fatalf("DummyHash: %v, %v", ok, err)
	}
}

func TestCheckPasswordRejectsBadHashes(t *testing.T) {
	t.Parallel()
	for _, h := range []string{
		"", "plain", "$bcrypt$v=19$m=1,t=1,p=1$YQ$YQ", "$argon2id$v=18$m=19456,t=2,p=1$YQ$YQ",
		"$argon2id$v=19$m=x,t=2,p=1$YQ$YQ", "$argon2id$v=19$m=19456,t=2,p=1$!!$YQ",
		"$argon2id$v=19$m=19456,t=2,p=1$YQ", "$argon2id$v=19$m=19456,t=2,p=1$YQ$",
		"$argon2id$v=19$m=0,t=2,p=1$YQ$YQ",
	} {
		if ok, err := CheckPassword(h, "pw"); ok || err == nil {
			t.Errorf("CheckPassword(%q) = %v, %v; want error", h, ok, err)
		}
	}
}

func TestValidPassword(t *testing.T) {
	t.Parallel()
	for n, ok := range map[int]bool{0: false, 9: false, 10: true, 256: true, 257: false} {
		if ValidPassword(strings.Repeat("a", n)) != ok {
			t.Errorf("length %d: want %v", n, ok)
		}
	}
}
