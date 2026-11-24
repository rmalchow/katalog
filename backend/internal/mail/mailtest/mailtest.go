// Package mailtest provides an in-memory mail.Sender for tests.
package mailtest

import (
	"context"
	"sync"

	"gitlab.rand0m.me/share/katalog/backend/internal/mail"
)

// Recorder keeps sent messages in memory.
type Recorder struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (r *Recorder) Send(_ context.Context, m mail.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, m)
	return nil
}

// Sent returns a copy of all messages in send order.
func (r *Recorder) Sent() []mail.Message {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]mail.Message(nil), r.sent...)
}

// Last returns the most recent message to the address.
func (r *Recorder) Last(to string) (mail.Message, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.sent) - 1; i >= 0; i-- {
		if r.sent[i].To == to {
			return r.sent[i], true
		}
	}
	return mail.Message{}, false
}
