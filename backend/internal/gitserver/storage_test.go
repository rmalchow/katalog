package gitserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func newTestServer(t *testing.T) *Server {
	t.Helper()
	s, err := New(Options{RepoRoot: t.TempDir(), Secret: testSecret, MaxPushBytes: 1 << 20, HookCommand: []string{"/bin/true", "hook"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func put(s *Server, id, secret string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/internal/v1/repos/"+id, nil)
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	w := httptest.NewRecorder()
	s.Mux().ServeHTTP(w, req)
	return w
}

func TestCreateRepo(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	id := uuid.Must(uuid.NewV7())
	if w := put(s, "not-a-uuid", testSecret); w.Code != 400 {
		t.Fatalf("bad id: %d", w.Code)
	}
	if w := put(s, id.String(), ""); w.Code != 401 {
		t.Fatalf("no secret: %d", w.Code)
	}
	if w := put(s, id.String(), testSecret); w.Code != 201 || !strings.Contains(w.Body.String(), `"created":true`) {
		t.Fatalf("first: %d %s", w.Code, w.Body)
	}
	if w := put(s, id.String(), testSecret); w.Code != 200 || !strings.Contains(w.Body.String(), `"created":false`) {
		t.Fatalf("second: %d %s", w.Code, w.Body)
	}
	if out, err := exec.Command("git", "-C", s.repoPath(id), "rev-parse", "--is-bare-repository").Output(); err != nil || strings.TrimSpace(string(out)) != "true" {
		t.Fatalf("not bare: %q %v", out, err)
	}
	if b, _ := os.ReadFile(filepath.Join(s.repoPath(id), "HEAD")); strings.TrimSpace(string(b)) != "ref: refs/heads/main" {
		t.Fatalf("HEAD = %q", b)
	}
	if m, _ := filepath.Glob(filepath.Join(s.o.RepoRoot, ".tmp-*")); len(m) != 0 {
		t.Fatalf("leftovers: %v", m)
	}
}

func TestNewMissingRoot(t *testing.T) {
	t.Parallel()
	if _, err := New(Options{RepoRoot: filepath.Join(t.TempDir(), "nope"), HookCommand: []string{"x"}}); err == nil {
		t.Fatal("want error")
	}
}

func TestHookScriptsAndConfigEnv(t *testing.T) {
	t.Parallel()
	s, err := New(Options{RepoRoot: t.TempDir(), HookCommand: []string{"/a b/it's", "hook"}, MaxPushBytes: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	b, err := os.ReadFile(filepath.Join(s.hooksDir, "pre-receive"))
	if want := "#!/bin/sh\nexec '/a b/it'\\''s' 'hook' 'pre-receive'\n"; err != nil || string(b) != want {
		t.Fatalf("script %q", b)
	}
	if st, _ := os.Stat(filepath.Join(s.hooksDir, "post-receive")); st == nil || st.Mode()&0o100 == 0 {
		t.Fatal("post-receive not executable")
	}
	env := strings.Join(s.gitConfigEnv(), "\n")
	for _, w := range []string{"GIT_CONFIG_COUNT=3", "GIT_CONFIG_KEY_0=core.hooksPath", "GIT_CONFIG_VALUE_1=5", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"} {
		if !strings.Contains(env, w) {
			t.Fatalf("missing %s in %s", w, env)
		}
	}
	s.Close()
	if _, err := os.Stat(s.hooksDir); err == nil {
		t.Fatal("hooks dir not removed")
	}
}

func TestRemoveRepo(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	id := uuid.Must(uuid.NewV7())
	del := func(id, secret string) int {
		req := httptest.NewRequest(http.MethodDelete, "/internal/v1/repos/"+id, nil)
		if secret != "" {
			req.Header.Set("Authorization", "Bearer "+secret)
		}
		w := httptest.NewRecorder()
		s.Mux().ServeHTTP(w, req)
		return w.Code
	}
	if w := put(s, id.String(), testSecret); w.Code != 201 {
		t.Fatalf("create: %d", w.Code)
	}
	if c := del(id.String(), ""); c != 401 {
		t.Fatalf("no secret: %d", c)
	}
	if c := del("not-a-uuid", testSecret); c != 400 {
		t.Fatalf("bad id: %d", c)
	}
	for i := range 2 { // repeated removal succeeds
		if c := del(id.String(), testSecret); c != 204 {
			t.Fatalf("delete %d: %d", i, c)
		}
	}
	if _, err := os.Stat(s.repoPath(id)); !os.IsNotExist(err) {
		t.Fatalf("repo still there: %v", err)
	}
}
