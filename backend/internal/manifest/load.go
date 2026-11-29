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
	var m Manifest
	err := load(fsys, FileNames, kataVersions, kataSince, &m, func(d *decoder, file string) {
		d.validate(fsys, file, &m)
		m.File = file
	})
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// load finds one of names at the root of fsys, checks its format version against versions (format
// version → rules table), decodes it strictly into v (a pointer to a struct) under that version's
// rules and runs validate, the semantic pass, which gets the manifest's file name. since names
// top-level fields unknown before a format version. The returned error is an Errors value.
func load(fsys fs.FS, names []string, versions map[int]map[string]rule, since map[string]int, v any, validate func(d *decoder, file string)) error {
	name, err := findManifest(fsys, names)
	if err != nil {
		return err
	}
	fail := func(line int, path, msg string) error {
		return Errors{{File: name, Line: line, Path: path, Message: msg}}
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
	n, err := strconv.ParseInt(version.Value, 0, 64)
	rules, ok := versions[int(n)]
	if err != nil || !ok {
		var supported []string
		for k := range versions {
			supported = append(supported, strconv.Itoa(k))
		}
		slices.Sort(supported)
		return fail(version.Line, "formatVersion", "unsupported format version "+version.Value+" (supported: "+strings.Join(supported, ", ")+")")
	}

	d := decoder{rules: rules, lines: map[string]int{}, version: int(n), since: since}
	d.decode(root, reflect.ValueOf(v).Elem(), "", "", root.Line)
	validate(&d, name)
	if len(d.errs) > 0 {
		for i := range d.errs {
			d.errs[i].File = name
		}
		d.errs.sort()
		return d.errs
	}
	return nil
}

// findManifest returns the one of names present at the root of fsys.
func findManifest(fsys fs.FS, names []string) (string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return "", Errors{{Message: "cannot read the repository root"}}
	}
	var found, folded []string
	for _, e := range entries {
		switch {
		case slices.Contains(names, e.Name()):
			found = append(found, e.Name())
		case slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, e.Name()) }):
			folded = append(folded, e.Name())
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		msg := "no manifest: expected " + strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1] + " at the repository root"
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
