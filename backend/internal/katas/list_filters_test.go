package katas

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// In newEnv: alice/go-worker-pool (titled "Pool with channels", Go, topics incl. concurrency and
// channels), the draft alice/draft-kata and bob/rust-kata (titled "Worker pool with channels", Rust).

func (e *env) list(t *testing.T, u *identity.User, q string) map[string]any {
	t.Helper()
	code, m := e.do(u, "GET", "/api/v1/katas?"+q, "")
	if code != 200 {
		t.Fatalf("%s: %d %v", q, code, m)
	}
	return m
}

func TestListOffsetPaging(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for i := range 10 {
		if _, err := e.s.Create(t.Context(), e.alice, "", fmt.Sprint("extra-", i)); err != nil {
			t.Fatal(err)
		}
	}
	p1, p2 := e.list(t, e.alice, "owner=alice&offset=0&limit=10"), e.list(t, e.alice, "owner=alice&offset=10&limit=10")
	seen := map[string]bool{}
	for _, n := range append(names(p1), names(p2)...) {
		seen[n] = true
	}
	if len(names(p1)) != 10 || len(names(p2)) != 2 || len(seen) != 12 {
		t.Fatalf("pages %v %v", names(p1), names(p2))
	}
	if p1["total"] != 12.0 || p1["nextOffset"] != 10.0 || p2["total"] != 12.0 || p2["nextOffset"] != nil {
		t.Fatalf("totals %v %v / %v %v", p1["total"], p1["nextOffset"], p2["total"], p2["nextOffset"])
	}
	if _, has := p2["nextOffset"]; !has {
		t.Fatal("nextOffset missing on the last page")
	}
	m := e.list(t, e.alice, "limit=10")
	if _, has := m["total"]; has {
		t.Fatalf("cursor answer has total: %v", m)
	}
	if _, has := m["nextOffset"]; has {
		t.Fatalf("cursor answer has nextOffset: %v", m)
	}
	// Without the new parameters, the answer is as before: newest first, cursor paging.
	if got := names(e.list(t, e.alice, "owner=alice&limit=2")); !same(got, []string{"extra-9", "extra-8"}) {
		t.Fatalf("default order: %v", got)
	}
}

func TestListWordsOrderAndErrors(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if _, err := e.s.Create(t.Context(), e.alice, "", "rust-lifetimes"); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string][]string{
		"owner=alice&q=worker%20channels":        {"go-worker-pool"},
		"owner=alice&q=Lifetimes":                {"rust-lifetimes"},
		"owner=alice&q=pool%20lifetimes":         nil,
		"owner=alice&q=batch%20goroutines":       {"go-worker-pool"}, // summary
		"q=POOL":                                 {"rust-kata", "go-worker-pool"},
		"q=a%20%26%20!b":                         {"rust-kata", "go-worker-pool"}, // the words a and b ("batch")
		"owner=alice&language=rust":              nil,                             // the draft rust-lifetimes has no classification
		"owner=alice&q=lifetimes&maxMinutes=600": nil,
		"maxMinutes=60":                          {"rust-kata", "go-worker-pool"},
		"maxMinutes=59":                          nil,
		"owner=alice&sort=title&offset=0":        {"draft-kata", "go-worker-pool", "rust-lifetimes"},
		"sort=stars":                             {"rust-lifetimes", "rust-kata", "draft-kata", "go-worker-pool"},
		"sort=popular&offset=0":                  {"rust-lifetimes", "rust-kata", "draft-kata", "go-worker-pool"},
	} {
		if got := names(e.list(t, e.alice, q)); !same(got, want) {
			t.Errorf("%s: %v want %v", q, got, want)
		}
	}
	// Stars order: alice's own star on her draft counts nothing; one on go-worker-pool moves it first.
	draft, _ := e.s.Repos.Lookup(t.Context(), "alice", "draft-kata")
	for _, id := range []any{draft.ID, e.repo.ID} {
		if err := e.s.DB.Exec(`UPDATE katas SET star_count = 1 WHERE id = ?`, id).Error; err != nil {
			t.Fatal(err)
		}
	}
	if got := names(e.list(t, e.alice, "sort=stars")); !same(got, []string{"go-worker-pool", "rust-lifetimes", "rust-kata", "draft-kata"}) {
		t.Errorf("stars: %v", got)
	}
	// A private kata matches q for its writers only.
	if err := e.s.Repos.SetVisibility(t.Context(), e.repo.ID, repos.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	if got := names(e.list(t, e.alice, "q=batch")); !same(got, []string{"rust-kata", "go-worker-pool"}) {
		t.Errorf("alice q=batch: %v", got)
	}
	if got := names(e.list(t, e.bob, "q=batch")); !same(got, []string{"rust-kata"}) {
		t.Errorf("bob q=batch: %v", got)
	}
	for _, q := range []string{"sort=title&after=" + e.repo.ID.String(), "after=" + e.repo.ID.String() + "&offset=10",
		"maxMinutes=0", "maxMinutes=10001", "offset=-1", "offset=x", "sort=bogus", "q=" + strings.Repeat("a", 501)} {
		if code, m := e.do(nil, "GET", "/api/v1/katas?"+q, ""); code != 400 || m["error"].(map[string]any)["code"] != "bad_request" {
			t.Errorf("%s: %d %v", q, code, m)
		}
	}
	if code, _ := e.do(nil, "GET", "/api/v1/katas?sort=newest&after="+e.repo.ID.String(), ""); code != 200 {
		t.Errorf("newest with after: %d", code)
	}
}

