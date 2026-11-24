package attempts

import (
	"context"
	"strings"

	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const reasonSubmissionTag = "submission tags are set by the server; submit with katalog submit"

// submissionTagRule rejects pushes creating refs/tags/submission or anything under it in attempt
// repos. Moves and deletes are left to the protection of refs/tags/submission/*, so each bad ref
// gets one line.
func (s *Service) submissionTagRule(_ context.Context, push repos.Push) []repos.Rejection {
	if push.Repo.Kind != repos.KindAttempt {
		return nil
	}
	var out []repos.Rejection
	for _, u := range push.Updates {
		if u.Created() && (u.Ref == "refs/tags/submission" || strings.HasPrefix(u.Ref, "refs/tags/submission/")) {
			out = append(out, repos.Rejection{Ref: u.Ref, Reason: reasonSubmissionTag})
		}
	}
	return out
}
