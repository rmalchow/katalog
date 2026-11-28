// Package notifications stores per-user notifications, delivers them to the inbox and by email, and
// keeps each user's preferences per type and channel.
//
// A producer registers its Type at init and calls Notify inside the transaction of the change that
// causes the notification, then Poke after commit. The package imports no producer: it resolves kata
// paths with its own SQL, so attempts and katas can import it.
package notifications

import (
	"context"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Link is a labelled path of the web app ("/attempts/0193d1…"); email makes it absolute.
type Link struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

// Row is what a Type's Render gets: the stored notification plus what was resolved at read time.
type Row struct {
	ID                         uuid.UUID
	Type                       string
	ActorID, KataID, AttemptID *uuid.UUID
	Data                       map[string]any // the snapshot the producer stored
	KataPath                   string         // "<owner>/<name>" of KataID now (follows renames); "" without a kata
}

// Rendered is a notification ready to show: plain text, never Markdown or HTML.
type Rendered struct {
	Title, Text string
	Link        Link   // the page the notification concerns
	Links       []Link // further links, may be nil
}

// Type is one kind of notification with its default per channel.
type Type struct {
	Name        string // "attempt_started"
	Label       string // "Attempt started at your kata"
	Description string
	Inbox       bool // default of the inbox channel
	Email       bool // default of the email channel
	Render      func(Row) Rendered
}

var (
	regMu  sync.RWMutex
	types  []Type // registration order: the order of GET …/notification-preferences
	byName = map[string]int{}
)

// Register adds t; call it from the producer's init. A duplicate or incomplete type panics.
func Register(t Type) {
	regMu.Lock()
	defer regMu.Unlock()
	if t.Name == "" || t.Render == nil {
		panic("notifications: Register needs Name and Render")
	}
	if _, dup := byName[t.Name]; dup {
		panic("notifications: type " + t.Name + " registered twice")
	}
	byName[t.Name] = len(types)
	types = append(types, t)
}

// lookup returns the registered type name.
func lookup(name string) (Type, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	i, ok := byName[name]
	if !ok {
		return Type{}, false
	}
	return types[i], true
}

// registered returns all types in registration order.
func registered() []Type {
	regMu.RLock()
	defer regMu.RUnlock()
	return append([]Type(nil), types...)
}

// Channels is a preference: which channels are on.
type Channels struct {
	Inbox bool `json:"inbox"`
	Email bool `json:"email"`
}

// effective returns user's preference for every registered type: the stored row, else the defaults.
func effective(ctx context.Context, db *gorm.DB, user uuid.UUID) (map[string]Channels, error) {
	var rows []struct {
		Type         string
		Inbox, Email bool
	}
	if err := db.WithContext(ctx).Raw(`SELECT type, inbox, email FROM notification_preferences WHERE user_id = ?`, user).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("notifications: preferences: %w", err)
	}
	out := map[string]Channels{}
	for _, t := range registered() {
		out[t.Name] = Channels{t.Inbox, t.Email}
	}
	for _, r := range rows {
		if _, ok := out[r.Type]; ok {
			out[r.Type] = Channels{r.Inbox, r.Email}
		}
	}
	return out, nil
}
