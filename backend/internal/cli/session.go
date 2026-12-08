package cli

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync"
)

// session is one command's view of an instance: where it is, the stored login (nil when the
// command runs anonymously) and an api client whose token refreshes itself.
type session struct {
	c        *ctx
	dir      string // the credentials directory
	instance string
	api      *apiClient
	entry    *entry // nil when not logged in; updated by fresh
	refresh  func(ctx context.Context, refreshToken string) (*entry, error)
}

// session resolves the instance (design.md Decision 5) and loads its login. Without a login,
// requireLogin fails with not_logged_in; otherwise the api client is anonymous.
func (c *ctx) session(requireLogin bool) (*session, error) {
	dir, err := configDir(c.Getenv)
	if err != nil {
		return nil, err
	}
	if c.isBridged() {
		return c.bridgedSession(dir)
	}
	creds, err := loadCredentials(dir, c.warn)
	if err != nil {
		return nil, err
	}
	inst, err := c.instance(creds.Current)
	if err != nil {
		return nil, err
	}
	s := &session{c: c, dir: dir, instance: inst, entry: creds.Instances[inst], refresh: refresherFor(inst)}
	if s.entry == nil {
		if requireLogin {
			return nil, loginErr("not_logged_in", "not logged in to %s", inst).withHint("run: katalog login --instance %s", inst)
		}
		s.api = newAPIClient(inst, nil)
		return s, nil
	}
	s.api = newAPIClient(inst, s.token)
	return s, nil
}

// bridgedSession is the session of bridged mode (workbench-bridged-cli design.md Decision 2): the
// instance resolved as always but without the credentials file, an api client on the bridge
// without a token, and a synthetic entry of kind "bridged" whose handle is the bridge's user.
func (c *ctx) bridgedSession(dir string) (*session, error) {
	inst, err := c.instance("")
	if err != nil {
		return nil, err
	}
	c.bridgeOrigin = originOf(inst)
	s := &session{c: c, dir: dir, instance: inst, api: newAPIClient(c.bridge, nil), entry: &entry{Kind: "bridged"}}
	var me struct{ Handle string }
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/me", nil, nil, &me); err != nil {
		return nil, err
	}
	s.entry.Handle = me.Handle
	return s, nil
}

// refresherFor is the refresh func for freshToken against instance: it fetches the instance's
// metadata on first use only, so commands with a fresh token never ask for it.
func refresherFor(instance string) func(ctx context.Context, refreshToken string) (*entry, error) {
	var (
		mu sync.Mutex
		md *metadata
	)
	return func(ctx context.Context, rt string) (*entry, error) {
		mu.Lock()
		defer mu.Unlock()
		if md == nil {
			m, err := fetchMetadata(ctx, tokenHTTP, instance)
			if err != nil {
				return nil, err
			}
			md = m
		}
		return refresh(ctx, md, rt)
	}
}

// fresh returns the login with a usable access token, refreshing under the lock when it is near
// expiry or force is set (a no-op for a PAT). Call it before starting git (design.md Decision 9)
// so the credential helper child finds a fresh token.
func (s *session) fresh(ctx context.Context, force bool) (*entry, error) {
	if s.entry != nil && s.entry.Kind == "bridged" {
		return s.entry, nil // the bridge holds the token
	}
	e, err := freshToken(ctx, s.dir, s.instance, s.c.Now, s.refresh, force)
	if err != nil {
		return nil, err
	}
	s.entry = e
	return e, nil
}

// token is the api client's token func.
func (s *session) token(ctx context.Context, force bool) (string, error) {
	e, err := s.fresh(ctx, force)
	if err != nil {
		return "", err
	}
	return e.AccessToken, nil
}

// do is apiClient.do plus the login-specific 401 handling: a PAT the api no longer accepts is
// forgotten (PATs are never refreshed, so the forced retry could not help), and an OAuth login
// still refused after the forced refresh says so. Commands call this, not s.api.do.
func (s *session) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	_, err := s.doStatus(ctx, method, path, query, body, out)
	return err
}

// doStatus is do that also returns the 2xx status of the answer.
func (s *session) doStatus(ctx context.Context, method, path string, query url.Values, body, out any) (int, error) {
	status, err := s.api.doStatus(ctx, method, path, query, body, out)
	var e *Error
	if s.entry == nil || !errors.As(err, &e) || e.Status != http.StatusUnauthorized {
		return status, err
	}
	if s.entry.Kind == "bridged" {
		return 0, loginErr("session_expired", "your Katalog session in the browser ended; sign in again in the workbench")
	}
	if s.entry.Kind == "pat" {
		if ferr := s.forget(s.entry.AccessToken); ferr != nil {
			return 0, ferr
		}
		return 0, loginErr("session_expired", "your personal access token for %s is no longer valid; run katalog login", s.instance)
	}
	return 0, loginErr("session_expired", "your login to %s is no longer valid; run: katalog login", s.instance)
}

// forget removes the instance's entry if it still holds accessToken (another process may have
// logged in again meanwhile).
func (s *session) forget(accessToken string) error {
	unlock, err := lockCredentials(s.dir, s.c.Now)
	if err != nil {
		return err
	}
	defer unlock()
	creds, err := loadCredentials(s.dir, nil)
	if err != nil {
		return err
	}
	if e := creds.Instances[s.instance]; e == nil || e.AccessToken != accessToken {
		return nil
	}
	delete(creds.Instances, s.instance)
	return saveCredentials(s.dir, creds)
}
