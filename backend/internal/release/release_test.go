package release

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKindOf(t *testing.T) {
	for v, want := range map[string]Kind{
		"v0.4.0":                               KindRelease,
		"v1.2.3-rc.1":                          KindRelease,
		"v1.2":                                 KindUnknown,
		"v1.2.3+meta":                          KindUnknown,
		"v01.2.3":                              KindUnknown,
		"v1.2.3-01":                            KindUnknown,
		"v0.0.0-20261201120000-abcdef123456":   KindUnknown, // module pseudo-version
		"v0.3.1-0.20261201120000-abcdef123456": KindUnknown,
		"dev-20261125T101200-a1b2c3d":          KindDev,
		"dev-20261125T101200-a1b2c3d-dirty":    KindDev,
		"dev":                                  KindUnknown,
		"":                                     KindUnknown,
	} {
		if got := KindOf(v); got != want {
			t.Errorf("KindOf(%q) = %s, want %s", v, got, want)
		}
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"v0.4.0", "v0.3.10", 1},
		{"v0.3.10", "v0.3.9", 1},
		{"v0.3.10", "v0.4.0", -1},
		{"v0.4.0", "v0.4.0-rc.2", 1},
		{"v0.4.0-rc.2", "v0.4.0-rc.1", 1},
		{"v0.4.0-rc.10", "v0.4.0-rc.9", 1},
		{"v0.4.0-alpha", "v0.4.0-1", 1},     // alphanumeric above numeric
		{"v0.4.0-rc.1.x", "v0.4.0-rc.1", 1}, // longer list above
		{"v1.0.0", "v1.0.0", 0},
		{"v10.0.0", "v9.9.9", 1},
		{"dev-20261201T153300-a1b2c3d-dirty", "dev-20261201T140512-a1b2c3d", 1},
		{"dev-20261201T140512-a1b2c3d", "dev-20261201T140512-ffffff0", 0},
	} {
		got, err := Compare(c.a, c.b)
		if err != nil || got != c.want {
			t.Errorf("Compare(%q, %q) = %d, %v; want %d", c.a, c.b, got, err, c.want)
		}
	}
	if _, err := Compare("v0.4.0", "dev-20261201T140512-a1b2c3d"); err == nil {
		t.Error("kinds mixed without error")
	}
	if _, err := Compare("dev", "v0.4.0"); err == nil {
		t.Error("unknown version ordered")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		running, target string
		kind            Kind
		want            bool
		err             bool
	}{
		{"v0.3.0", "v0.4.0", KindRelease, true, false},
		{"v0.4.0", "v0.4.0", KindRelease, false, false},
		{"v0.4.0", "v0.3.0", KindRelease, false, false},
		{"dev", "dev-20261201T140512-a1b2c3d", KindDev, true, false},
		{"v0.0.0-20261201120000-abcdef123456", "v0.1.0", KindRelease, true, false},
		{"v0.3.0", "dev-20261201T140512-a1b2c3d", KindRelease, false, true},
		{"dev-20261201T140512-a1b2c3d", "v0.4.0", KindDev, false, true},
	} {
		got, err := Newer(c.running, c.target, c.kind)
		if got != c.want || (err != nil) != c.err {
			t.Errorf("Newer(%q, %q, %s) = %v, %v", c.running, c.target, c.kind, got, err)
		}
	}
}

func newKey(t *testing.T, id string) (PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return PublicKey{ID: id, Key: pub}, priv
}

func TestVerify(t *testing.T) {
	k1, p1 := newKey(t, "katalog-release-1")
	k2, p2 := newKey(t, "katalog-release-2")
	_, pEvil := newKey(t, "evil-1")
	m := []byte(`{"format":1}` + "\n")
	trusted := []PublicKey{k1}

	if id, err := Verify(m, []byte(SignLine("katalog-release-1", p1, m)+"\n"), trusted); err != nil || id != "katalog-release-1" {
		t.Errorf("valid: %q %v", id, err)
	}
	// Two lines: one by a key not trusted, then a valid one.
	two := SignLine("katalog-release-2", p2, m) + "\n" + SignLine("katalog-release-1", p1, m) + "\n"
	if id, err := Verify(m, []byte(two), trusted); err != nil || id != "katalog-release-1" {
		t.Errorf("two lines: %q %v", id, err)
	}
	// Comments and blank lines are skipped.
	if _, err := Verify(m, []byte("# comment\n\n"+SignLine("katalog-release-1", p1, m)), trusted); err != nil {
		t.Errorf("comments: %v", err)
	}
	// Only an unknown id.
	_, err := Verify(m, []byte(SignLine("evil-1", pEvil, m)), trusted)
	var ve *VerifyError
	if !errors.As(err, &ve) || strings.Join(ve.Found, ",") != "evil-1" || strings.Join(ve.Trusted, ",") != "katalog-release-1" {
		t.Errorf("unknown id: %v", err)
	}
	if err.Error() != "signed by evil-1; this build trusts katalog-release-1" {
		t.Errorf("message %q", err)
	}
	// A lying id: signed by evil, named release-1.
	if _, err := Verify(m, []byte(SignLine("katalog-release-1", pEvil, m)), trusted); err == nil {
		t.Error("lying id accepted")
	}
	// Tampered manifest.
	tampered := append(bytes.Clone(m), ' ')
	if _, err := Verify(tampered, []byte(SignLine("katalog-release-1", p1, m)), trusted); err == nil {
		t.Error("tampered manifest accepted")
	}
	// Bad base64 and a 63-byte signature.
	if _, err := Verify(m, []byte("katalog-release-1 !!!notbase64"), trusted); err == nil {
		t.Error("bad base64 accepted")
	}
	short := "katalog-release-1 " + base64.StdEncoding.EncodeToString(make([]byte, 63))
	if _, err := Verify(m, []byte(short), trusted); err == nil {
		t.Error("63-byte signature accepted")
	}
	// Over-size inputs.
	if _, err := Verify(make([]byte, MaxManifestSize+1), nil, trusted); !errors.Is(err, ErrTooLarge) {
		t.Errorf("big manifest: %v", err)
	}
	if _, err := Verify(m, make([]byte, MaxSignatureSize+1), trusted); !errors.Is(err, ErrTooLarge) {
		t.Errorf("big sig: %v", err)
	}
	// No trusted key at all.
	if _, err := Verify(m, []byte(SignLine("katalog-release-1", p1, m)), nil); err == nil || !strings.Contains(err.Error(), "trusts no key") {
		t.Errorf("no keys: %v", err)
	}
	_ = k2
}

