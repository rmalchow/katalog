// Package profiles serves public user profiles, gated by per-user and instance visibility.
package profiles

import (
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
	CreatedAt   time.Time `json:"createdAt"`
}

// Handler serves GET /api/v1/users/{handle}; a hidden profile looks like a missing one.
func Handler(gdb *gorm.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var u identity.User
		err := gdb.WithContext(r.Context()).Where("handle = lower(?)", r.PathValue("handle")).First(&u).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			httpx.NotFound(w, r)
			return
		}
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		set, err := instance.Get(r.Context(), gdb)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		viewer, _ := identity.UserFrom(r.Context())
		if !CanSee(viewer, u, Effective(u, identity.Visibility(set.ProfileVisibility))) {
			httpx.NotFound(w, r)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, profile{Handle: u.Handle, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt})
	})
}

// Mount registers the profile route on mux.
func Mount(mux *http.ServeMux, gdb *gorm.DB) {
	mux.Handle("GET /api/v1/users/{handle}", Handler(gdb))
}
