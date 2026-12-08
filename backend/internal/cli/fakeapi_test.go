package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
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
	kataReqs    []string         // "PATCH smoke/x {...}" and "DELETE smoke/x" as received
	published   map[string]bool  // "<owner>/<name>" of katas DELETE refuses with kata_published
	wsReqs      []string         // "POST {...}", "PATCH <id> {...}" and "DELETE <id>" on /api/v1/workspaces, as received
	attemptReqs []string         // "DELETE <id>", "PUT <id>/abandoned" and "DELETE <id>/abandoned", as received

	// Platform reviews (review-delivery): POST and GET /api/v1/submissions/{id}/ai-review answer
	// aiStates one by one (the last one repeats; none at all: state none, mode off).
	aiStates     []map[string]any
	aiPostStatus int           // status of a successful POST (default 202)
	aiPostErr    []any         // {status, code, message}: POST is refused with it
	aiGetFail    bool          // GET answers 500
	aiSleep      time.Duration // a pending state is answered after min(wait, aiSleep), honouring wait
	aiReqs       []string      // "POST <id>" and "GET <id> wait=<n>", as received

	// Kata checks (kata-checks): POST …/checks and GET …/checks/{id} answer checkStates (CheckViews)
	// one by one, wrapped in the check state (the last one repeats); GET …/checks answers checkList.
	checkStates     []map[string]any
	checkPostStatus int            // status of a successful POST (default 202)
	checkPostErr    []any          // {status, code, message}: POST is refused with it
	checkGetErr     []any          // {status, code, message}: both GETs are refused with it
	checkList       map[string]any // GET …/checks answer
	checkOff        bool           // kataChecks off, disclosure null
	checkSleep      time.Duration  // a pending check is answered after min(wait, checkSleep)
	checkReqs       []string       // "POST o/n", "GET o/n/<id> wait=<n>", "GET o/n ?<query>", "GET o/n versions", as received
	// GET …/versions answers versionLists one by one (the last one repeats; none: no versions).
	versionLists [][]map[string]any

	// Local layout (local-layout): attempts report their kata unavailable while kataPrivate is
	// set; gitReqs are the paths of /git/ requests, as received.
	kataPrivate bool
	gitReqs     []string
	public      string // the instance URL in clone URLs when it differs from the server's (bridged tests)

	// Kata quizzes (questionnaires-in-git): GET …/versions/{version} answers quizzes[version] (none:
	// []); POST /api/v1/questionnaires stores what qCreate makes of the body (default: open), GET
	// …/{id} and …/result answer the stored object; qPosted are the bodies as received.
	quizzes map[string][]map[string]any
	qs      map[string]map[string]any
	qCreate func(body map[string]any) map[string]any
	qPosted []map[string]any
	qn      int

	// Workspace links (page-breadcrumbs): every workspace is refused with unknown_workspace while
	// wsUnknown is set; wsLinks are the PUT …/workspace requests as "<id> <workspace>".
	wsUnknown bool
	wsLinks   []string
}

type fakeAttempt struct {
	id, name, status string
	kataOwner, kata  string // the attempted kata
	version          string
	passedTrust      string // "" is null
	subs             []*fakeSub
	abandoned        bool   // abandonedAt set; GET /api/v1/attempts leaves it out unless abandoned=include|only
	workspace        string // "" is null
}

