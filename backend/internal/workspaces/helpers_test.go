package workspaces

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// commitCall is one recorded fakeGit.Commit call.
type commitCall struct {
	Repo    uuid.UUID
	Ref     string
	Message string
	Files   []repos.File
	Delete  []string
}

// fakeGit keeps per repo a path→content map and a tip counter.
type fakeGit struct {
	mu    sync.Mutex
	files map[uuid.UUID]map[string]string
	tips  map[uuid.UUID]int
	trees map[string]fs.FS // preset trees by object id
	calls []commitCall
	err   error // returned by every method when set

	quarantine string // last quarantine passed to Tree
}

func newFakeGit() *fakeGit {
	return &fakeGit{files: map[uuid.UUID]map[string]string{}, tips: map[uuid.UUID]int{}, trees: map[string]fs.FS{}}
}

// fakeOID is a fake 40-hex object id for the n-th tip of a repo.
func fakeOID(id uuid.UUID, n int) string { return fmt.Sprintf("%032x%08x", id[:], n)[:40] }

func (f *fakeGit) tip(id uuid.UUID) string {
	if f.tips[id] == 0 {
		return ""
	}
	return fakeOID(id, f.tips[id])
}

func (f *fakeGit) Refs(_ context.Context, id uuid.UUID, _ string) ([]repos.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	if t := f.tip(id); t != "" {
		return []repos.Ref{{Name: "refs/heads/main", Object: t}}, nil
	}
	return nil, nil
}

func (f *fakeGit) Tree(_ context.Context, id uuid.UUID, rev, quarantine string) (fs.FS, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.quarantine = quarantine
	if f.err != nil {
		return nil, "", f.err
	}
	if t, ok := f.trees[rev]; ok {
		return t, rev, nil
	}
	m := fstest.MapFS{}
	for p, c := range f.files[id] {
		m[p] = &fstest.MapFile{Data: []byte(c)}
	}
	return m, f.tip(id), nil
}

func (f *fakeGit) Commit(_ context.Context, id uuid.UUID, ref, msg string, files []repos.File, del []string) (repos.CommitResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, commitCall{id, ref, msg, files, del})
	if f.err != nil {
		return repos.CommitResult{}, f.err
	}
	cur := f.files[id]
	if cur == nil {
		cur = map[string]string{}
		f.files[id] = cur
	}
	changed := false
	for _, p := range del {
		if _, ok := cur[p]; ok {
			delete(cur, p)
			changed = true
		}
	}
	for _, file := range files {
		if c, ok := cur[file.Path]; !ok || c != string(file.Content) {
			cur[file.Path] = string(file.Content)
			changed = true
		}
	}
	parent := f.tip(id)
	if !changed && parent != "" {
		return repos.CommitResult{Commit: parent, Parent: parent}, nil
	}
	f.tips[id]++
	return repos.CommitResult{Commit: f.tip(id), Parent: parent, Created: true}, nil
}

// gitDeleteStatus is what the fake git service answers to a storage removal; tests that need a
// failure set it and restore http.StatusNoContent.
var gitDeleteStatus = func() *atomic.Int32 { var v atomic.Int32; v.Store(http.StatusNoContent); return &v }()

// newTestService wires repos (with a fake git binary that accepts repo creation) and workspaces on
// a fresh schema, with git replaced by a fakeGit.
func newTestService(t *testing.T) (*Service, *fakeGit) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete { // storage removal (workspace delete)
			w.WriteHeader(int(gitDeleteStatus.Load()))
			return
		}
		if r.Method != http.MethodPut {
			http.Error(w, "unexpected", http.StatusTeapot)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)
	rs := repos.New(dbtest.New(t), repos.Config{PublicURL: "https://www.katalog.test",
		GitInternalURL: srv.URL, InternalSecret: "0123456789abcdef0123456789abcdef"})
	s := New(rs.DB, rs, Config{PublicURL: "https://www.katalog.test", CLIInstall: "curl -fsSL https://www.katalog.test/install | sh"})
	f := newFakeGit()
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

// platformPersona inserts a platform persona repository and its index row from defaults/personas/<name>.
func platformPersona(t *testing.T, s *Service, name string) *Persona {
	t.Helper()
	m, err := manifest.LoadPersona(os.DirFS("defaults/personas/" + name))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Repos.Create(t.Context(), nil, name, repos.KindPersona, repos.VisibilitySignedIn)
	if err != nil {
		t.Fatal(err)
	}
	p := &Persona{Title: m.Title, Summary: m.Summary, Instructions: m.Instructions.Content, CommitSHA: fakeOID(r.ID, 1)}
	p.ID = r.ID
	if err := s.DB.Create(p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// platformAgent inserts a platform agent repository and its index row from defaults/agents/<name>.
func platformAgent(t *testing.T, s *Service, name string) *Agent {
	t.Helper()
	m, err := manifest.LoadAgent(os.DirFS("defaults/agents/" + name))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Repos.Create(t.Context(), nil, name, repos.KindAgent, repos.VisibilitySignedIn)
	if err != nil {
		t.Fatal(err)
	}
	a := &Agent{Title: m.Title, Summary: m.Summary, SkillsDir: m.Skills(), CommitSHA: fakeOID(r.ID, 1)}
	for _, f := range m.Files {
		a.Files = append(a.Files, AgentFile{Path: f.Path, Template: f.Template, Content: f.Content})
	}
	a.ID = r.ID
	if err := s.DB.Create(a).Error; err != nil {
		t.Fatal(err)
	}
	return a
}

// TestMigration applies 00009 (via dbtest) and round-trips a workspace row.
func TestMigration(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s.DB, "alice", identity.RoleUser)
	r, err := s.Repos.Create(t.Context(), u, "ws", repos.KindWorkspace, repos.VisibilityPrivate)
	if err != nil {
		t.Fatal(err)
	}
	pr, _ := s.Repos.Create(t.Context(), nil, "p", repos.KindPersona, repos.VisibilitySignedIn)
	ar, _ := s.Repos.Create(t.Context(), nil, "a", repos.KindAgent, repos.VisibilitySignedIn)
	p := &Persona{Title: "t", Summary: "s", Instructions: "i", CommitSHA: fakeOID(pr.ID, 1)}
	p.ID = pr.ID
	a := &Agent{Title: "t", Summary: "s", SkillsDir: ".x/skills", Files: []AgentFile{{Path: "a", Template: "t", Content: "c"}}, CommitSHA: fakeOID(ar.ID, 1)}
	a.ID = ar.ID
	w := &Workspace{OwnerID: u.ID, PersonaID: p.ID, AgentID: a.ID, GeneratedPaths: []string{}}
	w.ID = r.ID
	for _, row := range []any{p, a, w} {
		if err := s.DB.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	var got Agent
	if err := s.DB.Take(&got, "id = ?", a.ID).Error; err != nil || got.Files[0].Content != "c" {
		t.Fatalf("%v %+v", err, got)
	}
}
