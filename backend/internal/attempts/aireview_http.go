package attempts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
	"gitlab.rand0m.me/share/katalog/backend/internal/attempts/aireview"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const (
	maxReviewWait         = 110 // seconds; under the common 120 s proxy idle timeouts
	maxReviewWaitsPerUser = 16  // waiting requests per user per api process
)

// codedError is an error with its own status and code (the platform review refusals).
type codedError struct {
	status    int
	code, msg string
}

func (e *codedError) Error() string { return e.code + ": " + e.msg }

func errAIOff() error {
	return &codedError{http.StatusConflict, "ai_off", "Platform AI reviews are not enabled on this instance."}
}

// errAIBudget names the exhausted cap (ai-usage-limits design.md Decision 10).
func errAIBudget(cap string) error {
	if cap == ai.CapDaily {
		return &codedError{http.StatusConflict, "ai_budget_exhausted",
			"The instance's AI budget for today is used up; platform reviews are paused until 00:00 UTC."}
	}
	return &codedError{http.StatusConflict, "ai_budget_exhausted",
		"The instance's AI budget for this month is used up; platform reviews are paused until next month."}
}

func errQuotaDaily(q reviewQuota) error {
	msg := fmt.Sprintf("You have used your %d platform reviews of the last 24 hours", q.PerDay)
	if !q.NextAt.IsZero() {
		msg += "; the next one is possible after " + q.NextAt.UTC().Format("15:04") + " UTC"
	}
	return &codedError{http.StatusTooManyRequests, "ai_quota_daily", msg + "."}
}

func errQuotaSubmission(number int) error {
	return &codedError{http.StatusConflict, "ai_quota_submission",
		fmt.Sprintf("Submission %d already has its platform review; submit again for a new one.", number)}
}

func errTooLarge(number int, tl *aireview.TooLargeError) error {
	return &codedError{http.StatusUnprocessableEntity, "submission_too_large",
		fmt.Sprintf("The changed files of submission %d need about %s tokens; this instance reviews at most %s. Submit fewer or smaller changed files.",
			number, aireview.Thousands(tl.Needed), aireview.Thousands(tl.Allowed))}
}

func errNotLatestReview(latest int) error {
	return &codedError{http.StatusConflict, "not_latest_submission",
		fmt.Sprintf("Only the latest submission (%d) can get a platform review.", latest)}
}

var errTooManyReviewWaits = &codedError{http.StatusTooManyRequests, "too_many_waits",
	"too many waiting requests; wait for one to finish"}

// AIReviewResponse is the platform review state (design Decision 5), the answer of GET and POST
// /api/v1/submissions/{id}/ai-review.
type AIReviewResponse struct {
	Submission AIReviewSubmission `json:"submission"`
	State      string             `json:"state"` // none | queued | running | done | failed
	Job        *AIReviewJob       `json:"job"`
	Review     *ReviewView        `json:"review"`
	Error      *AIReviewError     `json:"error"`
	Mode       string             `json:"mode"` // off | on_request | on_submit
	Disclosure *string            `json:"disclosure"`
	CanRequest bool               `json:"canRequest"`
	Quota      *AIReviewQuota     `json:"quota"` // the learner only
	// Reason says why no platform review is coming or none may be requested; null while one is
	// queued or running, or when another may be requested (review-on-submit Decision 3).
	Reason *AIReviewReason `json:"reason"`
}

// AIReviewReason is why no platform review is coming for a submission or none may be requested:
// code ai_off, not_latest_submission, ai_quota_submission, ai_quota_daily, ai_budget_exhausted (the
// refusal codes of POST …/ai-review), on_request or not_queued, and a sentence for the learner.
type AIReviewReason struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type AIReviewSubmission struct {
	ID        uuid.UUID `json:"id"`
	Number    int       `json:"number"`
	AttemptID uuid.UUID `json:"attemptId"`
}

