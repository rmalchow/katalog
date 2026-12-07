package identity

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	netmail "net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail"
)

// Email token lifetimes (design.md "Email tokens and links").
const (
	verifyEmailTTL   = 48 * time.Hour
	resetPasswordTTL = time.Hour
)

// notifyAdmins tells every active admin's open pages that user changed (live-events). On tx it
// is delivered when the transaction commits.
func notifyAdmins(ctx context.Context, tx *gorm.DB, user uuid.UUID) error {
	ids, err := ActiveAdminIDs(ctx, tx)
	if err != nil {
		return err
	}
	return events.Publish(ctx, tx, events.Event{Type: "admin.users.changed", Users: ids, Data: map[string]any{"user": user}})
}

// notifySessionsEnded makes the user's open streams re-check their sessions at once, and revokes
// the user's browser-workbench access tokens (client katalog-workbench, oauth.WorkbenchClientID),
// so the relay's bridge stops at the next request instead of at its next session check: the bridge
// answers the api's 401 by re-checking the tunnel's session and, while it is still signed in (a
// tab in another browser), by fetching a new token (UAT round 2, finding 4).
func notifySessionsEnded(ctx context.Context, tx *gorm.DB, user uuid.UUID) error {
	if err := tx.WithContext(ctx).Exec(`DELETE FROM oauth_tokens WHERE grant_id IN (
		SELECT g.id FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id
		WHERE g.user_id = ? AND c.client_id = 'katalog-workbench')`, user).Error; err != nil {
		return err
	}
	return events.Publish(ctx, tx, events.Event{Type: "session.ended", Users: []uuid.UUID{user}})
}

// ParseEmail accepts a bare address (no display name) and returns it lowercased.
func ParseEmail(s string) (string, error) {
	a, err := netmail.ParseAddress(strings.TrimSpace(s))
	if err != nil || a.Name != "" {
		return "", errors.New("invalid email address")
	}
	return strings.ToLower(a.Address), nil
}

// authSend sends m, logging a failure: the request already succeeded and must not reveal it.
func (s *Service) authSend(ctx context.Context, m mail.Message) {
	if err := s.Mail.Send(ctx, m); err != nil {
		slog.ErrorContext(ctx, "send mail", "to", m.To, "subject", m.Subject, "err", err)
	}
}

// findByEmail returns the user with that (lowercased) address, or nil.
func (s *Service) findByEmail(ctx context.Context, tx *gorm.DB, email string) (*User, error) {
	var u User
	err := tx.WithContext(ctx).Where("email = ?", email).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// Signup handles POST /api/v1/auth/signup {"handle","email","password"}: 202, or 403 signup_disabled,
// 400 invalid_handle / bad_request / weak_password, 409 handle_taken. An address that already has an
// account also gets 202; its owner is mailed a notice with a reset link instead.
func (s *Service) Signup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Handle, Email, Password string }
	if err := httpx.ReadJSON(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	ctx := r.Context()
	st, err := s.settings(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	email, emailErr := ParseEmail(in.Email)
	if !st.PasswordAuth || !(st.SelfSignup || (emailErr == nil && s.bootstrapAdmits(ctx, email))) {
		httpx.Error(w, http.StatusForbidden, "signup_disabled", "sign-up is disabled")
		return
	}
	handle := NormalizeHandle(in.Handle)
	if err := ValidHandle(handle); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_handle", err.Error())
		return
	}
	if emailErr != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", emailErr.Error())
		return
	}
	if !ValidPassword(in.Password) {
		httpx.Error(w, http.StatusBadRequest, "weak_password", "password must be 10 to 256 characters")
		return
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		httpx.Internal(w, err)
		return
	}

	var msg *mail.Message
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		existing, err := s.findByEmail(ctx, tx, email)
		if err != nil {
			return err
		}
		if existing != nil {
			// ponytail: only active owners get the notice; its reset link would not work for pending/disabled ones.
			if existing.Status != StatusActive {
				return nil
			}
			tok, issued, err := issueToken(ctx, tx, existing, PurposeResetPassword, resetPasswordTTL)
			if issued {
				m := mail.SignupExisting(email, st.Name, s.link("/reset-password", tok))
				msg = &m
			}
			return err
		}
		u := &User{Handle: handle, Email: &email, PasswordHash: &hash, Role: RoleUser, Status: StatusActive}
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		if err := notifyAdmins(ctx, tx, u.ID); err != nil {
			return err
		}
		tok, _, err := issueToken(ctx, tx, u, PurposeVerifyEmail, verifyEmailTTL)
		m := mail.VerifyEmail(email, st.Name, s.link("/verify-email", tok))
		msg = &m
		return err
	})
	if c, ok := db.UniqueViolation(err); ok {
		switch c {
		case "users_handle_key":
			httpx.Error(w, http.StatusConflict, "handle_taken", "handle is taken")
			return
		case "users_email_key": // a concurrent signup took the address: same answer as "email taken"
			w.WriteHeader(http.StatusAccepted)
			return
		}
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if msg != nil {
		s.authSend(ctx, *msg)
	}
	w.WriteHeader(http.StatusAccepted)
}

