package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

// credentials is credentials.json (design.md Decision 8).
type credentials struct {
	FormatVersion int               `json:"formatVersion"`
	Current       string            `json:"current,omitempty"`
	Instances     map[string]*entry `json:"instances"`
}

// entry is one instance's login. Kind is "oauth" or "pat"; a PAT has no RefreshToken.
type entry struct {
	Handle       string    `json:"handle"`
	Kind         string    `json:"kind"`
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken,omitempty"`
	ExpiresAt    time.Time `json:"expiresAt,omitzero"`
	Scopes       []string  `json:"scopes,omitempty"`
}

// errInvalidGrant is returned by the refresh func when the authorization server answers
// invalid_grant: the grant is gone and only a new login helps.
var errInvalidGrant = errors.New("invalid_grant")

const (
	credentialsFile = "credentials.json"
	refreshMargin   = 2 * time.Minute // refresh when less than this is left
	lockRetry       = 50 * time.Millisecond
	lockStale       = 30 * time.Second // above the 15 s refresh timeout
	lockGiveUp      = 10 * time.Second
)

// configDir is $KATALOG_CONFIG_DIR, else os.UserConfigDir()/<progName> (katalog, or katalog-dev
// for a dev build, so the two clients never share logins).
func configDir(getenv func(string) string) (string, error) {
	if d := getenv("KATALOG_CONFIG_DIR"); d != "" {
		return d, nil
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return "", failErr("error", "no configuration directory: %s", err.Error()).withHint("set KATALOG_CONFIG_DIR")
	}
	return filepath.Join(d, progName), nil
}

// loadCredentials reads dir/credentials.json; a missing file is empty credentials. warn (may be
// nil) is told when the file is readable by group or others.
func loadCredentials(dir string, warn func(format string, a ...any)) (*credentials, error) {
	path := filepath.Join(dir, credentialsFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &credentials{FormatVersion: 1, Instances: map[string]*entry{}}, nil
	}
	if err != nil {
		return nil, failErr("error", "%s", err.Error())
	}
	if fi, err := os.Stat(path); err == nil && fi.Mode().Perm()&0o077 != 0 && runtime.GOOS != "windows" && warn != nil {
		warn("%s is readable by other users (mode %v); run: chmod 600 %s", path, fi.Mode().Perm(), path)
	}
	var c credentials
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, failErr("error", "%s: %s; delete it and log in again", path, err.Error())
	}
	if c.FormatVersion != 1 {
		return nil, failErr("error", "%s has unknown formatVersion %d; delete it and log in again", path, c.FormatVersion)
	}
	if c.Instances == nil {
		c.Instances = map[string]*entry{}
	}
	return &c, nil
}

// saveCredentials replaces dir/credentials.json atomically: a 0600 temp file in the same
// directory, synced, then renamed over the old one.
func saveCredentials(dir string, c *credentials) (err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return failErr("error", "%s", err.Error())
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, credentialsFile+".*.tmp")
	if err != nil {
		return failErr("error", "%s", err.Error())
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
			err = failErr("error", "writing %s: %s", filepath.Join(dir, credentialsFile), err.Error())
		}
	}()
	if err = f.Chmod(0o600); err != nil { // before any byte is written
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, credentialsFile))
}

// lockCredentials takes dir/credentials.json.lock (design.md Decision 9): O_EXCL create with
// the PID inside, retried every 50 ms; a lock older than 30 s is stale and removed; after 10 s
// it gives up. unlock removes the file.
//
// ponytail: a lock file instead of flock/LockFileEx; two processes taking over the same stale
// lock at once can both get in. Upgrade path: OS locks via golang.org/x/sys if that ever shows.
func lockCredentials(dir string, now func() time.Time) (unlock func(), err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, failErr("error", "%s", err.Error())
	}
	path := filepath.Join(dir, credentialsFile+".lock")
	deadline := now().Add(lockGiveUp)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, werr := f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
			if cerr := f.Close(); werr == nil {
				werr = cerr
			}
			if werr != nil {
				os.Remove(path)
				return nil, failErr("error", "%s", werr.Error())
			}
			return func() { os.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, failErr("error", "%s", err.Error())
		}
		if fi, err := os.Stat(path); err == nil && now().Sub(fi.ModTime()) > lockStale {
			os.Remove(path) // a killed process left it
			continue
		}
		if !now().Before(deadline) {
			return nil, failErr("locked", "could not lock %s; delete it if no katalog command is running", path)
		}
		time.Sleep(lockRetry)
	}
}

// fresh reports whether e can be used as is: a PAT, or an OAuth token with more than 2 minutes left.
func (e *entry) fresh(now time.Time) bool {
	return e.Kind == "pat" || e.ExpiresAt.Sub(now) > refreshMargin
}

// freshToken returns instance's entry with a usable access token, refreshing an OAuth token that
// is near expiry (or always when force, e.g. after a 401) under the lock. After taking the lock it
// re-reads the file and uses another process's refresh if there was one, so a refresh token is
// never presented twice (presenting a used one revokes the whole grant).
//
// ponytail: no KATALOG_TOKEN environment override; it is the CI upgrade (design.md Decision 7)
// and would be checked here first.
func freshToken(ctx context.Context, dir, instance string, now func() time.Time,
	refresh func(ctx context.Context, refreshToken string) (*entry, error), force bool) (*entry, error) {
	notLoggedIn := func() error {
		return loginErr("not_logged_in", "not logged in to %s; run: katalog login --instance %s", instance, instance)
	}
	c, err := loadCredentials(dir, nil)
	if err != nil {
		return nil, err
	}
	old := c.Instances[instance]
	if old == nil {
		return nil, notLoggedIn()
	}
	if old.Kind == "pat" || (!force && old.fresh(now())) {
		return old, nil
	}

	unlock, err := lockCredentials(dir, now)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if c, err = loadCredentials(dir, nil); err != nil {
		return nil, err
	}
	e := c.Instances[instance]
	if e == nil {
		return nil, notLoggedIn()
	}
	if e.AccessToken != old.AccessToken && e.fresh(now()) {
		return e, nil // another process refreshed while we waited
	}
	n, err := refresh(ctx, e.RefreshToken)
	if errors.Is(err, errInvalidGrant) {
		delete(c.Instances, instance)
		if err := saveCredentials(dir, c); err != nil {
			return nil, err
		}
		return nil, loginErr("session_expired", "your login to %s has expired; run: katalog login", instance)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, unreachableErr("could not refresh the login to %s: %s", instance, err.Error())
	}
	n.Handle, n.Kind = e.Handle, "oauth"
	if n.Scopes == nil {
		n.Scopes = e.Scopes
	}
	c.Instances[instance] = n
	if err := saveCredentials(dir, c); err != nil {
		return nil, err
	}
	return n, nil
}
