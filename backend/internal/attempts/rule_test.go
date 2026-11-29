package attempts

import (
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const (
	zero = "0000000000000000000000000000000000000000"
	oidA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	oidB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func rulePush(kind repos.Kind, updates ...repos.RefUpdate) (repos.Push, *identity.User) {
	u := &identity.User{Handle: "bob", Status: identity.StatusActive}
	u.ID = uuid.New()
	return repos.Push{Repo: &repos.Repository{OwnerID: &u.ID, Kind: kind, Visibility: repos.VisibilitySignedIn},
		User: u, Updates: updates}, u
}

func TestSubmissionTagRule(t *testing.T) {
	t.Parallel()
	s := New(nil, repos.New(nil, repos.Config{}))
	create := func(ref string) repos.RefUpdate { return repos.RefUpdate{Ref: ref, Old: zero, New: oidA} }

	for _, ref := range []string{"refs/tags/submission/1", "refs/tags/submission", "refs/tags/submission/1/x"} {
		p, _ := rulePush(repos.KindAttempt, create(ref))
		got := s.submissionTagRule(t.Context(), p)
		if len(got) != 1 || got[0].Ref != ref || got[0].Reason != "submission tags are set by the server; submit with katalog submit" {
			t.Errorf("%s: got %+v", ref, got)
		}
	}

	pass := []struct {
		kind repos.Kind
		u    repos.RefUpdate
	}{
		{repos.KindKata, create("refs/tags/submission/1")},
		{repos.KindAttempt, create("refs/heads/main")},
		{repos.KindAttempt, create("refs/tags/v1.1.0")},
		{repos.KindAttempt, create("refs/tags/submissions")},
		{repos.KindAttempt, repos.RefUpdate{Ref: "refs/tags/submission/1", Old: oidA, New: oidB}},
		{repos.KindAttempt, repos.RefUpdate{Ref: "refs/tags/submission/1", Old: oidA, New: zero}},
	}
	for _, c := range pass {
		p, _ := rulePush(c.kind, c.u)
		if got := s.submissionTagRule(t.Context(), p); len(got) != 0 {
			t.Errorf("%s %+v: got %+v", c.kind, c.u, got)
		}
	}

	// Through the whole policy, a move gets exactly one line: the protection's.
	p, _ := rulePush(repos.KindAttempt, repos.RefUpdate{Ref: "refs/tags/submission/1", Old: oidA, New: oidB})
	got := s.Repos.Policy.Check(t.Context(), p)
	if len(got) != 1 || got[0].Ref != "refs/tags/submission/1" || got[0].Reason != "protected ref: it cannot be moved or deleted" {
		t.Errorf("move: got %+v", got)
	}
}
