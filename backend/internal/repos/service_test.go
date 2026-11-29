package repos

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

func countRepos(t *testing.T, s *Service) int64 {
	t.Helper()
	var n int64
	if err := s.DB.Model(&Repository{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreate(t *testing.T) {
	t.Parallel()
	git := &fakeGit{}
	s := newTestService(t, git)
	alice := createUser(t, s, "alice")
	r := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	got, err := s.byID(t.Context(), r.ID)
	if err != nil || got.Name != "go-worker-pool" || *got.OwnerID != alice.ID {
		t.Fatalf("row = %+v, %v", got, err)
	}
	want := "PUT /internal/v1/repos/" + r.ID.String() + " Bearer " + testSecret
	if c := git.Calls(); len(c) != 1 || c[0] != want {
		t.Fatalf("git calls = %q, want %q", c, want)
	}
}

func TestCreateInvalid(t *testing.T) {
	t.Parallel()
	git := &fakeGit{}
	s := newTestService(t, git)
	alice := createUser(t, s, "alice")
	cases := []struct {
		name  string
		owner *identity.User
		repo  string
		kind  Kind
		vis   Visibility
	}{
		{"bad name", alice, "Go_Pool", KindKata, VisibilitySignedIn},
		{"double hyphen", alice, "go--pool", KindKata, VisibilitySignedIn},
		{"empty name", alice, "", KindKata, VisibilitySignedIn},
		{"too long", alice, strings.Repeat("a", 101), KindKata, VisibilitySignedIn},
		{"bad kind", alice, "x", "lesson", VisibilitySignedIn},
		{"bad visibility", alice, "x", KindKata, "public"},
		{"agent with user owner", alice, "x", KindAgent, VisibilitySignedIn},
		{"visible workspace", alice, "x", KindWorkspace, VisibilitySignedIn},
	}
	for _, c := range cases {
		_, err := s.Create(t.Context(), c.owner, c.repo, c.kind, c.vis)
		var inv *InvalidError
		if !errors.As(err, &inv) {
			t.Errorf("%s: err = %v, want InvalidError", c.name, err)
		}
	}
	if n := countRepos(t, s); n != 0 || len(git.Calls()) != 0 {
		t.Fatalf("rows = %d, git calls = %d", n, len(git.Calls()))
	}
	mustCreate(t, s, alice, strings.Repeat("a", 100), KindKata, VisibilitySignedIn)
}

func TestCreateDuplicate(t *testing.T) {
	t.Parallel()
	git := &fakeGit{}
	s := newTestService(t, git)
	alice, bob := createUser(t, s, "alice"), createUser(t, s, "bob")
	mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	mustCreate(t, s, bob, "go-worker-pool", KindKata, VisibilitySignedIn) // other owner: fine
	mustCreate(t, s, nil, "claude-code", KindAgent, VisibilitySignedIn)
	calls := len(git.Calls())

	if _, err := s.Create(t.Context(), alice, "go-worker-pool", KindWorkspace, VisibilityPrivate); !errors.Is(err, ErrExists) {
		t.Errorf("user duplicate: err = %v", err)
	}
	if _, err := s.Create(t.Context(), nil, "claude-code", KindPersona, VisibilitySignedIn); !errors.Is(err, ErrExists) {
		t.Errorf("platform duplicate: err = %v", err)
	}
	if got := len(git.Calls()); got != calls {
		t.Errorf("git called on duplicate: %d calls, want %d", got, calls)
	}
}

func TestCreateGitFailure(t *testing.T) {
	t.Parallel()
	git := &fakeGit{status: http.StatusInternalServerError}
	s := newTestService(t, git)
	alice := createUser(t, s, "alice")
	if _, err := s.Create(t.Context(), alice, "a", KindKata, VisibilitySignedIn); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("500: err = %v", err)
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	s.git.baseURL = dead.URL
	if _, err := s.Create(t.Context(), alice, "b", KindKata, VisibilitySignedIn); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("unreachable: err = %v", err)
	}
	if n := countRepos(t, s); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
}

func TestCreateDisabled(t *testing.T) {
	t.Parallel()
	s := newTestService(t, nil)
	if s.Enabled() {
		t.Fatal("Enabled() = true without git config")
	}
	alice := createUser(t, s, "alice")
	if _, err := s.Create(t.Context(), alice, "a", KindKata, VisibilitySignedIn); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("err = %v", err)
	}
}

func TestLookup(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	alice := createUser(t, s, "alice")
	mine := mustCreate(t, s, alice, "shared-name", KindKata, VisibilitySignedIn)
	platform := mustCreate(t, s, nil, "shared-name", KindPersona, VisibilitySignedIn)

	if r, err := s.Lookup(t.Context(), "alice", "shared-name"); err != nil || r.ID != mine.ID {
		t.Errorf("by handle: %v, %v", r, err)
	}
	if r, err := s.Lookup(t.Context(), PlatformOwner, "shared-name"); err != nil || r.ID != platform.ID {
		t.Errorf("by katalog: %v, %v", r, err)
	}
	for _, c := range [][2]string{{"alice", "nope"}, {"nobody", "shared-name"}} {
		if _, err := s.Lookup(t.Context(), c[0], c[1]); !errors.Is(err, ErrNotFound) {
			t.Errorf("%v: err = %v, want ErrNotFound", c, err)
		}
	}
}

func TestCloneURL(t *testing.T) {
	t.Parallel()
	s := New(nil, Config{PublicURL: testPublicURL})
	if got, want := s.CloneURL("alice", "go-worker-pool"), "https://www.katalog.test/git/alice/go-worker-pool.git"; got != want {
		t.Errorf("CloneURL = %q, want %q", got, want)
	}
}
