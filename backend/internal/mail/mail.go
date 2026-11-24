// Package mail sends plain-text email over SMTP, or writes it to the log.
package mail

import (
	"context"
	"log/slog"
)

// Message is a plain-text UTF-8 email.
type Message struct{ To, Subject, Body string }

// Sender delivers one message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

type logSender struct{}

// NewLog returns a Sender for instances without SMTP: it writes the message to the log.
func NewLog() Sender { return logSender{} }

func (logSender) Send(ctx context.Context, m Message) error {
	slog.InfoContext(ctx, "mail (no SMTP configured)", "to", m.To, "subject", m.Subject, "body", m.Body)
	return nil
}
