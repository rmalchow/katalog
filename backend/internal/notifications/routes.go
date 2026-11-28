package notifications

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// Mount registers the notification endpoints on the inner api mux, all for signed-in users.
func Mount(api *http.ServeMux, s *Service) {
	h := handlers{s}
	user := func(p string, f http.HandlerFunc) { api.Handle(p, identity.RequireUser(f)) }
	user("GET /api/v1/me/notifications", h.list)
	user("PATCH /api/v1/me/notifications", h.markAll)
	user("GET /api/v1/me/notifications/{id}", h.get)
	user("PATCH /api/v1/me/notifications/{id}", h.mark)
	user("GET /api/v1/me/notification-preferences", h.getPreferences)
	user("PUT /api/v1/me/notification-preferences", h.putPreferences)
}
