package identity

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail"
)

// Config is the part of config.API the identity service reads.
type Config struct {
	PublicURL       string // no trailing slash
	SessionTTL      time.Duration
	BootstrapAdmins []string // lowercased addresses
	CookieDomain    string   // optional, no leading dot: the session cookie then reaches every subdomain
	ExtraOrigins    []string // optional, lowercased, no trailing slash: further origins sign-in may return to
}

// Service holds what every identity handler needs.
type Service struct {
	DB   *gorm.DB
	Mail mail.Sender
	Cfg  Config
}

func NewService(gdb *gorm.DB, sender mail.Sender, cfg Config) *Service {
	return &Service{DB: gdb, Mail: sender, Cfg: cfg}
}

// Sign-in refusals; callers map them to their own error shape.
var (
	ErrPending  = errors.New("account pending approval")
	ErrDisabled = errors.New("account disabled")
)

func (s *Service) secureCookies() bool { return strings.HasPrefix(s.Cfg.PublicURL, "https://") }

// link builds a web-app URL carrying a token, e.g. link("/verify-email", t).
func (s *Service) link(path, token string) string {
	return s.Cfg.PublicURL + path + "?token=" + url.QueryEscape(token)
}

func (s *Service) settings(ctx context.Context) (instance.Settings, error) {
	return instance.Get(ctx, s.DB)
}

// signIn is the single exit of every sign-in path: it refuses pending and disabled users,
// applies the first-admin bootstrap rule, creates the session and sets the cookie.
func (s *Service) signIn(w http.ResponseWriter, r *http.Request, u *User) error {
	switch u.Status {
	case StatusPending:
		return ErrPending
	case StatusDisabled:
		return ErrDisabled
	}
	ctx := r.Context()
	if u.Role != RoleAdmin && u.Email != nil && u.EmailVerifiedAt != nil && s.bootstrapAdmits(ctx, *u.Email) {
		// ponytail: check-then-update race; two listed users signing in at once may both be promoted (harmless, design.md).
		if err := s.DB.WithContext(ctx).Model(u).Update("role", RoleAdmin).Error; err != nil {
			return err
		}
		u.Role = RoleAdmin
	}
	token, err := s.createSession(ctx, u.ID)
	if err != nil {
		return err
	}
	s.setSessionCookie(w, r, token)
	return nil
}

// bootstrapAdmits reports whether email is listed in KATALOG_BOOTSTRAP_ADMINS while no active admin exists.
func (s *Service) bootstrapAdmits(ctx context.Context, email string) bool {
	if !slices.Contains(s.Cfg.BootstrapAdmins, strings.ToLower(email)) {
		return false
	}
	var n int64
	err := s.DB.WithContext(ctx).Model(&User{}).
		Where("role = ? AND status = ?", RoleAdmin, StatusActive).Count(&n).Error
	if err != nil {
		slog.ErrorContext(ctx, "bootstrap admin check", "err", err)
		return false
	}
	return n == 0
}
