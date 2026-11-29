package katas

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

var shortIDRe = regexp.MustCompile(`^[0-9abcdefghjkmnpqrstvwxyz]{8}$`)

func TestShortIDFormat(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for range 1000 {
		id := newShortID()
		if !shortIDRe.MatchString(id) {
			t.Fatalf("newShortID() = %q", id)
		}
		seen[id] = true
	}
	if len(seen) < 999 {
		t.Fatalf("only %d distinct ids in 1000 draws", len(seen))
	}
	for in, want := range map[string]string{"7m3q9xk2": "7m3q9xk2", "7M3Q9XK2": "7m3q9xk2", "0123abyz": "0123abyz"} {
		if got, ok := parseShortID(in); !ok || got != want {
			t.Errorf("parseShortID(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "7m3q9xk", "7m3q9xk22", "7m3q9xki", "7m3q9xkl", "7m3q9xko", "7m3q9xku", "7M3Q9XKI",
		"7m3q9xk-", "7m3q9xK", "7m3q9xké"} {
		if got, ok := parseShortID(in); ok {
			t.Errorf("parseShortID(%q) = %q, want rejected", in, got)
		}
	}
}

func shortID(t *testing.T, s *Service, r *repos.Repository) string {
	t.Helper()
	var k Kata
	if err := s.DB.Take(&k, "id = ?", r.ID).Error; err != nil {
		t.Fatal(err)
	}
	return k.ShortID
}

// draws makes newShortID return ids in turn (then fresh random ones) for the rest of the test.
func draws(t *testing.T, ids ...string) {
	orig := newShortID
	t.Cleanup(func() { newShortID = orig })
	newShortID = func() string {
		if len(ids) == 0 {
			return orig()
		}
		id := ids[0]
		ids = ids[1:]
		return id
	}
}

func TestShortIDCollisionRedraws(t *testing.T) {
	s, _ := newTestService(t)
	u, first := newKata(t, s)
	taken := shortID(t, s, first)

	// Create: the first draw is taken, the second is used.
	draws(t, taken, "7m3q9xk2")
	r, err := s.Create(t.Context(), u, "", "second")
	if err != nil || shortID(t, s, r) != "7m3q9xk2" {
		t.Fatalf("create after collision: %v", err)
	}

	// ensureKata (recovery): a collision is retried, not swallowed by ON CONFLICT.
	orphan, err := s.Repos.Create(t.Context(), u, "orphan", repos.KindKata, repos.VisibilityPrivate)
	if err != nil {
		t.Fatal(err)
	}
	draws(t, taken, "7m3q9xk2", "8m3q9xk2")
	if got, err := s.Create(t.Context(), u, "", "orphan"); err != nil || got.ID != orphan.ID || shortID(t, s, orphan) != "8m3q9xk2" {
		t.Fatalf("recovery after collisions: %v", err)
	}

	// Every draw taken: an error, and no row.
	lost, err := s.Repos.Create(t.Context(), u, "lost", repos.KindKata, repos.VisibilityPrivate)
	if err != nil {
		t.Fatal(err)
	}
	draws(t, taken, taken, taken, taken, taken)
	if _, err := s.ensureKata(t.Context(), lost.ID); err == nil || hasKataRow(t, s, lost) {
		t.Fatalf("all draws taken: err %v", err)
	}
}

func TestShortIDInResponses(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want := func(m map[string]any, id string) {
		t.Helper()
		if !shortIDRe.MatchString(id) || m["shortId"] != id || m["shortUrl"] != "https://www.katalog.test/k/"+id {
			t.Fatalf("short id %q, response %v", id, m)
		}
	}
	code, m := e.do(e.alice, "POST", "/api/v1/katas", `{"name":"new-kata"}`)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, m)
	}
	r, err := e.s.Repos.Lookup(t.Context(), "alice", "new-kata")
	if err != nil {
		t.Fatal(err)
	}
	want(m, shortID(t, e.s, r))

	id := shortID(t, e.s, e.repo)
	_, m = e.do(nil, "GET", "/api/v1/katas/alice/go-worker-pool", "")
	want(m, id)
	_, m = e.do(e.alice, "POST", "/api/v1/katas/alice/go-worker-pool/sync", "")
	want(m, id)

	// List items stay without it.
	_, m = e.do(nil, "GET", "/api/v1/katas", "")
	if _, ok := m["katas"].([]any)[0].(map[string]any)["shortId"]; ok {
		t.Fatalf("list item carries shortId: %v", m)
	}
}

func TestShortLinks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	mux := http.NewServeMux()
	MountShortLinks(mux, e.s, func(h http.Handler) http.Handler { return h })
	get := func(u *identity.User, path, accept string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		if u != nil {
			r = r.WithContext(identity.WithUser(r.Context(), u))
		}
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	redirects := func(u *identity.User, path, loc string) {
		t.Helper()
		if w := get(u, path, ""); w.Code != http.StatusFound || w.Header().Get("Location") != loc {
			t.Fatalf("%s: %d %q, want 302 %q", path, w.Code, w.Header().Get("Location"), loc)
		}
	}
	missing := func(u *identity.User, path string) {
		t.Helper()
		if w := get(u, path, ""); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"not_found"`) {
			t.Fatalf("%s: %d %s, want 404 not_found", path, w.Code, w.Body)
		}
	}
	id, draft := shortID(t, e.s, e.repo), shortID(t, e.s, e.draft)

	redirects(nil, "/k/"+id, "/katas/alice/go-worker-pool")
	redirects(e.bob, "/k/"+id, "/katas/alice/go-worker-pool")
	redirects(nil, "/k/"+id+"/files/pool.go?version=v1.0.0", "/katas/alice/go-worker-pool/files/pool.go?version=v1.0.0")
	redirects(nil, "/k/"+id+"/files/a%20b.go", "/katas/alice/go-worker-pool/files/a%20b.go")
	redirects(nil, "/k/"+strings.ToUpper(id), "/katas/alice/go-worker-pool")

	// Drafts: the owner only.
	redirects(e.alice, "/k/"+draft, "/katas/alice/draft-kata")
	missing(e.bob, "/k/"+draft)
	missing(nil, "/k/"+draft)

	// Unknown and malformed ids; a browser gets a page.
	unknown := "zzzzzzzz"
	if unknown == id || unknown == draft {
		unknown = "yyyyyyyy"
	}
	missing(nil, "/k/"+unknown)
	missing(nil, "/k/"+unknown+"/files/x")
	missing(nil, "/k/7m3q9xkl")
	if w := get(nil, "/k/"+unknown, "text/html,application/xhtml+xml"); w.Code != http.StatusNotFound ||
		!strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") || !strings.Contains(w.Body.String(), "No kata at this link") {
		t.Fatalf("html 404: %d %s", w.Code, w.Body)
	}

	// A handle change moves the target; the short id stays.
	if err := e.s.DB.Model(e.alice).Update("handle", "alicia").Error; err != nil {
		t.Fatal(err)
	}
	if shortID(t, e.s, e.repo) != id {
		t.Fatal("short id changed with the owner's handle")
	}
	redirects(nil, "/k/"+id, "/katas/alicia/go-worker-pool")

	// A platform kata redirects to the katalog segment.
	r, err := e.s.Create(t.Context(), e.admin, "katalog", "intro")
	if err != nil {
		t.Fatal(err)
	}
	redirects(e.admin, "/k/"+shortID(t, e.s, r), "/katas/katalog/intro")
}
