package workspaces

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

type henv struct {
	s   *Service
	mux *http.ServeMux
	t   *testing.T
}

func newHandlersEnv(t *testing.T) (*henv, *fakeGit, *identity.User) {
	s, f, alice := newWorkspaceEnv(t)
	e := &henv{s: s, mux: http.NewServeMux(), t: t}
	Mount(e.mux, s)
	return e, f, alice
}

func (e *henv) do(u *identity.User, method, path, body string) (int, map[string]any) {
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

func errCode(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

const createBody = `{"name":"my-ws","persona":"socratic-questioner","agent":"claude-code"}`

func TestHandlersAnonymous(t *testing.T) {
	t.Parallel()
	e, _, _ := newHandlersEnv(t)
	for _, c := range [][2]string{{"GET", "/api/v1/personas"}, {"GET", "/api/v1/personas/katalog/x"}, {"GET", "/api/v1/agents"},
		{"POST", "/api/v1/workspaces"}, {"GET", "/api/v1/workspaces"}, {"GET", "/api/v1/workspaces/x"}, {"POST", "/api/v1/workspaces/x/regenerate"},
		{"PATCH", "/api/v1/workspaces/x"}, {"DELETE", "/api/v1/workspaces/x"}} {
		if code, _ := e.do(nil, c[0], c[1], "{}"); code != 401 {
			t.Errorf("%v: %d", c, code)
		}
	}
}

func TestHandlersPersonasAgents(t *testing.T) {
	t.Parallel()
	e, _, alice := newHandlersEnv(t)
	code, m := e.do(alice, "GET", "/api/v1/personas", "")
	ps, _ := m["personas"].([]any)
	if code != 200 || len(ps) != 2 || ps[0].(map[string]any)["name"] != "beginner-coach" || ps[0].(map[string]any)["owner"] != "katalog" {
		t.Fatalf("personas %d %v", code, m)
	}
	code, m = e.do(alice, "GET", "/api/v1/agents", "")
	if as, _ := m["agents"].([]any); code != 200 || len(as) != 2 || as[0].(map[string]any)["name"] != "claude-code" {
		t.Fatalf("agents %d %v", code, m)
	}
	code, m = e.do(alice, "GET", "/api/v1/personas/katalog/socratic-questioner", "")
	if code != 200 || m["instructions"] == "" || m["commit"] == "" || m["title"] != "Socratic questioner" ||
		m["cloneUrl"] != "https://www.katalog.test/git/katalog/socratic-questioner.git" {
		t.Fatalf("persona %d %v", code, m)
	}
	for _, p := range []string{"katalog/nope", "alice/socratic-questioner"} {
		if code, m = e.do(alice, "GET", "/api/v1/personas/"+p, ""); code != 404 || errCode(m) != "not_found" {
			t.Errorf("%s: %d %v", p, code, m)
		}
	}
}

func TestHandlersWorkspaceLifecycle(t *testing.T) {
	t.Parallel()
	e, _, alice := newHandlersEnv(t)
	if code, m := e.do(alice, "GET", "/api/v1/workspaces", ""); code != 200 || m["workspaces"] == nil {
		t.Fatalf("empty list %d %v", code, m)
	}
	code, w := e.do(alice, "POST", "/api/v1/workspaces", createBody)
	if code != 201 || w["owner"] != "alice" || w["name"] != "my-ws" || w["outdated"] != false || w["generatedCommit"] == nil ||
		w["cloneUrl"] != "https://www.katalog.test/git/alice/my-ws.git" || w["persona"].(map[string]any)["title"] != "Socratic questioner" {
		t.Fatalf("create %d %v", code, w)
	}
	if _, has := w["changed"]; has {
		t.Fatal("create has changed")
	}
	id := w["id"].(string)
	if code, g := e.do(alice, "GET", "/api/v1/workspaces/"+id, ""); code != 200 || g["id"] != id {
		t.Fatalf("get %d %v", code, g)
	}
	if code, m := e.do(alice, "GET", "/api/v1/workspaces", ""); code != 200 || len(m["workspaces"].([]any)) != 1 {
		t.Fatalf("list %d %v", code, m)
	}
	code, r := e.do(alice, "POST", "/api/v1/workspaces/"+id+"/regenerate", "")
	if code != 200 || r["changed"] != false {
		t.Fatalf("noop regenerate %d %v", code, r)
	}
	code, r = e.do(alice, "POST", "/api/v1/workspaces/"+id+"/regenerate", `{"agent":"opencode"}`)
	if code != 200 || r["changed"] != true || r["agent"].(map[string]any)["name"] != "opencode" {
		t.Fatalf("switch regenerate %d %v", code, r)
	}
	if code, _ = e.do(alice, "POST", "/api/v1/workspaces/"+id+"/regenerate", "{}"); code != 200 {
		t.Fatalf("{} body %d", code)
	}
}

func TestHandlersErrors(t *testing.T) {
	t.Parallel()
	e, _, alice := newHandlersEnv(t)
	bob := createUser(t, e.s.DB, "bob", identity.RoleUser)
	admin := createUser(t, e.s.DB, "root", identity.RoleAdmin)
	_, w := e.do(alice, "POST", "/api/v1/workspaces", createBody)
	id := w["id"].(string)

	for body, want := range map[string]string{
		createBody: "repository_exists",
		`{"name":"a","persona":"nope","agent":"claude-code"}`:                       "unknown_persona",
		`{"name":"a","persona":"socratic-questioner","agent":"nope"}`:               "unknown_agent",
		`{"name":"BAD NAME","persona":"socratic-questioner","agent":"claude-code"}`: "invalid_repository",
		`{"name":"a","persona":"socratic-questioner"}`:                              "bad_request",
		`{"name":"a","persona":"Bad Ref","agent":"claude-code"}`:                    "bad_request",
		`{"name":"a","persona":"socratic-questioner","agent":"claude-code","x":1}`:  "bad_request",
		`not json`: "bad_request",
	} {
		code, m := e.do(alice, "POST", "/api/v1/workspaces", body)
		if errCode(m) != want || code < 400 {
			t.Errorf("%s: %d %v, want %s", body, code, m, want)
		}
	}
	if code, m := e.do(alice, "POST", "/api/v1/workspaces/"+id+"/regenerate", `{"persona":"nope"}`); code != 400 || errCode(m) != "unknown_persona" {
		t.Errorf("regenerate unknown persona %d %v", code, m)
	}
	if code, m := e.do(alice, "POST", "/api/v1/workspaces/"+id+"/regenerate", `{"agent":"A B"}`); code != 400 || errCode(m) != "bad_request" {
		t.Errorf("regenerate bad ref %d %v", code, m)
	}
	for _, u := range []*identity.User{bob, admin} {
		for _, c := range [][2]string{{"GET", "/api/v1/workspaces/" + id}, {"POST", "/api/v1/workspaces/" + id + "/regenerate"}} {
			if code, m := e.do(u, c[0], c[1], ""); code != 404 || errCode(m) != "not_found" {
				t.Errorf("%s %s as %s: %d %v", c[0], c[1], u.Handle, code, m)
			}
		}
		if _, m := e.do(u, "GET", "/api/v1/workspaces", ""); len(m["workspaces"].([]any)) != 0 {
			t.Errorf("%s sees alice's workspaces", u.Handle)
		}
	}
	if code, m := e.do(alice, "GET", "/api/v1/workspaces/not-a-uuid", ""); code != 404 || errCode(m) != "not_found" {
		t.Errorf("malformed id %d %v", code, m)
	}
}

func TestHandlersGitUnavailable(t *testing.T) {
	t.Parallel()
	e, f, alice := newHandlersEnv(t)
	_, w := e.do(alice, "POST", "/api/v1/workspaces", createBody)
	f.mu.Lock()
	f.err = repos.ErrGitUnavailable
	f.mu.Unlock()
	code, m := e.do(alice, "POST", "/api/v1/workspaces/"+w["id"].(string)+"/regenerate", `{"agent":"opencode"}`)
	if code != 503 || errCode(m) != "git_unavailable" {
		t.Fatalf("%d %v", code, m)
	}
}

func TestHandlersListFiltersAndPages(t *testing.T) {
	t.Parallel()
	e, _, alice := newHandlersEnv(t)
	for _, b := range []string{
		`{"name":"go-practice","persona":"socratic-questioner","agent":"claude-code"}`,
		`{"name":"rust-practice","persona":"beginner-coach","agent":"opencode"}`,
		`{"name":"sql-notes","persona":"beginner-coach","agent":"claude-code"}`,
	} {
		if code, m := e.do(alice, "POST", "/api/v1/workspaces", b); code != 201 {
			t.Fatalf("create %d %v", code, m)
		}
	}
	// Changing the socratic persona outdates go-practice only.
	e.s.DB.Exec(`UPDATE personas SET instructions = 'New text.' WHERE id = (SELECT id FROM repositories WHERE owner_id IS NULL AND name = 'socratic-questioner')`)
	names := func(m map[string]any) string {
		var n []string
		for _, w := range m["workspaces"].([]any) {
			n = append(n, w.(map[string]any)["name"].(string))
		}
		return strings.Join(n, ",")
	}
	for query, want := range map[string]string{
		"":                     "sql-notes,rust-practice,go-practice 3 <nil>",
		"?q=PRACTICE":          "rust-practice,go-practice 2 <nil>",
		"?q=coach%20claude":    "sql-notes 1 <nil>",     // persona title and agent name
		"?q=open":              "rust-practice 1 <nil>", // agent name opencode
		"?outdated=true":       "go-practice 1 <nil>",
		"?outdated=false":      "sql-notes,rust-practice 2 <nil>",
		"?limit=2":             "sql-notes,rust-practice 3 2",
		"?offset=2&limit=2":    "go-practice 3 <nil>",
		"?offset=1":            "rust-practice,go-practice 3 <nil>",
		"?offset=9&limit=1":    " 3 <nil>",
		"?q=practice&limit=1":  "rust-practice 2 1",
		"?q=nothing-like-this": " 0 <nil>",
	} {
		code, m := e.do(alice, "GET", "/api/v1/workspaces"+query, "")
		next := "<nil>"
		if n, ok := m["nextOffset"].(float64); ok {
			next = strconv.Itoa(int(n))
		}
		if got := names(m) + " " + strconv.Itoa(int(m["total"].(float64))) + " " + next; code != 200 || got != want {
			t.Errorf("%q: %d %q, want %q", query, code, got, want)
		}
	}
	for _, query := range []string{"?offset=-1", "?offset=x", "?limit=0", "?limit=101", "?outdated=yes", "?q=" + strings.Repeat("a", 501)} {
		if code, m := e.do(alice, "GET", "/api/v1/workspaces"+query, ""); code != 400 || errCode(m) != "bad_request" {
			t.Errorf("%.30q: %d %v", query, code, m)
		}
	}
}

// TestHandlersObjective: create with an objective, edit it (outdated, no commit), clear it, search
// it, reject invalid ones (workspace-objective-delete design.md Decisions 1, 2, 4).
func TestHandlersObjective(t *testing.T) {
	t.Parallel()
	e, f, alice := newHandlersEnv(t)
	bob := createUser(t, e.s.DB, "bob", identity.RoleUser)
	code, w := e.do(alice, "POST", "/api/v1/workspaces", `{"name":"py-start","persona":"beginner-coach","agent":"claude-code","objective":"  I want to learn Python  "}`)
	if code != 201 || w["objective"] != "I want to learn Python" || w["outdated"] != false {
		t.Fatalf("create %d %v", code, w)
	}
	id := w["id"].(string)
	if !strings.Contains(content(f.calls[0].Files, ".katalog/workspace.json"), `"objective":"I want to learn Python"`) {
		t.Errorf("workspace.json %s", content(f.calls[0].Files, ".katalog/workspace.json"))
	}
	if _, m := e.do(alice, "POST", "/api/v1/workspaces", createBody); m["objective"] != "" {
		t.Errorf("default objective %v", m["objective"])
	}
	if _, m := e.do(alice, "GET", "/api/v1/workspaces?q=python", ""); len(m["workspaces"].([]any)) != 1 {
		t.Errorf("q=python %v", m)
	}

	calls := len(f.calls)
	code, p := e.do(alice, "PATCH", "/api/v1/workspaces/"+id, `{"objective":"I want to automate spreadsheets with Python"}`)
	if code != 200 || p["objective"] != "I want to automate spreadsheets with Python" || p["outdated"] != true {
		t.Fatalf("patch %d %v", code, p)
	}
	if len(f.calls) != calls {
		t.Errorf("patch committed: %d calls", len(f.calls)-calls)
	}
	code, r := e.do(alice, "POST", "/api/v1/workspaces/"+id+"/regenerate", "")
	if code != 200 || r["changed"] != true || r["outdated"] != false ||
		!strings.Contains(content(f.calls[len(f.calls)-1].Files, ".katalog/workspace.json"), "automate spreadsheets") {
		t.Fatalf("regenerate after patch %d %v", code, r)
	}
	if code, p = e.do(alice, "PATCH", "/api/v1/workspaces/"+id, `{"objective":""}`); code != 200 || p["objective"] != "" {
		t.Fatalf("clear %d %v", code, p)
	}

	for _, body := range []string{`{}`, `{"objective":null}`, `{"objective":"a\nb"}`, `{"objective":"` + strings.Repeat("a", 281) + `"}`, `{"objective":"x","name":"y"}`} {
		if code, m := e.do(alice, "PATCH", "/api/v1/workspaces/"+id, body); code != 400 || errCode(m) != "bad_request" {
			t.Errorf("patch %.40s: %d %v", body, code, m)
		}
	}
	before := 0
	e.s.DB.Raw("SELECT count(*) FROM repositories").Scan(&before)
	if code, m := e.do(alice, "POST", "/api/v1/workspaces", `{"name":"long","persona":"beginner-coach","agent":"claude-code","objective":"`+strings.Repeat("a", 281)+`"}`); code != 400 || errCode(m) != "bad_request" {
		t.Errorf("create long objective %d %v", code, m)
	}
	after := 0
	e.s.DB.Raw("SELECT count(*) FROM repositories").Scan(&after)
	if after != before {
		t.Errorf("rejected create left a repository")
	}
	if code, m := e.do(bob, "PATCH", "/api/v1/workspaces/"+id, `{"objective":"mine"}`); code != 404 || errCode(m) != "not_found" {
		t.Errorf("bob patch %d %v", code, m)
	}
}

// TestHandlersDelete: owner deletes; afterwards 404 and the name is free; others get 404; a failed
// storage removal keeps the workspace (design.md Decision 5).
func TestHandlersDelete(t *testing.T) {
	t.Parallel()
	e, _, alice := newHandlersEnv(t)
	bob := createUser(t, e.s.DB, "bob", identity.RoleUser)
	_, w := e.do(alice, "POST", "/api/v1/workspaces", createBody)
	id := w["id"].(string)

	if code, m := e.do(bob, "DELETE", "/api/v1/workspaces/"+id, ""); code != 404 || errCode(m) != "not_found" {
		t.Fatalf("bob delete %d %v", code, m)
	}
	gitDeleteStatus.Store(http.StatusInternalServerError)
	code, m := e.do(alice, "DELETE", "/api/v1/workspaces/"+id, "")
	gitDeleteStatus.Store(http.StatusNoContent)
	if code != 503 || errCode(m) != "git_unavailable" {
		t.Fatalf("git down %d %v", code, m)
	}
	if code, _ := e.do(alice, "GET", "/api/v1/workspaces/"+id, ""); code != 200 {
		t.Fatalf("workspace gone after failed delete: %d", code)
	}

	if code, _ := e.do(alice, "DELETE", "/api/v1/workspaces/"+id, ""); code != 204 {
		t.Fatalf("delete %d", code)
	}
	if code, m := e.do(alice, "GET", "/api/v1/workspaces/"+id, ""); code != 404 || errCode(m) != "not_found" {
		t.Errorf("get after delete %d %v", code, m)
	}
	if code, _ := e.do(alice, "DELETE", "/api/v1/workspaces/"+id, ""); code != 404 {
		t.Errorf("second delete %d", code)
	}
	var n int64
	e.s.DB.Raw("SELECT count(*) FROM repositories WHERE id = ?", id).Scan(&n)
	if n != 0 {
		t.Errorf("repository row left")
	}
	if code, m := e.do(alice, "POST", "/api/v1/workspaces", createBody); code != 201 {
		t.Errorf("name not free again: %d %v", code, m)
	}
}
