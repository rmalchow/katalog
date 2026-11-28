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
	api.HandleFunc("GET /api/v1/katas/facets", h.Facets)
	api.HandleFunc("GET /api/v1/katas/{owner}/{name}", h.Get)
	api.HandleFunc("GET /api/v1/katas/{owner}/{name}/versions", h.Versions)
	user("GET /api/v1/katas/{owner}/{name}/versions/{version}", h.Version)
	user("GET /api/v1/katas/{owner}/{name}/tree", h.Tree)
	user("GET /api/v1/katas/{owner}/{name}/files/{path...}", h.File)
	user("POST /api/v1/katas/{owner}/{name}/sync", h.SyncHandler)
	user("PATCH /api/v1/katas/{owner}/{name}", h.Patch)
	user("DELETE /api/v1/katas/{owner}/{name}", h.Delete)
	user("PUT /api/v1/katas/{owner}/{name}/star", h.PutStar)
	user("DELETE /api/v1/katas/{owner}/{name}/star", h.DeleteStar)
	// Kata checks (kata-checks design.md Decisions 9 to 11, 16 and 22).
	user("POST /api/v1/katas/{owner}/{name}/checks", h.CreateCheck)
	user("GET /api/v1/katas/{owner}/{name}/checks", h.ListChecks)
	user("GET /api/v1/katas/{owner}/{name}/checks/{id}", h.GetCheck)
	admin := func(p string, f http.HandlerFunc) { api.Handle(p, identity.RequireAdmin(f)) }
	admin("GET /api/v1/admin/ai/overview", h.AdminOverview)
	admin("GET /api/v1/admin/ai/submissions", h.AdminSubmissions)
	admin("GET /api/v1/admin/ai/submissions/{kind}/{id}", h.AdminSubmission)
	admin("POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/release", h.ReleaseVersion)
	admin("POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/acknowledge", h.AcknowledgeVersion)
	admin("DELETE /api/v1/admin/katas/{owner}/{name}/versions/{version}/acknowledge", h.UnacknowledgeVersion)
	admin("POST /api/v1/admin/katas/{owner}/{name}/recheck", h.RecheckKata)
}

// MountShortLinks registers GET /k/{id}[/{rest...}] on the outer mux; session identifies the
// requester (identity.Authenticate in the api), so a draft's short link works for its owner.
func MountShortLinks(root *http.ServeMux, s *Service, session func(http.Handler) http.Handler) {
	h := session(http.HandlerFunc((&Handlers{S: s}).ShortLink))
	root.Handle("GET /k/{id}", h)
	root.Handle("GET /k/{id}/{rest...}", h)
}
