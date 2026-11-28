package attempts

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/attempts/aireview"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// The review side of the admin AI submissions list (kata-checks design.md Decision 22): one item per
// ai_jobs row of kind review, with its stored review when there is one.

var _ katas.ReviewItems = (*Service)(nil)

const reviewItemSQL = `SELECT * FROM (SELECT j.id, j.state AS job_state, j.created_at, j.finished_at,
	COALESCE(j.payload->>'trigger', '') AS trigger,
	s.id AS submission_id, s.number, s.commit_sha, a.id AS attempt_id, ar.name AS attempt_name, lu.handle AS learner,
	kr.id AS kata_id, kr.name AS kata_name, COALESCE(ku.handle, @platform) AS kata_owner,
	v.major, v.minor, v.patch, rv.id AS review_id, rv.verdict, rv.objectives_met,
	COALESCE(jsonb_array_length(v.manifest->'objectives'), 0) AS total,
	COALESCE(EXISTS (SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(rv.details->'flags') = 'array'
	     THEN rv.details->'flags' END) f WHERE f->>'kind' = '` + aireview.FlagInjection + `'), false) AS flagged,
	CASE WHEN j.state IN ('queued', 'running') THEN 'pending'
	     WHEN j.state IN ('failed', 'cancelled') THEN 'failed'
	     WHEN rv.verdict = 'passed' THEN 'passed'
	     WHEN rv.verdict IS NOT NULL THEN 'needs_work'
	     ELSE 'pending' END AS status
	FROM ai_jobs j LEFT JOIN submissions s ON s.id = j.subject_id
	LEFT JOIN attempts a ON a.id = s.attempt_id
	LEFT JOIN repositories ar ON ar.id = a.id LEFT JOIN users lu ON lu.id = ar.owner_id
	LEFT JOIN repositories kr ON kr.id = a.kata_id LEFT JOIN users ku ON ku.id = kr.owner_id
	LEFT JOIN kata_versions v ON v.id = a.kata_version_id
	LEFT JOIN reviews rv ON rv.ai_job_id = j.id
	WHERE j.kind = 'review') x`

type reviewItemRow struct {
	ID            uuid.UUID
	JobState      string
	CreatedAt     time.Time
	FinishedAt    *time.Time
	Trigger       string
	SubmissionID  *uuid.UUID
	Number        *int
	CommitSHA     *string
	AttemptID     *uuid.UUID
	AttemptName   *string
	Learner       *string
	KataID        *uuid.UUID
	KataName      *string
	KataOwner     string
	Major         *int
	Minor         *int
	Patch         *int
	ReviewID      *uuid.UUID
	Verdict       *string
	ObjectivesMet *int
	Total         int
	Flagged       bool
	Status        string
}

func (r reviewItemRow) item() katas.AdminAiItem {
	it := katas.AdminAiItem{Kind: KindReview, ID: r.ID, Status: r.Status, Flagged: r.Flagged, Trigger: r.Trigger,
		CreatedAt: r.CreatedAt, FinishedAt: r.FinishedAt, Subject: katas.AdminAiSubject{Commit: r.CommitSHA, Learner: r.Learner}}
	if r.KataID != nil && r.KataName != nil {
		it.Subject.Kata = katas.CheckKata{ID: *r.KataID, Owner: r.KataOwner, Name: *r.KataName}
	}
	if r.Major != nil {
		tag := katas.Semver{Major: *r.Major, Minor: *r.Minor, Patch: *r.Patch}.String()
		it.Subject.Version = &tag
	}
	if r.AttemptID != nil && r.AttemptName != nil {
		it.Subject.Attempt = &katas.AdminAttemptRef{ID: *r.AttemptID, Name: *r.AttemptName}
	}
	if r.SubmissionID != nil && r.Number != nil {
		it.Subject.Submission = &katas.AdminSubmissionRef{ID: *r.SubmissionID, Number: *r.Number}
	}
	met := 0
	if r.ObjectivesMet != nil {
		met = *r.ObjectivesMet
	}
	it.Counts = map[string]int{"met": met, "total": r.Total}
	return it
}

func reviewArgs() map[string]any {
	// No named parameter next to jsonb operators: the flag kind is a Go constant, inlined in reviewItemSQL.
	return map[string]any{"platform": repos.PlatformOwner}
}

// AdminReviewItems lists review items matching f, newest first, at most f.Limit, and the total.
func (s *Service) AdminReviewItems(ctx context.Context, f katas.ReviewFilter) ([]katas.AdminAiItem, int64, error) {
	args := reviewArgs()
	where := []string{"TRUE"}
	if len(f.Statuses) > 0 {
		where, args["statuses"] = append(where, "status IN @statuses"), f.Statuses
	}
	if f.Flagged {
		where = append(where, "flagged")
	}
	if f.Q != "" {
		where, args["q"] = append(where, "(lower(kata_owner) LIKE @q OR lower(kata_name) LIKE @q OR lower(learner) LIKE @q)"),
			strings.ToLower(f.Q)+"%"
	}
	if f.From != nil {
		where, args["from"] = append(where, "created_at >= @from"), *f.From
	}
	if f.To != nil {
		where, args["to"] = append(where, "created_at < @to"), *f.To
	}
	cond := strings.Join(where, " AND ")
	db := s.DB.WithContext(ctx)
	var total int64
	if err := db.Raw("SELECT count(*) FROM ("+reviewItemSQL+" WHERE "+cond+") y", args).Scan(&total).Error; err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 20
	}
	args["limit"] = limit
	var rows []reviewItemRow
	if err := db.Raw(reviewItemSQL+" WHERE "+cond+" ORDER BY created_at DESC, id DESC LIMIT @limit", args).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]katas.AdminAiItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.item())
	}
	return out, total, nil
}

// AdminReviewItem returns the item of review job id and its stored review (with details); nil item
// when there is no such job.
func (s *Service) AdminReviewItem(ctx context.Context, id uuid.UUID) (*katas.AdminAiItem, any, error) {
	args := reviewArgs()
	args["id"] = id
	var rows []reviewItemRow
	if err := s.DB.WithContext(ctx).Raw(reviewItemSQL+" WHERE id = @id", args).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, nil
	}
	it := rows[0].item()
	if rows[0].ReviewID == nil {
		return &it, nil, nil
	}
	var rev Review
	if err := s.DB.WithContext(ctx).Take(&rev, "id = ?", *rows[0].ReviewID).Error; err != nil {
		return nil, nil, err
	}
	v := newReviewView(&rev, repos.PlatformOwner, rows[0].Total)
	return &it, v, nil
}
