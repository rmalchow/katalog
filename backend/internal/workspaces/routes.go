package workspaces

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Mount registers the persona, agent and workspace endpoints on the inner api mux.
func Mount(api *http.ServeMux, s *Service) {
	h := &Handlers{S: s}
	user := func(p string, f http.HandlerFunc) { api.Handle(p, identity.RequireUser(f)) }
	user("GET /api/v1/personas", h.Personas)
	user("GET /api/v1/personas/{owner}/{name}", h.Persona)
	user("GET /api/v1/agents", h.Agents)
	user("POST /api/v1/workspaces", h.Create)
	user("GET /api/v1/workspaces", h.List)
	user("GET /api/v1/workspaces/{id}", h.Get)
	user("PATCH /api/v1/workspaces/{id}", h.Update)
	user("DELETE /api/v1/workspaces/{id}", h.Delete)
	user("POST /api/v1/workspaces/{id}/regenerate", h.Regenerate)
}
