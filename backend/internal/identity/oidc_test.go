package identity

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
)

var oidcKey = func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
}()

// oidcFake is a minimal IdP: discovery, JWKS and a token endpoint that checks PKCE and
// returns an RS256 ID token with the claims the test set.
type oidcFake struct {
	*httptest.Server
	down atomic.Bool

	mu        sync.Mutex
	challenge string
	claims    map[string]any
}

func oidcB64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newOIDCFake(t *testing.T) *oidcFake {
	f := &oidcFake{}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		if f.down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": f.URL, "authorization_endpoint": f.URL + "/auth", "token_endpoint": f.URL + "/token",
			"jwks_uri": f.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": oidcB64(oidcKey.N.Bytes()), "e": oidcB64(big.NewInt(int64(oidcKey.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if r.FormValue("code") != "good-code" || oidcB64(sum[:]) != f.challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "at", "token_type": "Bearer", "expires_in": 3600, "id_token": oidcSign(f.claims),
		})
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func oidcSign(claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	p, _ := json.Marshal(claims)
	in := oidcB64(h) + "." + oidcB64(p)
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(nil, oidcKey, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return in + "." + oidcB64(sig)
}

type oidcEnv struct {
	s    *Service
	fake *oidcFake
	mux  *http.ServeMux
}

// newOIDCEnv wires provider "dex" (provisioning as given) to a fake IdP, behind a test mux.
func newOIDCEnv(t *testing.T, provisioning string) *oidcEnv {
	s, _ := newTestService(t)
	fake := newOIDCFake(t)
	o := NewOIDC(s, []config.OIDCProvider{{
		ID: "dex", Name: "Dex (dev)", Issuer: fake.URL, ClientID: "katalog", ClientSecret: "secret", Provisioning: provisioning,
	}})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/auth/providers", o.Providers)
	mux.Handle("GET /api/v1/auth/oidc/{provider}/start", Authenticate(s, http.HandlerFunc(o.Start)))
	mux.Handle("GET /api/v1/auth/oidc/{provider}/callback", Authenticate(s, http.HandlerFunc(o.Callback)))
	return &oidcEnv{s: s, fake: fake, mux: mux}
}

// oidcStart runs start and returns the response, plus the flow cookie and redirect query when redirected to the IdP.
func (e *oidcEnv) oidcStart(t *testing.T, query string, session *http.Cookie) (*httptest.ResponseRecorder, *http.Cookie, url.Values) {
	t.Helper()
	w := serve(e.mux, "GET", "/api/v1/auth/oidc/dex/start?"+query, "", session)
	if w.Code != http.StatusFound {
		t.Fatalf("start: status %d %s", w.Code, w.Body)
	}
	loc, _ := url.Parse(w.Header().Get("Location"))
	if !strings.HasPrefix(loc.String(), e.fake.URL+"/auth") {
		return w, nil, nil
	}
	return w, responseCookie(w, oidcCookie), loc.Query()
}

// oidcLogin runs start and callback; claims get iss/aud/exp/nonce defaults unless set.
func (e *oidcEnv) oidcLogin(t *testing.T, query string, claims map[string]any, session *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	_, flow, q := e.oidcStart(t, query, session)
	if flow == nil {
		t.Fatal("start did not redirect to the IdP")
	}
	if q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("state") == "" {
		t.Fatalf("authorization URL lacks PKCE/nonce/state: %v", q)
	}
	full := map[string]any{"iss": e.fake.URL, "aud": "katalog", "exp": time.Now().Add(time.Hour).Unix(),
		"iat": time.Now().Unix(), "nonce": q.Get("nonce")}
	for k, v := range claims {
		full[k] = v
	}
	e.fake.mu.Lock()
	e.fake.challenge, e.fake.claims = q.Get("code_challenge"), full
	e.fake.mu.Unlock()

	r := httptest.NewRequest("GET", "/api/v1/auth/oidc/dex/callback?code=good-code&state="+url.QueryEscape(q.Get("state")), nil)
	r.AddCookie(flow)
	if session != nil {
		r.AddCookie(session)
	}
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	return w
}

func oidcExpect(t *testing.T, w *httptest.ResponseRecorder, location string, session bool) {
	t.Helper()
	if w.Code != http.StatusFound || w.Header().Get("Location") != location {
		t.Fatalf("got %d Location %q, want %q (body %s)", w.Code, w.Header().Get("Location"), location, w.Body)
	}
	if c := responseCookie(w, sessionCookie); (c != nil && c.MaxAge > 0) != session {
		t.Fatalf("session cookie %v, want session=%v", c, session)
	}
}

func (e *oidcEnv) oidcLink(t *testing.T, u *User, sub string) {
	t.Helper()
	if err := e.s.DB.Create(&OIDCIdentity{UserID: u.ID, Provider: "dex", Subject: sub}).Error; err != nil {
		t.Fatal(err)
	}
}

func (e *oidcEnv) oidcUserBySub(t *testing.T, sub string) *User {
	t.Helper()
	var u User
	err := e.s.DB.Joins("JOIN oidc_identities i ON i.user_id = users.id").
		Where("i.provider = 'dex' AND i.subject = ?", sub).First(&u).Error
	if err != nil {
		return nil
	}
	return &u
}

const oidcSignin = "http://katalog.test/signin?error="

func TestSafeReturnTo(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"/settings?x=1": "/settings?x=1", "": "/", "settings": "/", "https://evil.example/": "/",
		"//evil.example/": "/", `/\evil.example`: "/", "/a\x00b": "/",
		"https://admin.katalog.acmealias.org/": "/", // no admin URL configured: nothing absolute
	} {
		if got := safeReturnTo(in, ""); got != want {
			t.Errorf("safeReturnTo(%q, \"\") = %q, want %q", in, got, want)
		}
	}
}

