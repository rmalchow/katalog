package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"
)

// fakeAPI is an instance for the end-to-end test (design.md Decision 19): the api endpoints the
// CLI calls, backed by an in-memory attempt table, the OAuth metadata and refresh, and /git/
// served by the real git http-backend. bob is the only user; the one access token it accepts is
// f.access (katalog_at_1 until a refresh rotates it).
type fakeAPI struct {
	*httptest.Server
	t    *testing.T
	git  string // path of the git binary
	root string // GIT_PROJECT_ROOT: <owner>/<name>.git bare repositories
	seed string // the kata's work tree every attempt's repository starts from

	mu        sync.Mutex
	access    string
	refreshTk string
	n         int // token counter
	refreshes int
	attempts  []*fakeAttempt
	reviews   []map[string]any // posted review bodies, as received

	handle      string           // the user the access token belongs to ("bob")
	workspaces  []map[string]any // GET /api/v1/workspaces entries (addWorkspace)
	cliVersion  string           // GET /api/v1/instance cliVersion; "" is null
	deviceAuths int              // POST /oauth/device_authorization calls
	searchQuery url.Values       // the last GET /api/v1/search/katas query
	regens      []string         // bodies of POST /api/v1/workspaces/{id}/regenerate, as received
}

type fakeAttempt struct {
	id, name, status string
	subs             []*fakeSub
}

type fakeSub struct {
	id, commit string
	at         time.Time
	reviews    []map[string]any
}

var fullCommitRE = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// newFakeAPI needs git and a git identity in the environment (gitCtx sets both).
func newFakeAPI(t *testing.T) *fakeAPI {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	f := &fakeAPI{t: t, git: git, root: t.TempDir(), seed: t.TempDir(), access: "katalog_at_1", refreshTk: "katalog_rt_1", n: 1, handle: "bob"}
	if err := os.WriteFile(filepath.Join(f.seed, "README.md"), []byte("# Worker pool\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-q", "-m", "kata v1.0.0"}} {
		if _, err := f.run(f.seed, args...); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"issuer": f.URL, "authorization_endpoint": f.URL + "/oauth/authorize",
			"token_endpoint": f.URL + "/oauth/token", "revocation_endpoint": f.URL + "/oauth/revoke",
			"device_authorization_endpoint": f.URL + "/oauth/device_authorization"})
	})
	mux.HandleFunc("POST /oauth/device_authorization", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.deviceAuths++
		f.mu.Unlock()
		writeJSON(w, 200, map[string]any{"device_code": "katalog_dc_test", "user_code": "WDJB-MJHT",
			"verification_uri": f.URL + "/device", "verification_uri_complete": f.URL + "/device?user_code=WDJB-MJHT",
			"expires_in": 600, "interval": 1})
	})
	mux.HandleFunc("GET /api/v1/instance", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		info := map[string]any{"name": "Katalog", "cliVersion": nil, "installScript": nil}
		if f.cliVersion != "" {
			info["cliVersion"], info["installScript"] = f.cliVersion, f.URL+"/install.sh"
		}
		writeJSON(w, 200, info)
	})
	mux.HandleFunc("GET /api/v1/workspaces", f.authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"workspaces": append([]map[string]any{}, f.workspaces...)})
	}))
	mux.HandleFunc("POST /api/v1/workspaces/{id}/regenerate", f.authed(f.regenerate))
	mux.HandleFunc("POST /oauth/token", f.token)
	mux.HandleFunc("GET /api/v1/me", f.authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"id": "0193b000-0000-7000-8000-0000000000b0", "handle": f.handle, "displayName": "Bob Example",
			"email": "bob@example.org", "emailVerified": true, "role": "user"})
	}))
	mux.HandleFunc("GET /api/v1/auth/token", f.authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"kind": "oauth", "user": map[string]string{"id": "0193b000-0000-7000-8000-0000000000b0", "handle": "bob"},
			"scopes": []string{"katalog", "git:write"}, "resource": f.URL + "/api", "clientId": "katalog-cli", "expiresAt": time.Now().Add(time.Hour).UTC()})
	}))
	mux.HandleFunc("GET /api/v1/search/katas", f.search)
	mux.HandleFunc("POST /api/v1/katas", f.authed(f.createKata))
	mux.HandleFunc("POST /api/v1/attempts", f.authed(f.startAttempt))
	mux.HandleFunc("GET /api/v1/attempts", f.authed(func(w http.ResponseWriter, _ *http.Request) {
		list := []any{}
		for _, a := range f.attempts {
			list = append(list, f.view(a, false))
		}
		writeJSON(w, 200, map[string]any{"attempts": list})
	}))
	mux.HandleFunc("GET /api/v1/attempts/{id}", f.authed(func(w http.ResponseWriter, r *http.Request) {
		if a := f.attempt(w, r.PathValue("id")); a != nil {
			writeJSON(w, 200, f.view(a, true))
		}
	}))
	mux.HandleFunc("POST /api/v1/attempts/{id}/submissions", f.authed(f.submit))
	mux.HandleFunc("POST /api/v1/submissions/{id}/reviews", f.authed(f.review))
	mux.HandleFunc("/git/", f.gitHTTP)
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

