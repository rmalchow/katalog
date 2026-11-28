package questionnaires

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Mount registers the questionnaire endpoints on the inner api mux, all for signed-in users. The
// oauth middleware refuses bearer tokens on answers, submit, decline and DELETE (session only).
func Mount(api *http.ServeMux, s *Service) {
	h := handlers{s: s}
	user := func(p string, f http.HandlerFunc) { api.Handle(p, identity.RequireUser(f)) }
	user("POST /api/v1/questionnaires", h.create)
	user("GET /api/v1/questionnaires", h.list)
	user("GET /api/v1/questionnaires/{id}", h.get)
	user("DELETE /api/v1/questionnaires/{id}", h.remove)
	user("PUT /api/v1/questionnaires/{id}/answers/{q}", h.answer)
	user("POST /api/v1/questionnaires/{id}/submit", h.transition(s.Submit))
	user("POST /api/v1/questionnaires/{id}/decline", h.transition(s.Decline))
	user("POST /api/v1/questionnaires/{id}/cancel", h.transition(s.Cancel))
	user("GET /api/v1/questionnaires/{id}/result", h.result)
}
