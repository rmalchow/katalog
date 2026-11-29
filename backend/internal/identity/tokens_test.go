package identity

import (
	"errors"
	"testing"
	"time"
)

func issue(t *testing.T, s *Service, u *User, purpose string, ttl time.Duration) string {
	t.Helper()
	tok, issued, err := issueToken(t.Context(), s.DB, u, purpose, ttl)
	if err != nil || !issued {
		t.Fatalf("issueToken: issued %v err %v", issued, err)
	}
	return tok
}

// backdate makes the user's tokens look issued 2 minutes ago, past the throttle.
func backdate(s *Service, u *User) {
	s.DB.Exec("UPDATE email_tokens SET created_at = created_at - interval '2 minutes' WHERE user_id = ?", u.ID)
}

func TestTokenIssueConsume(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com")
	tok := issue(t, s, u, PurposeVerifyEmail, time.Hour)
	if len(tok) != 43 {
		t.Fatalf("token %q", tok)
	}
	if _, err := consumeToken(t.Context(), s.DB, PurposeResetPassword, tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("wrong purpose: %v", err)
	}
	got, err := consumeToken(t.Context(), s.DB, PurposeVerifyEmail, tok)
	if err != nil || got.ID != u.ID {
		t.Fatalf("consume: %v %v", got, err)
	}
	if _, err := consumeToken(t.Context(), s.DB, PurposeVerifyEmail, tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("second consume: %v", err)
	}
}

func TestTokenExpired(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com")
	tok := issue(t, s, u, PurposeResetPassword, -time.Second)
	if _, err := consumeToken(t.Context(), s.DB, PurposeResetPassword, tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired: %v", err)
	}
}

func TestTokenNewerVoidsOlderAndThrottle(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com")
	old := issue(t, s, u, PurposeVerifyEmail, time.Hour)

	if tok, issued, err := issueToken(t.Context(), s.DB, u, PurposeVerifyEmail, time.Hour); err != nil || issued || tok != "" {
		t.Fatalf("within 60 s: issued %v err %v", issued, err)
	}
	// Another purpose is not throttled.
	issue(t, s, u, PurposeResetPassword, time.Hour)

	backdate(s, u)
	newer := issue(t, s, u, PurposeVerifyEmail, time.Hour)
	if _, err := consumeToken(t.Context(), s.DB, PurposeVerifyEmail, old); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("older token still valid: %v", err)
	}
	if _, err := consumeToken(t.Context(), s.DB, PurposeVerifyEmail, newer); err != nil {
		t.Fatalf("newer token: %v", err)
	}
}

func TestTokenEmailMismatch(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com")
	tok := issue(t, s, u, PurposeVerifyEmail, time.Hour)
	s.DB.Model(u).Update("email", "b@example.com")
	if _, err := consumeToken(t.Context(), s.DB, PurposeVerifyEmail, tok); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("email mismatch: %v", err)
	}
}
