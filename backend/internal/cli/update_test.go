package cli

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/release"
)

// wantNote is versionNote's line for a binary of this build serving served (and newer, when of
// the same kind): katalog update, or the install script for the other kind.
func wantNote(inst, served string) string {
	if release.KindOf(served) != buildKind {
		return inst + " serves katalog " + served + ", a different kind of build; reinstall with: curl -fsSL " + inst + "/install.sh | sh"
	}
	return inst + " serves katalog " + served + ". To update: " + progName + " update"
}

// testVersions are an older and a newer version of this build's kind, and one of the other kind.
func testVersions() (older, newer, other string) {
	if buildKind == release.KindDev {
		return "dev-20261201T140512-a1b2c3d", "dev-20261202T090000-b2c3d4e", "v0.4.0"
	}
	return "v0.3.0", "v0.4.0", "dev-20261201T140512-a1b2c3d"
}

func TestVersionNote(t *testing.T) {
	older, newer, other := testVersions()
	old := version
	t.Cleanup(func() { version = old })
	version = older
	inst := "https://www.katalog.acmealias.org"
	info := func(v string) *instanceInfo { return &instanceInfo{CLIVersion: v, InstallScript: inst + "/install.sh"} }
	for _, c := range []struct {
		served, want string
	}{
		{newer, inst + " serves katalog " + newer + ". To update: " + progName + " update"},
		{other, inst + " serves katalog " + other + ", a different kind of build; reinstall with: curl -fsSL " + inst + "/install.sh | sh"},
		{older, ""},
		{"", ""},
	} {
		if got := versionNote(inst, info(c.served)); got != c.want {
			t.Errorf("served %q: %q, want %q", c.served, got, c.want)
		}
	}
	version = newer
	if got := versionNote(inst, info(older)); got != inst+" serves katalog "+older+", older than this one." {
		t.Errorf("older: %q", got)
	}
}

// fakeRelease is an instance serving CLI builds: /api/v1/instance and /downloads/katalog/….
type fakeRelease struct {
	*httptest.Server
	mu     sync.Mutex
	served string
	files  map[string][]byte // path below /downloads/katalog/
	hits   map[string]int
}

func (f *fakeRelease) hit(p string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[p]
}

func newFakeRelease(t *testing.T) *fakeRelease {
	f := &fakeRelease{files: map[string][]byte{}, hits: map[string]int{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.hits[r.URL.Path]++
		if r.URL.Path == "/api/v1/instance" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"cliVersion": f.served, "installScript": f.URL + "/install.sh"})
			return
		}
		if b, ok := f.files[strings.TrimPrefix(r.URL.Path, "/downloads/katalog/")]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(f.Close)
	return f
}

// binaryScript is a stand-in CLI binary: it answers version as the client of version would.
func binaryScript(version string) []byte {
	return []byte("#!/bin/sh\necho \"" + progName + " " + version + "\"\n")
}

