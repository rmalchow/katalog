package oauth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// bearerMux mounts the oauth /api/v1 handlers plus stand-ins for identity routes behind
// Authenticate, the way cmd/api wires it; sessionUser, if set, plays the cookie session.
func bearerMux(s *Server, sessionUser *identity.User) http.Handler {
	inner := http.NewServeMux()
	user := func(p string, h http.HandlerFunc) { inner.Handle(p, identity.RequireUser(h)) }
	whoami := func(w http.ResponseWriter, r *http.Request) {
		u, _ := identity.UserFrom(r.Context())
		httpx.WriteJSON(w, 200, map[string]string{"handle": u.Handle})
	}
	user("GET /api/v1/me", whoami)
	user("GET /api/v1/admin/users", whoami)
	user("GET /api/v1/auth/token", s.TokenInfo)
	user("GET /api/v1/me/tokens", s.ListTokens)
	user("POST /api/v1/me/tokens", s.CreateToken)
	user("DELETE /api/v1/me/tokens/{id}", s.DeleteToken)
	user("GET /api/v1/me/applications", s.ListApplications)
	user("DELETE /api/v1/me/applications/{id}", s.DeleteApplication)
	h := s.Authenticate(inner, inner)
	if sessionUser != nil {
		h = asUser(sessionUser)(h)
	}
	return h
}

// bearerGrant creates a grant for the built-in CLI client with an access and a refresh token.
func bearerGrant(t *testing.T, s *Server, u *identity.User, resource *string, scopes ...string) (g *Grant, access, refresh string) {
	t.Helper()
	var c Client
	if err := s.DB.First(&c, "client_id = ?", "katalog-cli").Error; err != nil {
		t.Fatal(err)
	}
	g = &Grant{UserID: u.ID, ClientID: c.ID, Scopes: scopes, Resource: resource, LastUsedAt: time.Now()}
	if err := s.DB.Create(g).Error; err != nil {
		t.Fatal(err)
	}
	access, ah := newSecret(prefixAccess)
	refresh, rh := newSecret(prefixRefresh)
	for _, tok := range []*Token{
		{GrantID: g.ID, Kind: TokenAccess, TokenHash: ah, ExpiresAt: time.Now().Add(time.Hour)},
		{GrantID: g.ID, Kind: TokenRefresh, TokenHash: rh, ExpiresAt: time.Now().Add(720 * time.Hour)},
	} {
		if err := s.DB.Create(tok).Error; err != nil {
			t.Fatal(err)
		}
	}
	return g, access, refresh
}

func bearerPAT(t *testing.T, s *Server, u *identity.User, scopes ...string) (*PersonalAccessToken, string) {
	t.Helper()
	token, hash := newSecret(prefixPAT)
	p := &PersonalAccessToken{UserID: u.ID, Name: "laptop git", TokenHash: hash, Scopes: scopes, ExpiresAt: time.Now().Add(24 * time.Hour)}
	if err := s.DB.Create(p).Error; err != nil {
		t.Fatal(err)
	}
	return p, token
}

func bearerDo(h http.Handler, method, target, auth, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func bearerJSON(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	return m
}

func bearerWant(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d (%s)", w.Code, status, w.Body.String())
	}
	if code != "" {
		if got := bearerJSON(t, w)["error"].(map[string]any)["code"]; got != code {
			t.Fatalf("code %v, want %s", got, code)
		}
	}
}

func TestBearerAuthenticates(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	alice, bob := createUser(t, s, "alice"), createUser(t, s, "bob")
	_, access, _ := bearerGrant(t, s, bob, nil, ScopeKatalog)
	_, pat := bearerPAT(t, s, bob, ScopeKatalog)
	h := bearerMux(s, alice)

	// Session path unchanged without a header.
	if m := bearerJSON(t, bearerDo(h, "GET", "/api/v1/me", "", "")); m["handle"] != "alice" {
		t.Fatalf("session: %v", m)
	}
	// Bearer wins over the session user; scheme is case-insensitive.
	for _, auth := range []string{"Bearer " + access, "bearer " + pat} {
		w := bearerDo(h, "GET", "/api/v1/me", auth, "")
		bearerWant(t, w, 200, "")
		if m := bearerJSON(t, w); m["handle"] != "bob" {
			t.Fatalf("%s: %v", auth[:12], m)
		}
	}
}

