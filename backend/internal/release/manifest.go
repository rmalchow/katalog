package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Format and Product are the only values a format-1 reader accepts.
const (
	Format  = 1
	Product = "katalog-cli"
)

// Binaries are the four platform builds of a release, in a fixed order. They duplicate
// downloads.Binaries so this package does not import the api's.
var Binaries = []string{"katalog-linux-amd64", "katalog-linux-arm64", "katalog-darwin-amd64", "katalog-darwin-arm64"}

var (
	versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]{0,63}$`) // as the downloads store
	nameRe    = regexp.MustCompile(`^katalog-(linux|darwin)-(amd64|arm64)$`)
	shaRe     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// File is one platform binary of a release.
type File struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest is manifest.json (design.md Decision 3). Unknown fields are ignored.
type Manifest struct {
	Format    int       `json:"format"`
	Product   string    `json:"product"`
	Version   string    `json:"version"`
	Published time.Time `json:"published"`
	Files     []File    `json:"files"`
}

// Parse decodes and checks a manifest. Call it only on bytes Verify accepted.
func Parse(b []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("manifest is not valid JSON: %v", err)
	}
	switch {
	case m.Format != Format:
		return nil, fmt.Errorf("manifest format %d, this CLI reads format %d", m.Format, Format)
	case m.Product != Product:
		return nil, fmt.Errorf("manifest is for %q, not %q", m.Product, Product)
	case !versionRe.MatchString(m.Version):
		return nil, fmt.Errorf("manifest version %q is not a version", m.Version)
	}
	for _, f := range m.Files {
		mm := nameRe.FindStringSubmatch(f.Name)
		switch {
		case mm == nil || mm[1] != f.OS || mm[2] != f.Arch:
			return nil, fmt.Errorf("manifest file %q does not match %s/%s", f.Name, f.OS, f.Arch)
		case f.Size <= 0:
			return nil, fmt.Errorf("manifest file %s has size %d", f.Name, f.Size)
		case !shaRe.MatchString(f.SHA256):
			return nil, fmt.Errorf("manifest file %s has no valid sha256", f.Name)
		}
	}
	return &m, nil
}

// For returns the file for goos/goarch.
func (m *Manifest) For(goos, goarch string) (File, bool) {
	for _, f := range m.Files {
		if f.OS == goos && f.Arch == goarch {
			return f, true
		}
	}
	return File{}, false
}

// Build writes the manifest for the four binaries in dir (indented JSON, trailing newline). It uses
// no key.
func Build(dir, version string, now time.Time) ([]byte, error) {
	if !versionRe.MatchString(version) {
		return nil, fmt.Errorf("%q is not a version", version)
	}
	m := Manifest{Format: Format, Product: Product, Version: version, Published: now.UTC().Truncate(time.Second), Files: []File{}}
	for _, name := range Binaries {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		h := sha256.New()
		n, err := io.Copy(h, f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if n == 0 {
			return nil, fmt.Errorf("%s is empty", name)
		}
		parts := strings.Split(name, "-")
		m.Files = append(m.Files, File{OS: parts[1], Arch: parts[2], Name: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))})
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