func TestParseKeys(t *testing.T) {
	k, _ := newKey(t, "katalog-release-1")
	enc := base64.StdEncoding.EncodeToString(k.Key)
	got, err := ParsePublicKeyFile("katalog-release-1", []byte("# Katalog release key 1\n"+enc+"\n"))
	if err != nil || !got.Key.Equal(k.Key) {
		t.Errorf("pub file: %v", err)
	}
	for _, bad := range []string{"", "# only a comment\n", enc + "\n" + enc + "\n", "AAAA\n"} {
		if _, err := ParsePublicKeyFile("katalog-release-1", []byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := ParsePublicKeyFile("Bad_ID", []byte(enc)); err == nil {
		t.Error("bad id accepted")
	}
	if d, err := ParseDevKey("dev-3f9a1c2e:" + enc); err != nil || d.ID != "dev-3f9a1c2e" {
		t.Errorf("dev key: %v", err)
	}
	if _, err := ParseDevKey(enc); err == nil {
		t.Error("dev key without id accepted")
	}
}

func writeBinaries(t *testing.T, dir string) {
	t.Helper()
	for i, name := range Binaries {
		if err := os.WriteFile(filepath.Join(dir, name), bytes.Repeat([]byte{byte('a' + i)}, 100+i), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestManifestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeBinaries(t, dir)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	b, err := Build(dir, "v0.4.0", now)
	if err != nil {
		t.Fatal(err)
	}
	k, p := newKey(t, "katalog-release-1")
	if _, err := Verify(b, []byte(SignLine(k.ID, p, b)), []PublicKey{k}); err != nil {
		t.Fatal(err)
	}
	m, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := m.For("linux", "arm64")
	if m.Version != "v0.4.0" || !m.Published.Equal(now) || !ok || f.Name != "katalog-linux-arm64" || f.Size != 101 || len(f.SHA256) != 64 {
		t.Errorf("manifest %+v %+v", m, f)
	}
	if _, ok := m.For("windows", "amd64"); ok {
		t.Error("windows found")
	}

	os.Remove(filepath.Join(dir, "katalog-darwin-arm64"))
	if _, err := Build(dir, "v0.4.0", now); err == nil {
		t.Error("built without a binary")
	}
}

func TestParseRejects(t *testing.T) {
	file := `{"os":"linux","arch":"amd64","name":"katalog-linux-amd64","size":1,"sha256":"` + strings.Repeat("a", 64) + `"}`
	ok := `{"format":1,"product":"katalog-cli","version":"v0.4.0","published":"2026-12-01T09:00:00Z","files":[` + file + `],"future":true}`
	if m, err := Parse([]byte(ok)); err != nil {
		t.Fatalf("valid: %v", err)
	} else if _, found := m.For("darwin", "arm64"); found {
		t.Error("missing platform found")
	}
	for name, b := range map[string]string{
		"format 2":      strings.Replace(ok, `"format":1`, `"format":2`, 1),
		"product other": strings.Replace(ok, `katalog-cli`, `other`, 1),
		"bad version":   strings.Replace(ok, `v0.4.0`, `../x`, 1),
		"bad sha":       strings.Replace(ok, strings.Repeat("a", 64), "ABC", 1),
		"zero size":     strings.Replace(ok, `"size":1`, `"size":0`, 1),
		"name mismatch": strings.Replace(ok, `"arch":"amd64"`, `"arch":"arm64"`, 1),
		"not json":      "{",
	} {
		if _, err := Parse([]byte(b)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
