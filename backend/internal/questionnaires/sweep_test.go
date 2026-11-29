package questionnaires

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Expired unseen: two processes sweeping at once record the expiry once, announce it once and
// resolve the notification once.
func TestSweepExpires(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.s.hub = startHub(t, f.db)
	id := f.create(t, f.bob, claudeCode, `"attempt":"`+f.bobAttempt.String()+`"`)
	keep := f.create(t, f.bob, claudeCode, "")
	sub := f.s.hub.Subscribe(f.bob.ID)
	defer sub.Close()
	f.drain(t, map[*events.Sub]uuid.UUID{sub: f.bob.ID}) // whatever the creations still deliver
	f.pastExpiry(t, id)

	other := New(f.db, nil, repos.New(f.db, repos.Config{}), publicURL)
	var wg sync.WaitGroup
	for _, s := range []*Service{f.s, other} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.sweep(t.Context()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	var types []string
	for _, d := range f.drain(t, map[*events.Sub]uuid.UUID{sub: f.bob.ID})[sub] {
		types = append(types, d.Type)
		if d.Type == "questionnaire.expired" && (d.Data["questionnaire"] != id || d.Data["attempt"] != f.bobAttempt.String()) {
			t.Errorf("data %v", d.Data)
		}
	}
	if strings.Join(types, " ") != "questionnaire.expired notification.read" {
		t.Fatalf("events %v", types)
	}
	if r := f.call(t, f.bob, claudeCode, "GET", base+"/"+id, ""); r.str("status") != "expired" {
		t.Fatalf("status %s", r.Raw)
	}
	if n := f.notification(t, f.bob, id); !n.Read || !strings.HasSuffix(n.Text, "Expired unanswered.") {
		t.Fatalf("notification %+v", n)
	}
	if r := f.call(t, f.bob, claudeCode, "GET", base+"/"+keep, ""); r.str("status") != "open" {
		t.Fatalf("unexpired %s", r.Raw)
	}
}

func TestSweepRetention(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ids := map[string]string{}
	for _, st := range []string{"declined", "cancelled", "expired", "submitted", "recent"} {
		id := f.create(t, f.bob, claudeCode, "")
		f.answer(t, f.bob, id, "notes", `"n"`)
		ids[st] = id
		switch st {
		case "recent":
			f.exec(t, `UPDATE questionnaires SET status = 'declined', ended_at = now() - interval '29 days' WHERE id = ?`, id)
		case "submitted":
			f.exec(t, `UPDATE questionnaires SET status = 'submitted', ended_at = now() - interval '1 year' WHERE id = ?`, id)
		default:
			f.exec(t, `UPDATE questionnaires SET status = ?, ended_at = now() - interval '31 days' WHERE id = ?`, st, id)
		}
	}
	if err := f.s.sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	for st, id := range ids {
		gone := st == "declined" || st == "cancelled" || st == "expired"
		r := f.call(t, f.bob, nil, "GET", base+"/"+id, "")
		if (r.Code == 404) != gone {
			t.Errorf("%s: %d", st, r.Code)
		}
		if n := f.notification(t, f.bob, id); n.Exists == gone {
			t.Errorf("%s: notification exists %v", st, n.Exists)
		}
	}
	var answers int
	if err := f.db.Raw(`SELECT count(*) FROM questionnaire_answers WHERE questionnaire_id = ?`, ids["declined"]).Scan(&answers).Error; err != nil || answers != 0 {
		t.Fatalf("answers left %d %v", answers, err)
	}
	// Old submitted questionnaire: still listed.
	r := f.call(t, f.bob, nil, "GET", base+"?status=submitted", "")
	if items, _ := r.Body["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != ids["submitted"] {
		t.Fatalf("submitted list %s", r.Raw)
	}
}

// RunSweep sweeps at once and stops with its context.
func TestRunSweep(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.create(t, f.bob, nil, "")
	f.pastExpiry(t, id)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { f.s.RunSweep(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var st string
		if err := f.db.Raw(`SELECT status FROM questionnaires WHERE id = ?`, id).Scan(&st).Error; err != nil {
			t.Fatal(err)
		}
		if st == "expired" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not swept")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
}
