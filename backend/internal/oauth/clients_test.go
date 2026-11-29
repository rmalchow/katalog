package oauth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestValidRedirectURI(t *testing.T) {
	t.Parallel()
	for uri, ok := range map[string]bool{
		"https://app.example/cb":                       true,
		"https:///cb":                                  false,
		"http://127.0.0.1/callback":                    true,
		"http://127.0.0.1:5000/callback":               true,
		"http://localhost/cb":                          true,
		"http://[::1]:8080/cb":                         true,
		"http://evil.example/callback":                 false,
		"http://127.0.0.2/cb":                          false,
		"cursor://anysphere.cursor-mcp/oauth/callback": true,
		"javascript:alert(1)":                          false,
		"JavaScript:alert(1)":                          false,
		"data:text/html,hi":                            false,
		"file:///etc/passwd":                           false,
		"https://app.example/cb#frag":                  false,
		"/relative/cb":                                 false,
	} {
		if err := validRedirectURI(uri); (err == nil) != ok {
			t.Errorf("validRedirectURI(%q) = %v, want ok=%v", uri, err, ok)
		}
	}
}

func TestMatchRedirectURI(t *testing.T) {
	t.Parallel()
	cases := []struct {
		registered, requested string
		want                  bool
	}{
		{"http://127.0.0.1/callback", "http://127.0.0.1:49731/callback", true},
		{"http://127.0.0.1/callback", "http://localhost:49731/callback", false},
		{"http://127.0.0.1/callback", "http://127.0.0.1:49731/callback/x", false},
		{"http://127.0.0.1/callback", "https://127.0.0.1/callback", false},
		{"http://localhost/cb", "http://localhost:5000/cb", true},
		{"http://[::1]:1/cb", "http://[::1]:2/cb", true},
		{"https://app.example/cb", "https://app.example/cb", true},
		{"https://app.example/cb", "https://app.example:8443/cb", false},
		{"cursor://x/cb", "cursor://x/cb", true},
	}
	for _, c := range cases {
		if got := matchRedirectURI([]string{c.registered}, c.requested); got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.registered, c.requested, got, c.want)
		}
	}
}

func register(t *testing.T, s *Server, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	s.Register(w, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(body)))
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %q: %v", w.Body, err)
	}
	return w, got
}

func TestRegister(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)

	w, got := register(t, s, `{"client_name":" open\u0007code ","redirect_uris":["http://127.0.0.1:19876/mcp/oauth/callback"],
		"grant_types":["authorization_code","refresh_token"],"response_types":["code"],
		"token_endpoint_auth_method":"client_secret_basic","logo_uri":"https://x/logo.png"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if got["client_name"] != "opencode" || got["token_endpoint_auth_method"] != "none" || got["client_secret"] != nil {
		t.Fatalf("response %v", got)
	}
	if _, ok := got["client_id_issued_at"].(float64); !ok {
		t.Fatalf("client_id_issued_at missing: %v", got)
	}
	c, err := s.lookupClient(t.Context(), got["client_id"].(string))
	if err != nil || c.Kind != KindDynamic || c.ID.String() != c.ClientID || len(c.RedirectURIs) != 1 {
		t.Fatalf("stored client %+v, %v", c, err)
	}

	_, got = register(t, s, `{"redirect_uris":["https://app.example/cb"]}`)
	if got["client_name"] != defaultClientName {
		t.Fatalf("default name: %v", got)
	}

	many := make([]string, 11)
	for i := range many {
		many[i] = fmt.Sprintf(`"https://app.example/cb%d"`, i)
	}
	for body, code := range map[string]string{
		`{"redirect_uris":[` + strings.Join(many, ",") + `]}`:                             "invalid_redirect_uri",
		`{"redirect_uris":[]}`:                                                            "invalid_redirect_uri",
		`{"redirect_uris":["http://evil.example/callback"]}`:                              "invalid_redirect_uri",
		`{"redirect_uris":["javascript:alert(1)"]}`:                                       "invalid_redirect_uri",
		`{"redirect_uris":["https://a.example/cb"],"grant_types":["client_credentials"]}`: "invalid_client_metadata",
		`{"redirect_uris":["https://a.example/cb"],"response_types":["token"]}`:           "invalid_client_metadata",
		`not json`: "invalid_client_metadata",
	} {
		w, got := register(t, s, body)
		if w.Code != http.StatusBadRequest || got["error"] != code || got["error_description"] == "" {
			t.Errorf("%s: %d %v, want 400 %s", body, w.Code, got, code)
		}
	}
}

func TestRegisterSweepsOldDynamicClients(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "sweeper")
	old := time.Now().Add(-8 * 24 * time.Hour)
	mk := func(name string) *Client {
		c := &Client{ClientID: name, Kind: KindDynamic, Name: name, RedirectURIs: stringList{"https://a.example/cb"}}
		if err := s.DB.Create(c).Error; err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Exec(`UPDATE oauth_clients SET created_at = ? WHERE id = ?`, old, c.ID).Error; err != nil {
			t.Fatal(err)
		}
		return c
	}
	mk("orphan")
	kept := mk("with-grant")
	if err := s.DB.Create(&Grant{UserID: u.ID, ClientID: kept.ID, Scopes: stringList{"katalog"}, LastUsedAt: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`UPDATE oauth_clients SET created_at = ? WHERE client_id = 'katalog-cli'`, old)

	if w, _ := register(t, s, `{"redirect_uris":["https://app.example/cb"]}`); w.Code != http.StatusCreated {
		t.Fatalf("register: %d", w.Code)
	}
	for id, want := range map[string]bool{"orphan": false, "with-grant": true, "katalog-cli": true} {
		_, err := s.lookupClient(t.Context(), id)
		if (err == nil) != want {
			t.Errorf("%s present=%v, want %v (%v)", id, err == nil, want, err)
		}
	}
}
