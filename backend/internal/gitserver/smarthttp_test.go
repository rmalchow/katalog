package gitserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseRoute(t *testing.T) {
	t.Parallel()
	type want struct {
		ok    bool
		write bool
	}
	cases := []struct {
		method, path, service string
		want
	}{
		{"GET", "/git/alice/go-worker-pool.git/info/refs", "git-upload-pack", want{true, false}},
		{"GET", "/git/alice/go-worker-pool/info/refs", "git-upload-pack", want{true, false}},
		{"GET", "/git/alice/go-worker-pool.git/info/refs", "git-receive-pack", want{true, true}},
		{"GET", "/git/katalog/claude-code/info/refs", "git-receive-pack", want{true, true}},
		{"POST", "/git/alice/go-worker-pool.git/git-upload-pack", "", want{true, false}},
		{"POST", "/git/alice/go-worker-pool/git-upload-pack", "", want{true, false}},
		{"POST", "/git/alice/go-worker-pool.git/git-receive-pack", "", want{true, true}},
		{"POST", "/git/alice/go-worker-pool/git-receive-pack", "", want{true, true}},

		{"HEAD", "/git/alice/go-worker-pool.git/info/refs", "git-upload-pack", want{}},
		{"GET", "/git/alice/go-worker-pool.git/HEAD", "", want{}},
		{"GET", "/git/alice/go-worker-pool.git/objects/info/packs", "", want{}},
		{"GET", "/git/alice/go-worker-pool.git/info/refs", "", want{}},
		{"GET", "/git/alice/go-worker-pool.git/info/refs", "git-upload-archive", want{}},
		{"GET", "/git/alice/go-worker-pool.git/git-upload-pack", "", want{}},
		{"POST", "/git/alice/go-worker-pool.git/info/refs", "git-upload-pack", want{}},
		{"GET", "/git/alice/../bob/x.git/info/refs", "git-upload-pack", want{}},
		{"GET", "/git/../go-worker-pool.git/info/refs", "git-upload-pack", want{}},
		{"GET", "/git/Alice/go-worker-pool.git/info/refs", "git-upload-pack", want{}},
		{"GET", "/git/alice/.git/info/refs", "git-upload-pack", want{}},
		{"GET", "/git/alice//info/refs", "git-upload-pack", want{}},
		{"GET", "/git/alice/go-worker-pool.git.git/info/refs", "git-upload-pack", want{}},
		{"GET", "/git/a/go-worker-pool.git/info/refs", "git-upload-pack", want{}},
		{"GET", "/git/alice/go--pool.git/info/refs", "git-upload-pack", want{}},
		{"POST", "/git/alice/go-worker-pool.git/git-receive-pack/x", "", want{}},
		{"POST", "/git/alice/git-receive-pack", "", want{}},
	}
	for _, c := range cases {
		rt, ok := parseRoute(c.method, c.path, c.service)
		if ok != c.ok || rt.write != c.write {
			t.Errorf("%s %s ?service=%s: ok=%v write=%v, want %+v", c.method, c.path, c.service, ok, rt.write, c.want)
		}
		if ok && (rt.owner == "" || rt.name != map[bool]string{true: "claude-code", false: "go-worker-pool"}[rt.owner == "katalog"]) {
			t.Errorf("%s: parsed %+v", c.path, rt)
		}
	}
}

// The server under test has no api: a 404 proves no api call was made, a 401 comes before one.
func TestGitHandlerBeforeAPI(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	serve := func(method, target, auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		if auth != "" {
			req.SetBasicAuth("x", auth)
		}
		w := httptest.NewRecorder()
		s.Mux().ServeHTTP(w, req)
		return w
	}
	if w := serve("GET", "/git/alice/x.git/objects/info/packs", "tok"); w.Code != http.StatusNotFound {
		t.Fatalf("unmatched: %d", w.Code)
	}
	w := serve("GET", "/git/alice/x.git/info/refs?service=git-upload-pack", "")
	if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") != `Basic realm="Katalog"` ||
		w.Body.String() != msgAuthRequired+"\n" {
		t.Fatalf("no auth: %d %q %q", w.Code, w.Header(), w.Body)
	}
	if w := serve("GET", "/git/alice/x.git/info/refs?service=git-upload-pack", "tok"); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("api down: %d", w.Code)
	}
}
