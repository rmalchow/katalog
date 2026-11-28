package katas

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/listing"
)

// Facets: GET /api/v1/katas/facets. The values of one field over the latest versions of the katas
// GET /api/v1/katas would list to the caller with the same filters, the field's own filter cleared,
// counted per kata (design Decision 6). Drafts have no version and contribute nothing; paging and
// order parameters are ignored.
func (h *Handlers) Facets(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	qp := r.URL.Query()
	f, err := listing.ParseFacet(qp)
	var where string
	var args []any
	if err == nil {
		qp.Del(f.Field)
		where, args, err = listFilter(u, qp)
	}
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	out := []listing.Value{}
	if err := h.S.DB.WithContext(r.Context()).Raw(f.SQL(listFrom, where+" AND k.latest_version_id IS NOT NULL"),
		append(args, f.Args()...)...).Scan(&out).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"values": out})
}
