package identity

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// Mount registers every identity route on the inner api mux.
func Mount(mux *http.ServeMux, s *Service, o *OIDC) {
	user := func(p string, h http.HandlerFunc) { mux.Handle(p, RequireUser(h)) }
	admin := func(p string, h http.HandlerFunc) { mux.Handle(p, RequireAdmin(h)) }

	mux.HandleFunc("GET /api/v1/auth/providers", o.Providers)
	mux.HandleFunc("POST /api/v1/auth/signup", s.Signup)
	mux.HandleFunc("POST /api/v1/auth/login", s.Login)
	mux.HandleFunc("POST /api/v1/auth/logout", s.Logout)
	mux.HandleFunc("POST /api/v1/auth/verify", s.Verify)
	mux.HandleFunc("POST /api/v1/auth/verify/resend", s.ResendVerification)
	mux.HandleFunc("POST /api/v1/auth/password-reset", s.RequestPasswordReset)
	mux.HandleFunc("POST /api/v1/auth/password-reset/confirm", s.ConfirmPasswordReset)
	mux.HandleFunc("GET /api/v1/auth/oidc/{provider}/start", o.Start)
	mux.HandleFunc("GET /api/v1/auth/oidc/{provider}/callback", o.Callback)

	user("GET /api/v1/me", s.GetMe)
	user("PATCH /api/v1/me", s.PatchMe)
	user("POST /api/v1/me/password", s.ChangePassword)
	user("DELETE /api/v1/me/identities/{id}", s.UnlinkIdentity)

	admin("GET /api/v1/admin/users", s.ListUsers)
	admin("POST /api/v1/admin/users", s.InviteUser)
	admin("GET /api/v1/admin/users/{id}", s.GetUser)
	admin("GET /api/v1/admin/oidc-providers", o.AdminProviders)
	admin("GET /api/v1/admin/instance", s.GetInstance)
	admin("PATCH /api/v1/admin/instance", s.PatchInstance)
	admin("PATCH /api/v1/admin/users/{id}", s.PatchUser)
	admin("POST /api/v1/admin/users/{id}/approve", s.ApproveUser)
	admin("POST /api/v1/admin/users/{id}/reject", s.RejectUser)
}

// CrossOrigin refuses cross-origin browser requests that change state; refusals answer the
// cross_origin envelope.
func CrossOrigin(h http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.Error(w, http.StatusForbidden, "cross_origin", "cross-origin request refused")
	}))
	return cop.Handler(h)
}

// Protect wraps the inner api mux with cross-origin protection and session authentication.
func Protect(s *Service, inner http.Handler) http.Handler {
	return CrossOrigin(Authenticate(s, inner))
}
