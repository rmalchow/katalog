package repos

import (
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// redirectsTo asserts that each old name under owner redirects to the repo want, now named wantName.
func redirectsTo(t *testing.T, s *Service, owner string, want *Repository, wantName string, olds ...string) {
	t.Helper()
	for _, old := range olds {
		r, err := s.Redirect(t.Context(), owner, old)
		if err != nil || r.ID != want.ID || r.Name != wantName {
			t.Errorf("Redirect(%s, %s) = %+v, %v; want %s named %s", owner, old, r, err, want.ID, wantName)
		}
	}
}

func noRedirect(t *testing.T, s *Service, owner string, names ...string) {
	t.Helper()
	for _, n := range names {
		if r, err := s.Redirect(t.Context(), owner, n); !errors.Is(err, ErrNotFound) {
			t.Errorf("Redirect(%s, %s) = %+v, %v; want ErrNotFound", owner, n, r, err)
		}
	}
}

func countRedirects(t *testing.T, s *Service) int64 {
	t.Helper()
	var n int64
	if err := s.DB.Model(&redirect{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRenameChain(t *testing.T) {
	t.Parallel()
	git := &fakeGit{}
	s := newTestService(t, git)
	alice := createUser(t, s, "alice")
	r := mustCreate(t, s, alice, "a", KindKata, VisibilitySignedIn)
	calls := len(git.Calls())

	for _, n := range []string{"b", "c"} {
		if err := s.Rename(t.Context(), r.ID, n); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.Lookup(t.Context(), "alice", "c"); err != nil || got.ID != r.ID {
		t.Fatalf("Lookup c: %+v, %v", got, err)
	}
	redirectsTo(t, s, "alice", r, "c", "a", "b")
	noRedirect(t, s, "alice", "c")
	if len(git.Calls()) != calls {
		t.Errorf("rename called the git binary: %v", git.Calls()[calls:])
	}

	// Back to a: its redirect lapses, b and c now redirect.
	if err := s.Rename(t.Context(), r.ID, "a"); err != nil {
		t.Fatal(err)
	}
	redirectsTo(t, s, "alice", r, "a", "b", "c")
	noRedirect(t, s, "alice", "a")

	// Same name: no-op, no redirect to itself.
	if err := s.Rename(t.Context(), r.ID, "a"); err != nil {
		t.Fatal(err)
	}
	if n := countRedirects(t, s); n != 2 {
		t.Errorf("redirects = %d, want 2", n)
	}
}

func TestRenameRefused(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	alice, bob := createUser(t, s, "alice"), createUser(t, s, "bob")
	r := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	mustCreate(t, s, alice, "taken", KindWorkspace, VisibilityPrivate)
	mustCreate(t, s, bob, "bobs", KindKata, VisibilitySignedIn)

	if err := s.Rename(t.Context(), r.ID, "taken"); !errors.Is(err, ErrExists) {
		t.Errorf("taken: %v", err)
	}
	var inv *InvalidError
	if err := s.Rename(t.Context(), r.ID, "Bad_Name"); !errors.As(err, &inv) {
		t.Errorf("invalid: %v", err)
	}
	if err := s.Rename(t.Context(), uuid.New(), "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
	if got, err := s.Lookup(t.Context(), "alice", "go-worker-pool"); err != nil || got.ID != r.ID {
		t.Errorf("name changed after refusals: %+v, %v", got, err)
	}
	if n := countRedirects(t, s); n != 0 {
		t.Errorf("redirects = %d after refusals", n)
	}
	// Another owner's name is free.
	if err := s.Rename(t.Context(), r.ID, "bobs"); err != nil {
		t.Errorf("other owner's name: %v", err)
	}
}

func TestRedirectLapsesOnCreate(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	alice := createUser(t, s, "alice")
	r := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	for _, n := range []string{"go-bounded-workers", "go-workers"} {
		if err := s.Rename(t.Context(), r.ID, n); err != nil {
			t.Fatal(err)
		}
	}
	reused := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	if got, err := s.Lookup(t.Context(), "alice", "go-worker-pool"); err != nil || got.ID != reused.ID {
		t.Errorf("Lookup reused: %+v, %v", got, err)
	}
	noRedirect(t, s, "alice", "go-worker-pool")
	redirectsTo(t, s, "alice", r, "go-workers", "go-bounded-workers")
}

func TestRedirectHandleChange(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	alice := createUser(t, s, "alice")
	r := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	if err := s.Rename(t.Context(), r.ID, "go-bounded-workers"); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Model(alice).Update("handle", "alicia").Error; err != nil {
		t.Fatal(err)
	}
	redirectsTo(t, s, "alicia", r, "go-bounded-workers", "go-worker-pool")
	noRedirect(t, s, "alice", "go-worker-pool")
}

func TestRedirectPlatform(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	alice := createUser(t, s, "alice")
	plat := mustCreate(t, s, nil, "socratic-questioner", KindPersona, VisibilitySignedIn)
	mine := mustCreate(t, s, alice, "socratic-questioner", KindKata, VisibilitySignedIn)
	if err := s.Rename(t.Context(), plat.ID, "socrates"); err != nil {
		t.Fatal(err)
	}
	if err := s.Rename(t.Context(), mine.ID, "my-socrates"); err != nil {
		t.Fatal(err)
	}
	redirectsTo(t, s, PlatformOwner, plat, "socrates", "socratic-questioner")
	redirectsTo(t, s, "alice", mine, "my-socrates", "socratic-questioner")
	// Lapse for the platform (NULL owner) too.
	again := mustCreate(t, s, nil, "socratic-questioner", KindPersona, VisibilitySignedIn)
	noRedirect(t, s, PlatformOwner, "socratic-questioner")
	if got, err := s.Lookup(t.Context(), PlatformOwner, "socratic-questioner"); err != nil || got.ID != again.ID {
		t.Errorf("Lookup: %+v, %v", got, err)
	}
	redirectsTo(t, s, "alice", mine, "my-socrates", "socratic-questioner")
}

func TestDelete(t *testing.T) {
	t.Parallel()
	git := &fakeGit{}
	s := newTestService(t, git)
	alice := createUser(t, s, "alice")
	r := mustCreate(t, s, alice, "a", KindKata, VisibilityPrivate)
	if err := s.Rename(t.Context(), r.ID, "b"); err != nil {
		t.Fatal(err)
	}
	ran := false
	if err := s.Delete(t.Context(), r.ID, func(tx *gorm.DB) error { ran = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Error("inTx not run")
	}
	if _, err := s.byID(t.Context(), r.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("row still there: %v", err)
	}
	if n := countRedirects(t, s); n != 0 {
		t.Errorf("redirects = %d after delete, want 0 (cascade)", n)
	}
	c := git.Calls()
	if want := "DELETE /internal/v1/repos/" + r.ID.String() + " Bearer " + testSecret; c[len(c)-1] != want {
		t.Errorf("last git call %q, want %q", c[len(c)-1], want)
	}
	if err := s.Delete(t.Context(), r.ID, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

func TestDeleteRollsBack(t *testing.T) {
	t.Parallel()
	git := &fakeGit{}
	s := newTestService(t, git)
	alice := createUser(t, s, "alice")
	r := mustCreate(t, s, alice, "a", KindKata, VisibilityPrivate)

	refused := errors.New("published")
	if err := s.Delete(t.Context(), r.ID, func(*gorm.DB) error { return refused }); !errors.Is(err, refused) {
		t.Errorf("inTx error: %v", err)
	}
	calls := len(git.Calls())
	git.status = http.StatusInternalServerError
	if err := s.Delete(t.Context(), r.ID, nil); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("git 500: %v", err)
	}
	if got := len(git.Calls()); got != calls+1 {
		t.Errorf("git calls = %d, want %d", got, calls+1)
	}
	if _, err := s.byID(t.Context(), r.ID); err != nil {
		t.Errorf("row gone after failed deletes: %v", err)
	}
	if err := newTestService(t, nil).Delete(t.Context(), r.ID, nil); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("disabled: %v", err)
	}
}

func TestAccessRedirect(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	h := internalMux(s)
	alice, bob := createUser(t, s, "alice"), createUser(t, s, "bob")
	pub := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	draft := mustCreate(t, s, alice, "draft", KindKata, VisibilityPrivate)
	for _, c := range []struct {
		r    *Repository
		name string
	}{{pub, "go-bounded-workers"}, {draft, "draft-two"}} {
		if err := s.Rename(t.Context(), c.r.ID, c.name); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name   string
		user   *identity.User
		repo   string
		status int
		target string
	}{
		{"reader", bob, "go-worker-pool", 200, "go-bounded-workers"},
		{"owner of draft", alice, "draft", 200, "draft-two"},
		{"unreadable target", bob, "draft", 404, ""},
	}
	for _, c := range cases {
		code, out := call(t, h, "/internal/v1/git/access", map[string]any{"userId": c.user.ID, "owner": "alice", "name": c.repo})
		if code != c.status {
			t.Errorf("%s: status %d, want %d (%v)", c.name, code, c.status, out)
			continue
		}
		if c.status != 200 {
			continue
		}
		rd, _ := out["redirect"].(map[string]any)
		if rd["owner"] != "alice" || rd["name"] != c.target || out["repositoryId"] != nil {
			t.Errorf("%s: body %v", c.name, out)
		}
	}
}