// publish puts a signed build of v into f: the four binaries (all bin), the manifest and its
// signature by id/priv. It returns the manifest bytes.
func (f *fakeRelease) publish(t *testing.T, v string, bin []byte, id string, priv ed25519.PrivateKey) []byte {
	t.Helper()
	dir := t.TempDir()
	for _, name := range release.Binaries {
		if err := os.WriteFile(filepath.Join(dir, name), bin, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	m, err := release.Build(dir, v, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, name := range release.Binaries {
		f.files[v+"/"+name] = bin
	}
	f.files[v+"/manifest.json"] = m
	f.files[v+"/manifest.json.sig"] = []byte(release.SignLine(id, priv, m) + "\n")
	return m
}

// updateRig is one katalog update run: a fake instance, a trusted test key, the running version
// and a target binary in a temp dir.
type updateRig struct {
	f      *fakeRelease
	id     string
	priv   ed25519.PrivateKey
	target string
	env    Env
}

func newUpdateRig(t *testing.T, running string) *updateRig {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("update runs on linux and darwin")
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := "katalog-release-1"
	if buildKind == release.KindDev {
		id = "dev-3f9a1c2e"
	}
	oldTrusted, oldVersion, oldTarget := trusted, version, updateTarget
	t.Cleanup(func() { trusted, version, updateTarget = oldTrusted, oldVersion, oldTarget })
	trusted = []release.PublicKey{{ID: id, Key: pub}}
	version = running
	r := &updateRig{f: newFakeRelease(t), id: id, priv: priv, target: filepath.Join(t.TempDir(), progName)}
	if err := os.WriteFile(r.target, []byte("old binary"), 0o750); err != nil {
		t.Fatal(err)
	}
	updateTarget = func() (string, error) { return r.target, nil }
	r.env = Env{Getenv: func(k string) string { return map[string]string{"KATALOG_INSTANCE": r.f.URL}[k] }}
	return r
}

// unchanged fails unless the target still is the old binary and no temp file is left.
func (r *updateRig) unchanged(t *testing.T) {
	t.Helper()
	if b, _ := os.ReadFile(r.target); string(b) != "old binary" {
		t.Errorf("binary replaced: %q", b)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(r.target), ".katalog-update-*")); len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func (r *updateRig) binHits(v string) int {
	return r.f.hit("/downloads/katalog/" + v + "/" + "katalog-" + runtime.GOOS + "-" + runtime.GOARCH)
}

func failsWith(t *testing.T, code int, stderr string, want ...string) {
	t.Helper()
	if code != 1 {
		t.Errorf("exit %d, want 1: %s", code, stderr)
	}
	for _, w := range want {
		if !strings.Contains(stderr, w) {
			t.Errorf("stderr lacks %q: %s", w, stderr)
		}
	}
}

func TestUpdateNewer(t *testing.T) {
	older, newer, _ := testVersions()
	r := newUpdateRig(t, older)
	r.f.served = newer
	bin := binaryScript(newer)
	r.f.publish(t, newer, bin, r.id, r.priv)
	out, errOut, code := run(t, r.env, "update")
	if code != 0 || !strings.Contains(out, "Updated "+r.target+" to "+newer+".") {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if b, _ := os.ReadFile(r.target); !bytes.Equal(b, bin) {
		t.Errorf("target is %q", b)
	}
	if fi, _ := os.Stat(r.target); fi.Mode().Perm() != 0o750 {
		t.Errorf("mode %v", fi.Mode())
	}
	if !strings.Contains(errOut, "signed by "+r.id) {
		t.Errorf("stderr: %s", errOut)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(r.target), ".katalog-update-*")); len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestUpdateUpToDate(t *testing.T) {
	_, newer, _ := testVersions()
	r := newUpdateRig(t, newer)
	r.f.served = newer
	out, errOut, code := run(t, r.env, "update")
	if code != 0 || !strings.Contains(out, "is up to date") {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if n := r.f.hit("/downloads/katalog/" + newer + "/manifest.json"); n != 0 {
		t.Errorf("manifest requested %d times", n)
	}
	r.unchanged(t)
}

func TestUpdateDowngrade(t *testing.T) {
	older, newer, _ := testVersions()
	r := newUpdateRig(t, newer)
	r.f.served = older
	r.f.publish(t, older, binaryScript(older), r.id, r.priv)
	_, errOut, code := run(t, r.env, "update")
	failsWith(t, code, errOut, "downgrade_refused", older, newer)
	r.unchanged(t)
}

func TestUpdateUntrustedSigner(t *testing.T) {
	older, newer, _ := testVersions()
	r := newUpdateRig(t, older)
	r.f.served = newer
	_, evil, _ := ed25519.GenerateKey(rand.Reader)
	r.f.publish(t, newer, binaryScript(newer), "evil-1", evil)
	_, errOut, code := run(t, r.env, "update")
	failsWith(t, code, errOut, "signature_invalid", "evil-1", r.id, "install.sh")
	if r.binHits(newer) != 0 {
		t.Error("binary requested")
	}
	r.unchanged(t)
}

func TestUpdateManifestAltered(t *testing.T) {
	older, newer, _ := testVersions()
	r := newUpdateRig(t, older)
	r.f.served = newer
	m := r.f.publish(t, newer, binaryScript(newer), r.id, r.priv)
	r.f.files[newer+"/manifest.json"] = bytes.Replace(m, []byte(`"format": 1`), []byte(`"format":  1`), 1)
	_, errOut, code := run(t, r.env, "update")
	failsWith(t, code, errOut, "signature_invalid")
	r.unchanged(t)
}

func TestUpdateBinarySwapped(t *testing.T) {
	older, newer, _ := testVersions()
	r := newUpdateRig(t, older)
	r.f.served = newer
	r.f.publish(t, newer, binaryScript(newer), r.id, r.priv)
	r.f.files[newer+"/katalog-"+runtime.GOOS+"-"+runtime.GOARCH] = []byte("#!/bin/sh\necho backdoor\n")
	_, errOut, code := run(t, r.env, "update")
	failsWith(t, code, errOut, "download_mismatch")
	r.unchanged(t)
}

// A binary that matches the manifest but does not report its version is not installed.
func TestUpdateSmokeRunFails(t *testing.T) {
	older, newer, _ := testVersions()
	r := newUpdateRig(t, older)
	r.f.served = newer
	r.f.publish(t, newer, binaryScript(older), r.id, r.priv)
	_, errOut, code := run(t, r.env, "update")
	failsWith(t, code, errOut, "download_mismatch", "does not run")
	r.unchanged(t)
}

func TestUpdateUnsigned(t *testing.T) {
	older, newer, _ := testVersions()
	r := newUpdateRig(t, older)
	r.f.served = newer
	r.f.publish(t, newer, binaryScript(newer), r.id, r.priv)
	delete(r.f.files, newer+"/manifest.json.sig")
	_, errOut, code := run(t, r.env, "update")
	failsWith(t, code, errOut, "release_unsigned", "hint: reinstall with the instance's install script: curl -fsSL "+r.f.URL+"/install.sh | sh")
	r.unchanged(t)
}

func TestUpdateNotWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	older, newer, _ := testVersions()
	r := newUpdateRig(t, older)
	r.f.served = newer
	r.f.publish(t, newer, binaryScript(newer), r.id, r.priv)
	dir := filepath.Dir(r.target)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	_, errOut, code := run(t, r.env, "update")
	failsWith(t, code, errOut, "not_writable", "sudo "+progName+" update --instance "+r.f.URL, r.f.URL+"/install.sh")
	r.unchanged(t)
}

// A build of the other kind: signed only by a key this build does not trust (a live key for a dev
// build, a dev key for an official one), or, were it signed by a trusted key, of the wrong kind.
func TestUpdateOtherKind(t *testing.T) {
	older, _, other := testVersions()
	r := newUpdateRig(t, older)
	r.f.served = other
	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	otherID := "dev-71b0e4d9"
	if buildKind == release.KindDev {
		otherID = "katalog-release-1"
	}
	r.f.publish(t, other, binaryScript(other), otherID, otherKey)
	_, errOut, code := run(t, r.env, "update")
	failsWith(t, code, errOut, "signature_invalid", otherID)
	r.unchanged(t)

	r.f.publish(t, other, binaryScript(other), r.id, r.priv)
	_, errOut, code = run(t, r.env, "update")
	failsWith(t, code, errOut, "manifest_invalid")
	r.unchanged(t)
}

// The instance's pointer and the signed manifest must name the same version.
func TestUpdateVersionDisagrees(t *testing.T) {
	older, newer, _ := testVersions()
	r := newUpdateRig(t, older)
	r.f.publish(t, newer, binaryScript(newer), r.id, r.priv)
	served := newer + "x"
	if buildKind == release.KindRelease {
		served = "v0.4.1"
	}
	r.f.served = served
	r.f.files[served+"/manifest.json"] = r.f.files[newer+"/manifest.json"]
	r.f.files[served+"/manifest.json.sig"] = r.f.files[newer+"/manifest.json.sig"]
	_, errOut, code := run(t, r.env, "update")
	failsWith(t, code, errOut, "manifest_invalid", newer)
	r.unchanged(t)
}

func TestUpdateCheckJSON(t *testing.T) {
	older, newer, _ := testVersions()
	r := newUpdateRig(t, older)
	r.f.served = newer
	r.f.publish(t, newer, binaryScript(newer), r.id, r.priv)
	out, errOut, code := run(t, r.env, "update", "--check", "--json")
	want := fmt.Sprintf(`{"version":%q,"instance":%q,"available":%q,"keyId":%q,"published":"2026-12-01T09:00:00Z","updated":false}`+"\n", older, r.f.URL, newer, r.id)
	if code != 0 || out != want {
		t.Fatalf("exit %d: %q\nwant %q\n%s", code, out, want, errOut)
	}
	if r.binHits(newer) != 0 {
		t.Error("binary requested")
	}
	out, _, code = run(t, r.env, "update", "--check")
	if code != 0 || out != progName+" "+older+"\n"+r.f.URL+" serves "+newer+", signed by "+r.id+". Run: "+progName+" update\n" {
		t.Errorf("human check: %d %q", code, out)
	}
	r.unchanged(t)
}
