package oauth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func tokenPost(s *Server, h http.HandlerFunc, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func tokenBody(t *testing.T, w *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d (%s)", w.Code, status, w.Body.String())
	}
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	return m
}

func tokenCode(t *testing.T, s *Server, redirect string) string {
	t.Helper()
	c, err := s.lookupClient(t.Context(), "katalog-cli")
	if err != nil {
		t.Fatal(err)
	}
	res := s.resourceMCP()
	code, err := s.issueCode(t.Context(), c, createUser(t, s, fmt.Sprintf("tok%d", userSeq.Add(1))), redirect, testChallenge, []string{"katalog"}, &res)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func TestTokenEndpoint(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	const redirect = "http://127.0.0.1:49731/callback"
	exchange := func(code string) url.Values {
		return url.Values{"grant_type": {"authorization_code"}, "client_id": {"katalog-cli"}, "code": {code},
			"redirect_uri": {redirect}, "code_verifier": {testVerifier}}
	}

	w := tokenPost(s, s.Token, exchange(tokenCode(t, s, redirect)))
	b := tokenBody(t, w, 200)
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Pragma") != "no-cache" {
		t.Fatalf("headers %v", w.Header())
	}
	if b["token_type"] != "Bearer" || b["scope"] != "katalog" || b["expires_in"] != float64(3600) ||
		!strings.HasPrefix(b["access_token"].(string), prefixAccess) || !strings.HasPrefix(b["refresh_token"].(string), prefixRefresh) {
		t.Fatalf("body %v", b)
	}

	// refresh through the endpoint, then reuse of the old token
	rt := b["refresh_token"].(string)
	refresh := url.Values{"grant_type": {"refresh_token"}, "client_id": {"katalog-cli"}, "refresh_token": {rt}}
	b2 := tokenBody(t, tokenPost(s, s.Token, refresh), 200)
	if b2["refresh_token"] == rt || b2["scope"] != "katalog" {
		t.Fatalf("refresh body %v", b2)
	}
	if got := tokenBody(t, tokenPost(s, s.Token, refresh), 400)["error"]; got != "invalid_grant" {
		t.Fatalf("reuse: %v", got)
	}

	// JSON instead of form
	r := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(`{"client_id":"katalog-cli","grant_type":"refresh_token"}`))
	r.Header.Set("Content-Type", "application/json")
	jw := httptest.NewRecorder()
	s.Token(jw, r)
	if got := tokenBody(t, jw, 400)["error"]; got != "invalid_request" {
		t.Fatalf("json: %v", got)
	}

	code := tokenCode(t, s, redirect)
	fresh := tokenBody(t, tokenPost(s, s.Token, exchange(tokenCode(t, s, redirect))), 200)["refresh_token"].(string)
	for name, tc := range map[string]struct {
		form   url.Values
		status int
		want   string
	}{
		"unknown client":    {url.Values{"grant_type": {"refresh_token"}, "client_id": {"nope"}, "refresh_token": {"x"}}, 401, "invalid_client"},
		"missing client_id": {url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"x"}}, 400, "invalid_request"},
		"bad grant type":    {url.Values{"grant_type": {"password"}, "client_id": {"katalog-cli"}}, 400, "unsupported_grant_type"},
		"missing verifier":  {url.Values{"grant_type": {"authorization_code"}, "client_id": {"katalog-cli"}, "code": {code}, "redirect_uri": {redirect}}, 400, "invalid_request"},
		"missing refresh":   {url.Values{"grant_type": {"refresh_token"}, "client_id": {"katalog-cli"}}, 400, "invalid_request"},
		"bad code":          {exchange("nonsense"), 400, "invalid_grant"},
		"wrong resource": {func() url.Values {
			v := exchange(code)
			v.Set("resource", "https://other.example/mcp")
			return v
		}(), 400, "invalid_target"},
		"scope exceeds": {url.Values{"grant_type": {"refresh_token"}, "client_id": {"katalog-cli"}, "refresh_token": {fresh}, "scope": {"git:write"}}, 400, "invalid_scope"},
	} {
		t.Run(name, func(t *testing.T) {
			m := tokenBody(t, tokenPost(s, s.Token, tc.form), tc.status)
			if m["error"] != tc.want || m["error_description"] == "" {
				t.Fatalf("body %v, want %s", m, tc.want)
			}
		})
	}
}
