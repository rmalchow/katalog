package katas

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const exampleDir = "../../../examples/katas/go-worker-pool"

// fakeReader serves trees from directories keyed by object id; an unknown id is ErrNotCommit.
type fakeReader struct {
	mu         sync.Mutex
	trees      map[string]string // object id → directory
	fss        map[string]fs.FS  // object id → tree, for entries a directory cannot hold (submodules)
	refs       []repos.Ref
	treeErr    error // returned by Tree when set
	quarantine string
}

func (f *fakeReader) Refs(context.Context, uuid.UUID, string) ([]repos.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]repos.Ref(nil), f.refs...), nil
}

func (f *fakeReader) Tree(_ context.Context, _ uuid.UUID, rev, quarantine string) (fs.FS, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.quarantine = quarantine
	if f.treeErr != nil {
		return nil, "", f.treeErr
	}
	if fsys, ok := f.fss[rev]; ok {
		return fsys, rev, nil
	}
	dir, ok := f.trees[rev]
	if !ok {
		return nil, "", repos.ErrNotCommit
	}
	return os.DirFS(dir), rev, nil
}

// tag adds a version tag pointing at a new object whose tree is dir; it returns the object id.
func (f *fakeReader) tag(name, dir string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := oid(len(f.trees) + 1)
	f.trees[id] = dir
	f.refs = append(f.refs, repos.Ref{Name: name, Object: id})
	return id
}

// oid is a fake 40-hex object id.
func oid(n int) string { return fmt.Sprintf("%040x", n) }

// newTestService wires repos (with a fake git binary that accepts repo creation and removal) and katas on a
// fresh schema, with the reader replaced by a fake.
func newTestService(t *testing.T) (*Service, *fakeReader) {
	t.Helper()
	git := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			w.WriteHeader(http.StatusCreated)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected", http.StatusTeapot)
		}
	}))
	t.Cleanup(git.Close)
	rs := repos.New(dbtest.New(t), repos.Config{PublicURL: "https://www.katalog.test",
		GitInternalURL: git.URL, InternalSecret: "0123456789abcdef0123456789abcdef"})
	s := New(rs.DB, rs)
	f := &fakeReader{trees: map[string]string{}}
	s.git = f
	return s, f
}

func createUser(t *testing.T, gdb *gorm.DB, handle string, role identity.Role) *identity.User {
	t.Helper()
	u := &identity.User{Handle: handle, Role: role, Status: identity.StatusActive}
	if err := gdb.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

// kataDir is a fresh copy of the example kata, changed by edit when not nil.
func kataDir(t *testing.T, edit func(dir string)) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(exampleDir)); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(dir)
	}
	return dir
}

// newKata creates a draft kata owned by a fresh user.
func newKata(t *testing.T, s *Service) (*identity.User, *repos.Repository) {
	t.Helper()
	u := createUser(t, s.DB, "alice", identity.RoleUser)
	r, err := s.Create(t.Context(), u, "", "go-worker-pool")
	if err != nil {
		t.Fatal(err)
	}
	return u, r
}

// replaceIn replaces old with new in file, failing when old is absent.
func replaceIn(t *testing.T, file, old, new string) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("%s: %q not found", file, old)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}
