package oauth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// routesHandler wires the routes the way cmd/api does, with u as the signed-in session.
func routesHandler(s *Server, u *identity.User) http.Handler {
	api := http.NewServeMux()
	MountAPI(api, s)
	root := http.NewServeMux()
	MountRoot(root, s, func(h http.Handler) http.Handler { return identity.CrossOrigin(asUser(u)(h)) })
	root.Handle("/api/v1/", identity.CrossOrigin(s.Authenticate(api, api)))
	return root
}

func routesDo(h http.Handler, method, target, auth, ctype, body string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const form = "application/x-www-form-urlencoded"

func TestRoutesWorkedExample(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	h := routesHandler(s, createUser(t, s, "ruben"))
	const cb = "http://127.0.0.1:19876/mcp/oauth/callback"
	const mcp = "https://www.katalog.test/mcp"

	w := routesDo(h, "POST", "/oauth/register", "", "application/json",
		`{"client_name":"opencode","redirect_uris":["`+cb+`"],"grant_types":["authorization_code","refresh_token"],"response_types":["code"],"token_endpoint_auth_method":"none"}`)
	if w.Code != 201 {
		t.Fatalf("register: %d %s", w.Code, w.Body)
	}
	clientID := bearerJSON(t, w)["client_id"].(string)

	q := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {cb}, "code_challenge": {testChallenge},
		"code_challenge_method": {"S256"}, "state": {"af0ifjsldkj"}, "scope": {"katalog"}, "resource": {mcp}}
	if w = routesDo(h, "GET", "/oauth/authorize?"+q.Encode(), "", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "opencode") {
		t.Fatalf("consent: %d %s", w.Code, w.Body)
	}
	q.Set("decision", "allow")
	w = routesDo(h, "POST", "/oauth/authorize", "", form, q.Encode())
	loc, _ := url.Parse(w.Header().Get("Location"))
	code := loc.Query().Get("code")
	if w.Code != 302 || code == "" || loc.Query().Get("state") != "af0ifjsldkj" {
		t.Fatalf("allow: %d %q", w.Code, w.Header().Get("Location"))
	}

	tok := func(f url.Values) *httptest.ResponseRecorder {
		return routesDo(h, "POST", "/oauth/token", "", form, f.Encode(), "Sec-Fetch-Site", "cross-site", "Origin", "https://app.example")
	}
	w = tok(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {clientID}, "redirect_uri": {cb}, "code_verifier": {testVerifier}, "resource": {mcp}})
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("token (cross-site must pass): %d %s", w.Code, w.Body)
	}
	pair := bearerJSON(t, w)
	access, refresh := "Bearer "+pair["access_token"].(string), pair["refresh_token"].(string)

	w = routesDo(h, "GET", "/api/v1/auth/token", access, "", "")
	if got := bearerJSON(t, w); w.Code != 200 || got["kind"] != "oauth" || got["resource"] != mcp {
		t.Fatalf("token info: %d %v", w.Code, got)
	}

	refreshForm := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID}}
	if w = tok(refreshForm); w.Code != 200 {
		t.Fatalf("refresh: %d %s", w.Code, w.Body)
	}
	newAccess := "Bearer " + bearerJSON(t, w)["access_token"].(string)
	w = tok(refreshForm)
	if w.Code != 400 || bearerJSON(t, w)["error"] != "invalid_grant" {
		t.Fatalf("reuse: %d %s", w.Code, w.Body)
	}
	bearerWant(t, routesDo(h, "GET", "/api/v1/auth/token", newAccess, "", ""), 401, "unauthorized")
}

func TestRoutesBuiltinCLIAndCrossSite(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	h := routesHandler(s, createUser(t, s, "ruben"))
	q := url.Values{"response_type": {"code"}, "client_id": {"katalog-cli"}, "redirect_uri": {"http://127.0.0.1:49731/callback"},
		"code_challenge": {testChallenge}, "code_challenge_method": {"S256"}, "state": {"s"}, "scope": {"katalog git:write"},
		"resource": {"https://www.katalog.test/api"}, "decision": {"allow"}}
	w := routesDo(h, "POST", "/oauth/authorize", "", form, q.Encode())
	if loc := w.Header().Get("Location"); w.Code != 302 || !strings.HasPrefix(loc, "http://127.0.0.1:49731/callback?code=") {
		t.Fatalf("cli authorize: %d %q", w.Code, loc)
	}
	w = routesDo(h, "POST", "/oauth/authorize", "", form, q.Encode(), "Sec-Fetch-Site", "cross-site")
	if w.Code != 403 {
		t.Fatalf("cross-site authorize: %d", w.Code)
	}
	if w = routesDo(h, "OPTIONS", "/oauth/token", "", "", ""); w.Code != 204 {
		t.Fatalf("preflight: %d", w.Code)
	}
	if w = routesDo(h, "GET", "/.well-known/oauth-protected-resource/mcp", "", "", ""); w.Code != 200 {
		t.Fatalf("metadata: %d", w.Code)
	}
}