func TestBearerRejects(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "alice")
	g, access, refresh := bearerGrant(t, s, u, nil, ScopeKatalog)
	off := createUser(t, s, "off", func(u *identity.User) { u.Status = identity.StatusDisabled })
	_, offPAT := bearerPAT(t, s, off, ScopeKatalog)
	expiredPAT, expired := bearerPAT(t, s, u, ScopeKatalog)
	s.DB.Model(expiredPAT).Update("expires_at", time.Now().Add(-time.Minute))
	_, expiredAccess, _ := bearerGrant(t, s, u, nil, ScopeKatalog)
	s.DB.Model(&Token{}).Where("token_hash = ?", hashSecret(expiredAccess)).Update("expires_at", time.Now().Add(-time.Minute))
	h := bearerMux(s, nil)

	for name, tok := range map[string]string{
		"refresh as bearer": refresh, "disabled user": offPAT, "expired pat": expired,
		"expired access": expiredAccess, "unknown": prefixAccess + "nope", "garbage": "x",
	} {
		w := bearerDo(h, "GET", "/api/v1/me", "Bearer "+tok, "")
		bearerWant(t, w, 401, "unauthorized")
		want := `Bearer error="invalid_token", resource_metadata="https://www.katalog.test/.well-known/oauth-protected-resource/api"`
		if got := w.Header().Get("WWW-Authenticate"); got != want {
			t.Fatalf("%s: WWW-Authenticate %q", name, got)
		}
	}
	bearerWant(t, bearerDo(h, "GET", "/api/v1/me", "Basic dTpw", ""), 401, "unauthorized")
	bearerWant(t, bearerDo(h, "GET", "/api/v1/me", "Bearer ", ""), 401, "unauthorized")

	// Verify reports one error for everything; the grant is still fine.
	if _, _, err := s.Verify(t.Context(), refresh); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("refresh: %v", err)
	}
	if _, c, err := s.Verify(t.Context(), access); err != nil || c.Kind != "oauth" || c.ClientID != "katalog-cli" {
		t.Fatalf("access: %v %+v (grant %s)", err, c, g.ID)
	}
}

func TestBearerScopeAndSessionOnly(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "alice", func(u *identity.User) { u.Role = identity.RoleAdmin })
	_, access, _ := bearerGrant(t, s, u, nil, ScopeKatalog)
	_, git := bearerPAT(t, s, u, ScopeGitRead)
	h := bearerMux(s, nil)

	w := bearerDo(h, "GET", "/api/v1/me", "Bearer "+git, "")
	bearerWant(t, w, 403, "insufficient_scope")
	if got := w.Header().Get("WWW-Authenticate"); !strings.Contains(got, `error="insufficient_scope", scope="katalog"`) {
		t.Fatalf("WWW-Authenticate %q", got)
	}
	bearerWant(t, bearerDo(h, "GET", "/api/v1/auth/token", "Bearer "+git, ""), 200, "")

	for _, rq := range [][2]string{
		{"GET", "/api/v1/me/tokens"}, {"POST", "/api/v1/me/tokens"}, {"GET", "/api/v1/me/applications"},
		{"GET", "/api/v1/admin/users"}, {"GET", "/api/v1/admin/instance"}, {"POST", "/api/v1/me/password"}, {"DELETE", "/api/v1/me/identities/x"},
		{"GET", "/api/v1/me/./tokens"}, {"GET", "/api/v1/events"}, // "Token cannot subscribe to events"
	} {
		bearerWant(t, bearerDo(h, rq[0], rq[1], "Bearer "+access, `{}`), 403, "session_required")
	}
}

