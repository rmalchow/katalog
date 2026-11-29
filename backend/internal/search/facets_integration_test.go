package search

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

type facetEnv struct {
	svc    *Service
	passed fakePassed
	ids    map[string]uuid.UUID
	t      *testing.T
}

func newFacetEnv(t *testing.T) *facetEnv {
	gdb := dbtest.New(t)
	e := &facetEnv{passed: fakePassed{}, ids: workedExample(t, gdb), t: t}
	e.svc = New(gdb, config.Search{}, nil, e.passed)
	// A draft and a private kata whose values must never show; the worked example's katas already
	// store "tools": null, this one has real tools.
	insertDraft(t, gdb, "erik", "draft")
	pid, _ := insertKata(t, gdb, fixture{Owner: "frank", Name: "hidden", Title: "Hidden", Summary: "s",
		Languages: []string{"zig"}, Tools: []string{"secret-tool"}, Topics: []string{"secret-topic"},
		Difficulty: manifest.Beginner, Minutes: 5})
	if err := gdb.Exec(`UPDATE repositories SET visibility = 'private' WHERE id = ?`, pid).Error; err != nil {
		t.Fatal(err)
	}
	insertKata(t, gdb, fixture{Owner: "bob", Name: "kube", Title: "Kube", Summary: "s", Tools: []string{"kubectl"},
		Languages: []string{"go"}, Topics: []string{"concurrency"}, Difficulty: manifest.Beginner, Minutes: 10})
	return e
}

func (e *facetEnv) get(u *identity.User, query string) (int, []FacetValue) {
	e.t.Helper()
	r := httptest.NewRequest("GET", "/api/v1/search/katas/facets?"+query, nil)
	if u != nil {
		r = r.WithContext(identity.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	e.svc.facets(w, r)
	var b struct{ Values []FacetValue }
	if w.Code == http.StatusOK {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil || string(raw["values"]) == "null" || raw["values"] == nil {
			e.t.Fatalf("%s: body %s, want a values array", query, w.Body)
		}
		_ = json.Unmarshal(w.Body.Bytes(), &b)
	}
	return w.Code, b.Values
}

func (e *facetEnv) ok(query string) []FacetValue {
	e.t.Helper()
	code, vals := e.get(nil, query)
	if code != 200 {
		e.t.Fatalf("%s: status %d", query, code)
	}
	return vals
}

func fv(kv ...any) []FacetValue {
	out := []FacetValue{}
	for i := 0; i < len(kv); i += 2 {
		out = append(out, FacetValue{Value: kv[i].(string), Count: kv[i+1].(int)})
	}
	return out
}

func TestFacetsScenarios(t *testing.T) {
	t.Parallel()
	e := newFacetEnv(t)
	for query, want := range map[string][]FacetValue{
		// Decision 4 (bob's extra kata adds one concurrency; drafts and private values are absent)
		"field=topic&term=con":             fv("concurrency", 3, "context", 1),
		"field=topic&term=go":              fv("goroutines", 2),
		"field=topic&term=read":            fv("threads", 1),
		"field=topic&term=%25":             fv(), // % is literal
		"field=owner&term=a":               fv("alice", 1, "carol", 1, "dave", 1, "katalog", 1),
		"field=owner&limit=2":              fv("bob", 2, "alice", 1),
		"field=tool":                       fv("kubectl", 1), // null tools do not fail; private tool hidden
		"field=difficulty":                 fv("beginner", 3, "intermediate", 2, "advanced", 1),
		"field=language&topic=concurrency": fv("go", 2, "rust", 1),
		"field=language&language=python":   fv("go", 4, "python", 1, "rust", 1), // own filter ignored
		"field=topic&owner=nobody":         fv(),
		"field=topic&term=secret":          fv(),
		"field=language&q=whatever&term=z": fv(), // zig is private; q ignored
	} {
		if got := e.ok(query); !slices.Equal(got, want) {
			t.Errorf("%s\n got %v\nwant %v", query, got, want)
		}
	}
	if got := e.ok("field=owner&term=a")[0].Value; got != "alice" {
		t.Errorf("prefix first: %s", got)
	}
	if code, _ := e.get(nil, "field=topic&forMe=true"); code != 401 {
		t.Errorf("anonymous forMe: %d", code)
	}
	if code, _ := e.get(nil, "field=topic&limit=51"); code != 400 {
		t.Errorf("limit 51: %d", code)
	}
}

func TestFacetsForMe(t *testing.T) {
	t.Parallel()
	e := newFacetEnv(t)
	u := &identity.User{Handle: "bob"}
	u.ID = newID(t)
	e.passed[u.ID] = []uuid.UUID{e.ids["go-for-pythonistas"]}
	code, got := e.get(u, "field=language&forMe=true")
	if code != 200 || !slices.Equal(got, fv("go", 3, "python", 1, "rust", 1)) {
		t.Errorf("forMe language = %d %v", code, got)
	}
}

// Choosing a suggested value with count n yields exactly n results, for every value of every field.
func TestFacetsCountEqualsResults(t *testing.T) {
	t.Parallel()
	e := newFacetEnv(t)
	for _, ctx := range []string{"", "&topic=concurrency"} {
		for _, field := range []string{"language", "tool", "topic", "difficulty", "owner"} {
			vals := e.ok("field=" + field + "&limit=50" + ctx)
			if len(vals) == 0 {
				t.Fatalf("%s%s: no values", field, ctx)
			}
			for _, v := range vals {
				q := url.Values{field: {v.Value}}
				if ctx != "" {
					q.Set("topic", "concurrency")
				}
				if field == "topic" && ctx != "" { // own filter is ignored in the facet, so the context is not applied
					q.Del("topic")
					q.Set("topic", v.Value)
				}
				p, err := parseParams(q)
				if err != nil {
					t.Fatal(err)
				}
				f, err := e.svc.resolve(t.Context(), nil, p)
				if err != nil {
					t.Fatal(err)
				}
				ids, total, err := byFilters(t.Context(), e.svc.db, f, "newest", 0, 50)
				if err != nil {
					t.Fatal(err)
				}
				if len(ids) != v.Count || total != v.Count {
					t.Errorf("%s=%s%s: count %d, byFilters %d, total %d", field, v.Value, ctx, v.Count, len(ids), total)
				}
			}
		}
	}
}
