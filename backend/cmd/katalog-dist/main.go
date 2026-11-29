// Command katalog-dist prepares CLI builds on the development stack (cli-self-update design.md
// Decision 7). It is a development tool: never shipped, never built into an image.
//
//	katalog-dist devkey                 create the local dev signing key once; print <id>:<base64 public key>
//	katalog-dist manifest <version dir> write manifest.json for the four binaries (no key)
//	katalog-dist devsign <version dir>  sign manifest.json with the dev key into manifest.json.sig
//
// The dev key lives in one fixed place, <module root>/../development/data/keys/. There is no flag
// and no environment variable to sign with any other key: live release keys never enter the
// development environment (Decision 6).
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/release"
)

const (
	keyFile = "katalog-dev.key" // base64 Ed25519 seed, mode 0600
	pubFile = "katalog-dev.pub" // "<id> <base64 public key>"
)

func main() {
	root, err := moduleRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "katalog-dist:", err)
		os.Exit(1)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, root, time.Now))
}

// moduleRoot is the nearest ancestor of the working directory holding go.mod.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above the working directory; run from backend/")
		}
		dir = parent
	}
}

func run(args []string, stdout, stderr io.Writer, root string, now func() time.Time) int {
	usage := "usage: katalog-dist devkey | manifest <version dir> | devsign <version dir>"
	var err error
	switch {
	case len(args) == 1 && args[0] == "devkey":
		var k devKey
		if k, err = ensureKey(root); err == nil {
			fmt.Fprintf(stdout, "%s:%s\n", k.id, base64.StdEncoding.EncodeToString(k.pub))
		}
	case len(args) == 2 && args[0] == "manifest":
		err = writeManifest(args[1], now())
	case len(args) == 2 && args[0] == "devsign":
		err = devsign(root, args[1])
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "katalog-dist:", err)
		return 1
	}
	return 0
}

func keyDir(root string) string { return filepath.Join(root, "..", "development", "data", "keys") }

type devKey struct {
	id   string
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
}

// keyID is dev- and the first 8 hex digits of the SHA-256 of the public key.
func keyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return "dev-" + hex.EncodeToString(sum[:4])
}

// ensureKey loads the dev key, creating it on first use.
func ensureKey(root string) (devKey, error) {
	k, err := loadKey(root)
	if !errors.Is(err, fs.ErrNotExist) {
		return k, err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return devKey{}, err
	}
	k = devKey{id: keyID(pub), pub: pub, priv: priv}
	if err := refuseLive(root, k); err != nil {
		return devKey{}, err
	}
	dir := keyDir(root)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return devKey{}, err
	}
	pubLine := k.id + " " + base64.StdEncoding.EncodeToString(pub) + "\n"
	if err := writeFile(filepath.Join(dir, pubFile), []byte(pubLine), 0o644); err != nil {
		return devKey{}, err
	}
	seed := base64.StdEncoding.EncodeToString(priv.Seed()) + "\n"
	if err := writeFile(filepath.Join(dir, keyFile), []byte(seed), 0o600); err != nil {
		return devKey{}, err
	}
	return k, nil
}

// loadKey reads the dev key pair; fs.ErrNotExist when there is none. The id in katalog-dev.pub
// must start with dev- and its key must be the seed's.
func loadKey(root string) (devKey, error) {
	dir := keyDir(root)
	b, err := os.ReadFile(filepath.Join(dir, keyFile))
	if err != nil {
		return devKey{}, err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return devKey{}, fmt.Errorf("%s is not a base64 Ed25519 seed", filepath.Join(dir, keyFile))
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	p, err := os.ReadFile(filepath.Join(dir, pubFile))
	if err != nil {
		return devKey{}, fmt.Errorf("reading %s: %w", pubFile, err)
	}
	id, enc, _ := strings.Cut(strings.TrimSpace(string(p)), " ")
	if !strings.HasPrefix(id, "dev-") || !release.ValidKeyID(id) {
		return devKey{}, fmt.Errorf("%s names key %q; a dev key id starts with dev-", pubFile, id)
	}
	if enc != base64.StdEncoding.EncodeToString(pub) {
		return devKey{}, fmt.Errorf("%s does not match %s", pubFile, keyFile)
	}
	k := devKey{id: id, pub: pub, priv: priv}
	return k, refuseLive(root, k)
}

// refuseLive fails when k's public half is one of the committed live release keys.
func refuseLive(root string, k devKey) error {
	dir := filepath.Join(root, "internal", "cli", "trustedkeys", "live")
	files, err := filepath.Glob(filepath.Join(dir, "*.pub"))
	if err != nil {
		return err
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		live, err := release.ParsePublicKeyFile(strings.TrimSuffix(filepath.Base(f), ".pub"), b)
		if err != nil {
			return err
		}
		if live.Key.Equal(k.pub) {
			return fmt.Errorf("the dev key equals the live release key %s; refusing to use it (delete development/data/keys/ to get a new dev key)", live.ID)
		}
	}
	return nil
}

func writeManifest(dir string, now time.Time) error {
	b, err := release.Build(dir, filepath.Base(filepath.Clean(dir)), now)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, "manifest.json"), b, 0o644)
}

func devsign(root, dir string) error {
	k, err := loadKey(root)
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("no dev signing key; run: katalog-dist devkey")
	}
	if err != nil {
		return err
	}
	m, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, "manifest.json.sig"), []byte(release.SignLine(k.id, k.priv, m)+"\n"), 0o644)
}

// writeFile writes through a temporary file in the same directory and a rename.
func writeFile(path string, b []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