// run is git in dir; its combined output comes back in the error.
func (f *fakeAPI) run(dir string, args ...string) (string, error) {
	cmd := exec.Command(f.git, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %v: %v: %s", args, err, out)
	}
	return string(out), nil
}

func (f *fakeAPI) repo(owner, name string) string { return filepath.Join(f.root, owner, name+".git") }

func fakeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

// authed runs h under f.mu when the bearer is the current access token.
func (f *fakeAPI) authed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+f.access {
			fakeErr(w, 401, "unauthorized", "bearer token required")
			return
		}
		h(w, r)
	}
}

// token implements the refresh grant and an at once approved device_code grant, rotating both tokens.
func (f *fakeAPI) token(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.ParseForm()
	p := r.PostForm
	device := p.Get("grant_type") == "urn:ietf:params:oauth:grant-type:device_code" && p.Get("device_code") == "katalog_dc_test"
	if p.Get("client_id") != "katalog-cli" || !device && (p.Get("grant_type") != "refresh_token" || p.Get("refresh_token") != f.refreshTk) {
		writeJSON(w, 400, map[string]string{"error": "invalid_grant"})
		return
	}
	if !device {
		f.refreshes++
	}
	f.n++
	f.access, f.refreshTk = fmt.Sprintf("katalog_at_%d", f.n), fmt.Sprintf("katalog_rt_%d", f.n)
	writeJSON(w, 200, map[string]any{"access_token": f.access, "token_type": "Bearer", "expires_in": 3600,
		"refresh_token": f.refreshTk, "scope": "katalog git:write"})
}

