package untrusted

import (
	"bytes"
	"path"
	"strings"
	"unicode/utf8"
)

// MaxFileBytes is the largest file sent to a model.
const MaxFileBytes = 64 << 10

// Skip reasons of Accept.
const (
	SkipBinary    = "binary"    // invalid UTF-8 or a NUL byte
	SkipTooLarge  = "too_large" // more than MaxFileBytes
	SkipVendored  = "vendored"  // node_modules/, vendor/, .git/, third_party/
	SkipGenerated = "generated" // lockfiles, minified files, source maps
)

var vendoredDirs = []string{"node_modules", "vendor", ".git", "third_party"}

var generatedNames = map[string]bool{
	"package-lock.json": true, "yarn.lock": true, "pnpm-lock.yaml": true, "go.sum": true, "Cargo.lock": true,
	"poetry.lock": true, "Gemfile.lock": true, "composer.lock": true,
}

var generatedSuffixes = []string{".min.js", ".min.css", ".map"}

// Accept returns data as text when it may be sent to a model, else "" and a skip reason. Nothing is
// ever cut: a file is sent whole or listed as skipped.
func Accept(p string, data []byte) (text, skip string) {
	p = strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(p, `\`, "/")), "/")
	for _, seg := range strings.Split(path.Dir(p), "/") {
		for _, v := range vendoredDirs {
			if seg == v {
				return "", SkipVendored
			}
		}
	}
	base := path.Base(p)
	if generatedNames[base] {
		return "", SkipGenerated
	}
	for _, s := range generatedSuffixes {
		if strings.HasSuffix(base, s) {
			return "", SkipGenerated
		}
	}
	if len(data) > MaxFileBytes {
		return "", SkipTooLarge
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", SkipBinary
	}
	return string(data), ""
}
