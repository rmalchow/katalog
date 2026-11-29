package repos

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

const testCommit = "d4e5f6a7d4e5f6a7d4e5f6a7d4e5f6a7d4e5f6a7"

// fakeReadGit serves the git binary's read endpoints for one listing.
type fakeReadGit struct {
	entries []treeEntry
	blobs   map[string][]byte
	mu      sync.Mutex
	seen    []string // "tree|blobs|refs <quarantine or prefix>"
}

func (f *fakeReadGit) add(path, mode string, content []byte) {
	sum := sha1.Sum(append([]byte(path+"\x00"), content...))
	id := hex.EncodeToString(sum[:])
	size := int64(len(content))
	if mode == modeSubmodule {
		size = 0
	} else {
		f.blobs[id] = content
	}
	f.entries = append(f.entries, treeEntry{Path: path, Mode: mode, Object: id, Size: size})
}

// newKataGit lists a copy of examples/katas/go-worker-pool plus a nested file, an executable, a
// symlink and a submodule; teacherLink makes TEACHER.md a symlink to README.md.
func newKataGit(t *testing.T, teacherLink bool) *fakeReadGit {
	t.Helper()
	f := &fakeReadGit{blobs: map[string][]byte{}}
	dir := "../../../examples/katas/go-worker-pool"
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range files {
		if teacherLink && e.Name() == "TEACHER.md" {
			f.add("TEACHER.md", modeSymlink, []byte("README.md"))
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		f.add(e.Name(), "100644", b)
	}
	f.add("docs/notes.md", "100644", []byte("# Notes\n"))
	f.add("scripts/run.sh", "100755", []byte("#!/bin/sh\ngo test ./...\n"))
	f.add("docs/LINK.md", modeSymlink, []byte("../README.md"))
	f.add("vendor/lib", modeSubmodule, nil)
	return f
}

func (f *fakeReadGit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+testSecret {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/internal/v1/repos/"), "/")
	q := r.URL.Query()
	f.mu.Lock()
	if len(parts) > 1 {
		f.seen = append(f.seen, parts[1]+" "+q.Get("quarantine")+q.Get("prefix"))
	}
	f.mu.Unlock()
	switch {
	case len(parts) == 2 && parts[1] == "refs":
		_, _ = w.Write([]byte(`{"refs":[{"ref":"refs/tags/v1.0.0","object":"` + testCommit + `"}]}`))
	case len(parts) == 2 && parts[1] == "tree":
		if q.Get("rev") != testCommit {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"commit": testCommit, "entries": f.entries})
	case len(parts) == 3 && parts[1] == "blobs":
		b, ok := f.blobs[parts[2]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(b)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeReadGit) Seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.seen...)
}

// treeService is a Service without a database talking to h as the git binary.
func treeService(t *testing.T, h http.Handler) *Service {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New(nil, Config{PublicURL: testPublicURL, GitInternalURL: srv.URL, InternalSecret: testSecret})
}

func TestTree(t *testing.T) {
	t.Parallel()
	git := newKataGit(t, false)
	s := treeService(t, git)
	const q = "tmp_objdir-incoming-Qm3xZa"
	tree, commit, err := s.Tree(t.Context(), uuid.New(), testCommit, q)
	if err != nil || commit != testCommit {
		t.Fatalf("Tree: %q, %v", commit, err)
	}
	if err := fstest.TestFS(tree, "katalog.yaml", "README.md", "docs/notes.md", "scripts/run.sh"); err != nil {
		t.Fatal(err)
	}

	fi, err := fs.Lstat(tree, "docs/LINK.md")
	if err != nil || fi.Mode() != fs.ModeSymlink|0o777 {
		t.Errorf("Lstat link: %v, %v", fi, err)
	}
	if target, err := fs.ReadLink(tree, "docs/LINK.md"); err != nil || target != "../README.md" {
		t.Errorf("ReadLink: %q, %v", target, err)
	}
	if fi, err := fs.Stat(tree, "docs/LINK.md"); err != nil || !fi.Mode().IsRegular() || fi.Name() != "LINK.md" {
		t.Errorf("Stat link: %v, %v", fi, err)
	}
	if fi, err := fs.Lstat(tree, "vendor/lib"); err != nil || fi.Mode() != fs.ModeIrregular {
		t.Errorf("submodule: %v, %v", fi, err)
	}
	if fi, err := fs.Stat(tree, "scripts/run.sh"); err != nil || fi.Mode() != 0o755 {
		t.Errorf("executable: %v, %v", fi, err)
	}
	if _, err := tree.Open("/README.md"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("invalid path: %v", err)
	}
	if _, err := tree.Open("nope.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}

	m, err := manifest.Load(tree)
	if err != nil {
		t.Fatalf("manifest.Load: %v", err)
	}
	readme, _ := os.ReadFile("../../../examples/katas/go-worker-pool/README.md")
	if m.Instructions.Learner.Content != string(readme) {
		t.Errorf("learner content = %q", m.Instructions.Learner.Content)
	}

	seen := git.Seen()
	if len(seen) < 2 {
		t.Fatalf("calls: %v", seen)
	}
	for _, c := range seen {
		if !strings.HasSuffix(c, " "+q) {
			t.Errorf("quarantine not forwarded: %q", c)
		}
	}
}

func TestTreeSymlinkedInstructions(t *testing.T) {
	t.Parallel()
	s := treeService(t, newKataGit(t, true))
	tree, _, err := s.Tree(t.Context(), uuid.New(), testCommit, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manifest.Load(tree); err == nil || !strings.Contains(err.Error(), "must not be a symbolic link: TEACHER.md") {
		t.Errorf("Load: %v", err)
	}
}

func TestTreeErrors(t *testing.T) {
	t.Parallel()
	s := treeService(t, newKataGit(t, false))
	if _, _, err := s.Tree(t.Context(), uuid.New(), "1111111111111111111111111111111111111111", ""); !errors.Is(err, ErrNotCommit) {
		t.Errorf("422: %v", err)
	}
	s.git.secret = "wrong"
	if _, _, err := s.Tree(t.Context(), uuid.New(), testCommit, ""); !errors.Is(err, ErrGitUnavailable) || errors.Is(err, ErrNotCommit) || errors.Is(err, ErrNotFound) {
		t.Errorf("401: %v", err)
	}
	off := New(nil, Config{})
	if _, _, err := off.Tree(t.Context(), uuid.New(), testCommit, ""); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("disabled: %v", err)
	}
	if _, err := off.Refs(t.Context(), uuid.New(), "refs/tags/"); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("disabled refs: %v", err)
	}
}

func TestRefs(t *testing.T) {
	t.Parallel()
	git := newKataGit(t, false)
	refs, err := treeService(t, git).Refs(t.Context(), uuid.New(), "refs/tags/")
	if err != nil || len(refs) != 1 || refs[0] != (Ref{Name: "refs/tags/v1.0.0", Object: testCommit}) {
		t.Fatalf("Refs: %v, %v", refs, err)
	}
	if seen := git.Seen(); len(seen) != 1 || seen[0] != "refs refs/tags/" {
		t.Errorf("calls: %v", seen)
	}
}

func TestSetVisibility(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	alice := createUser(t, s, "alice")
	kata := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilityPrivate)
	ws := mustCreate(t, s, alice, "scratch", KindWorkspace, VisibilityPrivate)

	if err := s.SetVisibility(t.Context(), kata.ID, VisibilitySignedIn); err != nil {
		t.Fatal(err)
	}
	got, err := s.byID(t.Context(), kata.ID)
	if err != nil || got.Visibility != VisibilitySignedIn || !got.UpdatedAt.After(kata.UpdatedAt) {
		t.Errorf("after update: %+v, %v", got, err)
	}
	var inv *InvalidError
	if err := s.SetVisibility(t.Context(), ws.ID, VisibilitySignedIn); !errors.As(err, &inv) {
		t.Errorf("signed-in workspace: %v", err)
	}
	if err := s.SetVisibility(t.Context(), kata.ID, "public"); !errors.As(err, &inv) {
		t.Errorf("bad value: %v", err)
	}
	if err := s.SetVisibility(t.Context(), uuid.New(), VisibilityPrivate); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown repo: %v", err)
	}
}
