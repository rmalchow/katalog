package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testInstance = "https://www.katalog.acmealias.org"

func saveEntry(t *testing.T, dir string, e *entry) {
	t.Helper()
	c := &credentials{FormatVersion: 1, Current: testInstance, Instances: map[string]*entry{testInstance: e}}
	if err := saveCredentials(dir, c); err != nil {
		t.Fatal(err)
	}
}

func oauthEntry(at string, expires time.Time) *entry {
	return &entry{Handle: "bob", Kind: "oauth", AccessToken: at, RefreshToken: "katalog_rt_" + at, ExpiresAt: expires, Scopes: []string{"katalog", "git:write"}}
}

// countingRefresh hands out katalog_at_new<n> and counts its calls.
func countingRefresh(calls *atomic.Int32, delay time.Duration, err error) func(context.Context, string) (*entry, error) {
	return func(_ context.Context, rt string) (*entry, error) {
		n := calls.Add(1)
		time.Sleep(delay)
		if err != nil {
			return nil, err
		}
		at := "katalog_at_new" + string(rune('0'+n))
		return &entry{AccessToken: at, RefreshToken: "katalog_rt_" + at, ExpiresAt: time.Now().Add(time.Hour)}, nil
	}
}

func errCode(err error) (string, int) {
	var e *Error
	if errors.As(err, &e) {
		return e.Code, e.Exit
	}
	return "", -1
}

