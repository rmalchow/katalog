package notifications

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// View is a notification as the api returns it.
type View struct {
	ID        uuid.UUID `json:"id"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"createdAt"`
	Read      bool      `json:"read"`
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	Link      Link      `json:"link"`
	Links     []Link    `json:"links"`
}

// stored is a notifications row joined with the kata's current path ("" without a kata).
type stored struct {
	ID                         uuid.UUID
	UserID                     uuid.UUID
	Type                       string
	ActorID, KataID, AttemptID *uuid.UUID
	Data                       []byte
	ReadAt                     *time.Time
	CreatedAt                  time.Time
	KataPath                   string
}

// selectStored reads stored rows from notifications n; the kata path is resolved now, so a renamed
// kata links to its new address.
const selectStored = `SELECT n.id, n.user_id, n.type, n.actor_id, n.kata_id, n.attempt_id, n.data, n.read_at,
		n.created_at, COALESCE(COALESCE(ku.handle, 'katalog') || '/' || kr.name, '') AS kata_path
	FROM notifications n
	LEFT JOIN repositories kr ON kr.id = n.kata_id
	LEFT JOIN users ku ON ku.id = kr.owner_id`

// render turns a stored row into its text with its type's Render. A type no longer registered
// renders as its name, so an old row never breaks the list.
func (s stored) render() Rendered {
	t, ok := lookup(s.Type)
	if !ok {
		return Rendered{Title: s.Type}
	}
	data := map[string]any{}
	_ = json.Unmarshal(s.Data, &data) // written by Notify from a map: always an object
	return t.Render(Row{ID: s.ID, Type: s.Type, ActorID: s.ActorID, KataID: s.KataID, AttemptID: s.AttemptID,
		Data: data, KataPath: s.KataPath})
}

func (s stored) view() View {
	r := s.render()
	links := r.Links
	if links == nil {
		links = []Link{}
	}
	return View{ID: s.ID, Type: s.Type, CreatedAt: s.CreatedAt, Read: s.ReadAt != nil,
		Title: r.Title, Text: r.Text, Link: r.Link, Links: links}
}
