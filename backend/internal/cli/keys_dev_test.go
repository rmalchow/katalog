//go:build katalogdev

package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/release"
)

// A dev build trusts only dev keys, never a committed live key.
func TestDevKeys(t *testing.T) {
	t.Parallel()
	var live []release.PublicKey
	files, _ := filepath.Glob(filepath.Join("trustedkeys", "live", "*.pub"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		k, err := release.ParsePublicKeyFile(strings.TrimSuffix(filepath.Base(f), ".pub"), b)
		if err != nil {
			t.Fatal(err)
		}
		live = append(live, k)
	}
	for _, k := range trusted {
		if !strings.HasPrefix(k.ID, "dev-") {
			t.Errorf("trusted %s is not a dev key", k.ID)
		}
		for _, l := range live {
			if k.Key.Equal(l.Key) {
				t.Errorf("trusted %s equals live key %s", k.ID, l.ID)
			}
		}
	}
	if buildKind != release.KindDev || progName != "katalog-dev" {
		t.Errorf("buildKind %s, progName %s", buildKind, progName)
	}

	if keys, err := parseDevKey(""); err != nil || len(keys) != 0 {
		t.Errorf("empty devKey: %v %v", keys, err)
	}
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	enc := base64.StdEncoding.EncodeToString(pub)
	if keys, err := parseDevKey("dev-3f9a1c2e:" + enc); err != nil || len(keys) != 1 || keys[0].ID != "dev-3f9a1c2e" {
		t.Errorf("dev key: %v %v", keys, err)
	}
	if _, err := parseDevKey("katalog-release-1:" + enc); err == nil {
		t.Error("non-dev id accepted")
	}
}
