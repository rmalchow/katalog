package search

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Mount registers the search endpoints on the inner api mux.
func Mount(api *http.ServeMux, s *Service) {
	api.HandleFunc("GET /api/v1/search", s.quick)
	api.HandleFunc("GET /api/v1/search/katas", s.searchKatas)
	api.HandleFunc("GET /api/v1/search/katas/facets", s.facets)
	api.Handle("POST /api/v1/admin/search/reindex", identity.RequireAdmin(http.HandlerFunc(s.reindex)))
}
