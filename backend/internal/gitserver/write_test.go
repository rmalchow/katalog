package gitserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func post(s *Server, path, secret string, body any) (int, map[string]any) {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/repos/"+path, strings.NewReader(string(b)))
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	w := httptest.NewRecorder()
	s.Mux().ServeHTTP(w, req)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func errCode(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

// writeFixture: source repo with C1 <- C2 <- C3 on main and tag t on C2; a fresh empty target.
func writeFixture(t *testing.T) (s *Server, src, dst string, c [3]string, srcDir, dstDir string) {
	s = newTestServer(t)
	src, dst = uuid.NewString(), uuid.NewString()
	for _, id := range []string{src, dst} {
		if w := put(s, id, testSecret); w.Code != 201 {
			t.Fatal(w.Code)
		}
	}
	srcDir, dstDir = s.repoPath(uuid.MustParse(src)), s.repoPath(uuid.MustParse(dst))
	tree := gitIn(t, srcDir, "", nil, "mktree")
	prev := ""
	for i := range c {
		args := []string{"commit-tree", "-m", string(rune('1' + i)), tree}
		if prev != "" {
			args = append(args, "-p", prev)
		}
		c[i] = gitIn(t, srcDir, "", nil, args...)
		prev = c[i]
	}
	gitIn(t, srcDir, "", nil, "update-ref", "refs/heads/main", c[2])
	gitIn(t, srcDir, "", nil, "update-ref", "refs/tags/t", c[1])
	return
}

func TestFetchEndpoint(t *testing.T) {
	t.Parallel()
	s, src, dst, c, srcDir, dstDir := writeFixture(t)
	body := map[string]any{"source": src, "object": c[1], "ref": "refs/heads/main"}
	code, out := post(s, dst+"/fetch", testSecret, body)
	if code != 201 || out["created"] != true {
		t.Fatal(code, out)
	}
	if got := gitIn(t, dstDir, "", nil, "rev-parse", "refs/heads/main"); got != c[1] {
		t.Fatal(got)
	}
	gitIn(t, dstDir, "", nil, "cat-file", "-e", c[0])
	if _, err := s.gitIn(t.Context(), dstDir, "", "cat-file", "-e", c[2]); err == nil {
		t.Fatal("C3 present")
	}
	if gitIn(t, dstDir, "", nil, "for-each-ref", "refs/tags") != "" {
		t.Fatal("tag fetched")
	}
	if code, out = post(s, dst+"/fetch", testSecret, body); code != 200 || out["created"] != false {
		t.Fatal(code, out)
	}
	body["object"] = c[0]
	if code, out = post(s, dst+"/fetch", testSecret, body); code != 409 || errCode(out) != "ref_exists" {
		t.Fatal(code, out)
	}
	tree := gitIn(t, srcDir, "", nil, "rev-parse", c[0]+"^{tree}")
	for name, tc := range map[string]struct {
		path string
		b    map[string]any
		want int
	}{
		"unknown source": {dst + "/fetch", map[string]any{"source": uuid.NewString(), "object": c[0], "ref": "refs/heads/x"}, 404},
		"unknown target": {uuid.NewString() + "/fetch", map[string]any{"source": src, "object": c[0], "ref": "refs/heads/x"}, 404},
		"tree":           {dst + "/fetch", map[string]any{"source": src, "object": tree, "ref": "refs/heads/x"}, 422},
		"short object":   {dst + "/fetch", map[string]any{"source": src, "object": c[0][:10], "ref": "refs/heads/x"}, 400},
		"bad ref":        {dst + "/fetch", map[string]any{"source": src, "object": c[0], "ref": "main"}, 400},
	} {
		if code, out := post(s, tc.path, testSecret, tc.b); code != tc.want {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if code, _ := post(s, dst+"/fetch", "", body); code != 401 {
		t.Fatal(code)
	}
}

func TestRefsEndpoint(t *testing.T) {
	t.Parallel()
	s, src, _, c, srcDir, _ := writeFixture(t)
	gitIn(t, srcDir, "", nil, "update-ref", "refs/heads/main", c[1]) // main at C2
	req := func(ref, obj, from string) (int, map[string]any) {
		b := map[string]any{"ref": ref, "object": obj}
		if from != "" {
			b["reachableFrom"] = from
		}
		return post(s, src+"/refs", testSecret, b)
	}
	tag := "refs/tags/submission/1"
	if code, out := req(tag, c[1], "refs/heads/main"); code != 201 || out["created"] != true {
		t.Fatal(code, out)
	}
	if code, out := req(tag, c[1], "refs/heads/main"); code != 200 || out["created"] != false {
		t.Fatal(code, out)
	}
	if code, out := req(tag, c[0], "refs/heads/main"); code != 409 || errCode(out) != "ref_exists" {
		t.Fatal(code, out)
	}
	if code, out := req("refs/tags/two", c[2], "refs/heads/main"); code != 422 || errCode(out) != "not_reachable" {
		t.Fatal(code, out)
	}
	if code, out := req("refs/tags/two", strings.Repeat("a", 40), ""); code != 422 || errCode(out) != "not_a_commit" {
		t.Fatal(code, out)
	}
	if code, out := req("refs/tags/two", c[1], "refs/heads/missing"); code != 422 || errCode(out) != "not_reachable" {
		t.Fatal(code, out)
	}
	for _, ref := range []string{"refs/tags/a..b", "refs/tags/x.lock", "HEAD", "refs/other/x"} {
		if code, _ := req(ref, c[1], ""); code != 400 {
			t.Errorf("%s: %d", ref, code)
		}
	}
	if code, _ := req("refs/tags/y", "xyz", ""); code != 400 {
		t.Fatal(code)
	}
	if code, _ := post(s, src+"/refs", "", map[string]any{"ref": "refs/tags/z", "object": c[1]}); code != 401 {
		t.Fatal(code)
	}
}
