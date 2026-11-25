package cli

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func helperReq(t *testing.T, env Env, op, host string) (string, string, int) {
	t.Helper()
	env.Stdin = strings.NewReader("protocol=https\nhost=" + host + "\n\n")
	return run(t, env, "git-credential", op)
}

func TestCredentialHelper(t *testing.T) {
	env, dir := authEnv(t)
	saveEntry(t, dir, oauthEntry("katalog_at_a", time.Now().Add(time.Hour)))

	out, _, code := helperReq(t, env, "get", "www.katalog.acmealias.org")
	if code != 0 || out != "username=katalog\npassword=katalog_at_a\n" {
		t.Errorf("get: %d %q", code, out)
	}
	out, errOut, code := helperReq(t, env, "get", "other.example.org")
	if code != 0 || out != "quit=1\n" || !strings.Contains(errOut, "katalog login --instance https://other.example.org") {
		t.Errorf("other host: %d %q %q", code, out, errOut)
	}
	if out, _, code := helperReq(t, env, "store", "www.katalog.acmealias.org"); code != 0 || out != "" {
		t.Errorf("store: %d %q", code, out)
	}
	if out, _, code := helperReq(t, env, "bogus", "www.katalog.acmealias.org"); code != 0 || out != "" {
		t.Errorf("unknown op: %d %q", code, out)
	}
}

func TestCredentialHelperEraseForcesRefresh(t *testing.T) {
	as := newFakeAS(t)
	env, dir := authEnv(t)
	env.Browser = follow(t)
	if _, e, code := run(t, env, "login", "--instance", as.URL); code != 0 {
		t.Fatal(e)
	}
	host := strings.TrimPrefix(as.URL, "http://")
	req := func(op string, extra string) string {
		e := env
		e.Stdin = strings.NewReader("protocol=http\nhost=" + host + "\n" + extra + "\n")
		out, errOut, code := run(t, e, "git-credential", op)
		if code != 0 {
			t.Fatalf("%s: %d %s", op, code, errOut)
		}
		return out
	}
	old := loadEntry(t, dir, as.URL).AccessToken
	if out := req("get", ""); out != "username=katalog\npassword="+old+"\n" || as.refreshCalls != 0 {
		t.Fatalf("get: %q refreshes %d", out, as.refreshCalls)
	}
	req("erase", "password=wrong\n")
	if as.refreshCalls != 0 || !loadEntry(t, dir, as.URL).fresh(time.Now()) {
		t.Fatal("erase of another password must not expire the token")
	}
	req("erase", "password="+old+"\n")
	if !loadEntry(t, dir, as.URL).ExpiresAt.IsZero() {
		t.Fatal("erase did not expire the token")
	}
	out := req("get", "")
	if as.refreshCalls != 1 || strings.Contains(out, old) || !strings.HasPrefix(out, "username=katalog\npassword=") {
		t.Errorf("get after erase: %q refreshes %d", out, as.refreshCalls)
	}
}

func TestCredentialHelperExpiredLogin(t *testing.T) {
	as := newFakeAS(t)
	env, dir := authEnv(t)
	saveEntry(t, dir, oauthEntry("katalog_at_a", time.Time{}))
	c, _ := loadCredentials(dir, nil)
	c.Instances[as.URL] = c.Instances[testInstance] // refresh token the AS has never seen: invalid_grant
	delete(c.Instances, testInstance)
	c.Current = as.URL
	saveCredentials(dir, c)
	env.Stdin = strings.NewReader("protocol=http\nhost=" + strings.TrimPrefix(as.URL, "http://") + "\n\n")
	out, errOut, code := run(t, env, "git-credential", "get")
	if code != 0 || out != "quit=1\n" || !strings.Contains(errOut, "katalog login") {
		t.Errorf("%d %q %q", code, out, errOut)
	}
}

func TestSetupGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	env, dir := authEnv(t)
	if _, errOut, code := run(t, env, "setup-git"); code != 2 || !strings.Contains(errOut, "katalog login") {
		t.Fatalf("not logged in: %d %s", code, errOut)
	}
	saveEntry(t, dir, oauthEntry("katalog_at_a", time.Now().Add(time.Hour)))
	for range 2 {
		out, errOut, code := run(t, env, "setup-git")
		if code != 0 || out != "Configured git to use katalog for "+testInstance+" (in ~/.gitconfig).\n" {
			t.Fatalf("%d %q %s", code, out, errOut)
		}
	}
	b, _ := os.ReadFile(os.Getenv("GIT_CONFIG_GLOBAL"))
	want := "[credential \"" + testInstance + "\"]\n\thelper = \n\thelper = !katalog git-credential\n"
	if string(b) != want {
		t.Errorf("gitconfig:\n%s\nwant:\n%s", b, want)
	}
	out, _, code := run(t, env, "setup-git", "--json")
	if code != 0 || !strings.Contains(out, `"origin":"`+testInstance+`"`) {
		t.Errorf("json: %d %q", code, out)
	}
}
