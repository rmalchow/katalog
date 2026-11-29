package katas

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// raw calls the api as u (anonymous when nil) and returns the recorder, for status and headers.
func (e *env) raw(u *identity.User, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if u != nil {
		r = r.WithContext(identity.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	return w
}

func (e *env) versionCount(t *testing.T, r *repos.Repository) int64 {
	t.Helper()
	var n int64
	if err := e.s.DB.Model(&KataVersion{}).Where("kata_id = ?", r.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRenameKata(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	draftShort := shortID(t, e.s, e.draft)

	// Rename a draft: new name and clone URL, same short id.
	code, m := e.do(e.alice, "PATCH", "/api/v1/katas/alice/draft-kata", `{"name":"claude-code-first-session"}`)
	if code != 200 || m["name"] != "claude-code-first-session" || m["draft"] != true || m["visibility"] != "private" ||
		m["cloneUrl"] != "https://www.katalog.test/git/alice/claude-code-first-session.git" ||
		m["shortId"] != draftShort || m["owner"] != "alice" {
		t.Fatalf("rename draft: %d %v", code, m)
	}

	// Rename a published kata: both versions under the new name; same name again is a no-op.
	code, m = e.do(e.alice, "PATCH", "/api/v1/katas/alice/go-worker-pool", `{"name":"go-bounded-workers"}`)
	if code != 200 || m["name"] != "go-bounded-workers" || m["draft"] != false || m["visibility"] != "signed_in" {
		t.Fatalf("rename published: %d %v", code, m)
	}
	if code, m = e.do(e.bob, "GET", "/api/v1/katas/alice/go-bounded-workers/versions", ""); code != 200 || len(m["versions"].([]any)) != 2 {
		t.Fatalf("versions after rename: %d %v", code, m)
	}
	if code, m = e.do(e.alice, "PATCH", "/api/v1/katas/alice/go-bounded-workers", `{"name":"go-bounded-workers"}`); code != 200 || m["name"] != "go-bounded-workers" {
		t.Fatalf("same name: %d %v", code, m)
	}

	// Name taken, invalid name, another user, a non-reader.
	if code, m = e.do(e.alice, "PATCH", "/api/v1/katas/alice/go-bounded-workers", `{"name":"claude-code-first-session"}`); code != 409 || errCode(m) != "repository_exists" {
		t.Errorf("name taken: %d %v", code, m)
	}
	if code, m = e.do(e.alice, "PATCH", "/api/v1/katas/alice/go-bounded-workers", `{"name":"Go_Workers"}`); code != 400 || errCode(m) != "invalid_repository" {
		t.Errorf("invalid name: %d %v", code, m)
	}
	if code, m = e.do(e.bob, "PATCH", "/api/v1/katas/alice/go-bounded-workers", `{"name":"mine"}`); code != 403 || errCode(m) != "forbidden" {
		t.Errorf("bob renames: %d %v", code, m)
	}
	if code, _ = e.do(e.bob, "PATCH", "/api/v1/katas/alice/claude-code-first-session", `{"name":"mine"}`); code != 404 {
		t.Errorf("bob renames a draft: %d", code)
	}
	if code, _ = e.do(nil, "PATCH", "/api/v1/katas/alice/go-bounded-workers", `{"name":"mine"}`); code != 401 {
		t.Errorf("anonymous: %d", code)
	}
	// Bodies: nothing to change, an unknown visibility, unknown fields.
	for _, body := range []string{`{}`, `{"visibility":"public"}`, `{"name":"x","owner":"bob"}`, `{"visibility":1}`} {
		if code, m = e.do(e.alice, "PATCH", "/api/v1/katas/alice/go-bounded-workers", body); code != 400 || errCode(m) != "bad_request" {
			t.Errorf("%s: %d %v", body, code, m)
		}
	}
}

// A rename that fails rolls back the visibility change of the same request (design Decision 1).
func TestPatchAllOrNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	code, m := e.do(e.alice, "PATCH", "/api/v1/katas/alice/go-worker-pool", `{"name":"draft-kata","visibility":"private"}`)
	if code != 409 || errCode(m) != "repository_exists" {
		t.Fatalf("rename onto a taken name: %d %v", code, m)
	}
	if code, m = e.do(e.alice, "GET", "/api/v1/katas/alice/go-worker-pool", ""); code != 200 || m["visibility"] != "signed_in" {
		t.Fatalf("after the failed patch: %d %v", code, m)
	}
}

func TestRenamedKataAddresses(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if code, m := e.do(e.alice, "PATCH", "/api/v1/katas/alice/go-worker-pool", `{"name":"go-bounded-workers"}`); code != 200 {
		t.Fatalf("rename: %d %v", code, m)
	}
	for path, want := range map[string]string{
		"/api/v1/katas/alice/go-worker-pool":                             "/api/v1/katas/alice/go-bounded-workers",
		"/api/v1/katas/ALICE/go-worker-pool/versions":                    "/api/v1/katas/alice/go-bounded-workers/versions",
		"/api/v1/katas/alice/go-worker-pool/versions/latest":             "/api/v1/katas/alice/go-bounded-workers/versions/latest",
		"/api/v1/katas/alice/go-worker-pool/tree?ref=v1.0.0":             "/api/v1/katas/alice/go-bounded-workers/tree?ref=v1.0.0",
		"/api/v1/katas/alice/go-worker-pool/files/pool.go?ref=v1.0.0":    "/api/v1/katas/alice/go-bounded-workers/files/pool.go?ref=v1.0.0",
		"/api/v1/katas/alice/go-worker-pool/files/a%20b/c.go?ref=v1.0.0": "/api/v1/katas/alice/go-bounded-workers/files/a%20b/c.go?ref=v1.0.0",
	} {
		for _, method := range []string{"GET", "HEAD"} {
			w := e.raw(e.bob, method, path, "")
			if w.Code != http.StatusFound || w.Header().Get("Location") != want {
				t.Errorf("%s %s: %d %q, want 302 %q", method, path, w.Code, w.Header().Get("Location"), want)
			}
		}
	}
	// The location answers: the file under its new path.
	if code, m := e.do(e.bob, "GET", "/api/v1/katas/alice/go-bounded-workers/files/pool.go?ref=v1.0.0", ""); code != 200 || m["path"] != "pool.go" {
		t.Errorf("file at the new path: %d %v", code, m)
	}
	// Public metadata redirects anonymous clients too; the files need a user (401 before any lookup).
	if w := e.raw(nil, "GET", "/api/v1/katas/alice/go-worker-pool", ""); w.Code != http.StatusFound {
		t.Errorf("anonymous old path: %d", w.Code)
	}
	if w := e.raw(nil, "GET", "/api/v1/katas/alice/go-worker-pool/tree", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("anonymous old tree: %d", w.Code)
	}

	// Writes at the old path: 404, nothing changes.
	for _, c := range [][3]string{{"PATCH", `{"name":"x"}`}, {"DELETE", ""}, {"POST", ""}} {
		path := "/api/v1/katas/alice/go-worker-pool"
		if c[0] == "POST" {
			path += "/sync"
		}
		if code, m := e.do(e.alice, c[0], path, c[1]); code != 404 || errCode(m) != "not_found" {
			t.Errorf("%s old path: %d %v", c[0], code, m)
		}
	}
	if r, err := e.s.Repos.Lookup(t.Context(), "alice", "go-bounded-workers"); err != nil || r.ID != e.repo.ID {
		t.Fatalf("kata after writes to the old path: %v %v", r, err)
	}

	// A renamed draft: its owner is redirected, others get 404; a write to the old path deletes nothing.
	if code, m := e.do(e.alice, "PATCH", "/api/v1/katas/alice/draft-kata", `{"name":"draft-two"}`); code != 200 {
		t.Fatalf("rename draft: %d %v", code, m)
	}
	if w := e.raw(e.alice, "GET", "/api/v1/katas/alice/draft-kata", ""); w.Code != http.StatusFound {
		t.Errorf("owner old draft path: %d", w.Code)
	}
	for _, u := range []*identity.User{e.bob, nil} {
		if code, _ := e.do(u, "GET", "/api/v1/katas/alice/draft-kata", ""); code != 404 {
			t.Errorf("%v: old draft path %d", u, code)
		}
	}
	if code, _ := e.do(e.alice, "DELETE", "/api/v1/katas/alice/draft-kata", ""); code != 404 {
		t.Errorf("delete old draft path: %d", code)
	}
	if _, err := e.s.Repos.Lookup(t.Context(), "alice", "draft-two"); err != nil {
		t.Fatalf("draft deleted through its old path: %v", err)
	}

	// The redirect lapses when the name is taken again.
	if code, _ := e.do(e.alice, "POST", "/api/v1/katas", `{"name":"go-worker-pool"}`); code != 201 {
		t.Fatalf("reuse name: %d", code)
	}
	if code, m := e.do(e.alice, "GET", "/api/v1/katas/alice/go-worker-pool", ""); code != 200 || m["draft"] != true {
		t.Errorf("reused name: %d %v", code, m)
	}
}

func TestDeleteDraft(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// Another user: 404 for a draft he cannot see, 403 for a published kata he can.
	if code, m := e.do(e.bob, "DELETE", "/api/v1/katas/alice/draft-kata", ""); code != 404 || errCode(m) != "not_found" {
		t.Errorf("bob deletes draft: %d %v", code, m)
	}
	if code, m := e.do(e.bob, "DELETE", "/api/v1/katas/alice/go-worker-pool", ""); code != 403 || errCode(m) != "forbidden" {
		t.Errorf("bob deletes published: %d %v", code, m)
	}

	// Published: 409, versions untouched.
	if code, m := e.do(e.alice, "DELETE", "/api/v1/katas/alice/go-worker-pool", ""); code != 409 || errCode(m) != "kata_published" {
		t.Errorf("delete published: %d %v", code, m)
	}
	if n := e.versionCount(t, e.repo); n != 2 {
		t.Errorf("versions after refused delete: %d", n)
	}

	// Git service unavailable: 503, the draft stays.
	down := *e.s
	down.Repos = repos.New(e.s.DB, repos.Config{PublicURL: "https://www.katalog.test", GitInternalURL: "http://127.0.0.1:1",
		InternalSecret: "0123456789abcdef0123456789abcdef"})
	downMux := http.NewServeMux()
	Mount(downMux, &down)
	r := httptest.NewRequest("DELETE", "/api/v1/katas/alice/draft-kata", nil).WithContext(identity.WithUser(t.Context(), e.alice))
	w := httptest.NewRecorder()
	downMux.ServeHTTP(w, r)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "git_unavailable") {
		t.Errorf("git down: %d %s", w.Code, w.Body)
	}
	if _, err := e.s.Repos.Lookup(t.Context(), "alice", "draft-kata"); err != nil {
		t.Fatalf("draft gone after failed delete: %v", err)
	}

	// Delete: 204, the kata (and so its clone URL, which resolves through Lookup) is gone, the
	// katas row too, and the name is free again.
	if w := e.raw(e.alice, "DELETE", "/api/v1/katas/alice/draft-kata", ""); w.Code != 204 || w.Body.Len() != 0 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if code, _ := e.do(e.alice, "GET", "/api/v1/katas/alice/draft-kata", ""); code != 404 {
		t.Errorf("deleted kata: %d", code)
	}
	if _, err := e.s.Repos.Lookup(t.Context(), "alice", "draft-kata"); !errors.Is(err, repos.ErrNotFound) {
		t.Errorf("deleted repo lookup: %v", err)
	}
	if hasKataRow(t, e.s, e.draft) {
		t.Error("katas row left")
	}
	if code, m := e.do(e.alice, "POST", "/api/v1/katas", `{"name":"draft-kata"}`); code != 201 {
		t.Errorf("recreate: %d %v", code, m)
	}

	// A renamed draft takes its redirects with it.
	if code, _ := e.do(e.alice, "PATCH", "/api/v1/katas/alice/draft-kata", `{"name":"draft-b"}`); code != 200 {
		t.Fatal("rename")
	}
	if code, _ := e.do(e.alice, "DELETE", "/api/v1/katas/alice/draft-b", ""); code != 204 {
		t.Fatal("delete renamed")
	}
	if _, err := e.s.Repos.Redirect(t.Context(), "alice", "draft-kata"); !errors.Is(err, repos.ErrNotFound) {
		t.Errorf("redirect left: %v", err)
	}
}

func TestPrivateKata(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	mux := http.NewServeMux()
	MountShortLinks(mux, e.s, func(h http.Handler) http.Handler { return h })
	short := "/k/" + shortID(t, e.s, e.repo)
	shortLink := func(u *identity.User) int {
		r := httptest.NewRequest("GET", short, nil)
		if u != nil {
			r = r.WithContext(identity.WithUser(r.Context(), u))
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	listed := func(u *identity.User) bool {
		_, m := e.do(u, "GET", "/api/v1/katas?owner=alice", "")
		return slices.Contains(names(m), "go-worker-pool")
	}
	paths := []string{"", "/versions", "/versions/v1.0.0", "/versions/latest", "/tree", "/files/pool.go", "/attempts"}
	kp := "/api/v1/katas/alice/go-worker-pool"

	code, m := e.do(e.alice, "PATCH", kp, `{"visibility":"private"}`)
	if code != 200 || m["visibility"] != "private" || m["draft"] != false || m["latestVersion"] == nil {
		t.Fatalf("make private: %d %v", code, m)
	}
	for _, p := range paths[:6] { // /attempts is the attempts package's
		if code, _ := e.do(e.bob, "GET", kp+p, ""); code != 404 {
			t.Errorf("bob %s: %d", p, code)
		}
		if code, _ := e.do(e.alice, "GET", kp+p, ""); code != 200 {
			t.Errorf("alice %s: %d", p, code)
		}
	}
	if code, _ := e.do(nil, "GET", kp, ""); code != 404 {
		t.Errorf("anonymous: %d", code)
	}
	if repos.CanRead(e.bob, e.reload(t, e.repo)) {
		t.Error("bob may still read the repository (clone URL)")
	}
	if c := shortLink(e.bob); c != 404 {
		t.Errorf("bob short link: %d", c)
	}
	if c := shortLink(e.alice); c != http.StatusFound {
		t.Errorf("alice short link: %d", c)
	}
	if listed(e.bob) || listed(nil) || !listed(e.alice) {
		t.Errorf("listing: bob %v, anonymous %v, alice %v", listed(e.bob), listed(nil), listed(e.alice))
	}
	_, m = e.do(e.alice, "GET", "/api/v1/katas?owner=alice", "")
	for _, k := range m["katas"].([]any) {
		k := k.(map[string]any)
		if want := map[string][2]any{"go-worker-pool": {"private", false}, "draft-kata": {"private", true}}[k["name"].(string)]; k["visibility"] != want[0] || k["draft"] != want[1] {
			t.Errorf("listed %v, want visibility/draft %v", k, want)
		}
	}
	// A rename of a private kata redirects only its writers.
	if code, _ := e.do(e.alice, "PATCH", kp, `{"name":"go-hidden"}`); code != 200 {
		t.Fatal("rename private")
	}
	if code, _ := e.do(e.bob, "GET", kp, ""); code != 404 {
		t.Errorf("bob old path of private kata: %d", code)
	}
	if code, m := e.do(e.alice, "PATCH", "/api/v1/katas/alice/go-hidden", `{"name":"go-worker-pool","visibility":"private"}`); code != 200 || m["name"] != "go-worker-pool" {
		t.Fatalf("rename back with the same visibility: %d %v", code, m)
	}

	// A new version stays private.
	e.f.tag("refs/tags/v1.2.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), e.reload(t, e.repo)); err != nil {
		t.Fatal(err)
	}
	if code, m = e.do(e.alice, "GET", kp, ""); code != 200 || m["visibility"] != "private" ||
		m["latestVersion"].(map[string]any)["version"] != "v1.2.0" {
		t.Fatalf("after v1.2.0: %d %v", code, m)
	}

	// Readable again.
	if code, m = e.do(e.alice, "PATCH", kp, `{"visibility":"signed_in"}`); code != 200 || m["visibility"] != "signed_in" {
		t.Fatalf("readable again: %d %v", code, m)
	}
	if code, _ := e.do(e.bob, "GET", kp+"/versions/v1.2.0", ""); code != 200 || !listed(e.bob) || shortLink(e.bob) != http.StatusFound ||
		!repos.CanRead(e.bob, e.reload(t, e.repo)) {
		t.Errorf("bob after readable again: %d listed %v", code, listed(e.bob))
	}

	// A draft's visibility cannot change; a reader cannot change it either.
	for _, v := range []string{"signed_in", "private"} {
		if code, m = e.do(e.alice, "PATCH", "/api/v1/katas/alice/draft-kata", `{"visibility":"`+v+`"}`); code != 409 || errCode(m) != "kata_draft" {
			t.Errorf("draft %s: %d %v", v, code, m)
		}
	}
	if code, m = e.do(e.alice, "PATCH", "/api/v1/katas/alice/draft-kata", `{"name":"renamed","visibility":"signed_in"}`); code != 409 {
		t.Errorf("draft rename + visibility: %d %v", code, m)
	}
	if _, err := e.s.Repos.Lookup(t.Context(), "alice", "draft-kata"); err != nil {
		t.Errorf("refused patch renamed the draft: %v", err)
	}
	if code, m = e.do(e.bob, "PATCH", kp, `{"visibility":"private"}`); code != 403 || errCode(m) != "forbidden" {
		t.Errorf("bob makes private: %d %v", code, m)
	}
}

// reload reads r again (Sync and the access checks take the stored row).
func (e *env) reload(t *testing.T, r *repos.Repository) *repos.Repository {
	t.Helper()
	var out repos.Repository
	if err := e.s.DB.Take(&out, "id = ?", r.ID).Error; err != nil {
		t.Fatal(err)
	}
	return &out
}

func TestSyncFirstPublishOnly(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	_, r := newKata(t, s)
	// A draft without tags stays private.
	if err := s.Sync(t.Context(), r); err != nil || r.Visibility != repos.VisibilityPrivate {
		t.Fatalf("no versions: %v %s", err, r.Visibility)
	}
	f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := s.Sync(t.Context(), r); err != nil || r.Visibility != repos.VisibilitySignedIn {
		t.Fatalf("first publish: %v %s", err, r.Visibility)
	}
	// Made private, then synced again (nothing new, or a new version): stays private.
	if err := s.Repos.SetVisibility(t.Context(), r.ID, repos.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	r.Visibility = repos.VisibilityPrivate
	for _, tag := range []string{"", "refs/tags/v1.1.0"} {
		if tag != "" {
			f.tag(tag, kataDir(t, nil))
		}
		if err := s.Sync(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		var stored repos.Repository
		if err := s.DB.Take(&stored, "id = ?", r.ID).Error; err != nil || stored.Visibility != repos.VisibilityPrivate || r.Visibility != repos.VisibilityPrivate {
			t.Fatalf("after sync %q: %v %s", tag, err, stored.Visibility)
		}
	}
}
