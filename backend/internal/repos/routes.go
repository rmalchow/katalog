package repos

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// MountAPI registers the admin routes on the inner api mux.
func MountAPI(api *http.ServeMux, s *Service) {
	api.Handle("GET /api/v1/admin/repositories", identity.RequireAdmin(http.HandlerFunc(s.AdminList)))
	api.Handle("POST /api/v1/admin/repositories", identity.RequireAdmin(http.HandlerFunc(s.AdminCreate)))
}

// MountInternal registers the git binary's endpoints under /internal/v1/, behind the shared secret.
// It mounts nothing when git hosting is disabled, so /internal/v1/ answers 404.
func MountInternal(mux *http.ServeMux, s *Service) {
	if !s.Enabled() {
		return
	}
	inner := http.NewServeMux()
	inner.HandleFunc("POST /internal/v1/git/access", s.Access)
	inner.HandleFunc("POST /internal/v1/git/pre-receive", s.PreReceive)
	inner.HandleFunc("POST /internal/v1/git/post-receive", s.PostReceive)
	mux.Handle("/internal/v1/", httpx.InternalOnly(s.Cfg.InternalSecret, inner))
}
