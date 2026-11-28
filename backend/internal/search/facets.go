package search

import (
	"context"
	"net/http"
	"net/url"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/listing"
)

// FacetValue is one suggestion: a value and the number of published katas that have it.
type FacetValue = listing.Value

type facetParams struct {
	listing.Facet
	Context Params // the search filters with the field's own filter cleared; Q is always empty
}

func parseFacetParams(v url.Values) (facetParams, error) {
	var fp facetParams
	var err error
	if fp.Facet, err = listing.ParseFacet(v); err != nil {
		return fp, err
	}
	ctx := url.Values{}
	for k, vs := range v {
		if k != "q" && k != "limit" && k != "offset" && k != "sort" {
			ctx[k] = vs
		}
	}
	p, err := parseParams(ctx)
	if err != nil {
		return fp, err
	}
	switch fp.Field {
	case "language":
		p.Language = ""
	case "tool":
		p.Tool = ""
	case "topic":
		p.Topic = ""
	case "difficulty":
		p.Difficulty = ""
	case "owner":
		p.Owner = ""
	}
	fp.Context = p
	return fp, nil
}

// Facets lists the values of fp.Field over the published katas matching fp.Context, filtered by
// fp.Term (substring, prefix matches first), most frequent first. Never nil.
func (s *Service) Facets(ctx context.Context, user *identity.User, fp facetParams) ([]FacetValue, error) {
	out := []FacetValue{}
	f, err := s.resolve(ctx, user, fp.Context)
	if err != nil || f.NoMatch {
		return out, err
	}
	where, args := filterSQL(f)
	join := ""
	if fp.Field == "owner" {
		join = " LEFT JOIN users u ON u.id = r.owner_id"
	}
	err = s.db.WithContext(ctx).Raw(fp.SQL(fromPublished+join, where), append(args, fp.Args()...)...).Scan(&out).Error
	return out, err
}

func (s *Service) facets(w http.ResponseWriter, r *http.Request) {
	fp, err := parseFacetParams(r.URL.Query())
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	u, _ := identity.UserFrom(r.Context())
	if fp.Context.ForMe && u == nil {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "forMe requires sign-in")
		return
	}
	vals, err := s.Facets(r.Context(), u, fp)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"values": vals})
}
