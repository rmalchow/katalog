package workspaces

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/gitserver"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// TestWorkspacesWithGit is the end-to-end test of design.md "Testing": real git, real gitserver,
// real repos and workspaces on a test database. Only the token description endpoint and the user
// injection are fake. It fails, never skips, without git on PATH.
func TestWorkspacesWithGit(t *testing.T) {
	t.Parallel()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git is required on PATH: %v", err)
	}
	const secret = "0123456789abcdef0123456789abcdef"
	gdb := dbtest.New(t)
	if err := instance.EnsureSeeded(t.Context(), gdb, config.InstanceSeed{Name: "Katalog", PasswordAuth: true, ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	admin := createUser(t, gdb, "admin", identity.RoleAdmin)
	alice := createUser(t, gdb, "alice", identity.RoleUser)
	bob := createUser(t, gdb, "bob", identity.RoleUser)
	tokens := map[string]*identity.User{"admin-token": admin, "alice-token": alice, "bob-token": bob}

	// The api server starts empty: gitserver needs its URL, and repos needs gitserver's.
	apiMux := http.NewServeMux()
	apiSrv := httptest.NewServer(apiMux)
	t.Cleanup(apiSrv.Close)
	gs, err := gitserver.New(gitserver.Options{RepoRoot: t.TempDir(), APIURL: apiSrv.URL, Secret: secret,
		MaxPushBytes: 2 << 20, HookCommand: []string{os.Args[0], "hook"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { gs.Close() })
	gitSrv := httptest.NewServer(gs.Mux())
	t.Cleanup(gitSrv.Close)

	rs := repos.New(gdb, repos.Config{PublicURL: "https://www.katalog.test", GitInternalURL: gitSrv.URL, InternalSecret: secret})
	s := New(gdb, rs, Config{PublicURL: "https://www.katalog.test", CLIInstall: "curl -fsSL https://www.katalog.test/install | sh"})
	s.Register(rs.Policy)

	bearer := func(r *http.Request) *identity.User {
		return tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	}
	apiMux.HandleFunc("GET /api/v1/auth/token", func(w http.ResponseWriter, r *http.Request) {
		u := bearer(r)
		if u == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"kind": "pat",
			"user": map[string]any{"id": u.ID, "handle": u.Handle}, "scopes": []string{"katalog", "git:write"}})
	})
	repos.MountInternal(apiMux, rs)
	wsMux := http.NewServeMux()
	Mount(wsMux, s)
	apiMux.Handle("/api/v1/", withUser(bearer, wsMux))

	if err := s.seedPass(t.Context(), map[string]bool{}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	call := func(method, path, token string, body any, want int) []byte {
		t.Helper()
		var rd bytes.Buffer
		if body != nil {
			json.NewEncoder(&rd).Encode(body)
		}
		req, _ := http.NewRequest(method, apiSrv.URL+path, &rd)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out bytes.Buffer
		out.ReadFrom(res.Body)
		if res.StatusCode != want {
			t.Fatalf("%s %s: status %d, want %d\n%s", method, path, res.StatusCode, want, out.String())
		}
		return out.Bytes()
	}

	host := strings.TrimPrefix(gitSrv.URL, "http://")
	remote := func(token, repo string) string { return "http://x:" + token + "@" + host + "/git/" + repo + ".git" }
	work, home := t.TempDir(), t.TempDir()
	hermetic := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS="}
	git := func(args ...string) (string, error) {
		cmd := exec.Command(gitBin, append([]string{"-c", "credential.helper=", "-c", "user.name=Test",
			"-c", "user.email=test@example.org", "-c", "init.defaultBranch=main", "-c", "protocol.version=2",
			"-c", "pull.ff=only"}, args...)...)
		cmd.Dir, cmd.Env = work, hermetic
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	ok := func(args ...string) string {
		t.Helper()
		out, err := git(args...)
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(out)
	}
	files := func(dir string) []string { return strings.Split(ok("-C", dir, "ls-files"), "\n") }

	// The admin pushes an invalid agent definition to a seeded platform repository: rejected.
	ok("clone", "-q", remote("admin-token", "katalog/claude-code"), "agent")
	agentYAML := filepath.Join(work, "agent", "agent.yaml")
	if err := os.WriteFile(agentYAML, []byte("formatVersion: 1\ntitle: Broken\nsummary: s\nfiles: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ok("-C", "agent", "commit", "-q", "-am", "break the agent")
	if out, err := git("-C", "agent", "push", "origin", "HEAD:refs/heads/main"); err == nil ||
		!strings.Contains(out, "remote: katalog: refs/heads/main:") {
		t.Fatalf("invalid agent push: want rejection, got err=%v\n%s", err, out)
	}

	// Alice creates a Claude Code workspace and clones it.
	var ws workspaceJSON
	json.Unmarshal(call("POST", "/api/v1/workspaces", "alice-token",
		map[string]string{"name": "my-go-workspace", "persona": "socratic-questioner", "agent": "claude-code"},
		http.StatusCreated), &ws)
	if ws.GeneratedCommit == nil || ws.Agent.Name != "claude-code" {
		t.Fatalf("created workspace: %+v", ws)
	}
	ok("clone", "-q", remote("alice-token", "alice/my-go-workspace"), "a")
	want := []string{".claude/settings.json", ".gitignore", ".katalog/workspace.json", ".mcp.json", "AGENTS.md", "CLAUDE.md"}
	for _, sk := range []string{"ask", "contribute", "create-kata", "find-kata", "resume", "review", "start", "submit", "update"} {
		want = append(want, ".claude/skills/katalog-"+sk+"/SKILL.md")
	}
	slices.Sort(want)
	if got := files("a"); !slices.Equal(got, want) {
		t.Fatalf("claude-code tree:\n got %q\nwant %q", got, want)
	}

	// Her own file survives regeneration with another agent.
	if err := os.WriteFile(filepath.Join(work, "a", "notes.md"), []byte("my notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ok("-C", "a", "add", "notes.md")
	ok("-C", "a", "commit", "-q", "-m", "notes")
	ok("-C", "a", "push", "-q", "origin", "HEAD:refs/heads/main")
	var re workspaceJSON
	json.Unmarshal(call("POST", "/api/v1/workspaces/"+ws.ID+"/regenerate", "alice-token",
		map[string]string{"agent": "opencode"}, http.StatusOK), &re)
	if re.Changed == nil || !*re.Changed || re.Agent.Name != "opencode" {
		t.Fatalf("regenerated workspace: %+v", re)
	}
	ok("-C", "a", "pull", "-q")
	want = []string{".gitignore", ".katalog/workspace.json", "AGENTS.md", "notes.md", "opencode.json"}
	for _, sk := range []string{"ask", "contribute", "create-kata", "find-kata", "resume", "review", "start", "submit", "update"} {
		want = append(want, ".agents/skills/katalog-"+sk+"/SKILL.md")
	}
	slices.Sort(want)
	if got := files("a"); !slices.Equal(got, want) {
		t.Fatalf("opencode tree:\n got %q\nwant %q", got, want)
	}
	if b, err := os.ReadFile(filepath.Join(work, "a", "notes.md")); err != nil || string(b) != "my notes\n" {
		t.Fatalf("notes.md after pull: %q %v", b, err)
	}

	// A workspace is private: Bob cannot even see it.
	if out, err := git("clone", "-q", remote("bob-token", "alice/my-go-workspace"), "b"); err == nil ||
		!strings.Contains(out, "not found") {
		t.Fatalf("bob's clone: want not found, got err=%v\n%s", err, out)
	}
}

// withUser stands in for the api's authentication: the bearer token's user, if any, signs the request in.
func withUser(user func(*http.Request) *identity.User, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := user(r); u != nil {
			r = r.WithContext(identity.WithUser(r.Context(), u))
		}
		next.ServeHTTP(w, r)
	})
}
