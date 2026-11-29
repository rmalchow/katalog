package attempts

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// startAt starts an attempt of u at ref ("owner/name") and gives it status (passed sets passed_at).
func (f *fixture) startAt(t *testing.T, u *identity.User, ref string, status Status) uuid.UUID {
	t.Helper()
	a, err := f.s.Start(t.Context(), u, ref, "")
	if err != nil {
		t.Fatal(err)
	}
	passed, trust := "NULL", "NULL"
	if status == StatusPassed {
		passed, trust = "now()", "'self_reported'"
	}
	if err := f.s.DB.Exec(`UPDATE attempts SET status = ?, passed_at = `+passed+`, passed_trust = `+trust+` WHERE id = ?`, status, a.ID).Error; err != nil {
		t.Fatal(err)
	}
	return a.ID
}

// platformKata publishes katalog/<name> with the example manifest changed by the jsonb set expression.
func platformKata(t *testing.T, f *fixture, name, set string) {
	t.Helper()
	r := &repos.Repository{Name: name, Kind: repos.KindKata, Visibility: repos.VisibilitySignedIn}
	if err := f.s.DB.Create(r).Error; err != nil {
		t.Fatal(err)
	}
	k := &katas.Kata{}
	k.ID = r.ID
	if err := f.s.DB.Create(k).Error; err != nil {
		t.Fatal(err)
	}
	v := addVersion(t, f.s.DB, r, katas.Semver{Major: 1}, strings.Repeat("3", 40), true)
	if err := f.s.DB.Exec(`UPDATE kata_versions SET manifest = `+set+` WHERE id = ?`, v.ID).Error; err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) listIDs(t *testing.T, u *identity.User, q string) []string {
	t.Helper()
	code, m := f.do(u, "GET", "/api/v1/attempts?"+q, "")
	if code != 200 {
		t.Fatalf("%s: %d %v", q, code, m)
	}
	if n := len(m["attempts"].([]any)); m["total"] != float64(n) && !strings.Contains(q, "limit") {
		t.Fatalf("%s: total %v for %d attempts", q, m["total"], n)
	}
	out := []string{}
	for _, a := range m["attempts"].([]any) {
		out = append(out, a.(map[string]any)["id"].(string))
	}
	return out
}

func TestListFilters(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// alice/go-worker-pool v1.0.0 ("Worker pool with channels", topic concurrency); v2.0.0 drops it.
	inProgress := f.startAt(t, f.bob, "alice/go-worker-pool", StatusInProgress).String()
	needs := f.startAt(t, f.bob, "alice/go-worker-pool", StatusNeedsCorrections).String()
	passed := f.startAt(t, f.bob, "alice/go-worker-pool", StatusPassed).String()
	v2 := addVersion(t, f.s.DB, f.kata, katas.Semver{Major: 2}, strings.Repeat("2", 40), true)
	if err := f.s.DB.Exec(`UPDATE kata_versions SET manifest = jsonb_set(manifest::jsonb, '{topics}', '["pools"]') WHERE id = ?`, v2.ID).Error; err != nil {
		t.Fatal(err)
	}
	platformKata(t, f, "sql-joins", `manifest::jsonb || '{"title": "Joins by example", "summary": "Inner and outer joins", "languages": ["sql"], "estimatedMinutes": 30}'`)
	joins := f.startAt(t, f.bob, "katalog/sql-joins", StatusInProgress).String()
	f.startAt(t, f.carol, "katalog/sql-joins", StatusInProgress) // never bob's

	all := []string{joins, passed, needs, inProgress} // most recent activity first
	for q, want := range map[string][]string{
		"":                                  all,
		"sort=activity":                     all,
		"sort=started":                      all,
		"status=needs_corrections":          {needs},
		"status=passed&state=open":          {},
		"state=open&status=in_progress":     {joins, inProgress},
		"topic=concurrency&owner=ALICE":     {passed, needs, inProgress},
		"topic=pools":                       {},
		"owner=katalog":                     {joins},
		"language=sql":                      {joins},
		"maxMinutes=30":                     {joins},
		"difficulty=intermediate&owner=bob": {},
		"q=pool%20channels":                 {passed, needs, inProgress},
		"q=JOINS":                           {joins},
		"q=worker%20joins":                  {},
		"q=sql":                             {joins}, // the kata's name
		"sort=title":                        {joins, passed, needs, inProgress},
		"sort=title&offset=1&limit=2":       {passed, needs},
	} {
		if got := f.listIDs(t, f.bob, q); !equal(got, want) {
			t.Errorf("%s: %v want %v", q, got, want)
		}
	}
	for _, q := range []string{"status=done", "sort=newest", "maxMinutes=0", "difficulty=expert", "q=" + strings.Repeat("a", 501)} {
		if code, m := f.do(f.bob, "GET", "/api/v1/attempts?"+q, ""); code != 400 || errCode(m) != "bad_request" {
			t.Errorf("%s: %d %v", q, code, m)
		}
	}
	// Without the new parameters the answer is the same JSON as with the defaults spelt out.
	body := func(q string) string {
		w := httptest.NewRecorder()
		mux := http.NewServeMux()
		Mount(mux, f.s)
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/attempts"+q, nil).WithContext(identity.WithUser(t.Context(), f.bob)))
		return w.Body.String()
	}
	if a, b := body(""), body("?sort=activity&offset=0"); a != b {
		t.Errorf("default answer differs:\n%s\n%s", a, b)
	}
}

