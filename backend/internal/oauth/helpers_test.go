package oauth

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// newTestServer returns a Server on a fresh migrated schema with seeded instance settings.
func newTestServer(t *testing.T) *Server {
	t.Helper()
	gdb := dbtest.New(t)
	err := instance.EnsureSeeded(t.Context(), gdb, config.InstanceSeed{
		Name: "Katalog", PasswordAuth: true, SelfSignup: true, ProfileVisibility: "public",
	})
	if err != nil {
		t.Fatal(err)
	}
	return New(gdb, Config{PublicURL: "https://www.katalog.test", AccessTTL: time.Hour, RefreshTTL: 720 * time.Hour})
}

var userSeq atomic.Int64

// createUser inserts an active user with a verified email and a unique handle unless mods override.
func createUser(t *testing.T, s *Server, handle string, mods ...func(*identity.User)) *identity.User {
	t.Helper()
	now := time.Now()
	email := fmt.Sprintf("%s-%d@example.com", handle, userSeq.Add(1))
	u := &identity.User{Handle: handle, Email: &email, EmailVerifiedAt: &now, Role: identity.RoleUser, Status: identity.StatusActive}
	for _, m := range mods {
		m(u)
	}
	if err := s.DB.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

// asUser wraps a handler so requests carry u as the signed-in user.
func asUser(u *identity.User) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(identity.WithUser(r.Context(), u)))
		})
	}
}