// Errors of PasswordSignIn besides ErrPending and ErrDisabled.
var (
	ErrPasswordAuthDisabled = errors.New("password sign-in is disabled")
	ErrInvalidCredentials   = errors.New("wrong email or password")
	ErrEmailUnverified      = errors.New("email address not verified")
)

// PasswordSignIn checks email and password and starts a session (sets the cookie). It fails with
// ErrPasswordAuthDisabled, ErrInvalidCredentials, and only after a correct password with
// ErrEmailUnverified, ErrPending or ErrDisabled; anything else is an internal error. Used by Login
// and by the sign-in form of the OAuth pages.
func (s *Service) PasswordSignIn(w http.ResponseWriter, r *http.Request, email, password string) error {
	ctx := r.Context()
	st, err := s.settings(ctx)
	if err != nil {
		return err
	}
	if !st.PasswordAuth {
		return ErrPasswordAuthDisabled
	}
	u, err := s.findByEmail(ctx, s.DB, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return err
	}
	hash := DummyHash // a miss costs the same as a wrong password
	if u != nil && u.PasswordHash != nil {
		hash = *u.PasswordHash
	}
	ok, err := CheckPassword(hash, password)
	if err != nil {
		return err
	}
	if !ok || u == nil || u.PasswordHash == nil {
		return ErrInvalidCredentials
	}
	if u.EmailVerifiedAt == nil {
		return ErrEmailUnverified
	}
	return s.signIn(w, r, u)
}

// Login handles POST /api/v1/auth/login {"email","password"}: 204 with the session cookie, or
// 403 password_auth_disabled, 401 invalid_credentials, and only after a correct password
// 403 email_unverified / account_pending / account_disabled.
func (s *Service) Login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if err := httpx.ReadJSON(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	switch err := s.PasswordSignIn(w, r, in.Email, in.Password); {
	case errors.Is(err, ErrPasswordAuthDisabled):
		httpx.Error(w, http.StatusForbidden, "password_auth_disabled", "password sign-in is disabled")
	case errors.Is(err, ErrInvalidCredentials):
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "wrong email or password")
	case errors.Is(err, ErrEmailUnverified):
		httpx.Error(w, http.StatusForbidden, "email_unverified", "email address not verified")
	case errors.Is(err, ErrPending):
		httpx.Error(w, http.StatusForbidden, "account_pending", err.Error())
	case errors.Is(err, ErrDisabled):
		httpx.Error(w, http.StatusForbidden, "account_disabled", err.Error())
	case err != nil:
		httpx.Internal(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// SignOut deletes the request's session (if any) and clears the cookie. Used by Logout and by the
// sign-out form of the OAuth pages.
func (s *Service) SignOut(w http.ResponseWriter, r *http.Request) error {
	if id, ok := currentSessionID(r.Context()); ok {
		err := s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			res := tx.Delete(&Session{}, "id = ?", id)
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			u, _ := UserFrom(r.Context())
			return notifySessionsEnded(r.Context(), tx, u.ID)
		})
		if err != nil {
			return err
		}
	}
	s.clearSessionCookie(w)
	return nil
}

