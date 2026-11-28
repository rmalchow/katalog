package katas

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas/katacheck"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// The admin AI area's endpoints (kata-checks design.md Decisions 11, 16 and 22), all behind
// identity.RequireAdmin: overview, the cross-kind submissions list and detail, release and re-check.

// AdminAiSubject is what an admin AI item is about.
type AdminAiSubject struct {
	Kata       CheckKata           `json:"kata"`
	Version    *string             `json:"version"`
	Commit     *string             `json:"commit"`
	Attempt    *AdminAttemptRef    `json:"attempt"`
	Submission *AdminSubmissionRef `json:"submission"`
	Learner    *string             `json:"learner"`
}

type AdminAttemptRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type AdminSubmissionRef struct {
	ID     uuid.UUID `json:"id"`
	Number int       `json:"number"`
}

// AdminAiItem is one row of GET /api/v1/admin/ai/submissions: a kata check or a platform review.
type AdminAiItem struct {
	Kind       string         `json:"kind"` // kata_check | review
	ID         uuid.UUID      `json:"id"`
	Subject    AdminAiSubject `json:"subject"`
	Status     string         `json:"status"`
	Flagged    bool           `json:"flagged"`
	Trigger    string         `json:"trigger"`
	Counts     any            `json:"counts"` // katacheck.Counts, or {met, total} for a review
	WaitReason *string        `json:"waitReason"`
	CreatedAt  time.Time      `json:"createdAt"`
	FinishedAt *time.Time     `json:"finishedAt"`
}

// ReviewFilter narrows the review side of the submissions list.
type ReviewFilter struct {
	Statuses []string // pending | failed | needs_work | passed; empty: all
	Flagged  bool
	Q        string // prefix of the kata owner, kata name or learner handle, case-insensitive
	From, To *time.Time
	Limit    int // the caller needs at most this many, newest first
}

// ReviewItems is the review side of the admin AI submissions list, implemented by attempts.Service
// over ai_jobs of kind review and their stored reviews.
type ReviewItems interface {
	AdminReviewItems(ctx context.Context, f ReviewFilter) ([]AdminAiItem, int64, error)
	// AdminReviewItem returns the item and its review view; nil item when there is none.
	AdminReviewItem(ctx context.Context, id uuid.UUID) (*AdminAiItem, any, error)
}

// UseReviewItems hands over the review side of the admin submissions list.
func (s *Service) UseReviewItems(r ReviewItems) { s.reviewItems = r }

var kataStatuses = []string{"pending", "held", "ok", "advice", "flagged", "failed"}
var reviewStatuses = []string{"pending", "failed", "needs_work", "passed"}

// kataItemSQL selects kata check items with their derived status (Decision 22).
const kataItemSQL = `SELECT * FROM (SELECT c.id, c.kata_id, r.name, COALESCE(ou.handle, @platform) AS owner, c.trigger,
	c.commit_sha, c.outcome, c.findings::text AS findings, c.created_at, c.finished_at, c.version_id,
	v.major, v.minor, v.patch, v.state AS v_state,
	CASE WHEN c.outcome IS NULL AND j.state IN ('queued', 'running', 'done') THEN 'pending'
	     WHEN c.outcome IS NULL THEN 'failed'
	     WHEN v.state = 'held' AND c.outcome = 'flagged' AND NOT EXISTS (SELECT 1 FROM kata_checks c2
	          WHERE c2.version_id = c.version_id AND c2.outcome IS NOT NULL AND c2.finished_at > c.finished_at) THEN 'held'
	     ELSE c.outcome END AS status
	FROM kata_checks c JOIN repositories r ON r.id = c.kata_id LEFT JOIN users ou ON ou.id = r.owner_id
	LEFT JOIN kata_versions v ON v.id = c.version_id LEFT JOIN ai_jobs j ON j.id = c.job_id) x`

