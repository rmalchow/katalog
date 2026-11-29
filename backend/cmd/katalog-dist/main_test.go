package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/release"
)

// layout is a throwaway <repo>/backend module root with a version directory of four binaries.
func layout(t *testing.T) (root, verDir string) {
	t.Helper()
	repo := t.TempDir()
	root = filepath.Join(repo, "backend")
	if err := os.MkdirAll(filepath.Join(root, "internal", "cli", "trustedkeys", "live"), 0o755); err != nil {
		t.Fatal(err)
	}
	verDir = filepath.Join(repo, "development", "data", "downloads", "katalog", "dev-20261201T140512-a1b2c3d")
	if err := os.MkdirAll(verDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range release.Binaries {
		if err := os.WriteFile(filepath.Join(verDir, name), []byte("binary "+name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root, verDir
}

func dist(t *testing.T, root string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb, root, func() time.Time { return time.Date(2026, 12, 1, 14, 5, 12, 0, time.UTC) })
	return out.String(), errb.String(), code
}

func TestDevkeyManifestDevsign(t *testing.T) {
	root, verDir := layout(t)
	if _, errOut, code := dist(t, root, "devsign", verDir); code != 1 || !strings.Contains(errOut, "run: katalog-dist devkey") {
		t.Fatalf("devsign without key: %d %s", code, errOut)
	}
	first, errOut, code := dist(t, root, "devkey")
	if code != 0 || !strings.HasPrefix(first, "dev-") {
		t.Fatalf("devkey: %d %q %s", code, first, errOut)
	}
	if again, _, _ := dist(t, root, "devkey"); again != first {
		t.Errorf("devkey changed: %q then %q", first, again)
	}
	fi, err := os.Stat(filepath.Join(keyDir(root), keyFile))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v %v", fi, err)
	}

	if _, errOut, code := dist(t, root, "manifest", verDir); code != 0 {
		t.Fatalf("manifest: %d %s", code, errOut)
	}
	if _, errOut, code := dist(t, root, "devsign", verDir); code != 0 {
		t.Fatalf("devsign: %d %s", code, errOut)
	}
	key, err := release.ParseDevKey(strings.TrimSpace(first))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := os.ReadFile(filepath.Join(verDir, "manifest.json"))
	sig, _ := os.ReadFile(filepath.Join(verDir, "manifest.json.sig"))
	if id, err := release.Verify(m, sig, []release.PublicKey{key}); err != nil || id != key.ID {
		t.Fatalf("verify: %q %v", id, err)
	}
	if strings.Count(string(sig), "\n") != 1 || !strings.HasPrefix(string(sig), key.ID+" ") {
		t.Errorf("sig file %q", sig)
	}
	pm, err := release.Parse(m)
	if err != nil || pm.Version != filepath.Base(verDir) || len(pm.Files) != 4 {
		t.Fatalf("parse: %+v %v", pm, err)
	}

	// A "live" key equal to the dev key: devsign refuses.
	pub := strings.SplitN(strings.TrimSpace(first), ":", 2)[1]
	live := filepath.Join(root, "internal", "cli", "trustedkeys", "live", "katalog-release-1.pub")
	if err := os.WriteFile(live, []byte("# planted\n"+pub+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errOut, code := dist(t, root, "devsign", verDir); code != 1 || !strings.Contains(errOut, "katalog-release-1") {
		t.Fatalf("devsign with live key: %d %s", code, errOut)
	}
}

func TestRefusals(t *testing.T) {
	root, verDir := layout(t)
	os.Remove(filepath.Join(verDir, "katalog-darwin-arm64"))
	if _, _, code := dist(t, root, "manifest", verDir); code != 1 {
		t.Error("manifest without a binary succeeded")
	}
	if _, _, code := dist(t, root, "sign", verDir, "--key", "x"); code != 2 {
		t.Error("unknown command accepted")
	}
	// A pub file naming a non-dev id.
	if _, _, code := dist(t, root, "devkey"); code != 0 {
		t.Fatal("devkey failed")
	}
	p := filepath.Join(keyDir(root), pubFile)
	b, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(b), "dev-", "katalog-release-", 1)), 0o644)
	if _, errOut, code := dist(t, root, "devkey"); code != 1 || !strings.Contains(errOut, "starts with dev-") {
		t.Errorf("non-dev id: %d %s", code, errOut)
	}
}
