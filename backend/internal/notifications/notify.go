package notifications

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
)

// N is one notification for each of Users.
type N struct {
	Type      string      // a registered Type's name
	Users     []uuid.UUID // candidate recipients; Notify drops Actor and users who are not active
	Actor     uuid.UUID   // who caused it; uuid.Nil when nobody did
	KataID    *uuid.UUID  // the kata it concerns (katas.id = repositories.id)
	AttemptID *uuid.UUID  // the attempt it concerns
	Data      map[string]any
	Key       string // idempotency key; "" for none. At most one notification per user and key.
}

// Notify creates n for each recipient on tx, the producer's transaction: per recipient it reads the
// effective preference, skips the recipient when both channels are off, inserts the row (email
// pending only with a verified address) and, when the inbox channel is on, publishes
// notification.created. Everything rolls back with tx. Call Poke after commit.
func Notify(ctx context.Context, tx *gorm.DB, n N) error {
	t, ok := lookup(n.Type)
	if !ok {
		return fmt.Errorf("notifications: type %q not registered", n.Type)
	}
	if len(n.Users) == 0 {
		return nil
	}
	data := n.Data
	if data == nil {
		data = map[string]any{}
	}
	body, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("notifications: data of %s: %w", n.Type, err)
	}
	var key *string
	if n.Key != "" {
		key = &n.Key
	}
	gdb := tx.WithContext(ctx)
	var recipients []struct {
		ID                   uuid.UUID
		Verified             bool
		PrefInbox, PrefEmail *bool
	}
	if err := gdb.Raw(`SELECT u.id, (u.email IS NOT NULL AND u.email_verified_at IS NOT NULL) AS verified,
			p.inbox AS pref_inbox, p.email AS pref_email
		FROM users u LEFT JOIN notification_preferences p ON p.user_id = u.id AND p.type = ?
		WHERE u.id IN ? AND u.id <> ? AND u.status = 'active'`, n.Type, n.Users, n.Actor).
		Scan(&recipients).Error; err != nil {
		return fmt.Errorf("notifications: recipients: %w", err)
	}
	for _, r := range recipients {
		ch := Channels{t.Inbox, t.Email}
		if r.PrefInbox != nil {
			ch = Channels{*r.PrefInbox, *r.PrefEmail}
		}
		if !ch.Inbox && !ch.Email {
			continue
		}
		state := "none"
		if ch.Email && r.Verified {
			state = "pending"
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		res := gdb.Exec(`INSERT INTO notifications (id, user_id, type, actor_id, kata_id, attempt_id, data,
				idempotency_key, inbox, email_state, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, now())
			ON CONFLICT (user_id, idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING`,
			id, r.ID, n.Type, nilIfZero(n.Actor), n.KataID, n.AttemptID, string(body), key, ch.Inbox, state)
		if res.Error != nil {
			return fmt.Errorf("notifications: insert %s: %w", n.Type, res.Error)
		}
		if res.RowsAffected == 0 || !ch.Inbox {
			continue
		}
		if err := events.Publish(ctx, tx, events.Event{Type: "notification.created", Users: []uuid.UUID{r.ID},
			Data: map[string]any{"notification": id}}); err != nil {
			return err
		}
	}
	return nil
}

// Resolve marks user's notification with key read, merges data into its stored snapshot, cancels a
// pending email, and publishes notification.read {"notification": id}. No row (both channels were
// off, or it was deleted) is not an error: there is nothing to do. Everything rolls back with tx.
func Resolve(ctx context.Context, tx *gorm.DB, user uuid.UUID, key string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	body, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("notifications: resolve data: %w", err)
	}
	var ids []uuid.UUID
	if err := tx.WithContext(ctx).Raw(`UPDATE notifications SET read_at = COALESCE(read_at, now()), data = data || ?::jsonb,
			email_state = CASE email_state WHEN 'pending' THEN 'none' ELSE email_state END
		WHERE user_id = ? AND idempotency_key = ? RETURNING id`, string(body), user, key).Scan(&ids).Error; err != nil {
		return fmt.Errorf("notifications: resolve %s: %w", key, err)
	}
	for _, id := range ids {
		if err := events.Publish(ctx, tx, events.Event{Type: "notification.read", Users: []uuid.UUID{user},
			Data: map[string]any{"notification": id}}); err != nil {
			return err
		}
	}
	return nil
}

// DeleteKey deletes user's notification with key, if any. It publishes nothing.
func DeleteKey(ctx context.Context, tx *gorm.DB, user uuid.UUID, key string) error {
	if err := tx.WithContext(ctx).Exec(`DELETE FROM notifications WHERE user_id = ? AND idempotency_key = ?`, user, key).Error; err != nil {
		return fmt.Errorf("notifications: delete %s: %w", key, err)
	}
	return nil
}

// DeleteAttempt deletes every notification about attempt (its attempt_id) when the attempt itself is
// deleted, and publishes notification.read {"user": id} to each user who had an unread one in the
// inbox, so open pages refetch their unread count. Everything rolls back with tx.
func DeleteAttempt(ctx context.Context, tx *gorm.DB, attempt uuid.UUID) error {
	var rows []struct {
		UserID uuid.UUID
		Unread bool
	}
	if err := tx.WithContext(ctx).Raw(`DELETE FROM notifications WHERE attempt_id = ?
		RETURNING user_id, (inbox AND read_at IS NULL) AS unread`, attempt).Scan(&rows).Error; err != nil {
		return fmt.Errorf("notifications: delete for attempt %s: %w", attempt, err)
	}
	seen := map[uuid.UUID]bool{}
	for _, r := range rows {
		if !r.Unread || seen[r.UserID] {
			continue
		}
		seen[r.UserID] = true
		if err := events.Publish(ctx, tx, events.Event{Type: "notification.read", Users: []uuid.UUID{r.UserID},
			Data: map[string]any{"user": r.UserID}}); err != nil {
			return err
		}
	}
	return nil
}

func nilIfZero(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// poke wakes the email sender of this process; capacity 1, so pokes coalesce.
var poke = make(chan struct{}, 1)

// Poke asks the email sender for a pass soon; it never blocks. Producers call it after commit; a
// lost poke only delays the email to the next timer tick.
func Poke() {
	select {
	case poke <- struct{}{}:
	default:
	}
}
