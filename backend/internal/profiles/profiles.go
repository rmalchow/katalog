// Package profiles serves public user profiles, gated by per-user and instance visibility.
package profiles

import (
	"context"
	"errors"
	"net/http"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// Effective is the user's own visibility, or the instance default when they have none.
func Effective(u identity.User, instanceDefault identity.Visibility) identity.Visibility {
	if u.ProfileVisibility != nil {
		return *u.ProfileVisibility
	}
	return instanceDefault
}

// CanSee reports whether viewer (nil when anonymous) may see target's profile.
func CanSee(viewer *identity.User, target identity.User, effective identity.Visibility) bool {
	if viewer != nil && viewer.Role == identity.RoleAdmin {
		return true
	}
	if target.Status != identity.StatusActive {
		return false
	}
	switch effective {
	case identity.VisibilityPublic:
		return true
	case identity.VisibilitySignedIn:
		return viewer != nil
	default:
		return viewer != nil && viewer.ID == target.ID
	}
}

type profile struct {
	Handle      string    `json:"handle"`
	DisplayName string    `json:"displayName"`
	Tagline     string    `json:"tagline"`
	CreatedAt   time.Time `json:"createdAt"`
	Stats       stats     `json:"stats"`
}

// stats are author numbers over the user's published, non-private katas: the same for every requester.
type stats struct {
	Katas           int64 `json:"katas"`
	Stars           int64 `json:"stars"`
	AttemptsStarted int64 `json:"attemptsStarted"`
}

// statsQuery uses the catalogue's predicate for "published and not private" (r.visibility =
// 'signed_in'; drafts and private katas are private repositories) plus latest_version_id for safety.
const statsQuery = `SELECT count(*) AS katas, coalesce(sum(k.star_count), 0) AS stars,
	coalesce(sum((SELECT count(*) FROM attempts a WHERE a.kata_id = k.id)), 0) AS attempts_started
	FROM katas k JOIN repositories r ON r.id = k.id
	WHERE r.owner_id = ? AND r.kind = 'kata' AND r.visibility = 'signed_in' AND k.latest_version_id IS NOT NULL`

// Visible looks up the user with handle (case-insensitively) and reports whether viewer (nil when
// anonymous) may see their profile. A missing user is (zero, false, nil), like a hidden one.
func Visible(ctx context.Context, gdb *gorm.DB, viewer *identity.User, handle string) (identity.User, bool, error) {
	var u identity.User
	err := gdb.WithContext(ctx).Where("handle = lower(?)", handle).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return identity.User{}, false, nil
	}
	if err != nil {
		return identity.User{}, false, err
	}
	set, err := instance.Get(ctx, gdb)
	if err != nil {
		return identity.User{}, false, err
	}
	return u, CanSee(viewer, u, Effective(u, identity.Visibility(set.ProfileVisibility))), nil
}

// Handler serves GET /api/v1/users/{handle}; a hidden profile looks like a missing one.
func Handler(gdb *gorm.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		viewer, _ := identity.UserFrom(r.Context())
		u, ok, err := Visible(r.Context(), gdb, viewer, r.PathValue("handle"))
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if !ok {
			httpx.NotFound(w, r)
			return
		}
		p := profile{Handle: u.Handle, DisplayName: u.DisplayName, Tagline: u.Tagline, CreatedAt: u.CreatedAt}
		if err := gdb.WithContext(r.Context()).Raw(statsQuery, u.ID).Scan(&p.Stats).Error; err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, p)
	})
}

// Mount registers the profile route on mux.
func Mount(mux *http.ServeMux, gdb *gorm.DB) {
	mux.Handle("GET /api/v1/users/{handle}", Handler(gdb))
}
