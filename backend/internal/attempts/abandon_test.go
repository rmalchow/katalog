package attempts

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func (f *fixture) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := f.s.DB.Raw(q, args...).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestDeleteAttemptWithoutSubmissions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t) // notifies alice (attempt_started)
	if err := f.s.DB.Exec(`INSERT INTO questionnaires (id, user_id, title, questions, attempt_id, status, expires_at, created_at, updated_at)
		VALUES (?, ?, 'q', '[]', ?, 'open', now() + interval '1 day', now(), now())`, uuid.New(), f.bob.ID, a.ID).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/attempts/" + a.ID.String()

	if code, m := f.do(f.carol, "DELETE", path, ""); code != 403 || errCode(m) != "forbidden" {
		t.Fatalf("other user: %d %v", code, m)
	}
	if code, _ := f.do(f.bob, "DELETE", path, ""); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := f.do(f.bob, "GET", path, ""); code != 404 {
		t.Fatalf("after delete: %d", code)
	}
	if n := f.count(t, `SELECT count(*) FROM repositories WHERE id = ?`, a.ID); n != 0 {
		t.Fatalf("repository row left")
	}
	if n := f.count(t, `SELECT count(*) FROM notifications WHERE attempt_id = ?`, a.ID); n != 0 {
		t.Fatalf("%d notifications left", n)
	}
	if n := f.count(t, `SELECT count(*) FROM questionnaires WHERE attempt_id IS NULL`); n != 1 {
		t.Fatalf("questionnaire link not cleared")
	}
	if _, m := f.do(f.alice, "GET", "/api/v1/katas/alice/go-worker-pool/attempts", ""); m["started"] != 0.0 {
		t.Fatalf("kata counts %v", m)
	}
	if code, _ := f.do(f.bob, "DELETE", path, ""); code != 404 {
		t.Fatalf("again: %d", code)
	}
}

func TestDeleteAttemptWithSubmissionRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	f.submit(t, a, strings.Repeat("a", 40))
	if code, m := f.do(f.bob, "DELETE", "/api/v1/attempts/"+a.ID.String(), ""); code != 409 || errCode(m) != "attempt_submitted" {
		t.Fatalf("delete: %d %v", code, m)
	}
	if n := f.count(t, `SELECT count(*) FROM attempts WHERE id = ?`, a.ID); n != 1 {
		t.Fatal("attempt gone")
	}
}

func TestAbandonAndRestore(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	f.submit(t, a, strings.Repeat("a", 40))
	before := f.reload(t, a.ID).UpdatedAt
	path := "/api/v1/attempts/" + a.ID.String() + "/abandoned"

	if code, _ := f.do(f.carol, "PUT", path, ""); code != 403 {
		t.Fatalf("other user: %d", code)
	}
	code, d := f.do(f.bob, "PUT", path, "")
	if code != 200 || d["abandonedAt"] == nil {
		t.Fatalf("abandon: %d %v", code, d)
	}
	if got := f.reload(t, a.ID).UpdatedAt; !got.Equal(before) {
		t.Fatalf("abandoning moved updated_at %v → %v", before, got)
	}
	ids := func(q string) int {
		_, m := f.do(f.bob, "GET", "/api/v1/attempts"+q, "")
		return len(m["attempts"].([]any))
	}
	if ids("") != 0 || ids("?abandoned=include") != 1 || ids("?abandoned=only") != 1 {
		t.Fatalf("listing: %d %d %d", ids(""), ids("?abandoned=include"), ids("?abandoned=only"))
	}
	if code, m := f.do(f.bob, "GET", "/api/v1/attempts?abandoned=yes", ""); code != 400 || errCode(m) != "bad_request" {
		t.Fatalf("bad value: %d %v", code, m)
	}
	if code, d := f.do(f.bob, "PUT", path, ""); code != 200 || d["abandonedAt"] == nil {
		t.Fatalf("again: %d %v", code, d)
	}
	if _, m := f.do(f.alice, "GET", "/api/v1/katas/alice/go-worker-pool/attempts", ""); m["started"] != 1.0 {
		t.Fatalf("kata counts %v", m)
	}
	code, d = f.do(f.bob, "DELETE", path, "")
	if code != 200 || d["abandonedAt"] != nil {
		t.Fatalf("restore: %d %v", code, d)
	}
	if ids("") != 1 {
		t.Fatal("restored attempt not listed")
	}
}

func TestReminderSkipsAbandoned(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.idle(t, f.bob, "go-worker-pool-1", "2026-11-20T10:00:00Z")
	if err := f.s.DB.Exec(`UPDATE attempts SET abandoned_at = now() WHERE id = ?`, id).Error; err != nil {
		t.Fatal(err)
	}
	if rows := f.remindAt(t, "2026-11-30T08:00:00Z"); len(rows) != 0 {
		t.Fatalf("reminders %v", rows)
	}
}