func TestListStatementsWithOrder(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	var n int
	count := func(*gorm.DB) { n++ }
	if err := e.s.DB.Callback().Query().After("gorm:query").Register("test:count", count); err != nil {
		t.Fatal(err)
	}
	if err := e.s.DB.Callback().Row().After("gorm:row").Register("test:count", count); err != nil {
		t.Fatal(err)
	}
	statements := func(q string) int {
		t.Helper()
		n = 0
		if m := e.list(t, e.alice, "limit=10&offset=0&sort=popular"+q); len(m["katas"].([]any)) == 0 {
			t.Fatalf("%s: %v", q, m)
		}
		return n
	}
	if one, three := statements("&owner=bob"), statements(""); one == 0 || one != three {
		t.Fatalf("statements for 1 kata %d, for 3 katas %d", one, three)
	}
}

func (e *env) facets(t *testing.T, u *identity.User, q string) map[string]int {
	t.Helper()
	code, m := e.do(u, "GET", "/api/v1/katas/facets?"+q, "")
	if code != 200 {
		t.Fatalf("%s: %d %v", q, code, m)
	}
	out := map[string]int{}
	for _, v := range m["values"].([]any) {
		v := v.(map[string]any)
		out[v["value"].(string)] = int(v["count"].(float64))
	}
	return out
}

func TestListFacets(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	carol := createUser(t, e.s.DB, "carol", identity.RoleUser)
	if _, err := e.s.Create(t.Context(), carol, "", "rust-lifetimes"); err != nil {
		t.Fatal(err)
	}
	if err := e.s.Repos.SetVisibility(t.Context(), e.repo.ID, repos.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	if got := e.facets(t, e.alice, "field=topic&term=conc&owner=alice"); fmt.Sprint(got) != "map[concurrency:1]" {
		t.Errorf("alice: %v", got)
	}
	if got := e.facets(t, e.bob, "field=topic&term=conc&owner=alice"); len(got) != 0 {
		t.Errorf("bob: %v", got)
	}
	for _, q := range []string{"field=language&owner=carol", "field=topic&owner=carol", "field=owner&q=lifetimes"} {
		if got := e.facets(t, carol, q); len(got) != 0 {
			t.Errorf("carol's draft gives %s: %v", q, got)
		}
	}
	if got := e.facets(t, e.alice, "field=topic&term=channels"); fmt.Sprint(got) != "map[channels:2]" {
		t.Errorf("channels: %v", got)
	}
	if got := e.facets(t, e.alice, "field=topic&term=channels&q=rust"); fmt.Sprint(got) != "map[channels:1]" {
		t.Errorf("q narrows: %v", got)
	}
	if got := e.facets(t, e.alice, "field=language&language=go"); fmt.Sprint(got) != "map[go:1 rust:1]" {
		t.Errorf("own filter: %v", got)
	}
	// Order: prefix first, then count, then alphabetical; limit applies.
	code, m := e.do(e.alice, "GET", "/api/v1/katas/facets?field=topic&term=c&limit=2", "")
	if vs := m["values"].([]any); code != 200 || len(vs) != 2 || vs[0].(map[string]any)["value"] != "channels" {
		t.Errorf("order: %d %v", code, m)
	}
	// Each count equals the listing's total for the same filters plus the value. Not for owner: the
	// listing by owner also returns the owner's drafts, which contribute no facet values.
	for _, q := range []string{"field=topic&q=pool", "field=language&maxMinutes=60", "field=difficulty&owner=alice"} {
		v, _ := url.ParseQuery(q)
		field := v.Get("field")
		v.Del("field")
		for value, n := range e.facets(t, e.alice, q) {
			v.Set(field, value)
			if total := e.list(t, e.alice, v.Encode()+"&offset=0")["total"]; total != float64(n) {
				t.Errorf("%s %s=%s: count %d, listing total %v", q, field, value, n, total)
			}
		}
	}
	for _, q := range []string{"field=maxMinutes", "", "field=topic&limit=51", "field=topic&term=" + strings.Repeat("a", 101),
		"field=topic&difficulty=expert", "field=topic&q=" + strings.Repeat("a", 501)} {
		if code, m := e.do(nil, "GET", "/api/v1/katas/facets?"+q, ""); code != 400 || m["error"].(map[string]any)["code"] != "bad_request" {
			t.Errorf("%s: %d %v", q, code, m)
		}
	}
}
