package attempts

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
)

// TypeAttemptReminder is the weekly summary of a learner's idle open attempts.
const TypeAttemptReminder = "attempt_reminder"

const (
	reminderEvery = 15 * time.Minute
	reminderBatch = 500
	reminderList  = 10                 // attempts listed; the rest are counted
	reminderIdle  = 7 * 24 * time.Hour // idle as of the week's Monday 08:00 UTC
	reminderHour  = 8                  // Monday 08:00 UTC
)

func init() {
	notifications.Register(notifications.Type{
		Name: TypeAttemptReminder, Label: "Weekly reminder of idle attempts",
		Description: "On Mondays, your open attempts without activity for 7 days or more.",
		Inbox:       true, Email: true,
		Render: renderReminder,
	})
}

// reminderItem is one listed attempt in the data snapshot.
type reminderItem struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Title        string    `json:"title"`
	Status       string    `json:"status"`
	Met          int       `json:"met"`
	Total        int       `json:"total"`
	LastActivity time.Time `json:"lastActivity"`
}

func renderReminder(r notifications.Row) notifications.Rendered {
	// The snapshot went through JSON; decode it back into its struct.
	var d struct {
		Attempts []reminderItem `json:"attempts"`
		More     int            `json:"more"`
	}
	if b, err := json.Marshal(r.Data); err == nil {
		_ = json.Unmarshal(b, &d)
	}
	n := len(d.Attempts) + d.More
	title := fmt.Sprintf("You have %d attempts waiting", n)
	if n == 1 {
		title = "You have 1 attempt waiting"
	}
	text := "No activity for 7 days or more:"
	if d.More > 0 {
		text = fmt.Sprintf("No activity for 7 days or more; the %d most recent are listed, and %d more.", len(d.Attempts), d.More)
	}
	links := make([]notifications.Link, 0, len(d.Attempts))
	for _, a := range d.Attempts {
		links = append(links, notifications.Link{Href: "/attempts/" + a.ID.String(),
			Label: fmt.Sprintf("%s · %s · %s · %d of %d · last active %s", a.Name, a.Title,
				strings.ReplaceAll(a.Status, "_", " "), a.Met, a.Total, a.LastActivity.UTC().Format(time.DateOnly))})
	}
	// ponytail: the open-attempts link is the primary Link (the inbox's main action, first in the
	// email), not the last of Links as design Decision 5 sketches.
	return notifications.Rendered{Title: title, Text: text, Links: links,
		Link: notifications.Link{Label: "Your open attempts", Href: "/attempts?state=open"}}
}

// reminderWeek is Monday 08:00 UTC of t's ISO week and the week's idempotency key.
func reminderWeek(t time.Time) (time.Time, string) {
	t = t.UTC()
	y, m, d := t.Date()
	monday := time.Date(y, m, d-(int(t.Weekday())+6)%7, reminderHour, 0, 0, 0, time.UTC)
	iy, iw := t.ISOWeek()
	return monday, fmt.Sprintf("%s:%d-W%02d", TypeAttemptReminder, iy, iw)
}

// RunReminders creates the week's attempt reminders every reminderEvery until ctx is done. Each pass
// computes who is due from the tables (level-triggered); the per-user key makes concurrent passes of
// several api processes harmless.
func (s *Service) RunReminders(ctx context.Context) {
	t := time.NewTimer(0)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := s.remind(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("attempt reminders", "err", err)
		}
		t.Reset(reminderEvery)
	}
}

// remind is one pass: from the current week's Monday 08:00 UTC on, a reminder for every due user who
// has none for the week yet.
func (s *Service) remind(ctx context.Context) error {
	now := s.now()
	start, key := reminderWeek(now)
	if now.Before(start) {
		return nil
	}
	cutoff := start.Add(-reminderIdle)
	created := false
	defer func() {
		if created {
			notifications.Poke()
		}
	}()
	after := uuid.Nil // keyset paging, so a user Notify skips cannot make a batch repeat forever
	for {
		users, err := s.dueUsers(ctx, after, cutoff, key)
		if err != nil {
			return err
		}
		for _, u := range users {
			if err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return remindUser(ctx, tx, u, cutoff, key) }); err != nil {
				return err
			}
			created = true
		}
		if len(users) < reminderBatch {
			return nil
		}
		after = users[len(users)-1]
	}
}

// dueUsers is the next batch of users after `after` with an open, not abandoned attempt idle since cutoff and no
// reminder with key yet, leaving out those who turned both channels of the type off.
func (s *Service) dueUsers(ctx context.Context, after uuid.UUID, cutoff time.Time, key string) ([]uuid.UUID, error) {
	var users []uuid.UUID
	err := s.DB.WithContext(ctx).Raw(`SELECT ar.owner_id
		FROM attempts a JOIN repositories ar ON ar.id = a.id JOIN users u ON u.id = ar.owner_id
		WHERE a.status <> ? AND a.abandoned_at IS NULL AND u.status = 'active' AND ar.owner_id > ?
		  AND GREATEST(a.updated_at, ar.pushed_at) <= ?
		  AND NOT EXISTS (SELECT 1 FROM notifications n WHERE n.user_id = ar.owner_id AND n.idempotency_key = ?)
		  AND NOT EXISTS (SELECT 1 FROM notification_preferences p
		                  WHERE p.user_id = ar.owner_id AND p.type = ? AND NOT p.inbox AND NOT p.email)
		GROUP BY ar.owner_id ORDER BY ar.owner_id LIMIT ?`,
		StatusPassed, after, cutoff, key, TypeAttemptReminder, reminderBatch).Scan(&users).Error
	return users, err
}

// remindUser notifies user of their open, not abandoned attempts idle since cutoff, most recent activity first.
func remindUser(ctx context.Context, tx *gorm.DB, user uuid.UUID, cutoff time.Time, key string) error {
	var rows []struct {
		ID           uuid.UUID
		Name, Status string
		Met          int
		Manifest     []byte
		LastActivity time.Time
	}
	if err := tx.WithContext(ctx).Raw(`SELECT a.id, ar.name, a.status, a.objectives_met AS met, v.manifest,
			GREATEST(a.updated_at, ar.pushed_at) AS last_activity
		FROM attempts a JOIN repositories ar ON ar.id = a.id JOIN kata_versions v ON v.id = a.kata_version_id
		WHERE ar.owner_id = ? AND a.status <> ? AND a.abandoned_at IS NULL AND GREATEST(a.updated_at, ar.pushed_at) <= ?
		ORDER BY last_activity DESC, a.id DESC`, user, StatusPassed, cutoff).Scan(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 { // active again since the pass's query
		return nil
	}
	items := []reminderItem{}
	for _, r := range rows[:min(len(rows), reminderList)] {
		var m struct {
			Title      string            `json:"title"`
			Objectives []json.RawMessage `json:"objectives"`
		}
		if err := json.Unmarshal(r.Manifest, &m); err != nil {
			return err
		}
		items = append(items, reminderItem{ID: r.ID, Name: r.Name, Title: m.Title, Status: r.Status,
			Met: r.Met, Total: len(m.Objectives), LastActivity: r.LastActivity})
	}
	return notifications.Notify(ctx, tx, notifications.N{Type: TypeAttemptReminder, Users: []uuid.UUID{user},
		Key: key, Data: map[string]any{"attempts": items, "more": len(rows) - len(items)}})
}
