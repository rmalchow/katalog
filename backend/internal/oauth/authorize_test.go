package oauth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// authQuery is a valid request for the "app" client from createClient.
func authQuery(mods ...func(url.Values)) url.Values {
	q := url.Values{
		"response_type": {"code"}, "client_id": {"app"}, "redirect_uri": {testRedirect},
		"code_challenge": {testChallenge}, "code_challenge_method": {"S256"},
		"state": {"xyz"}, "scope": {"katalog git:write"}, "resource": {"https://www.katalog.test/mcp/"},
	}
	for _, m := range mods {
		m(q)
	}
	return q
}

// authDo runs the authorize handler, as u when u is not nil.
func authDo(s *Server, u *identity.User, method string, q url.Values) *httptest.ResponseRecorder {
	var h http.Handler = http.HandlerFunc(s.Authorize)
	if u != nil {
		h = asUser(u)(h)
	}
	var req *http.Request
	if method == http.MethodPost {
		req = httptest.NewRequest(method, "/oauth/authorize", strings.NewReader(q.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, "/oauth/authorize?"+q.Encode(), nil)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// redirected returns the query of the Location header, failing unless the answer is a 302 back to testRedirect.
func redirected(t *testing.T, rec *httptest.ResponseRecorder) url.Values {
	t.Helper()
	loc, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil || !strings.HasPrefix(loc.String(), testRedirect+"?") {
		t.Fatalf("want 302 to %s, got %d %q", testRedirect, rec.Code, rec.Header().Get("Location"))
	}
	if loc.Query().Get("iss") != "https://www.katalog.test" {
		t.Errorf("iss = %q", loc.Query().Get("iss"))
	}
	return loc.Query()
}

func TestAuthorizeErrorPage(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	createClient(t, s, "app")
	u := createUser(t, s, "ruben")
	for name, q := range map[string]url.Values{
		"unknown client":      authQuery(func(q url.Values) { q.Set("client_id", "nope") }),
		"mismatched redirect": authQuery(func(q url.Values) { q.Set("redirect_uri", "http://127.0.0.1:19876/other") }),
		"missing redirect":    authQuery(func(q url.Values) { q.Del("redirect_uri") }),
	} {
		rec := authDo(s, u, http.MethodGet, q)
		if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s: %d %q %q", name, rec.Code, rec.Header().Get("Location"), rec.Header().Get("Content-Type"))
		}
	}
}

func TestAuthorizeRedirectErrors(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	createClient(t, s, "app")
	u := createUser(t, s, "ruben")
	for name, c := range map[string]struct {
		mod  func(url.Values)
		want string
	}{
		"missing challenge": {func(q url.Values) { q.Del("code_challenge") }, "invalid_request"},
		"plain":             {func(q url.Values) { q.Set("code_challenge_method", "plain") }, "invalid_request"},
		"missing method":    {func(q url.Values) { q.Del("code_challenge_method") }, "invalid_request"},
		"response_type":     {func(q url.Values) { q.Set("response_type", "token") }, "unsupported_response_type"},
		"foreign resource":  {func(q url.Values) { q.Set("resource", "https://evil.example/mcp") }, "invalid_target"},
		"two resources":     {func(q url.Values) { q.Add("resource", "https://www.katalog.test/api") }, "invalid_target"},
	} {
		q := redirected(t, authDo(s, u, http.MethodGet, authQuery(c.mod)))
		if q.Get("error") != c.want || q.Get("state") != "xyz" || q.Get("error_description") == "" {
			t.Errorf("%s: got %v", name, q)
		}
	}
}

func TestAuthorizeSignInPage(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	s.Cfg.Providers = []Provider{{ID: "dex", Name: "Dex (dev)"}}
	createClient(t, s, "app")
	q := authQuery()
	rec := authDo(s, nil, http.MethodGet, q)
	body := rec.Body.String()
	link := "/api/v1/auth/oidc/dex/start?returnTo=" + url.QueryEscape("/oauth/authorize?"+q.Encode())
	if rec.Code != http.StatusOK || !strings.Contains(body, strings.ReplaceAll(link, "&", "&amp;")) {
		t.Fatalf("%d, provider link %q missing:\n%s", rec.Code, link, body)
	}
	if !strings.Contains(body, `id="signin"`) || !strings.Contains(body, "https://www.katalog.test/signup") {
		t.Error("password form or signup link missing")
	}
	for _, want := range []string{`action="/oauth/signin"`, `name="code_challenge" value="` + testChallenge + `"`, `class="card"`, `class="brand"`} {
		if !strings.Contains(body, want) {
			t.Errorf("sign-in page lacks %q", want)
		}
	}
	if strings.Contains(body, "<script") || rec.Header().Get("Content-Security-Policy") != pageCSP {
		t.Errorf("sign-in page has a script or another CSP: %q", rec.Header().Get("Content-Security-Policy"))
	}

	if err := s.DB.Model(&instance.Settings{}).Where("true").Updates(map[string]any{"password_auth": false, "self_signup": false}).Error; err != nil {
		t.Fatal(err)
	}
	body = authDo(s, nil, http.MethodGet, q).Body.String()
	if strings.Contains(body, `id="signin"`) || strings.Contains(body, "/signup") || !strings.Contains(body, "Dex (dev)") {
		t.Errorf("password form or signup link shown with both off:\n%s", body)
	}

	if rec := authDo(s, nil, http.MethodPost, authQuery(func(q url.Values) { q.Set("decision", "allow") })); rec.Code != http.StatusUnauthorized || rec.Header().Get("Location") != "" {
		t.Errorf("anonymous POST: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestAuthorizeConsentPage(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	createClient(t, s, "app")
	u := createUser(t, s, "ruben")
	rec := authDo(s, u, http.MethodGet, authQuery())
	body := rec.Body.String()
	for _, want := range []string{
		`<h1 class="client-name">app</h1>`, "@ruben", `<span class="avatar" aria-hidden="true">R</span>`, "not verified", "Unverified application",
		"For: Katalog MCP server", "<strong>127.0.0.1:19876</strong> (an app on this computer)", "Push to the repositories you can write to",
		"Cannot change your account security", `formaction="/oauth/signout"`, `form="consent"`, `id="consent"`,
		`name="decision" value="allow" class="primary"`, `name="decision" value="deny" class="secondary"`,
		`name="code_challenge" value="` + testChallenge + `"`, `class="brand"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("consent page lacks %q", want)
		}
	}
	// One action row closing the card, as on the www /device page: Deny left, Allow (primary) right.
	deny, allow, end := strings.Index(body, `value="deny"`), strings.Index(body, `value="allow"`), strings.Index(body, "</form>")
	if deny < 0 || deny > allow || allow > end || strings.TrimSpace(body[end+len("</form>"):strings.Index(body, "</main>")]) != "</div>" {
		t.Errorf("consent actions: Deny must come before Allow in the form that closes the card:\n%s", body)
	}
	if strings.Contains(body, "<script") || strings.Contains(body, " style=") || strings.Contains(body, `class="origin verified"`) {
		t.Errorf("consent page has a script, an inline style or a verified mark for a dynamic client:\n%s", body)
	}
	h := rec.Header()
	if h.Get("Content-Security-Policy") != pageCSP || h.Get("X-Frame-Options") != "DENY" || h.Get("Cache-Control") != "no-store" {
		t.Errorf("security headers: %v", h)
	}
	for _, d := range []string{"frame-ancestors 'none'", "default-src 'none'"} {
		if !strings.Contains(pageCSP, d) || strings.Contains(pageCSP, "script-src") {
			t.Errorf("CSP %q: wants %q and no script-src", pageCSP, d)
		}
	}

	now := time.Now()
	md := &Client{ClientID: "https://tools.example.org/oauth/client.json", Kind: KindMetadataDocument, Name: "Tool", RedirectURIs: stringList{testRedirect}, MetadataFetchedAt: &now}
	if err := s.DB.Create(md).Error; err != nil {
		t.Fatal(err)
	}
	body = authDo(s, u, http.MethodGet, authQuery(func(q url.Values) { q.Set("client_id", md.ClientID) })).Body.String()
	if !strings.Contains(body, `class="origin verified"`) || !strings.Contains(body, "from tools.example.org") || strings.Contains(body, "not verified") {
		t.Errorf("metadata-document consent page:\n%s", body)
	}

	body = authDo(s, u, http.MethodGet, authQuery(func(q url.Values) {
		q.Set("client_id", "katalog-cli")
		q.Set("redirect_uri", "http://127.0.0.1:49731/callback")
		q.Set("resource", "https://www.katalog.test/api")
	})).Body.String()
	if !strings.Contains(body, `class="origin verified"`) || !strings.Contains(body, "Built into Katalog") || !strings.Contains(body, "For: Katalog API") {
		t.Errorf("built-in client consent page:\n%s", body)
	}
}

func TestRedirectTarget(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string][2]string{
		"http://127.0.0.1:61489/callback":              {"127.0.0.1:61489", "an app on this computer"},
		"http://localhost:61489/callback":              {"localhost:61489", "an app on this computer"},
		"http://[::1]:5000/cb":                         {"[::1]:5000", "an app on this computer"},
		"cursor://anysphere.cursor-mcp/oauth/callback": {"cursor://anysphere.cursor-mcp", "an app on this computer"},
		"https://claude.ai/api/mcp/auth_callback":      {"claude.ai", "a website"},
	} {
		if target, note := redirectTarget(raw); target != want[0] || note != want[1] {
			t.Errorf("%s: %q %q", raw, target, note)
		}
	}
}

func TestAuthorizeDecision(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	c := createClient(t, s, "app")
	u := createUser(t, s, "ruben")

	q := redirected(t, authDo(s, u, http.MethodPost, authQuery(func(q url.Values) { q.Set("decision", "deny") })))
	if q.Get("error") != "access_denied" || q.Get("state") != "xyz" || q.Get("code") != "" {
		t.Errorf("deny: %v", q)
	}

	q = redirected(t, authDo(s, u, http.MethodPost, authQuery(func(q url.Values) { q.Set("decision", "allow") })))
	if q.Get("code") == "" || q.Get("state") != "xyz" || q.Get("error") != "" {
		t.Fatalf("allow: %v", q)
	}
	var ac AuthorizationCode
	if err := s.DB.Where("code_hash = ?", hashSecret(q.Get("code"))).Take(&ac).Error; err != nil {
		t.Fatal(err)
	}
	if ac.ClientID != c.ID || ac.UserID != u.ID || ac.CodeChallenge != testChallenge || ac.RedirectURI != testRedirect ||
		strings.Join(ac.Scopes, " ") != "katalog git:write" || ac.Resource == nil || *ac.Resource != "https://www.katalog.test/mcp" {
		t.Errorf("code row: %+v", ac)
	}
}

func TestAssets(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /oauth/assets/{file}", s.Assets)
	for file, status := range map[string]int{"oauth.css": 200, "oauth.js": 404, "signin.html": 404} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/oauth/assets/"+file, nil))
		if rec.Code != status {
			t.Errorf("%s: %d", file, rec.Code)
		}
	}
}
