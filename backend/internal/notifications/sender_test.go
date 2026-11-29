package notifications

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/mail"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail/mailtest"
)

// flaky fails the first fails sends, then records; slow makes each send take a moment.
type flaky struct {
	mailtest.Recorder
	mu    sync.Mutex
	fails int
	slow  bool
}

func (s *flaky) Send(ctx context.Context, m mail.Message) error {
	s.mu.Lock()
	fail := s.fails > 0
	s.fails--
	s.mu.Unlock()
	if s.slow {
		time.Sleep(20 * time.Millisecond)
	}
	if fail {
		return errors.New("smtp: 421 try later")
	}
	return s.Recorder.Send(ctx, m)
}

func (f *fixture) emailState(t *testing.T) (state string, attempts int) {
	t.Helper()
	if err := f.db.Raw(`SELECT email_state, email_attempts FROM notifications WHERE user_id = ? ORDER BY id DESC LIMIT 1`, f.alice.ID).
		Row().Scan(&state, &attempts); err != nil {
		t.Fatal(err)
	}
	return state, attempts
}

// retryIn is how far in the future alice's newest notification's next attempt is, in whole minutes.
func (f *fixture) retryIn(t *testing.T) int {
	t.Helper()
	var m int
	if err := f.db.Raw(`SELECT round(extract(epoch FROM email_after - now()) / 60) FROM notifications WHERE user_id = ? ORDER BY id DESC LIMIT 1`, f.alice.ID).
		Row().Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestEmail(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	rec := &flaky{fails: 1}
	s := New(f.db, rec, "https://www.katalog.acmealias.org/")
	f.setPref(t, f.alice, true, true)
	f.setPref(t, f.bob, true, true)
	f.notify(t, "", f.alice)
	if err := f.db.Transaction(func(tx *gorm.DB) error {
		n := f.n("", f.bob)
		n.Actor = f.alice.ID
		return Notify(t.Context(), tx, n)
	}); err != nil {
		t.Fatal(err)
	}

	// First attempt fails: retried after a minute.
	if _, err := s.pass(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st, n := f.emailState(t); st != "pending" || n != 1 || len(rec.Sent()) != 0 {
		t.Fatalf("after failure: %s %d, %d sent", st, n, len(rec.Sent()))
	}
	if m := f.retryIn(t); m != 1 {
		t.Fatalf("first retry in %d min, want 1", m)
	}
	if n, _ := s.pass(t.Context()); n != 0 {
		t.Fatalf("retried before email_after: %d claimed", n)
	}
	f.db.Exec(`UPDATE notifications SET email_after = now() WHERE user_id = ?`, f.alice.ID)
	if _, err := s.pass(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st, n := f.emailState(t); st != "sent" || n != 2 {
		t.Fatalf("after retry: %s %d", st, n)
	}
	sent := rec.Sent()
	if len(sent) != 1 || sent[0].To != "alice@example.org" {
		t.Fatalf("sent %+v, want one to alice (bob is unverified)", sent)
	}
	m := sent[0]
	for _, want := range []string{"Open the kata: https://www.katalog.acmealias.org/katas/alice/go-worker-pool\n",
		"Change it: https://www.katalog.acmealias.org/account/notifications\n", `email is on for "Test thing"`, "At alice/go-worker-pool."} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, m.Body)
		}
	}
	if m.Subject != "[Katalog] @bob did something" {
		t.Errorf("subject %q", m.Subject)
	}

	// Three failures: failed, never sent.
	rec.fails = 3
	f.notify(t, "", f.alice)
	for i := range 3 {
		f.db.Exec(`UPDATE notifications SET email_after = now() WHERE user_id = ?`, f.alice.ID)
		if _, err := s.pass(t.Context()); err != nil {
			t.Fatal(err)
		}
		if want := []int{1, 10}; i < 2 && f.retryIn(t) != want[i] {
			t.Fatalf("retry %d in %d min, want %d", i+1, f.retryIn(t), want[i])
		}
	}
	if st, n := f.emailState(t); st != "failed" || n != 3 {
		t.Fatalf("after three failures: %s %d", st, n)
	}
}

func TestEmailConcurrentSenders(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.setPref(t, f.alice, false, true)
	for range 30 {
		f.notify(t, "", f.alice)
	}
	rec := &flaky{slow: true}
	var wg sync.WaitGroup
	for range 2 {
		s := New(f.db, rec, "https://www.katalog.test")
		wg.Go(func() {
			for range 30 { // bounded: a sender that never finishes its rows fails instead of hanging
				if n, err := s.pass(t.Context()); err != nil {
					t.Error(err)
					return
				} else if n == 0 {
					return
				}
			}
		})
	}
	wg.Wait()
	if n := len(rec.Sent()); n != 30 {
		t.Fatalf("%d emails for 30 notifications", n)
	}
}

func TestRetention(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.notify(t, "", f.alice)
	f.notify(t, "", f.alice)
	var old string
	if err := f.db.Raw(`UPDATE notifications SET created_at = now() - interval '181 days'
		WHERE id = (SELECT id FROM notifications ORDER BY id LIMIT 1) RETURNING id`).Row().Scan(&old); err != nil {
		t.Fatal(err)
	}
	if err := New(f.db, nil, "").sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, f.alice); n != 1 {
		t.Fatalf("%d rows after the sweep, want 1", n)
	}
	if c := f.call(t, f.alice, "GET", "/api/v1/me/notifications/"+old, "", nil); c != 404 {
		t.Fatalf("GET of the swept notification: %d, want 404", c)
	}
}