type fakeSub struct {
	id, commit string
	at         time.Time
	reviews    []map[string]any
	aiReview   map[string]any // submissions[].aiReview; nil is null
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
	mux.HandleFunc("POST /api/v1/workspaces", f.authed(f.createWorkspace))
	mux.HandleFunc("GET /api/v1/personas", f.authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"personas": []map[string]string{
			{"owner": "katalog", "name": "beginner-coach", "title": "Beginner coach"},
			{"owner": "katalog", "name": "senior-reviewer", "title": "Senior reviewer"},
			{"owner": "katalog", "name": "socratic-questioner", "title": "Socratic questioner"}}})
	}))
	mux.HandleFunc("PATCH /api/v1/workspaces/{id}", f.authed(f.patchWorkspace))
	mux.HandleFunc("DELETE /api/v1/workspaces/{id}", f.authed(f.deleteWorkspace))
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
	mux.HandleFunc("PATCH /api/v1/katas/{owner}/{name}", f.authed(f.renameKata))
	mux.HandleFunc("DELETE /api/v1/katas/{owner}/{name}", f.authed(f.deleteKata))
	star := func(w http.ResponseWriter, r *http.Request) {
		f.kataReqs = append(f.kataReqs, r.Method+" star "+r.PathValue("owner")+"/"+r.PathValue("name"))
		if r.PathValue("name") == "nope" {
			fakeErr(w, 404, "not_found", "no such kata")
			return
		}
		put := r.Method == http.MethodPut
		n := 12
		if put {
			n = 13
		}
		writeJSON(w, 200, map[string]any{"stars": n, "starred": put})
	}
	mux.HandleFunc("PUT /api/v1/katas/{owner}/{name}/star", f.authed(star))
	mux.HandleFunc("DELETE /api/v1/katas/{owner}/{name}/star", f.authed(star))
	mux.HandleFunc("POST /api/v1/attempts", f.authed(f.startAttempt))
	mux.HandleFunc("GET /api/v1/attempts", f.authed(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("limit") || r.URL.Query().Has("offset") { // the CLI lists every attempt
			f.t.Errorf("GET /api/v1/attempts with paging: %s", r.URL.RawQuery)
		}
		list := []any{}
		for _, a := range f.attempts {
			switch r.URL.Query().Get("abandoned") {
			case "include":
			case "only":
				if !a.abandoned {
					continue
				}
			default:
				if a.abandoned {
					continue
				}
			}
			list = append(list, f.view(a, false))
		}
		writeJSON(w, 200, map[string]any{"attempts": list})
	}))
	mux.HandleFunc("GET /api/v1/attempts/{id}", f.authed(func(w http.ResponseWriter, r *http.Request) {
		if a := f.attempt(w, r.PathValue("id")); a != nil {
			writeJSON(w, 200, f.view(a, true))
		}
	}))
	mux.HandleFunc("DELETE /api/v1/attempts/{id}", f.authed(func(w http.ResponseWriter, r *http.Request) {
		f.attemptReqs = append(f.attemptReqs, "DELETE "+r.PathValue("id"))
		a := f.attempt(w, r.PathValue("id"))
		if a == nil {
			return
		}
		if len(a.subs) > 0 {
			fakeErr(w, 409, "attempt_submitted", "the attempt has submissions and cannot be deleted")
			return
		}
		f.attempts = slices.DeleteFunc(f.attempts, func(x *fakeAttempt) bool { return x == a })
		w.WriteHeader(http.StatusNoContent)
	}))
	abandon := func(w http.ResponseWriter, r *http.Request) {
		f.attemptReqs = append(f.attemptReqs, r.Method+" "+r.PathValue("id")+"/abandoned")
		if a := f.attempt(w, r.PathValue("id")); a != nil {
			a.abandoned = r.Method == http.MethodPut
			writeJSON(w, 200, f.view(a, true))
		}
	}
	mux.HandleFunc("PUT /api/v1/attempts/{id}/abandoned", f.authed(abandon))
	mux.HandleFunc("DELETE /api/v1/attempts/{id}/abandoned", f.authed(abandon))
	mux.HandleFunc("PUT /api/v1/attempts/{id}/workspace", f.authed(func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Workspace string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.wsLinks = append(f.wsLinks, r.PathValue("id")+" "+b.Workspace)
		if f.wsUnknown {
			fakeErr(w, 400, "unknown_workspace", "workspace: no such workspace of yours")
			return
		}
		if a := f.attempt(w, r.PathValue("id")); a != nil {
			a.workspace = b.Workspace
			writeJSON(w, 200, f.view(a, true))
		}
	}))
	mux.HandleFunc("POST /api/v1/attempts/{id}/submissions", f.authed(f.submit))
	mux.HandleFunc("POST /api/v1/submissions/{id}/reviews", f.authed(f.review))
	mux.HandleFunc("POST /api/v1/submissions/{id}/ai-review", f.authed(f.requestAIReview))
	mux.HandleFunc("GET /api/v1/submissions/{id}/ai-review", f.aiReviewState) // locks itself: it may sleep
	mux.HandleFunc("POST /api/v1/katas/{owner}/{name}/checks", f.authed(f.postKataCheck))
	mux.HandleFunc("GET /api/v1/katas/{owner}/{name}/checks", f.authed(f.listKataChecks))
	mux.HandleFunc("GET /api/v1/katas/{owner}/{name}/checks/{id}", f.getKataCheck) // locks itself: it may sleep
	mux.HandleFunc("GET /api/v1/katas/{owner}/{name}/versions", f.authed(f.listKataVersions))
	mux.HandleFunc("GET /api/v1/katas/{owner}/{name}/versions/{version}", f.authed(func(w http.ResponseWriter, r *http.Request) {
		qs := f.quizzes[r.PathValue("version")]
		if qs == nil {
			qs = []map[string]any{}
		}
		writeJSON(w, 200, map[string]any{"version": r.PathValue("version"), "quizzes": qs})
	}))
	mux.HandleFunc("POST /api/v1/questionnaires", f.authed(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.qPosted = append(f.qPosted, b)
		f.qn++
		q := map[string]any{"id": fmt.Sprintf("9a3f0c1e-0000-7000-8000-%012d", f.qn), "status": "open", "title": b["title"],
			"questions": b["questions"], "createdAt": time.Now().UTC(), "expiresAt": time.Now().Add(time.Hour).UTC(),
			"attempt": b["attempt"], "quiz": b["quiz"], "client": "Claude Code", "kata": nil}
		if f.qCreate != nil {
			for k, v := range f.qCreate(b) {
				q[k] = v
			}
		}
		q["url"] = f.URL + "/q/" + q["id"].(string)
		if f.qs == nil {
			f.qs = map[string]map[string]any{}
		}
		f.qs[q["id"].(string)] = q
		writeJSON(w, 201, q)
	}))
	mux.HandleFunc("GET /api/v1/questionnaires/{id}", f.authed(func(w http.ResponseWriter, r *http.Request) {
		q, ok := f.qs[r.PathValue("id")]
		if !ok {
			fakeErr(w, 404, "not_found", "not found")
			return
		}
		writeJSON(w, 200, q)
	}))
	mux.HandleFunc("GET /api/v1/questionnaires/{id}/result", f.authed(func(w http.ResponseWriter, r *http.Request) {
		q, ok := f.qs[r.PathValue("id")]
		if !ok {
			fakeErr(w, 404, "not_found", "not found")
			return
		}
		res := map[string]any{"id": q["id"], "status": q["status"]}
		for _, k := range []string{"answers", "submittedAt", "expiresAt", "endedAt"} {
			if v, ok := q[k]; ok {
				res[k] = v
			}
		}
		writeJSON(w, 200, res)
	}))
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

