package questionnaires

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
)

// TypeQuestionnaireCreated is the inbox notification of a questionnaire an agent created.
const TypeQuestionnaireCreated = "questionnaire_created"

func init() {
	notifications.Register(notifications.Type{
		Name: TypeQuestionnaireCreated, Label: "Questions from your agent",
		Description: "Your AI agent asks you several questions on a Katalog page.",
		Inbox:       true, Email: false, Render: renderQuestionnaire,
	})
}

// notificationKey is the idempotency key of q's notification, for Resolve and DeleteKey.
func notificationKey(id uuid.UUID) string { return "questionnaire:" + id.String() }

// notifyCreated gives the owner the inbox notification of a questionnaire created with a bearer
// token. Actor is nobody: the owner's own credential made the change, and the notification is for
// them all the same.
func notifyCreated(ctx context.Context, tx *gorm.DB, q *Questionnaire) error {
	client := ""
	if q.Client != nil {
		client = *q.Client
	}
	return notifications.Notify(ctx, tx, notifications.N{
		Type: TypeQuestionnaireCreated, Users: []uuid.UUID{q.UserID}, Actor: uuid.Nil,
		Data: map[string]any{"questionnaire": q.ID, "client": client, "questions": len(q.Questions), "title": q.Title},
		Key:  notificationKey(q.ID),
	})
}

// renderQuestionnaire renders from the snapshot: "Claude Code has 4 questions for you", the title in
// quotes and, once ended (Resolve merged "ended"), how it ended.
func renderQuestionnaire(r notifications.Row) notifications.Rendered {
	str := func(k string) string { s, _ := r.Data[k].(string); return s }
	client := str("client")
	n := 0
	if f, ok := r.Data["questions"].(float64); ok {
		n = int(f)
	}
	title := fmt.Sprintf("%s has %d questions for you", client, n)
	if n == 1 {
		title = client + " has a question for you"
	}
	text := `"` + str("title") + `"`
	link := notifications.Link{Label: "Answer", Href: "/q/" + str("questionnaire")}
	if ended := str("ended"); ended != "" {
		switch Status(ended) {
		case StatusSubmitted:
			text += " Answered."
		case StatusDeclined:
			text += " You declined."
		case StatusCancelled:
			text += " Withdrawn by " + client + "."
		case StatusExpired:
			text += " Expired unanswered."
		}
		link.Label = "View"
	}
	return notifications.Rendered{Title: title, Text: text, Link: link}
}
