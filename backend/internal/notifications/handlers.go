package notifications

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

type handlers struct{ s *Service }

func bad(w http.ResponseWriter, msg string) {
	httpx.Error(w, http.StatusBadRequest, "bad_request", msg)
}

// unread counts user's unread inbox notifications.
func unread(ctx context.Context, db *gorm.DB, user uuid.UUID) (int, error) {
	var n int
	err := db.WithContext(ctx).Raw(`SELECT count(*) FROM notifications WHERE user_id = ? AND inbox AND read_at IS NULL`, user).
		Row().Scan(&n)
	return n, err
}

// list: GET /api/v1/me/notifications?state=all|unread&after=<id>|offset=<n>&limit=1..100; with offset also total and nextOffset.
func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	q := r.URL.Query()
	where, args := "n.user_id = ? AND n.inbox", []any{u.ID}
	switch q.Get("state") {
	case "", "all":
	case "unread":
		where += " AND n.read_at IS NULL"
	default:
		bad(w, "state must be all or unread")
		return
	}
	offset := -1 // no offset: cursor paging, no total
	if o := q.Get("offset"); o != "" {
		n, err := strconv.Atoi(o)
		if err != nil || n < 0 {
			bad(w, "offset must be 0 or more")
			return
		}
		offset = n
	}
	if a := q.Get("after"); a != "" {
		id, err := uuid.Parse(a)
		if err != nil {
			bad(w, "after must be a notification id")
			return
		}
		if offset >= 0 {
			bad(w, "after and offset exclude each other")
			return
		}
		where += " AND n.id < ?"
		args = append(args, id)
	}
	limit := 50
	if l := q.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > 100 {
			bad(w, "limit must be 1 to 100")
			return
		}
		limit = n
	}
	gdb := h.s.DB.WithContext(r.Context())
	page := map[string]any{}
	if offset >= 0 {
		var total int
		if err := gdb.Raw(`SELECT count(*) FROM notifications n WHERE `+where, args...).Scan(&total).Error; err != nil {
			httpx.Internal(w, err)
			return
		}
		var nextOffset *int
		if offset+limit < total {
			nextOffset = new(offset + limit)
		}
		page["total"], page["nextOffset"] = total, nextOffset
	}
	var rows []stored
	if err := gdb.Raw(selectStored+` WHERE `+where+` ORDER BY n.id DESC LIMIT ? OFFSET ?`, append(args, limit+1, max(offset, 0))...).
		Scan(&rows).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	var next *uuid.UUID
	if len(rows) > limit {
		rows = rows[:limit]
		next = &rows[limit-1].ID
	}
	items := make([]View, len(rows))
	for i, row := range rows {
		items[i] = row.view()
	}
	n, err := unread(r.Context(), h.s.DB, u.ID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	page["items"], page["unread"], page["next"] = items, n, next
	httpx.WriteJSON(w, http.StatusOK, page)
}

// one parses {id} and loads that inbox notification of the requester; false when answered.
func (h handlers) one(w http.ResponseWriter, r *http.Request) (stored, bool) {
	u, _ := identity.UserFrom(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return stored{}, false
	}
	var rows []stored
	if err := h.s.DB.WithContext(r.Context()).Raw(selectStored+` WHERE n.id = ? AND n.user_id = ? AND n.inbox`, id, u.ID).
		Scan(&rows).Error; err != nil {
		httpx.Internal(w, err)
		return stored{}, false
	}
	if len(rows) == 0 {
		httpx.NotFound(w, r)
		return stored{}, false
	}
	return rows[0], true
}

// get: GET /api/v1/me/notifications/{id}.
func (h handlers) get(w http.ResponseWriter, r *http.Request) {
	if row, ok := h.one(w, r); ok {
		httpx.WriteJSON(w, http.StatusOK, row.view())
	}
}

// mark: PATCH /api/v1/me/notifications/{id} {"read": bool} → {"unread": n}.
func (h handlers) mark(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Read *bool `json:"read"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		bad(w, err.Error())
		return
	}
	if req.Read == nil {
		bad(w, "read must be true or false")
		return
	}
	row, ok := h.one(w, r)
	if !ok {
		return
	}
	h.update(w, r, row.UserID, `UPDATE notifications SET read_at = CASE WHEN ? THEN COALESCE(read_at, now()) END
		WHERE id = ?`, []any{*req.Read, row.ID}, map[string]any{"notification": row.ID})
}

// markAll: PATCH /api/v1/me/notifications {"read": true, "until"?: time} → {"unread": n}.
func (h handlers) markAll(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	var req struct {
		Read  *bool      `json:"read"`
		Until *time.Time `json:"until"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		bad(w, err.Error())
		return
	}
	if req.Read == nil || !*req.Read {
		bad(w, "read must be true: only marking all read is supported")
		return
	}
	q, args := `UPDATE notifications SET read_at = now() WHERE user_id = ? AND inbox AND read_at IS NULL`, []any{u.ID}
	if req.Until != nil {
		q += " AND created_at <= ?"
		args = append(args, *req.Until)
	}
	h.update(w, r, u.ID, q, args, map[string]any{"user": u.ID})
}

// update runs q, publishes notification.read with data to user and answers the unread count.
func (h handlers) update(w http.ResponseWriter, r *http.Request, user uuid.UUID, q string, args []any, data map[string]any) {
	var n int
	err := h.s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(q, args...).Error; err != nil {
			return err
		}
		if err := events.Publish(r.Context(), tx, events.Event{Type: "notification.read", Users: []uuid.UUID{user}, Data: data}); err != nil {
			return err
		}
		var err error
		n, err = unread(r.Context(), tx, user)
		return err
	})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"unread": n})
}

type prefView struct {
	Type        string `json:"type"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Channels
	Defaults Channels `json:"defaults"`
}

// preferences answers the effective preferences of user, every registered type.
func (h handlers) preferences(w http.ResponseWriter, r *http.Request, user uuid.UUID) {
	eff, err := effective(r.Context(), h.s.DB, user)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	out := []prefView{}
	for _, t := range registered() {
		out = append(out, prefView{t.Name, t.Label, t.Description, eff[t.Name], Channels{t.Inbox, t.Email}})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"types": out})
}

// getPreferences: GET /api/v1/me/notification-preferences.
func (h handlers) getPreferences(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	h.preferences(w, r, u.ID)
}

// putPreferences: PUT /api/v1/me/notification-preferences {"types":[{type, inbox, email}]}; all or nothing.
func (h handlers) putPreferences(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	var req struct {
		Types []struct {
			Type  string `json:"type"`
			Inbox *bool  `json:"inbox"`
			Email *bool  `json:"email"`
		} `json:"types"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		bad(w, err.Error())
		return
	}
	for _, p := range req.Types {
		if _, ok := lookup(p.Type); !ok {
			bad(w, "unknown notification type "+strconv.Quote(p.Type))
			return
		}
		if p.Inbox == nil || p.Email == nil {
			bad(w, "type "+strconv.Quote(p.Type)+" needs both inbox and email")
			return
		}
	}
	err := h.s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		for _, p := range req.Types {
			if err := tx.Exec(`INSERT INTO notification_preferences (user_id, type, inbox, email) VALUES (?, ?, ?, ?)
				ON CONFLICT (user_id, type) DO UPDATE SET inbox = EXCLUDED.inbox, email = EXCLUDED.email`,
				u.ID, p.Type, *p.Inbox, *p.Email).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	h.preferences(w, r, u.ID)
}
