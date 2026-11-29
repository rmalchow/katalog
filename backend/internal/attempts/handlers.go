package attempts

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/listing"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Handlers are the HTTP endpoints of Service.
type Handlers struct{ S *Service }

func itoa(n int) string { return strconv.Itoa(n) }

// fail maps a service error to the response; true when err was non-nil.
func fail(w http.ResponseWriter, err error) bool {
	var bad *BadRequestError
	var inv *InvalidReviewError
	var coded *codedError
	switch {
	case err == nil:
		return false
	case errors.As(err, &coded):
		httpx.Error(w, coded.status, coded.code, coded.msg)
	case errors.As(err, &bad):
		httpx.Error(w, http.StatusBadRequest, "bad_request", bad.Msg)
	case errors.As(err, &inv):
		httpx.Error(w, http.StatusBadRequest, "invalid_review", inv.Msg)
	case errors.Is(err, ErrNotFound), errors.Is(err, repos.ErrNotFound):
		httpx.NotFound(w, nil)
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, "forbidden", "not allowed")
	case errors.Is(err, ErrNotLatest):
		httpx.Error(w, http.StatusConflict, "not_latest_submission", err.Error())
	case errors.Is(err, ErrAlreadyReviewed):
		httpx.Error(w, http.StatusConflict, "already_reviewed", err.Error())
	case errors.Is(err, ErrNoReviewer):
		httpx.Error(w, http.StatusConflict, "no_reviewer", err.Error())
	case errors.Is(err, ErrRequestClosed):
		httpx.Error(w, http.StatusConflict, "request_closed", err.Error())
	case errors.Is(err, ErrAlreadySubmitted):
		httpx.Error(w, http.StatusConflict, "already_submitted", err.Error())
	case errors.Is(err, ErrUnknownCommit):
		httpx.Error(w, http.StatusUnprocessableEntity, "unknown_commit", err.Error())
	case errors.Is(err, ErrNotOnBranch):
		httpx.Error(w, http.StatusUnprocessableEntity, "commit_not_on_branch", err.Error())
	case errors.Is(err, repos.ErrGitUnavailable):
		httpx.Error(w, http.StatusServiceUnavailable, "git_unavailable", "git hosting is unavailable")
	default:
		httpx.Internal(w, err)
	}
	return true
}

// pathID parses the {id} path value; an id that is no UUID looks like a missing one.
func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
	}
	return id, err == nil
}

// itemRow is an attempt joined with its learner, kata, version and repository.
type itemRow struct {
	ID, LearnerID                uuid.UUID
	Learner, KataOwner, KataName string
	KataOwnerID                  *uuid.UUID
	KataVisibility               repos.Visibility
	Major, Minor, Patch          int
	Manifest                     []byte
	Name, Status                 string
	ObjectivesMet                int
	StartedAt, LastActivityAt    time.Time
	PassedAt                     *time.Time
	PassedTrust                  *string
	SubmissionCount              int
	AbandonedAt                  *time.Time
	WorkspaceID                  *uuid.UUID
	WorkspaceName                *string
}

