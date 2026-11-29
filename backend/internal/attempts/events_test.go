package attempts

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// subscribe returns subscriptions of users on a running hub, after it listens (Resync consumed).
func (f *fixture) subscribe(t *testing.T, users ...*identity.User) []*events.Sub {
	t.Helper()
	h := events.NewHub(dbtest.URL(t, f.s.DB), slog.New(slog.DiscardHandler))
	var subs []*events.Sub
	for _, u := range users {
		sub := h.Subscribe(u.ID)
		t.Cleanup(sub.Close)
		subs = append(subs, sub)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	for _, sub := range subs {
		if d := recvEvent(t, sub); d.Type != events.Resync {
			t.Fatalf("first delivery %s, want resync", d.Type)
		}
	}
	return subs
}

func recvEvent(t *testing.T, s *events.Sub) events.Delivery {
	t.Helper()
	select {
	case d := <-s.C:
		return d
	case <-time.After(5 * time.Second):
		t.Fatal("no delivery within 5 s")
		return events.Delivery{}
	}
}

// want checks the next delivery of s.
func want(t *testing.T, s *events.Sub, typ string, data map[string]any) {
	t.Helper()
	d := recvEvent(t, s)
	var got map[string]any
	if err := json.Unmarshal(d.Data, &got); err != nil {
		t.Fatal(err)
	}
	if d.Type != typ || len(got) != len(data) {
		t.Fatalf("got %s %s, want %s %v", d.Type, d.Data, typ, data)
	}
	for k, v := range data {
		if got[k] != v {
			t.Fatalf("got %s %s, want %s %v", d.Type, d.Data, typ, data)
		}
	}
}

// wantNothingBefore publishes a marker to s's user and checks the marker is the next delivery, i.e.
// nothing was published to the user before it.
func (f *fixture) wantNothing(t *testing.T, s *events.Sub, u *identity.User) {
	t.Helper()
	if err := events.Publish(t.Context(), f.s.DB, events.Event{Type: "marker", Users: []uuid.UUID{u.ID}}); err != nil {
		t.Fatal(err)
	}
	if d := recvEvent(t, s); d.Type != "marker" {
		t.Fatalf("%s got %s %s, want nothing", u.Handle, d.Type, d.Data)
	}
}

func TestEventsAttemptLifecycle(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	subs := f.subscribe(t, f.bob, f.alice, f.carol)
	bob, alice, carol := subs[0], subs[1], subs[2]
	kata := "alice/go-worker-pool"

	a := f.start(t)
	at := map[string]any{"attempt": a.ID.String(), "kata": kata}
	want(t, bob, "attempt.updated", at)
	want(t, alice, "attempt.updated", at)
	var note string
	f.s.DB.Raw(`SELECT id FROM notifications WHERE attempt_id = ?`, a.ID).Scan(&note)
	want(t, alice, "notification.created", map[string]any{"notification": note})

	// A push to the attempt repository.
	var repo repos.Repository
	f.s.DB.Take(&repo, "id = ?", a.ID)
	f.s.Repos.Policy.Pushed(t.Context(), repos.Push{Repo: &repo, User: f.bob}, func(context.Context) error { return nil })
	want(t, bob, "attempt.updated", at)
	want(t, alice, "attempt.updated", at)

	sub := f.submit(t, a, commit1)
	st := map[string]any{"attempt": a.ID.String(), "submission": sub.ID.String(), "kata": kata}
	want(t, bob, "submission.created", st)
	want(t, alice, "submission.created", st)

	if _, err := f.s.PostReview(t.Context(), f.alice, sub.ID, review("human", "needs_work", true, false, false)); err != nil {
		t.Fatal(err)
	}
	want(t, bob, "review.posted", st)
	want(t, alice, "review.posted", st)

	f.wantNothing(t, carol, f.carol)
}

func TestEventsFailedSubmitPublishesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	subs := f.subscribe(t, f.bob, f.alice)
	f.git.answerRefs(answer{status: 422, code: "not_commit"})
	if _, err := f.s.Submit(t.Context(), f.bob, a.ID, strings.Repeat("9", 40)); err == nil {
		t.Fatal("submit succeeded")
	}
	f.wantNothing(t, subs[0], f.bob)
	f.wantNothing(t, subs[1], f.alice)
}

func TestEventsPlatformKataGoesToAdmins(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	admin := createUser(t, f.s.DB, "root", identity.RoleAdmin)
	r := &repos.Repository{Name: "platform-kata", Kind: repos.KindKata, Visibility: repos.VisibilitySignedIn}
	f.s.DB.Create(r)
	k := &katas.Kata{}
	k.ID = r.ID
	f.s.DB.Create(k)
	addVersion(t, f.s.DB, r, katas.Semver{Major: 1}, strings.Repeat("1", 40), true)
	subs := f.subscribe(t, f.bob, admin, f.alice)

	a, err := f.s.Start(t.Context(), f.bob, "katalog/platform-kata", "")
	if err != nil {
		t.Fatal(err)
	}
	at := map[string]any{"attempt": a.ID.String(), "kata": "katalog/platform-kata"}
	want(t, subs[0], "attempt.updated", at)
	want(t, subs[1], "attempt.updated", at)
	f.wantNothing(t, subs[2], f.alice)
}
