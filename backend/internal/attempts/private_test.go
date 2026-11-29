package attempts

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const fullReview = `{"id":"all-results","met":true},{"id":"bounded-concurrency","met":true},{"id":"clean-cancellation","met":true}]}`

// Attempts at private katas: the learner keeps working, the author still reviews, nobody starts.
func TestAttemptsAtPrivateKata(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	id := a.ID.String()
	if err := f.s.Repos.SetVisibility(t.Context(), f.kata.ID, repos.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	kataOf := func(m map[string]any) map[string]any { return m["kata"].(map[string]any) }

	// Learner: detail and list name the kata, not available; submit and an AI review work.
	code, d := f.do(f.bob, "GET", "/api/v1/attempts/"+id, "")
	if k := kataOf(d); code != 200 || k["owner"] != "alice" || k["name"] != "go-worker-pool" || k["title"] == "" ||
		k["available"] != false || len(d["objectives"].([]any)) != 3 {
		t.Fatalf("bob detail: %d %v", code, d)
	}
	_, list := f.do(f.bob, "GET", "/api/v1/attempts", "")
	if k := kataOf(list["attempts"].([]any)[0].(map[string]any)); k["available"] != false {
		t.Errorf("bob list: %v", k)
	}
	var attemptRepo repos.Repository
	if err := f.s.DB.Take(&attemptRepo, "id = ?", a.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !repos.CanWrite(f.bob, &attemptRepo) {
		t.Error("bob can no longer push to his attempt")
	}
	code, sub := f.do(f.bob, "POST", "/api/v1/attempts/"+id+"/submissions", `{"commit":"`+strings.Repeat("a", 40)+`"}`)
	if code != 201 {
		t.Fatalf("submit: %d %v", code, sub)
	}
	reviews := "/api/v1/submissions/" + sub["id"].(string) + "/reviews"
	if code, m := f.do(f.bob, "POST", reviews, `{"reviewerKind":"ai","verdict":"needs_work","summary":"s","objectives":[`+fullReview); code != 201 {
		t.Fatalf("ai review: %d %v", code, m)
	}

	// Author: available, and a human review.
	if code, d = f.do(f.alice, "GET", "/api/v1/attempts/"+id, ""); code != 200 || kataOf(d)["available"] != true {
		t.Fatalf("alice detail: %d %v", code, d)
	}
	if code, m := f.do(f.alice, "POST", reviews, `{"reviewerKind":"human","verdict":"passed","summary":"s","objectives":[`+fullReview); code != 201 {
		t.Fatalf("human review: %d %v", code, m)
	}

	// The kata repository (fetching new versions) is no longer readable for bob.
	var kataRepo repos.Repository
	if err := f.s.DB.Take(&kataRepo, "id = ?", f.kata.ID).Error; err != nil {
		t.Fatal(err)
	}
	if repos.CanRead(f.bob, &kataRepo) {
		t.Error("bob may still fetch the private kata")
	}

	// Nobody starts an attempt, not even the author; attempts of the kata are the author's only.
	for _, u := range []*identity.User{f.alice, f.bob} {
		if code, m := f.do(u, "POST", "/api/v1/attempts", `{"kata":"alice/go-worker-pool"}`); code != 404 || errCode(m) != "not_found" {
			t.Errorf("%s starts: %d %v", u.Handle, code, m)
		}
	}
	if code, _ := f.do(f.bob, "GET", "/api/v1/katas/alice/go-worker-pool/attempts", ""); code != 404 {
		t.Errorf("bob kata attempts: %d", code)
	}
	if code, _ := f.do(f.alice, "GET", "/api/v1/katas/alice/go-worker-pool/attempts", ""); code != 200 {
		t.Errorf("alice kata attempts: %d", code)
	}

	// Readable again: available for bob again.
	if err := f.s.Repos.SetVisibility(t.Context(), f.kata.ID, repos.VisibilitySignedIn); err != nil {
		t.Fatal(err)
	}
	if _, d = f.do(f.bob, "GET", "/api/v1/attempts/"+id, ""); kataOf(d)["available"] != true {
		t.Errorf("bob after readable again: %v", kataOf(d))
	}
}

// A renamed kata: attempts follow it, the attempt keeps its name, old names redirect only in paths.
func TestAttemptsAtRenamedKata(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	if err := f.s.Repos.Rename(t.Context(), f.kata.ID, "go-bounded-workers"); err != nil {
		t.Fatal(err)
	}
	_, d := f.do(f.bob, "GET", "/api/v1/attempts/"+a.ID.String(), "")
	if k := d["kata"].(map[string]any); k["name"] != "go-bounded-workers" || d["name"] != "go-worker-pool-1" {
		t.Errorf("attempt after rename: %v", d)
	}
	if code, m := f.do(f.bob, "POST", "/api/v1/attempts", `{"kata":"alice/go-worker-pool"}`); code != 404 || errCode(m) != "not_found" {
		t.Errorf("old name in body: %d %v", code, m)
	}

	mux := http.NewServeMux()
	Mount(mux, f.s)
	r := httptest.NewRequest("GET", "/api/v1/katas/alice/go-worker-pool/attempts?limit=1", nil).
		WithContext(identity.WithUser(t.Context(), f.carol))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/api/v1/katas/alice/go-bounded-workers/attempts?limit=1" {
		t.Errorf("old attempts path: %d %q", w.Code, w.Header().Get("Location"))
	}
	if code, m := f.do(f.carol, "GET", "/api/v1/katas/alice/go-bounded-workers/attempts", ""); code != 200 || m["started"] != 1.0 {
		t.Errorf("new attempts path: %d %v", code, m)
	}
}
