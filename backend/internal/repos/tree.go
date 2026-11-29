package repos

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Ref is one ref of a repository and the object it points to.
type Ref struct{ Name, Object string }

// ErrNotCommit: the revision is missing or does not peel to a commit.
var ErrNotCommit = errors.New("not a commit")

// Refs lists the refs under prefix (e.g. "refs/tags/").
func (s *Service) Refs(ctx context.Context, repoID uuid.UUID, prefix string) ([]Ref, error) {
	if !s.Enabled() {
		return nil, ErrGitUnavailable
	}
	return s.git.refs(ctx, repoID, prefix)
}

// Tree returns the repository's tree at rev (a commit or tag object id) as a read-only fs.FS,
// and the commit id rev resolves to. quarantine is "" outside pre-receive.
func (s *Service) Tree(ctx context.Context, repoID uuid.UUID, rev, quarantine string) (fs.FS, string, error) {
	if !s.Enabled() {
		return nil, "", ErrGitUnavailable
	}
	commit, entries, err := s.git.tree(ctx, repoID, rev, quarantine)
	if err != nil {
		return nil, "", err
	}
	t := &tree{ctx: ctx, git: s.git, repo: repoID, quarantine: quarantine,
		entries: map[string]treeEntry{}, dirs: map[string][]string{".": nil}}
	for _, e := range entries {
		if !fs.ValidPath(e.Path) || e.Path == "." {
			continue
		}
		t.entries[e.Path] = e
		for child := e.Path; child != "."; child = path.Dir(child) {
			dir, name := path.Dir(child), path.Base(child)
			if slices.Contains(t.dirs[dir], name) {
				break // the ancestors are registered already
			}
			t.dirs[dir] = append(t.dirs[dir], name)
		}
	}
	for _, names := range t.dirs {
		slices.Sort(names)
	}
	return t, commit, nil
}

// tree is a commit's tree, listed once; directories are implied by paths, file contents are fetched
// on Open. ponytail: it keeps the caller's context for those lazy reads; a tree lives for one
// validation or one indexing run. Symbolic links are followed only as the last path element (a
// path through a link to a directory is "not found"); add per-element resolution if a consumer needs it.
type tree struct {
	ctx        context.Context
	git        *gitClient
	repo       uuid.UUID
	quarantine string
	entries    map[string]treeEntry // files, links, submodules
	dirs       map[string][]string  // directory → sorted child names
}

const (
	modeSymlink   = "120000"
	modeSubmodule = "160000"
)

type info struct {
	name string
	size int64
	mode fs.FileMode
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return i.size }
func (i info) Mode() fs.FileMode  { return i.mode }
func (i info) ModTime() time.Time { return time.Time{} }
func (i info) IsDir() bool        { return i.mode.IsDir() }
func (i info) Sys() any           { return nil }

// lstat describes name without following a link.
func (t *tree) lstat(name string) (info, bool) {
	if _, ok := t.dirs[name]; ok {
		return info{name: path.Base(name), mode: fs.ModeDir | 0o755}, true
	}
	e, ok := t.entries[name]
	if !ok {
		return info{}, false
	}
	i := info{name: path.Base(name), size: e.Size}
	switch e.Mode {
	case "100755":
		i.mode = 0o755
	case modeSymlink:
		i.mode = fs.ModeSymlink | 0o777
	case modeSubmodule:
		i.mode, i.size = fs.ModeIrregular, 0
	default:
		i.mode = 0o644
	}
	return i, true
}

// resolve follows name while it is a symbolic link; a link leaving the tree is "not found".
func (t *tree) resolve(op, name string) (string, error) {
	for range 40 {
		e, ok := t.entries[name]
		if !ok || e.Mode != modeSymlink {
			return name, nil
		}
		target, err := t.git.blob(t.ctx, t.repo, e.Object, t.quarantine)
		if err != nil {
			return "", &fs.PathError{Op: op, Path: name, Err: err}
		}
		next := path.Join(path.Dir(name), string(target))
		if strings.HasPrefix(string(target), "/") || !fs.ValidPath(next) {
			return "", &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
		}
		name = next
	}
	return "", &fs.PathError{Op: op, Path: name, Err: errors.New("too many levels of symbolic links")}
}

