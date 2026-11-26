// Package events publishes live events and fans them out to subscribers.
//
// An event is an invalidation, not state: "this changed; if you show it, refetch it". Its data
// names the changed resources by id only, and its recipient list stays on the server, never on the
// wire. Events travel through PostgreSQL NOTIFY on Channel, so they are delivered only when the
// publishing transaction commits, and reach every api process that shares the database.
//
// The package is a leaf: it imports no service, so every service can publish.
package events

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Channel is the PostgreSQL notification channel every event travels on.
const Channel = "katalog_events"

// Resync is the type of a delivery that means "you may have missed something; catch up".
// The hub sends it after its listener reconnects and to a subscription whose buffer overflowed.
// It is never published and never appears on the wire.
const Resync = "resync"

// maxPayload keeps each notification under PostgreSQL's 8000-byte payload limit.
const maxPayload = 7500

// Event is one invalidation addressed to Users.
type Event struct {
	Type  string         // "review.posted"
	Users []uuid.UUID    // recipients; never sent to browsers
	Data  map[string]any // ids only
}

// payload is the notification body on Channel.
type payload struct {
	Type  string          `json:"type"`
	Users []uuid.UUID     `json:"users"`
	Data  json.RawMessage `json:"data"`
}

// Publish sends e on db, a transaction or the plain pool: inside a transaction it is delivered on
// commit and dropped on rollback. A large recipient list is split across several notifications.
// An event without recipients is a no-op.
func Publish(ctx context.Context, db *gorm.DB, e Event) error {
	bodies, err := payloads(e)
	if err != nil {
		return err
	}
	for _, b := range bodies {
		if err := db.WithContext(ctx).Exec("SELECT pg_notify(?, ?)", Channel, string(b)).Error; err != nil {
			return fmt.Errorf("events: publish %s: %w", e.Type, err)
		}
	}
	return nil
}

// payloads encodes e as notification bodies of at most maxPayload bytes each, de-duplicating the
// recipients and splitting them across bodies.
func payloads(e Event) ([][]byte, error) {
	seen := make(map[uuid.UUID]bool, len(e.Users))
	var users []uuid.UUID
	for _, u := range e.Users {
		if !seen[u] {
			seen[u] = true
			users = append(users, u)
		}
	}
	if len(users) == 0 {
		return nil, nil
	}
	data := []byte("{}")
	if e.Data != nil {
		var err error
		if data, err = json.Marshal(e.Data); err != nil {
			return nil, fmt.Errorf("events: encode %s: %w", e.Type, err)
		}
	}
	base, err := json.Marshal(payload{Type: e.Type, Users: []uuid.UUID{}, Data: data})
	if err != nil {
		return nil, fmt.Errorf("events: encode %s: %w", e.Type, err)
	}
	const perUser = 36 + len(`"",`)
	per := (maxPayload - len(base)) / perUser
	if per < 1 {
		return nil, fmt.Errorf("events: %s: data too large for a notification", e.Type)
	}
	var out [][]byte
	for len(users) > 0 {
		n := min(per, len(users))
		b, err := json.Marshal(payload{Type: e.Type, Users: users[:n], Data: data})
		if err != nil {
			return nil, fmt.Errorf("events: encode %s: %w", e.Type, err)
		}
		out = append(out, b)
		users = users[n:]
	}
	return out, nil
}
