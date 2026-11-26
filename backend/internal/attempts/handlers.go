package attempts

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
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
	switch {
	case err == nil:
		return false
	case errors.As(err, &bad):
		httpx.Error(w, http.StatusBadRequest, "bad_request", bad.Msg)
	case errors.As(err, &inv):
		httpx.Error(w, http.StatusBadRequest, "invalid_review", inv.Msg)
	case errors.Is(err, ErrNotFound), errors.Is(err, repos.ErrNotFound):
		httpx.NotFound(w, nil)
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, "forbidden", "not allowed")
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
	ID                           uuid.UUID
	Learner, KataOwner, KataName string
	Major, Minor, Patch          int
	Manifest                     []byte
	Name, Status                 string
	ObjectivesMet                int
	StartedAt, LastActivityAt    time.Time
	PassedAt                     *time.Time
	SubmissionCount              int
}

// rows lists attempts matching where (over a, ar, kr), newest activity first unless order is set.
func (h *Handlers) rows(r *http.Request, where, order string, limit int, args ...any) ([]itemRow, error) {
	var out []itemRow
	err := h.S.DB.WithContext(r.Context()).Raw(`SELECT a.id, lu.handle AS learner, COALESCE(ku.handle, ?) AS kata_owner,
			kr.name AS kata_name, v.major, v.minor, v.patch, v.manifest, ar.name, a.status, a.objectives_met,
			a.created_at AS started_at, GREATEST(a.updated_at, ar.pushed_at) AS last_activity_at, a.passed_at,
			(SELECT count(*) FROM submissions s WHERE s.attempt_id = a.id) AS submission_count
		FROM attempts a
		JOIN repositories ar ON ar.id = a.id
		JOIN users lu ON lu.id = ar.owner_id
		JOIN repositories kr ON kr.id = a.kata_id
		LEFT JOIN users ku ON ku.id = kr.owner_id
		JOIN kata_versions v ON v.id = a.kata_version_id
		WHERE `+where+` ORDER BY `+order+` LIMIT ?`, append(append([]any{repos.PlatformOwner}, args...), limit)...).
		Scan(&out).Error
	return out, err
}

const byActivity = "GREATEST(a.updated_at, ar.pushed_at) DESC, a.id DESC"

func (h *Handlers) item(row *itemRow, m *manifest.Manifest) Item {
	return Item{ID: row.ID, Learner: row.Learner, Kata: KataRef{Owner: row.KataOwner, Name: row.KataName, Title: m.Title,
		Languages: nonNil(m.Languages), Tools: nonNil(m.Tools)},
		Version: katas.Semver{Major: row.Major, Minor: row.Minor, Patch: row.Patch}.String(),
		Name:    row.Name, Branch: "main", CloneURL: h.S.Repos.CloneURL(row.Learner, row.Name),
		Status: Status(row.Status), Progress: Progress{row.ObjectivesMet, len(m.Objectives)},
		StartedAt: row.StartedAt, LastActivityAt: row.LastActivityAt, PassedAt: row.PassedAt,
		SubmissionCount: row.SubmissionCount}
}

func (h *Handlers) items(r *http.Request, rows []itemRow) ([]Item, error) {
	out := []Item{}
	for i := range rows {
		var m manifest.Manifest
		if err := json.Unmarshal(rows[i].Manifest, &m); err != nil {
			return nil, err
		}
		out = append(out, h.item(&rows[i], &m))
	}
	return out, nil
}

// detail builds the detail view of attempt id; ErrNotFound when it does not exist.
func (h *Handlers) detail(r *http.Request, id uuid.UUID) (*Detail, error) {
	rows, err := h.rows(r, "a.id = ?", "a.id", 1, id)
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
	d := &Detail{Item: h.item(&rows[0], &m), Objectives: []ObjectiveStatus{}, Submissions: []SubmissionView{}}

	db := h.S.DB.WithContext(r.Context())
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
	for _, s := range subs {
		dec := deciding(bySub[s.ID])
		views := []ReviewView{}
		for i := range bySub[s.ID] {
			v := newReviewView(&bySub[s.ID][i], handles[bySub[s.ID][i].ReviewerID], len(m.Objectives))
			v.Deciding = dec != nil && dec.ID == bySub[s.ID][i].ID
			views = append(views, v)
		}
		d.Submissions = append(d.Submissions, newSubmissionView(&s, views))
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
	return d, nil
}

// StartHandler: POST /api/v1/attempts.
func (h *Handlers) StartHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kata    string `json:"kata"`
		Version string `json:"version"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	u, _ := identity.UserFrom(r.Context())
	a, err := h.S.Start(r.Context(), u, req.Kata, req.Version)
	if fail(w, err) {
		return
	}
	d, err := h.detail(r, a.ID)
	if !fail(w, err) {
		httpx.WriteJSON(w, http.StatusCreated, d)
	}
}

// List: GET /api/v1/attempts?state=open|completed, the caller's own.
func (h *Handlers) List(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	where := "ar.owner_id = ?"
	switch r.URL.Query().Get("state") {
	case "":
	case "open":
		where += " AND a.passed_at IS NULL"
	case "completed":
		where += " AND a.passed_at IS NOT NULL"
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "state must be open or completed")
		return
	}
	// ponytail: no paging; a learner has dozens of attempts. Add after/limit when one has thousands.
	rows, err := h.rows(r, where, byActivity, 100000, u.ID)
	if err == nil {
		var items []Item
		if items, err = h.items(r, rows); err == nil {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{"attempts": items})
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
	u, _ := identity.UserFrom(r.Context())
	bad := func(msg string) { httpx.Error(w, http.StatusBadRequest, "bad_request", msg) }
	repo, err := h.S.Repos.Lookup(r.Context(), identity.NormalizeHandle(r.PathValue("owner")), r.PathValue("name"))
	if err == nil && (repo.Kind != repos.KindKata || (repo.Visibility == repos.VisibilityPrivate && !repos.CanWrite(u, repo))) {
		err = ErrNotFound
	}
	if fail(w, err) {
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
	rows, err := h.rows(r, where, "a.id DESC", limit, args...)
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
