package attempts

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

type startedRow struct {
	UserID, ActorID, AttemptID uuid.UUID
	Actor, Title, Version      string
	EmailState                 string
}

func startedRows(t *testing.T, f *fixture) []startedRow {
	t.Helper()
	var rows []startedRow
	if err := f.s.DB.Raw(`SELECT user_id, actor_id, attempt_id, data->>'actor' AS actor,
			data->>'kataTitle' AS title, data->>'version' AS version, email_state
		FROM notifications WHERE type = 'attempt_started' ORDER BY user_id`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestNotifyAttemptStarted(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	rows := startedRows(t, f)
	if len(rows) != 1 {
		t.Fatalf("rows %+v", rows)
	}
	r := rows[0]
	if r.UserID != f.alice.ID || r.ActorID != f.bob.ID || r.AttemptID != a.ID || r.Actor != "bob" ||
		r.Title != f.v1.Manifest.Title || r.Version != "v1.0.0" || r.EmailState != "none" {
		t.Errorf("row %+v", r)
	}
}

func TestNotifyOwnAttemptNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if _, err := f.s.Start(t.Context(), f.alice, "alice/go-worker-pool", ""); err != nil {
		t.Fatal(err)
	}
	if rows := startedRows(t, f); len(rows) != 0 {
		t.Fatalf("rows %+v", rows)
	}
}

func TestNotifyPlatformKataAdmins(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	root := createUser(t, f.s.DB, "root", identity.RoleAdmin)
	ops := createUser(t, f.s.DB, "ops", identity.RoleAdmin)
	r := &repos.Repository{Name: "platform-kata", Kind: repos.KindKata, Visibility: repos.VisibilitySignedIn}
	f.s.DB.Create(r)
	k := &katas.Kata{}
	k.ID = r.ID
	f.s.DB.Create(k)
	addVersion(t, f.s.DB, r, katas.Semver{Major: 1}, strings.Repeat("1", 40), true)

	if _, err := f.s.Start(t.Context(), ops, "katalog/platform-kata", ""); err != nil {
		t.Fatal(err)
	}
	rows := startedRows(t, f)
	if len(rows) != 1 || rows[0].UserID != root.ID {
		t.Fatalf("an admin starting notifies the other admins only: %+v", rows)
	}
	if _, err := f.s.Start(t.Context(), f.bob, "katalog/platform-kata", ""); err != nil {
		t.Fatal(err)
	}
	if rows = startedRows(t, f); len(rows) != 3 {
		t.Fatalf("bob starting notifies both admins: %+v", rows)
	}
}
