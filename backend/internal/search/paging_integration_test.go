package search

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

// names renders a page as kata names.
func (e *searchEnv) names(t *testing.T, b searchBody) []string {
	t.Helper()
	out := []string{}
	for _, l := range e.lines(t, b) {
		out = append(out, strings.Fields(l)[0])
	}
	return out
}

// insertAttempt records that handle started an attempt at kataID, daysAgo days ago.
func insertAttempt(t *testing.T, gdb *gorm.DB, handle string, kataID uuid.UUID, daysAgo int) {
	t.Helper()
	id := newID(t)
	if err := gdb.Exec(`INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at)
		VALUES (?, ?, ?, 'attempt', 'private', now(), now())`, id, ownerID(t, gdb, handle), "attempt-"+id.String()).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Exec(`INSERT INTO attempts (id, kata_id, kata_version_id, status, objectives_met, created_at, updated_at)
		SELECT ?, k.id, k.latest_version_id, 'in_progress', 0, now() - make_interval(days => ?), now()
		FROM katas k WHERE k.id = ?`, id, daysAgo, kataID).Error; err != nil {
		t.Fatal(err)
	}
}

func TestBrowsePages(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, false)
	// design.md Decision 2's table.
	var all []string
	for _, c := range []struct {
		offset int
		want   []string
		next   *int
	}{
		{0, []string{"goroutines-for-asyncio-users", "rust-threads"}, ptr(2)},
		{2, []string{"python-generators", "go-worker-pool"}, ptr(4)},
		{4, []string{"go-for-pythonistas"}, nil},
		{6, []string{}, nil},
	} {
		code, b, raw := e.do(t, nil, "GET", fmt.Sprintf("/api/v1/search/katas?limit=2&offset=%d", c.offset))
		if code != 200 || b.Total != 5 || !intPtrEq(b.NextOffset, c.next) || !slices.Equal(e.names(t, b), c.want) {
			t.Errorf("offset %d: %d %s", c.offset, code, raw)
		}
		all = append(all, e.names(t, b)...)
	}
	if len(all) != 5 {
		t.Errorf("all pages %v", all)
	}

	// Attempts for popular: bob twice at go-worker-pool (one learner), bob and dave at rust-threads
	// (two), three learners at python-generators but long ago (none).
	insertAttempt(t, e.gdb, "bob", e.ids["go-worker-pool"], 1)
	insertAttempt(t, e.gdb, "bob", e.ids["go-worker-pool"], 2)
	insertAttempt(t, e.gdb, "bob", e.ids["rust-threads"], 3)
	insertAttempt(t, e.gdb, "dave", e.ids["rust-threads"], 89)
	for _, h := range []string{"bob", "dave", "erik"} {
		insertAttempt(t, e.gdb, h, e.ids["python-generators"], 91)
	}

	for sort, want := range map[string][]string{
		"newest": {"goroutines-for-asyncio-users", "rust-threads", "python-generators", "go-worker-pool", "go-for-pythonistas"},
		"title":  {"go-for-pythonistas", "goroutines-for-asyncio-users", "python-generators", "rust-threads", "go-worker-pool"},
		"popular": {"rust-threads", "go-worker-pool",
			"goroutines-for-asyncio-users", "python-generators", "go-for-pythonistas"},
	} {
		_, whole, raw := e.do(t, nil, "GET", "/api/v1/search/katas?limit=50&sort="+sort)
		if got := e.names(t, whole); !slices.Equal(got, want) || whole.Total != 5 || whole.NextOffset != nil {
			t.Errorf("%s: got %v, want %v (%s)", sort, got, want, raw)
		}
		var paged []string
		for off := 0; off < 6; off += 2 {
			_, b, _ := e.do(t, nil, "GET", fmt.Sprintf("/api/v1/search/katas?limit=2&offset=%d&sort=%s", off, sort))
			paged = append(paged, e.names(t, b)...)
		}
		if !slices.Equal(paged, want) {
			t.Errorf("%s pages: %v", sort, paged)
		}
	}
}