func TestBearerQuestionnaires(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "alice")
	_, access, _ := bearerGrant(t, s, u, nil, ScopeKatalog)
	inner := http.NewServeMux()
	inner.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	h := s.Authenticate(inner, inner)
	id := "/api/v1/questionnaires/9a3f"
	for _, rq := range [][2]string{
		{"PUT", id + "/answers/goroutines"}, {"POST", id + "/submit"}, {"POST", id + "/decline"}, {"DELETE", id},
	} {
		bearerWant(t, bearerDo(h, rq[0], rq[1], "Bearer "+access, ""), 403, "session_required")
	}
	for _, rq := range [][2]string{
		{"GET", id}, {"GET", id + "/result"}, {"POST", "/api/v1/questionnaires"}, {"POST", id + "/cancel"},
		{"GET", id + "/submit"},
	} {
		bearerWant(t, bearerDo(h, rq[0], rq[1], "Bearer "+access, ""), 204, "")
	}
	// Sessions are not affected.
	bearerWant(t, bearerDo(h, "DELETE", id, "", ""), 204, "")
}

func TestClientLabel(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "alice")
	_, access, _ := bearerGrant(t, s, u, nil, ScopeKatalog)
	_, pat := bearerPAT(t, s, u, ScopeKatalog)
	label := func(tok string) *string {
		_, c, err := s.Verify(t.Context(), tok)
		if err != nil {
			t.Fatal(err)
		}
		return ClientLabel(WithCredential(t.Context(), c))
	}
	if l := label(access); l == nil || *l != "Katalog CLI" {
		t.Fatalf("katalog-cli: %v", l)
	}
	if l := label(pat); l == nil || *l != `token "laptop git"` {
		t.Fatalf("pat: %v", l)
	}
	if l := ClientLabel(t.Context()); l != nil {
		t.Fatalf("no credential: %v", *l)
	}
	if l := ClientLabel(WithCredential(t.Context(), &Credential{Kind: "oauth", ClientName: "Claude Code"})); *l != "Claude Code" {
		t.Fatalf("oauth: %v", *l)
	}
	long := strings.Repeat("é", 150)
	if l := ClientLabel(WithCredential(t.Context(), &Credential{Kind: "oauth", ClientName: long})); len([]rune(*l)) != 100 {
		t.Fatalf("not cut: %d", len([]rune(*l)))
	}
}

func TestBearerPATLastUsedHourly(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "alice")
	p, tok := bearerPAT(t, s, u, ScopeGitWrite)
	lastUsed := func() *time.Time {
		var got PersonalAccessToken
		s.DB.First(&got, "id = ?", p.ID)
		return got.LastUsedAt
	}
	if _, _, err := s.Verify(t.Context(), tok); err != nil {
		t.Fatal(err)
	}
	first := lastUsed()
	if first == nil {
		t.Fatal("last_used_at not written")
	}
	if _, _, err := s.Verify(t.Context(), tok); err != nil {
		t.Fatal(err)
	}
	if !lastUsed().Equal(*first) {
		t.Fatal("last_used_at rewritten within the hour")
	}
	s.DB.Model(p).UpdateColumn("last_used_at", time.Now().Add(-2*time.Hour))
	if _, _, err := s.Verify(t.Context(), tok); err != nil {
		t.Fatal(err)
	}
	if time.Since(*lastUsed()) > time.Minute {
		t.Fatal("last_used_at not bumped after an hour")
	}
}

func TestTokenInfo(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "alice")
	mcp := s.resourceMCP()
	_, access, _ := bearerGrant(t, s, u, &mcp, ScopeKatalog)
	_, pat := bearerPAT(t, s, u, ScopeGitWrite)
	h := bearerMux(s, u)

	m := bearerJSON(t, bearerDo(h, "GET", "/api/v1/auth/token", "Bearer "+access, ""))
	if m["kind"] != "oauth" || m["resource"] != mcp || m["clientId"] != "katalog-cli" ||
		m["user"].(map[string]any)["handle"] != "alice" || m["expiresAt"] == nil {
		t.Fatalf("oauth: %v", m)
	}
	if _, ok := m["name"]; ok {
		t.Fatal("oauth token must not carry a name")
	}
	m = bearerJSON(t, bearerDo(h, "GET", "/api/v1/auth/token", "Bearer "+pat, ""))
	if m["kind"] != "pat" || m["resource"] != nil || m["clientId"] != nil || m["name"] != "laptop git" ||
		len(m["scopes"].([]any)) != 1 || m["scopes"].([]any)[0] != "git:write" {
		t.Fatalf("pat: %v", m)
	}
	// Session (no bearer) → 401.
	bearerWant(t, bearerDo(h, "GET", "/api/v1/auth/token", "", ""), 401, "unauthorized")
}
