package notifications

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail"
)

const (
	sendBatch     = 20
	sendInterval  = 30 * time.Second
	sendTimeout   = 30 * time.Second
	sweepInterval = time.Hour
	maxAttempts   = 3
)

// Service holds what the endpoints and the email sender need.
type Service struct {
	DB        *gorm.DB
	Mail      mail.Sender
	PublicURL string // "https://www.katalog.acmealias.org": makes links in emails absolute
	log       *slog.Logger
}

// New returns the service; Run starts its email sender.
func New(db *gorm.DB, sender mail.Sender, publicURL string) *Service {
	return &Service{DB: db, Mail: sender, PublicURL: strings.TrimSuffix(publicURL, "/"), log: slog.Default()}
}

// Run sends pending emails and sweeps old notifications until ctx is done: passes back to back while
// batches are full, then waits for Poke or the interval. The work is computed from email_state
// (level-triggered), so a lost poke or a crash only delays an email.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTimer(sendInterval)
	defer t.Stop()
	var swept time.Time
	for {
		if time.Since(swept) >= sweepInterval {
			if err := s.sweep(ctx); err != nil {
				s.log.Warn("notifications retention", "err", err)
			} else {
				swept = time.Now()
			}
		}
		n, err := s.pass(ctx)
		if err != nil && ctx.Err() == nil {
			s.log.Warn("notifications email pass", "err", err)
		}
		if err == nil && n == sendBatch {
			continue
		}
		t.Reset(sendInterval)
		select {
		case <-ctx.Done():
			return
		case <-poke:
		case <-t.C:
		}
	}
}

// sweep deletes notifications older than 180 days.
// ponytail: no index on created_at, a sequential scan once an hour; add one if the table grows large.
func (s *Service) sweep(ctx context.Context) error {
	return s.DB.WithContext(ctx).Exec(`DELETE FROM notifications WHERE created_at < now() - interval '180 days'`).Error
}

// pass claims up to sendBatch due emails and sends them inside the claiming transaction: the row
// locks keep another api process (SKIP LOCKED) off them until each row's new state commits.
func (s *Service) pass(ctx context.Context) (int, error) {
	var n int
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var ids []uuid.UUID
		if err := tx.Raw(`SELECT id FROM notifications
			WHERE email_state = 'pending' AND (email_after IS NULL OR email_after <= now())
			ORDER BY id LIMIT ? FOR UPDATE SKIP LOCKED`, sendBatch).Scan(&ids).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		// A named field with gorm:"embedded": gorm skips an embedded unexported struct, which left
		// every stored field zero.
		var rows []struct {
			Stored   stored `gorm:"embedded"`
			Email    *string
			Verified bool
		}
		if err := tx.Raw(`SELECT s.*, u.email, u.email_verified_at IS NOT NULL AS verified
			FROM (`+selectStored+` WHERE n.id IN ?) s JOIN users u ON u.id = s.user_id
			ORDER BY s.id`, ids).Scan(&rows).Error; err != nil {
			return err
		}
		n = len(rows)
		st, err := instance.Get(ctx, tx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Email == nil || !row.Verified {
				// The address was removed or unverified since Notify: send nothing.
				if err := tx.Exec(`UPDATE notifications SET email_state = 'none' WHERE id = ?`, row.Stored.ID).Error; err != nil {
					return err
				}
				continue
			}
			sctx, cancel := context.WithTimeout(ctx, sendTimeout)
			err := s.Mail.Send(sctx, s.message(*row.Email, st.Name, row.Stored))
			cancel()
			if err == nil {
				err = tx.Exec(`UPDATE notifications SET email_state = 'sent', email_attempts = email_attempts + 1 WHERE id = ?`, row.Stored.ID).Error
			} else {
				s.log.Warn("notification email failed", "notification", row.Stored.ID, "err", err)
				err = tx.Exec(`UPDATE notifications SET email_attempts = email_attempts + 1,
					email_state = CASE WHEN email_attempts + 1 >= ? THEN 'failed' ELSE 'pending' END,
					email_after = now() + CASE WHEN email_attempts = 0 THEN interval '1 minute' ELSE interval '10 minutes' END
					WHERE id = ?`, maxAttempts, row.Stored.ID).Error
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}

// message is the email of notification row for address to on instance name.
func (s *Service) message(to, name string, row stored) mail.Message {
	r := row.render()
	label := row.Type
	if t, ok := lookup(row.Type); ok {
		label = t.Label
	}
	var b strings.Builder
	if r.Text != "" {
		b.WriteString(r.Text + "\n\n")
	}
	for _, l := range append([]Link{r.Link}, r.Links...) {
		if l.Href != "" {
			fmt.Fprintf(&b, "%s: %s\n", l.Label, s.PublicURL+l.Href)
		}
	}
	fmt.Fprintf(&b, "\nYou receive this because email is on for %q.\nChange it: %s/account/notifications\n", label, s.PublicURL)
	return mail.Message{To: to, Subject: "[" + name + "] " + r.Title, Body: b.String()}
}
