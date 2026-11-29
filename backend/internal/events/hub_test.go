package events

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
)

// LISTEN/NOTIFY channels are per database and every test has a database of its own (dbtest.New),
// so the tests run in parallel; each still uses fresh random user ids and asserts only on its own
// subscriptions.

// startHub runs a hub with fast backoff until the test ends and waits until it listens. Its
// connection carries a unique application_name, returned for pg_terminate_backend.
func startHub(t *testing.T, gdb *gorm.DB) (*Hub, string) {
	t.Helper()
	u, err := url.Parse(dbtest.URL(t, gdb))
	if err != nil {
		t.Fatal(err)
	}
	app := "katalog-hub-test-" + uuid.NewString()[:8]
	q := u.Query()
	q.Set("application_name", app)
	u.RawQuery = q.Encode()

	h := NewHub(u.String(), slog.New(slog.DiscardHandler))
	h.minBackoff, h.maxBackoff = 10*time.Millisecond, 50*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { h.Run(ctx); close(stopped) }()
	t.Cleanup(func() { cancel(); <-stopped })

	probe := h.Subscribe(uuid.New())
	defer probe.Close()
	deadline := time.After(10 * time.Second)
	for i := 0; ; i++ {
		publish(t, gdb, Event{Type: "probe.sent", Users: []uuid.UUID{probe.user}, Data: map[string]any{"n": i}})
		select {
		case d := <-probe.C:
			if d.Type == "probe.sent" {
				return h, app
			}
		case <-time.After(50 * time.Millisecond):
		case <-deadline:
			t.Fatal("hub never started listening")
		}
	}
}

func publish(t *testing.T, gdb *gorm.DB, e Event) {
	t.Helper()
	if err := Publish(t.Context(), gdb, e); err != nil {
		t.Fatal(err)
	}
}

func recv(t *testing.T, s *Sub) Delivery {
	t.Helper()
	select {
	case d := <-s.C:
		return d
	case <-time.After(5 * time.Second):
		t.Fatal("no delivery within 5 s")
		return Delivery{}
	}
}

// marker publishes a committed event to users and returns its type, to prove that everything
// published before it has been processed.
func marker(t *testing.T, gdb *gorm.DB, users ...uuid.UUID) string {
	t.Helper()
	publish(t, gdb, Event{Type: "marker.sent", Users: users})
	return "marker.sent"
}

