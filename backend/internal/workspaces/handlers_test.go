package workspaces

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	e, _, _ := newHandlersEnv(t)
	for _, c := range [][2]string{{"GET", "/api/v1/personas"}, {"GET", "/api/v1/personas/katalog/x"}, {"GET", "/api/v1/agents"},
		{"POST", "/api/v1/workspaces"}, {"GET", "/api/v1/workspaces"}, {"GET", "/api/v1/workspaces/x"}, {"POST", "/api/v1/workspaces/x/regenerate"}} {
		if code, _ := e.do(nil, c[0], c[1], "{}"); code != 401 {
			t.Errorf("%v: %d", c, code)
		}
	}
}

func TestHandlersPersonasAgents(t *testing.T) {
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
