package katas

import (
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

func TestStars(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	const star = "/api/v1/katas/alice/go-worker-pool/star"
	check := func(name string, u *identity.User, method, path string, code, stars int, starred bool) {
		t.Helper()
		c, m := e.do(u, method, path, "")
		if c != code || (code == 200 && (m["stars"] != float64(stars) || m["starred"] != starred)) {
			t.Fatalf("%s: %d %v", name, c, m)
		}
	}
	// counterMatches: katas.star_count equals count(*) of kata_stars for every kata.
	counterMatches := func() {
		t.Helper()
		var drift int64
		if err := e.s.DB.Raw(`SELECT count(*) FROM katas k WHERE k.star_count <>
			(SELECT count(*) FROM kata_stars s WHERE s.kata_id = k.id)`).Scan(&drift).Error; err != nil || drift != 0 {
			t.Fatalf("counter drift: %d %v", drift, err)
		}
	}

	check("anonymous", nil, "PUT", star, 401, 0, false)
	check("unstar without star", e.bob, "DELETE", star, 200, 0, false)
	check("star", e.bob, "PUT", star, 200, 1, true)
	check("star twice", e.bob, "PUT", star, 200, 1, true)
	check("owner stars", e.alice, "PUT", star, 200, 2, true)
	check("unstar", e.alice, "DELETE", star, 200, 1, false)
	check("unstar twice", e.alice, "DELETE", star, 200, 1, false)
	check("owner stars again", e.alice, "PUT", star, 200, 2, true)
	check("other's draft", e.bob, "PUT", "/api/v1/katas/alice/draft-kata/star", 404, 0, false)
	check("own draft", e.alice, "PUT", "/api/v1/katas/alice/draft-kata/star", 200, 1, true)
	check("unknown", e.bob, "PUT", "/api/v1/katas/alice/nope/star", 404, 0, false)
	counterMatches()

	// Only a new row reports a change (the hook for notifying the author).
	if _, changed, err := e.s.Star(t.Context(), e.bob.ID, e.advanced.ID); err != nil || !changed {
		t.Fatalf("first star: %v %v", changed, err)
	}
	if _, changed, err := e.s.Star(t.Context(), e.bob.ID, e.advanced.ID); err != nil || changed {
		t.Fatalf("second star: %v %v", changed, err)
	}
	counterMatches()

	// stars in the list and the detail; starred only for a signed-in requester who starred.
	_, l := e.do(nil, "GET", "/api/v1/katas", "")
	for _, k := range l["katas"].([]any) {
		k := k.(map[string]any)
		if want := map[string]float64{"go-worker-pool": 2, "rust-kata": 1}[k["name"].(string)]; k["stars"] != want {
			t.Errorf("list %s: stars %v want %v", k["name"], k["stars"], want)
		}
	}
	_, d := e.do(nil, "GET", "/api/v1/katas/alice/go-worker-pool", "")
	if d["stars"] != float64(2) || d["starred"] != nil {
		t.Fatalf("anonymous detail: %v", d)
	}
	_, d = e.do(e.admin, "GET", "/api/v1/katas/alice/go-worker-pool", "")
	if d["starred"] != nil {
		t.Fatalf("not starred: %v", d["starred"])
	}

	// Private: bob's star stays, hidden from him; alice still counts it.
	if err := e.s.Repos.SetVisibility(t.Context(), e.repo.ID, repos.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	check("private kata for bob", e.bob, "GET", "/api/v1/katas/alice/go-worker-pool", 404, 0, false)
	check("private star for bob", e.bob, "DELETE", star, 404, 0, false)
	if _, d = e.do(e.alice, "GET", "/api/v1/katas/alice/go-worker-pool", ""); d["stars"] != float64(2) || d["starred"] != true {
		t.Fatalf("private for alice: %v", d)
	}
	if err := e.s.Repos.SetVisibility(t.Context(), e.repo.ID, repos.VisibilitySignedIn); err != nil {
		t.Fatal(err)
	}
	if _, d = e.do(e.bob, "GET", "/api/v1/katas/alice/go-worker-pool", ""); d["stars"] != float64(2) || d["starred"] != true {
		t.Fatalf("readable again for bob: %v", d)
	}
	counterMatches()
}

func TestStarNotifies(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	const star = "/api/v1/katas/alice/go-worker-pool/star"
	count := func() (n int64) {
		t.Helper()
		if err := e.s.DB.Raw(`SELECT count(*) FROM notifications WHERE type = 'kata_starred' AND user_id = ?
			AND actor_id = ? AND kata_id = ?`, e.alice.ID, e.bob.ID, e.repo.ID).Scan(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, step := range []struct {
		method string
		want   int64
	}{{"DELETE", 0}, {"PUT", 1}, {"DELETE", 1}, {"PUT", 1}} {
		if c, m := e.do(e.bob, step.method, star, ""); c != 200 {
			t.Fatalf("%s: %d %v", step.method, c, m)
		}
		if got := count(); got != step.want {
			t.Fatalf("after %s: %d notifications, want %d", step.method, got, step.want)
		}
	}
	var all int64
	e.s.DB.Raw(`SELECT count(*) FROM notifications`).Scan(&all)
	if all != 1 {
		t.Fatalf("%d notifications in all", all)
	}
	// The owner's own star notifies nobody.
	if c, _ := e.do(e.alice, "PUT", star, ""); c != 200 {
		t.Fatal(c)
	}
	if e.s.DB.Raw(`SELECT count(*) FROM notifications`).Scan(&all); all != 1 {
		t.Fatalf("own star: %d notifications", all)
	}
}
