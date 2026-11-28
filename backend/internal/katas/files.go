package katas

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const (
	refMain = "main"
	// maxTreeEntries caps the flat tree; beyond it the list is cut and marked truncated.
	maxTreeEntries = 5000
	// maxFileContent: larger files are tooLarge (the git binary sends at most this + 1 byte).
	maxFileContent = 1 << 20
)

type FileEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Kind string `json:"kind"` // file, symlink or submodule
}

type TreeView struct {
	Ref       string      `json:"ref"`
	Commit    *string     `json:"commit"` // null for a main without commits
	Entries   []FileEntry `json:"entries"`
	Truncated bool        `json:"truncated,omitempty"`
}

type FileView struct {
	Path     string  `json:"path"`
	Ref      string  `json:"ref"`
	Commit   string  `json:"commit"`
	Size     int64   `json:"size"`
	Kind     string  `json:"kind"`
	Content  *string `json:"content,omitempty"`
	Binary   bool    `json:"binary,omitempty"`
	TooLarge bool    `json:"tooLarge,omitempty"`
}

// kind names a tree entry; anything neither a link nor a regular file is a submodule (the repos
// tree reports a gitlink as fs.ModeIrregular). Callers skip directories first.
func kind(m fs.FileMode) string {
	switch {
	case m&fs.ModeSymlink != 0:
		return "symlink"
	case m.IsRegular():
		return "file"
	}
	return "submodule"
}

// at resolves ?ref of a kata the caller may read (design Decision 2) and opens its tree; fsys is
// nil for a main without commits. Anything that is not a version tag or main is 404.
func (h *Handlers) at(w http.ResponseWriter, r *http.Request) (ref string, fsys fs.FS, commit string, ok bool) {
	repo, _, u, ok := h.find(w, r)
	if !ok {
		return "", nil, "", false
	}
	if !repos.CanRead(u, repo) {
		httpx.NotFound(w, r)
		return "", nil, "", false
	}
	ctx := r.Context()
	q := h.S.DB.WithContext(ctx).Where("kata_id = ?", repo.ID)
	var v KataVersion
	var err error
	switch ref = r.URL.Query().Get("ref"); ref {
	case "":
		err = q.Where("id = (SELECT latest_version_id FROM katas WHERE id = ?)", repo.ID).Take(&v).Error
		if errors.Is(err, gorm.ErrRecordNotFound) { // a draft
			ref, err = refMain, nil
		}
	case refMain:
	default:
		sv, perr := ParseVersion(ref)
		if perr != nil {
			httpx.NotFound(w, r)
			return "", nil, "", false
		}
		err = q.Where("major = ? AND minor = ? AND patch = ?", sv.Major, sv.Minor, sv.Patch).Take(&v).Error
	}
	if fail(w, err) {
		return "", nil, "", false
	}
	rev := v.CommitSHA
	if ref == refMain {
		refs, err := h.S.git.Refs(ctx, repo.ID, "refs/heads/main")
		if fail(w, err) {
			return "", nil, "", false
		}
		// for-each-ref matches prefixes, so compare the name exactly
		i := slices.IndexFunc(refs, func(x repos.Ref) bool { return x.Name == "refs/heads/main" })
		if i < 0 {
			return ref, nil, "", true
		}
		rev = refs[i].Object
	} else {
		ref = v.Semver().String()
	}
	fsys, commit, err = h.S.git.Tree(ctx, repo.ID, rev, "")
	if fail(w, err) {
		return "", nil, "", false
	}
	return ref, fsys, commit, true
}

// Tree: GET /api/v1/katas/{owner}/{name}/tree?ref=, every file of the ref, flat and by path.
func (h *Handlers) Tree(w http.ResponseWriter, r *http.Request) {
	ref, fsys, commit, ok := h.at(w, r)
	if !ok {
		return
	}
	out := TreeView{Ref: ref, Entries: []FileEntry{}}
	if fsys == nil {
		httpx.WriteJSON(w, http.StatusOK, out)
		return
	}
	out.Commit = &commit
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		out.Entries = append(out.Entries, FileEntry{Path: p, Size: i.Size(), Kind: kind(i.Mode())})
		return nil
	})
	if fail(w, err) {
		return
	}
	slices.SortFunc(out.Entries, func(a, b FileEntry) int { return strings.Compare(a.Path, b.Path) })
	if len(out.Entries) > maxTreeEntries {
		out.Entries, out.Truncated = out.Entries[:maxTreeEntries], true
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// File: GET /api/v1/katas/{owner}/{name}/files/{path...}?ref=. The path is looked up exactly in the
// tree, so "..", "./" or a leading "/" find nothing; directories and submodules are 404 as well.
func (h *Handlers) File(w http.ResponseWriter, r *http.Request) {
	ref, fsys, commit, ok := h.at(w, r)
	if !ok {
		return
	}
	p := r.PathValue("path")
	if fsys == nil || !fs.ValidPath(p) {
		httpx.NotFound(w, r)
		return
	}
	i, err := fs.Lstat(fsys, p)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) ||
		(err == nil && (i.IsDir() || kind(i.Mode()) == "submodule")) {
		httpx.NotFound(w, r)
		return
	}
	if fail(w, err) {
		return
	}
	out := FileView{Path: p, Ref: ref, Commit: commit, Size: i.Size(), Kind: kind(i.Mode())}
	if out.Size > maxFileContent {
		out.TooLarge = true
		httpx.WriteJSON(w, http.StatusOK, out)
		return
	}
	var data []byte
	if out.Kind == "symlink" {
		var target string
		target, err = fs.ReadLink(fsys, p)
		data = []byte(target)
	} else {
		data, err = fs.ReadFile(fsys, p)
	}
	if fail(w, err) {
		return
	}
	switch {
	case len(data) > maxFileContent:
		out.TooLarge = true
	case bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data):
		out.Binary = true
	default:
		s := string(data)
		out.Content = &s
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