// rows lists attempts matching where (over a, ar, kr), newest activity first unless order is set.
// limit nil is no limit (Postgres reads LIMIT NULL as LIMIT ALL).
func (h *Handlers) rows(r *http.Request, where, order string, limit any, offset int, args ...any) ([]itemRow, error) {
	var out []itemRow
	err := h.S.DB.WithContext(r.Context()).Raw(`SELECT a.id, ar.owner_id AS learner_id, lu.handle AS learner, COALESCE(ku.handle, ?) AS kata_owner,
			kr.name AS kata_name, kr.owner_id AS kata_owner_id, kr.visibility AS kata_visibility, v.major, v.minor, v.patch, v.manifest, ar.name, a.status, a.objectives_met,
			a.created_at AS started_at, GREATEST(a.updated_at, ar.pushed_at) AS last_activity_at, a.passed_at, a.passed_trust, a.abandoned_at,
			a.workspace_id, wr.name AS workspace_name,
			(SELECT count(*) FROM submissions s WHERE s.attempt_id = a.id) AS submission_count`+attemptsFrom+`
		JOIN users lu ON lu.id = ar.owner_id
		LEFT JOIN repositories wr ON wr.id = a.workspace_id
		WHERE `+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`, append(append([]any{repos.PlatformOwner}, args...), limit, offset)...).
		Scan(&out).Error
	return out, err
}

// attemptsFrom joins an attempt to its repository (ar), the kata's repository (kr) and owner (ku,
// NULL for platform katas) and the attempted version (v).
const attemptsFrom = `
		FROM attempts a
		JOIN repositories ar ON ar.id = a.id
		JOIN repositories kr ON kr.id = a.kata_id
		LEFT JOIN users ku ON ku.id = kr.owner_id
		JOIN kata_versions v ON v.id = a.kata_version_id`

const byActivity = "GREATEST(a.updated_at, ar.pushed_at) DESC, a.id DESC"

// attemptOrders are the orders of GET /api/v1/attempts (design Decision 5), newer attempt first on ties.
var attemptOrders = map[string]string{
	"activity": byActivity,
	"started":  "a.created_at DESC, a.id DESC",
	"title":    "lower(coalesce(nullif(v.manifest->>'title', ''), kr.name)), a.id DESC",
}

// attemptFilter is the WHERE clause (without the keyword) over attemptsFrom of the attempts of
// learnerID that GET /api/v1/attempts lists for the filters in qp: abandoned, state, status, the
// attempted version's language, tool, topic, difficulty and maxMinutes, the kata's owner and q.
func attemptFilter(learnerID uuid.UUID, qp url.Values) (string, []any, error) {
	where, args := "ar.owner_id = ?", []any{learnerID}
	add := func(cond string, a any) { where += " AND " + cond; args = append(args, a) }
	// Abandoned attempts are left out unless asked for (attempt-abandon design.md Decision 3).
	switch qp.Get("abandoned") {
	case "", "exclude":
		where += " AND a.abandoned_at IS NULL"
	case "include":
	case "only":
		where += " AND a.abandoned_at IS NOT NULL"
	default:
		return "", nil, errors.New("abandoned must be exclude, include or only")
	}
	switch qp.Get("state") {
	case "":
	case "open":
		where += " AND a.passed_at IS NULL"
	case "completed":
		where += " AND a.passed_at IS NOT NULL"
	default:
		return "", nil, errors.New("state must be open or completed")
	}
	switch st := Status(qp.Get("status")); st {
	case "":
	case StatusInProgress, StatusSubmitted, StatusNeedsCorrections, StatusPassed:
		add("a.status = ?", string(st))
	default:
		return "", nil, errors.New("status must be in_progress, submitted, needs_corrections or passed")
	}
	for param, col := range map[string]string{"language": "languages", "tool": "tools", "topic": "topics"} {
		if v := qp.Get(param); v != "" {
			add("v.manifest->'"+col+"' @> to_jsonb(?::text)", v)
		}
	}
	switch d := manifest.Difficulty(qp.Get("difficulty")); d {
	case "":
	case manifest.Beginner, manifest.Intermediate, manifest.Advanced:
		add("v.manifest->>'difficulty' = ?", string(d))
	default:
		return "", nil, errors.New("difficulty must be beginner, intermediate or advanced")
	}
	if s := qp.Get("maxMinutes"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 10000 {
			return "", nil, errors.New("maxMinutes must be an integer from 1 to 10000")
		}
		add("(v.manifest->>'estimatedMinutes')::int <= ?", n)
	}
	if o := qp.Get("owner"); o != "" {
		if o = identity.NormalizeHandle(o); o == repos.PlatformOwner {
			where += " AND kr.owner_id IS NULL"
		} else {
			add("ku.handle = ?", o)
		}
	}
	words, wargs, err := listing.WordFilter(strings.TrimSpace(qp.Get("q")), "kr.name")
	if err != nil {
		return "", nil, err
	}
	return where + words, append(args, wargs...), nil
}

// item is row as seen by the caller of r: the kata is available when the caller may read it (a
// private kata is not, except to its writers; design Decision 7).
func (h *Handlers) item(r *http.Request, row *itemRow, m *manifest.Manifest) Item {
	u, _ := identity.UserFrom(r.Context())
	kata := &repos.Repository{OwnerID: row.KataOwnerID, Visibility: row.KataVisibility}
	it := Item{ID: row.ID, Learner: row.Learner, Kata: KataRef{Owner: row.KataOwner, Name: row.KataName, Title: m.Title,
		Summary: m.Summary, Languages: nonNil(m.Languages), Tools: nonNil(m.Tools), Topics: nonNil(m.Topics),
		Difficulty: string(m.Difficulty), EstimatedMinutes: m.EstimatedMinutes, Available: repos.CanRead(u, kata)},
		Version: katas.Semver{Major: row.Major, Minor: row.Minor, Patch: row.Patch}.String(),
		Name:    row.Name, Branch: "main", CloneURL: h.S.Repos.CloneURL(row.Learner, row.Name),
		Status: Status(row.Status), Progress: Progress{row.ObjectivesMet, len(m.Objectives)},
		StartedAt: row.StartedAt, LastActivityAt: row.LastActivityAt, PassedAt: row.PassedAt,
		PassedTrust: row.PassedTrust, SubmissionCount: row.SubmissionCount, AbandonedAt: row.AbandonedAt}
	// The workspace is private: only its learner reads the link (page-breadcrumbs design.md Decision 6).
	if u != nil && u.ID == row.LearnerID && row.WorkspaceID != nil && row.WorkspaceName != nil {
		path := row.Learner + "/" + *row.WorkspaceName
		it.Workspace, it.WorkspaceID = &path, row.WorkspaceID
	}
	return it
}

func (h *Handlers) items(r *http.Request, rows []itemRow) ([]Item, error) {
	out := []Item{}
	for i := range rows {
		var m manifest.Manifest
		if err := json.Unmarshal(rows[i].Manifest, &m); err != nil {
			return nil, err
		}
		out = append(out, h.item(r, &rows[i], &m))
	}
	return out, nil
}

// detail builds the detail view of attempt id; ErrNotFound when it does not exist.
func (h *Handlers) detail(r *http.Request, id uuid.UUID) (*Detail, error) {
	rows, err := h.rows(r, "a.id = ?", "a.id", 1, 0, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	var m manifest.Manifest
	if err := json.Unmarshal(rows[0].Manifest, &m); err != nil {
		return nil, err
	}
	d := &Detail{Item: h.item(r, &rows[0], &m), Objectives: []ObjectiveStatus{}, Submissions: []SubmissionView{}}

	db := h.S.DB.WithContext(r.Context())
	hr, err := hasHumanReviewers(r.Context(), db, &repos.Repository{OwnerID: rows[0].KataOwnerID}, rows[0].LearnerID)
	if err != nil {
		return nil, err
	}
	d.Kata.HumanReviewers = &hr
	var reqs []ReviewRequest // the most recent request per submission
	if err := db.Raw(`SELECT DISTINCT ON (submission_id) * FROM review_requests WHERE attempt_id = ?
		ORDER BY submission_id, id DESC`, id).Scan(&reqs).Error; err != nil {
		return nil, err
	}
	reqBySub := map[uuid.UUID]*RequestView{}
	for i := range reqs {
		reqBySub[reqs[i].SubmissionID] = newRequestView(&reqs[i])
	}
	var subs []Submission
	if err := db.Where("attempt_id = ?", id).Order("number").Find(&subs).Error; err != nil {
		return nil, err
	}
	var revs []Review
	if err := db.Where("submission_id IN (SELECT id FROM submissions WHERE attempt_id = ?)", id).
		Order("created_at, id").Find(&revs).Error; err != nil {
		return nil, err
	}
	handles := map[uuid.UUID]string{}
	var users []identity.User
	if err := db.Where("id IN (SELECT reviewer_id FROM reviews WHERE submission_id IN (SELECT id FROM submissions WHERE attempt_id = ?))", id).
		Find(&users).Error; err != nil {
		return nil, err
	}
	for _, u := range users {
		handles[u.ID] = u.Handle
	}
	bySub := map[uuid.UUID][]Review{}
	for _, rv := range revs {
		bySub[rv.SubmissionID] = append(bySub[rv.SubmissionID], rv)
	}

	var latest *Review // deciding review of the latest reviewed submission
	gate, err := h.S.newReviewGate(r.Context(), db)
	if err != nil {
		return nil, err
	}
	viewer, _ := identity.UserFrom(r.Context())
	latestNo := 0
	for _, s := range subs {
		latestNo = max(latestNo, s.Number)
	}
	learner := rows[0].LearnerID
	for _, s := range subs {
		dec := deciding(bySub[s.ID])
		views := []ReviewView{}
		for i := range bySub[s.ID] {
			v := newReviewView(&bySub[s.ID][i], reviewerHandle(&bySub[s.ID][i], handles), len(m.Objectives))
			v.Deciding = dec != nil && dec.ID == bySub[s.ID][i].ID
			views = append(views, v)
		}
		sv := newSubmissionView(&s, views)
		sv.ReviewRequest = reqBySub[s.ID]
		if sv.AIReview, err = aiReviewSummary(r.Context(), db, s.ID); err != nil {
			return nil, err
		}
		state := "none"
		if sv.AIReview != nil {
			state = sv.AIReview.State
		}
		av, _, err := gate.availability(r.Context(), db, &learner, viewer != nil && viewer.ID == learner, &s, latestNo, state)
		if err != nil {
			return nil, err
		}
		sv.AIReviewAvailability = &av
		d.Submissions = append(d.Submissions, sv)
		if dec != nil {
			latest = dec
		}
	}
	met := map[string]bool{}
	if latest != nil {
		for _, o := range latest.Objectives {
			met[o.ID] = o.Met
		}
	}
	for _, o := range m.Objectives {
		os := ObjectiveStatus{ID: o.ID, Title: o.Title}
		if latest != nil {
			b := met[o.ID]
			os.Met = &b
		}
		d.Objectives = append(d.Objectives, os)
	}
	var quizzes []katas.StoredQuiz
	if err := db.Raw(`SELECT v.quizzes FROM kata_versions v JOIN attempts a ON a.kata_version_id = v.id WHERE a.id = ?`, id).
		Row().Scan(jsonColumn{&quizzes}); err != nil {
		return nil, err
	}
	d.Quizzes = h.S.quizStatuses(r.Context(), id, quizzes, rows[0].KataOwner+"/"+rows[0].KataName, d.Version)
	return d, nil
}

// jsonColumn scans a jsonb column into v.
type jsonColumn struct{ v any }

func (j jsonColumn) Scan(src any) error {
	switch b := src.(type) {
	case []byte:
		return json.Unmarshal(b, j.v)
	case string:
		return json.Unmarshal([]byte(b), j.v)
	}
	return nil
}

// reviewerHandle is the handle of r's reviewer; the platform owner katalog for a server_ai review.
func reviewerHandle(r *Review, handles map[uuid.UUID]string) string {
	if r.ReviewerID == nil {
		return repos.PlatformOwner
	}
	return handles[*r.ReviewerID]
}

// StartHandler: POST /api/v1/attempts.
func (h *Handlers) StartHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kata      string `json:"kata"`
		Version   string `json:"version"`
		Workspace string `json:"workspace"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	u, _ := identity.UserFrom(r.Context())
	a, err := h.S.StartIn(r.Context(), u, req.Kata, req.Version, req.Workspace)
	if fail(w, err) {
		return
	}
	d, err := h.detail(r, a.ID)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusCreated, d)
	}
}

