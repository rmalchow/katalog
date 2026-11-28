package identity

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

const (
	oidcCookie     = "katalog_oidc"
	oidcCookiePath = "/api/v1/auth/oidc/"
	maxHandleTries = 20
)

// OIDC serves the provider list and the OIDC start/callback flow.
type OIDC struct {
	s         *Service
	providers []*oidcProvider // in configuration order
	client    *http.Client
}

type oidcProvider struct {
	cfg config.OIDCProvider

	mu       sync.Mutex
	provider *oidc.Provider // nil until discovery succeeds; failures are not cached
}

// NewOIDC builds the registry; discovery happens on first use.
func NewOIDC(s *Service, providers []config.OIDCProvider) *OIDC {
	o := &OIDC{s: s, client: &http.Client{Timeout: 10 * time.Second}}
	for _, p := range providers {
		o.providers = append(o.providers, &oidcProvider{cfg: p})
		slog.Info("oidc provider", "id", p.ID, "issuer", p.Issuer, "redirect_uri", o.redirectURI(p.ID))
	}
	return o
}

func (o *OIDC) redirectURI(id string) string {
	return o.s.Cfg.PublicURL + oidcCookiePath + id + "/callback"
}

func (o *OIDC) lookup(id string) *oidcProvider {
	for _, p := range o.providers {
		if p.cfg.ID == id {
			return p
		}
	}
	return nil
}

// discover returns the provider and its oauth2 config, fetching discovery on first use.
func (o *OIDC) discover(ctx context.Context, p *oidcProvider) (*oidc.Provider, *oauth2.Config, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.provider == nil {
		// The key set keeps this context for later key fetches, so it must outlive the request.
		pr, err := oidc.NewProvider(oidc.ClientContext(context.Background(), o.client), p.cfg.Issuer)
		if err != nil {
			slog.WarnContext(ctx, "oidc discovery", "provider", p.cfg.ID, "err", err)
			return nil, nil, err
		}
		p.provider = pr
	}
	return p.provider, &oauth2.Config{
		ClientID: p.cfg.ClientID, ClientSecret: p.cfg.ClientSecret,
		Endpoint: p.provider.Endpoint(), RedirectURL: o.redirectURI(p.cfg.ID),
		Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
	}, nil
}

// Providers: GET /api/v1/auth/providers.
func (o *OIDC) Providers(w http.ResponseWriter, _ *http.Request) {
	type item struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	list := make([]item, 0, len(o.providers))
	for _, p := range o.providers {
		list = append(list, item{p.cfg.ID, p.cfg.Name})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"providers": list})
}

// oidcFlow is the content of the katalog_oidc cookie. Deliberately unsigned: every value only
// has meaning for the browser holding it, and returnTo is re-validated at the callback.
type oidcFlow struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	ReturnTo string `json:"returnTo"`
	Mode     string `json:"mode"`
}

// safeReturnTo keeps local paths and absolute URLs on exactly one of the given origins (the admin
// URL and the extra origins: scheme and host with port, no userinfo); anything else (open
// redirects) becomes "/". Empty origins are ignored. The web app mirrors this rule for the admin
// URL in frontend/projects/shared/src/return-to.ts.
func safeReturnTo(s string, origins ...string) string {
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") && !strings.HasPrefix(s, `/\`) {
		if u, err := url.Parse(s); err == nil && u.Scheme == "" && u.Host == "" {
			return s
		}
		return "/"
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Opaque != "" {
		return "/"
	}
	for _, o := range origins {
		if o != "" && strings.EqualFold(u.Scheme+"://"+u.Host, o) {
			return s
		}
	}
	return "/"
}

// returnURL is where the browser goes after sign-in: a local path on the public site (the admin
// app included, at /admin/…), or a URL on an extra origin as it is.
func (s *Service) returnURL(returnTo string) string {
	rt := safeReturnTo(returnTo, s.Cfg.ExtraOrigins...)
	if strings.HasPrefix(rt, "/") {
		return s.Cfg.PublicURL + rt
	}
	return rt
}

func (o *OIDC) fail(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, o.s.Cfg.PublicURL+"/signin?error="+code, http.StatusFound)
}

func (o *OIDC) setFlowCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: oidcCookie, Value: value, Path: oidcCookiePath, MaxAge: maxAge,
		HttpOnly: true, Secure: o.s.secureCookies(), SameSite: http.SameSiteLaxMode,
	})
}

