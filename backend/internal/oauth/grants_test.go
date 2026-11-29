package oauth

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// RFC 7636 Appendix B.
const (
	testVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	testChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	testRedirect  = "http://127.0.0.1:19876/cb"
)

func TestVerifyPKCE(t *testing.T) {
	t.Parallel()
	if !verifyPKCE(testVerifier, testChallenge) {
		t.Error("RFC 7636 vector rejected")
	}
	for _, v := range []string{testVerifier[:42], testVerifier + "x", testVerifier[:42] + "!", ""} {
		if verifyPKCE(v, testChallenge) {
			t.Errorf("verifier %q accepted", v)
		}
	}
}

func createClient(t *testing.T, s *Server, clientID string) *Client {
	t.Helper()
	c := &Client{ClientID: clientID, Kind: KindDynamic, Name: clientID, RedirectURIs: stringList{testRedirect}}
	if err := s.DB.Create(c).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

type grantFixture struct {
	s      *Server
	client *Client
	user   *identity.User
}

func newGrantFixture(t *testing.T) grantFixture {
	s := newTestServer(t)
	return grantFixture{s, createClient(t, s, "app"), createUser(t, s, "ruben")}
}

func (f grantFixture) code(t *testing.T, scopes []string, resource *string) string {
	t.Helper()
	code, err := f.s.issueCode(t.Context(), f.client, f.user, testRedirect, testChallenge, scopes, resource)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func (f grantFixture) redeem(t *testing.T, scopes []string) TokenPair {
	t.Helper()
	p, err := f.s.redeemCode(t.Context(), "app", f.code(t, scopes, nil), testRedirect, testVerifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func wantOAuthErr(t *testing.T, err error, code string) {
	t.Helper()
	var oe *oauthError
	if !errors.As(err, &oe) || oe.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
}

func (f grantFixture) count(t *testing.T, model any, where string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := f.s.DB.Model(model).Where(where, args...).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRedeemSuccess(t *testing.T) {
	t.Parallel()
	f := newGrantFixture(t)
	mcp := f.s.resourceMCP()
	code := f.code(t, []string{ScopeKatalog}, &mcp)
	sent := mcp + "/"
	p, err := f.s.redeemCode(t.Context(), "app", code, testRedirect, testVerifier, &sent)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Access) != len(prefixAccess)+43 || p.Access[:len(prefixAccess)] != prefixAccess || p.Refresh[:len(prefixRefresh)] != prefixRefresh {
		t.Errorf("pair = %+v", p)
	}
	if p.ExpiresIn != 3600 || !slices.Equal(p.Scopes, []string{ScopeKatalog}) {
		t.Errorf("pair = %+v", p)
	}
	if f.count(t, &Token{}, "token_hash = ?", hashSecret(p.Access)) != 1 || f.count(t, &Token{}, "token_hash = ?", hashSecret(p.Refresh)) != 1 {
		t.Error("token hashes not stored")
	}
	if f.count(t, &Token{}, "token_hash = ?", []byte(p.Access)) != 0 {
		t.Error("plain token stored")
	}
	var g Grant
	if err := f.s.DB.First(&g, "user_id = ?", f.user.ID).Error; err != nil || g.Resource == nil || *g.Resource != mcp {
		t.Errorf("grant = %+v, %v", g, err)
	}
}

func TestRedeemTwiceRevokesGrant(t *testing.T) {
	t.Parallel()
	f := newGrantFixture(t)
	code := f.code(t, nil, nil)
	p, err := f.s.redeemCode(t.Context(), "app", code, testRedirect, testVerifier, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.s.redeemCode(t.Context(), "app", code, testRedirect, testVerifier, nil)
	wantOAuthErr(t, err, "invalid_grant")
	if n := f.count(t, &Token{}, "token_hash IN ?", [][]byte{hashSecret(p.Access), hashSecret(p.Refresh)}); n != 0 {
		t.Errorf("%d tokens of the first redemption survive", n)
	}
	if n := f.count(t, &Grant{}, "user_id = ?", f.user.ID); n != 0 {
		t.Errorf("%d grants survive", n)
	}
}

func TestRedeemFailures(t *testing.T) {
	t.Parallel()
	f := newGrantFixture(t)
	createClient(t, f.s, "other")
	api := f.s.resourceAPI()
	mcp := f.s.resourceMCP()
	cases := []struct {
		name, client, redirect, verifier string
		resource                         *string
		prep                             func(code string)
		want                             string
	}{
		{name: "wrong verifier", verifier: "x" + testVerifier[1:], want: "invalid_grant"},
		{name: "wrong redirect", redirect: "http://127.0.0.1:19877/cb", want: "invalid_grant"},
		{name: "other client", client: "other", want: "invalid_grant"},
		{name: "unknown client", client: "nope", want: "invalid_grant"},
		{name: "resource mismatch", resource: &api, want: "invalid_target"},
		{name: "unknown code", prep: func(string) {}, want: "invalid_grant"},
		{name: "expired", want: "invalid_grant", prep: func(code string) {
			f.s.DB.Model(&AuthorizationCode{}).Where("code_hash = ?", hashSecret(code)).Update("expires_at", time.Now().Add(-time.Second))
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code := f.code(t, nil, &mcp)
			if c.prep != nil {
				c.prep(code)
			}
			if c.name == "unknown code" {
				code = "garbage"
			}
			client, redirect, verifier := "app", testRedirect, testVerifier
			if c.client != "" {
				client = c.client
			}
			if c.redirect != "" {
				redirect = c.redirect
			}
			if c.verifier != "" {
				verifier = c.verifier
			}
			_, err := f.s.redeemCode(t.Context(), client, code, redirect, verifier, c.resource)
			wantOAuthErr(t, err, c.want)
		})
	}
	if n := f.count(t, &Grant{}, "1 = 1"); n != 0 {
		t.Errorf("%d grants created by failed redemptions", n)
	}
}

func TestRedeemDisabledUser(t *testing.T) {
	t.Parallel()
	f := newGrantFixture(t)
	code := f.code(t, nil, nil)
	f.s.DB.Model(f.user).Update("status", identity.StatusDisabled)
	_, err := f.s.redeemCode(t.Context(), "app", code, testRedirect, testVerifier, nil)
	wantOAuthErr(t, err, "invalid_grant")
}

func TestRefreshRotates(t *testing.T) {
	t.Parallel()
	f := newGrantFixture(t)
	p := f.redeem(t, []string{ScopeKatalog, ScopeGitWrite})
	p2, err := f.s.refresh(t.Context(), "app", p.Refresh, nil, []string{ScopeGitRead}) // narrower scope
	if err != nil {
		t.Fatal(err)
	}
	if p2.Refresh == p.Refresh || p2.Access == p.Access || !slices.Equal(p2.Scopes, []string{ScopeKatalog, ScopeGitWrite}) {
		t.Errorf("pair = %+v", p2)
	}
	if f.count(t, &Token{}, "token_hash = ? AND used_at IS NOT NULL", hashSecret(p.Refresh)) != 1 {
		t.Error("old refresh token not burned")
	}
	// The rotated token keeps working.
	if _, err := f.s.refresh(t.Context(), "app", p2.Refresh, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshReuseDeletesGrant(t *testing.T) {
	t.Parallel()
	f := newGrantFixture(t)
	p := f.redeem(t, nil)
	p2, err := f.s.refresh(t.Context(), "app", p.Refresh, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.s.refresh(t.Context(), "app", p.Refresh, nil, nil)
	wantOAuthErr(t, err, "invalid_grant")
	if n := f.count(t, &Grant{}, "user_id = ?", f.user.ID); n != 0 {
		t.Errorf("%d grants survive reuse", n)
	}
	_, err = f.s.refresh(t.Context(), "app", p2.Refresh, nil, nil)
	wantOAuthErr(t, err, "invalid_grant")
}

func TestRefreshFailures(t *testing.T) {
	t.Parallel()
	f := newGrantFixture(t)
	createClient(t, f.s, "other")
	p := f.redeem(t, []string{ScopeKatalog})

	_, err := f.s.refresh(t.Context(), "other", p.Refresh, nil, nil)
	wantOAuthErr(t, err, "invalid_grant")
	_, err = f.s.refresh(t.Context(), "app", p.Refresh, nil, []string{ScopeGitRead})
	wantOAuthErr(t, err, "invalid_scope")
	api := f.s.resourceAPI()
	_, err = f.s.refresh(t.Context(), "app", p.Refresh, &api, nil)
	wantOAuthErr(t, err, "invalid_target")
	_, err = f.s.refresh(t.Context(), "app", p.Access, nil, nil) // access token is not a refresh token
	wantOAuthErr(t, err, "invalid_grant")

	// None of the failures above burned the token.
	if _, err := f.s.refresh(t.Context(), "app", p.Refresh, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSweepAndRevoke(t *testing.T) {
	t.Parallel()
	f := newGrantFixture(t)
	dead := f.redeem(t, nil)
	f.s.DB.Model(&Token{}).Where("token_hash IN ?", [][]byte{hashSecret(dead.Access), hashSecret(dead.Refresh)}).
		Update("expires_at", time.Now().Add(-time.Minute))
	live := f.redeem(t, nil) // issuance sweeps the dead grant
	if n := f.count(t, &Grant{}, "user_id = ?", f.user.ID); n != 1 {
		t.Fatalf("%d grants after sweep, want 1", n)
	}
	var g Grant
	if err := f.s.DB.Joins("JOIN oauth_tokens t ON t.grant_id = oauth_grants.id").
		First(&g, "t.token_hash = ?", hashSecret(live.Access)).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.s.revokeGrant(t.Context(), g.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, &Token{}, "grant_id = ?", g.ID); n != 0 {
		t.Errorf("%d tokens survive revocation", n)
	}
	if err := f.s.revokeGrant(t.Context(), uuid.New()); err != nil {
		t.Errorf("revoking an unknown grant: %v", err)
	}
}
