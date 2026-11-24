package attempts

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Mount registers the attempt endpoints on the inner api mux, all for signed-in users.
func Mount(api *http.ServeMux, s *Service) {
	h := &Handlers{S: s}
	user := func(p string, f http.HandlerFunc) { api.Handle(p, identity.RequireUser(f)) }
	user("POST /api/v1/attempts", h.StartHandler)
	user("GET /api/v1/attempts", h.List)
	user("GET /api/v1/attempts/{id}", h.Get)
	user("POST /api/v1/attempts/{id}/submissions", h.SubmitHandler)
	user("POST /api/v1/submissions/{id}/reviews", h.ReviewHandler)
	user("GET /api/v1/katas/{owner}/{name}/attempts", h.KataAttempts)
}
