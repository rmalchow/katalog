package questionnaires

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/questionnaires/form"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

var errUnknownQuiz = &Error{http.StatusBadRequest, "unknown_quiz", "quiz: the attempted version has no such quiz"}

// quizSource is a kata quiz resolved for a create: the attempted version and its quiz.
type quizSource struct {
	versionID uuid.UUID
	kata      string // current "<owner>/<name>"
	version   string // "v1.1.0"
	quiz      *katas.StoredQuiz
}

// resolveQuiz finds quiz id of the version attempt (already checked to be the user's) is at.
func resolveQuiz(ctx context.Context, tx *gorm.DB, attempt uuid.UUID, id string) (*quizSource, error) {
	var v katas.KataVersion
	err := tx.WithContext(ctx).Raw(`SELECT v.* FROM kata_versions v JOIN attempts a ON a.kata_version_id = v.id WHERE a.id = ?`, attempt).
		Scan(&v).Error
	if err != nil {
		return nil, err
	}
	if v.ID == uuid.Nil {
		return nil, errUnknownAttempt
	}
	q := v.Quiz(id)
	if q == nil {
		return nil, errUnknownQuiz
	}
	ref, err := kataRef(ctx, tx, v.KataID)
	if err != nil {
		return nil, err
	}
	return &quizSource{versionID: v.ID, kata: ref, version: v.Semver().String(), quiz: q}, nil
}

// fill sets the questionnaire's content from the quiz: title, intro and questions, and the expiry:
// the request's, else the quiz's, else the default.
func (src *quizSource) fill(q *Questionnaire, req *CreateRequest) (time.Duration, error) {
	q.Title, q.Intro, q.Questions = src.quiz.Title, src.quiz.Intro, src.quiz.Questions
	q.QuizID, q.KataVersionID = &src.quiz.ID, &src.versionID
	switch {
	case req.ExpiresIn != 0:
		return req.ExpiresIn, nil
	case src.quiz.ExpiresIn != "":
		return form.ParseExpiresIn(src.quiz.ExpiresIn)
	}
	return DefaultExpiresIn, nil
}

// openQuiz returns the user's open questionnaire for attempt and quiz, or nil.
func openQuiz(ctx context.Context, tx *gorm.DB, user, attempt uuid.UUID, quiz string) (*Questionnaire, error) {
	var q Questionnaire
	err := tx.WithContext(ctx).Where("user_id = ? AND attempt_id = ? AND quiz_id = ? AND status = ?", user, attempt, quiz, StatusOpen).
		Take(&q).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &q, err
}

// kataRef is the current "<owner>/<name>" of kata id.
func kataRef(ctx context.Context, tx *gorm.DB, id uuid.UUID) (string, error) {
	paths, err := kataPaths(ctx, tx, []Questionnaire{{KataID: &id}})
	if err != nil {
		return "", err
	}
	return paths[id], nil
}

// quizRefs answers the kata ("<owner>/<name>", current) and version of each kata quiz version among
// qs, by version id.
func quizRefs(ctx context.Context, tx *gorm.DB, qs []Questionnaire) (map[uuid.UUID][2]string, error) {
	var ids []uuid.UUID
	for _, q := range qs {
		if q.KataVersionID != nil {
			ids = append(ids, *q.KataVersionID)
		}
	}
	out := map[uuid.UUID][2]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID                  uuid.UUID
		Path                string
		Major, Minor, Patch int
	}
	if err := tx.WithContext(ctx).Raw(`SELECT v.id, COALESCE(u.handle, ?) || '/' || r.name AS path, v.major, v.minor, v.patch
		FROM kata_versions v JOIN repositories r ON r.id = v.kata_id LEFT JOIN users u ON u.id = r.owner_id
		WHERE v.id IN ?`, repos.PlatformOwner, ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = [2]string{r.Path, katas.Semver{Major: r.Major, Minor: r.Minor, Patch: r.Patch}.String()}
	}
	return out, nil
}

// fillQuizRefs sets Kata and Version of the kata quiz questionnaires among ls.
func fillQuizRefs(ctx context.Context, tx *gorm.DB, ls []*Loaded) error {
	qs := make([]Questionnaire, len(ls))
	for i, l := range ls {
		qs[i] = l.Questionnaire
	}
	refs, err := quizRefs(ctx, tx, qs)
	if err != nil {
		return err
	}
	for _, l := range ls {
		if l.KataVersionID != nil {
			if r, ok := refs[*l.KataVersionID]; ok {
				l.Kata, l.Version = r[0], r[1]
			}
		}
	}
	return nil
}

// MarkFetched records the first bearer read of a submitted questionnaire's answers as fetchedAt
// (Decision 9); later reads leave it. It updates l.
func (s *Service) MarkFetched(ctx context.Context, user *identity.User, l *Loaded) error {
	if l.Status != StatusSubmitted || l.FetchedAt != nil {
		return nil
	}
	var at []time.Time
	if err := s.DB.WithContext(ctx).Raw(`UPDATE questionnaires SET fetched_at = now()
		WHERE id = ? AND user_id = ? AND status = 'submitted' AND fetched_at IS NULL RETURNING fetched_at`, l.ID, user.ID).
		Scan(&at).Error; err != nil {
		return err
	}
	if len(at) == 1 {
		l.FetchedAt = &at[0]
		return nil
	}
	var q Questionnaire // someone else's read won the race: take its time
	if err := s.DB.WithContext(ctx).Select("fetched_at").Where("id = ?", l.ID).Take(&q).Error; err != nil {
		return err
	}
	l.FetchedAt = q.FetchedAt
	return nil
}
