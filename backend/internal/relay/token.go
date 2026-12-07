package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// workbenchClientID is the api's built-in client the relay's tokens belong to.
const workbenchClientID = "katalog-workbench"

// sessionCookieName is the api's session cookie; the relay keeps and forwards only this one.
const sessionCookieName = "katalog_session"

var (
	// errSignedOut: the api refused the session (401 or 403).
	errSignedOut = errors.New("relay: the session is not signed in")
	// errSessionExpired: the tunnel's session ended; the bridge answers 401 session_expired until
	// the page re-attaches a new one.
	errSessionExpired = errors.New("relay: the tunnel's session expired")
)

// token is a workbench access token as POST /api/v1/me/workbench/token returns it.
type token struct {
	Access    string    `json:"accessToken"`
	ExpiresAt time.Time `json:"expiresAt"`
	UserID    uuid.UUID `json:"userId"`
	Handle    string    `json:"handle"`
}

// tokenClient talks to the api for the relay: issuing and revoking workbench tokens, checking
// sessions. Every request carries the public host, as a browser request through Traefik would.
type tokenClient struct {
	api        string // internal api URL, no trailing slash
	publicHost string
	http       *http.Client
}

// sessionCookies keeps only the session cookies of a Cookie header (a browser may send a host-only
// and a domain one), so the relay holds nothing else of the learner's.
func sessionCookies(r *http.Request) string {
	var parts []string
	for _, c := range r.CookiesNamed(sessionCookieName) {
		parts = append(parts, sessionCookieName+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func (c *tokenClient) do(ctx context.Context, method, path, cookie string, body io.Reader, ctype string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.api+path, body)
	if err != nil {
		return nil, err
	}
	req.Host = c.publicHost
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", c.publicHost)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	return c.http.Do(req)
}

// issue obtains a workbench token for the session in cookie: errSignedOut when the api refuses the
// session, another error when it cannot be asked.
func (c *tokenClient) issue(ctx context.Context, cookie string) (token, error) {
	if cookie == "" {
		return token{}, errSignedOut
	}
	resp, err := c.do(ctx, http.MethodPost, "/api/v1/me/workbench/token", cookie, nil, "")
	if err != nil {
		return token{}, fmt.Errorf("relay: workbench token: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusCreated:
	case http.StatusUnauthorized, http.StatusForbidden:
		return token{}, errSignedOut
	default:
		return token{}, fmt.Errorf("relay: workbench token: api answered %d", resp.StatusCode)
	}
	var t token
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&t); err != nil || t.Access == "" || t.UserID == uuid.Nil {
		return token{}, fmt.Errorf("relay: workbench token: unreadable answer (%v)", err)
	}
	return t, nil
}

// signedIn reports whether the session in cookie is still signed in (GET /api/v1/me): false only
// when the api says so, an error when it cannot be asked.
func (c *tokenClient) signedIn(ctx context.Context, cookie string) (bool, error) {
	resp, err := c.do(ctx, http.MethodGet, "/api/v1/me", cookie, nil, "")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	switch {
	case resp.StatusCode == http.StatusOK:
		return true, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return false, nil
	}
	return false, fmt.Errorf("relay: session check: api answered %d", resp.StatusCode)
}

// revoke deletes a workbench token at /oauth/revoke, best effort: it expires within the hour anyway.
func (c *tokenClient) revoke(ctx context.Context, access string) {
	if access == "" {
		return
	}
	form := url.Values{"token": {access}, "client_id": {workbenchClientID}}.Encode()
	resp, err := c.do(ctx, http.MethodPost, "/oauth/revoke", "", strings.NewReader(form), "application/x-www-form-urlencoded")
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	resp.Body.Close()
}