func TestBrowseTitleFallsBackToName(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, false)
	// Case-insensitive ("go for gophers" before "Go for Python…", byte order would not), and a kata
	// without a title sorts by its name.
	e.ids["aaa-untitled"], _ = insertKata(t, e.gdb, fixture{Owner: "erik", Name: "aaa-untitled",
		Difficulty: manifest.Beginner, Minutes: 5})
	e.ids["lower"], _ = insertKata(t, e.gdb, fixture{Owner: "erik", Name: "lower", Title: "go for gophers",
		Difficulty: manifest.Beginner, Minutes: 5})
	_, b, raw := e.do(t, nil, "GET", "/api/v1/search/katas?sort=title&limit=3")
	if want := []string{"aaa-untitled", "lower", "go-for-pythonistas"}; !slices.Equal(e.names(t, b), want) || b.Total != 7 {
		t.Errorf("got %v want %v (%s)", e.names(t, b), want, raw)
	}
}

func TestBrowseTotals(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, false)
	if _, b, raw := e.do(t, nil, "GET", "/api/v1/search/katas?topic=concurrency"); b.Total != 2 {
		t.Errorf("topic=concurrency: %s", raw)
	}
	if _, b, raw := e.do(t, nil, "GET", "/api/v1/search/katas?owner=nobody"); b.Total != 0 || b.NextOffset != nil {
		t.Errorf("unknown owner: %s", raw)
	}
	erik := e.user(t, "erik", identity.RoleUser)
	e.passed[erik.ID] = []uuid.UUID{e.ids["go-worker-pool"]}
	if _, b, raw := e.do(t, erik, "GET", "/api/v1/search/katas?forMe=true"); b.Total != 4 {
		t.Errorf("forMe: %s", raw)
	}
	if _, b, raw := e.do(t, nil, "GET", "/api/v1/search/katas?q=zzzzqqq"); b.Total != 0 || len(b.Results) != 0 {
		t.Errorf("no match: %s", raw)
	}
}

func TestFullTextBeyondFifty(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, false)
	for i := range 60 {
		insertKata(t, e.gdb, fixture{Owner: "erik", Name: fmt.Sprintf("zebra-%02d", i), Title: fmt.Sprintf("Zebra %d", i),
			Summary: "Stripes.", Difficulty: manifest.Beginner, Minutes: 5})
	}
	_, whole, _ := e.do(t, nil, "GET", "/api/v1/search/katas?q=zebra&limit=50")
	code, b, raw := e.do(t, nil, "GET", "/api/v1/search/katas?q=zebra&offset=50&limit=10")
	if code != 200 || b.Total != 60 || len(b.Results) != 10 || b.NextOffset != nil {
		t.Fatalf("%d %s", code, raw)
	}
	seen := map[string]bool{}
	for _, r := range append(whole.Results, b.Results...) {
		seen[string(r.Kata)] = true
	}
	for i, r := range b.Results {
		if r.Ranks["fulltext"] != 51+i || r.MatchedBy != "fulltext" {
			t.Errorf("result %d: ranks %v", i, r.Ranks)
		}
	}
	if len(seen) != 60 {
		t.Errorf("pages overlap: %d distinct", len(seen))
	}
	// Beyond the end: still the match count.
	if _, b, raw := e.do(t, nil, "GET", "/api/v1/search/katas?q=zebra&offset=100"); b.Total != 60 || len(b.Results) != 0 || b.NextOffset != nil {
		t.Errorf("beyond: %s", raw)
	}
}

func TestBrowseByStars(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, false)
	// The counter is katas/stars.go's; set it directly. python-generators ties go-worker-pool and is newer.
	for name, n := range map[string]int{"go-worker-pool": 12, "rust-threads": 30, "python-generators": 12} {
		if err := e.gdb.Exec(`UPDATE katas SET star_count = ? WHERE id = ?`, n, e.ids[name]).Error; err != nil {
			t.Fatal(err)
		}
	}
	_, b, raw := e.do(t, nil, "GET", "/api/v1/search/katas?sort=stars")
	want := []string{"rust-threads", "python-generators", "go-worker-pool", "goroutines-for-asyncio-users", "go-for-pythonistas"}
	if got := e.names(t, b); !slices.Equal(got, want) {
		t.Fatalf("got %v want %v (%s)", got, want, raw)
	}
	var k struct{ Stars *int }
	if err := json.Unmarshal(b.Results[0].Kata, &k); err != nil || k.Stars == nil || *k.Stars != 30 {
		t.Errorf("stars in result: %s", b.Results[0].Kata)
	}
}
