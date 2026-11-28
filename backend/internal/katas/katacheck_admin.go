package katas

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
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
	HoldReason *string        `json:"holdReason"` // kata check of outcome flagged: safety | quality
	// Acknowledged is an admin's acknowledgement of the held version (held-acknowledge Decision 1);
	// UsedFor the checks that reused this kata check's result (Decision 4). Both kata checks only.
	Acknowledged *VersionRelease `json:"acknowledged,omitempty"`
	UsedFor      []CheckRef      `json:"usedFor,omitempty"`
	CreatedAt    time.Time       `json:"createdAt"`
	FinishedAt   *time.Time      `json:"finishedAt"`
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

var kataStatuses = []string{"pending", "held", "acknowledged", "ok", "advice", "flagged", "failed"}
var reviewStatuses = []string{"pending", "failed", "needs_work", "passed"}

// kataItemSQL selects kata check items with their derived status (Decision 22). A check that reuses
// another's result is not an item of its own (held-acknowledge Decision 4): its original stands for
// both, taking the version of its newest reuse (rep) when it has none itself, so a dry run whose result
// held a version shows as that held version. A held version an admin acknowledged has the status
// acknowledged instead of held (Decision 1).
const kataItemSQL = `SELECT * FROM (SELECT c.id, c.kata_id, r.name, COALESCE(ou.handle, @platform) AS owner, c.trigger,
	c.commit_sha, c.outcome, c.findings::text AS findings, c.created_at, c.finished_at, rep.version_id,
	v.major, v.minor, v.patch, v.state AS v_state,
	v.acknowledged_at AS ack_at, v.acknowledge_note AS ack_note, au.handle AS ack_handle,
	CASE WHEN c.outcome IS NULL AND j.state IN ('queued', 'running', 'done') THEN 'pending'
	     WHEN c.outcome IS NULL THEN 'failed'
	     WHEN v.state = 'held' AND c.outcome = 'flagged' AND NOT EXISTS (SELECT 1 FROM kata_checks c2
	          WHERE c2.version_id = rep.version_id AND c2.outcome IS NOT NULL AND c2.finished_at > rep.finished_at)
	          THEN CASE WHEN v.acknowledged_at IS NOT NULL THEN 'acknowledged' ELSE 'held' END
	     ELSE c.outcome END AS status
	FROM kata_checks c JOIN repositories r ON r.id = c.kata_id LEFT JOIN users ou ON ou.id = r.owner_id
	LEFT JOIN LATERAL (SELECT c3.version_id, c3.finished_at FROM kata_checks c3
		WHERE (c3.id = c.id OR c3.reused_from = c.id) AND c3.version_id IS NOT NULL
		ORDER BY (c3.id = c.id) DESC, c3.created_at DESC, c3.id DESC LIMIT 1) rep ON TRUE
	LEFT JOIN kata_versions v ON v.id = rep.version_id
	LEFT JOIN users au ON au.id = v.acknowledged_by
	LEFT JOIN ai_jobs j ON j.id = c.job_id
	WHERE c.reused_from IS NULL) x`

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
	AckAt      *time.Time
	AckNote    *string
	AckHandle  *string
	Status     string
}