type kataItemRow struct {
	ID         uuid.UUID
	KataID     uuid.UUID
	Name       string
	Owner      string
	Trigger    string
	CommitSHA  string
	Outcome    *string
	Findings   string
	CreatedAt  time.Time
	FinishedAt *time.Time
	VersionID  *uuid.UUID
	Major      *int
	Minor      *int
	Patch      *int
	VState     *string
	Status     string
}

func (r kataItemRow) item(ready bool, reason string) AdminAiItem {
	commit := r.CommitSHA
	it := AdminAiItem{Kind: KindKataCheck, ID: r.ID, Status: r.Status, Trigger: r.Trigger, CreatedAt: r.CreatedAt,
		FinishedAt: r.FinishedAt, Flagged: r.Outcome != nil && *r.Outcome == katacheck.OutcomeFlagged,
		Subject: AdminAiSubject{Kata: CheckKata{ID: r.KataID, Owner: r.Owner, Name: r.Name}, Commit: &commit},
		Counts:  katacheck.Count(findingsOf(r.Findings))}
	if r.Major != nil {
		tag := Semver{*r.Major, *r.Minor, *r.Patch}.String()
		it.Subject.Version = &tag
	}
	if r.VState != nil && *r.VState == StatePendingCheck {
		var latest *checkRow
		if r.Outcome == nil {
			st := "queued"
			if r.Status == "failed" {
				st = "failed"
			}
			latest = &checkRow{JobState: &st}
		}
		it.WaitReason = waitReason(*r.VState, latest, ready, reason)
	}
	return it
}

// itemQuery is a parsed submissions query.
type itemQuery struct {
	kind          string
	statuses      []string
	flagged       bool
	q             string
	from, to      *time.Time
	offset, limit int
}

func parseItemQuery(w http.ResponseWriter, r *http.Request) (itemQuery, bool) {
	q := r.URL.Query()
	iq := itemQuery{kind: q.Get("kind"), statuses: q["status"], flagged: q.Get("flagged") == "true", q: strings.TrimSpace(q.Get("q"))}
	if iq.kind != "" && iq.kind != KindKataCheck && iq.kind != "review" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "kind must be kata_check or review")
		return iq, false
	}
	for _, s := range iq.statuses {
		if !contains(kataStatuses, s) && !contains(reviewStatuses, s) {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "unknown status "+s)
			return iq, false
		}
	}
	for _, p := range []struct {
		key string
		dst **time.Time
		add int
	}{{"from", &iq.from, 0}, {"to", &iq.to, 1}} {
		if v := q.Get(p.key); v != "" {
			t, err := time.Parse("2006-01-02", v)
			if err != nil {
				httpx.Error(w, http.StatusBadRequest, "bad_request", p.key+" must be a date like 2026-11-28")
				return iq, false
			}
			t = t.AddDate(0, 0, p.add) // to is inclusive: before the next day
			*p.dst = &t
		}
	}
	var ok bool
	iq.offset, iq.limit, ok = pageParams(w, r)
	return iq, ok
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// kataItems lists kata check items matching iq: at most limit rows, and the total.
func (s *Service) kataItems(ctx context.Context, db *gorm.DB, iq itemQuery, limit int) ([]AdminAiItem, int64, error) {
	where, args := []string{"TRUE"}, map[string]any{"platform": repos.PlatformOwner}
	if len(iq.statuses) > 0 {
		var st []string
		for _, x := range iq.statuses {
			if contains(kataStatuses, x) {
				st = append(st, x)
			}
		}
		if len(st) == 0 {
			return []AdminAiItem{}, 0, nil
		}
		where, args["statuses"] = append(where, "status IN @statuses"), st
	}
	if iq.flagged {
		where = append(where, "outcome = 'flagged'")
	}
	if iq.q != "" {
		where, args["q"] = append(where, "(lower(owner) LIKE @q OR lower(name) LIKE @q)"), strings.ToLower(iq.q)+"%"
	}
	if iq.from != nil {
		where, args["from"] = append(where, "created_at >= @from"), *iq.from
	}
	if iq.to != nil {
		where, args["to"] = append(where, "created_at < @to"), *iq.to
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := db.WithContext(ctx).Raw("SELECT count(*) FROM ("+kataItemSQL+" WHERE "+cond+") y", args).Scan(&total).Error; err != nil {
		return nil, 0, err
	}
	args["limit"] = limit
	var rows []kataItemRow
	if err := db.WithContext(ctx).Raw(kataItemSQL+" WHERE "+cond+" ORDER BY created_at DESC, id DESC LIMIT @limit", args).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	ready, reason := s.readiness(ctx)
	out := make([]AdminAiItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.item(ready, reason))
	}
	return out, total, nil
}