// stat is lstat after following links, keeping the requested name.
func (t *tree) stat(op, name string) (info, string, error) {
	if !fs.ValidPath(name) {
		return info{}, "", &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	target, err := t.resolve(op, name)
	if err != nil {
		return info{}, "", err
	}
	i, ok := t.lstat(target)
	if !ok {
		return info{}, "", &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
	}
	i.name = path.Base(name)
	return i, target, nil
}

func (t *tree) Stat(name string) (fs.FileInfo, error) {
	i, _, err := t.stat("stat", name)
	if err != nil {
		return nil, err
	}
	return i, nil
}

func (t *tree) Lstat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrInvalid}
	}
	i, ok := t.lstat(name)
	if !ok {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrNotExist}
	}
	return i, nil
}

func (t *tree) ReadLink(name string) (string, error) {
	if !fs.ValidPath(name) {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrInvalid}
	}
	i, ok := t.lstat(name)
	if !ok {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrNotExist}
	}
	if i.mode&fs.ModeSymlink == 0 {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrInvalid}
	}
	b, err := t.git.blob(t.ctx, t.repo, t.entries[name].Object, t.quarantine)
	if err != nil {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: err}
	}
	return string(b), nil
}

func (t *tree) ReadDir(name string) ([]fs.DirEntry, error) {
	i, target, err := t.stat("readdir", name)
	if err != nil {
		return nil, err
	}
	if !i.IsDir() {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
	}
	return t.list(target), nil
}

func (t *tree) list(dir string) []fs.DirEntry {
	out := make([]fs.DirEntry, 0, len(t.dirs[dir]))
	for _, n := range t.dirs[dir] {
		i, _ := t.lstat(path.Join(dir, n))
		out = append(out, fs.FileInfoToDirEntry(i))
	}
	return out
}

func (t *tree) Open(name string) (fs.File, error) {
	i, target, err := t.stat("open", name)
	if err != nil {
		return nil, err
	}
	if i.IsDir() {
		return &dirFile{info: i, entries: t.list(target)}, nil
	}
	var data []byte
	if i.mode.Type() != fs.ModeIrregular { // a submodule has no content here
		if data, err = t.git.blob(t.ctx, t.repo, t.entries[target].Object, t.quarantine); err != nil {
			return nil, &fs.PathError{Op: "open", Path: name, Err: err}
		}
	}
	return &file{info: i, Reader: bytes.NewReader(data)}, nil
}

type file struct {
	info info
	*bytes.Reader
}

func (f *file) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *file) Close() error               { return nil }

type dirFile struct {
	info    info
	entries []fs.DirEntry
}

func (d *dirFile) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *dirFile) Close() error               { return nil }
func (d *dirFile) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.info.name, Err: errors.New("is a directory")}
}

func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		out := d.entries
		d.entries = nil
		return out, nil
	}
	if len(d.entries) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(d.entries))
	out := d.entries[:n]
	d.entries = d.entries[n:]
	return out, nil
}

// Entries lists every entry of the repository's tree at rev (a commit or tag object id) with its
// blob id, and the commit id rev resolves to. Symbolic links and submodules are listed, never
// followed; nothing is read but the listing (platform-reviews design.md Decision 7).
func (s *Service) Entries(ctx context.Context, repoID uuid.UUID, rev string) (string, []Entry, error) {
	if !s.Enabled() {
		return "", nil, ErrGitUnavailable
	}
	commit, entries, err := s.git.tree(ctx, repoID, rev, "")
	if err != nil {
		return "", nil, err
	}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if fs.ValidPath(e.Path) && e.Path != "." {
			out = append(out, e)
		}
	}
	return commit, out, nil
}

// Blob returns the content of the blob object of the repository, as bytes (at most 1 MiB + 1 byte,
// what the git binary sends).
func (s *Service) Blob(ctx context.Context, repoID uuid.UUID, object string) ([]byte, error) {
	if !s.Enabled() {
		return nil, ErrGitUnavailable
	}
	return s.git.blob(ctx, repoID, object, "")
}

// Log lists the commits reachable from to and not from from (commit ids), oldest first: the newest
// max of them (1 to 100), and how many there are in all. Only commit metadata is read.
func (s *Service) Log(ctx context.Context, repoID uuid.UUID, from, to string, max int) ([]Commit, int, error) {
	if !s.Enabled() {
		return nil, 0, ErrGitUnavailable
	}
	return s.git.log(ctx, repoID, from, to, max)
}