// List: GET /api/v1/attempts, the caller's own, filtered by attemptFilter and ordered by sort.
func (h *Handlers) List(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	where, args, err := attemptFilter(u.ID, r.URL.Query())
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	sort := r.URL.Query().Get("sort")
	if sort == "" {
		sort = "activity"
	}
	order, ok := attemptOrders[sort]
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "sort must be activity, started or title")
		return
	}
	// Offset paging, unpaged without limit (design Decision 5): the activity order moves, so no cursor.
	q, offset, limit := r.URL.Query(), 0, any(nil)
	if s := q.Get("offset"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "offset must be 0 or more")
			return
		}
		offset = n
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "limit must be 1 to 100")
			return
		}
		limit = n
	}
	var total int
	if err := h.S.DB.WithContext(r.Context()).Raw(`SELECT count(*)`+attemptsFrom+` WHERE `+where, args...).Scan(&total).Error; fail(w, err) {
		return
	}
	var next *int
	if n, ok := limit.(int); ok && offset+n < total {
		next = new(offset + n)
	}
	rows, err := h.rows(r, where, order, limit, offset, args...)
	if err == nil {
		var items []Item
		if items, err = h.items(r, rows); err == nil {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{"attempts": items, "total": total, "nextOffset": next})
			return
		}
	}
	fail(w, err)
}

