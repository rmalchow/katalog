package ai

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// Mount registers the admin AI endpoints and the instance settings history, all behind RequireAdmin.
func Mount(mux *http.ServeMux, s *Service) {
	admin := func(p string, h http.HandlerFunc) { mux.Handle(p, identity.RequireAdmin(h)) }
	admin("GET /api/v1/admin/ai", s.Get)
	admin("PATCH /api/v1/admin/ai", s.Patch)
	admin("DELETE /api/v1/admin/ai/key", s.DeleteKey)
	admin("POST /api/v1/admin/ai/test", s.Test)
	admin("GET /api/v1/admin/ai/jobs", s.Jobs)
	admin("GET /api/v1/admin/ai/usage", s.Usage)
	admin("GET /api/v1/admin/ai/calls", s.Calls)
	admin("GET /api/v1/admin/instance/history", instance.HistoryHandler(s.DB))
}
