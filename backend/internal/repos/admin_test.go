package repos

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// adminAPI serves MountAPI's mux as the signed-in user u.
func adminAPI(s *Service, u *identity.User) http.Handler {
	mux := http.NewServeMux()
	MountAPI(mux, s)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(identity.WithUser(r.Context(), u)))
	})
}

func postRepo(h http.Handler, body string) (int, map[string]any) {
	w := serve(h, http.MethodPost, "/api/v1/admin/repositories", body, "")
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func errCode(out map[string]any) string {
	e, _ := out["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func TestAdminCreate(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	createUser(t, s, "alice")
	h := adminAPI(s, createUser(t, s, "", asAdmin))

	code, out := postRepo(h, `{"owner":"alice","name":"go-worker-pool","kind":"kata","visibility":"signed_in"}`)
	if code != http.StatusCreated {
		t.Fatalf("status %d: %v", code, out)
	}
	for k, v := range map[string]string{"owner": "alice", "name": "go-worker-pool", "kind": "kata",
		"visibility": "signed_in", "cloneUrl": "https://www.katalog.test/git/alice/go-worker-pool.git"} {
		if out[k] != v {
			t.Errorf("%s = %v, want %s", k, out[k], v)
		}
	}
	if id, _ := out["id"].(string); id == "" {
		t.Error("no id")
	}
	if ts, _ := out["createdAt"].(string); ts == "" {
		t.Error("no createdAt")
	} else if _, err := time.Parse(time.RFC3339Nano, ts); err != nil {
		t.Errorf("createdAt: %v", err)
	}

	code, out = postRepo(h, `{"owner":"katalog","name":"claude-code","kind":"agent","visibility":"signed_in"}`)
	if code != http.StatusCreated || out["cloneUrl"] != "https://www.katalog.test/git/katalog/claude-code.git" {
		t.Errorf("platform agent: %d %v", code, out)
	}

	for _, c := range []struct {
		body   string
		status int
		code   string
	}{
		{`{"owner":"nobody","name":"x","kind":"kata","visibility":"signed_in"}`, 400, "unknown_owner"},
		{`{"owner":"alice","name":"x","kind":"agent","visibility":"signed_in"}`, 400, "invalid_repository"},
		{`{"owner":"alice","name":"Bad","kind":"kata","visibility":"signed_in"}`, 400, "invalid_repository"},
		{`{"owner":"alice","name":"go-worker-pool","kind":"persona","visibility":"signed_in"}`, 409, "repository_exists"},
		{`{"owner":"alice","nme":"x"}`, 400, "bad_request"},
	} {
		code, out := postRepo(h, c.body)
		if code != c.status || errCode(out) != c.code {
			t.Errorf("%s: %d %v, want %d %s", c.body, code, out, c.status, c.code)
		}
	}
}

func TestAdminCreateForbidden(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	h := adminAPI(s, createUser(t, s, "alice"))
	if code, _ := postRepo(h, `{"owner":"alice","name":"x","kind":"kata","visibility":"signed_in"}`); code != http.StatusForbidden {
		t.Errorf("status %d, want 403", code)
	}
}

func TestAdminCreateGitUnavailable(t *testing.T) {
	t.Parallel()
	for name, s := range map[string]*Service{
		"disabled": newTestService(t, nil),
		"git down": newTestService(t, &fakeGit{status: http.StatusBadGateway}),
	} {
		createUser(t, s, "alice")
		h := adminAPI(s, createUser(t, s, "", asAdmin))
		code, out := postRepo(h, `{"owner":"alice","name":"x","kind":"kata","visibility":"signed_in"}`)
		if code != http.StatusServiceUnavailable || errCode(out) != "git_unavailable" || !strings.Contains(out["error"].(map[string]any)["message"].(string), "git") {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
}

func listRepos(h http.Handler, query string) (int, []map[string]any, map[string]any) {
	w := serve(h, http.MethodGet, "/api/v1/admin/repositories"+query, "", "")
	var out struct {
		Repositories []map[string]any `json:"repositories"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	var raw map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &raw)
	return w.Code, out.Repositories, raw
}

func TestAdminList(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	alice := createUser(t, s, "alice")
	mustCreate(t, s, alice, "alice-kata", KindKata, VisibilitySignedIn)
	mustCreate(t, s, alice, "alice-ws", KindWorkspace, VisibilityPrivate)
	mustCreate(t, s, nil, "reviewer", KindPersona, VisibilitySignedIn)
	mustCreate(t, s, nil, "claude-code", KindAgent, VisibilitySignedIn)
	h := adminAPI(s, createUser(t, s, "", asAdmin))

	names := func(query string) string {
		code, items, raw := listRepos(h, query)
		if code != 200 {
			t.Fatalf("%s: %d %v", query, code, raw)
		}
		var n []string
		for _, i := range items {
			n = append(n, i["owner"].(string)+"/"+i["name"].(string))
		}
		return strings.Join(n, ",")
	}
	if got := names("?kind=persona&owner=katalog"); got != "katalog/reviewer" {
		t.Errorf("personas: %s", got)
	}
	if got := names("?owner=alice"); got != "alice/alice-kata" {
		t.Errorf("alice (workspace must be hidden): %s", got)
	}
	if got := names("?owner=nobody"); got != "" {
		t.Errorf("unknown owner: %s", got)
	}
	if got := names("?q=claude&kind=agent"); got != "katalog/claude-code" {
		t.Errorf("q: %s", got)
	}
	if got := names(""); strings.Contains(got, "alice-ws") || strings.Count(got, "/") != 3 {
		t.Errorf("all: %s", got)
	}
	_, items, _ := listRepos(h, "?kind=persona")
	if items[0]["cloneUrl"] != "https://www.katalog.test/git/katalog/reviewer.git" {
		t.Errorf("cloneUrl: %v", items[0])
	}
	_, first, _ := listRepos(h, "?limit=1")
	_, rest, _ := listRepos(h, "?limit=100&after="+first[0]["id"].(string))
	if len(first) != 1 || len(rest) != 2 {
		t.Errorf("paging: %d then %d", len(first), len(rest))
	}
	// Offset paging answers total and nextOffset; without offset neither is present.
	_, _, plain := listRepos(h, "?limit=1")
	if _, ok := plain["total"]; ok {
		t.Errorf("total without offset: %v", plain)
	}
	_, p1, raw1 := listRepos(h, "?offset=0&limit=2")
	_, p2, raw2 := listRepos(h, "?offset=2&limit=2")
	if len(p1) != 2 || len(p2) != 1 || raw1["total"] != float64(3) || raw1["nextOffset"] != float64(2) || raw2["nextOffset"] != nil {
		t.Errorf("offset paging: %v %v", raw1, raw2)
	}
	if p1[0]["id"] != first[0]["id"] || p2[0]["id"] == p1[1]["id"] {
		t.Errorf("offset order: %v %v", p1, p2)
	}
	if _, _, raw := listRepos(h, "?kind=persona&offset=0"); raw["total"] != float64(1) {
		t.Errorf("filtered total: %v", raw)
	}
	for _, q := range []string{"?kind=workspace", "?kind=bogus", "?limit=0", "?limit=101", "?after=x", "?offset=-1", "?offset=x",
		"?offset=0&after=" + first[0]["id"].(string)} {
		if code, _, raw := listRepos(h, q); code != 400 || errCode(raw) != "bad_request" {
			t.Errorf("%s: %d %v", q, code, raw)
		}
	}
	if w := serve(adminAPI(s, createUser(t, s, "bob")), http.MethodGet, "/api/v1/admin/repositories", "", ""); w.Code != 403 {
		t.Errorf("non-admin: %d", w.Code)
	}
}