// pub is the instance's public URL: f.public, else the server's own.
func (f *fakeAPI) pub() string {
	if f.public != "" {
		return f.public
	}
	return f.URL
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
	if ok {
		f.gitReqs = append(f.gitReqs, r.URL.Path)
	}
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
	writeJSON(w, 201, map[string]any{"owner": b.Owner, "name": b.Name, "draft": true, "cloneUrl": f.pub() + "/git/" + b.Owner + "/" + b.Name + ".git"})
}

// renameKata moves the bare repository like PATCH {"name"}: 404 unknown, 409 repository_exists.
func (f *fakeAPI) renameKata(w http.ResponseWriter, r *http.Request) {
	owner, name := r.PathValue("owner"), r.PathValue("name")
	body, _ := io.ReadAll(r.Body)
	f.kataReqs = append(f.kataReqs, "PATCH "+owner+"/"+name+" "+string(body))
	var b struct{ Name string }
	if json.Unmarshal(body, &b) != nil || b.Name == "" {
		fakeErr(w, 400, "bad_request", "name required")
		return
	}
	if !exists(f.repo(owner, name)) {
		fakeErr(w, 404, "not_found", "no such kata")
		return
	}
	if exists(f.repo(owner, b.Name)) {
		fakeErr(w, 409, "repository_exists", "a repository with this name exists")
		return
	}
	if err := os.Rename(f.repo(owner, name), f.repo(owner, b.Name)); err != nil {
		fakeErr(w, 500, "internal", err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"owner": owner, "name": b.Name, "draft": true, "visibility": "private",
		"cloneUrl": f.pub() + "/git/" + owner + "/" + b.Name + ".git", "shortId": "k7Qx2m", "shortUrl": f.URL + "/k/k7Qx2m"})
}

