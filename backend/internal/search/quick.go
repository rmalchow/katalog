package search

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/profiles"
)

type quickUser struct {
	Handle      string `json:"handle"`
	DisplayName string `json:"displayName"`
}

type quickResponse struct {
	Katas []katas.Summary `json:"katas"`
	Users []quickUser     `json:"users"`
}

// quick serves GET /api/v1/search: katas by prefix full text (never semantic) and visible users.
func (s *Service) quick(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if n := utf8.RuneCountInString(q); n < 1 || n > 100 {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "q must be 1 to 100 characters")
		return
	}
	limit := 5
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 10 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "limit must be an integer from 1 to 10")
			return
		}
		limit = n
	}
	ctx := r.Context()
	resp := quickResponse{Katas: []katas.Summary{}}
	ids, err := prefixFullText(ctx, s.db, q, limit)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	sums, err := s.sums.Summaries(ctx, ids)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	for _, id := range ids {
		if sum, ok := sums[id]; ok {
			resp.Katas = append(resp.Katas, sum)
		}
	}
	viewer, _ := identity.UserFrom(ctx)
	if resp.Users, err = s.quickUsers(ctx, viewer, q, limit); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// quickUsers returns up to limit active users viewer may see (profiles.CanSee) whose handle or a
// display-name word (split on spaces and hyphens) starts with q, handle matches first, then by handle.
// ponytail: visibility is checked in Go over pages of 50 prefix matches, so many hidden matches cost
// extra pages; pushing the rule into SQL would mean copying it.
func (s *Service) quickUsers(ctx context.Context, viewer *identity.User, q string, limit int) ([]quickUser, error) {
	set, err := instance.Get(ctx, s.db)
	if err != nil {
		return nil, err
	}
	def := identity.Visibility(set.ProfileVisibility)
	pat := likeEscaper.Replace(strings.ToLower(q)) + "%"
	out := []quickUser{}
	const page = 50
	for offset := 0; ; offset += page {
		var us []identity.User
		if err := s.db.WithContext(ctx).Where(`status = ? AND (lower(handle) LIKE ? ESCAPE '\'
			OR EXISTS (SELECT 1 FROM unnest(regexp_split_to_array(lower(display_name), '[\s-]+')) w WHERE w LIKE ? ESCAPE '\'))`,
			identity.StatusActive, pat, pat).
			Order(clause.OrderBy{Expression: clause.Expr{SQL: `lower(handle) LIKE ? ESCAPE '\' DESC, handle`, Vars: []any{pat}}}).
			Limit(page).Offset(offset).Find(&us).Error; err != nil {
			return nil, err
		}
		for _, u := range us {
			if profiles.CanSee(viewer, u, profiles.Effective(u, def)) {
				if out = append(out, quickUser{u.Handle, u.DisplayName}); len(out) == limit {
					return out, nil
				}
			}
		}
		if len(us) < page {
			return out, nil
		}
	}
}
