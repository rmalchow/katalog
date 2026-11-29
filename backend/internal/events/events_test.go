package events

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestPayloadsSplitAndDeduplicate(t *testing.T) {
	t.Parallel()
	var users []uuid.UUID
	for range 400 {
		users = append(users, uuid.New())
	}
	in := append(users, users[:50]...) // duplicates
	bodies, err := payloads(Event{Type: "admin.users.changed", Users: in, Data: map[string]any{"user": users[0]}})
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) < 2 {
		t.Fatalf("400 users fit in %d payload(s), want a split", len(bodies))
	}
	got := map[uuid.UUID]int{}
	for _, b := range bodies {
		if len(b) >= maxPayload {
			t.Errorf("payload of %d bytes, want < %d", len(b), maxPayload)
		}
		var p payload
		if err := json.Unmarshal(b, &p); err != nil {
			t.Fatal(err)
		}
		if p.Type != "admin.users.changed" || string(p.Data) != `{"user":"`+users[0].String()+`"}` {
			t.Errorf("payload %s", b)
		}
		for _, u := range p.Users {
			got[u]++
		}
	}
	for _, u := range users {
		if got[u] != 1 {
			t.Errorf("user %s in %d payloads, want 1", u, got[u])
		}
	}
	if len(got) != len(users) {
		t.Errorf("%d distinct users, want %d", len(got), len(users))
	}
}

func TestPayloadsEmpty(t *testing.T) {
	t.Parallel()
	bodies, err := payloads(Event{Type: "x.y"})
	if err != nil || bodies != nil {
		t.Fatalf("payloads = %v, %v; want nothing", bodies, err)
	}
	bodies, _ = payloads(Event{Type: "session.ended", Users: []uuid.UUID{uuid.New()}})
	var p payload
	_ = json.Unmarshal(bodies[0], &p)
	if string(p.Data) != "{}" {
		t.Errorf("nil data encoded as %s, want {}", p.Data)
	}
}
