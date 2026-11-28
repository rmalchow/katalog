package questionnaires

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

const (
	maxWait         = 110 // seconds; under the common 120 s proxy idle timeouts
	maxWaitsPerUser = 16  // waiting requests per user per api process
)

// expiryRecheck is how soon a wait re-checks when its expiry timer fired but the database clock
// has not yet passed expires_at.
const expiryRecheck = 200 * time.Millisecond

// acquireWait takes one of user's waiting slots in this process; false when all are taken.
func (s *Service) acquireWait(user uuid.UUID) bool {
	s.waitMu.Lock()
	defer s.waitMu.Unlock()
	if s.waits[user] >= maxWaitsPerUser {
		return false
	}
	s.waits[user]++
	return true
}

func (s *Service) releaseWait(user uuid.UUID) {
	s.waitMu.Lock()
	defer s.waitMu.Unlock()
	if s.waits[user]--; s.waits[user] <= 0 {
		delete(s.waits, user)
	}
}

// relevant reports whether a delivery may have changed questionnaire id: an event naming it, or a
// Resync (something may have been missed).
func relevant(d events.Delivery, id uuid.UUID) bool {
	if d.Type == events.Resync {
		return true
	}
	var data struct {
		Questionnaire uuid.UUID `json:"questionnaire"`
	}
	return json.Unmarshal(d.Data, &data) == nil && data.Questionnaire == id
}

// result: GET /api/v1/questionnaires/{id}/result?wait=0..110. It subscribes to the owner's events
// before reading, so a submit between the read and the wait is not missed, and answers as soon as
// the questionnaire is final, when its expiry passes (expiring it itself), when wait seconds pass,
// or at once when the hub shuts down. A client that goes away ends it without an answer.
func (h handlers) result(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	wait := 0
	if v := r.URL.Query().Get("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > maxWait {
			bad(w, "wait must be 0 to 110 seconds")
			return
		}
		wait = n
	}
	u := user(r)
	ctx := r.Context()
	if wait == 0 || h.s.hub == nil {
		l, err := h.s.Get(ctx, u, id)
		if err != nil {
			fail(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, resultView(l))
		return
	}
	if !h.s.acquireWait(u.ID) {
		fail(w, errTooManyWaits)
		return
	}
	defer h.s.releaseWait(u.ID)
	sub := h.s.hub.Subscribe(u.ID)
	defer sub.Close()

	l, err := h.s.Get(ctx, u, id)
	if err != nil {
		if ctx.Err() == nil { // a client that went away gets nothing
			fail(w, err)
		}
		return
	}
	deadline := time.NewTimer(time.Duration(wait) * time.Second)
	defer deadline.Stop()
	expiry := time.NewTimer(max(time.Until(l.ExpiresAt), 0))
	defer expiry.Stop()
	for !l.Status.Final() {
		select {
		case d := <-sub.C:
			if !relevant(d, id) {
				continue
			}
		case <-expiry.C:
			expiry.Reset(expiryRecheck) // Get expires it; if the database clock lags, look again soon
		case <-sub.Done:
			// Draining: answer what is there and do not hold up the shutdown.
			if l, err = h.s.Get(ctx, u, id); err != nil {
				fail(w, err)
				return
			}
			httpx.WriteJSON(w, http.StatusOK, resultView(l))
			return
		case <-deadline.C:
			if l, err = h.s.Get(ctx, u, id); err != nil {
				fail(w, err)
				return
			}
			httpx.WriteJSON(w, http.StatusOK, resultView(l))
			return
		case <-ctx.Done():
			return // the client gave up
		}
		if l, err = h.s.Get(ctx, u, id); err != nil {
			if ctx.Err() == nil {
				fail(w, err)
			}
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, resultView(l))
}
