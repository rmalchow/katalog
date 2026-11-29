package profiles

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail/mailtest"
)

func TestCanSee(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	target := identity.User{Status: identity.StatusActive}
	target.ID = id
	owner := identity.User{Role: identity.RoleUser}
	owner.ID = id
	other := &identity.User{Role: identity.RoleUser}
	admin := &identity.User{Role: identity.RoleAdmin}
	pending := target
	pending.Status = identity.StatusPending
	disabled := target
	disabled.Status = identity.StatusDisabled

	// anonymous, other user, owner, admin
	cases := []struct {
		name   string
		target identity.User
		vis    identity.Visibility
		want   [4]bool
	}{
		{"public", target, identity.VisibilityPublic, [4]bool{true, true, true, true}},
		{"signed_in", target, identity.VisibilitySignedIn, [4]bool{false, true, true, true}},
		{"private", target, identity.VisibilityPrivate, [4]bool{false, false, true, true}},
		{"pending", pending, identity.VisibilityPublic, [4]bool{false, false, false, true}},
		{"disabled", disabled, identity.VisibilityPublic, [4]bool{false, false, false, true}},
	}
	for _, c := range cases {
		for i, v := range []*identity.User{nil, other, &owner, admin} {
			if got := CanSee(v, c.target, c.vis); got != c.want[i] {
				t.Errorf("%s viewer %d: got %v, want %v", c.name, i, got, c.want[i])
			}
		}
	}
}

func TestEffective(t *testing.T) {
	t.Parallel()
	own := identity.VisibilityPrivate
	if Effective(identity.User{ProfileVisibility: &own}, identity.VisibilityPublic) != identity.VisibilityPrivate {
		t.Error("own setting must win")
	}
	if Effective(identity.User{}, identity.VisibilitySignedIn) != identity.VisibilitySignedIn {
		t.Error("unset must follow the default")
	}
}

type env struct {
	gdb *gorm.DB
	h   http.Handler
}

func newEnv(t *testing.T, def string) *env {
	t.Helper()
	gdb := dbtest.New(t)
	if err := instance.EnsureSeeded(t.Context(), gdb, config.InstanceSeed{Name: "K", ProfileVisibility: def}); err != nil {
		t.Fatal(err)
	}
	svc := identity.NewService(gdb, &mailtest.Recorder{}, identity.Config{PublicURL: "http://katalog.test", SessionTTL: time.Hour})
	mux := http.NewServeMux()
	Mount(mux, gdb)
	return &env{gdb, identity.Authenticate(svc, mux)}
}

func (e *env) user(t *testing.T, handle string, mods ...func(*identity.User)) *identity.User {
	t.Helper()
	u := &identity.User{Handle: handle, DisplayName: "Name " + handle, Role: identity.RoleUser, Status: identity.StatusActive}
	for _, m := range mods {
		m(u)
	}
	if err := e.gdb.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

// get requests the profile, signed in as viewer when not nil (session row inserted directly).
func (e *env) get(t *testing.T, handle string, viewer *identity.User) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/v1/users/"+handle, nil)
	if viewer != nil {
		tok := uuid.NewString()
		sum := sha256.Sum256([]byte(tok))
		s := identity.Session{UserID: viewer.ID, TokenHash: sum[:], ExpiresAt: time.Now().Add(time.Hour)}
		if err := e.gdb.Create(&s).Error; err != nil {
			t.Fatal(err)
		}
		r.AddCookie(&http.Cookie{Name: "katalog_session", Value: tok})
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func vis(v identity.Visibility) func(*identity.User) {
	return func(u *identity.User) { u.ProfileVisibility = &v }
}

func status(s identity.Status) func(*identity.User) { return func(u *identity.User) { u.Status = s } }

func admin(u *identity.User) { u.Role = identity.RoleAdmin }

func wantStatus(t *testing.T, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("status %d, want %d: %s", w.Code, code, w.Body)
	}
	if code == 404 {
		var b struct{ Error struct{ Code string } }
		_ = json.Unmarshal(w.Body.Bytes(), &b)
		if b.Error.Code != "not_found" {
			t.Fatalf("code %q: %s", b.Error.Code, w.Body)
		}
	}
}

func TestHandler(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "public")
	e.user(t, "alice", func(u *identity.User) { u.Tagline = "I like trains" })
	e.user(t, "sig", vis(identity.VisibilitySignedIn), func(u *identity.User) { u.Tagline = "secret tagline" })
	priv := e.user(t, "priv", vis(identity.VisibilityPrivate))
	e.user(t, "pend", status(identity.StatusPending))
	adm := e.user(t, "boss", admin)
	other := e.user(t, "bob")

	w := e.get(t, "Alice", nil) // case-insensitive
	wantStatus(t, w, 200)
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if _, has := m["email"]; has || m["handle"] != "alice" || m["displayName"] != "Name alice" || m["tagline"] != "I like trains" || m["createdAt"] == nil || m["stats"] == nil || len(m) != 5 {
		t.Errorf("body %v", m)
	}

	wantStatus(t, e.get(t, "nobody", nil), 404)
	w = e.get(t, "sig", nil)
	wantStatus(t, w, 404)
	if strings.Contains(w.Body.String(), "secret tagline") {
		t.Errorf("hidden profile leaked its tagline: %s", w.Body)
	}
	wantStatus(t, e.get(t, "sig", other), 200)
	wantStatus(t, e.get(t, "priv", other), 404)
	wantStatus(t, e.get(t, "priv", priv), 200)
	wantStatus(t, e.get(t, "priv", adm), 200)
	wantStatus(t, e.get(t, "pend", other), 404)
	wantStatus(t, e.get(t, "pend", adm), 200)
}