// Start: GET /api/v1/auth/oidc/{provider}/start?returnTo=…&mode=login|link. Wrap in Authenticate.
func (o *OIDC) Start(w http.ResponseWriter, r *http.Request) {
	p := o.lookup(r.PathValue("provider"))
	if p == nil {
		httpx.NotFound(w, r)
		return
	}
	q := r.URL.Query()
	mode := "login"
	if q.Get("mode") == "link" {
		mode = "link"
		if _, ok := UserFrom(r.Context()); !ok {
			o.fail(w, r, "link_requires_session")
			return
		}
	}
	_, oc, err := o.discover(r.Context(), p)
	if err != nil {
		o.fail(w, r, "idp_unavailable")
		return
	}
	state, _ := newToken()
	nonce, _ := newToken()
	f := oidcFlow{State: state, Nonce: nonce, Verifier: oauth2.GenerateVerifier(),
		ReturnTo: safeReturnTo(q.Get("returnTo"), o.s.Cfg.ExtraOrigins...), Mode: mode}
	b, _ := json.Marshal(f)
	o.setFlowCookie(w, base64.RawURLEncoding.EncodeToString(b), 600)
	http.Redirect(w, r, oc.AuthCodeURL(state, oauth2.S256ChallengeOption(f.Verifier), oidc.Nonce(nonce)), http.StatusFound)
}

func readOIDCFlow(r *http.Request) (oidcFlow, bool) {
	var f oidcFlow
	c, err := r.Cookie(oidcCookie)
	if err != nil {
		return f, false
	}
	b, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || json.Unmarshal(b, &f) != nil {
		return f, false
	}
	return f, f.State != ""
}

type oidcClaims struct {
	Subject           string `json:"sub"`
	Email             string `json:"email"`
	EmailVerified     bool   `json:"email_verified"`
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
}

// Callback: GET /api/v1/auth/oidc/{provider}/callback?code=…&state=…. Wrap in Authenticate.
func (o *OIDC) Callback(w http.ResponseWriter, r *http.Request) {
	p := o.lookup(r.PathValue("provider"))
	if p == nil {
		httpx.NotFound(w, r)
		return
	}
	ctx := r.Context()
	q := r.URL.Query()
	f, ok := readOIDCFlow(r)
	o.setFlowCookie(w, "", -1)
	if !ok || q.Get("state") != f.State {
		o.fail(w, r, "state_mismatch")
		return
	}
	if e := q.Get("error"); e != "" {
		slog.InfoContext(ctx, "oidc idp error", "provider", p.cfg.ID, "error", e, "description", q.Get("error_description"))
		o.fail(w, r, "idp_error")
		return
	}
	pr, oc, err := o.discover(ctx, p)
	if err != nil {
		o.fail(w, r, "idp_unavailable")
		return
	}
	claims, err := o.verify(ctx, pr, oc, q.Get("code"), f)
	if err != nil {
		slog.WarnContext(ctx, "oidc callback", "provider", p.cfg.ID, "err", err)
		o.fail(w, r, "idp_error")
		return
	}

	code, err := o.outcome(w, r, p.cfg, f.Mode, claims)
	switch {
	case err != nil:
		httpx.Internal(w, err)
	case code != "":
		o.fail(w, r, code)
	default:
		http.Redirect(w, r, o.s.returnURL(f.ReturnTo), http.StatusFound)
	}
}

