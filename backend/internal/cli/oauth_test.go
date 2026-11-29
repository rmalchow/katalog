package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// authEnv is an Env with its own credentials dir and no global git config of the developer's.
func authEnv(t *testing.T) (Env, string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	dir := t.TempDir()
	return Env{Getenv: func(k string) string {
		if k == "KATALOG_CONFIG_DIR" {
			return dir
		}
		return os.Getenv(k)
	}}, dir
}

// follow is the test browser: the fake AS approves device codes by itself, so it opens nothing.
func follow(t *testing.T) func(string) error {
	return func(string) error { return nil }
}

func loadEntry(t *testing.T, dir, inst string) *entry {
	t.Helper()
	c, err := loadCredentials(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c.Instances[inst]
}

func TestLoginSuccess(t *testing.T) {
	as := newFakeAS(t)
	env, dir := authEnv(t)
	env.Browser = follow(t)
	out, errOut, code := run(t, env, "login", "--instance", as.URL)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.HasPrefix(out, "Logged in to "+as.URL+" as bob.\n") || !strings.Contains(out, "katalog setup-git") {
		t.Errorf("stdout %q", out)
	}
	if !strings.Contains(errOut, as.URL+"/device") || strings.Contains(errOut, "/oauth/authorize") {
		t.Errorf("device URL not printed to stderr: %q", errOut)
	}
	fi, err := os.Stat(filepath.Join(dir, credentialsFile))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("credentials file: %v %v", fi, err)
	}
	c, _ := loadCredentials(dir, nil)
	e := c.Instances[as.URL]
	if c.Current != as.URL || e == nil || e.Handle != "bob" || e.Kind != "oauth" || !strings.HasPrefix(e.AccessToken, "katalog_at_") ||
		!strings.HasPrefix(e.RefreshToken, "katalog_rt_") || strings.Join(e.Scopes, " ") != "katalog git:write" ||
		time.Until(e.ExpiresAt) < 50*time.Minute {
		t.Errorf("stored %+v current %q", e, c.Current)
	}
}

func TestLoginIssuerMismatch(t *testing.T) {
	as := newFakeAS(t)
	as.set(func(f *fakeAS) { f.issuer = "https://www.katalog.acmealias.org" })
	env, dir := authEnv(t)
	env.Browser = func(string) error { t.Error("browser opened"); return nil }
	_, errOut, code := run(t, env, "login", "--instance", as.URL)
	if code != 1 || !strings.Contains(errOut, "calls itself https://www.katalog.acmealias.org") ||
		!strings.Contains(errOut, "katalog login --instance https://www.katalog.acmealias.org") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if loadEntry(t, dir, as.URL) != nil {
		t.Error("stored something")
	}
}

func TestLoginWithToken(t *testing.T) {
	as := newFakeAS(t)
	as.addPAT("katalog_pat_abc", "build box", "katalog")
	env, dir := authEnv(t)
	env.Stdin = strings.NewReader("  katalog_pat_abc\n")
	out, errOut, code := run(t, env, "login", "--instance", as.URL, "--with-token")
	if code != 0 || !strings.Contains(out, `as bob (personal access token "build box", expires 2027-02-2`) ||
		!strings.Contains(errOut, "lacks the scope git:write") {
		t.Fatalf("exit %d: %q %q", code, out, errOut)
	}
	if e := loadEntry(t, dir, as.URL); e == nil || e.Kind != "pat" || e.RefreshToken != "" || e.AccessToken != "katalog_pat_abc" || e.ExpiresAt.Year() != 2027 {
		t.Errorf("stored %+v", e)
	}

	env2, dir2 := authEnv(t)
	env2.Stdin = strings.NewReader("katalog_at_x\n")
	if _, _, code := run(t, env2, "login", "--instance", as.URL, "--with-token"); code != 1 || loadEntry(t, dir2, as.URL) != nil {
		t.Errorf("not a PAT: exit %d", code)
	}
}

func TestReloginRevokesOldRefreshToken(t *testing.T) {
	as := newFakeAS(t)
	env, dir := authEnv(t)
	env.Browser = follow(t)
	if _, errOut, code := run(t, env, "login", "--instance", as.URL); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	first := loadEntry(t, dir, as.URL)
	if _, errOut, code := run(t, env, "login", "--instance", as.URL); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if len(as.revocations) != 1 || as.revocations[0].Get("token") != first.RefreshToken || as.revocations[0].Get("client_id") != "katalog-cli" {
		t.Errorf("revocations %v", as.revocations)
	}
	if e := loadEntry(t, dir, as.URL); e.AccessToken == first.AccessToken {
		t.Error("entry not replaced")
	}
}