func TestInstanceDefaultFollowed(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "public")
	e.user(t, "alice")
	wantStatus(t, e.get(t, "alice", nil), 200)
	if err := e.gdb.Model(&instance.Settings{}).Where("true").Update("profile_visibility", "private").Error; err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.get(t, "alice", nil), 404)
}

// kata inserts a kata repository of owner with stars and attempts (by learner); version gives it a
// published version, visibility "private" makes it a draft (no version) or a kata made private.
func (e *env) kata(t *testing.T, owner, learner *identity.User, name, visibility string, version bool, stars, attempts int) {
	t.Helper()
	id := uuid.New()
	err := e.gdb.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at)
			VALUES (?, ?, ?, 'kata', ?, now(), now())`, id, owner.ID, name, visibility).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO katas (id, short_id, star_count, created_at, updated_at)
			VALUES (?, substr(md5(?), 1, 8), ?, now(), now())`, id, name, stars).Error; err != nil {
			return err
		}
		if !version {
			return nil
		}
		vid := uuid.New()
		if err := tx.Exec(`INSERT INTO kata_versions (id, kata_id, major, minor, patch, commit_sha, manifest,
			learner_instructions, search_text, created_at, updated_at, published_at)
			VALUES (?, ?, 1, 0, 0, repeat('a', 40), '{}', '', '', now(), now(), now())`, vid, id).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE katas SET latest_version_id = ? WHERE id = ?`, vid, id).Error; err != nil {
			return err
		}
		return tx.Exec(`WITH r AS (
				INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at)
				SELECT gen_random_uuid(), ?, ? || '-' || n, 'attempt', 'private', now(), now()
				FROM generate_series(1, ?) n RETURNING id)
			INSERT INTO attempts (id, kata_id, kata_version_id, status, objectives_met, created_at, updated_at)
			SELECT r.id, ?, ?, 'in_progress', 0, now(), now() FROM r`, learner.ID, name, attempts, id, vid).Error
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStats(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "public")
	alice := e.user(t, "alice")
	bob := e.user(t, "bob")
	e.user(t, "carol")
	e.user(t, "sig", vis(identity.VisibilitySignedIn))
	e.kata(t, alice, bob, "go-worker-pool", "signed_in", true, 12, 47)
	e.kata(t, alice, bob, "sql-joins", "signed_in", true, 29, 73)
	e.kata(t, alice, bob, "rust-threads", "private", true, 5, 3) // published, then made private
	e.kata(t, alice, bob, "rust-lifetimes", "private", false, 0, 0)

	statsOf := func(handle string, viewer *identity.User) stats {
		t.Helper()
		w := e.get(t, handle, viewer)
		wantStatus(t, w, 200)
		var b struct{ Stats *stats }
		if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil || b.Stats == nil {
			t.Fatalf("no stats (%v): %s", err, w.Body)
		}
		return *b.Stats
	}
	want := stats{Katas: 2, Stars: 41, AttemptsStarted: 120}
	for i, v := range []*identity.User{nil, bob, alice} { // anonymous, another user, alice herself
		if got := statsOf("alice", v); got != want {
			t.Errorf("viewer %d: stats %+v, want %+v", i, got, want)
		}
	}
	if got := statsOf("carol", nil); got != (stats{}) {
		t.Errorf("no katas: stats %+v, want zeros", got)
	}
	w := e.get(t, "sig", nil)
	wantStatus(t, w, 404)
	if strings.Contains(w.Body.String(), "stats") {
		t.Errorf("hidden profile leaked stats: %s", w.Body)
	}
}
