package identity

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail/mailtest"
)

// newTestService returns a Service on a fresh migrated schema with seeded instance settings
// (password auth and self-signup on, public profiles), a mail recorder and an http public URL.
// Tests adjust s.Cfg or the settings row as they need.
func newTestService(t *testing.T) (*Service, *mailtest.Recorder) {
	t.Helper()
	gdb := dbtest.New(t)
	err := instance.EnsureSeeded(t.Context(), gdb, config.InstanceSeed{
		Name: "Katalog", PasswordAuth: true, SelfSignup: true, ProfileVisibility: "public",
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := &mailtest.Recorder{}
	return NewService(gdb, rec, Config{PublicURL: "http://katalog.test", SessionTTL: 720 * time.Hour}), rec
}

var userSeq atomic.Int64

// createUser inserts a user with the given email ("" for none), defaults: unique handle,
// role user, status active, email verified, no password. mods override any of that.
func createUser(t *testing.T, s *Service, email string, mods ...func(*User)) *User {
	t.Helper()
	now := time.Now()
	u := &User{Handle: fmt.Sprintf("user-%d", userSeq.Add(1)), Role: RoleUser, Status: StatusActive}
	if email != "" {
		u.Email, u.EmailVerifiedAt = &email, &now
	}
	for _, m := range mods {
		m(u)
	}
	if err := s.DB.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

func withRole(r Role) func(*User)      { return func(u *User) { u.Role = r } }
func withStatus(st Status) func(*User) { return func(u *User) { u.Status = st } }
func unverified(u *User)               { u.EmailVerifiedAt = nil }

func withPassword(p string) func(*User) {
	return func(u *User) {
		h, err := HashPassword(p)
		if err != nil {
			panic(err)
		}
		u.PasswordHash = &h
	}
}

// signedInClient creates a session for u and returns its cookie, ready for req.AddCookie.
func signedInClient(t *testing.T, s *Service, u *User) *http.Cookie {
	t.Helper()
	token, err := s.createSession(t.Context(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: sessionCookie, Value: token}
}

// serve runs one request through h, with the cookie when not nil.
func serve(h http.Handler, method, target, body string, c *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// responseCookie returns the named Set-Cookie of a response, or nil.
func responseCookie(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}
