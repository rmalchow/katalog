package manifest

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

const maxManifestFile = 1 << 20

// Load finds the manifest at the root of fsys, decodes and validates it, and resolves instruction
// files. On failure it returns nil and an Errors value.
func Load(fsys fs.FS) (*Manifest, error) {
	name, err := findManifest(fsys)
	if err != nil {
		return nil, err
	}
	fail := func(line int, path, msg string) (*Manifest, error) {
		return nil, Errors{{File: name, Line: line, Path: path, Message: msg}}
	}
	data, err := readManifest(fsys, name)
	if err != nil {
		return fail(0, "", err.Error())
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))

	var root *yaml.Node
	if strings.HasSuffix(name, ".json") {
		root, err = parseJSON(data)
	} else {
		root, err = parseYAML(data)
	}
	if e, ok := errors.AsType[Error](err); ok {
		return fail(e.Line, "", e.Message)
	}
	if root == nil {
		return fail(0, "", "file is empty")
	}
	if root.Kind != yaml.MappingNode {
		return fail(root.Line, "", "must be an object at the top level")
	}

	// The format version comes first: a manifest for another version would otherwise produce a
	// wall of errors that hides the real cause.
	var version *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "formatVersion" {
			version = root.Content[i+1]
			break
		}
	}
	switch {
	case version == nil || version.ShortTag() == "!!null":
		return fail(root.Line, "formatVersion", "required")
	case version.Kind != yaml.ScalarNode || version.ShortTag() != "!!int":
		return fail(version.Line, "formatVersion", "must be an integer")
	}
	if v, err := strconv.ParseInt(version.Value, 0, 64); err != nil || v != 1 {
		return fail(version.Line, "formatVersion", "unsupported format version "+version.Value+" (supported: 1)")
	}

	var m Manifest
	d := decoder{lines: map[string]int{}}
	d.decode(root, reflect.ValueOf(&m).Elem(), "", "", root.Line)
	d.validate(fsys, name, &m)
	if len(d.errs) > 0 {
		for i := range d.errs {
			d.errs[i].File = name
		}
		d.errs.sort()
		return nil, d.errs
	}
	m.File = name
	return &m, nil
}

// findManifest returns the one manifest name at the root of fsys.
func findManifest(fsys fs.FS) (string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return "", Errors{{Message: "cannot read the repository root"}}
	}
	var found, folded []string
	for _, e := range entries {
		switch {
		case slices.Contains(FileNames, e.Name()):
			found = append(found, e.Name())
		case slices.ContainsFunc(FileNames, func(n string) bool { return strings.EqualFold(n, e.Name()) }):
			folded = append(folded, e.Name())
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		msg := "no manifest: expected katalog.yaml, katalog.yml or katalog.json at the repository root"
		if len(folded) > 0 {
			msg += " (found " + strings.Join(folded, ", ") + "; names are case-sensitive)"
		}
		return "", Errors{{Message: msg}}
	default:
		return "", Errors{{Message: "multiple manifests: " + strings.Join(found, ", ") + " (keep exactly one)"}}
	}
}

func readManifest(fsys fs.FS, name string) ([]byte, error) {
	if fi, err := fs.Lstat(fsys, name); err != nil || !fi.Mode().IsRegular() {
		return nil, errors.New("must be a regular file")
	}
	f, err := fsys.Open(name)
	if err != nil {
		return nil, errors.New("cannot read the file")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxManifestFile+1))
	if err != nil {
		return nil, errors.New("cannot read the file")
	}
	if len(data) > maxManifestFile {
		return nil, errors.New("file is larger than 1 MiB")
	}
	return data, nil
}