// TestSafeReturnToAdmin is design.md Decision 2's table. Its TypeScript twin is in
// frontend/projects/shared/src/return-to.spec.ts: change both together.
func TestSafeReturnToAdmin(t *testing.T) {
	t.Parallel()
	const admin = "https://admin.katalog.acmealias.org"
	for _, tc := range []struct{ in, want string }{
		{"/katas", "/katas"},
		{admin + "/users?status=pending", admin + "/users?status=pending"},
		{admin, admin},
		{"https://admin.katalog.acmealias.org.evil.example/", "/"},
		{"http://admin.katalog.acmealias.org/", "/"},
		{"https://ops@admin.katalog.acmealias.org/", "/"},
		{"https://www.katalog.acmealias.org/katas", "/"},
		{"//admin.katalog.acmealias.org/", "/"},
	} {
		if got := safeReturnTo(tc.in, admin); got != tc.want {
			t.Errorf("safeReturnTo(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSafeReturnToExtraOrigins(t *testing.T) {
	t.Parallel()
	origins := []string{"https://admin.katalog.acmealias.org", "https://www.katalog.localhost", "https://admin.katalog.localhost"}
	for _, tc := range []struct{ in, want string }{
		{"https://www.katalog.localhost/katas/mine", "https://www.katalog.localhost/katas/mine"},
		{"https://ADMIN.katalog.localhost/users", "https://ADMIN.katalog.localhost/users"},
		{"https://admin.katalog.acmealias.org/", "https://admin.katalog.acmealias.org/"},
		{"http://www.katalog.localhost/", "/"},
		{"https://www.katalog.localhost.evil.example/", "/"},
		{"https://x@www.katalog.localhost/", "/"},
		{"https://www.katalog.acmealias.org/", "/"},
	} {
		if got := safeReturnTo(tc.in, origins...); got != tc.want {
			t.Errorf("safeReturnTo(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestOIDCReturnToAdminPath(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "off")
	u := createUser(t, e.s, "known@example.com")
	e.oidcLink(t, u, "sub-1")
	// The admin app is a local path of the public site (admin-path); the former admin host is not
	// a destination any more.
	w := e.oidcLogin(t, "returnTo="+url.QueryEscape("/admin/approvals"), map[string]any{"sub": "sub-1"}, nil)
	oidcExpect(t, w, "http://katalog.test/admin/approvals", true)
	w = e.oidcLogin(t, "returnTo="+url.QueryEscape("https://admin.katalog.acmealias.org/approvals"), map[string]any{"sub": "sub-1"}, nil)
	oidcExpect(t, w, "http://katalog.test/", true)
}

func TestOIDCReturnToExtraOrigin(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "off")
	e.s.Cfg.CookieDomain = "katalog.acmealias.org"
	e.s.Cfg.ExtraOrigins = []string{"https://www.katalog.localhost"}
	u := createUser(t, e.s, "known@example.com")
	e.oidcLink(t, u, "sub-1")
	w := e.oidcLogin(t, "returnTo="+url.QueryEscape("https://www.katalog.localhost/katas/mine"), map[string]any{"sub": "sub-1"}, nil)
	oidcExpect(t, w, "https://www.katalog.localhost/katas/mine", true)
	if c := responseCookie(w, sessionCookie); c.Domain != "" {
		t.Fatalf("session cookie outside the cookie domain must be host-only, got %q", c.Domain)
	}
}

func TestOIDCKnownIdentitySignsIn(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "off")
	u := createUser(t, e.s, "known@example.com")
	e.oidcLink(t, u, "sub-1")
	w := e.oidcLogin(t, "returnTo=/settings", map[string]any{"sub": "sub-1", "email": "New@Example.com"}, nil)
	oidcExpect(t, w, "http://katalog.test/settings", true)
	var id OIDCIdentity
	e.s.DB.First(&id, "subject = 'sub-1'")
	if id.Email != "New@Example.com" {
		t.Fatalf("identity email not refreshed: %q", id.Email)
	}
	if c := responseCookie(w, oidcCookie); c == nil || c.MaxAge >= 0 {
		t.Fatalf("flow cookie not cleared: %v", c)
	}
}

func TestOIDCStateMismatch(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "on")
	_, flow, _ := e.oidcStart(t, "", nil)
	r := httptest.NewRequest("GET", "/api/v1/auth/oidc/dex/callback?code=good-code&state=forged", nil)
	r.AddCookie(flow)
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	oidcExpect(t, w, oidcSignin+"state_mismatch", false)

	// No cookie at all.
	oidcExpect(t, serve(e.mux, "GET", "/api/v1/auth/oidc/dex/callback?code=good-code&state=x", "", nil), oidcSignin+"state_mismatch", false)
}

func TestOIDCNonceMismatch(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "on")
	w := e.oidcLogin(t, "", map[string]any{"sub": "sub-n", "nonce": "other"}, nil)
	oidcExpect(t, w, oidcSignin+"idp_error", false)
	if e.oidcUserBySub(t, "sub-n") != nil {
		t.Fatal("user created despite nonce mismatch")
	}
}

func TestOIDCOpenRedirect(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "on")
	w := e.oidcLogin(t, "returnTo="+url.QueryEscape("//evil.example/"), map[string]any{"sub": "sub-r"}, nil)
	oidcExpect(t, w, "http://katalog.test/", true)
}

func TestOIDCProvisioningOff(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "off")
	w := e.oidcLogin(t, "", map[string]any{"sub": "sub-off", "preferred_username": "bob"}, nil)
	oidcExpect(t, w, oidcSignin+"not_provisioned", false)
	if e.oidcUserBySub(t, "sub-off") != nil {
		t.Fatal("user created with provisioning off")
	}
}

