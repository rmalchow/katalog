package oauth

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// workbenchRoutes is routesHandler with u (when not nil) as the session of the /api/v1 routes too.
func workbenchRoutes(s *Server, u *identity.User) http.Handler {
	if u == nil {
		return routesHandler(s, nil)
	}
	return asUser(u)(routesHandler(s, u))
}

// workbenchIssue posts to the workbench token endpoint through the real routes as the session of h.
func workbenchIssue(t *testing.T, h http.Handler) map[string]any {
	t.Helper()
	w := routesDo(h, "POST", "/api/v1/me/workbench/token", "", "", "")
	if w.Code != http.StatusCreated {
		t.Fatalf("issue: %d %s", w.Code, w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control %q", w.Header().Get("Cache-Control"))
	}
	return bearerJSON(t, w)
}

func TestWorkbenchTokenIssued(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob := createUser(t, s, "bob")
	h := workbenchRoutes(s, bob)

	m := workbenchIssue(t, h)
	tok, _ := m["accessToken"].(string)
	if !strings.HasPrefix(tok, "katalog_at_") || m["userId"] != bob.ID.String() || m["handle"] != "bob" {
		t.Fatalf("body %v", m)
	}
	exp, err := time.Parse(time.RFC3339, m["expiresAt"].(string))
	if err != nil || exp.Before(time.Now().Add(59*time.Minute)) || exp.After(time.Now().Add(61*time.Minute)) {
		t.Fatalf("expiresAt %v (%v)", m["expiresAt"], err)
	}
	_, c, err := s.Verify(t.Context(), tok)
	if err != nil {
		t.Fatal(err)
	}
	if c.ClientID != WorkbenchClientID || c.ClientName != "Browser workbench" || c.Resource != nil ||
		strings.Join(c.Scopes, " ") != "katalog git:write" {
		t.Fatalf("credential %+v", c)
	}
	// The token description (what git and mcp see).
	w := routesDo(h, "GET", "/api/v1/auth/token", "Bearer "+tok, "", "")
	if d := bearerJSON(t, w); d["clientId"] != WorkbenchClientID || d["resource"] != nil || d["kind"] != "oauth" {
		t.Fatalf("description %v", d)
	}
	// No refresh token was stored.
	var n int64
	s.DB.Model(&Token{}).Where("kind = ?", TokenRefresh).Count(&n)
	if n != 0 {
		t.Fatalf("%d refresh tokens", n)
	}

	// A second issue reuses the grant; both tokens work.
	tok2 := workbenchIssue(t, h)["accessToken"].(string)
	var grants int64
	s.DB.Model(&Grant{}).Where("user_id = ?", bob.ID).Count(&grants)
	if grants != 1 || tok2 == tok {
		t.Fatalf("grants %d", grants)
	}
	for _, x := range []string{tok, tok2} {
		if _, _, err := s.Verify(t.Context(), x); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWorkbenchTokenConcurrentOneGrant(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob := createUser(t, s, "bob")
	h := workbenchRoutes(s, bob)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w := routesDo(h, "POST", "/api/v1/me/workbench/token", "", "", ""); w.Code != 201 {
				t.Errorf("issue: %d %s", w.Code, w.Body)
			}
		}()
	}
	wg.Wait()
	var grants int64
	s.DB.Model(&Grant{}).Where("user_id = ?", bob.ID).Count(&grants)
	if grants != 1 {
		t.Fatalf("grants %d", grants)
	}
}

func TestWorkbenchTokenCannotMint(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob := createUser(t, s, "bob")
	tok := workbenchIssue(t, workbenchRoutes(s, bob))["accessToken"].(string)
	// Bearer requests are refused before the session is looked at (no session here at all).
	anon := workbenchRoutes(s, nil)
	bearerWant(t, routesDo(anon, "POST", "/api/v1/me/workbench/token", "Bearer "+tok, "", ""), 403, "session_required")
	_, pat := bearerPAT(t, s, bob, ScopeKatalog)
	bearerWant(t, routesDo(anon, "POST", "/api/v1/me/workbench/token", "Bearer "+pat, "", ""), 403, "session_required")
	// And the workbench token cannot reach other session-only endpoints either.
	bearerWant(t, routesDo(anon, "POST", "/api/v1/me/tokens", "Bearer "+tok, "application/json", `{"name":"x","scopes":["katalog"]}`), 403, "session_required")
	// Without a session: 401.
	if w := routesDo(anon, "POST", "/api/v1/me/workbench/token", "", "", ""); w.Code != 401 {
		t.Fatalf("anonymous: %d", w.Code)
	}
}

func TestWorkbenchClientRefusedByFlows(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob := createUser(t, s, "bob")
	workbenchIssue(t, workbenchRoutes(s, bob)) // the client row exists now

	rec := authDo(s, bob, http.MethodGet, authQuery(func(q url.Values) { q.Set("client_id", WorkbenchClientID) }))
	if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" {
		t.Fatalf("authorize: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	for name, tc := range map[string]struct {
		h    http.HandlerFunc
		form url.Values
	}{
		"device":  {s.DeviceAuthorization, url.Values{"client_id": {WorkbenchClientID}}},
		"refresh": {s.Token, url.Values{"grant_type": {"refresh_token"}, "client_id": {WorkbenchClientID}, "refresh_token": {"x"}}},
		"code":    {s.Token, url.Values{"grant_type": {"authorization_code"}, "client_id": {WorkbenchClientID}, "code": {"x"}, "redirect_uri": {workbenchClientRedirect}, "code_verifier": {"x"}}},
	} {
		if m := tokenBody(t, tokenPost(s, tc.h, tc.form), 401); m["error"] != "invalid_client" {
			t.Errorf("%s: %v", name, m)
		}
	}
}

func TestWorkbenchApplicationAndDisconnect(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob := createUser(t, s, "bob")
	h := workbenchRoutes(s, bob)
	tok := workbenchIssue(t, h)["accessToken"].(string)
	tok2 := workbenchIssue(t, h)["accessToken"].(string)

	// A CLI grant's refresh sweeps grants without refresh tokens; the workbench grant stays.
	g, _, _ := bearerGrant(t, s, bob, nil, ScopeKatalog)
	if _, err := s.issueTokens(s.DB, g); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Verify(t.Context(), tok); err != nil {
		t.Fatalf("after a CLI refresh: %v", err)
	}

	list := bearerJSON(t, routesDo(h, "GET", "/api/v1/me/applications", "", "", ""))["applications"].([]any)
	var id string
	for _, a := range list {
		if m := a.(map[string]any); m["clientId"] == WorkbenchClientID {
			if m["clientName"] != "Browser workbench" || m["clientKind"] != "builtin" || m["resource"] != nil {
				t.Fatalf("entry %v", m)
			}
			id = m["id"].(string)
		}
	}
	if id == "" || len(list) != 2 {
		t.Fatalf("applications %v", list)
	}
	bearerWant(t, routesDo(h, "DELETE", "/api/v1/me/applications/"+id, "", "", ""), 204, "")
	for _, x := range []string{tok, tok2} {
		if _, _, err := s.Verify(t.Context(), x); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("after disconnect: %v", err)
		}
	}
}

func TestWorkbenchRevokeDeletesOnlyThatToken(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob := createUser(t, s, "bob")
	h := workbenchRoutes(s, bob)
	tok := workbenchIssue(t, h)["accessToken"].(string)
	other := workbenchIssue(t, h)["accessToken"].(string)

	// Another client's id deletes nothing.
	if w := revokePost(s, tok, "katalog-cli"); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if _, _, err := s.Verify(t.Context(), tok); err != nil {
		t.Fatalf("foreign revoke: %v", err)
	}
	if w := revokePost(s, tok, WorkbenchClientID); w.Code != 200 || w.Body.Len() != 0 {
		t.Fatalf("revoke: %d %q", w.Code, w.Body)
	}
	if _, _, err := s.Verify(t.Context(), tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("revoked token: %v", err)
	}
	if _, _, err := s.Verify(t.Context(), other); err != nil {
		t.Fatalf("the other tunnel's token: %v", err)
	}
}