// Get: GET /api/v1/attempts/{id}.
func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := h.detail(r, id)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusOK, d)
	}
}

// SubmitHandler: POST /api/v1/attempts/{id}/submissions.
func (h *Handlers) SubmitHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Commit string `json:"commit"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	u, _ := identity.UserFrom(r.Context())
	sub, err := h.S.Submit(r.Context(), u, id, req.Commit)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusCreated, newSubmissionView(sub, nil))
	}
}

// ReviewHandler: POST /api/v1/submissions/{id}/reviews.
func (h *Handlers) ReviewHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		ReviewerKind string            `json:"reviewerKind"`
		Verdict      string            `json:"verdict"`
		Objectives   []ObjectiveResult `json:"objectives"`
		Summary      string            `json:"summary"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	u, _ := identity.UserFrom(r.Context())
	rev, err := h.S.PostReview(r.Context(), u, id, ReviewInput{req.ReviewerKind, req.Verdict, req.Objectives, req.Summary})
	if fail(w, err) {
		return
	}
	var total int
	if err := h.S.DB.WithContext(r.Context()).Raw(`SELECT jsonb_array_length(v.manifest->'objectives')
		FROM submissions s JOIN attempts a ON a.id = s.attempt_id JOIN kata_versions v ON v.id = a.kata_version_id
		WHERE s.id = ?`, id).Scan(&total).Error; fail(w, err) {
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, newReviewView(rev, u.Handle, total))
}