func TestOIDCProvisioningOnSuffixesHandle(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "on")
	createUser(t, e.s, "", func(u *User) { u.Handle = "alice" })
	w := e.oidcLogin(t, "", map[string]any{"sub": "sub-a", "preferred_username": "alice",
		"email": "Alice@Example.com", "email_verified": true, "name": "Alice"}, nil)
	oidcExpect(t, w, "http://katalog.test/", true)
	u := e.oidcUserBySub(t, "sub-a")
	if u == nil || u.Handle != "alice-2" || u.Status != StatusActive || u.Email == nil ||
		*u.Email != "alice@example.com" || u.EmailVerifiedAt == nil || u.DisplayName != "Alice" {
		t.Fatalf("provisioned user = %+v", u)
	}
}

func TestOIDCProvisioningApproval(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "approval")
	w := e.oidcLogin(t, "", map[string]any{"sub": "sub-p", "preferred_username": "carol"}, nil)
	oidcExpect(t, w, oidcSignin+"account_pending", false)
	if u := e.oidcUserBySub(t, "sub-p"); u == nil || u.Status != StatusPending {
		t.Fatalf("user = %+v, want pending", u)
	}
}

func TestOIDCUnverifiedEmailNotStored(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "on")
	w := e.oidcLogin(t, "", map[string]any{"sub": "sub-u", "email": "dave@example.com", "email_verified": false}, nil)
	oidcExpect(t, w, "http://katalog.test/", true)
	u := e.oidcUserBySub(t, "sub-u")
	if u == nil || u.Email != nil || u.Handle != "dave" {
		t.Fatalf("user = %+v, want no email, handle dave", u)
	}
}

