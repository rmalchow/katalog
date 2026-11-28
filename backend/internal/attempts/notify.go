package attempts

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// TypeAttemptStarted tells a kata's writers that someone else started an attempt at it.
const TypeAttemptStarted = "attempt_started"

func init() {
	notifications.Register(notifications.Type{
		Name: TypeAttemptStarted, Label: "Attempt started at your kata",
		Description: "Someone else starts an attempt at a kata you may write.",
		Inbox:       true, Email: false,
		Render: func(r notifications.Row) notifications.Rendered {
			href := ""
			if r.AttemptID != nil {
				href = "/attempts/" + r.AttemptID.String()
			}
			return notifications.Rendered{
				Title: fmt.Sprintf("@%v started an attempt at %v", r.Data["actor"], r.Data["kataTitle"]),
				Text:  fmt.Sprintf("Version %v. You can follow the attempt and review its submissions.", r.Data["version"]),
				Link:  notifications.Link{Label: "Open the attempt", Href: href},
			}
		},
	})
}

// notifyStarted notifies the writers of kataRepo, on tx, that actor started attempt a at version v;
// Notify drops the actor, so an author's own attempt notifies nobody.
func notifyStarted(ctx context.Context, tx *gorm.DB, actor *identity.User, kataRepo *repos.Repository, v *katas.KataVersion, a *Attempt) error {
	writers, err := katas.Writers(ctx, tx, kataRepo)
	if err != nil {
		return err
	}
	return notifications.Notify(ctx, tx, notifications.N{
		Type: TypeAttemptStarted, Users: writers, Actor: actor.ID,
		KataID: &kataRepo.ID, AttemptID: &a.ID,
		Data: map[string]any{"actor": actor.Handle, "kataTitle": v.Manifest.Title, "version": v.Semver().String()},
	})
}
