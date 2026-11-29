package attempts

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

// quizReadTimeout bounds the git reads of the attempt detail's quizzes: they must not hold up the page.
const quizReadTimeout = 3 * time.Second

// QuizStatus is one kata quiz of the attempted version with the state of its answer file at the tip
// of the attempt's main (questionnaires-in-git Decision 11).
type QuizStatus struct {
	ID          string                     `json:"id"`
	Title       string                     `json:"title"`
	When        manifest.When              `json:"when"`
	Path        string                     `json:"path"`
	State       manifest.AnswerState       `json:"state"`
	SubmittedAt *time.Time                 `json:"submittedAt"`
	Answers     map[string]json.RawMessage `json:"answers"`
	Problems    []manifest.Problem         `json:"problems"`
}

// quizStatuses reads answers/<id>.yaml of every quiz of the attempted version at the tip of main
// (one refs read, one tree read, a blob per answer file present) and checks each against its quiz.
// A failing read makes every state unknown; it never fails the detail.
func (s *Service) quizStatuses(ctx context.Context, attempt uuid.UUID, quizzes []katas.StoredQuiz, kata, version string) []QuizStatus {
	out := make([]QuizStatus, 0, len(quizzes))
	for _, q := range quizzes {
		out = append(out, QuizStatus{ID: q.ID, Title: q.Title, When: q.When, Path: manifest.AnswerPath(q.ID),
			State: manifest.StateUnknown, Problems: []manifest.Problem{}})
	}
	if len(quizzes) == 0 {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, quizReadTimeout)
	defer cancel()
	refs, err := s.Repos.Refs(ctx, attempt, "refs/heads/main")
	if err != nil || len(refs) != 1 {
		return out
	}
	_, entries, err := s.Repos.Entries(ctx, attempt, refs[0].Object)
	if err != nil {
		return out
	}
	objects := map[string]string{}
	for _, e := range entries {
		if e.Mode == "100644" || e.Mode == "100755" {
			objects[e.Path] = e.Object
		}
	}
	files := map[string][]byte{}
	for _, q := range out {
		obj, ok := objects[q.Path]
		if !ok {
			continue
		}
		data, err := s.Repos.Blob(ctx, attempt, obj)
		if err != nil {
			return out
		}
		files[q.Path] = data
	}
	for i, q := range quizzes {
		c := manifest.CheckAnswerFile(out[i].Path, files[out[i].Path], q.ManifestQuiz(), kata, version)
		out[i].State, out[i].SubmittedAt, out[i].Answers = c.State, c.SubmittedAt, c.Answers
		if c.Problems != nil {
			out[i].Problems = c.Problems
		}
	}
	return out
}
