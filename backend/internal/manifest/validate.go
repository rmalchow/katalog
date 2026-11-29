package manifest

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/mail"
	"net/url"
	"strings"
	"unicode/utf8"
)

const maxInstructionFile = 256 << 10

// validate is the semantic pass: rules that involve more than one value or the file system. It
// runs on the decoded manifest and skips values the walk already reported, so a value gets one
// error, not two.
func (d *decoder) validate(fsys fs.FS, manifestFile string, m *Manifest) {
	bad, add := d.reported(), d.addAt

	if !bad("license") {
		checkLicense(m, add)
	}
	if len(m.Languages)+len(m.Tools) == 0 && !bad("languages") && !bad("tools") {
		add("languages", "at least one language or tool is required")
	}
	ids := map[string]int{}
	for i, o := range m.Objectives {
		path := fmt.Sprintf("objectives[%d].id", i)
		if o.ID == "" || bad(path) {
			continue
		}
		if j, dup := ids[o.ID]; dup {
			add(path, "duplicate objective id %q (also objectives[%d].id)", o.ID, j)
		} else {
			ids[o.ID] = i
		}
	}
	for i, a := range m.Authors {
		path := fmt.Sprintf("authors[%d]", i)
		if a.Email != "" && !bad(path+".email") {
			if addr, err := mail.ParseAddress(a.Email); err != nil || addr.Name != "" || addr.Address != a.Email {
				add(path+".email", "must be a bare email address such as alice@example.com")
			}
		}
		if a.URL != "" && !bad(path+".url") {
			if u, err := url.Parse(a.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				add(path+".url", "must be an absolute http or https URL")
			}
		}
	}
	instructions := map[string]*Instruction{"instructions.learner": &m.Instructions.Learner}
	if m.Instructions.Teacher != nil {
		instructions["instructions.teacher"] = m.Instructions.Teacher
	}
	for path, in := range instructions {
		if !bad(path) {
			d.resolveInstruction(fsys, manifestFile, path, in)
		}
	}
	if d.version >= 2 {
		d.validateQuizzes(fsys, manifestFile, m)
	}
}

// reported returns a func telling whether the walk so far reported path or anything below it. The
// semantic passes skip such values, so a value gets one error, not two.
func (d *decoder) reported() func(path string) bool {
	walkErrs := d.errs
	return func(path string) bool {
		for _, e := range walkErrs {
			if e.Path == path || strings.HasPrefix(e.Path, path+".") || strings.HasPrefix(e.Path, path+"[") {
				return true
			}
		}
		return false
	}
}

// addAt records an error at path, on the line of path or its nearest recorded parent.
func (d *decoder) addAt(path, format string, args ...any) {
	d.add(d.lineOf(path), path, format, args...)
}

// resolveInstruction checks that in at path has exactly one of file and text and sets its Content.
func (d *decoder) resolveInstruction(fsys fs.FS, manifestFile, path string, in *Instruction) {
	switch {
	case (in.File == "") == (in.Text == ""):
		d.addAt(path, "must have exactly one of file or text")
	case in.Text != "":
		in.Content = in.Text
	default:
		content, msg := readInstructionFile(fsys, manifestFile, in.File)
		if msg != "" {
			d.addAt(path+".file", "%s", msg)
		}
		in.Content = content
	}
}

// checkLicense checks the license id: the pattern, then membership in the embedded SPDX list.
func checkLicense(m *Manifest, add func(path, format string, args ...any)) {
	if !patterns[license].MatchString(m.License) {
		add("license", "must be %s", hintLicense)
		return
	}
	canonical, exact := knownLicense(m.License)
	switch {
	case exact:
	case canonical != "":
		add("license", "unknown SPDX license id %q (did you mean %q?)", m.License, canonical)
	default:
		add("license", "unknown SPDX license id %q", m.License)
	}
}

// readInstructionFile applies the file rules to name and returns its content, or a message.
func readInstructionFile(fsys fs.FS, manifestFile, name string) (string, string) {
	if !fs.ValidPath(name) {
		return "", "must stay inside the repository (no . or .. elements)"
	}
	if name == manifestFile {
		return "", "must not be the manifest itself"
	}
	// ponytail: os.DirFS follows symlinks out of the directory, so every element of the path is
	// checked, not only the last one.
	if _, ok := fsys.(fs.ReadLinkFS); ok {
		for i := range name {
			if i == len(name)-1 || name[i+1] == '/' {
				if fi, err := fs.Lstat(fsys, name[:i+1]); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
					return "", "must not be a symbolic link: " + name[:i+1]
				}
			}
		}
	}
	fi, err := fs.Stat(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "file not found: " + name
	}
	if err != nil {
		return "", "cannot read " + name
	}
	if !fi.Mode().IsRegular() {
		return "", "must be a regular file: " + name
	}
	f, err := fsys.Open(name)
	if err != nil {
		return "", "cannot read " + name
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxInstructionFile+1))
	if err != nil {
		return "", "cannot read " + name
	}
	if len(data) > maxInstructionFile {
		return "", "file is larger than 256 KiB: " + name
	}
	if !utf8.Valid(data) {
		return "", "file is not UTF-8 text: " + name
	}
	return string(data), ""
}

// lineOf returns the line of path, or of its nearest recorded parent.
func (d *decoder) lineOf(path string) int {
	for {
		if line, ok := d.lines[path]; ok {
			return line
		}
		i := strings.LastIndexAny(path, ".[")
		if i < 0 {
			return d.lines[""]
		}
		path = path[:i]
	}
}
