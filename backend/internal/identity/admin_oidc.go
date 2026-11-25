package identity

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// AdminProviders: GET /api/v1/admin/oidc-providers. Configuration only: no discovery call, never the secret.
func (o *OIDC) AdminProviders(w http.ResponseWriter, _ *http.Request) {
	type item struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Issuer       string `json:"issuer"`
		ClientID     string `json:"clientId"`
		Provisioning string `json:"provisioning"`
		RedirectURI  string `json:"redirectUri"`
	}
	list := make([]item, 0, len(o.providers))
	for _, p := range o.providers {
		c := p.cfg
		list = append(list, item{c.ID, c.Name, c.Issuer, c.ClientID, c.Provisioning, o.redirectURI(c.ID)})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"providers": list})
}
