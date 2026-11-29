package attempts

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail/mailtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
)

// idle inserts owner's open attempt named name whose last activity is last.
func (f *fixture) idle(t *testing.T, owner *identity.User, name, last string) uuid.UUID {
	t.Helper()
	id := f.attempt(t, owner, f.v1, last, "")
	stamp(t, f, "attempts", id, "updated_at", last)
	stamp(t, f, "repositories", id, "pushed_at", last)
	if err := f.s.DB.Exec(`UPDATE repositories SET name = ? WHERE id = ?`, name, id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

type reminderRow struct {
	UserID         uuid.UUID
	IdempotencyKey string
	Data           []byte
	EmailState     string
}

func (f *fixture) remindAt(t *testing.T, when string) []reminderRow {
	t.Helper()
	f.s.now = func() time.Time { return ts(when) }
	if err := f.s.remind(t.Context()); err != nil {
		t.Fatal(err)
	}
	var rows []reminderRow
	if err := f.s.DB.Raw(`SELECT user_id, idempotency_key, data, email_state FROM notifications
		WHERE type = ? ORDER BY id`, TypeAttemptReminder).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func listed(t *testing.T, r reminderRow) (ids []uuid.UUID, more int) {
	t.Helper()
	var d struct {
		Attempts []reminderItem
		More     int
	}
	if err := json.Unmarshal(r.Data, &d); err != nil {
		t.Fatal(err)
	}
	for _, a := range d.Attempts {
		ids = append(ids, a.ID)
	}
	return ids, d.More
}

func TestReminderDue(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	idleID := f.idle(t, f.bob, "go-worker-pool-1", "2026-11-20T10:00:00Z")
	f.idle(t, f.bob, "go-worker-pool-2", "2026-11-29T10:00:00Z")
	f.idle(t, f.carol, "go-worker-pool-1", "2026-11-27T10:00:00Z") // recent only
	dave := createUser(t, f.s.DB, "dave", identity.RoleUser)
	f.attempt(t, dave, f.v1, "2026-10-01T10:00:00Z", "2026-10-02T10:00:00Z") // passed only
	erin := createUser(t, f.s.DB, "erin", identity.RoleUser)
	f.idle(t, erin, "go-worker-pool-1", "2026-11-01T10:00:00Z")
	f.s.DB.Model(erin).Update("status", identity.StatusDisabled)
	frank := createUser(t, f.s.DB, "frank", identity.RoleUser)
	f.idle(t, frank, "go-worker-pool-1", "2026-11-01T10:00:00Z")
	if err := f.s.DB.Exec(`INSERT INTO notification_preferences (user_id, type, inbox, email) VALUES (?, ?, false, false)`,
		frank.ID, TypeAttemptReminder).Error; err != nil {
		t.Fatal(err)
	}

	rows := f.remindAt(t, "2026-11-30T08:05:00Z")
	if len(rows) != 1 || rows[0].UserID != f.bob.ID || rows[0].IdempotencyKey != "attempt_reminder:2026-W49" {
		t.Fatalf("rows %+v", rows)
	}
	if ids, more := listed(t, rows[0]); len(ids) != 1 || ids[0] != idleID || more != 0 {
		t.Errorf("listed %v, %d more", ids, more)
	}
	// frank (both off) is not picked up again on the next pass.
	_, key := reminderWeek(ts("2026-11-30T08:05:00Z"))
	if due, err := f.s.dueUsers(t.Context(), uuid.Nil, ts("2026-11-23T08:00:00Z"), key); err != nil || len(due) != 0 {
		t.Errorf("due after the pass: %v %v", due, err)
	}
}

func TestReminderConcurrent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	now := time.Now()
	for _, u := range []*identity.User{f.bob, f.carol} {
		f.idle(t, u, "go-worker-pool-1", "2026-11-01T10:00:00Z")
		f.s.DB.Model(u).Updates(map[string]any{"email": u.Handle + "@example.org", "email_verified_at": now})
	}
	f.s.now = func() time.Time { return ts("2026-11-30T08:05:00Z") }
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { errs[i] = f.s.remind(t.Context()) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	rows := f.remindAt(t, "2026-11-30T08:20:00Z")
	if len(rows) != 2 || rows[0].UserID == rows[1].UserID {
		t.Fatalf("one reminder per user: %+v", rows)
	}
	for _, r := range rows {
		if r.EmailState != "pending" {
			t.Errorf("one email each: %+v", r)
		}
	}
}

func TestReminderTime(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ at, monday, key string }{
		{"2026-11-30T08:00:00Z", "2026-11-30T08:00:00Z", "attempt_reminder:2026-W49"},
		{"2026-12-06T23:59:00Z", "2026-11-30T08:00:00Z", "attempt_reminder:2026-W49"},
		{"2026-11-30T07:59:00Z", "2026-11-30T08:00:00Z", "attempt_reminder:2026-W49"},
		{"2026-12-28T09:00:00Z", "2026-12-28T08:00:00Z", "attempt_reminder:2026-W53"},
		{"2027-01-03T12:00:00Z", "2026-12-28T08:00:00Z", "attempt_reminder:2026-W53"},
		{"2027-01-04T08:00:00Z", "2027-01-04T08:00:00Z", "attempt_reminder:2027-W01"},
	} {
		monday, key := reminderWeek(ts(c.at))
		if !monday.Equal(ts(c.monday)) || key != c.key {
			t.Errorf("%s: %s %s", c.at, monday, key)
		}
	}

	f := newFixture(t)
	f.idle(t, f.bob, "go-worker-pool-1", "2026-11-20T10:00:00Z")
	f.idle(t, f.bob, "go-worker-pool-2", "2026-11-24T10:00:00Z") // idle by Wednesday, not by Monday
	for _, at := range []string{"2026-11-29T23:59:00Z", "2026-11-30T07:59:00Z"} {
		if rows := f.remindAt(t, at); len(rows) != 0 {
			t.Fatalf("%s: %+v", at, rows)
		}
	}
	rows := f.remindAt(t, "2026-12-02T10:00:00Z") // first pass after an outage
	if len(rows) != 1 || rows[0].IdempotencyKey != "attempt_reminder:2026-W49" {
		t.Fatalf("rows %+v", rows)
	}
	if ids, _ := listed(t, rows[0]); len(ids) != 1 {
		t.Errorf("Monday's cutoff lists one attempt: %v", ids)
	}
	rows = f.remindAt(t, "2026-12-07T08:05:00Z")
	if len(rows) != 2 || rows[1].IdempotencyKey != "attempt_reminder:2026-W50" {
		t.Fatalf("next week: %+v", rows)
	}
	if ids, _ := listed(t, rows[1]); len(ids) != 2 {
		t.Errorf("next week lists both: %v", ids)
	}
}

func TestReminderContent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.s.DB.Model(f.bob).Updates(map[string]any{"email": "bob@example.org", "email_verified_at": time.Now()})
	var ids []uuid.UUID
	for i := range 13 {
		ids = append(ids, f.idle(t, f.bob, fmt.Sprintf("go-worker-pool-%d", i+1), fmt.Sprintf("2026-11-%02dT10:00:00Z", i+1)))
	}
	rows := f.remindAt(t, "2026-11-30T08:05:00Z")
	if len(rows) != 1 {
		t.Fatalf("rows %+v", rows)
	}
	got, more := listed(t, rows[0])
	if len(got) != 10 || more != 3 || got[0] != ids[12] || got[9] != ids[3] {
		t.Fatalf("listed %v, %d more", got, more)
	}
	var data map[string]any
	_ = json.Unmarshal(rows[0].Data, &data)
	r := renderReminder(notifications.Row{Data: data})
	if r.Title != "You have 13 attempts waiting" || !strings.Contains(r.Text, "3 more") || len(r.Links) != 10 ||
		r.Link.Href != "/attempts?state=open" || r.Links[0].Href != "/attempts/"+ids[12].String() ||
		r.Links[0].Label != "go-worker-pool-13 · "+f.v1.Manifest.Title+" · in progress · 0 of 3 · last active 2026-11-13" {
		t.Errorf("rendered %+v", r)
	}

	if err := instance.EnsureSeeded(t.Context(), f.s.DB, config.InstanceSeed{Name: "Katalog", ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	rec := &mailtest.Recorder{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go notifications.New(f.s.DB, rec, "https://www.katalog.test").Run(ctx) // sends pending emails at once
	var body string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if m, ok := rec.Last("bob@example.org"); ok {
			body = m.Body
			break
		}
	}
	for _, want := range []string{"https://www.katalog.test/attempts?state=open", "https://www.katalog.test/attempts/" + ids[12].String(),
		"https://www.katalog.test/account/notifications"} {
		if !strings.Contains(body, want) {
			t.Errorf("email lacks %s:\n%s", want, body)
		}
	}
}