func TestOIDCVerifiedEmailInUse(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "on")
	createUser(t, e.s, "ruben@example.org")
	w := e.oidcLogin(t, "", map[string]any{"sub": "sub-e", "email": "ruben@example.org", "email_verified": true}, nil)
	oidcExpect(t, w, oidcSignin+"email_in_use", false)
	if e.oidcUserBySub(t, "sub-e") != nil {
		t.Fatal("user or identity created")
	}
}

func TestOIDCPendingUser(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "on")
	u := createUser(t, e.s, "pending@example.com", withStatus(StatusPending))
	e.oidcLink(t, u, "sub-pu")
	oidcExpect(t, e.oidcLogin(t, "", map[string]any{"sub": "sub-pu"}, nil), oidcSignin+"account_pending", false)
}

func TestOIDCLinkMode(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "off")
	u := createUser(t, e.s, "me@example.com")
	session := signedInClient(t, e.s, u)

	w := e.oidcLogin(t, "mode=link&returnTo=/settings", map[string]any{"sub": "sub-l"}, session)
	oidcExpect(t, w, "http://katalog.test/settings", false)
	if got := e.oidcUserBySub(t, "sub-l"); got == nil || got.ID != u.ID {
		t.Fatalf("identity linked to %+v, want %s", got, u.ID)
	}
	// Linking again is a no-op.
	oidcExpect(t, e.oidcLogin(t, "mode=link&returnTo=/settings", map[string]any{"sub": "sub-l"}, session), "http://katalog.test/settings", false)

	other := createUser(t, e.s, "other@example.com")
	e.oidcLink(t, other, "sub-other")
	oidcExpect(t, e.oidcLogin(t, "mode=link", map[string]any{"sub": "sub-other"}, session), oidcSignin+"identity_in_use", false)

	// A second identity at the same provider violates UNIQUE (user_id, provider).
	oidcExpect(t, e.oidcLogin(t, "mode=link", map[string]any{"sub": "sub-l2"}, session), oidcSignin+"identity_in_use", false)

	w, flow, _ := e.oidcStart(t, "mode=link", nil)
	if flow != nil || w.Header().Get("Location") != oidcSignin+"link_requires_session" {
		t.Fatalf("link without session: Location %q", w.Header().Get("Location"))
	}
}

func TestOIDCDiscoveryRetried(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "on")
	e.fake.down.Store(true)
	w, flow, _ := e.oidcStart(t, "", nil)
	if flow != nil || w.Header().Get("Location") != oidcSignin+"idp_unavailable" {
		t.Fatalf("Location %q, want idp_unavailable", w.Header().Get("Location"))
	}
	e.fake.down.Store(false)
	oidcExpect(t, e.oidcLogin(t, "", map[string]any{"sub": "sub-d"}, nil), "http://katalog.test/", true)
}

func TestOIDCProvidersList(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "approval")
	w := serve(e.mux, "GET", "/api/v1/auth/providers", "", nil)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"providers":[{"id":"dex","name":"Dex (dev)"}]}` {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
}

func TestOIDCProvisioningEmitsAdminEvent(t *testing.T) {
	t.Parallel()
	e := newOIDCEnv(t, "on")
	admin := createUser(t, e.s, "admin@example.org", withRole(RoleAdmin))
	ws := watch(t, e.s, admin.ID)
	e.oidcLogin(t, "", map[string]any{"sub": "sub-e", "preferred_username": "erin"}, nil)
	ws[0].want("admin.users.changed", map[string]any{"user": e.oidcUserBySub(t, "sub-e").ID.String()})
}