func equal(a, b []string) bool { return strings.Join(a, ",") == strings.Join(b, ",") }

func (f *fixture) attemptFacets(t *testing.T, u *identity.User, q string) string {
	t.Helper()
	code, m := f.do(u, "GET", "/api/v1/attempts/facets?"+q, "")
	if code != 200 {
		t.Fatalf("%s: %d %v", q, code, m)
	}
	var out []string
	for _, v := range m["values"].([]any) {
		v := v.(map[string]any)
		out = append(out, fmt.Sprintf("%s:%v", v["value"], v["count"]))
	}
	return strings.Join(out, " ")
}

func TestAttemptFacets(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for range 3 {
		f.startAt(t, f.bob, "alice/go-worker-pool", StatusInProgress)
	}
	platformKata(t, f, "sql-joins", `manifest::jsonb || '{"languages": ["sql"]}'`)
	f.startAt(t, f.bob, "katalog/sql-joins", StatusNeedsCorrections)
	publishKata(t, f.s.DB, f.carol, "carol-kata")
	f.startAt(t, f.bob, "carol/carol-kata", StatusPassed)
	dave := createUser(t, f.s.DB, "dave", identity.RoleUser)
	wasm, _ := publishKata(t, f.s.DB, dave, "wasm-kata")
	if err := f.s.DB.Exec(`UPDATE kata_versions SET manifest = jsonb_set(manifest::jsonb, '{topics}', '["wasm"]') WHERE kata_id = ?`, wasm.ID).Error; err != nil {
		t.Fatal(err)
	}
	f.startAt(t, dave, "dave/wasm-kata", StatusInProgress)

	for q, want := range map[string]string{
		"field=owner&term=a&state=open":                    "alice:3 katalog:1",
		"field=owner":                                      "alice:3 carol:1 katalog:1",
		"field=owner&owner=alice":                          "alice:3 carol:1 katalog:1", // own filter cleared
		"field=topic&term=wasm":                            "",                          // only dave's
		"field=language&status=needs_corrections":          "sql:1",
		"field=language&q=pool":                            "go:4 sql:1",
		"field=difficulty&limit=1":                         "intermediate:5",
		"field=language&term=o&owner=katalog&state=open":   "",
		"field=language&owner=carol&sort=title&offset=999": "go:1", // paging and order ignored
	} {
		if got := f.attemptFacets(t, f.bob, q); got != want {
			t.Errorf("%s: %q want %q", q, got, want)
		}
	}
	// Each count equals the listing's total for the same filters plus the value.
	for _, q := range []string{"field=owner&state=open", "field=language&q=pool", "field=topic&owner=alice"} {
		v, _ := url.ParseQuery(q)
		field := v.Get("field")
		v.Del("field")
		code, m := f.do(f.bob, "GET", "/api/v1/attempts/facets?"+q, "")
		if code != 200 {
			t.Fatalf("%s: %d", q, code)
		}
		for _, fv := range m["values"].([]any) {
			fv := fv.(map[string]any)
			v.Set(field, fv["value"].(string))
			if _, l := f.do(f.bob, "GET", "/api/v1/attempts?"+v.Encode(), ""); l["total"] != fv["count"] {
				t.Errorf("%s %s: count %v, listing total %v", q, v.Encode(), fv["count"], l["total"])
			}
		}
	}
	for _, q := range []string{"field=status", "field=topic&status=done", "field=topic&limit=0"} {
		if code, m := f.do(f.bob, "GET", "/api/v1/attempts/facets?"+q, ""); code != 400 || errCode(m) != "bad_request" {
			t.Errorf("%s: %d %v", q, code, m)
		}
	}
	if code, _ := f.do(nil, "GET", "/api/v1/attempts/facets?field=topic", ""); code != 401 {
		t.Errorf("anonymous: %d", code)
	}
}
