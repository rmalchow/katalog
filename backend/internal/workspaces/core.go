package workspaces

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"sync"
)

// coreFS is the core template set every workspace gets (design Decision 5). "all:" because
// .gitignore.tmpl starts with a dot.
//
//go:embed all:core
var coreFS embed.FS

// coreFiles returns the core template set with output paths: ".tmpl" stripped, files/<p> → <p>,
// skills/<p> → <skillsDir>/<p>. Order is the embedded (lexical) order.
func coreFiles(skillsDir string) []TemplateFile {
	var out []TemplateFile
	err := fs.WalkDir(coreFS, "core", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := coreFS.ReadFile(p)
		if err != nil {
			return err
		}
		rel := strings.TrimSuffix(strings.TrimPrefix(p, "core/"), ".tmpl")
		if s, ok := strings.CutPrefix(rel, "skills/"); ok {
			rel = path.Join(skillsDir, s)
		} else {
			rel = strings.TrimPrefix(rel, "files/")
		}
		out = append(out, TemplateFile{Path: rel, Name: p, Text: string(text)})
		return nil
	})
	if err != nil {
		panic(err) // embedded at build time; cannot fail
	}
	return out
}

// CorePaths returns the output paths of the core template set for a skills directory.
func CorePaths(skillsDir string) []string {
	files := coreFiles(skillsDir)
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	return paths
}

// CoreDigest is the SHA-256 (hex) over the sorted embedded (path, content) pairs; it changes
// whenever a core template changes.
var CoreDigest = sync.OnceValue(func() string {
	h := sha256.New()
	for _, f := range coreFiles("") { // WalkDir order: sorted by embedded path
		fmt.Fprintf(h, "%d:%s\n%d:", len(f.Name), f.Name, len(f.Text))
		h.Write([]byte(f.Text))
	}
	return hex.EncodeToString(h.Sum(nil))
})
