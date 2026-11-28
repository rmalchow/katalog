package identity

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

type meIdentity struct {
	ID        uuid.UUID `json:"id"`
	Provider  string    `json:"provider"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
}

type meBody struct {
	ID                       uuid.UUID    `json:"id"`
	Handle                   string       `json:"handle"`
	DisplayName              string       `json:"displayName"`
	Tagline                  string       `json:"tagline"`
	Email                    *string      `json:"email"`
	EmailVerified            bool         `json:"emailVerified"`
	Role                     Role         `json:"role"`
	HasPassword              bool         `json:"hasPassword"`
	Identities               []meIdentity `json:"identities"`
	ProfileVisibility        *Visibility  `json:"profileVisibility"`
	ProfileVisibilityDefault string       `json:"profileVisibilityDefault"`
	ShowActivity             bool         `json:"showActivity"`
	CreatedAt                time.Time    `json:"createdAt"`
}

// meResponse reads the user's identities and the instance default and writes the /me body.
func (s *Service) meResponse(w http.ResponseWriter, r *http.Request, u *User) {
	var ids []OIDCIdentity
	if err := s.DB.WithContext(r.Context()).Where("user_id = ?", u.ID).Order("id").Find(&ids).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	st, err := s.settings(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	b := meBody{
		ID: u.ID, Handle: u.Handle, DisplayName: u.DisplayName, Tagline: u.Tagline, Email: u.Email,
		EmailVerified: u.EmailVerifiedAt != nil, Role: u.Role, HasPassword: u.PasswordHash != nil,
		Identities: make([]meIdentity, 0, len(ids)), ProfileVisibility: u.ProfileVisibility,
		ProfileVisibilityDefault: st.ProfileVisibility, ShowActivity: u.ShowActivity, CreatedAt: u.CreatedAt,
	}
	for _, i := range ids {
		b.Identities = append(b.Identities, meIdentity{i.ID, i.Provider, i.Email, i.CreatedAt})
	}
	httpx.WriteJSON(w, http.StatusOK, b)
}

// GetMe: GET /api/v1/me (behind RequireUser).
func (s *Service) GetMe(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	s.meResponse(w, r, u)
}

// PatchMe: PATCH /api/v1/me. profileVisibility null resets to the instance default.
func (s *Service) PatchMe(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	var req struct {
		Handle            *string         `json:"handle"`
		DisplayName       *string         `json:"displayName"`
		Tagline           *string         `json:"tagline"`
		ProfileVisibility json.RawMessage `json:"profileVisibility"`
		ShowActivity      json.RawMessage `json:"showActivity"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	upd := map[string]any{}
	if req.Handle != nil {
		h := NormalizeHandle(*req.Handle)
		if err := ValidHandle(h); err != nil {
			httpx.Error(w, http.StatusBadRequest, "invalid_handle", err.Error())
			return
		}
		upd["handle"] = h
	}
	if req.DisplayName != nil {
		d := strings.TrimSpace(*req.DisplayName)
		if utf8.RuneCountInString(d) > 100 || strings.IndexFunc(d, unicode.IsControl) >= 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "displayName must be at most 100 characters without control characters")
			return
		}
		upd["display_name"] = d
	}
	if req.Tagline != nil {
		t := strings.TrimSpace(*req.Tagline)
		if utf8.RuneCountInString(t) > 80 || strings.IndexFunc(t, unicode.IsControl) >= 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "tagline must be one line of at most 80 characters without control characters")
			return
		}
		upd["tagline"] = t
	}
	if req.ProfileVisibility != nil { // present (possibly null)
		var v *Visibility
		if err := json.Unmarshal(req.ProfileVisibility, &v); err != nil || (v != nil && *v != VisibilityPublic && *v != VisibilitySignedIn && *v != VisibilityPrivate) {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "profileVisibility must be public, signed_in, private or null")
			return
		}
		upd["profile_visibility"] = v
	}
	if req.ShowActivity != nil { // present; only a JSON boolean (not null) is accepted
		var b *bool
		if err := json.Unmarshal(req.ShowActivity, &b); err != nil || b == nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "showActivity must be true or false")
			return
		}
		upd["show_activity"] = *b
	}
	if len(upd) > 0 {
		if err := s.DB.WithContext(r.Context()).Model(u).Updates(upd).Error; err != nil {
			if c, ok := db.UniqueViolation(err); ok && c == "users_handle_key" {
				httpx.Error(w, http.StatusConflict, "handle_taken", "handle is taken")
				return
			}
			httpx.Internal(w, err)
			return
		}
	}
	s.meResponse(w, r, u)
}

// ChangePassword: POST /api/v1/me/password.
func (s *Service) ChangePassword(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if u.PasswordHash != nil {
		ok, err := CheckPassword(*u.PasswordHash, req.CurrentPassword)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if !ok {
			httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "current password is wrong")
			return
		}
	} else {
		st, err := s.settings(r.Context())
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if !st.PasswordAuth {
			httpx.Error(w, http.StatusForbidden, "password_auth_disabled", "password sign-in is disabled")
			return
		}
		if u.Email == nil {
			httpx.Error(w, http.StatusConflict, "email_required", "add an email address before setting a password")
			return
		}
	}
	if !ValidPassword(req.NewPassword) {
		httpx.Error(w, http.StatusBadRequest, "weak_password", "password must be 10 to 256 characters")
		return
	}
	hash, err := HashPassword(req.NewPassword)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	cur, _ := currentSessionID(r.Context())
	err = s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(u).Update("password_hash", hash).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ? AND id <> ?", u.ID, cur).Delete(&Session{}).Error; err != nil {
			return err
		}
		return notifySessionsEnded(r.Context(), tx, u.ID)
	})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var errLastIdentity = errors.New("last identity")

// UnlinkIdentity: DELETE /api/v1/me/identities/{id}.
func (s *Service) UnlinkIdentity(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	st, err := s.settings(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	err = s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// Lock the user row so two concurrent unlinks cannot both pass the check.
		var cur User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&cur, "id = ?", u.ID).Error; err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&OIDCIdentity{}).Where("user_id = ?", u.ID).Count(&n).Error; err != nil {
			return err
		}
		res := tx.Where("id = ? AND user_id = ?", id, u.ID).Delete(&OIDCIdentity{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		if n == 1 && !(cur.PasswordHash != nil && st.PasswordAuth) {
			return errLastIdentity
		}
		return nil
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, errLastIdentity):
		httpx.Error(w, http.StatusConflict, "last_identity", "this is your only way to sign in")
	case err != nil:
		httpx.Internal(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
