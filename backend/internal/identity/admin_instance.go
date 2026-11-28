package identity

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

type adminLegal struct {
	Imprint string `json:"imprint"`
	Privacy string `json:"privacy"`
}

type adminInstance struct {
	Name              string     `json:"name"`
	PasswordAuth      bool       `json:"passwordAuth"`
	SelfSignup        bool       `json:"selfSignup"`
	Legal             adminLegal `json:"legal"`
	ProfileVisibility string     `json:"profileVisibility"`
}

func toAdminInstance(s instance.Settings) adminInstance {
	return adminInstance{s.Name, s.PasswordAuth, s.SelfSignup, adminLegal{s.ImprintURL, s.PrivacyURL}, s.ProfileVisibility}
}

// GetInstance: GET /api/v1/admin/instance.
func (s *Service) GetInstance(w http.ResponseWriter, r *http.Request) {
	st, err := s.settings(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAdminInstance(st))
}

func validLegalURL(v string) bool {
	if v == "" {
		return true
	}
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

type settingsError struct {
	status    int
	code, msg string
}

func (e *settingsError) Error() string { return e.msg }

// PatchInstance: PATCH /api/v1/admin/instance, any subset of the GET fields.
func (s *Service) PatchInstance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         *string `json:"name"`
		PasswordAuth *bool   `json:"passwordAuth"`
		SelfSignup   *bool   `json:"selfSignup"`
		Legal        *struct {
			Imprint *string `json:"imprint"`
			Privacy *string `json:"privacy"`
		} `json:"legal"`
		ProfileVisibility *string `json:"profileVisibility"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	bad := func(msg string) { httpx.Error(w, http.StatusBadRequest, "bad_request", msg) }
	if n := req.Name; n != nil {
		if *n == "" || utf8.RuneCountInString(*n) > 100 || strings.ContainsAny(*n, "\r\n") {
			bad("name must be 1 to 100 characters on one line")
			return
		}
	}
	if l := req.Legal; l != nil {
		for _, v := range []*string{l.Imprint, l.Privacy} {
			if v != nil && !validLegalURL(*v) {
				bad("legal links must be empty or an http or https URL")
				return
			}
		}
	}
	if v := req.ProfileVisibility; v != nil && *v != "public" && *v != "signed_in" && *v != "private" {
		bad("profileVisibility must be public, signed_in or private")
		return
	}

	var out instance.Settings
	err := s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var cur instance.Settings
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&cur).Error; err != nil {
			return err
		}
		next := cur
		if req.Name != nil {
			next.Name = *req.Name
		}
		if req.PasswordAuth != nil {
			next.PasswordAuth = *req.PasswordAuth
		}
		if req.SelfSignup != nil {
			next.SelfSignup = *req.SelfSignup
		}
		if req.Legal != nil {
			if req.Legal.Imprint != nil {
				next.ImprintURL = *req.Legal.Imprint
			}
			if req.Legal.Privacy != nil {
				next.PrivacyURL = *req.Legal.Privacy
			}
		}
		if req.ProfileVisibility != nil {
			next.ProfileVisibility = *req.ProfileVisibility
		}
		if next.SelfSignup && !next.PasswordAuth {
			return &settingsError{http.StatusBadRequest, "invalid_settings", "self-signup needs password sign-in"}
		}
		// Only turning password sign-in off can lock admins out; an instance already without it is left alone.
		if cur.PasswordAuth && !next.PasswordAuth {
			var n int64
			err := tx.Model(&OIDCIdentity{}).
				Joins("JOIN users ON users.id = oidc_identities.user_id").
				Where("users.role = ? AND users.status = ?", RoleAdmin, StatusActive).Count(&n).Error
			if err != nil {
				return err
			}
			if n == 0 {
				return &settingsError{http.StatusConflict, "last_sign_in_method", "no active admin can sign in with an OIDC provider"}
			}
		}
		changes := instanceChanges(cur, next)
		if len(changes) == 0 {
			out = cur
			return nil
		}
		if err := tx.Model(&cur).Select("name", "password_auth", "self_signup", "imprint_url", "privacy_url", "profile_visibility").
			Updates(next).Error; err != nil {
			return err
		}
		out = next
		actor, _ := UserFrom(r.Context())
		return instance.Record(r.Context(), tx, actor.ID, actor.Handle, changes)
	})
	var se *settingsError
	switch {
	case errors.As(err, &se):
		httpx.Error(w, se.status, se.code, se.msg)
	case err != nil:
		httpx.Internal(w, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, toAdminInstance(out))
	}
}

// instanceChanges lists the fields that differ between cur and next for the settings history
// (ai-provider design.md Decision 8).
func instanceChanges(cur, next instance.Settings) []instance.Change {
	var out []instance.Change
	add := func(field string, old, new any) {
		if old != new {
			out = append(out, instance.Change{Field: field, Old: old, New: new})
		}
	}
	add("name", cur.Name, next.Name)
	add("passwordAuth", cur.PasswordAuth, next.PasswordAuth)
	add("selfSignup", cur.SelfSignup, next.SelfSignup)
	add("legal.imprint", cur.ImprintURL, next.ImprintURL)
	add("legal.privacy", cur.PrivacyURL, next.PrivacyURL)
	add("profileVisibility", cur.ProfileVisibility, next.ProfileVisibility)
	return out
}
