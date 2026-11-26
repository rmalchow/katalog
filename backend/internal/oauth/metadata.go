package oauth

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// ASMetadata serves the RFC 8414 authorization server document.
func (s *Server) ASMetadata() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		i := s.issuer()
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"issuer":                                         i,
			"authorization_endpoint":                         i + "/oauth/authorize",
			"device_authorization_endpoint":                  i + "/oauth/device_authorization",
			"token_endpoint":                                 i + "/oauth/token",
			"registration_endpoint":                          i + "/oauth/register",
			"revocation_endpoint":                            i + "/oauth/revoke",
			"scopes_supported":                               knownScopes,
			"response_types_supported":                       []string{"code"},
			"response_modes_supported":                       []string{"query"},
			"grant_types_supported":                          []string{"authorization_code", "refresh_token", deviceCodeGrantType},
			"token_endpoint_auth_methods_supported":          []string{"none"},
			"revocation_endpoint_auth_methods_supported":     []string{"none"},
			"code_challenge_methods_supported":               []string{"S256"},
			"client_id_metadata_document_supported":          true,
			"authorization_response_iss_parameter_supported": true,
		})
	})
}

// ResourceMetadata serves the RFC 9728 document for resource; resource_name is
// "<instance name> <nameSuffix>".
func (s *Server) ResourceMetadata(resource string, scopes []string, nameSuffix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, err := s.instanceName(r.Context())
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"resource":                 resource,
			"authorization_servers":    []string{s.issuer()},
			"scopes_supported":         scopes,
			"bearer_methods_supported": []string{"header"},
			"resource_name":            name + " " + nameSuffix,
		})
	})
}
