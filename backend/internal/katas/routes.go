package katas

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Mount registers the kata endpoints on the inner api mux.
func Mount(api *http.ServeMux, s *Service) {
	h := &Handlers{S: s}
	user := func(p string, f http.HandlerFunc) { api.Handle(p, identity.RequireUser(f)) }
	user("POST /api/v1/katas", h.Create)
	api.HandleFunc("GET /api/v1/katas", h.List)
	api.HandleFunc("GET /api/v1/katas/{owner}/{name}", h.Get)
	api.HandleFunc("GET /api/v1/katas/{owner}/{name}/versions", h.Versions)
	user("GET /api/v1/katas/{owner}/{name}/versions/{version}", h.Version)
	user("POST /api/v1/katas/{owner}/{name}/sync", h.SyncHandler)
}