// verify exchanges the code (with the PKCE verifier) and checks the ID token and its nonce.
func (o *OIDC) verify(ctx context.Context, pr *oidc.Provider, oc *oauth2.Config, code string, f oidcFlow) (oidcClaims, error) {
	var c oidcClaims
	ctx = oidc.ClientContext(ctx, o.client)
	tok, err := oc.Exchange(ctx, code, oauth2.VerifierOption(f.Verifier))
	if err != nil {
		return c, fmt.Errorf("exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		return c, errors.New("no id_token in token response")
	}
	idt, err := pr.Verifier(&oidc.Config{ClientID: oc.ClientID}).Verify(ctx, raw)
	if err != nil {
		return c, fmt.Errorf("verify: %w", err)
	}
	if idt.Nonce != f.Nonce {
		return c, errors.New("nonce mismatch")
	}
	if err := idt.Claims(&c); err != nil {
		return c, fmt.Errorf("claims: %w", err)
	}
	if c.Subject == "" {
		return c, errors.New("empty sub")
	}
	return c, nil
}

// outcome applies the design's outcome table. It returns a sign-in error code, or "" on success
// (session set where one is due), or an internal error.
func (o *OIDC) outcome(w http.ResponseWriter, r *http.Request, p config.OIDCProvider, mode string, c oidcClaims) (string, error) {
	ctx := r.Context()
	gdb := o.s.DB.WithContext(ctx)
	var id OIDCIdentity
	err := gdb.Where("provider = ? AND subject = ?", p.ID, c.Subject).First(&id).Error
	found := err == nil
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}

	if mode == "link" {
		cur, ok := UserFrom(ctx)
		switch {
		case !ok:
			return "link_requires_session", nil
		case found && id.UserID == cur.ID:
			return "", nil
		case found:
			return "identity_in_use", nil
		}
		err := gdb.Create(&OIDCIdentity{UserID: cur.ID, Provider: p.ID, Subject: c.Subject, Email: c.Email}).Error
		if _, dup := db.UniqueViolation(err); dup {
			return "identity_in_use", nil
		}
		return "", err
	}

	var u User
	if found {
		if err := gdb.Model(&id).Update("email", c.Email).Error; err != nil {
			return "", err
		}
		if err := gdb.First(&u, "id = ?", id.UserID).Error; err != nil {
			return "", err
		}
	} else {
		code, err := o.provision(ctx, p, c, &u)
		if code != "" || err != nil {
			return code, err
		}
	}
	switch err := o.s.signIn(w, r, &u); {
	case errors.Is(err, ErrPending):
		return "account_pending", nil
	case errors.Is(err, ErrDisabled):
		return "account_disabled", nil
	default:
		return "", err
	}
}

// provision creates user and identity for an unknown subject in login mode.
func (o *OIDC) provision(ctx context.Context, p config.OIDCProvider, c oidcClaims, u *User) (string, error) {
	if p.Provisioning == "off" {
		return "not_provisioned", nil
	}
	gdb := o.s.DB.WithContext(ctx)
	*u = User{Role: RoleUser, Status: StatusActive, DisplayName: oidcTruncate(c.Name, 100)}
	if c.EmailVerified && c.Email != "" {
		email, now := strings.ToLower(c.Email), time.Now()
		var n int64
		if err := gdb.Model(&User{}).Where("email = ?", email).Count(&n).Error; err != nil {
			return "", err
		}
		if n > 0 {
			return "email_in_use", nil
		}
		u.Email, u.EmailVerifiedAt = &email, &now
	}
	if p.Provisioning != "on" && (u.Email == nil || !o.s.bootstrapAdmits(ctx, *u.Email)) {
		u.Status = StatusPending
	}

	base := DeriveHandle(c.PreferredUsername, c.Email, c.Name)
	// ponytail: at most 20 candidates (base, base-2 … base-20); a 21st person with the same base fails with 500.
	for n := 1; n <= maxHandleTries; n++ {
		h := suffixHandle(base, n)
		if ValidHandle(h) != nil {
			continue // reserved, e.g. "admin" -> "admin-2"
		}
		var taken int64
		if err := gdb.Model(&User{}).Where("handle = ?", h).Count(&taken).Error; err != nil {
			return "", err
		}
		if taken > 0 {
			continue
		}
		u.ID, u.Handle = uuid.Nil, h
		err := gdb.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(u).Error; err != nil {
				return err
			}
			if err := tx.Create(&OIDCIdentity{UserID: u.ID, Provider: p.ID, Subject: c.Subject, Email: c.Email}).Error; err != nil {
				return err
			}
			return notifyAdmins(ctx, tx, u.ID)
		})
		switch constraint, _ := db.UniqueViolation(err); {
		case err == nil:
			return "", nil
		case constraint == "users_handle_key":
			continue // lost a race for this handle
		case constraint == "users_email_key":
			return "email_in_use", nil
		default:
			return "", err
		}
	}
	return "", fmt.Errorf("no free handle for base %q", base)
}

// suffixHandle returns base for n == 1, else base-n with base cut so the result stays ≤ 39.
func suffixHandle(base string, n int) string {
	if n == 1 {
		return base
	}
	s := fmt.Sprintf("-%d", n)
	if len(base) > 39-len(s) {
		base = strings.TrimRight(base[:39-len(s)], "-")
	}
	return base + s
}

func oidcTruncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
