package identity

import (
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
)

func TestAdminProviders(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	o := NewOIDC(s, []config.OIDCProvider{{
		ID: "dex", Name: "Dex (dev)", Issuer: "http://127.0.0.1:1", ClientID: "katalog", ClientSecret: "s3cr3t-value", Provisioning: "on",
	}})
	a := createUser(t, s, "a@example.com", withRole(RoleAdmin))
	m := mux(s, "GET /admin/oidc-providers", o.AdminProviders)
	w := serve(m, "GET", "/admin/oidc-providers", "", signedInClient(t, s, a))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	body := w.Body.String()
	for _, want := range []string{`"id":"dex"`, `"name":"Dex (dev)"`, `"issuer":"http://127.0.0.1:1"`, `"clientId":"katalog"`,
		`"provisioning":"on"`, `"redirectUri":"http://katalog.test/api/v1/auth/oidc/dex/callback"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
	if strings.Contains(body, "s3cr3t-value") {
		t.Fatal("secret leaked")
	}
}
