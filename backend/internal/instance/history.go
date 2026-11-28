package instance

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// Change is one changed field of the instance settings: "name", "legal.imprint", "ai.provider",
// "ai.apiKey" (values "…<last4>" or null, never a key). Old and New are any JSON value.
type Change struct {
	Field string `json:"field"`
	Old   any    `json:"old"`
	New   any    `json:"new"`
}

// Record writes one history entry with changes on tx, the transaction of the change itself. An
// empty list writes nothing (ai-provider design.md Decision 8).
func Record(ctx context.Context, tx *gorm.DB, actorID uuid.UUID, actorHandle string, changes []Change) error {
	if len(changes) == 0 {
		return nil
	}
	body, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	var actor *uuid.UUID
	if actorID != uuid.Nil {
		actor = &actorID
	}
	return tx.WithContext(ctx).Exec(`INSERT INTO instance_settings_history (id, changed_at, actor_id, actor_handle, changes)
		VALUES (?, now(), ?, ?, ?::jsonb)`, id, actor, actorHandle, string(body)).Error
}

type historyBy struct {
	ID     *uuid.UUID `json:"id"` // null when the account was deleted; the handle is then the snapshot
	Handle string     `json:"handle"`
}

type historyEntry struct {
	ID      uuid.UUID       `json:"id"`
	At      time.Time       `json:"at"`
	By      historyBy       `json:"by"`
	Changes json.RawMessage `json:"changes"`
}

// HistoryHandler serves GET /api/v1/admin/instance/history?area=ai|instance&offset=&limit= (mount
// it behind identity.RequireAdmin).
func HistoryHandler(gdb *gorm.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		offset, limit := 0, 20
		if v := q.Get("offset"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				httpx.Error(w, http.StatusBadRequest, "bad_request", "offset must be a non-negative integer")
				return
			}
			offset = n
		}
		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 100 {
				httpx.Error(w, http.StatusBadRequest, "bad_request", "limit must be an integer from 1 to 100")
				return
			}
			limit = n
		}
		const aiField = `EXISTS (SELECT 1 FROM jsonb_array_elements(h.changes) c WHERE c->>'field' LIKE 'ai.%')`
		where := "TRUE"
		switch q.Get("area") {
		case "":
		case "ai":
			where = aiField
		case "instance":
			where = "NOT " + aiField
		default:
			httpx.Error(w, http.StatusBadRequest, "bad_request", "area must be ai or instance")
			return
		}
		ctx := r.Context()
		var total int64
		if err := gdb.WithContext(ctx).Raw(`SELECT count(*) FROM instance_settings_history h WHERE ` + where).Scan(&total).Error; err != nil {
			httpx.Internal(w, err)
			return
		}
		var rows []struct {
			ID          uuid.UUID
			ChangedAt   time.Time
			ActorID     *uuid.UUID
			ActorHandle string
			Handle      *string
			Changes     string
		}
		if err := gdb.WithContext(ctx).Raw(`SELECT h.id, h.changed_at, h.actor_id, h.actor_handle, u.handle, h.changes::text AS changes
			FROM instance_settings_history h LEFT JOIN users u ON u.id = h.actor_id
			WHERE `+where+` ORDER BY h.changed_at DESC, h.id DESC OFFSET ? LIMIT ?`, offset, limit).Scan(&rows).Error; err != nil {
			httpx.Internal(w, err)
			return
		}
		out := make([]historyEntry, 0, len(rows))
		for _, row := range rows {
			by := historyBy{ID: row.ActorID, Handle: row.ActorHandle}
			if row.Handle != nil {
				by.Handle = *row.Handle // the current handle of a renamed account
			}
			out = append(out, historyEntry{ID: row.ID, At: row.ChangedAt.UTC(), By: by, Changes: json.RawMessage(row.Changes)})
		}
		var next *int
		if int64(offset+len(rows)) < total {
			n := offset + len(rows)
			next = &n
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"entries": out, "total": total, "nextOffset": next})
	}
}
