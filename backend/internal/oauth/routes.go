package oauth

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// MountRoot registers the OAuth routes on the root mux, outside /api/v1. session wraps the
// browser-facing routes: authorize, sign-in and sign-out (cross-origin protection plus session
// authentication).
func MountRoot(root *http.ServeMux, s *Server, session func(http.Handler) http.Handler) {
	for p, h := range map[string]http.Handler{
		"/.well-known/oauth-authorization-server":   s.ASMetadata(),
		"/.well-known/oauth-protected-resource/mcp": s.ResourceMetadata(s.resourceMCP(), []string{"katalog"}, "MCP server"),
		"/.well-known/oauth-protected-resource/api": s.ResourceMetadata(s.resourceAPI(), []string{"katalog", "git:read", "git:write"}, "API"),
	} {
		root.Handle("GET "+p, cors(h))
		root.Handle("OPTIONS "+p, cors(h))
	}
	for p, h := range map[string]http.HandlerFunc{"/oauth/token": s.Token, "/oauth/device_authorization": s.DeviceAuthorization, "/oauth/register": s.Register, "/oauth/revoke": s.Revoke} {
		root.Handle("POST "+p, cors(h))
		root.Handle("OPTIONS "+p, cors(h))
	}
	authorize := session(http.HandlerFunc(s.Authorize))
	root.Handle("GET /oauth/authorize", authorize)
	root.Handle("POST /oauth/authorize", authorize)
	root.Handle("POST /oauth/signin", session(http.HandlerFunc(s.SignIn)))
	root.Handle("POST /oauth/signout", session(http.HandlerFunc(s.SignOut)))
	root.HandleFunc("GET /oauth/assets/{file}", s.Assets)
}

// MountAPI registers the bearer-token and application routes on the inner /api/v1 mux.
func MountAPI(api *http.ServeMux, s *Server) {
	user := func(p string, h http.HandlerFunc) { api.Handle(p, identity.RequireUser(h)) }
	user("GET /api/v1/auth/token", s.TokenInfo)
	user("GET /api/v1/me/tokens", s.ListTokens)
	user("POST /api/v1/me/tokens", s.CreateToken)
	user("DELETE /api/v1/me/tokens/{id}", s.DeleteToken)
	user("GET /api/v1/me/applications", s.ListApplications)
	user("DELETE /api/v1/me/applications/{id}", s.DeleteApplication)
	user("POST /api/v1/me/workbench/token", sessionOnlyHandler(s.WorkbenchToken))
	user("GET /api/v1/auth/device/{userCode}", sessionOnlyHandler(s.DeviceInfo))
	user("POST /api/v1/auth/device/{userCode}/approve", sessionOnlyHandler(s.DeviceApprove))
	user("POST /api/v1/auth/device/{userCode}/deny", sessionOnlyHandler(s.DeviceDeny))
}