func TestCommittedPublishDelivered(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	h, _ := startHub(t, gdb)
	bob := uuid.New()
	s := h.Subscribe(bob)
	defer s.Close()

	attempt := uuid.New()
	err := gdb.Transaction(func(tx *gorm.DB) error {
		return Publish(t.Context(), tx, Event{Type: "review.posted", Users: []uuid.UUID{bob},
			Data: map[string]any{"attempt": attempt, "kata": "alice/go-worker-pool"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	d := recv(t, s)
	want := fmt.Sprintf(`{"attempt":%q,"kata":"alice/go-worker-pool"}`, attempt)
	if d.Type != "review.posted" || string(d.Data) != want {
		t.Fatalf("got %s %s, want review.posted %s", d.Type, d.Data, want)
	}
}

func TestRolledBackAndMalformedNotDelivered(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	h, _ := startHub(t, gdb)
	bob := uuid.New()
	s := h.Subscribe(bob)
	defer s.Close()

	tx := gdb.Begin()
	publish(t, tx, Event{Type: "submission.created", Users: []uuid.UUID{bob}})
	tx.Rollback()
	if err := gdb.Exec("SELECT pg_notify(?, 'not json')", Channel).Error; err != nil {
		t.Fatal(err)
	}
	m := marker(t, gdb, bob)
	if d := recv(t, s); d.Type != m {
		t.Fatalf("got %s, want only the marker", d.Type)
	}
}

func TestTwoHubsBothDeliver(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	h1, _ := startHub(t, gdb)
	h2, _ := startHub(t, gdb)
	bob := uuid.New()
	s1, s2 := h1.Subscribe(bob), h2.Subscribe(bob)
	defer s1.Close()
	defer s2.Close()

	publish(t, gdb, Event{Type: "submission.created", Users: []uuid.UUID{bob}})
	for _, s := range []*Sub{s1, s2} {
		if d := recv(t, s); d.Type != "submission.created" {
			t.Fatalf("got %s", d.Type)
		}
	}
}

func TestLargeRecipientListAndNonRecipients(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	h, _ := startHub(t, gdb)
	var users []uuid.UUID
	var subs []*Sub
	for range 400 { // three payloads
		u := uuid.New()
		users = append(users, u)
		s := h.Subscribe(u)
		defer s.Close()
		subs = append(subs, s)
	}
	carol := h.Subscribe(uuid.New())
	defer carol.Close()

	publish(t, gdb, Event{Type: "admin.users.changed", Users: append(users, users[0])})
	m := marker(t, gdb, append(users, carol.user)...)
	for _, s := range subs {
		if d := recv(t, s); d.Type != "admin.users.changed" {
			t.Fatalf("user %s got %s first", s.user, d.Type)
		}
		if d := recv(t, s); d.Type != m { // exactly one delivery, despite the duplicate
			t.Fatalf("user %s got %s, want the marker", s.user, d.Type)
		}
	}
	if d := recv(t, carol); d.Type != m {
		t.Fatalf("non-recipient got %s", d.Type)
	}
}

func TestFullBufferYieldsResync(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	h, _ := startHub(t, gdb)
	slow, witness := h.Subscribe(uuid.New()), h.Subscribe(uuid.New())
	defer slow.Close()
	defer witness.Close()

	err := gdb.Transaction(func(tx *gorm.DB) error {
		for i := range bufferSize + 10 { // payloads differ: PostgreSQL folds identical ones
			if err := Publish(t.Context(), tx, Event{Type: "attempt.updated", Users: []uuid.UUID{slow.user},
				Data: map[string]any{"n": i}}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m := marker(t, gdb, slow.user, witness.user)
	if d := recv(t, witness); d.Type != m { // the listener was not held up by slow
		t.Fatalf("witness got %s", d.Type)
	}
	resynced := false
	for d := recv(t, slow); d.Type != m; d = recv(t, slow) {
		resynced = resynced || d.Type == Resync
	}
	if !resynced {
		t.Fatal("overflowing subscription got no Resync")
	}
}

func TestListenerReconnectResyncs(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	h, app := startHub(t, gdb)
	s1, s2 := h.Subscribe(uuid.New()), h.Subscribe(uuid.New())
	defer s1.Close()
	defer s2.Close()

	var n int
	if err := gdb.Raw("SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity WHERE application_name = ?", app).
		Scan(&n).Error; err != nil || n != 1 {
		t.Fatalf("terminated %d listeners (%v), want 1", n, err)
	}
	for _, s := range []*Sub{s1, s2} {
		if d := recv(t, s); d.Type != Resync {
			t.Fatalf("got %s, want Resync", d.Type)
		}
	}
	m := marker(t, gdb, s1.user)
	if d := recv(t, s1); d.Type != m {
		t.Fatalf("after reconnect got %s", d.Type)
	}
}

func TestShutdownAndClose(t *testing.T) {
	t.Parallel()
	h := NewHub("", slog.New(slog.DiscardHandler))
	a, b := h.Subscribe(uuid.New()), h.Subscribe(uuid.New())
	b.Close()
	b.Close()
	select {
	case <-b.Done:
	default:
		t.Fatal("Close left Done open")
	}
	h.deliver([]uuid.UUID{b.user}, Delivery{Type: "x.y"}) // closed: nothing delivered, no panic
	if len(b.C) != 0 {
		t.Fatal("closed subscription received a delivery")
	}
	h.Shutdown()
	a.Close() // after Shutdown: no double close
	for _, s := range []*Sub{a, h.Subscribe(uuid.New())} {
		select {
		case <-s.Done:
		default:
			t.Fatal("Done open after Shutdown")
		}
	}
}