// deleteKata removes a draft's bare repository: 204, 404 unknown, 409 kata_published.
func (f *fakeAPI) deleteKata(w http.ResponseWriter, r *http.Request) {
	ref := r.PathValue("owner") + "/" + r.PathValue("name")
	f.kataReqs = append(f.kataReqs, "DELETE "+ref)
	repo := f.repo(r.PathValue("owner"), r.PathValue("name"))
	switch {
	case !exists(repo):
		fakeErr(w, 404, "not_found", "no such kata")
	case f.published[ref]:
		fakeErr(w, 409, "kata_published", "published katas cannot be deleted")
	default:
		if err := os.RemoveAll(repo); err != nil {
			fakeErr(w, 500, "internal", err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// startAttempt creates <kata>-<n> for bob from the seeded kata commit: katalog/go-worker-pool, or
// any kata of bob's whose repository exists.
func (f *fakeAPI) startAttempt(w http.ResponseWriter, r *http.Request) {
	var b struct{ Kata, Version, Workspace string }
	_ = json.NewDecoder(r.Body).Decode(&b)
	if b.Workspace != "" && f.wsUnknown {
		fakeErr(w, 400, "unknown_workspace", "workspace: no such workspace of yours")
		return
	}
	ko, kn, _ := strings.Cut(b.Kata, "/")
	if b.Kata != "katalog/go-worker-pool" && (ko != "bob" || !exists(f.repo(ko, kn))) {
		fakeErr(w, 404, "not_found", "no such kata")
		return
	}
	if b.Version == "" {
		b.Version = "v1.0.0"
	}
	n := len(f.attempts) + 1
	a := &fakeAttempt{id: fmt.Sprintf("0193d1aa-0000-7000-8000-%012d", n), name: fmt.Sprintf("%s-%d", kn, n), status: "in_progress",
		kataOwner: ko, kata: kn, version: b.Version, workspace: b.Workspace}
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
	if a.kataOwner == "" { // attempts tests build by hand
		a.kataOwner, a.kata, a.version = "katalog", "go-worker-pool", "v1.0.0"
	}
	v := map[string]any{"id": a.id, "learner": "bob", "name": a.name, "branch": "main", "version": a.version,
		"kata":     map[string]any{"owner": a.kataOwner, "name": a.kata, "title": "Worker pool with channels", "available": !f.kataPrivate},
		"cloneUrl": f.pub() + "/git/bob/" + a.name + ".git", "status": a.status, "progress": map[string]int{"met": 0, "total": 2},
		"startedAt": time.Now().UTC(), "lastActivityAt": time.Now().UTC(), "passedAt": nil, "submissionCount": len(a.subs), "passedTrust": nil, "abandonedAt": nil}
	if a.abandoned {
		v["abandonedAt"] = time.Now().UTC()
	}
	v["workspace"] = nil
	if a.workspace != "" {
		v["workspace"] = a.workspace
	}
	if a.passedTrust != "" {
		v["passedTrust"] = a.passedTrust
	}
	if !detail {
		return v
	}
	v["objectives"] = []any{
		map[string]any{"id": "bounded-concurrency", "title": "At most N jobs run at the same time", "met": nil},
		map[string]any{"id": "clean-cancellation", "title": "Cancellation stops the pool without leaks", "met": nil}}
	subs := []any{}
	for i, s := range a.subs {
		subs = append(subs, map[string]any{"id": s.id, "number": i + 1, "tag": fmt.Sprintf("submission/%d", i+1),
			"commit": s.commit, "submittedAt": s.at, "reviews": append([]map[string]any{}, s.reviews...), "aiReview": s.aiReview})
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

// addKata creates the published kata katalog/go-worker-pool: v1.0.0 (the seed), v1.2.0 a commit
// later, and what a reference must never fetch: an unpublished commit on main and a held tag.
func (f *fakeAPI) addKata() {
	work := f.t.TempDir()
	for _, args := range [][]string{{"clone", "-q", f.seed, work}, {"-C", work, "tag", "v1.0.0"}} {
		if _, err := f.run("", args...); err != nil {
			f.t.Fatal(err)
		}
	}
	commit := func(file, msg string) {
		if err := os.WriteFile(filepath.Join(work, file), []byte(msg+"\n"), 0o644); err != nil {
			f.t.Fatal(err)
		}
		for _, args := range [][]string{{"add", "."}, {"commit", "-q", "-m", msg}} {
			if _, err := f.run(work, args...); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	commit("pool.go", "v1.2.0")
	if _, err := f.run(work, "tag", "v1.2.0"); err != nil {
		f.t.Fatal(err)
	}
	commit("draft.go", "unpublished")
	if _, err := f.run(work, "tag", "v2.0.0-held"); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.run("", "clone", "-q", "--bare", work, f.repo("katalog", "go-worker-pool")); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.run(f.repo("katalog", "go-worker-pool"), "fetch", "-q", "--tags", work); err != nil {
		f.t.Fatal(err)
	}
}

// addWorkspace creates bob's workspace repository name from the seed and lists it with agentTitle.
func (f *fakeAPI) addWorkspace(name, agentTitle string) {
	f.addWorkspaceFor(name, "claude-code", agentTitle)
}

// addWorkspaceFor is addWorkspace for the agent katalog/<agent>. Ids count up from …0001.
func (f *fakeAPI) addWorkspaceFor(name, agent, agentTitle string) {
	if _, err := f.run("", "clone", "-q", "--bare", f.seed, f.repo("bob", name)); err != nil {
		f.t.Fatal(err)
	}
	f.state(func() {
		f.workspaces = append(f.workspaces, map[string]any{"id": fmt.Sprintf("0193d7a2-0000-7000-8000-%012d", len(f.workspaces)+1), "owner": "bob", "name": name,
			"cloneUrl": f.pub() + "/git/bob/" + name + ".git", "generatedCommit": "0123456789abcdef0123456789abcdef01234567",
			"generatedAt": "2026-12-03T10:14:05Z", "outdated": true,
			"persona": map[string]string{"owner": "katalog", "name": "mentor", "title": "Mentor"},
			"agent":   map[string]string{"owner": "katalog", "name": agent, "title": agentTitle}})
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

// createWorkspace records the body and answers a new workspace of bob. Called under the lock.
func (f *fakeAPI) createWorkspace(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	b, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(b, &body)
	f.wsReqs = append(f.wsReqs, "POST "+string(b))
	if !exists(f.repo("bob", body["name"])) { // generated at once: the seed
		if _, err := f.run("", "clone", "-q", "--bare", f.seed, f.repo("bob", body["name"])); err != nil {
			f.t.Error(err)
		}
	}
	agent := strings.TrimPrefix(body["agent"], "katalog/")
	ws := map[string]any{"id": "0193d7a2-0000-7000-8000-0000000000c1", "owner": "bob", "name": body["name"], "objective": body["objective"],
		"cloneUrl": f.pub() + "/git/bob/" + body["name"] + ".git", "outdated": false, "generatedCommit": "0123456789abcdef0123456789abcdef01234567",
		"persona": map[string]string{"owner": "katalog", "name": body["persona"], "title": "Persona"},
		"agent":   map[string]string{"owner": "katalog", "name": agent, "title": "Agent"}}
	if h, ok := harnessFor(agent); ok {
		ws["agent"] = map[string]string{"owner": "katalog", "name": agent, "title": h.title}
	}
	f.workspaces = append(f.workspaces, ws)
	writeJSON(w, 201, ws)
}

// patchWorkspace records the body and sets the objective, marking the workspace outdated. Called
// under the lock.
func (f *fakeAPI) patchWorkspace(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.wsReqs = append(f.wsReqs, "PATCH "+r.PathValue("id")+" "+string(b))
	var body struct{ Objective string }
	_ = json.Unmarshal(b, &body)
	for _, ws := range f.workspaces {
		if ws["id"] == r.PathValue("id") {
			ws["objective"], ws["outdated"] = body.Objective, true
			writeJSON(w, 200, ws)
			return
		}
	}
	fakeErr(w, 404, "not_found", "no such workspace")
}

// deleteWorkspace records the request and drops the workspace. Called under the lock.
func (f *fakeAPI) deleteWorkspace(w http.ResponseWriter, r *http.Request) {
	f.wsReqs = append(f.wsReqs, "DELETE "+r.PathValue("id"))
	for i, ws := range f.workspaces {
		if ws["id"] == r.PathValue("id") {
			f.workspaces = append(f.workspaces[:i], f.workspaces[i+1:]...)
			w.WriteHeader(http.StatusNoContent)
			return
		}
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

// nextAIState takes the next scripted platform review state for submission id. Called under the lock.
func (f *fakeAPI) nextAIState(id string) map[string]any {
	st := map[string]any{"state": "none", "job": nil, "review": nil, "error": nil, "mode": "off", "disclosure": nil, "canRequest": false, "quota": nil}
	if len(f.aiStates) > 0 {
		st = f.aiStates[0]
		if len(f.aiStates) > 1 {
			f.aiStates = f.aiStates[1:]
		}
	}
	sub := map[string]any{"id": id, "number": 0, "attemptId": ""}
	for _, a := range f.attempts {
		for i, s := range a.subs {
			if s.id == id {
				sub["number"], sub["attemptId"] = i+1, a.id
			}
		}
	}
	out := map[string]any{"submission": sub}
	for k, v := range st {
		out[k] = v
	}
	return out
}

// requestAIReview is POST /api/v1/submissions/{id}/ai-review: refused with aiPostErr, else the
// next state with aiPostStatus. Called under the lock.
func (f *fakeAPI) requestAIReview(w http.ResponseWriter, r *http.Request) {
	f.aiReqs = append(f.aiReqs, "POST "+r.PathValue("id"))
	if b, _ := io.ReadAll(r.Body); len(b) > 0 {
		fakeErr(w, 400, "bad_request", "the request takes no body, or {}")
		return
	}
	if f.aiPostErr != nil {
		fakeErr(w, f.aiPostErr[0].(int), f.aiPostErr[1].(string), f.aiPostErr[2].(string))
		return
	}
	status := f.aiPostStatus
	if status == 0 {
		status = 202
	}
	writeJSON(w, status, f.nextAIState(r.PathValue("id")))
}

// aiReviewState is GET /api/v1/submissions/{id}/ai-review?wait=0..110 with the next state; a
// pending one is held for min(wait, aiSleep), without the lock.
func (f *fakeAPI) aiReviewState(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if r.Header.Get("Authorization") != "Bearer "+f.access {
		f.mu.Unlock()
		fakeErr(w, 401, "unauthorized", "bearer token required")
		return
	}
	wait, err := strconv.Atoi(r.URL.Query().Get("wait"))
	if r.URL.Query().Get("wait") == "" {
		wait, err = 0, nil
	}
	f.aiReqs = append(f.aiReqs, fmt.Sprintf("GET %s wait=%s", r.PathValue("id"), r.URL.Query().Get("wait")))
	if err != nil || wait < 0 || wait > 110 {
		f.mu.Unlock()
		fakeErr(w, 400, "bad_request", "wait must be 0 to 110 seconds")
		return
	}
	if f.aiGetFail {
		f.mu.Unlock()
		fakeErr(w, 500, "internal", "boom")
		return
	}
	st := f.nextAIState(r.PathValue("id"))
	sleep := min(time.Duration(wait)*time.Second, f.aiSleep)
	f.mu.Unlock()
	if s, _ := st["state"].(string); (s == "queued" || s == "running") && sleep > 0 {
		time.Sleep(sleep)
	}
	writeJSON(w, 200, st)
}

// fakeDisclosure is the disclosure line of the fake's kata check states.
const fakeDisclosure = "Kata checks send this kata's text and files, private katas included, to an AI provider (anthropic/claude-haiku-5.5 via OpenRouter). Details: https://www.katalog.acmealias.org/legal/ai"

// nextCheckState takes the next scripted CheckView and wraps it in the check state. Called under the lock.
func (f *fakeAPI) nextCheckState() map[string]any {
	ch := map[string]any{}
	if len(f.checkStates) > 0 {
		ch = f.checkStates[0]
		if len(f.checkStates) > 1 {
			f.checkStates = f.checkStates[1:]
		}
	}
	st := map[string]any{"check": ch, "kataChecks": "on", "disclosure": fakeDisclosure, "quota": map[string]any{"perDay": 10, "usedToday": 4}}
	if f.checkOff {
		st["kataChecks"], st["disclosure"] = "off", nil
	}
	return st
}

// postKataCheck is POST /api/v1/katas/{owner}/{name}/checks: refused with checkPostErr, else the
// next state with checkPostStatus. Called under the lock.
func (f *fakeAPI) postKataCheck(w http.ResponseWriter, r *http.Request) {
	f.checkReqs = append(f.checkReqs, "POST "+r.PathValue("owner")+"/"+r.PathValue("name"))
	if b, _ := io.ReadAll(r.Body); len(b) > 0 && string(b) != "{}" {
		fakeErr(w, 400, "bad_request", "the request takes no body, or {}")
		return
	}
	if f.checkPostErr != nil {
		fakeErr(w, f.checkPostErr[0].(int), f.checkPostErr[1].(string), f.checkPostErr[2].(string))
		return
	}
	status := f.checkPostStatus
	if status == 0 {
		status = 202
	}
	writeJSON(w, status, f.nextCheckState())
}

// listKataChecks is GET /api/v1/katas/{owner}/{name}/checks. Called under the lock.
func (f *fakeAPI) listKataChecks(w http.ResponseWriter, r *http.Request) {
	f.checkReqs = append(f.checkReqs, "GET "+r.PathValue("owner")+"/"+r.PathValue("name")+" ?"+r.URL.RawQuery)
	if f.checkGetErr != nil {
		fakeErr(w, f.checkGetErr[0].(int), f.checkGetErr[1].(string), f.checkGetErr[2].(string))
		return
	}
	list := f.checkList
	if list == nil {
		list = map[string]any{"checks": []any{}, "total": 0, "nextOffset": nil, "kataChecks": "on", "disclosure": fakeDisclosure, "quota": nil}
	}
	writeJSON(w, 200, list)
}

// getKataCheck is GET /api/v1/katas/{owner}/{name}/checks/{id}?wait=0..110 with the next state; a
// pending one is held for min(wait, checkSleep), without the lock.
func (f *fakeAPI) getKataCheck(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if r.Header.Get("Authorization") != "Bearer "+f.access {
		f.mu.Unlock()
		fakeErr(w, 401, "unauthorized", "bearer token required")
		return
	}
	q := r.URL.Query().Get("wait")
	wait, err := strconv.Atoi(q)
	if q == "" {
		wait, err = 0, nil
	}
	f.checkReqs = append(f.checkReqs, fmt.Sprintf("GET %s/%s/%s wait=%s", r.PathValue("owner"), r.PathValue("name"), r.PathValue("id"), q))
	if err != nil || wait < 0 || wait > 110 {
		f.mu.Unlock()
		fakeErr(w, 400, "bad_request", "wait must be 0 to 110 seconds")
		return
	}
	if f.checkGetErr != nil {
		e := f.checkGetErr
		f.mu.Unlock()
		fakeErr(w, e[0].(int), e[1].(string), e[2].(string))
		return
	}
	st := f.nextCheckState()
	sleep := min(time.Duration(wait)*time.Second, f.checkSleep)
	f.mu.Unlock()
	if ch, _ := st["check"].(map[string]any); (ch["state"] == "queued" || ch["state"] == "running") && sleep > 0 {
		time.Sleep(sleep)
	}
	writeJSON(w, 200, st)
}

// listKataVersions is GET /api/v1/katas/{owner}/{name}/versions as a writer sees it. Called under the lock.
func (f *fakeAPI) listKataVersions(w http.ResponseWriter, r *http.Request) {
	f.checkReqs = append(f.checkReqs, "GET "+r.PathValue("owner")+"/"+r.PathValue("name")+" versions")
	list := []map[string]any{}
	if len(f.versionLists) > 0 {
		list = f.versionLists[0]
		if len(f.versionLists) > 1 {
			f.versionLists = f.versionLists[1:]
		}
	}
	writeJSON(w, 200, map[string]any{"versions": list})
}
