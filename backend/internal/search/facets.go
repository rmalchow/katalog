package search

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// FacetValue is one suggestion: a value and the number of published katas that have it.
type FacetValue struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type facetParams struct {
	Field, Term string
	Limit       int
	Context     Params // the search filters with the field's own filter cleared; Q is always empty
}

// facetValueSet is the per-field SQL producing the values of one kata (design Decision 5). The CASE
// guard keeps a manifest storing `"tools": null` from failing jsonb_array_elements_text.
func facetValueSet(field string) string {
	arr := func(key string) string {
		return fmt.Sprintf(`SELECT jsonb_array_elements_text(CASE jsonb_typeof(v.manifest->'%[1]s') WHEN 'array' THEN v.manifest->'%[1]s' ELSE '[]'::jsonb END)`, key)
	}
	switch field {
	case "language":
		return arr("languages")
	case "tool":
		return arr("tools")
	case "topic":
		return arr("topics")
	case "difficulty":
		return `SELECT v.manifest->>'difficulty'`
	}
	return `SELECT coalesce(u.handle, 'katalog')` // owner
}

func parseFacetParams(v url.Values) (facetParams, error) {
	fp := facetParams{Field: v.Get("field"), Term: strings.TrimSpace(v.Get("term")), Limit: 10}
	switch fp.Field {
	case "language", "tool", "topic", "difficulty", "owner":
	default:
		return fp, fmt.Errorf("field must be language, tool, topic, difficulty or owner")
	}
	if utf8.RuneCountInString(fp.Term) > 100 {
		return fp, fmt.Errorf("term must be at most 100 characters")
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 50 {
			return fp, fmt.Errorf("limit must be an integer from 1 to 50")
		}
		fp.Limit = n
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
	err = s.db.WithContext(ctx).Raw(`SELECT f.value, count(*) AS count`+fromPublished+join+`
		CROSS JOIN LATERAL (`+facetValueSet(fp.Field)+`) AS f(value)
		WHERE `+where+` AND f.value IS NOT NULL AND strpos(lower(f.value), lower(?)) > 0
		GROUP BY f.value
		ORDER BY starts_with(lower(f.value), lower(?)) DESC, count DESC, f.value
		LIMIT ?`, append(args, fp.Term, fp.Term, fp.Limit)...).Scan(&out).Error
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