// Logout handles POST /api/v1/auth/logout: deletes the current session (if any), clears the cookie, 204.
func (s *Service) Logout(w http.ResponseWriter, r *http.Request) {
	if err := s.SignOut(w, r); err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Verify handles POST /api/v1/auth/verify {"token"}: marks the email verified, 204; 400 invalid_token.
// It does not sign in.
func (s *Service) Verify(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if err := httpx.ReadJSON(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	err := s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		u, err := consumeToken(r.Context(), tx, PurposeVerifyEmail, in.Token)
		if err != nil {
			return err
		}
		return tx.Model(u).Where("email_verified_at IS NULL").Update("email_verified_at", time.Now()).Error
	})
	s.tokenResult(w, err)
}

// tokenResult answers a token-consuming handler: 204, 400 invalid_token, or 500.
func (s *Service) tokenResult(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidToken):
		httpx.Error(w, http.StatusBadRequest, "invalid_token", err.Error())
	case err != nil:
		httpx.Internal(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// ResendVerification handles POST /api/v1/auth/verify/resend {"email"}: always 202; mails a new link
// when an active, unverified password user has that address (throttled to one per minute).
func (s *Service) ResendVerification(w http.ResponseWriter, r *http.Request) {
	s.mailLink(w, r, PurposeVerifyEmail, func(u *User) bool {
		return u.Status == StatusActive && u.EmailVerifiedAt == nil && u.PasswordHash != nil
	})
}

// RequestPasswordReset handles POST /api/v1/auth/password-reset {"email"}: always 202; mails a reset
// link when password auth is on and an active user (with or without a password) has that address.
func (s *Service) RequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	s.mailLink(w, r, PurposeResetPassword, func(u *User) bool { return u.Status == StatusActive })
}

// mailLink is the shared body of the "mail me a link" endpoints; it answers 202 unless the request is
// malformed or the server fails, so the answer never reveals whether the address has an account.
func (s *Service) mailLink(w http.ResponseWriter, r *http.Request, purpose string, eligible func(*User) bool) {
	var in struct{ Email string }
	if err := httpx.ReadJSON(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	ctx := r.Context()
	st, err := s.settings(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	email, err := ParseEmail(in.Email)
	if err != nil || (purpose == PurposeResetPassword && !st.PasswordAuth) {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var msg *mail.Message
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		u, err := s.findByEmail(ctx, tx, email)
		if err != nil || u == nil || !eligible(u) {
			return err
		}
		ttl, path, build := verifyEmailTTL, "/verify-email", mail.VerifyEmail
		if purpose == PurposeResetPassword {
			ttl, path, build = resetPasswordTTL, "/reset-password", mail.ResetPassword
		}
		tok, issued, err := issueToken(ctx, tx, u, purpose, ttl)
		if issued {
			m := build(email, st.Name, s.link(path, tok))
			msg = &m
		}
		return err
	})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if msg != nil {
		s.authSend(ctx, *msg)
	}
	w.WriteHeader(http.StatusAccepted)
}

// ConfirmPasswordReset handles POST /api/v1/auth/password-reset/confirm {"token","password"}: sets the
// password, marks the email verified, deletes all the user's sessions, 204. 400 weak_password /
// invalid_token; 403 password_auth_disabled. It does not sign in.
func (s *Service) ConfirmPasswordReset(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Password string }
	if err := httpx.ReadJSON(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	ctx := r.Context()
	st, err := s.settings(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if !st.PasswordAuth {
		httpx.Error(w, http.StatusForbidden, "password_auth_disabled", "password sign-in is disabled")
		return
	}
	if !ValidPassword(in.Password) { // checked first, so a weak password does not burn the token
		httpx.Error(w, http.StatusBadRequest, "weak_password", "password must be 10 to 256 characters")
		return
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		u, err := consumeToken(ctx, tx, PurposeResetPassword, in.Token)
		if err != nil {
			return err
		}
		set := map[string]any{"password_hash": hash}
		if u.EmailVerifiedAt == nil {
			set["email_verified_at"] = time.Now()
		}
		if err := tx.Model(u).Updates(set).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", u.ID).Delete(&Session{}).Error; err != nil {
			return err
		}
		return notifySessionsEnded(ctx, tx, u.ID)
	})
	s.tokenResult(w, err)
}
