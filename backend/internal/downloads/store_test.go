package downloads

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testVersion = "dev-20261125T101200-a1b2c3d"

// release writes a complete build of version into a new downloads dir and points current at it.
func release(t *testing.T, version string) (dir string, sums map[string]string) {
	t.Helper()
	dir = t.TempDir()
	vdir := filepath.Join(dir, "katalog", version)
	if err := os.MkdirAll(vdir, 0o755); err != nil {
		t.Fatal(err)
	}
	sums = map[string]string{}
	var lines strings.Builder
	for _, b := range Binaries {
		body := []byte("binary " + b)
		h := sha256.Sum256(body)
		sums[b] = hex.EncodeToString(h[:])
		lines.WriteString(sums[b] + "  " + b + "\n")
		write(t, filepath.Join(vdir, b), string(body))
	}
	write(t, filepath.Join(vdir, "SHA256SUMS"), lines.String())
	write(t, filepath.Join(dir, "katalog", "current"), version+"\n")
	return dir, sums
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCurrentGood(t *testing.T) {
	dir, sums := release(t, testVersion)
	r, err := Store{Dir: dir}.Current()
	if err != nil || r == nil || r.Version != testVersion || len(r.Sums) != 4 || r.Sums["katalog-darwin-arm64"] != sums["katalog-darwin-arm64"] {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestCurrentNone(t *testing.T) {
	for name, dir := range map[string]string{"unset": "", "no current": t.TempDir()} {
		if r, err := (Store{Dir: dir}).Current(); r != nil || err != nil {
			t.Errorf("%s: %+v %v", name, r, err)
		}
	}
}

func TestCurrentBroken(t *testing.T) {
	cases := map[string]func(dir string){
		"bad version": func(dir string) { write(t, filepath.Join(dir, "katalog", "current"), "../etc\n") },
		"incomplete sums": func(dir string) {
			p := filepath.Join(dir, "katalog", testVersion, "SHA256SUMS")
			b, _ := os.ReadFile(p)
			write(t, p, strings.Join(strings.Split(string(b), "\n")[1:], "\n"))
		},
		"missing file": func(dir string) { os.Remove(filepath.Join(dir, "katalog", testVersion, "katalog-linux-arm64")) },
		"no sums":      func(dir string) { os.Remove(filepath.Join(dir, "katalog", testVersion, "SHA256SUMS")) },
	}
	for name, breakIt := range cases {
		dir, _ := release(t, testVersion)
		breakIt(dir)
		if r, err := (Store{Dir: dir}).Current(); r != nil || err == nil {
			t.Errorf("%s: %+v %v", name, r, err)
		}
	}
}
