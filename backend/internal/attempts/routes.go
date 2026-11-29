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
	user("GET /api/v1/attempts/facets", h.Facets) // a literal segment wins over {id}
	user("GET /api/v1/attempts/{id}", h.Get)
	user("DELETE /api/v1/attempts/{id}", h.DeleteHandler)
	user("PUT /api/v1/attempts/{id}/abandoned", h.AbandonHandler)
	user("DELETE /api/v1/attempts/{id}/abandoned", h.RestoreHandler)
	user("PUT /api/v1/attempts/{id}/workspace", h.WorkspaceHandler)
	user("POST /api/v1/attempts/{id}/submissions", h.SubmitHandler)
	user("POST /api/v1/submissions/{id}/reviews", h.ReviewHandler)
	user("POST /api/v1/submissions/{id}/ai-review", h.AIReviewRequestHandler)
	user("GET /api/v1/submissions/{id}/ai-review", h.AIReviewStateHandler)
	user("GET /api/v1/katas/{owner}/{name}/attempts", h.KataAttempts)
	user("POST /api/v1/submissions/{id}/review-requests", h.RequestHandler)
	user("DELETE /api/v1/review-requests/{id}", h.WithdrawHandler)
	user("GET /api/v1/review-requests", h.MyRequests)
	user("GET /api/v1/katas/{owner}/{name}/review-requests", h.KataRequests)
	user("GET /api/v1/me/activity", h.ActivityHandler)
	api.HandleFunc("GET /api/v1/users/{handle}/activity", h.SharedActivityHandler) // anonymous too: profile rule
}