// items merges both kinds newest first and pages them.
func (s *Service) items(ctx context.Context, iq itemQuery) ([]AdminAiItem, int64, error) {
	db := s.DB.WithContext(ctx)
	need := iq.offset + iq.limit
	var all []AdminAiItem
	var total int64
	if iq.kind == "" || iq.kind == KindKataCheck {
		ks, n, err := s.kataItems(ctx, db, iq, need)
		if err != nil {
			return nil, 0, err
		}
		all, total = append(all, ks...), total+n
	}
	if (iq.kind == "" || iq.kind == "review") && s.reviewItems != nil {
		f := ReviewFilter{Flagged: iq.flagged, Q: iq.q, From: iq.from, To: iq.to, Limit: need}
		skip := false
		if len(iq.statuses) > 0 {
			for _, x := range iq.statuses {
				if contains(reviewStatuses, x) {
					f.Statuses = append(f.Statuses, x)
				}
			}
			skip = len(f.Statuses) == 0
		}
		if !skip {
			rs, n, err := s.reviewItems.AdminReviewItems(ctx, f)
			if err != nil {
				return nil, 0, err
			}
			all, total = append(all, rs...), total+n
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if !all[i].CreatedAt.Equal(all[j].CreatedAt) {
			return all[i].CreatedAt.After(all[j].CreatedAt)
		}
		return all[i].ID.String() > all[j].ID.String()
	})
	if iq.offset >= len(all) {
		return []AdminAiItem{}, total, nil
	}
	return all[iq.offset:min(len(all), need)], total, nil
}

func (s *Service) publishedKatas(ctx context.Context) (int64, error) {
	var n int64
	err := s.DB.WithContext(ctx).Model(&Kata{}).Where("latest_version_id IS NOT NULL").Count(&n).Error
	return n, err
}

// AdminSubmissions: GET /api/v1/admin/ai/submissions.
func (h *Handlers) AdminSubmissions(w http.ResponseWriter, r *http.Request) {
	iq, ok := parseItemQuery(w, r)
	if !ok {
		return
	}
	items, total, err := h.S.items(r.Context(), iq)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	pk, err := h.S.publishedKatas(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	var next *int
	if int64(iq.offset+len(items)) < total {
		n := iq.offset + len(items)
		next = &n
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "nextOffset": next, "publishedKatas": pk})
}

// adminDetail is an item plus its check (with the version's state) or its review (Decision 7).
type adminDetail struct {
	AdminAiItem
	Check        *CheckView        `json:"check,omitempty"`
	VersionState *VersionStateView `json:"versionState,omitempty"`
	Review       any               `json:"review,omitempty"`
}

// AdminSubmission: GET /api/v1/admin/ai/submissions/{kind}/{id}.
func (h *Handlers) AdminSubmission(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	ctx := r.Context()
	switch r.PathValue("kind") {
	case KindKataCheck:
		db := h.S.DB.WithContext(ctx)
		var rows []kataItemRow
		if err := db.Raw(kataItemSQL+" WHERE id = @id", map[string]any{"platform": repos.PlatformOwner, "id": id}).
			Scan(&rows).Error; err != nil {
			httpx.Internal(w, err)
			return
		}
		checks, err := loadChecks(ctx, db, "c.id = ?", id)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if len(rows) == 0 || len(checks) == 0 {
			httpx.NotFound(w, r)
			return
		}
		hd, err := h.S.header(ctx, db)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		cv := hd.view(checks[0])
		httpx.WriteJSON(w, http.StatusOK, adminDetail{AdminAiItem: rows[0].item(hd.ready, hd.reason), Check: &cv,
			VersionState: cv.VersionState})
	case "review":
		if h.S.reviewItems == nil {
			httpx.NotFound(w, r)
			return
		}
		it, rev, err := h.S.reviewItems.AdminReviewItem(ctx, id)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if it == nil {
			httpx.NotFound(w, r)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, adminDetail{AdminAiItem: *it, Review: rev})
	default:
		httpx.NotFound(w, r)
	}
}

