//go:build !katalogdev

package cli

import (
	"os"
	"slices"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/release"
)

// An official build trusts exactly the committed live keys, none of them a dev key.
func TestLiveKeys(t *testing.T) {
	t.Parallel()
	want, err := parseLiveKeys(os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	keys, err := parseLiveKeys(liveKeys)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != len(want) {
		t.Fatalf("embedded %d keys, %d on disk", len(keys), len(want))
	}
	for i, k := range keys {
		if k.ID != want[i].ID || !k.Key.Equal(want[i].Key) || strings.HasPrefix(k.ID, "dev-") {
			t.Errorf("key %d: %s", i, k.ID)
		}
	}
	if buildKind != release.KindRelease || progName != "katalog" {
		t.Errorf("buildKind %s, progName %s", buildKind, progName)
	}
	ids := make([]string, 0, len(keys))
	for _, k := range keys {
		ids = append(ids, k.ID)
	}
	if !slices.Equal(trustedIDs(), ids) { // tests that replace trusted restore it
		t.Errorf("trusted %v, want %v", trustedIDs(), ids)
	}
}
