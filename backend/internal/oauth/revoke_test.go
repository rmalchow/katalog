package oauth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func revokePost(s *Server, token, clientID string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/oauth/revoke", strings.NewReader(url.Values{"token": {token}, "client_id": {clientID}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.Revoke(w, r)
	return w
}

func TestRevoke(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "rev")
	api := bearerMux(s, nil)
	status := func(token string) int { return bearerDo(api, "GET", "/api/v1/me", "Bearer "+token, "").Code }

	g, access, refresh := bearerGrant(t, s, u, nil, "katalog")
	other := &Client{ClientID: "other", Kind: KindDynamic, Name: "Other", RedirectURIs: stringList{"http://localhost/cb"}}
	if err := s.DB.Create(other).Error; err != nil {
		t.Fatal(err)
	}

	// another client_id: 200 and nothing deleted
	if w := revokePost(s, refresh, "other"); w.Code != 200 || w.Body.Len() != 0 || status(access) != 200 {
		t.Fatalf("foreign revoke: %d %q, access %d", w.Code, w.Body.String(), status(access))
	}
	// missing client_id: same
	if revokePost(s, refresh, "").Code != 200 || status(access) != 200 {
		t.Fatal("revoke without client_id deleted the grant")
	}
	// revoking the refresh token kills the access token
	if w := revokePost(s, refresh, "katalog-cli"); w.Code != 200 || status(access) != http.StatusUnauthorized {
		t.Fatalf("refresh revoke: %d, access %d", w.Code, status(access))
	}
	var n int64
	s.DB.Model(&Grant{}).Where("id = ?", g.ID).Count(&n)
	if n != 0 {
		t.Fatal("grant survived")
	}

	// revoking the access token also works
	_, access2, _ := bearerGrant(t, s, u, nil, "katalog")
	revokePost(s, access2, "katalog-cli")
	if status(access2) != http.StatusUnauthorized {
		t.Fatal("access token still valid")
	}

	// PAT: deleted whatever client_id says
	p, pat := bearerPAT(t, s, u, "katalog")
	if revokePost(s, pat, "").Code != 200 {
		t.Fatal("pat revoke")
	}
	s.DB.Model(&PersonalAccessToken{}).Where("id = ?", p.ID).Count(&n)
	if n != 0 {
		t.Fatal("pat survived")
	}

	// garbage and empty
	for _, tok := range []string{"garbage", "", "katalog_at_nope", "katalog_pat_nope"} {
		if w := revokePost(s, tok, "katalog-cli"); w.Code != 200 || w.Body.Len() != 0 {
			t.Fatalf("%q: %d", tok, w.Code)
		}
	}
}