func TestLogout(t *testing.T) {
	as := newFakeAS(t)
	env, dir := authEnv(t)
	env.Browser = follow(t)
	run(t, env, "login", "--instance", as.URL)
	e := loadEntry(t, dir, as.URL)
	out, errOut, code := run(t, env, "logout", "--json") // instance from current
	if code != 0 || strings.TrimSpace(out) != `{"instance":"`+as.URL+`","revoked":true}` {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if len(as.revocations) != 1 || as.revocations[0].Get("token") != e.RefreshToken || loadEntry(t, dir, as.URL) != nil {
		t.Errorf("revocations %v", as.revocations)
	}

	// unreachable: the entry goes anyway, with a warning
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	c, _ := loadCredentials(dir, nil)
	c.Instances[gone.URL] = oauthEntry("katalog_at_gone", time.Now().Add(time.Hour))
	saveCredentials(dir, c)
	_, errOut, code = run(t, env, "logout", "--instance", gone.URL)
	if code != 0 || !strings.Contains(errOut, "could not be revoked") || loadEntry(t, dir, gone.URL) != nil {
		t.Errorf("exit %d: %s", code, errOut)
	}

	// PAT: forgotten, not revoked
	as.addPAT("katalog_pat_abc", "build box", "katalog", "git:write")
	env.Stdin = strings.NewReader("katalog_pat_abc\n")
	run(t, env, "login", "--instance", as.URL, "--with-token")
	env.Stdin = nil
	n := len(as.revocations)
	_, errOut, code = run(t, env, "logout", "--instance", as.URL)
	if code != 0 || len(as.revocations) != n || !strings.Contains(errOut, "still exists") || loadEntry(t, dir, as.URL) != nil {
		t.Errorf("PAT logout: exit %d %s", code, errOut)
	}
}

func TestWhoami(t *testing.T) {
	as := newFakeAS(t)
	env, _ := authEnv(t)
	env.Browser = follow(t)
	run(t, env, "login", "--instance", as.URL)
	out, errOut, code := run(t, env, "whoami", "--json")
	if code != 0 || strings.Contains(out, "email") || strings.Contains(out, "bob@") {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	var v struct {
		Instance string
		User     struct{ Handle, DisplayName, Role string }
		Token    struct {
			Kind   string
			Scopes []string
		}
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil || v.Instance != as.URL || v.User.Handle != "bob" ||
		v.User.DisplayName != "Bob Example" || v.Token.Kind != "oauth" || len(v.Token.Scopes) != 2 {
		t.Errorf("%s %v", out, err)
	}
	out, _, code = run(t, env, "whoami")
	if code != 0 || !strings.HasPrefix(out, "bob (Bob Example) on "+as.URL+"\ntoken: oauth, scopes katalog git:write, expires ") {
		t.Errorf("human: %q", out)
	}

	env2, _ := authEnv(t)
	if _, errOut, code := run(t, env2, "whoami", "--instance", as.URL); code != 3 || !strings.Contains(errOut, "katalog login --instance "+as.URL) {
		t.Errorf("not logged in: exit %d %s", code, errOut)
	}
}

func TestSessionRefreshesExpiredToken(t *testing.T) {
	as := newFakeAS(t)
	env, dir := authEnv(t)
	env.Browser = follow(t)
	run(t, env, "login", "--instance", as.URL)
	c, _ := loadCredentials(dir, nil)
	old := *c.Instances[as.URL]
	c.Instances[as.URL].ExpiresAt = time.Now().Add(time.Minute) // within the 2-minute margin
	saveCredentials(dir, c)

	if _, errOut, code := run(t, env, "whoami"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	e := loadEntry(t, dir, as.URL)
	if as.refreshCalls != 1 || e.AccessToken == old.AccessToken || e.RefreshToken == old.RefreshToken || e.Handle != "bob" {
		t.Errorf("refresh calls %d, entry %+v", as.refreshCalls, e)
	}

	// The old refresh token is now used: presenting it is invalid_grant → entry gone, exit 3.
	c, _ = loadCredentials(dir, nil)
	c.Instances[as.URL] = &old
	old.ExpiresAt = time.Time{}
	saveCredentials(dir, c)
	_, errOut, code := run(t, env, "whoami")
	if code != 3 || !strings.Contains(errOut, "has expired; run: katalog login") || loadEntry(t, dir, as.URL) != nil {
		t.Errorf("exit %d: %s", code, errOut)
	}
}

func TestSessionRevokedPATForgotten(t *testing.T) {
	as := newFakeAS(t)
	as.addPAT("katalog_pat_abc", "build box", "katalog", "git:write")
	env, dir := authEnv(t)
	env.Stdin = strings.NewReader("katalog_pat_abc\n")
	if _, errOut, code := run(t, env, "login", "--instance", as.URL, "--with-token"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	as.set(func(f *fakeAS) { delete(f.pats, "katalog_pat_abc") })
	env.Stdin = nil
	_, errOut, code := run(t, env, "whoami")
	if code != 3 || !strings.Contains(errOut, "your personal access token for "+as.URL+" is no longer valid; run katalog login") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if loadEntry(t, dir, as.URL) != nil {
		t.Error("PAT not forgotten")
	}
}

// deviceEnv is a parallel-safe Env: its own credentials dir and only vars from the process-free
// environment (so the developer's SSH_CONNECTION or DISPLAY never decide the flow). opened
// receives each URL the browser was asked to open.
func deviceEnv(t *testing.T, vars map[string]string) (env Env, dir string, opened *[]string) {
	t.Helper()
	dir = t.TempDir()
	var mu sync.Mutex
	urls := []string{}
	return Env{
		Getenv: func(k string) string {
			if k == "KATALOG_CONFIG_DIR" {
				return dir
			}
			return vars[k]
		},
		Browser: func(u string) error { mu.Lock(); urls = append(urls, u); mu.Unlock(); return nil },
	}, dir, &urls
}

func TestDeviceLogin(t *testing.T) {
	t.Parallel()
	as := newFakeAS(t)
	as.set(func(f *fakeAS) { f.deviceAnswers = []string{"authorization_pending", "slow_down"} })
	// SSH_CONNECTION and DISPLAY no longer choose anything: a plain login always shows a code.
	env, dir, opened := deviceEnv(t, map[string]string{"SSH_CONNECTION": "10.0.0.2 51000 10.0.0.1 22", "DISPLAY": ":0"})
	out, errOut, code := run(t, env, "login", "--instance", as.URL)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.HasPrefix(out, "Logged in to "+as.URL+" as bob.\n") {
		t.Errorf("stdout %q", out)
	}
	for _, want := range []string{"\n  " + as.URL + "/device\n", "\n  WDJB-MJHT\n", "Opened your browser.", "expires in 10 minutes"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q: %s", want, errOut)
		}
	}
	if len(*opened) != 1 || (*opened)[0] != as.URL+"/device?user_code=WDJB-MJHT" {
		t.Errorf("opened %v", *opened)
	}
	if e := loadEntry(t, dir, as.URL); e == nil || e.Handle != "bob" || !strings.HasPrefix(e.RefreshToken, "katalog_rt_") {
		t.Errorf("stored %+v", e)
	}
	as.set(func(f *fakeAS) {
		if len(f.polls) != 3 || f.polls[2].Sub(f.polls[1]) < 5*time.Second {
			t.Errorf("polls %v: slow_down not honoured", f.polls)
		}
	})
}

func TestDeviceLoginFailures(t *testing.T) {
	t.Parallel()
	for name, knob := range map[string]func(*fakeAS){
		"denied": func(f *fakeAS) { f.deviceAnswers = []string{"authorization_pending", "access_denied"} },
		"expired": func(f *fakeAS) {
			f.deviceExpires, f.deviceAnswers = 2, slices.Repeat([]string{"authorization_pending"}, 10)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			as := newFakeAS(t)
			as.set(knob)
			env, dir, opened := deviceEnv(t, nil)
			out, errOut, code := run(t, env, "login", "--device", "--no-browser", "--json", "--instance", as.URL)
			if code != 3 || !strings.Contains(out, `"code":"login_failed"`) {
				t.Errorf("exit %d: %s %s", code, out, errOut)
			}
			if len(*opened) != 0 {
				t.Errorf("--no-browser opened %v", *opened)
			}
			if loadEntry(t, dir, as.URL) != nil {
				t.Error("stored something")
			}
		})
	}
}

func TestDeviceLoginUnsupported(t *testing.T) {
	t.Parallel()
	as := newFakeAS(t)
	as.set(func(f *fakeAS) { f.noDevice = true })
	env, _, _ := deviceEnv(t, nil)
	_, errOut, code := run(t, env, "login", "--instance", as.URL)
	if code != 1 || !strings.Contains(errOut, "device_unsupported") || !strings.Contains(errOut, "--with-token") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if _, _, code := run(t, env, "login", "--device", "--with-token", "--instance", as.URL); code != 2 {
		t.Errorf("--device --with-token: exit %d", code)
	}
}

func TestLoginDeviceFlagIsNoOp(t *testing.T) {
	t.Parallel()
	as := newFakeAS(t)
	env, dir, opened := deviceEnv(t, nil)
	out, errOut, code := run(t, env, "login", "--device", "--instance", as.URL)
	if code != 0 || !strings.HasPrefix(out, "Logged in to "+as.URL+" as bob.\n") {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if len(*opened) != 1 || (*opened)[0] != as.URL+"/device?user_code=WDJB-MJHT" || loadEntry(t, dir, as.URL) == nil {
		t.Errorf("opened %v", *opened)
	}
}
