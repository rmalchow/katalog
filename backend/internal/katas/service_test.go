package katas

import (
	"errors"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

func hasKataRow(t *testing.T, s *Service, r *repos.Repository) bool {
	t.Helper()
	var n int64
	if err := s.DB.Model(&Kata{}).Where("id = ?", r.ID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func TestCreateOwnKata(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u, r := newKata(t, s)
	if r.Kind != repos.KindKata || r.Visibility != repos.VisibilityPrivate || r.OwnerID == nil || *r.OwnerID != u.ID {
		t.Fatalf("repo %+v", r)
	}
	if !hasKataRow(t, s, r) || latest(t, s, r) != "" {
		t.Error("want a katas row without latest version (draft)")
	}
	// The own handle, in any case, is the same owner.
	r2, err := s.Create(t.Context(), u, "Alice", "second")
	if err != nil || *r2.OwnerID != u.ID {
		t.Fatalf("own handle: %v", err)
	}
}

func TestCreatePlatformKata(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	admin := createUser(t, s.DB, "root", identity.RoleAdmin)
	r, err := s.Create(t.Context(), admin, "katalog", "intro")
	if err != nil {
		t.Fatal(err)
	}
	if r.OwnerID != nil || !hasKataRow(t, s, r) {
		t.Errorf("repo %+v", r)
	}
	user := createUser(t, s.DB, "bob", identity.RoleUser)
	if _, err := s.Create(t.Context(), user, "katalog", "other"); !errors.Is(err, ErrForbidden) {
		t.Errorf("non-admin platform: %v", err)
	}
	if _, err := s.Create(t.Context(), user, "root", "other"); !errors.Is(err, ErrForbidden) {
		t.Errorf("other user's handle: %v", err)
	}
}

func TestCreateDuplicateAndRecovery(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u, _ := newKata(t, s)
	if _, err := s.Create(t.Context(), u, "", "go-worker-pool"); !errors.Is(err, repos.ErrExists) {
		t.Errorf("duplicate: %v", err)
	}
	// A non-kata repo of the same name stays a conflict.
	if _, err := s.Repos.Create(t.Context(), u, "taken", repos.KindAttempt, repos.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(t.Context(), u, "", "taken"); !errors.Is(err, repos.ErrExists) {
		t.Errorf("non-kata repo: %v", err)
	}
	// A kata repo left without its katas row is completed by a retried create.
	orphan, err := s.Repos.Create(t.Context(), u, "orphan", repos.KindKata, repos.VisibilityPrivate)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Create(t.Context(), u, "", "orphan")
	if err != nil || got.ID != orphan.ID || !hasKataRow(t, s, orphan) {
		t.Fatalf("recovery: %v %+v", err, got)
	}
}
