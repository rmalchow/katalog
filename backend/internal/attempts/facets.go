package attempts

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/listing"
)

// Facets: GET /api/v1/attempts/facets. The values of one field over the attempted versions of the
// caller's attempts GET /api/v1/attempts would list with the same filters, the field's own filter
// cleared, counted per attempt; owner values are the attempted katas' owners (design Decision 6).
// Paging and order parameters are ignored.
func (h *Handlers) Facets(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	qp := r.URL.Query()
	f, err := listing.ParseFacet(qp)
	var where string
	var args []any
	if err == nil {
		qp.Del(f.Field)
		where, args, err = attemptFilter(u.ID, qp)
	}
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	from := attemptsFrom
	if f.Field == "owner" {
		from += " LEFT JOIN users u ON u.id = kr.owner_id" // FacetValueSet reads the owner as u
	}
	out := []listing.Value{}
	if err := h.S.DB.WithContext(r.Context()).Raw(f.SQL(from, where), append(args, f.Args()...)...).Scan(&out).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"values": out})
}