// AdminOverview: GET /api/v1/admin/ai/overview.
func (h *Handlers) AdminOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	d := h.S.checksFor()
	out := map[string]any{"checksWaiting": map[string]any{"total": 0, "items": []AdminAiItem{}}, "flagged": []AdminAiItem{},
		"spend": nil, "status": nil}
	if d != nil {
		spend, status, err := d.ai.Overview(ctx)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		out["spend"], out["status"] = spend, status
	}
	waiting, n, err := h.S.items(ctx, itemQuery{kind: KindKataCheck, statuses: []string{"pending"}, limit: 5})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	var pending int64
	if err := h.S.DB.WithContext(ctx).Model(&KataVersion{}).Where("state = ?", StatePendingCheck).Count(&pending).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	_ = n
	out["checksWaiting"] = map[string]any{"total": pending, "items": waiting}
	held, _, err := h.S.items(ctx, itemQuery{kind: KindKataCheck, statuses: []string{"held"}, limit: 5})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	flagged := held
	if h.S.reviewItems != nil {
		rs, _, err := h.S.reviewItems.AdminReviewItems(ctx, ReviewFilter{Flagged: true, Limit: 5})
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		flagged = append(flagged, rs...)
		sort.SliceStable(flagged, func(i, j int) bool { return flagged[i].CreatedAt.After(flagged[j].CreatedAt) })
		if len(flagged) > 5 {
			flagged = flagged[:5]
		}
	}
	out["flagged"] = flagged
	httpx.WriteJSON(w, http.StatusOK, out)
}

// adminVersion resolves {owner}/{name}/versions/{version} for an admin: any kata, any visibility.
func (h *Handlers) adminVersion(w http.ResponseWriter, r *http.Request) (*repos.Repository, *KataVersion, bool) {
	segment := identity.NormalizeHandle(r.PathValue("owner"))
	repo, err := h.S.Repos.Lookup(r.Context(), segment, r.PathValue("name"))
	if err == nil && repo.Kind != repos.KindKata {
		err = ErrNotFound
	}
	if fail(w, err) {
		return nil, nil, false
	}
	sv, err := ParseVersion(r.PathValue("version"))
	if err != nil {
		httpx.NotFound(w, r)
		return nil, nil, false
	}
	var v KataVersion
	if err := h.S.DB.WithContext(r.Context()).Take(&v, "kata_id = ? AND major = ? AND minor = ? AND patch = ?",
		repo.ID, sv.Major, sv.Minor, sv.Patch).Error; fail(w, err) {
		return nil, nil, false
	}
	return repo, &v, true
}

