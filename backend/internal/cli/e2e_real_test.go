package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/gitserver"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// TestE2ERealRename runs kata create, rename and delete through the CLI against the real katas,
// repos and git service on a test database (only authentication is faked), in a real clone.
func TestE2ERealRename(t *testing.T) {
	_, cfg, _ := setupFixture(t) // skips without git; katalog on PATH for the credential helper
	g, _ := gitCtx(t)
	gdb := dbtest.New(t)
	alice := &identity.User{Handle: "alice", Role: identity.RoleUser, Status: identity.StatusActive}
	if err := gdb.Create(alice).Error; err != nil {
		t.Fatal(err)
	}
	const secret = "0123456789abcdef0123456789abcdef"

	apiMux := http.NewServeMux()
	front := httptest.NewServer(nil) // one public host: /git/ goes to the git service, the rest to the api
	t.Cleanup(front.Close)
	gs, err := gitserver.New(gitserver.Options{RepoRoot: t.TempDir(), APIURL: front.URL, Secret: secret,
		MaxPushBytes: 2 << 20, HookCommand: []string{os.Args[0], "hook"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { gs.Close() })
	gitSrv := httptest.NewServer(gs.Mux())
	t.Cleanup(gitSrv.Close)
	gitURL, _ := url.Parse(gitSrv.URL)
	front.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/git/") {
			httputil.NewSingleHostReverseProxy(gitURL).ServeHTTP(w, r)
			return
		}
		apiMux.ServeHTTP(w, r)
	})

	rs := repos.New(gdb, repos.Config{PublicURL: front.URL, GitInternalURL: gitSrv.URL, InternalSecret: secret})
	signedIn := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "Bearer katalog_at_1" {
				r = r.WithContext(identity.WithUser(r.Context(), alice))
			}
			next.ServeHTTP(w, r)
		})
	}
	apiMux.HandleFunc("GET /api/v1/auth/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer katalog_at_1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"kind": "oauth",
			"user": map[string]any{"id": alice.ID, "handle": "alice"}, "scopes": []string{"katalog", "git:write"}})
	})
	repos.MountInternal(apiMux, rs)
	katasMux := http.NewServeMux()
	katas.Mount(katasMux, katas.New(gdb, rs))
	apiMux.Handle("/api/v1/katas", signedIn(katasMux))
	apiMux.Handle("/api/v1/katas/", signedIn(katasMux))
	storeLoginAs(t, cfg, front.URL, "alice")
	t.Setenv("KATALOG_INSTANCE", front.URL)

	k := func(dir string, args ...string) {
		t.Helper()
		if out, errOut, code := run(t, Env{Dir: dir}, args...); code != 0 {
			t.Fatalf("katalog %v: exit %d\n%s%s", args, code, out, errOut)
		}
	}
	dir := t.TempDir()
	k(dir, "kata", "create", "old-name")
	clone := filepath.Join(dir, "old-name")
	oldURL := front.URL + "/git/alice/old-name.git"
	k(clone, "kata", "rename", "new-name")
	if got, want := strings.TrimSpace(mustGit(t, g, clone, "remote", "get-url", "origin")), front.URL+"/git/alice/new-name.git"; got != want {
		t.Fatalf("origin %s, want %s", got, want)
	}
	if err := os.WriteFile(filepath.Join(clone, "README.md"), []byte("# new-name\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, g, clone, "add", "README.md")
	mustGit(t, g, clone, "commit", "-q", "-m", "first")
	mustGit(t, g, clone, "push", "-q", "origin", "HEAD:main")
	// The old URL still fetches and pushes, through the credential helper like any remote.
	mustGit(t, g, clone, "fetch", "-q", oldURL, "main")
	mustGit(t, g, clone, "push", "-q", oldURL, "HEAD:refs/heads/via-old")
	if out := mustGit(t, g, clone, "ls-remote", "origin", "refs/heads/via-old"); !strings.Contains(out, "refs/heads/via-old") {
		t.Fatalf("push through the old URL did not land in the renamed repo: %q", out)
	}

	k(dir, "kata", "delete", "--yes", "alice/new-name")
}