// KataAttempts: GET /api/v1/katas/{owner}/{name}/attempts.
func (h *Handlers) KataAttempts(w http.ResponseWriter, r *http.Request) {
	bad := func(msg string) { httpx.Error(w, http.StatusBadRequest, "bad_request", msg) }
	repo, _, _, ok := katas.Find(w, r, h.S.Repos) // hidden katas 404, old names redirect
	if !ok {
		return
	}
	where, args := "a.kata_id = ?", []any{repo.ID}
	if a := r.URL.Query().Get("after"); a != "" {
		id, err := uuid.Parse(a)
		if err != nil {
			bad("after must be an attempt id")
			return
		}
		where += " AND a.id < ?"
		args = append(args, id)
	}
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > 100 {
			bad("limit must be 1 to 100")
			return
		}
		limit = n
	}
	var counts struct{ Started, Passed int }
	if err := h.S.DB.WithContext(r.Context()).Raw(`SELECT count(*) AS started,
		count(*) FILTER (WHERE passed_at IS NOT NULL) AS passed FROM attempts WHERE kata_id = ?`, repo.ID).
		Scan(&counts).Error; fail(w, err) {
		return
	}
	rows, err := h.rows(r, where, "a.id DESC", limit, 0, args...)
	if err == nil {
		var items []Item
		if items, err = h.items(r, rows); err == nil {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{"started": counts.Started, "passed": counts.Passed, "attempts": items})
			return
		}
	}
	fail(w, err)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// requestRows lists review requests matching where (over rr, kr), newest first, at most limit.
func (h *Handlers) requestRows(r *http.Request, where string, limit int, args ...any) ([]RequestItem, error) {
	var rows []struct {
		ReviewRequest
		Learner, AttemptName, KataOwner, KataName, KataTitle string
		SubmissionNumber                                     int
	}
	if err := h.S.DB.WithContext(r.Context()).Raw(`SELECT rr.*, lu.handle AS learner, ar.name AS attempt_name,
			s.number AS submission_number, COALESCE(ku.handle, ?) AS kata_owner, kr.name AS kata_name,
			v.manifest->>'title' AS kata_title
		FROM review_requests rr
		JOIN submissions s ON s.id = rr.submission_id
		JOIN attempts a ON a.id = rr.attempt_id
		JOIN kata_versions v ON v.id = a.kata_version_id
		JOIN repositories ar ON ar.id = rr.attempt_id
		JOIN users lu ON lu.id = rr.requester_id
		JOIN repositories kr ON kr.id = rr.kata_id
		LEFT JOIN users ku ON ku.id = kr.owner_id
		WHERE `+where+` ORDER BY rr.id DESC LIMIT ?`, append(append([]any{repos.PlatformOwner}, args...), limit)...).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := []RequestItem{}
	for i := range rows {
		x := &rows[i]
		out = append(out, RequestItem{RequestView: *newRequestView(&x.ReviewRequest), Learner: x.Learner,
			Attempt:    RequestAttempt{x.AttemptID, x.AttemptName},
			Submission: RequestSubmission{x.SubmissionID, x.SubmissionNumber},
			Kata:       RequestKata{x.KataOwner, x.KataName, x.KataTitle}})
	}
	return out, nil
}

