package attempts

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
)

func (f *fixture) do(u *identity.User, method, path, body string) (int, map[string]any) {
	mux := http.NewServeMux()
	Mount(mux, f.s)
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if u != nil {
		r = r.WithContext(identity.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m
}

func errCode(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

func TestHandlersShapesAndFlow(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c1, c2 := strings.Repeat("a", 40), strings.Repeat("b", 40)

	code, a := f.do(f.bob, "POST", "/api/v1/attempts", `{"kata":"alice/go-worker-pool"}`)
	if code != 201 || a["name"] != "go-worker-pool-1" || a["status"] != "in_progress" || a["learner"] != "bob" ||
		a["branch"] != "main" || a["version"] != "v1.0.0" ||
		a["cloneUrl"] != "https://www.katalog.test/git/bob/go-worker-pool-1.git" || a["passedAt"] != nil {
		t.Fatalf("start: %d %v", code, a)
	}
	if p := a["progress"].(map[string]any); p["met"] != 0.0 || p["total"] != 3.0 {
		t.Fatalf("progress %v", p)
	}
	if k := a["kata"].(map[string]any); k["owner"] != "alice" || k["name"] != "go-worker-pool" || k["title"] == "" {
		t.Fatalf("kata %v", k)
	}
	wantRefs := func(a map[string]any) {
		k := a["kata"].(map[string]any)
		if !reflect.DeepEqual(k["languages"], []any{"go"}) || !reflect.DeepEqual(k["tools"], []any{}) {
			t.Fatalf("languages/tools %v", k)
		}
	}
	wantRefs(a)
	for _, o := range a["objectives"].([]any) {
		if o.(map[string]any)["met"] != nil {
			t.Fatalf("met before review: %v", o)
		}
	}
	if s, ok := a["submissions"].([]any); !ok || len(s) != 0 {
		t.Fatalf("submissions %v", a["submissions"])
	}
	id := a["id"].(string)

	code, sub := f.do(f.bob, "POST", "/api/v1/attempts/"+id+"/submissions", `{"commit":"`+c1+`"}`)
	if code != 201 || sub["number"] != 1.0 || sub["tag"] != "submission/1" || sub["commit"] != c1 ||
		len(sub["reviews"].([]any)) != 0 {
		t.Fatalf("submit: %d %v", code, sub)
	}
	if code, m := f.do(f.bob, "POST", "/api/v1/attempts/"+id+"/submissions", `{"commit":"`+c1+`"}`); code != 409 ||
		errCode(m) != "already_submitted" || !strings.Contains(m["error"].(map[string]any)["message"].(string), "1") {
		t.Fatalf("again: %d %v", code, m)
	}
	f.git.answerRefs(answer{422, "not_a_commit"})
	if code, m := f.do(f.bob, "POST", "/api/v1/attempts/"+id+"/submissions", `{"commit":"`+c2+`"}`); code != 422 || errCode(m) != "unknown_commit" {
		t.Fatalf("unknown: %d %v", code, m)
	}
	f.git.answerRefs(answer{422, "not_reachable"})
	if code, m := f.do(f.bob, "POST", "/api/v1/attempts/"+id+"/submissions", `{"commit":"`+c2+`"}`); code != 422 || errCode(m) != "commit_not_on_branch" {
		t.Fatalf("off branch: %d %v", code, m)
	}
	if code, m := f.do(f.alice, "POST", "/api/v1/attempts/"+id+"/submissions", `{"commit":"`+c2+`"}`); code != 403 || errCode(m) != "forbidden" {
		t.Fatalf("not learner: %d %v", code, m)
	}
	if code, m := f.do(f.bob, "POST", "/api/v1/attempts/"+id+"/submissions", `{"commit":"abc"}`); code != 400 || errCode(m) != "bad_request" {
		t.Fatalf("short: %d %v", code, m)
	}

	rev := `{"reviewerKind":"ai","verdict":"needs_work","summary":"close","objectives":[` +
		`{"id":"all-results","met":true},{"id":"bounded-concurrency","met":true},` +
		`{"id":"clean-cancellation","met":false,"comment":"leaks"}]}`
	code, r := f.do(f.bob, "POST", "/api/v1/submissions/"+sub["id"].(string)+"/reviews", rev)
	if code != 201 || r["trust"] != "self_reported" || r["reviewer"] != "bob" || r["reviewerKind"] != "ai" ||
		r["met"] != 2.0 || r["total"] != 3.0 || r["submissionId"] != sub["id"] || r["verdict"] != "needs_work" {
		t.Fatalf("review: %d %v", code, r)
	}
	if _, has := r["deciding"]; has {
		t.Fatalf("POST answer carries deciding: %v", r)
	}
	if code, m := f.do(f.bob, "POST", "/api/v1/submissions/"+sub["id"].(string)+"/reviews", `{"reviewerKind":"ai","verdict":"x"}`); code != 400 || errCode(m) != "invalid_review" {
		t.Fatalf("invalid: %d %v", code, m)
	}
	if code, m := f.do(f.carol, "POST", "/api/v1/submissions/"+sub["id"].(string)+"/reviews", rev); code != 403 || errCode(m) != "forbidden" {
		t.Fatalf("carol ai: %d %v", code, m)
	}

	code, d := f.do(f.alice, "GET", "/api/v1/attempts/"+id, "")
	if code != 200 || d["status"] != "needs_corrections" || d["submissionCount"] != 1.0 {
		t.Fatalf("detail: %d %v", code, d)
	}
	wantRefs(d)
	_, list := f.do(f.bob, "GET", "/api/v1/attempts", "")
	wantRefs(list["attempts"].([]any)[0].(map[string]any))
	if p := d["progress"].(map[string]any); p["met"] != 2.0 {
		t.Fatalf("progress %v", p)
	}
	var mets []any
	for _, o := range d["objectives"].([]any) {
		mets = append(mets, o.(map[string]any)["met"])
	}
	if len(mets) != 3 || mets[0] != true || mets[2] != false {
		t.Fatalf("objectives %v", mets)
	}
	dr := d["submissions"].([]any)[0].(map[string]any)["reviews"].([]any)[0].(map[string]any)
	if dr["deciding"] != true || dr["objectives"].([]any)[2].(map[string]any)["comment"] != "leaks" {
		t.Fatalf("deciding review %v", dr)
	}
}

func TestHandlersListAndStates(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a1 := f.start(t)
	a2 := f.start(t)
	f.submit(t, a1, strings.Repeat("a", 40)) // a1 is now the most recently active
	ids := func(q string) []string {
		code, m := f.do(f.bob, "GET", "/api/v1/attempts"+q, "")
		if code != 200 {
			t.Fatalf("%s: %d %v", q, code, m)
		}
		var out []string
		for _, x := range m["attempts"].([]any) {
			out = append(out, x.(map[string]any)["id"].(string))
		}
		return out
	}
	if got := ids(""); len(got) != 2 || got[0] != a1.ID.String() || got[1] != a2.ID.String() {
		t.Fatalf("order %v", got)
	}
	if got := ids("?state=completed"); len(got) != 0 {
		t.Fatalf("completed %v", got)
	}
	if got := ids("?state=open"); len(got) != 2 {
		t.Fatalf("open %v", got)
	}
	if code, m := f.do(f.bob, "GET", "/api/v1/attempts?state=x", ""); code != 400 || errCode(m) != "bad_request" {
		t.Fatalf("bad state: %d %v", code, m)
	}
	// alice has none; an empty list is [] not null
	r := httptest.NewRecorder()
	mux := http.NewServeMux()
	Mount(mux, f.s)
	mux.ServeHTTP(r, httptest.NewRequest("GET", "/api/v1/attempts", nil).WithContext(identity.WithUser(t.Context(), f.alice)))
	if !strings.Contains(r.Body.String(), `"attempts":[]`) {
		t.Fatalf("empty list: %s", r.Body)
	}
}

func TestHandlersKataAttempts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a1, _, a3 := f.start(t), f.start(t), f.start(t)
	f.submit(t, a1, strings.Repeat("a", 40))
	if _, err := f.s.PostReview(t.Context(), f.bob, f.submitID(t, a1), review("ai", "passed", true, true, true)); err != nil {
		t.Fatal(err)
	}
	code, m := f.do(f.carol, "GET", "/api/v1/katas/Alice/go-worker-pool/attempts?limit=2", "")
	if code != 200 || m["started"] != 3.0 || m["passed"] != 1.0 || len(m["attempts"].([]any)) != 2 ||
		m["attempts"].([]any)[0].(map[string]any)["id"] != a3.ID.String() {
		t.Fatalf("page 1: %d %v", code, m)
	}
	last := m["attempts"].([]any)[1].(map[string]any)["id"].(string)
	code, m = f.do(f.carol, "GET", "/api/v1/katas/alice/go-worker-pool/attempts?after="+last, "")
	if code != 200 || len(m["attempts"].([]any)) != 1 {
		t.Fatalf("page 2: %d %v", code, m)
	}
	for _, q := range []string{"?limit=0", "?limit=101", "?limit=x", "?after=nope"} {
		if code, m := f.do(f.carol, "GET", "/api/v1/katas/alice/go-worker-pool/attempts"+q, ""); code != 400 || errCode(m) != "bad_request" {
			t.Fatalf("%s: %d %v", q, code, m)
		}
	}
	if code, _ := f.do(f.carol, "GET", "/api/v1/katas/alice/nope/attempts", ""); code != 404 {
		t.Fatalf("unknown kata: %d", code)
	}
	// a draft is hidden from non-writers, visible to its author
	f.s.DB.Exec("UPDATE repositories SET visibility = 'private' WHERE id = ?", f.kata.ID)
	if code, _ := f.do(f.carol, "GET", "/api/v1/katas/alice/go-worker-pool/attempts", ""); code != 404 {
		t.Fatalf("draft for carol: %d", code)
	}
	if code, _ := f.do(f.alice, "GET", "/api/v1/katas/alice/go-worker-pool/attempts", ""); code != 200 {
		t.Fatalf("draft for alice: %d", code)
	}
}

func (f *fixture) submitID(t *testing.T, a *Attempt) (id uuid.UUID) {
	t.Helper()
	var s Submission
	if err := f.s.DB.Take(&s, "attempt_id = ?", a.ID).Error; err != nil {
		t.Fatal(err)
	}
	return s.ID
}

func TestHandlersNotFoundAndAnonymous(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, c := range [][2]string{{"GET", "/api/v1/attempts/not-a-uuid"}, {"GET", "/api/v1/attempts/00000000-0000-0000-0000-000000000000"},
		{"POST", "/api/v1/attempts/not-a-uuid/submissions"}, {"POST", "/api/v1/submissions/00000000-0000-0000-0000-000000000000/reviews"}} {
		body := `{"commit":"` + strings.Repeat("a", 40) + `"}`
		if strings.HasSuffix(c[1], "/reviews") {
			body = `{"reviewerKind":"ai"}`
		}
		if code, m := f.do(f.bob, c[0], c[1], body); code != 404 || errCode(m) != "not_found" {
			t.Errorf("%v: %d %v", c, code, m)
		}
	}
	if code, m := f.do(f.bob, "POST", "/api/v1/attempts", `{"kata":"alice/nope"}`); code != 404 {
		t.Errorf("start unknown: %d %v", code, m)
	}
	if code, m := f.do(f.bob, "POST", "/api/v1/attempts", `{"kata":"nope"}`); code != 400 || errCode(m) != "bad_request" {
		t.Errorf("start malformed: %d %v", code, m)
	}
	for _, c := range [][2]string{{"POST", "/api/v1/attempts"}, {"GET", "/api/v1/attempts"}, {"GET", "/api/v1/attempts/x"},
		{"POST", "/api/v1/attempts/x/submissions"}, {"POST", "/api/v1/submissions/x/reviews"}, {"GET", "/api/v1/katas/a/b/attempts"}} {
		if code, _ := f.do(nil, c[0], c[1], "{}"); code != 401 {
			t.Errorf("anonymous %v: %d", c, code)
		}
	}
}

// TestHandlersListPaging: offset/limit paging with total and nextOffset, unpaged without limit
// (design Decision 5), and the kata fields of the attempted version (Decision 7).
func TestHandlersListPaging(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	first := f.start(t) // at v1.0.0
	v := addVersion(t, f.s.DB, f.kata, katas.Semver{Major: 1, Minor: 1}, strings.Repeat("2", 40), true)
	if err := f.s.DB.Exec(`UPDATE kata_versions SET manifest = jsonb_set(manifest::jsonb, '{summary}', '"Changed"') WHERE id = ?`, v.ID).Error; err != nil {
		t.Fatal(err)
	}
	for range 22 {
		f.start(t)
	}
	if err := f.s.DB.Exec(`UPDATE attempts SET status = 'passed', passed_at = now(), passed_trust = 'self_reported' WHERE id IN (SELECT id FROM attempts ORDER BY id LIMIT 5)`).Error; err != nil {
		t.Fatal(err)
	}
	page := func(q string) ([]any, float64, any) {
		t.Helper()
		code, m := f.do(f.bob, "GET", "/api/v1/attempts"+q, "")
		if code != 200 {
			t.Fatalf("%s: %d %v", q, code, m)
		}
		return m["attempts"].([]any), m["total"].(float64), m["nextOffset"]
	}
	seen := map[any]bool{}
	for _, c := range []struct {
		q    string
		n    int
		next any
	}{{"?limit=10", 10, 10.0}, {"?offset=10&limit=10", 10, 20.0}, {"?offset=20&limit=10", 3, nil}} {
		items, total, next := page(c.q)
		if len(items) != c.n || total != 23 || next != c.next {
			t.Fatalf("%s: %d items, total %v, next %v", c.q, len(items), total, next)
		}
		for _, a := range items {
			seen[a.(map[string]any)["id"]] = true
		}
	}
	if len(seen) != 23 {
		t.Fatalf("pages repeat or skip: %d distinct", len(seen))
	}
	if items, total, next := page(""); len(items) != 23 || total != 23 || next != nil {
		t.Fatalf("unpaged: %d %v %v", len(items), total, next)
	}
	if items, total, next := page("?state=open&offset=15&limit=10"); len(items) != 3 || total != 18 || next != nil {
		t.Fatalf("open page: %d %v %v", len(items), total, next)
	}
	if items, total, next := page("?state=completed&limit=2"); len(items) != 2 || total != 5 || next != 2.0 {
		t.Fatalf("completed page: %d %v %v", len(items), total, next)
	}
	for _, q := range []string{"limit=0", "limit=101", "limit=x", "offset=-1", "offset=x"} {
		if code, m := f.do(f.bob, "GET", "/api/v1/attempts?"+q, ""); code != 400 || errCode(m) != "bad_request" {
			t.Errorf("%s: %d %v", q, code, m)
		}
	}
	items, _, _ := page("")
	for _, a := range items {
		a := a.(map[string]any)
		k := a["kata"].(map[string]any)
		want := "Changed"
		if a["id"] == first.ID.String() {
			want = "Process a batch of jobs with a fixed number of goroutines, keep every result, and stop cleanly when the context is cancelled."
		}
		if k["summary"] != want || !reflect.DeepEqual(k["topics"], []any{"concurrency", "channels", "goroutines", "context"}) ||
			k["difficulty"] != "intermediate" || k["estimatedMinutes"] != 60.0 {
			t.Fatalf("kata of %v at %v: %v", a["id"], a["version"], k)
		}
	}
}
