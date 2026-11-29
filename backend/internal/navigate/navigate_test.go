package navigate

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const publicURL = "https://www.katalog.test"

type fixture struct {
	db                      *gorm.DB
	s                       *Service
	bob, alice, carol       *identity.User
	attempt, ws, q, renamed uuid.UUID
}

// No t.Parallel: dbtest.New serialises on the migration lock.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	gdb := dbtest.New(t)
	if err := instance.EnsureSeeded(t.Context(), gdb, config.InstanceSeed{Name: "Katalog", ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := gdb.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	user := func(handle string) *identity.User {
		email := handle + "@example.org"
		u := &identity.User{Handle: handle, Email: &email, EmailVerifiedAt: &now, Role: identity.RoleUser, Status: identity.StatusActive}
		if err := gdb.Create(u).Error; err != nil {
			t.Fatal(err)
		}
		return u
	}
	repo := func(owner *identity.User, name, kind, vis string) uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, now(), now())`, id, owner.ID, name, kind, vis)
		if kind == "kata" {
			exec(`INSERT INTO katas (id, short_id, created_at, updated_at) VALUES (?, ?, now(), now())`, id, id.String()[:8])
		}
		return id
	}
	f := &fixture{db: gdb, bob: user("bob"), alice: user("alice"), carol: user("carol")}
	kata := repo(f.alice, "go-worker-pool", "kata", "signed_in")
	repo(f.alice, "secret", "kata", "private")
	f.renamed = repo(f.alice, "claude-code-first-session", "kata", "signed_in")
	exec(`INSERT INTO repository_redirects (id, owner_id, name, repository_id, created_at, updated_at) VALUES (?, ?, 'cc-first-session', ?, now(), now())`, uuid.New(), f.alice.ID, f.renamed)
	version := uuid.New()
	exec(`INSERT INTO kata_versions (id, kata_id, major, minor, patch, commit_sha, manifest, learner_instructions,
		search_text, created_at, updated_at, published_at) VALUES (?, ?, 1, 0, 0, ?, '{}', '', '', now(), now(), now())`, version, kata, strings.Repeat("a", 40))
	f.attempt = repo(f.bob, "go-worker-pool-1", "attempt", "signed_in")
	exec(`INSERT INTO attempts (id, kata_id, kata_version_id, status, objectives_met, created_at, updated_at)
		VALUES (?, ?, ?, 'in_progress', 0, now(), now())`, f.attempt, kata, version)
	f.q = uuid.New()
	exec(`INSERT INTO questionnaires (id, user_id, title, questions, status, expires_at, created_at, updated_at)
		VALUES (?, ?, 'Before we start', '[]', 'open', now() + interval '1 day', now(), now())`, f.q, f.bob.ID)
	f.s = New(gdb, repos.New(gdb, repos.Config{}), publicURL)
	return f
}

func TestResolve(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, c := range []struct {
		req         Request
		path, label string
	}{
		{Request{Target: "dashboard"}, "/dashboard", "Dashboard"},
		{Request{Target: "katas", Q: "worker pool"}, "/katas?q=worker+pool", "Katas matching “worker pool”"},
		{Request{Target: "kata", Kata: "alice/go-worker-pool", Tab: "reviews"}, "/katas/alice/go-worker-pool/reviews", "alice/go-worker-pool"},
		{Request{Target: "kata", Kata: "alice/cc-first-session"}, "/katas/alice/claude-code-first-session", "alice/claude-code-first-session"},
		{Request{Target: "my-katas"}, "/katas/mine", "My katas"},
		{Request{Target: "attempts"}, "/katas/attempts", "My attempts"},
		{Request{Target: "attempt", ID: f.attempt.String()}, "/attempts/" + f.attempt.String(), "Attempt go-worker-pool-1"},
		{Request{Target: "questionnaires"}, "/bob/questionnaires", "Questionnaires"},
		{Request{Target: "questionnaire", ID: f.q.String()}, "/q/" + f.q.String(), "Before we start"},
		{Request{Target: "profile"}, "/bob", "@bob"},
		{Request{Target: "profile", Handle: "alice"}, "/alice", "@alice"},
	} {
		path, label, err := f.s.Resolve(t.Context(), f.bob, c.req)
		if err != nil || path != c.path || label != c.label {
			t.Errorf("%+v: got %q %q %v, want %q %q", c.req, path, label, err, c.path, c.label)
		}
	}
}

func TestResolveRefuses(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, c := range []struct {
		user *identity.User
		req  Request
		bad  bool // else not found
	}{
		{f.bob, Request{Target: "url"}, true},
		{f.bob, Request{Target: "dashboard", ID: f.attempt.String()}, true},
		{f.bob, Request{Target: "kata", Kata: "alice/go-worker-pool", Tab: "settings"}, true},
		{f.bob, Request{Target: "attempt", ID: "nope"}, true},
		{f.carol, Request{Target: "kata", Kata: "alice/secret"}, false},
		{f.alice, Request{Target: "questionnaire", ID: f.q.String()}, false},
		{f.bob, Request{Target: "attempt", ID: uuid.NewString()}, false},
		{f.bob, Request{Target: "profile", Handle: "nobody"}, false},
	} {
		_, _, err := f.s.Resolve(t.Context(), c.user, c.req)
		var bad errBad
		if c.bad && !errors.As(err, &bad) || !c.bad && !errors.Is(err, errNotFound) {
			t.Errorf("%+v: got %v", c.req, err)
		}
	}
}

func TestShownFollowsPresence(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, err := f.s.Navigate(t.Context(), f.bob, nil, Request{Target: "dashboard"})
	if err != nil || a.Shown || a.Tabs != 0 || a.URL != publicURL+"/dashboard" {
		t.Fatalf("without a following tab: %+v %v", a, err)
	}
	p := events.DBPresence{DB: f.db}
	stream := uuid.New()
	if err := p.Open(t.Context(), f.bob.ID, stream); err != nil {
		t.Fatal(err)
	}
	if a, err = f.s.Navigate(t.Context(), f.bob, nil, Request{Target: "dashboard"}); err != nil || !a.Shown || a.Tabs != 1 {
		t.Fatalf("with a following tab: %+v %v", a, err)
	}
	if a, _ = f.s.Navigate(t.Context(), f.alice, nil, Request{Target: "dashboard"}); a.Shown {
		t.Fatal("bob's tab counted for alice")
	}
	if err := f.db.Exec("UPDATE follow_streams SET seen_at = now() - interval '2 minutes'").Error; err != nil {
		t.Fatal(err)
	}
	if a, _ = f.s.Navigate(t.Context(), f.bob, nil, Request{Target: "dashboard"}); a.Shown {
		t.Fatal("stale presence counted")
	}
	if err := p.Close(t.Context(), stream); err != nil {
		t.Fatal(err)
	}
}

func TestHandlerRateLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := http.HandlerFunc(f.s.handle)
	do := func(body string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/navigate", bytes.NewBufferString(body))
		r = r.WithContext(identity.WithUser(r.Context(), f.bob))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := do(`{"target":"url","url":"https://evil.example/"}`); c != http.StatusBadRequest {
		t.Fatalf("unknown field: %d", c)
	}
	for i := 2; i <= Limit; i++ {
		if c := do(`{"target":"dashboard"}`); c != http.StatusOK {
			t.Fatalf("request %d: %d", i, c)
		}
	}
	if c := do(`{"target":"dashboard"}`); c != http.StatusTooManyRequests {
		t.Fatalf("request %d: %d, want 429", Limit+1, c)
	}
	f.s.now = func() time.Time { return time.Now().Add(2 * Window) }
	var a Answer
	r := httptest.NewRequest(http.MethodPost, "/api/v1/navigate", bytes.NewBufferString(`{"target":"dashboard"}`))
	r = r.WithContext(identity.WithUser(r.Context(), f.bob))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &a) != nil || a.Path != "/dashboard" {
		t.Fatalf("after the window: %d %s", w.Code, w.Body)
	}
}