// requestPage answers {"items", "next"} of the requests matching where, paged by ?after (a request
// id) and ?limit (1 to 100, default 50); next is the last item's id when more follow, else null.
func (h *Handlers) requestPage(w http.ResponseWriter, r *http.Request, where string, args ...any) {
	bad := func(msg string) { httpx.Error(w, http.StatusBadRequest, "bad_request", msg) }
	if a := r.URL.Query().Get("after"); a != "" {
		id, err := uuid.Parse(a)
		if err != nil {
			bad("after must be a review request id")
			return
		}
		where += " AND rr.id < ?"
		args = append(args, id)
	}
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > 100 {
			bad("limit must be 1 to 100")
			return
		}
		limit = n
	}
	items, err := h.requestRows(r, where, limit+1, args...)
	if fail(w, err) {
		return
	}
	var next *uuid.UUID
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next": next})
}

// requestItem answers the single request id with status.
func (h *Handlers) requestItem(w http.ResponseWriter, r *http.Request, status int, id uuid.UUID) {
	items, err := h.requestRows(r, "rr.id = ?", 1, id)
	if err == nil && len(items) == 0 {
		err = ErrNotFound
	}
	if !fail(w, err) {
		httpx.WriteJSON(w, status, items[0])
	}
}

// RequestHandler: POST /api/v1/submissions/{id}/review-requests; 201 when opened, 200 when an open
// request already existed.
func (h *Handlers) RequestHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if r.ContentLength != 0 { // the message is optional, and so is the body
		if err := httpx.ReadJSON(w, r, &req); err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
	}
	u, _ := identity.UserFrom(r.Context())
	rr, created, err := h.S.Request(r.Context(), u, id, req.Message)
	if fail(w, err) {
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	h.requestItem(w, r, status, rr.ID)
}

// WithdrawHandler: DELETE /api/v1/review-requests/{id}.
func (h *Handlers) WithdrawHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	u, _ := identity.UserFrom(r.Context())
	if _, err := h.S.Withdraw(r.Context(), u, id); !fail(w, err) {
		h.requestItem(w, r, http.StatusOK, id)
	}
}

// KataRequests: GET /api/v1/katas/{owner}/{name}/review-requests?state=open|answered|withdrawn|all.
func (h *Handlers) KataRequests(w http.ResponseWriter, r *http.Request) {
	repo, _, _, ok := katas.Find(w, r, h.S.Repos) // hidden katas 404, old names redirect
	if !ok {
		return
	}
	where, args := "rr.kata_id = ?", []any{repo.ID}
	switch st := r.URL.Query().Get("state"); st {
	case "", RequestOpen:
		where, args = where+" AND rr.state = ?", append(args, RequestOpen)
	case RequestAnswered, RequestWithdrawn:
		where, args = where+" AND rr.state = ?", append(args, st)
	case "all":
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "state must be open, answered, withdrawn or all")
		return
	}
	h.requestPage(w, r, where, args...)
}

// MyRequests: GET /api/v1/review-requests?for=me, the open requests at every kata the caller may write.
func (h *Handlers) MyRequests(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("for") != "me" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "for must be me")
		return
	}
	u, _ := identity.UserFrom(r.Context())
	// repos.CanWrite in SQL: the owner of a user kata, an admin for a platform kata.
	h.requestPage(w, r, "rr.state = ? AND (kr.owner_id = ? OR (kr.owner_id IS NULL AND ?))",
		RequestOpen, u.ID, u.Role == identity.RoleAdmin)
}
