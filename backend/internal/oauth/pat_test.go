package oauth

import (
	"strings"
	"testing"
	"time"
)

func TestPATCreate(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "alice")
	h := bearerMux(s, u)

	w := bearerDo(h, "POST", "/api/v1/me/tokens", "", `{"name":"  laptop git ","scopes":["git:write","katalog","git:write"]}`)
	bearerWant(t, w, 201, "")
	m := bearerJSON(t, w)
	tok, _ := m["token"].(string)
	if !strings.HasPrefix(tok, prefixPAT) || m["name"] != "laptop git" || m["lastUsedAt"] != nil {
		t.Fatalf("body %v", m)
	}
	if sc := m["scopes"].([]any); len(sc) != 2 || sc[0] != "katalog" || sc[1] != "git:write" {
		t.Fatalf("scopes not canonical: %v", sc)
	}
	exp, _ := time.Parse(time.RFC3339Nano, m["expiresAt"].(string))
	if d := time.Until(exp) - 90*24*time.Hour; d > time.Minute || d < -time.Minute {
		t.Fatalf("expiresAt %v not 90 days ahead", exp)
	}
	var p PersonalAccessToken
	if err := s.DB.First(&p, "id = ?", m["id"]).Error; err != nil || string(p.TokenHash) != string(hashSecret(tok)) {
		t.Fatalf("stored row: %v", err)
	}
	// The new token works as bearer.
	if _, _, err := s.Verify(t.Context(), tok); err != nil {
		t.Fatal(err)
	}

	w = bearerDo(h, "POST", "/api/v1/me/tokens", "", `{"name":"ci","scopes":["git:read"],"expiresInDays":366}`)
	bearerWant(t, w, 201, "")

	for body, code := range map[string]string{
		`{"name":"x","scopes":["admin"]}`:                                  "invalid_scope",
		`{"name":"x","scopes":[]}`:                                         "invalid_scope",
		`{"name":"x"}`:                                                     "invalid_scope",
		`{"name":"   ","scopes":["katalog"]}`:                              "bad_request",
		`{"name":"a\u0007b","scopes":["katalog"]}`:                         "bad_request",
		`{"name":"` + strings.Repeat("é", 101) + `","scopes":["katalog"]}`: "bad_request",
		`{"name":"x","scopes":["katalog"],"expiresInDays":0}`:              "bad_request",
		`{"name":"x","scopes":["katalog"],"expiresInDays":367}`:            "bad_request",
		`{"name":"x","scopes":["katalog"],"extra":1}`:                      "bad_request",
	} {
		bearerWant(t, bearerDo(h, "POST", "/api/v1/me/tokens", "", body), 400, code)
	}
	bearerWant(t, bearerDo(h, "POST", "/api/v1/me/tokens", "", `{"name":"`+strings.Repeat("é", 100)+`","scopes":["katalog"]}`), 201, "")
}

func TestPATListAndDelete(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	alice, bob := createUser(t, s, "alice"), createUser(t, s, "bob")
	old, _ := bearerPAT(t, s, alice, ScopeKatalog)
	s.DB.Model(old).Updates(map[string]any{"created_at": time.Now().Add(-time.Hour), "expires_at": time.Now().Add(-time.Minute)})
	newer, _ := bearerPAT(t, s, alice, ScopeGitRead)
	foreign, _ := bearerPAT(t, s, bob, ScopeKatalog)
	h := bearerMux(s, alice)

	w := bearerDo(h, "GET", "/api/v1/me/tokens", "", "")
	bearerWant(t, w, 200, "")
	list := bearerJSON(t, w)["tokens"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["id"] != newer.ID.String() || list[1].(map[string]any)["id"] != old.ID.String() {
		t.Fatalf("list %v", list)
	}
	for _, e := range list {
		m := e.(map[string]any)
		for _, k := range []string{"id", "name", "scopes", "createdAt", "expiresAt", "lastUsedAt"} {
			if _, ok := m[k]; !ok {
				t.Fatalf("entry lacks %s: %v", k, m)
			}
		}
		if _, ok := m["token"]; ok || strings.Contains(w.Body.String(), prefixPAT) {
			t.Fatal("list reveals a token value")
		}
	}

	bearerWant(t, bearerDo(h, "DELETE", "/api/v1/me/tokens/"+foreign.ID.String(), "", ""), 404, "not_found")
	bearerWant(t, bearerDo(h, "DELETE", "/api/v1/me/tokens/not-a-uuid", "", ""), 404, "not_found")
	bearerWant(t, bearerDo(h, "DELETE", "/api/v1/me/tokens/"+newer.ID.String(), "", ""), 204, "")
	bearerWant(t, bearerDo(h, "DELETE", "/api/v1/me/tokens/"+newer.ID.String(), "", ""), 404, "not_found")
	var n int64
	s.DB.Model(&PersonalAccessToken{}).Where("id = ?", foreign.ID).Count(&n)
	if n != 1 {
		t.Fatal("foreign token deleted")
	}
}

func TestPATSweep(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "alice")
	long, _ := bearerPAT(t, s, u, ScopeKatalog)
	recent, _ := bearerPAT(t, s, u, ScopeKatalog)
	s.DB.Model(long).Update("expires_at", time.Now().Add(-31*24*time.Hour))
	s.DB.Model(recent).Update("expires_at", time.Now().Add(-29*24*time.Hour))
	bearerWant(t, bearerDo(bearerMux(s, u), "POST", "/api/v1/me/tokens", "", `{"name":"x","scopes":["katalog"]}`), 201, "")
	var ids []string
	s.DB.Model(&PersonalAccessToken{}).Where("id IN ?", []any{long.ID, recent.ID}).Pluck("id", &ids)
	if len(ids) != 1 || ids[0] != recent.ID.String() {
		t.Fatalf("after sweep: %v", ids)
	}
}
