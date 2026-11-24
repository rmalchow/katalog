package repos

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

const (
	testPublicURL = "https://www.katalog.test"
	testSecret    = "0123456789abcdef0123456789abcdef" // 32 characters
)

// newTestService returns a Service on a fresh schema talking to gitHandler as the git binary;
// nil leaves git hosting disabled.
func newTestService(t *testing.T, gitHandler http.Handler) *Service {
	t.Helper()
	cfg := Config{PublicURL: testPublicURL}
	if gitHandler != nil {
		srv := httptest.NewServer(gitHandler)
		t.Cleanup(srv.Close)
		cfg.GitInternalURL, cfg.InternalSecret = srv.URL, testSecret
	}
	return New(dbtest.New(t), cfg)
}

// fakeGit records the requests it gets and answers status (200 when zero).
type fakeGit struct {
	status int
	mu     sync.Mutex
	calls  []string // "METHOD path auth"
}

func (f *fakeGit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
	f.mu.Unlock()
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (f *fakeGit) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

var userSeq atomic.Int64

// createUser inserts an active user with the given handle ("" for a unique one).
func createUser(t *testing.T, s *Service, handle string, mods ...func(*identity.User)) *identity.User {
	t.Helper()
	if handle == "" {
		handle = fmt.Sprintf("user-%d", userSeq.Add(1))
	}
	u := &identity.User{Handle: handle, Role: identity.RoleUser, Status: identity.StatusActive}
	for _, m := range mods {
		m(u)
	}
	if err := s.DB.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

func asAdmin(u *identity.User) { u.Role = identity.RoleAdmin }

// mustCreate creates a repo through the service or fails the test.
func mustCreate(t *testing.T, s *Service, owner *identity.User, name string, kind Kind, vis Visibility) *Repository {
	t.Helper()
	r, err := s.Create(t.Context(), owner, name, kind, vis)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// serve runs one request through h with an optional Authorization header.
func serve(h http.Handler, method, target, body, auth string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
