package oauth

import (
	"errors"
	"testing"
	"time"
)

func TestApplications(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	alice, bob := createUser(t, s, "alice"), createUser(t, s, "bob")
	mcp := s.resourceMCP()
	g, access, refresh := bearerGrant(t, s, alice, &mcp, ScopeKatalog)
	dead, _, _ := bearerGrant(t, s, alice, nil, ScopeKatalog)
	s.DB.Model(&Token{}).Where("grant_id = ?", dead.ID).Update("expires_at", time.Now().Add(-time.Minute))
	foreign, _, _ := bearerGrant(t, s, bob, nil, ScopeKatalog)
	h := bearerMux(s, alice)

	w := bearerDo(h, "GET", "/api/v1/me/applications", "", "")
	bearerWant(t, w, 200, "")
	list := bearerJSON(t, w)["applications"].([]any)
	if len(list) != 1 {
		t.Fatalf("want only the live grant, got %v", list)
	}
	m := list[0].(map[string]any)
	if m["id"] != g.ID.String() || m["clientId"] != "katalog-cli" || m["clientName"] != "Katalog CLI" ||
		m["clientKind"] != "builtin" || m["resource"] != mcp || m["scopes"].([]any)[0] != "katalog" ||
		m["createdAt"] == nil || m["lastUsedAt"] == nil {
		t.Fatalf("entry %v", m)
	}

	bearerWant(t, bearerDo(h, "DELETE", "/api/v1/me/applications/"+foreign.ID.String(), "", ""), 404, "not_found")
	bearerWant(t, bearerDo(h, "DELETE", "/api/v1/me/applications/nope", "", ""), 404, "not_found")
	bearerWant(t, bearerDo(h, "DELETE", "/api/v1/me/applications/"+g.ID.String(), "", ""), 204, "")
	for _, tok := range []string{access, refresh} {
		var n int64
		s.DB.Model(&Token{}).Where("token_hash = ?", hashSecret(tok)).Count(&n)
		if n != 0 {
			t.Fatal("token survived its grant")
		}
	}
	if _, _, err := s.Verify(t.Context(), access); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("access token after disconnect: %v", err)
	}
	if list := bearerJSON(t, bearerDo(h, "GET", "/api/v1/me/applications", "", ""))["applications"].([]any); len(list) != 0 {
		t.Fatalf("after delete: %v", list)
	}
}