// ReleaseVersion: POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/release, body {} or
// {"note": "…"}; a pending or held version becomes published (Decision 11).
func (h *Handlers) ReleaseVersion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Note *string `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &body); err != nil && err.Error() != "request body is empty" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if body.Note != nil {
		if t := strings.TrimSpace(*body.Note); t == "" {
			body.Note = nil
		} else if utf8.RuneCountInString(t) > 500 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "note must be at most 500 characters")
			return
		} else {
			body.Note = &t
		}
	}
	repo, v, ok := h.adminVersion(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	admin, _ := identity.UserFrom(ctx)
	err := h.S.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur KataVersion
		if err := tx.Select("id", "state").Take(&cur, "id = ?", v.ID).Error; err != nil {
			return err
		}
		if cur.State == StatePublished {
			return &checkError{http.StatusConflict, "not_held", "The version is already published."}
		}
		var finished int64
		if err := tx.Table("kata_checks").Where("version_id = ? AND outcome IS NOT NULL", v.ID).Count(&finished).Error; err != nil {
			return err
		}
		if err := h.S.setVersionState(ctx, tx, v.ID, StatePublished,
			stateOpts{unchecked: finished == 0, release: &release{by: admin.ID, note: body.Note}}); err != nil {
			return err
		}
		return notifyVersion(ctx, tx, v.ID, eventReleased, 0, 0)
	})
	if failCheck(w, err) {
		return
	}
	var fresh KataVersion
	if err := h.S.DB.WithContext(ctx).Take(&fresh, "id = ?", v.ID).Error; fail(w, err) {
		return
	}
	items, err := h.S.versionItems(ctx, h.S.DB, repo, []KataVersion{fresh}, true)
	if fail(w, err) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, items[0])
}

// Recheck: POST /api/v1/admin/kata-checks/recheck, body {} or {"katas": [...]} (Decision 16).
func (h *Handlers) Recheck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Katas *[]string `json:"katas"`
	}
	if err := httpx.ReadJSON(w, r, &body); err != nil && err.Error() != "request body is empty" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if body.Katas != nil && (len(*body.Katas) < 1 || len(*body.Katas) > 100) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "katas must list 1 to 100 katas")
		return
	}
	ctx := r.Context()
	admin, _ := identity.UserFrom(ctx)
	d, _, on, err := h.S.checkSettings(ctx, h.S.DB)
	if failCheck(w, err) {
		return
	}
	if !on {
		failCheck(w, errChecksOff())
		return
	}
	var ids []uuid.UUID
	if body.Katas != nil {
		for _, ref := range *body.Katas {
			owner, name, _ := strings.Cut(ref, "/")
			repo, err := h.S.Repos.Lookup(ctx, identity.NormalizeHandle(owner), name)
			if err != nil || repo.Kind != repos.KindKata {
				if err == nil || errors.Is(err, repos.ErrNotFound) {
					httpx.Error(w, http.StatusNotFound, "not_found", "kata "+ref+" not found")
					return
				}
				httpx.Internal(w, err)
				return
			}
			ids = append(ids, repo.ID)
		}
	}
	queued, skipped := 0, 0
	err = h.S.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&Kata{}).Where("latest_version_id IS NOT NULL")
		if ids != nil {
			q = q.Where("id IN ?", ids)
		}
		var ks []Kata
		if err := q.Order("created_at").Find(&ks).Error; err != nil {
			return err
		}
		for _, k := range ks {
			var active int64
			if err := tx.Raw(`SELECT count(*) FROM kata_checks c JOIN ai_jobs j ON j.id = c.job_id
				WHERE c.version_id = ? AND j.state IN ('queued', 'running')`, *k.LatestVersionID).Scan(&active).Error; err != nil {
				return err
			}
			if active > 0 {
				skipped++
				continue
			}
			var repo repos.Repository
			if err := tx.Take(&repo, "id = ?", k.ID).Error; err != nil {
				return err
			}
			ref, err := Ref(ctx, tx, &repo)
			if err != nil {
				return err
			}
			var v KataVersion
			if err := tx.Select("id", "commit_sha").Take(&v, "id = ?", *k.LatestVersionID).Error; err != nil {
				return err
			}
			vid, aid := v.ID, admin.ID
			if _, err := h.S.queueCheck(ctx, tx, d, checkRequest{repo: &repo, ref: ref, trigger: TriggerRecheck,
				versionID: &vid, commit: v.CommitSHA, requestedBy: &aid, jobUser: &aid, batch: true}); err != nil {
				return err
			}
			queued++
		}
		return nil
	})
	if failCheck(w, err) {
		return
	}
	if queued > 0 {
		d.ai.Poke()
	}
	batch, err := d.ai.WillBatch(ctx, h.S.DB, provider.TaskKataCheck)
	if failCheck(w, err) {
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"queued": queued, "skipped": skipped, "batch": batch})
}