func TestCredentialsSaveLoad(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "katalog")
	if c, err := loadCredentials(dir, nil); err != nil || len(c.Instances) != 0 || c.FormatVersion != 1 {
		t.Fatalf("missing file: %+v %v", c, err)
	}
	saveEntry(t, dir, oauthEntry("katalog_at_a", time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)))
	saveEntry(t, dir, oauthEntry("katalog_at_b", time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC))) // overwrite

	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(filepath.Join(dir, "credentials.json")); fi.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v", fi.Mode().Perm())
	}
	if des, _ := os.ReadDir(dir); len(des) != 1 {
		t.Errorf("left-over files: %v", des)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "credentials.json"))
	for _, want := range []string{`"formatVersion": 1`, `"accessToken": "katalog_at_b"`, `"expiresAt": "2026-11-26T09:00:00Z"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("file lacks %s:\n%s", want, b)
		}
	}
	var warned bool
	c, err := loadCredentials(dir, func(string, ...any) { warned = true })
	if err != nil || c.Current != testInstance || c.Instances[testInstance].Handle != "bob" || warned {
		t.Fatalf("reload: %+v %v warned=%v", c, err, warned)
	}

	os.Chmod(filepath.Join(dir, "credentials.json"), 0o644)
	if _, err := loadCredentials(dir, func(string, ...any) { warned = true }); err != nil || !warned {
		t.Errorf("group-readable file: err %v, warned %v", err, warned)
	}
}

func TestCredentialsUnknownVersion(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "credentials.json"), []byte(`{"formatVersion":2,"instances":{}}`), 0o600)
	_, err := loadCredentials(dir, nil)
	if code, exit := errCode(err); exit != 1 || !strings.Contains(err.Error(), "log in again") {
		t.Fatalf("got %v (%s, %d)", err, code, exit)
	}
}

func TestFreshTokenNoRefreshNeeded(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var calls atomic.Int32
	refresh := countingRefresh(&calls, 0, nil)

	if _, err := freshToken(t.Context(), dir, testInstance, time.Now, refresh, false); err == nil {
		t.Fatal("no entry: want error")
	} else if code, exit := errCode(err); code != "not_logged_in" || exit != 3 {
		t.Fatalf("no entry: %s %d", code, exit)
	}

	saveEntry(t, dir, oauthEntry("katalog_at_a", time.Now().Add(30*time.Minute)))
	if e, err := freshToken(t.Context(), dir, testInstance, time.Now, refresh, false); err != nil || e.AccessToken != "katalog_at_a" {
		t.Fatalf("fresh oauth: %+v %v", e, err)
	}
	saveEntry(t, dir, &entry{Handle: "bob", Kind: "pat", AccessToken: "katalog_pat_x", ExpiresAt: time.Now().Add(-time.Hour)})
	if e, err := freshToken(t.Context(), dir, testInstance, time.Now, refresh, true); err != nil || e.AccessToken != "katalog_pat_x" {
		t.Fatalf("pat: %+v %v", e, err)
	}
	if calls.Load() != 0 {
		t.Errorf("refresh called %d times", calls.Load())
	}
}

func TestFreshTokenRefreshes(t *testing.T) {
	t.Parallel()
	for name, force := range map[string]bool{"expiring": false, "forced": true} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			exp := time.Now().Add(time.Minute) // inside the 2-minute margin
			if force {
				exp = time.Now().Add(time.Hour)
			}
			saveEntry(t, dir, oauthEntry("katalog_at_a", exp))
			var calls atomic.Int32
			e, err := freshToken(t.Context(), dir, testInstance, time.Now, countingRefresh(&calls, 0, nil), force)
			if err != nil || e.AccessToken != "katalog_at_new1" || e.Handle != "bob" || calls.Load() != 1 {
				t.Fatalf("%+v %v calls=%d", e, err, calls.Load())
			}
			c, _ := loadCredentials(dir, nil)
			if s := c.Instances[testInstance]; s.AccessToken != "katalog_at_new1" || s.Handle != "bob" || s.Kind != "oauth" {
				t.Errorf("saved %+v", s)
			}
			if _, err := os.Stat(filepath.Join(dir, "credentials.json.lock")); !os.IsNotExist(err) {
				t.Errorf("lock left behind")
			}
		})
	}
}

func TestFreshTokenConcurrentRefreshOnce(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	saveEntry(t, dir, oauthEntry("katalog_at_a", time.Now().Add(-time.Minute)))
	var calls atomic.Int32
	refresh := countingRefresh(&calls, 200*time.Millisecond, nil)
	var wg sync.WaitGroup
	got := make([]string, 2)
	for i := range got {
		wg.Go(func() {
			e, err := freshToken(t.Context(), dir, testInstance, time.Now, refresh, false)
			if err != nil {
				t.Error(err)
				return
			}
			got[i] = e.AccessToken
		})
	}
	wg.Wait()
	if calls.Load() != 1 || got[0] != "katalog_at_new1" || got[1] != "katalog_at_new1" {
		t.Fatalf("calls %d, tokens %v", calls.Load(), got)
	}
}

func TestLockStaleTakenOver(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	lock := filepath.Join(dir, "credentials.json.lock")
	os.WriteFile(lock, []byte("99999\n"), 0o600)
	old := time.Now().Add(-time.Minute)
	os.Chtimes(lock, old, old)

	saveEntry(t, dir, oauthEntry("katalog_at_a", time.Now().Add(-time.Minute)))
	var calls atomic.Int32
	e, err := freshToken(t.Context(), dir, testInstance, time.Now, countingRefresh(&calls, 0, nil), false)
	if err != nil || e.AccessToken != "katalog_at_new1" {
		t.Fatalf("%+v %v", e, err)
	}
}

func TestLockGivesUp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	unlock, err := lockCredentials(dir, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	clock := time.Now()
	fake := func() time.Time { clock = clock.Add(time.Second); return clock } // 10 s pass quickly, 30 s never
	_, err = lockCredentials(dir, fake)
	if code, exit := errCode(err); code != "locked" || exit != 1 || !strings.Contains(err.Error(), "delete it if no katalog command is running") {
		t.Fatalf("%v (%s %d)", err, code, exit)
	}
}

func TestFreshTokenRefreshFails(t *testing.T) {
	t.Parallel()
	t.Run("invalid_grant", func(t *testing.T) {
		dir := t.TempDir()
		saveEntry(t, dir, oauthEntry("katalog_at_a", time.Now().Add(-time.Minute)))
		var calls atomic.Int32
		_, err := freshToken(t.Context(), dir, testInstance, time.Now, countingRefresh(&calls, 0, errInvalidGrant), false)
		if code, exit := errCode(err); code != "session_expired" || exit != 3 {
			t.Fatalf("%v (%s %d)", err, code, exit)
		}
		if c, _ := loadCredentials(dir, nil); c.Instances[testInstance] != nil {
			t.Error("entry not removed")
		}
	})
	t.Run("network", func(t *testing.T) {
		dir := t.TempDir()
		saveEntry(t, dir, oauthEntry("katalog_at_a", time.Now().Add(-time.Minute)))
		var calls atomic.Int32
		_, err := freshToken(t.Context(), dir, testInstance, time.Now, countingRefresh(&calls, 0, errors.New("connection refused")), false)
		if code, exit := errCode(err); code != "unreachable" || exit != 4 {
			t.Fatalf("%v (%s %d)", err, code, exit)
		}
		if c, _ := loadCredentials(dir, nil); c.Instances[testInstance].AccessToken != "katalog_at_a" {
			t.Error("entry not kept")
		}
	})
}
