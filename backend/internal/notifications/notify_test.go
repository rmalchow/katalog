package notifications

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// testType renders "@<actor> did something at <kata path>" linking to the kata page.
const testType = "test_thing"

func init() {
	Register(Type{Name: testType, Label: "Test thing", Description: "Something happens.", Inbox: true, Email: false,
		Render: func(r Row) Rendered {
			return Rendered{Title: "@" + r.Data["actor"].(string) + " did something", Text: "At " + r.KataPath + ".",
				Link: Link{"Open the kata", "/katas/" + r.KataPath}}
		}})
}

type fixture struct {
	db               *gorm.DB
	alice, bob, carl *identity.User // alice: verified email; bob: unverified; carl: disabled
	kata             uuid.UUID      // alice/go-worker-pool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	gdb := dbtest.New(t)
	if err := instance.EnsureSeeded(t.Context(), gdb, config.InstanceSeed{Name: "Katalog", ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	user := func(handle string, verified bool, status identity.Status) *identity.User {
		email := handle + "@example.org"
		u := &identity.User{Handle: handle, Email: &email, Role: identity.RoleUser, Status: status}
		if verified {
			u.EmailVerifiedAt = &now
		}
		if err := gdb.Create(u).Error; err != nil {
			t.Fatal(err)
		}
		return u
	}
	f := &fixture{db: gdb, alice: user("alice", true, identity.StatusActive), bob: user("bob", false, identity.StatusActive),
		carl: user("carl", true, identity.StatusDisabled), kata: uuid.New()}
	if err := gdb.Exec(`INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at)
		VALUES (?, ?, 'go-worker-pool', 'kata', 'signed_in', now(), now())`, f.kata, f.alice.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Exec(`INSERT INTO katas (id, short_id, created_at, updated_at) VALUES (?, 'abcdefgh', now(), now())`, f.kata).Error; err != nil {
		t.Fatal(err)
	}
	return f
}

// notify runs Notify for users in its own transaction, actor bob.
func (f *fixture) notify(t *testing.T, key string, users ...*identity.User) {
	t.Helper()
	if err := f.db.Transaction(func(tx *gorm.DB) error { return Notify(t.Context(), tx, f.n(key, users...)) }); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) n(key string, users ...*identity.User) N {
	var ids []uuid.UUID
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	return N{Type: testType, Users: ids, Actor: f.bob.ID, KataID: &f.kata, Data: map[string]any{"actor": "bob"}, Key: key}
}

func (f *fixture) count(t *testing.T, u *identity.User) int {
	t.Helper()
	var n int
	if err := f.db.Raw(`SELECT count(*) FROM notifications WHERE user_id = ?`, u.ID).Row().Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *fixture) setPref(t *testing.T, u *identity.User, inbox, email bool) {
	t.Helper()
	if err := f.db.Exec(`INSERT INTO notification_preferences VALUES (?, ?, ?, ?)`, u.ID, testType, inbox, email).Error; err != nil {
		t.Fatal(err)
	}
}

// subscribe returns a subscription of u on a running hub, after it listens.
func subscribe(t *testing.T, gdb *gorm.DB, u *identity.User) *events.Sub {
	t.Helper()
	h := events.NewHub(dbtest.URL(t, gdb), slog.New(slog.DiscardHandler))
	sub := h.Subscribe(u.ID)
	t.Cleanup(sub.Close)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	if d := recv(t, sub); d.Type != events.Resync {
		t.Fatalf("first delivery %s, want resync", d.Type)
	}
	return sub
}

func recv(t *testing.T, s *events.Sub) events.Delivery {
	t.Helper()
	select {
	case d := <-s.C:
		return d
	case <-time.After(5 * time.Second):
		t.Fatal("no delivery within 5 s")
		return events.Delivery{}
	}
}

func TestNotify(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sub := subscribe(t, f.db, f.alice)

	// bob is the actor, carl is disabled: only alice gets one, with an event.
	f.notify(t, "", f.alice, f.bob, f.carl)
	if a, b, c := f.count(t, f.alice), f.count(t, f.bob), f.count(t, f.carl); a != 1 || b != 0 || c != 0 {
		t.Fatalf("rows alice %d bob %d carl %d, want 1 0 0", a, b, c)
	}
	var id uuid.UUID
	var state string
	if err := f.db.Raw(`SELECT id, email_state FROM notifications WHERE user_id = ?`, f.alice.ID).Row().Scan(&id, &state); err != nil {
		t.Fatal(err)
	}
	if d := recv(t, sub); d.Type != "notification.created" || string(d.Data) != `{"notification":"`+id.String()+`"}` {
		t.Fatalf("got %s %s", d.Type, d.Data)
	}
	if state != "none" {
		t.Errorf("email_state %s, want none (email off by default)", state)
	}

	// Idempotency key: the second is not created.
	f.notify(t, "k1", f.alice)
	f.notify(t, "k1", f.alice)
	if n := f.count(t, f.alice); n != 2 {
		t.Fatalf("%d rows after the same key twice, want 2", n)
	}
	recv(t, sub) // the event of the first k1

	// Rolled back: nothing stored.
	_ = f.db.Transaction(func(tx *gorm.DB) error {
		if err := Notify(t.Context(), tx, f.n("", f.alice)); err != nil {
			t.Fatal(err)
		}
		return errors.New("rollback")
	})
	if n := f.count(t, f.alice); n != 2 {
		t.Fatalf("%d rows after a rollback, want 2", n)
	}

	// Inbox off, email on: a row with email pending, no event. Both off: no row.
	if err := f.db.Exec(`INSERT INTO notification_preferences VALUES (?, ?, false, true)`, f.alice.ID, testType).Error; err != nil {
		t.Fatal(err)
	}
	f.notify(t, "", f.alice)
	if err := f.db.Raw(`SELECT email_state FROM notifications WHERE user_id = ? AND NOT inbox`, f.alice.ID).Row().Scan(&state); err != nil || state != "pending" {
		t.Fatalf("email-only row state %q, err %v", state, err)
	}
	f.setPref(t, f.bob, false, false)
	if err := f.db.Transaction(func(tx *gorm.DB) error {
		n := f.n("", f.bob)
		n.Actor = f.alice.ID
		return Notify(t.Context(), tx, n)
	}); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, f.bob); n != 0 {
		t.Fatalf("bob with both channels off has %d rows", n)
	}
	// The next delivery to alice is the marker: the email-only row published nothing.
	if err := events.Publish(t.Context(), f.db, events.Event{Type: "marker", Users: []uuid.UUID{f.alice.ID}}); err != nil {
		t.Fatal(err)
	}
	if d := recv(t, sub); d.Type != "marker" {
		t.Fatalf("got %s %s, want nothing before the marker", d.Type, d.Data)
	}

	if err := Notify(t.Context(), f.db, N{Type: "nope", Users: []uuid.UUID{f.alice.ID}}); err == nil {
		t.Error("unregistered type accepted")
	}
}

func TestRenderFollowsRename(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.notify(t, "", f.alice)
	if err := f.db.Exec(`UPDATE repositories SET name = 'go-bounded-workers' WHERE id = ?`, f.kata).Error; err != nil {
		t.Fatal(err)
	}
	var rows []stored
	if err := f.db.Raw(selectStored+` WHERE n.user_id = ?`, f.alice.ID).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	v := rows[0].view()
	if v.Link.Href != "/katas/alice/go-bounded-workers" || v.Title != "@bob did something" || v.Links == nil || v.Read {
		t.Fatalf("view %+v", v)
	}
}

func TestResolveAndDeleteKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.setPref(t, f.alice, true, true) // inbox and email: the email is pending
	sub := subscribe(t, f.db, f.alice)
	f.notify(t, "q1", f.alice)
	f.notify(t, "q2", f.alice)
	var id uuid.UUID
	if err := f.db.Raw(`SELECT id FROM notifications WHERE user_id = ? AND idempotency_key = 'q1'`, f.alice.ID).Row().Scan(&id); err != nil {
		t.Fatal(err)
	}
	recv(t, sub)
	recv(t, sub) // the two notification.created

	resolve := func(key string, data map[string]any) {
		t.Helper()
		if err := f.db.Transaction(func(tx *gorm.DB) error { return Resolve(t.Context(), tx, f.alice.ID, key, data) }); err != nil {
			t.Fatal(err)
		}
	}
	resolve("q1", map[string]any{"ended": "submitted"})
	var read bool
	var state, data string
	if err := f.db.Raw(`SELECT read_at IS NOT NULL, email_state, data::text FROM notifications WHERE id = ?`, id).Row().Scan(&read, &state, &data); err != nil {
		t.Fatal(err)
	}
	if !read || state != "none" || !strings.Contains(data, `"ended": "submitted"`) || !strings.Contains(data, `"actor": "bob"`) {
		t.Fatalf("read %v state %s data %s", read, state, data)
	}
	if d := recv(t, sub); d.Type != "notification.read" || string(d.Data) != `{"notification":"`+id.String()+`"}` {
		t.Fatalf("got %s %s", d.Type, d.Data)
	}
	// The sender has nothing to send for the resolved one; q2 is still pending.
	rec := &flaky{}
	s := New(f.db, rec, "https://www.katalog.acmealias.org/")
	if _, err := s.pass(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := len(rec.Sent()); n != 1 {
		t.Fatalf("%d emails sent, want 1 (q2 only)", n)
	}

	// A missing key is a no-op without an event: the marker is the next delivery.
	resolve("missing", map[string]any{"ended": "expired"})
	if err := events.Publish(t.Context(), f.db, events.Event{Type: "marker", Users: []uuid.UUID{f.alice.ID}}); err != nil {
		t.Fatal(err)
	}
	if d := recv(t, sub); d.Type != "marker" {
		t.Fatalf("got %s, want the marker", d.Type)
	}

	// DeleteKey removes only that user's row; the same key of another user stays.
	if err := f.db.Transaction(func(tx *gorm.DB) error {
		n := f.n("q2", f.bob)
		n.Actor = f.alice.ID
		return Notify(t.Context(), tx, n)
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Transaction(func(tx *gorm.DB) error { return DeleteKey(t.Context(), tx, f.alice.ID, "q2") }); err != nil {
		t.Fatal(err)
	}
	if a, b := f.count(t, f.alice), f.count(t, f.bob); a != 1 || b != 1 {
		t.Fatalf("rows alice %d bob %d, want 1 1", a, b)
	}

	// Both roll back with the transaction.
	_ = f.db.Transaction(func(tx *gorm.DB) error {
		if err := Resolve(t.Context(), tx, f.bob.ID, "q2", map[string]any{"ended": "x"}); err != nil {
			t.Fatal(err)
		}
		if err := DeleteKey(t.Context(), tx, f.alice.ID, "q1"); err != nil {
			t.Fatal(err)
		}
		return errors.New("rollback")
	})
	var unread int
	if err := f.db.Raw(`SELECT count(*) FROM notifications WHERE user_id = ? AND read_at IS NULL`, f.bob.ID).Row().Scan(&unread); err != nil || unread != 1 {
		t.Fatalf("bob unread %d err %v, want 1 after rollback", unread, err)
	}
	if n := f.count(t, f.alice); n != 1 {
		t.Fatalf("alice has %d rows after rolled-back delete, want 1", n)
	}
}
