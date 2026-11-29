// Package downloads serves the CLI builds kept in KATALOG_DOWNLOADS_DIR and the install script
// rendered for the current one.
//
//	<Dir>/katalog/current                  one line: the current version
//	<Dir>/katalog/<version>/katalog-<os>-<arch>, SHA256SUMS
//	<Dir>/katalog/<version>/manifest.json, manifest.json.sig   the signed release manifest; optional:
//	                                                           a build without them is still current
package downloads

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Binaries are the four platform builds a release must carry, in a fixed order.
var Binaries = []string{"katalog-linux-amd64", "katalog-linux-arm64", "katalog-darwin-amd64", "katalog-darwin-arm64"}

var (
	versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]{0,63}$`)
	sumRe     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Store reads builds from Dir; an empty Dir serves nothing.
type Store struct{ Dir string }

// Release is the current build: its version and the SHA-256 (lowercase hex) of each binary.
type Release struct {
	Version string
	Sums    map[string]string // binary name -> hex
}

// Current reads katalog/current and the named version's SHA256SUMS on every call, so a rebuild needs
// no restart. It returns nil, nil when Dir is unset or current is missing, and an error when current
// names something that is not a complete build.
func (s Store) Current() (*Release, error) {
	if s.Dir == "" {
		return nil, nil
	}
	b, err := os.ReadFile(filepath.Join(s.Dir, "katalog", "current"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v := strings.TrimSpace(string(b))
	if !versionRe.MatchString(v) {
		return nil, fmt.Errorf("downloads: katalog/current holds %q, not a version", v)
	}
	dir := filepath.Join(s.Dir, "katalog", v)
	sums, err := readSums(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return nil, err
	}
	r := &Release{Version: v, Sums: map[string]string{}}
	for _, name := range Binaries {
		if sums[name] == "" {
			return nil, fmt.Errorf("downloads: %s/SHA256SUMS does not list %s", v, name)
		}
		if fi, err := os.Stat(filepath.Join(dir, name)); err != nil || !fi.Mode().IsRegular() {
			return nil, fmt.Errorf("downloads: %s/%s is missing", v, name)
		}
		r.Sums[name] = sums[name]
	}
	return r, nil
}

// readSums parses sha256sum output: "<hex>  <name>" or "<hex> *<name>" per line.
func readSums(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("downloads: %w", err)
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		sum, name, ok := strings.Cut(strings.TrimSpace(sc.Text()), " ")
		name = strings.TrimPrefix(strings.TrimLeft(name, " "), "*")
		sum = strings.ToLower(sum)
		if ok && sumRe.MatchString(sum) {
			out[name] = sum
		}
	}
	return out, sc.Err()
}
