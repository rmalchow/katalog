package katas

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

type env struct {
	s        *Service
	f        *fakeReader
	mux      *http.ServeMux
	alice    *identity.User
	bob      *identity.User
	admin    *identity.User
	repo     *repos.Repository // alice/go-worker-pool, published v1.0.0, v1.0.1
	draft    *repos.Repository // alice/draft-kata
	advanced *repos.Repository // bob/rust-kata, published v1.0.0
}

func newEnv(t *testing.T) *env {
	t.Helper()
	s, f := newTestService(t)
	e := &env{s: s, f: f, mux: http.NewServeMux()}
	Mount(e.mux, s)
	e.alice = createUser(t, s.DB, "alice", identity.RoleUser)
	e.bob = createUser(t, s.DB, "bob", identity.RoleUser)
	e.admin = createUser(t, s.DB, "root", identity.RoleAdmin)
	var err error
	if e.repo, err = s.Create(t.Context(), e.alice, "", "go-worker-pool"); err != nil {
		t.Fatal(err)
	}
	if e.draft, err = s.Create(t.Context(), e.alice, "", "draft-kata"); err != nil {
		t.Fatal(err)
	}
	if e.advanced, err = s.Create(t.Context(), e.bob, "", "rust-kata"); err != nil {
		t.Fatal(err)
	}
	f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	f.tag("refs/tags/v1.0.1", kataDir(t, func(d string) { replaceIn(t, d+"/katalog.yaml", "title: Worker pool", "title: Pool") }))
	if err := s.Sync(t.Context(), e.repo); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.refs = nil
	f.mu.Unlock()
	f.tag("refs/tags/v1.0.0", kataDir(t, func(d string) {
		replaceIn(t, d+"/katalog.yaml", "languages: [go]", "languages: [rust]\ntools: [cargo]")
		replaceIn(t, d+"/katalog.yaml", "difficulty: intermediate", "difficulty: advanced")
		replaceIn(t, d+"/katalog.yaml", "license: MIT", "license: Apache-2.0")
	}))
	if err := s.Sync(t.Context(), e.advanced); err != nil {
		t.Fatal(err)
	}
	return e
}