// gitHTTP is the smart HTTP endpoint: Basic password = current access token, then git http-backend.
func (f *fakeAPI) gitHTTP(w http.ResponseWriter, r *http.Request) {
	_, pw, ok := r.BasicAuth()
	f.mu.Lock()
	ok = ok && pw == f.access
	f.mu.Unlock()
	if !ok {
		w.Header().Set("WWW-Authenticate", `Basic realm="katalog"`)
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	r.TransferEncoding = nil // net/http/cgi refuses chunked bodies (as in gitserver/smarthttp.go)
	(&cgi.Handler{Path: f.git, Root: "/git", Args: []string{"http-backend"},
		Env: []string{"GIT_PROJECT_ROOT=" + f.root, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=bob"}}).ServeHTTP(w, r)
}

func (f *fakeAPI) createKata(w http.ResponseWriter, r *http.Request) {
	var b struct{ Name, Owner string }
	if json.NewDecoder(r.Body).Decode(&b) != nil || b.Name == "" {
		fakeErr(w, 400, "invalid_request", "name required")
		return
	}
	if b.Owner == "" {
		b.Owner = "bob"
	}
	if _, err := f.run("", "init", "-q", "--bare", "-b", "main", f.repo(b.Owner, b.Name)); err != nil {
		fakeErr(w, 500, "internal", err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"owner": b.Owner, "name": b.Name, "draft": true, "cloneUrl": f.URL + "/git/" + b.Owner + "/" + b.Name + ".git"})
}

// startAttempt creates go-worker-pool-<n> for bob from the seeded kata commit.
func (f *fakeAPI) startAttempt(w http.ResponseWriter, r *http.Request) {
	var b struct{ Kata, Version string }
	if json.NewDecoder(r.Body).Decode(&b) != nil || b.Kata != "katalog/go-worker-pool" {
		fakeErr(w, 404, "not_found", "no such kata")
		return
	}
	n := len(f.attempts) + 1
	a := &fakeAttempt{id: fmt.Sprintf("0193d1aa-0000-7000-8000-%012d", n), name: fmt.Sprintf("go-worker-pool-%d", n), status: "in_progress"}
	if _, err := f.run("", "clone", "-q", "--bare", f.seed, f.repo("bob", a.name)); err != nil {
		fakeErr(w, 500, "internal", err.Error())
		return
	}
	f.attempts = append(f.attempts, a)
	writeJSON(w, 201, f.view(a, true))
}

func (f *fakeAPI) attempt(w http.ResponseWriter, id string) *fakeAttempt {
	for _, a := range f.attempts {
		if a.id == id {
			return a
		}
	}
	fakeErr(w, 404, "not_found", "no such attempt")
	return nil
}

func (f *fakeAPI) view(a *fakeAttempt, detail bool) map[string]any {
	v := map[string]any{"id": a.id, "learner": "bob", "name": a.name, "branch": "main", "version": "v1.0.0",
		"kata":     map[string]any{"owner": "katalog", "name": "go-worker-pool", "title": "Worker pool with channels"},
		"cloneUrl": f.URL + "/git/bob/" + a.name + ".git", "status": a.status, "progress": map[string]int{"met": 0, "total": 2},
		"startedAt": time.Now().UTC(), "lastActivityAt": time.Now().UTC(), "passedAt": nil, "submissionCount": len(a.subs)}
	if !detail {
		return v
	}
	v["objectives"] = []any{
		map[string]any{"id": "bounded-concurrency", "title": "At most N jobs run at the same time", "met": nil},
		map[string]any{"id": "clean-cancellation", "title": "Cancellation stops the pool without leaks", "met": nil}}
	subs := []any{}
	for i, s := range a.subs {
		subs = append(subs, map[string]any{"id": s.id, "number": i + 1, "tag": fmt.Sprintf("submission/%d", i+1),
			"commit": s.commit, "submittedAt": s.at, "reviews": append([]map[string]any{}, s.reviews...)})
	}
	v["submissions"] = subs
	return v
}

// submit checks the commit like L3: full id, known, on main; then tags it submission/<n>.
func (f *fakeAPI) submit(w http.ResponseWriter, r *http.Request) {
	a := f.attempt(w, r.PathValue("id"))
	if a == nil {
		return
	}
	var b struct{ Commit string }
	if json.NewDecoder(r.Body).Decode(&b) != nil || !fullCommitRE.MatchString(b.Commit) {
		fakeErr(w, 422, "invalid_commit", "commit must be a full object id")
		return
	}
	repo := f.repo("bob", a.name)
	if _, err := f.run(repo, "cat-file", "-e", b.Commit+"^{commit}"); err != nil {
		fakeErr(w, 422, "unknown_commit", "unknown commit")
		return
	}
	if _, err := f.run(repo, "merge-base", "--is-ancestor", b.Commit, "refs/heads/main"); err != nil {
		fakeErr(w, 422, "commit_not_on_branch", "the commit is not on main")
		return
	}
	n := len(a.subs) + 1
	if _, err := f.run(repo, "update-ref", fmt.Sprintf("refs/tags/submission/%d", n), b.Commit); err != nil {
		fakeErr(w, 500, "internal", err.Error())
		return
	}
	s := &fakeSub{id: fmt.Sprintf("0193d4aa-0000-7000-8000-%012d", len(f.attempts)*100+n), commit: b.Commit, at: time.Now().UTC()}
	a.subs, a.status = append(a.subs, s), "submitted"
	writeJSON(w, 201, map[string]any{"id": s.id, "number": n, "tag": fmt.Sprintf("submission/%d", n), "commit": s.commit, "submittedAt": s.at})
}

// review records the body and answers a deciding self-reported review.
func (f *fakeAPI) review(w http.ResponseWriter, r *http.Request) {
	var b map[string]any
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		fakeErr(w, 400, "invalid_review", "not JSON")
		return
	}
	for _, a := range f.attempts {
		for _, s := range a.subs {
			if s.id != r.PathValue("id") {
				continue
			}
			f.reviews = append(f.reviews, b)
			objs, _ := b["objectives"].([]any)
			met := 0
			for _, o := range objs {
				if m, _ := o.(map[string]any); m["met"] == true {
					met++
				}
			}
			rv := map[string]any{"id": fmt.Sprintf("0193d5aa-0000-7000-8000-%012d", len(f.reviews)), "submissionId": s.id,
				"reviewerKind": b["reviewerKind"], "reviewer": "bob", "trust": "self_reported", "verdict": b["verdict"],
				"met": met, "total": len(objs), "objectives": objs, "summary": b["summary"], "createdAt": time.Now().UTC(), "deciding": true}
			s.reviews = append(s.reviews, rv)
			a.status = map[bool]string{true: "passed", false: "needs_corrections"}[b["verdict"] == "passed"]
			writeJSON(w, 201, rv)
			return
		}
	}
	fakeErr(w, 404, "not_found", "no such submission")
}

// addWorkspace creates bob's workspace repository name from the seed and lists it with agentTitle.
func (f *fakeAPI) addWorkspace(name, agentTitle string) {
	if _, err := f.run("", "clone", "-q", "--bare", f.seed, f.repo("bob", name)); err != nil {
		f.t.Fatal(err)
	}
	f.state(func() {
		f.workspaces = append(f.workspaces, map[string]any{"id": "0193d7a2-0000-7000-8000-000000000001", "owner": "bob", "name": name,
			"cloneUrl": f.URL + "/git/bob/" + name + ".git", "generatedCommit": "0123456789abcdef0123456789abcdef01234567",
			"generatedAt": "2026-12-03T10:14:05Z", "outdated": true,
			"persona": map[string]string{"owner": "katalog", "name": "mentor", "title": "Mentor"},
			"agent":   map[string]string{"owner": "katalog", "name": "claude-code", "title": agentTitle}})
	})
}

// regenerate records the body and answers the stored workspace: changed (outdated cleared, new
// commit) the first time, unchanged afterwards. Called under the lock (authed).
func (f *fakeAPI) regenerate(w http.ResponseWriter, r *http.Request) {
	var body json.RawMessage
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.regens = append(f.regens, string(body))
	for _, ws := range f.workspaces {
		if ws["id"] != r.PathValue("id") {
			continue
		}
		changed := ws["outdated"] == true
		if changed {
			ws["outdated"], ws["generatedCommit"] = false, "8b2e07d0000000000000000000000000000000ff"
		}
		out := map[string]any{"changed": changed}
		for k, v := range ws {
			out[k] = v
		}
		writeJSON(w, 200, out)
		return
	}
	fakeErr(w, 404, "not_found", "no such workspace")
}

// state reads f under the lock (the race detector sees no ordering through the HTTP socket).
func (f *fakeAPI) state(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// search answers a catalogue of 61 katas, 20 per page; offset 480 is the 500 cap (total 700, no
// nextOffset); offset 200 and up is past the end.
func (f *fakeAPI) search(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.searchQuery = r.URL.Query()
	f.mu.Unlock()
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	total := 61
	if offset == 480 {
		total = 700
	}
	n := max(0, min(20, total-offset))
	if offset >= 200 && total == 61 {
		n = 0
	}
	results := []any{}
	for i := 0; i < n; i++ {
		name := "go-worker-pool"
		if offset+i > 0 {
			name = fmt.Sprintf("kata-%d", offset+i+1)
		}
		results = append(results, map[string]any{"kata": map[string]any{
			"owner": "katalog", "name": name, "title": "Worker pool with channels", "difficulty": "intermediate",
			"estimatedMinutes": 45, "latestVersion": map[string]string{"version": "v1.0.0"}}})
	}
	var next any
	if offset+n < total && offset+n <= 500 && n > 0 && offset != 480 {
		next = offset + n
	}
	writeJSON(w, 200, map[string]any{"semantic": "off", "results": results, "total": total, "nextOffset": next})
}