func (r kataItemRow) item(ready bool, reason string) AdminAiItem {
	commit := r.CommitSHA
	fs := findingsOf(r.Findings)
	it := AdminAiItem{Kind: KindKataCheck, ID: r.ID, Status: r.Status, Trigger: r.Trigger, CreatedAt: r.CreatedAt,
		FinishedAt: r.FinishedAt, Flagged: r.Outcome != nil && *r.Outcome == katacheck.OutcomeFlagged,
		Subject: AdminAiSubject{Kata: CheckKata{ID: r.KataID, Owner: r.Owner, Name: r.Name}, Commit: &commit},
		Counts:  katacheck.Count(fs)}
	if r.Outcome != nil {
		it.HoldReason = katacheck.HoldReason(*r.Outcome, fs)
	}
	if r.Major != nil {
		tag := Semver{*r.Major, *r.Minor, *r.Patch}.String()
		it.Subject.Version = &tag
	}
	if r.AckAt != nil && r.VState != nil && *r.VState == StateHeld {
		it.Acknowledged = &VersionRelease{At: *r.AckAt, By: HandleRef{Handle: r.AckHandle}, Note: r.AckNote}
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
	acknowledged  bool // also list acknowledged held versions (held-acknowledge Decision 2)
	q             string
	from, to      *time.Time
	offset, limit int
}

func parseItemQuery(w http.ResponseWriter, r *http.Request) (itemQuery, bool) {
	q := r.URL.Query()
	iq := itemQuery{kind: q.Get("kind"), statuses: q["status"], flagged: q.Get("flagged") == "true", q: strings.TrimSpace(q.Get("q")),
		acknowledged: q.Get("acknowledged") == "true"}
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
	if !iq.acknowledged && !contains(iq.statuses, "acknowledged") {
		where = append(where, "status <> 'acknowledged'") // out of the way until asked for (Decision 2)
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
	if err := itemReuses(ctx, db, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// itemReuses fills UsedFor of the kata check items in its with one query (held-acknowledge Decision 4).
func itemReuses(ctx context.Context, db *gorm.DB, its []AdminAiItem) error {
	ids := []uuid.UUID{}
	at := map[uuid.UUID]int{}
	for i := range its {
		if its[i].Kind == KindKataCheck {
			ids, at[its[i].ID] = append(ids, its[i].ID), i
		}
	}
	if len(ids) == 0 {
		return nil
	}
	vs := make([]CheckView, len(ids))
	for i, id := range ids {
		vs[i].ID = id
	}
	if err := attachReuse(ctx, db, vs); err != nil {
		return err
	}
	for _, v := range vs {
		if len(v.UsedFor) > 0 {
			its[at[v.ID]].UsedFor = v.UsedFor
		}
	}
	return nil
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
	var next *int
	if int64(iq.offset+len(items)) < total {
		n := iq.offset + len(items)
		next = &n
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "nextOffset": next})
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
		// A reuse's id (an older link, a notification) shows its original (held-acknowledge Decision 4).
		var orig []uuid.UUID
		if err := db.Raw(`SELECT reused_from FROM kata_checks WHERE id = ? AND reused_from IS NOT NULL`, id).
			Scan(&orig).Error; err != nil {
			httpx.Internal(w, err)
			return
		}
		if len(orig) > 0 {
			id = orig[0]
		}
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
		cvs := []CheckView{hd.view(checks[0])}
		if err := attachReuse(ctx, db, cvs); err != nil {
			httpx.Internal(w, err)
			return
		}
		cv := cvs[0]
		it := rows[0].item(hd.ready, hd.reason)
		if len(cv.UsedFor) > 0 {
			it.UsedFor = cv.UsedFor
		}
		vs := cv.VersionState
		if vs == nil && rows[0].VersionID != nil {
			// The version came from a reuse: its newest reuse of that version carries the version's state.
			reuse, err := loadChecks(ctx, db, "c.reused_from = ? AND c.version_id = ? ORDER BY c.created_at DESC, c.id DESC LIMIT 1",
				id, *rows[0].VersionID)
			if err != nil {
				httpx.Internal(w, err)
				return
			}
			if len(reuse) > 0 {
				vs = hd.view(reuse[0]).VersionState
			}
		}
		httpx.WriteJSON(w, http.StatusOK, adminDetail{AdminAiItem: it, Check: &cv, VersionState: vs})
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
	note, ok := readAdminNote(w, r)
	if !ok {
		return
	}
	body := struct{ Note *string }{note}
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
		return notifyVersion(ctx, tx, v.ID, eventReleased, 0, 0, "")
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

// RecheckKata: POST /api/v1/admin/katas/{owner}/{name}/recheck queues a check of the kata's latest version
// (drop-bulk-recheck design.md Decision 2; the bulk re-check of every kata is gone). A version with a queued or
// running check is not checked twice: the answer is 202 with queued false.
func (h *Handlers) RecheckKata(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	admin, _ := identity.UserFrom(ctx)
	repo, err := h.S.Repos.Lookup(ctx, identity.NormalizeHandle(r.PathValue("owner")), r.PathValue("name"))
	if err == nil && repo.Kind != repos.KindKata {
		err = ErrNotFound
	}
	if fail(w, err) {
		return
	}
	d, _, on, err := h.S.checkSettings(ctx, h.S.DB)
	if failCheck(w, err) {
		return
	}
	if !on {
		failCheck(w, errChecksOff())
		return
	}
	queued := false
	err = h.S.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var k Kata
		if err := tx.Select("id", "latest_version_id").Take(&k, "id = ?", repo.ID).Error; err != nil {
			return err
		}
		if k.LatestVersionID == nil {
			return &checkError{http.StatusConflict, "no_version", "The kata has no published version to re-check."}
		}
		var active int64
		if err := tx.Raw(`SELECT count(*) FROM kata_checks c JOIN ai_jobs j ON j.id = c.job_id
			WHERE c.version_id = ? AND j.state IN ('queued', 'running')`, *k.LatestVersionID).Scan(&active).Error; err != nil {
			return err
		}
		if active > 0 {
			return nil
		}
		ref, err := Ref(ctx, tx, repo)
		if err != nil {
			return err
		}
		var v KataVersion
		if err := tx.Select("id", "commit_sha").Take(&v, "id = ?", *k.LatestVersionID).Error; err != nil {
			return err
		}
		vid, aid := v.ID, admin.ID
		if _, err := h.S.queueCheck(ctx, tx, d, checkRequest{repo: repo, ref: ref, trigger: TriggerRecheck,
			versionID: &vid, commit: v.CommitSHA, requestedBy: &aid, jobUser: &aid}); err != nil {
			return err
		}
		queued = true
		return nil
	})
	if failCheck(w, err) {
		return
	}
	if queued {
		d.ai.Poke()
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"queued": queued})
}

// readAdminNote reads the body {} or {"note": "…"} of release and acknowledge: a blank note is none, a
// note longer than 500 characters is refused; false when it has answered.
func readAdminNote(w http.ResponseWriter, r *http.Request) (*string, bool) {
	var body struct {
		Note *string `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &body); err != nil && err.Error() != "request body is empty" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return nil, false
	}
	if body.Note == nil {
		return nil, true
	}
	t := strings.TrimSpace(*body.Note)
	switch {
	case t == "":
		return nil, true
	case utf8.RuneCountInString(t) > 500:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "note must be at most 500 characters")
		return nil, false
	}
	return &t, true
}

// AcknowledgeVersion: POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/acknowledge, body {} or
// {"note": "…"}: the held version stays held but leaves the attention lists (held-acknowledge
// Decision 1). Acknowledging again replaces who, when and the note. A version that is not held is
// refused with 409 not_held.
func (h *Handlers) AcknowledgeVersion(w http.ResponseWriter, r *http.Request) {
	note, ok := readAdminNote(w, r)
	if !ok {
		return
	}
	h.setAcknowledged(w, r, true, note)
}

// UnacknowledgeVersion: DELETE …/versions/{version}/acknowledge puts the held version back on the
// attention lists; a version without an acknowledgement is answered as it is.
func (h *Handlers) UnacknowledgeVersion(w http.ResponseWriter, r *http.Request) {
	h.setAcknowledged(w, r, false, nil)
}

func (h *Handlers) setAcknowledged(w http.ResponseWriter, r *http.Request, on bool, note *string) {
	repo, v, ok := h.adminVersion(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	admin, _ := identity.UserFrom(ctx)
	var out struct {
		Acknowledged *VersionRelease `json:"acknowledged"`
	}
	err := h.S.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur KataVersion
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "state").Take(&cur, "id = ?", v.ID).Error; err != nil {
			return err
		}
		if on && cur.State != StateHeld {
			return &checkError{http.StatusConflict, "not_held", "Only a held version can be acknowledged."}
		}
		upd := map[string]any{"acknowledged_at": nil, "acknowledged_by": nil, "acknowledge_note": nil}
		now := time.Now()
		if on {
			upd["acknowledged_at"], upd["acknowledged_by"], upd["acknowledge_note"] = now, admin.ID, note
			out.Acknowledged = &VersionRelease{At: now, By: HandleRef{Handle: &admin.Handle}, Note: note}
		}
		if err := tx.Model(&KataVersion{}).Where("id = ?", v.ID).Updates(upd).Error; err != nil {
			return err
		}
		ref, err := Ref(ctx, tx, repo)
		if err != nil {
			return err
		}
		admins, err := identity.ActiveAdminIDs(ctx, tx)
		if err != nil {
			return err
		}
		// Admins only: the authors' view does not change (Decision 3).
		return events.Publish(ctx, tx, events.Event{Type: "kata.version.updated", Users: admins,
			Data: map[string]any{"kata": ref, "kataId": repo.ID, "version": v.Semver().String()}})
	})
	if failCheck(w, err) {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
