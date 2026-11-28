package events

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Navigate is the event type that steers following tabs (follow-agent design.md Decision 4). Streams
// that do not follow never write it.
const Navigate = "navigate"

// Presence records which following streams are open, so any api process can tell whether a user
// has a tab that follows (follow-agent design.md Decision 2).
type Presence interface {
	Open(ctx context.Context, user, stream uuid.UUID) error
	Touch(ctx context.Context, stream uuid.UUID) error
	Close(ctx context.Context, stream uuid.UUID) error
}

// presenceTTL is how long a following stream counts without a refresh: two heartbeats.
const presenceTTL = 2 * Heartbeat

// housekeeping is the age after which leftover rows are deleted when a following stream opens.
const housekeeping = time.Hour

// DBPresence keeps presence in the follow_streams table.
type DBPresence struct{ DB *gorm.DB }

// Open records stream for user and deletes rows nobody refreshed for an hour.
func (p DBPresence) Open(ctx context.Context, user, stream uuid.UUID) error {
	db := p.DB.WithContext(ctx)
	if err := db.Exec("DELETE FROM follow_streams WHERE seen_at < ?", time.Now().Add(-housekeeping)).Error; err != nil {
		return err
	}
	now := time.Now()
	return db.Exec(`INSERT INTO follow_streams (id, user_id, opened_at, seen_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET seen_at = EXCLUDED.seen_at`, stream, user, now, now).Error
}

// Touch refreshes stream's presence.
func (p DBPresence) Touch(ctx context.Context, stream uuid.UUID) error {
	return p.DB.WithContext(ctx).Exec("UPDATE follow_streams SET seen_at = ? WHERE id = ?", time.Now(), stream).Error
}

// Close removes stream's presence.
func (p DBPresence) Close(ctx context.Context, stream uuid.UUID) error {
	return p.DB.WithContext(ctx).Exec("DELETE FROM follow_streams WHERE id = ?", stream).Error
}

// Following counts user's following streams refreshed within the last two heartbeats, on any process.
func Following(ctx context.Context, db *gorm.DB, user uuid.UUID) (int, error) {
	var n int64
	err := db.WithContext(ctx).Raw("SELECT count(*) FROM follow_streams WHERE user_id = ? AND seen_at > ?",
		user, time.Now().Add(-presenceTTL)).Scan(&n).Error
	return int(n), err
}