type AIReviewJob struct {
	ID         uuid.UUID  `json:"id"`
	State      string     `json:"state"`
	Trigger    string     `json:"trigger"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
}

type AIReviewQuota struct {
	PerDay            int `json:"perDay"`
	UsedToday         int `json:"usedToday"`
	PerSubmission     int `json:"perSubmission"`
	UsedForSubmission int `json:"usedForSubmission"`
}

// disclosure is the one line saying who reviews submissions (design Decision 16).
func disclosure(set ai.Settings, publicURL string) string {
	model := ""
	if len(set.Models.Review) > 0 {
		model = set.Models.Review[0]
	}
	details := " Details: " + strings.TrimRight(publicURL, "/") + "/legal/ai"
	if set.Local() {
		return "Submissions are reviewed by a language model on this instance's own infrastructure (" + model + ")." + details
	}
	who := model
	if p := set.ProviderDisplayName(); p != "" {
		who += " via " + p
	}
	return "Submissions are reviewed by an AI provider (" + who + ")." + details
}

const notCharged = "This request was not counted against your quota."

// jobErrorMessage is what the learner reads for a failed job (design Decision 15).
func jobErrorMessage(j ai.Job) *AIReviewError {
	code := "internal"
	if j.ErrorCode != nil {
		code = *j.ErrorCode
	}
	if j.State == "cancelled" {
		code = "cancelled"
	}
	var msg string
	switch code {
	case "submission_too_large":
		msg = "The changed files are too large for this instance's input limit."
		if j.ErrorMessage != nil && strings.HasPrefix(*j.ErrorMessage, "The changed files need about") {
			msg = *j.ErrorMessage
		}
	case "ai_budget_exhausted":
		msg = "The instance's AI budget for this month ran out before your review started."
		if j.ErrorMessage != nil && *j.ErrorMessage == "the daily AI budget is exhausted" {
			msg = "The instance's AI budget for today ran out before your review started."
		}
	case "ai_call_limit":
		msg = "The platform reviewer needed more model calls than this instance allows for one review."
	case "model_refused":
		msg = "The model declined to review this submission."
	case "invalid_output":
		msg = "The platform reviewer gave an answer that could not be used."
	case ai.CodeInterrupted:
		msg = interruptedReview
	case "submission_unreadable":
		msg = "The submission's files could not be read from its repository. Push it again, or request the review again."
	case "git_unavailable":
		msg = "Git hosting did not answer, so the submission could not be read. Request the review again later."
	default:
		msg = "The platform reviewer is unavailable right now."
	}
	return &AIReviewError{Code: code, Message: msg + " " + notCharged}
}

// publicState maps a job state to the response's state (cancelled is shown as failed).
func publicState(j ai.Job) string {
	if j.State == "cancelled" {
		return "failed"
	}
	return j.State
}

// aiReviewSummary is the aiReview of a submission in the attempt detail; nil without a job.
func aiReviewSummary(ctx context.Context, db *gorm.DB, submission uuid.UUID) (*AIReviewSummary, error) {
	j, ok, err := ai.LatestSubjectJob(ctx, db, KindReview, subjectSubmission, submission)
	if err != nil || !ok {
		return nil, err
	}
	s := &AIReviewSummary{State: publicState(j), JobID: j.ID, CreatedAt: j.CreatedAt, StartedAt: j.StartedAt}
	if s.State == "failed" {
		s.Error = jobErrorMessage(j)
	}
	return s, nil
}

// latestNumber is the highest submission number of attempt.
func latestNumber(ctx context.Context, db *gorm.DB, attempt uuid.UUID) (int, error) {
	var n int
	err := db.WithContext(ctx).Model(&Submission{}).Where("attempt_id = ?", attempt).
		Select("COALESCE(MAX(number), 0)").Scan(&n).Error
	return n, err
}

// settings returns the effective AI settings and whether platform reviews are on; off without UseAI.
func (s *Service) reviewSettings(ctx context.Context, db *gorm.DB) (*aiDeps, ai.Settings, bool, error) {
	d := s.aiFor()
	if d == nil {
		return nil, ai.Settings{}, false, nil
	}
	set, err := d.ai.Current(ctx, db)
	if err != nil {
		return nil, ai.Settings{}, false, err
	}
	return d, set, set.ReviewsOn(), nil
}

// readableSubmission loads submission id and its attempt for u; ErrNotFound unless u may read it.
func (s *Service) readableSubmission(ctx context.Context, db *gorm.DB, u *identity.User, id uuid.UUID, lock bool) (*Submission, *loaded, error) {
	var sub Submission
	if err := db.WithContext(ctx).Take(&sub, "id = ?", id).Error; err != nil {
		return nil, nil, notFound(err)
	}
	l, err := s.load(ctx, db, sub.AttemptID, lock)
	if err != nil {
		return nil, nil, err
	}
	if !repos.CanRead(u, &l.Repo) {
		return nil, nil, ErrNotFound
	}
	return &sub, l, nil
}

// AIReviewState reads the platform review state of submission id as u sees it.
func (s *Service) AIReviewState(ctx context.Context, u *identity.User, id uuid.UUID) (*AIReviewResponse, error) {
	db := s.DB.WithContext(ctx)
	sub, l, err := s.readableSubmission(ctx, db, u, id, false)
	if err != nil {
		return nil, err
	}
	return s.aiReviewState(ctx, db, u, sub, l)
}

func (s *Service) aiReviewState(ctx context.Context, db *gorm.DB, u *identity.User, sub *Submission, l *loaded) (*AIReviewResponse, error) {
	out := &AIReviewResponse{Submission: AIReviewSubmission{ID: sub.ID, Number: sub.Number, AttemptID: sub.AttemptID},
		State: "none", Mode: "off"}
	g, err := s.newReviewGate(ctx, db)
	if err != nil {
		return nil, err
	}
	if g.on {
		out.Mode = g.set.ReviewMode
		line := disclosure(g.set, g.d.publicURL)
		out.Disclosure = &line
	}
	j, ok, err := ai.LatestSubjectJob(ctx, db, KindReview, subjectSubmission, sub.ID)
	if err != nil {
		return nil, err
	}
	if ok {
		out.State = publicState(j)
		var p reviewPayload
		_ = json.Unmarshal(j.Payload, &p)
		out.Job = &AIReviewJob{ID: j.ID, State: out.State, Trigger: p.Trigger, CreatedAt: j.CreatedAt,
			StartedAt: j.StartedAt, FinishedAt: j.FinishedAt}
		switch out.State {
		case "failed":
			out.Error = jobErrorMessage(j)
		case "done":
			if out.Review, err = s.jobReview(ctx, db, sub, l, j.ID); err != nil {
				return nil, err
			}
		}
	}
	latest, err := latestNumber(ctx, db, sub.AttemptID)
	if err != nil {
		return nil, err
	}
	av, q, err := g.availability(ctx, db, l.Repo.OwnerID, l.isLearner(u.ID), sub, latest, out.State)
	if err != nil {
		return nil, err
	}
	out.CanRequest, out.Reason = av.CanRequest, av.Reason
	if l.isLearner(u.ID) {
		out.Quota = &AIReviewQuota{PerDay: q.PerDay, UsedToday: q.UsedToday, PerSubmission: q.PerSubmission,
			UsedForSubmission: q.UsedForSubmission}
	}
	return out, nil
}

// reviewGate is the effective AI settings of one read, with the budget looked up once, lazily
// (review-on-submit Decision 3).
type reviewGate struct {
	d      *aiDeps
	set    ai.Settings
	on     bool
	budget *bool
}

func (s *Service) newReviewGate(ctx context.Context, db *gorm.DB) (*reviewGate, error) {
	d, set, on, err := s.reviewSettings(ctx, db)
	if err != nil {
		return nil, err
	}
	return &reviewGate{d: d, set: set, on: on && d != nil}, nil
}

func (g *reviewGate) exhausted(ctx context.Context, db *gorm.DB) (bool, error) {
	if g.budget == nil {
		b, err := g.d.ai.BudgetExhausted(ctx, db)
		if err != nil {
			return false, err
		}
		g.budget = &b
	}
	return *g.budget, nil
}

// availability is whether the viewer may request a platform review of sub now and, unless a review
// is queued or running, why none is coming or none may be requested (review-on-submit Decision 3).
// The checks run in the order of RequestAIReview's refusals; learner is the attempt's learner, whose
// quota counts (also returned), state sub's public platform review state, latest the attempt's
// latest submission number.
func (g *reviewGate) availability(ctx context.Context, db *gorm.DB, learner *uuid.UUID, viewerIsLearner bool,
	sub *Submission, latest int, state string) (AIReviewAvailability, reviewQuota, error) {
	q, counted := reviewQuota{}, false
	count := func() error {
		if counted || g.d == nil || learner == nil {
			return nil
		}
		var err error
		q, err = quota(ctx, db, g.set, *learner, sub.ID)
		counted = err == nil
		return err
	}
	if viewerIsLearner { // the state's quota, whatever the outcome
		if err := count(); err != nil {
			return AIReviewAvailability{}, q, err
		}
	}
	no := func(code, msg string) (AIReviewAvailability, reviewQuota, error) {
		return AIReviewAvailability{Reason: &AIReviewReason{Code: code, Message: msg}}, q, nil
	}
	switch {
	case state == "queued" || state == "running":
		return AIReviewAvailability{}, q, nil
	case !g.on:
		return no("ai_off", "Platform AI reviews are not enabled on this instance.")
	case sub.Number != latest:
		return no("not_latest_submission", fmt.Sprintf("Only the latest submission (%d) can get a platform review.", latest))
	}
	if err := count(); err != nil {
		return AIReviewAvailability{}, q, err
	}
	switch {
	case learner != nil && !q.submissionLeft():
		return no("ai_quota_submission", fmt.Sprintf("Submission %d already has its platform review; submit again for a new one.", sub.Number))
	case learner != nil && !q.dailyLeft():
		var ce *codedError
		errors.As(errQuotaDaily(q), &ce)
		return no("ai_quota_daily", ce.msg)
	}
	exhausted, err := g.exhausted(ctx, db)
	if err != nil {
		return AIReviewAvailability{}, q, err
	}
	if exhausted {
		return no("ai_budget_exhausted",
			"The instance's AI budget is used up; platform reviews are paused until it resets or an admin raises it.")
	}
	av := AIReviewAvailability{CanRequest: viewerIsLearner}
	if state == "none" {
		if g.set.ReviewMode == "on_submit" {
			av.Reason = &AIReviewReason{"not_queued", "No platform review was queued for this submission; one can be requested."}
		} else {
			av.Reason = &AIReviewReason{"on_request", "This instance reviews a submission only when the learner requests it."}
		}
	}
	return av, q, nil
}

// jobReview is the review stored by job, as every endpoint shows it; nil when none.
func (s *Service) jobReview(ctx context.Context, db *gorm.DB, sub *Submission, l *loaded, job uuid.UUID) (*ReviewView, error) {
	var revs []Review
	if err := db.WithContext(ctx).Where("submission_id = ?", sub.ID).Order("created_at, id").Find(&revs).Error; err != nil {
		return nil, err
	}
	dec := deciding(revs)
	for i := range revs {
		r := &revs[i]
		if r.AIJobID == nil || *r.AIJobID != job {
			continue
		}
		v := newReviewView(r, repos.PlatformOwner, len(l.Version.Manifest.Objectives))
		v.Deciding = dec != nil && dec.ID == r.ID
		return &v, nil
	}
	return nil, nil
}

// RequestAIReview queues a platform review of submission id for u (design Decision 4). created is
// false when a job was already queued or running and is returned instead.
func (s *Service) RequestAIReview(ctx context.Context, u *identity.User, id uuid.UUID) (*AIReviewResponse, bool, error) {
	db := s.DB.WithContext(ctx)
	// 1–3: readable, learner, latest
	sub, l, err := s.readableSubmission(ctx, db, u, id, false)
	if err != nil {
		return nil, false, err
	}
	if !l.isLearner(u.ID) {
		return nil, false, ErrForbidden
	}
	latest, err := latestNumber(ctx, db, sub.AttemptID)
	if err != nil {
		return nil, false, err
	}
	if sub.Number != latest {
		return nil, false, errNotLatestReview(latest)
	}
	// 4: reviews on
	d, set, on, err := s.reviewSettings(ctx, db)
	if err != nil {
		return nil, false, err
	}
	if !on {
		return nil, false, errAIOff()
	}
	// 5–7: active job, quotas
	if st, done, err := s.preflight(ctx, db, u, sub, l, set); done || err != nil {
		return st, false, err
	}
	// 8: the input must fit; this reads git
	mat, _, _, err := s.reviewMaterial(ctx, db, sub.ID, set.MaxInputTokens)
	if errors.Is(err, errSubmissionGone) {
		return nil, false, ErrNotFound
	}
	if err != nil {
		return nil, false, err
	}
	if _, err := aireview.Build(mat); err != nil {
		var tl *aireview.TooLargeError
		if errors.As(err, &tl) {
			return nil, false, errTooLarge(sub.Number, tl)
		}
		return nil, false, err
	}
	// 9: under the attempt row lock, repeat 5–7 and enqueue
	var out *AIReviewResponse
	created := false
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := s.load(ctx, tx, sub.AttemptID, true); err != nil {
			return err
		}
		st, done, err := s.preflight(ctx, tx, u, sub, l, set)
		if err != nil || done {
			out = st
			return err
		}
		subID := sub.ID
		_, err = d.ai.Enqueue(ctx, tx, ai.EnqueueInput{Kind: KindReview, SubjectType: subjectSubmission,
			SubjectID: &subID, UserID: &u.ID,
			Payload: reviewPayload{Attempt: sub.AttemptID, Submission: sub.ID, Trigger: triggerRequest}})
		switch {
		case errors.Is(err, ai.ErrAIOff):
			return errAIOff()
		case errors.Is(err, ai.ErrBudgetExhausted):
			cap := ai.CapMonthly
			var be *ai.BudgetError
			if errors.As(err, &be) {
				cap = be.Cap
			}
			return errAIBudget(cap)
		case err != nil:
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if !created {
		return out, false, nil
	}
	// 10: commit done; wake the worker
	d.ai.Poke()
	out, err = s.aiReviewState(ctx, db, u, sub, l)
	return out, true, err
}

// preflight is steps 5–7 of Decision 4 on db: done with the state when a job is queued or running,
// a quota refusal, or neither.
func (s *Service) preflight(ctx context.Context, db *gorm.DB, u *identity.User, sub *Submission, l *loaded, set ai.Settings) (*AIReviewResponse, bool, error) {
	j, ok, err := ai.LatestSubjectJob(ctx, db, KindReview, subjectSubmission, sub.ID)
	if err != nil {
		return nil, false, err
	}
	if ok && (j.State == "queued" || j.State == "running") {
		st, err := s.aiReviewState(ctx, db, u, sub, l)
		return st, true, err
	}
	q, err := quota(ctx, db, set, u.ID, sub.ID)
	if err != nil {
		return nil, false, err
	}
	if !q.submissionLeft() {
		return nil, false, errQuotaSubmission(sub.Number)
	}
	if !q.dailyLeft() {
		return nil, false, errQuotaDaily(q)
	}
	return nil, false, nil
}

// acquireReviewWait takes one of user's waiting slots in this process; false when all are taken.
func (s *Service) acquireReviewWait(user uuid.UUID) bool {
	s.waitMu.Lock()
	defer s.waitMu.Unlock()
	if s.waits[user] >= maxReviewWaitsPerUser {
		return false
	}
	s.waits[user]++
	return true
}

func (s *Service) releaseReviewWait(user uuid.UUID) {
	s.waitMu.Lock()
	defer s.waitMu.Unlock()
	if s.waits[user]--; s.waits[user] <= 0 {
		delete(s.waits, user)
	}
}

// reviewRelevant: an ai.job.updated or review.posted naming submission id, or a Resync.
func reviewRelevant(d events.Delivery, id uuid.UUID) bool {
	switch d.Type {
	case events.Resync:
		return true
	case "ai.job.updated", "review.posted":
	default:
		return false
	}
	var data struct {
		Submission uuid.UUID `json:"submission"`
	}
	return json.Unmarshal(d.Data, &data) == nil && data.Submission == id
}

func finalState(st string) bool { return st != "queued" && st != "running" }

// AIReviewStateHandler: GET /api/v1/submissions/{id}/ai-review?wait=0..110. With wait it subscribes
// to the caller's events before reading, so nothing is missed, and answers as soon as the job is
// done or failed, when wait seconds pass, or at once when the hub drains. A client that goes away
// ends it without an answer.
func (h *Handlers) AIReviewStateHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	wait := 0
	if v := r.URL.Query().Get("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > maxReviewWait {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "wait must be 0 to 110 seconds")
			return
		}
		wait = n
	}
	u, _ := identity.UserFrom(r.Context())
	ctx := r.Context()
	st, err := h.S.AIReviewState(ctx, u, id)
	if fail(w, err) {
		return
	}
	d := h.S.aiFor()
	if wait == 0 || finalState(st.State) || d == nil || d.hub == nil {
		httpx.WriteJSON(w, http.StatusOK, st)
		return
	}
	if !h.S.acquireReviewWait(u.ID) {
		fail(w, errTooManyReviewWaits)
		return
	}
	defer h.S.releaseReviewWait(u.ID)
	sub := d.hub.Subscribe(u.ID)
	defer sub.Close()

	reread := func() bool {
		if st, err = h.S.AIReviewState(ctx, u, id); err != nil {
			if ctx.Err() == nil {
				fail(w, err)
			}
			return false
		}
		return true
	}
	if !reread() { // after subscribing: a finish between the first read and now is seen here
		return
	}
	deadline := time.NewTimer(time.Duration(wait) * time.Second)
	defer deadline.Stop()
	for !finalState(st.State) {
		select {
		case ev := <-sub.C:
			if !reviewRelevant(ev, id) {
				continue
			}
		case <-sub.Done: // draining: answer what is there and do not hold up the shutdown
			if reread() {
				httpx.WriteJSON(w, http.StatusOK, st)
			}
			return
		case <-deadline.C:
			if reread() {
				httpx.WriteJSON(w, http.StatusOK, st)
			}
			return
		case <-ctx.Done():
			return // the client gave up
		}
		if !reread() {
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

// AIReviewRequestHandler: POST /api/v1/submissions/{id}/ai-review, no body or {}; 202 when queued,
// 200 with the existing job when one is queued or running.
func (h *Handlers) AIReviewRequestHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body could not be read")
		return
	}
	if b := strings.TrimSpace(string(body)); b != "" {
		var m map[string]json.RawMessage
		if json.Unmarshal([]byte(b), &m) != nil || len(m) > 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "the request takes no body, or {}")
			return
		}
	}
	u, _ := identity.UserFrom(r.Context())
	st, created, err := h.S.RequestAIReview(r.Context(), u, id)
	if fail(w, err) {
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusAccepted
	}
	httpx.WriteJSON(w, status, st)
}
