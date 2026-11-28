package katas

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// StarState is the answer of PUT and DELETE …/star: the kata's stars and whether the requester starred it.
type StarState struct {
	Stars   int  `json:"stars"`
	Starred bool `json:"starred"`
}

// Star records userID's star on kataID once (design Decision 2): the counter moves only when a row was
// inserted, in the same transaction. changed reports that insert, so a caller can act on a new star only.
func (s *Service) Star(ctx context.Context, userID, kataID uuid.UUID) (st StarState, changed bool, err error) {
	return s.setStar(ctx, userID, kataID, true)
}

// Unstar removes userID's star on kataID, if any; changed reports that a row was deleted.
func (s *Service) Unstar(ctx context.Context, userID, kataID uuid.UUID) (st StarState, changed bool, err error) {
	return s.setStar(ctx, userID, kataID, false)
}

func (s *Service) setStar(ctx context.Context, userID, kataID uuid.UUID, on bool) (st StarState, changed bool, err error) {
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, delta := `INSERT INTO kata_stars (user_id, kata_id, created_at) VALUES (?, ?, now()) ON CONFLICT DO NOTHING`, 1
		if !on {
			q, delta = `DELETE FROM kata_stars WHERE user_id = ? AND kata_id = ?`, -1
		}
		res := tx.Exec(q, userID, kataID)
		if res.Error != nil {
			return res.Error
		}
		changed = res.RowsAffected == 1
		if changed {
			if err := tx.Exec(`UPDATE katas SET star_count = star_count + ? WHERE id = ?`, delta, kataID).Error; err != nil {
				return err
			}
			if on {
				if err := notifyStarred(ctx, tx, userID, kataID); err != nil {
					return err
				}
			}
		}
		return tx.Raw(`SELECT star_count FROM katas WHERE id = ?`, kataID).Row().Scan(&st.Stars)
	})
	st.Starred = on
	if changed && on && err == nil {
		notifications.Poke()
	}
	return st, changed, err
}

// TypeKataStarred tells a kata's writers that someone starred it.
const TypeKataStarred = "kata_starred"

func init() {
	notifications.Register(notifications.Type{
		Name: TypeKataStarred, Label: "Your kata was starred",
		Description: "Someone else stars a kata you may write.",
		Inbox:       true, Email: false,
		Render: func(r notifications.Row) notifications.Rendered {
			return notifications.Rendered{
				Title: fmt.Sprintf("@%v starred %v", r.Data["actor"], r.Data["kataTitle"]),
				Text:  "Stars help others find your kata in the catalogue.",
				Link:  notifications.Link{Label: "Open the kata", Href: "/katas/" + r.KataPath},
			}
		},
	})
}

// notifyStarred notifies the writers of kataID, on tx, of userID's new star; the key makes a star
// after an unstar notify nobody again.
func notifyStarred(ctx context.Context, tx *gorm.DB, userID, kataID uuid.UUID) error {
	var repo repos.Repository
	if err := tx.Take(&repo, "id = ?", kataID).Error; err != nil {
		return err
	}
	writers, err := Writers(ctx, tx, &repo)
	if err != nil {
		return err
	}
	var d struct{ Actor, Title string }
	if err := tx.Raw(`SELECT u.handle AS actor, COALESCE(v.manifest->>'title', ?) AS title
		FROM users u LEFT JOIN katas k ON k.id = ? LEFT JOIN kata_versions v ON v.id = k.latest_version_id
		WHERE u.id = ?`, repo.Name, kataID, userID).Scan(&d).Error; err != nil {
		return err
	}
	return notifications.Notify(ctx, tx, notifications.N{
		Type: TypeKataStarred, Users: writers, Actor: userID, KataID: &kataID,
		Data: map[string]any{"actor": d.Actor, "kataTitle": d.Title},
		Key:  fmt.Sprintf("%s:%s:%s", TypeKataStarred, kataID, userID),
	})
}

// starred reports whether userID starred kataID.
func (s *Service) starred(ctx context.Context, userID, kataID uuid.UUID) (bool, error) {
	var ok bool
	err := s.DB.WithContext(ctx).Raw(`SELECT EXISTS (SELECT 1 FROM kata_stars WHERE user_id = ? AND kata_id = ?)`,
		userID, kataID).Row().Scan(&ok)
	return ok, err
}

// PutStar: PUT /api/v1/katas/{owner}/{name}/star (behind RequireUser), idempotent.
func (h *Handlers) PutStar(w http.ResponseWriter, r *http.Request) { h.star(w, r, h.S.Star) }

// DeleteStar: DELETE /api/v1/katas/{owner}/{name}/star (behind RequireUser), idempotent.
func (h *Handlers) DeleteStar(w http.ResponseWriter, r *http.Request) { h.star(w, r, h.S.Unstar) }

func (h *Handlers) star(w http.ResponseWriter, r *http.Request, set func(context.Context, uuid.UUID, uuid.UUID) (StarState, bool, error)) {
	repo, _, u, ok := h.find(w, r)
	if !ok {
		return
	}
	st, _, err := set(r.Context(), u.ID, repo.ID)
	if fail(w, err) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}