// do calls the api as u (anonymous when nil) and decodes the JSON answer into a generic map.
func (e *env) do(u *identity.User, method, path, body string) (int, map[string]any) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if u != nil {
		r = r.WithContext(identity.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m
}

func names(m map[string]any) []string {
	var out []string
	for _, k := range m["katas"].([]any) {
		out = append(out, k.(map[string]any)["name"].(string))
	}
	return out
}

func same(got, want []string) bool { return strings.Join(got, ",") == strings.Join(want, ",") }

func TestListVisibilityAndFilters(t *testing.T) {
	e := newEnv(t)
	list := func(u *identity.User, q string) []string {
		code, m := e.do(u, "GET", "/api/v1/katas"+q, "")
		if code != 200 {
			t.Fatalf("%s: %d %v", q, code, m)
		}
		return names(m)
	}
	// newest first: rust-kata, draft-kata, go-worker-pool
	if got := list(nil, ""); !same(got, []string{"rust-kata", "go-worker-pool"}) {
		t.Fatalf("anonymous: %v", got)
	}
	if got := list(e.bob, ""); !same(got, []string{"rust-kata", "go-worker-pool"}) {
		t.Fatalf("bob: %v", got)
	}
	if got := list(e.alice, ""); !same(got, []string{"rust-kata", "draft-kata", "go-worker-pool"}) {
		t.Fatalf("alice: %v", got)
	}
	for q, want := range map[string][]string{
		"?language=rust":                   {"rust-kata"},
		"?language=go":                     {"go-worker-pool"},
		"?tool=cargo":                      {"rust-kata"},
		"?topic=channels":                  {"rust-kata", "go-worker-pool"},
		"?topic=nothing":                   nil,
		"?difficulty=advanced":             {"rust-kata"},
		"?license=MIT":                     {"go-worker-pool"},
		"?owner=BOB":                       {"rust-kata"},
		"?owner=katalog":                   nil,
		"?language=go&difficulty=advanced": nil,
	} {
		if got := list(e.alice, q); !same(got, want) {
			t.Errorf("%s: %v want %v", q, got, want)
		}
	}
	// paging by id
	code, m := e.do(e.alice, "GET", "/api/v1/katas?limit=2", "")
	items := m["katas"].([]any)
	if code != 200 || len(items) != 2 {
		t.Fatalf("limit: %d %v", code, m)
	}
	after := items[1].(map[string]any)["id"].(string)
	if got := list(e.alice, "?limit=2&after="+after); !same(got, []string{"go-worker-pool"}) {
		t.Fatalf("after: %v", got)
	}
	for _, q := range []string{"?difficulty=hard", "?limit=0", "?limit=101", "?limit=x", "?after=nope"} {
		if code, m := e.do(nil, "GET", "/api/v1/katas"+q, ""); code != 400 || m["error"].(map[string]any)["code"] != "bad_request" {
			t.Errorf("%s: %d %v", q, code, m)
		}
	}
	// empty list is [] not null
	if code, m := e.do(nil, "GET", "/api/v1/katas?owner=nobody", ""); code != 200 || m["katas"] == nil {
		t.Fatalf("empty: %d %v", code, m)
	}
}

func TestListSummaryAndDraft(t *testing.T) {
	e := newEnv(t)
	_, m := e.do(e.alice, "GET", "/api/v1/katas?owner=alice", "")
	byName := map[string]map[string]any{}
	for _, k := range m["katas"].([]any) {
		k := k.(map[string]any)
		byName[k["name"].(string)] = k
	}
	k := byName["go-worker-pool"]
	lv := k["latestVersion"].(map[string]any)
	if k["draft"] != false || k["owner"] != "alice" || k["title"] != "Pool with channels" || lv["version"] != "v1.0.1" {
		t.Fatalf("summary: %v", k)
	}
	if k["tools"] == nil || k["difficulty"] != "intermediate" || k["estimatedMinutes"] != float64(60) {
		t.Fatalf("summary: %v", k)
	}
	if _, has := k["authors"]; has {
		t.Fatalf("summary has authors: %v", k)
	}
	d := byName["draft-kata"]
	if d["draft"] != true || d["latestVersion"] != nil {
		t.Fatalf("draft: %v", d)
	}
	if _, has := d["title"]; has {
		t.Fatalf("draft has metadata: %v", d)
	}
}

func TestDetail(t *testing.T) {
	e := newEnv(t)
	code, anon := e.do(nil, "GET", "/api/v1/katas/alice/go-worker-pool", "")
	if code != 200 {
		t.Fatalf("%d %v", code, anon)
	}
	if anon["cloneUrl"] != "https://www.katalog.test/git/alice/go-worker-pool.git" || anon["suggestedPersona"] != "socratic-questioner" ||
		anon["createdAt"] == nil || len(anon["prerequisites"].([]any)) != 2 {
		t.Fatalf("anon: %v", anon)
	}
	a := anon["authors"].([]any)[0].(map[string]any)
	if a["name"] != "Alice Example" || a["email"] != nil || a["url"] != nil {
		t.Fatalf("anon author: %v", a)
	}
	for _, o := range anon["objectives"].([]any) {
		if o.(map[string]any)["checks"] != nil {
			t.Fatalf("anon checks: %v", o)
		}
	}
	if len(anon["objectives"].([]any)) != 3 || anon["objectives"].([]any)[0].(map[string]any)["id"] != "bounded-concurrency" {
		t.Fatalf("objectives: %v", anon["objectives"])
	}
	// owner segment is case-insensitive
	if code, _ := e.do(nil, "GET", "/api/v1/katas/ALICE/go-worker-pool", ""); code != 200 {
		t.Fatalf("case: %d", code)
	}
	_, in := e.do(e.bob, "GET", "/api/v1/katas/alice/go-worker-pool", "")
	a = in["authors"].([]any)[0].(map[string]any)
	if a["email"] != "alice@example.com" || in["objectives"].([]any)[0].(map[string]any)["checks"] == nil {
		t.Fatalf("signed in: %v", in)
	}
	// drafts: 404 for others, visible to the owner with no metadata
	for _, u := range []*identity.User{nil, e.bob} {
		if code, _ := e.do(u, "GET", "/api/v1/katas/alice/draft-kata", ""); code != 404 {
			t.Fatalf("draft for %v: %d", u, code)
		}
	}
	code, d := e.do(e.alice, "GET", "/api/v1/katas/alice/draft-kata", "")
	if code != 200 || d["draft"] != true || d["latestVersion"] != nil || d["cloneUrl"] == nil || d["title"] != nil || d["authors"] != nil {
		t.Fatalf("own draft: %d %v", code, d)
	}
	for _, p := range []string{"/alice/nope", "/nobody/x", "/katalog/x"} {
		if code, _ := e.do(nil, "GET", "/api/v1/katas"+p, ""); code != 404 {
			t.Fatalf("%s: %d", p, code)
		}
	}
	// a repo of another kind is not a kata
	if _, err := e.s.Repos.Create(t.Context(), e.alice, "notes", repos.KindWorkspace, repos.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	if code, _ := e.do(e.alice, "GET", "/api/v1/katas/alice/notes", ""); code != 404 {
		t.Fatalf("workspace: %d", code)
	}
}

func TestVersions(t *testing.T) {
	e := newEnv(t)
	code, m := e.do(nil, "GET", "/api/v1/katas/alice/go-worker-pool/versions", "")
	vs := m["versions"].([]any)
	if code != 200 || len(vs) != 2 || vs[0].(map[string]any)["version"] != "v1.0.1" || vs[1].(map[string]any)["version"] != "v1.0.0" ||
		vs[0].(map[string]any)["title"] != "Pool with channels" {
		t.Fatalf("%d %v", code, m)
	}
	if code, m := e.do(e.alice, "GET", "/api/v1/katas/alice/draft-kata/versions", ""); code != 200 || len(m["versions"].([]any)) != 0 {
		t.Fatalf("draft owner: %d %v", code, m)
	}
	if code, _ := e.do(e.bob, "GET", "/api/v1/katas/alice/draft-kata/versions", ""); code != 404 {
		t.Fatalf("draft other: %d", code)
	}
}

func TestVersionContent(t *testing.T) {
	e := newEnv(t)
	p := "/api/v1/katas/alice/go-worker-pool/versions/"
	if code, m := e.do(nil, "GET", p+"v1.0.0", ""); code != 401 || m["error"].(map[string]any)["code"] != "unauthorized" {
		t.Fatalf("anonymous: %d %v", code, m)
	}
	code, m := e.do(e.bob, "GET", p+"v1.0.0", "")
	if code != 200 || m["version"] != "v1.0.0" || m["title"] != "Worker pool with channels" {
		t.Fatalf("v1.0.0: %d %v", code, m)
	}
	ins := m["instructions"].(map[string]any)
	if !strings.Contains(ins["learner"].(string), "#") || ins["teacher"] == nil || m["authors"].([]any)[0].(map[string]any)["email"] != "alice@example.com" ||
		m["objectives"].([]any)[0].(map[string]any)["checks"] == nil || m["commit"] == nil || m["publishedAt"] == nil {
		t.Fatalf("content: %v", m)
	}
	if _, has := m["cloneUrl"]; has {
		t.Fatalf("cloneUrl present: %v", m)
	}
	if _, has := m["draft"]; has {
		t.Fatalf("draft present: %v", m)
	}
	_, latest := e.do(e.bob, "GET", p+"latest", "")
	if latest["version"] != "v1.0.1" || latest["title"] != "Pool with channels" {
		t.Fatalf("latest: %v", latest)
	}
	for _, v := range []string{"v9.9.9", "1.0.0", "v1.0"} {
		if code, _ := e.do(e.bob, "GET", p+v, ""); code != 404 {
			t.Errorf("%s: %d", v, code)
		}
	}
	// draft: no versions, hidden from others
	if code, _ := e.do(e.alice, "GET", "/api/v1/katas/alice/draft-kata/versions/latest", ""); code != 404 {
		t.Fatalf("draft latest: %d", code)
	}
	if code, _ := e.do(e.bob, "GET", "/api/v1/katas/alice/draft-kata/versions/v1.0.0", ""); code != 404 {
		t.Fatalf("draft other: %d", code)
	}
}

func TestSyncPermissions(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name string
		u    *identity.User
		path string
		want int
	}{
		{"anonymous", nil, "alice/go-worker-pool", 401},
		{"other on published", e.bob, "alice/go-worker-pool", 403},
		{"other on draft", e.bob, "alice/draft-kata", 404},
		{"owner on published", e.alice, "alice/go-worker-pool", 200},
		{"owner on draft", e.alice, "alice/draft-kata", 200},
		{"admin on user kata", e.admin, "alice/go-worker-pool", 403},
		{"unknown", e.alice, "alice/nope", 404},
	} {
		if code, m := e.do(tc.u, "POST", "/api/v1/katas/"+tc.path+"/sync", ""); code != tc.want {
			t.Errorf("%s: %d %v", tc.name, code, m)
		}
	}
	// a new tag shows up after sync, and the draft stays a draft without a valid tag
	e.f.tag("refs/tags/v1.1.0", kataDir(t, nil))
	code, m := e.do(e.alice, "POST", "/api/v1/katas/alice/go-worker-pool/sync", "")
	if code != 200 || m["latestVersion"].(map[string]any)["version"] != "v1.1.0" {
		t.Fatalf("sync: %d %v", code, m)
	}
	// git unreachable → 503
	e.f.treeErr = repos.ErrGitUnavailable
	e.f.tag("refs/tags/v1.2.0", kataDir(t, nil))
	code, m = e.do(e.alice, "POST", "/api/v1/katas/alice/go-worker-pool/sync", "")
	if code != 503 || m["error"].(map[string]any)["code"] != "git_unavailable" {
		t.Fatalf("unavailable: %d %v", code, m)
	}
}

func TestCreateHandler(t *testing.T) {
	e := newEnv(t)
	post := func(u *identity.User, body string) (int, map[string]any) {
		return e.do(u, "POST", "/api/v1/katas", body)
	}
	code, m := post(e.alice, `{"name":"new-kata"}`)
	if code != 201 || m["draft"] != true || m["owner"] != "alice" || m["name"] != "new-kata" || m["latestVersion"] != nil ||
		m["cloneUrl"] != "https://www.katalog.test/git/alice/new-kata.git" {
		t.Fatalf("create: %d %v", code, m)
	}
	code, m = post(e.admin, `{"name":"plat","owner":"katalog"}`)
	if code != 201 || m["owner"] != "katalog" {
		t.Fatalf("platform: %d %v", code, m)
	}
	for _, tc := range []struct {
		u    *identity.User
		body string
		want int
		code string
	}{
		{nil, `{"name":"x"}`, 401, "unauthorized"},
		{e.alice, `{"name":"new-kata"}`, 409, "repository_exists"},
		{e.alice, `{"name":"Bad Name"}`, 400, "invalid_repository"},
		{e.alice, `{"name":"x","owner":"katalog"}`, 403, "forbidden"},
		{e.alice, `{"name":"x","owner":"bob"}`, 403, "forbidden"},
		{e.alice, `{"name":"x","extra":1}`, 400, "bad_request"},
		{e.alice, ``, 400, "bad_request"},
	} {
		code, m := post(tc.u, tc.body)
		if code != tc.want || m["error"].(map[string]any)["code"] != tc.code {
			t.Errorf("%s: %d %v", tc.body, code, m)
		}
	}
}
