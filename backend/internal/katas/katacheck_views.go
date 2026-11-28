package katas

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas/katacheck"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// The views of kata checks (kata-checks design.md Decision 7): camelCase, lists never null.

type CheckKata struct {
	ID    uuid.UUID `json:"id"`
	Owner string    `json:"owner"`
	Name  string    `json:"name"`
}

type CheckTarget struct {
	Type    string  `json:"type"` // version | main
	Version *string `json:"version"`
	Commit  string  `json:"commit"`
}

type HandleRef struct {
	Handle *string `json:"handle"` // nil for a deleted account
}

// VersionRelease is an admin's release of a version.
type VersionRelease struct {
	At   time.Time `json:"at"`
	By   HandleRef `json:"by"`
	Note *string   `json:"note"`
}

// VersionStateView is a version's current state (Decision 7).
type VersionStateView struct {
	State       string          `json:"state"`
	WaitReason  *string         `json:"waitReason"`
	Unchecked   bool            `json:"unchecked"`
	PublishedAt *time.Time      `json:"publishedAt"`
	Released    *VersionRelease `json:"released"`
}

type CheckError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type CheckInputView struct {
	Omitted []string            `json:"omitted"`
	Skipped []katacheck.Skipped `json:"skipped"`
}

// CheckView is one kata check as every endpoint shows it.
type CheckView struct {
	ID            uuid.UUID             `json:"id"`
	Kata          CheckKata             `json:"kata"`
	Target        CheckTarget           `json:"target"`
	VersionState  *VersionStateView     `json:"versionState"`
	Trigger       string                `json:"trigger"`
	RequestedBy   *HandleRef            `json:"requestedBy"`
	State         string                `json:"state"` // queued | running | done | failed
	BudgetWait    bool                  `json:"budgetWait"`
	Outcome       *string               `json:"outcome"`
	HoldReason    *string               `json:"holdReason"` // safety | quality for outcome flagged, else null
	Counts        katacheck.Counts      `json:"counts"`
	Confidence    *string               `json:"confidence"`
	Escalation    *katacheck.Escalation `json:"escalation"` // null until done and when not escalated
	Summary       *string               `json:"summary"`
	Findings      []katacheck.Finding   `json:"findings"`
	Model         *string               `json:"model"`
	ModelLabel    *string               `json:"modelLabel"`
	PromptVersion string                `json:"promptVersion"`
	Input         *CheckInputView       `json:"input"`
	ReusedFrom    *uuid.UUID            `json:"reusedFrom"`
	// Original is the check whose result this one reuses (held-acknowledge Decision 4), nil when it made
	// its own call; UsedFor lists the checks that reuse this one's result, oldest first, never null.
	Original   *CheckRef   `json:"original"`
	UsedFor    []CheckRef  `json:"usedFor"`
	Error      *CheckError `json:"error"`
	CreatedAt  time.Time   `json:"createdAt"`
	FinishedAt *time.Time  `json:"finishedAt"`
}

// CheckRef names another check of the same result: a reuse names its original, an original its reuses.
type CheckRef struct {
	ID        uuid.UUID `json:"id"`
	Trigger   string    `json:"trigger"`
	Version   *string   `json:"version"` // nil for a check of main
	Commit    string    `json:"commit"`
	CreatedAt time.Time `json:"createdAt"`
}

// attachReuse fills Original and UsedFor of vs (held-acknowledge Decision 4) with one query.
func attachReuse(ctx context.Context, db *gorm.DB, vs []CheckView) error {
	if len(vs) == 0 {
		return nil
	}
	ids, origs := make([]uuid.UUID, 0, len(vs)), []uuid.UUID{}
	at := map[uuid.UUID][]int{}
	for i := range vs {
		vs[i].UsedFor = []CheckRef{}
		ids = append(ids, vs[i].ID)
		at[vs[i].ID] = append(at[vs[i].ID], i)
		if vs[i].ReusedFrom != nil {
			origs = append(origs, *vs[i].ReusedFrom)
		}
	}
	var rows []struct {
		ID                  uuid.UUID
		ReusedFrom          *uuid.UUID
		Trigger             string
		CommitSHA           string
		CreatedAt           time.Time
		Major, Minor, Patch *int
	}
	if err := db.WithContext(ctx).Raw(`SELECT c.id, c.reused_from, c.trigger, c.commit_sha, c.created_at, v.major, v.minor, v.patch
		FROM kata_checks c LEFT JOIN kata_versions v ON v.id = c.version_id
		WHERE c.reused_from IN ? OR c.id IN ? ORDER BY c.created_at, c.id`, ids, origs).Scan(&rows).Error; err != nil {
		return err
	}
	byID := map[uuid.UUID]CheckRef{}
	for _, r := range rows {
		ref := CheckRef{ID: r.ID, Trigger: r.Trigger, Commit: r.CommitSHA, CreatedAt: r.CreatedAt}
		if r.Major != nil {
			tag := Semver{*r.Major, *r.Minor, *r.Patch}.String()
			ref.Version = &tag
		}
		byID[r.ID] = ref
		if r.ReusedFrom != nil {
			for _, i := range at[*r.ReusedFrom] {
				vs[i].UsedFor = append(vs[i].UsedFor, ref)
			}
		}
	}
	for i := range vs {
		if vs[i].ReusedFrom != nil {
			if ref, ok := byID[*vs[i].ReusedFrom]; ok {
				vs[i].Original = &ref
			}
		}
	}
	return nil
}

// CheckQuota is the requesting writer's dry-run quota.
type CheckQuota struct {
	PerDay    int `json:"perDay"`
	UsedToday int `json:"usedToday"`
}

// CheckState answers POST …/checks and GET …/checks/{id}.
type CheckState struct {
	Check      CheckView   `json:"check"`
	KataChecks string      `json:"kataChecks"` // on | off
	Disclosure *string     `json:"disclosure"`
	Quota      *CheckQuota `json:"quota"`
}

// CheckList answers GET …/checks.
type CheckList struct {
	Checks     []CheckView `json:"checks"`
	Total      int64       `json:"total"`
	NextOffset *int        `json:"nextOffset"`
	KataChecks string      `json:"kataChecks"`
	Disclosure *string     `json:"disclosure"`
	Quota      *CheckQuota `json:"quota"`
}

// checkRow is one kata_checks row with what its view joins.
type checkRow struct {
	ID              uuid.UUID
	KataID          uuid.UUID
	VersionID       *uuid.UUID
	CommitSHA       string
	Trigger         string
	RequestedBy     *uuid.UUID
	JobID           *uuid.UUID
	PromptVersion   string
	Outcome         *string
	Findings        string
	Summary         *string
	Details         *string
	ReusedFrom      *uuid.UUID
	CreatedAt       time.Time
	FinishedAt      *time.Time
	Owner           string
	Name            string
	Major           *int
	Minor           *int
	Patch           *int
	RequesterHandle *string
	VState          *string
	VUnchecked      *bool
	VPublishedAt    *time.Time
	VReleasedAt     *time.Time
	VReleaseNote    *string
	ReleaserHandle  *string
	LatestOutcome   *string // the version's newest check: outcome and job state, for waitReason
	LatestJobState  *string
	LatestExists    *bool
	JobState        *string
	JobErrorCode    *string
	JobErrorMessage *string
}

// selectCheck reads checkRow columns; its first argument is the platform owner handle.
const selectCheck = `SELECT c.id, c.kata_id, c.version_id, c.commit_sha, c.trigger, c.requested_by, c.job_id,
	c.prompt_version, c.outcome, c.findings::text AS findings, c.summary, c.details::text AS details, c.reused_from,
	c.created_at, c.finished_at,
	COALESCE(ou.handle, ?) AS owner, r.name, v.major, v.minor, v.patch,
	rq.handle AS requester_handle,
	v.state AS v_state, v.unchecked AS v_unchecked, v.published_at AS v_published_at, v.released_at AS v_released_at,
	v.release_note AS v_release_note, rl.handle AS releaser_handle,
	lc.outcome AS latest_outcome, lc.job_state AS latest_job_state, lc.id IS NOT NULL AS latest_exists,
	j.state AS job_state, j.error_code AS job_error_code, j.error_message AS job_error_message
	FROM kata_checks c JOIN repositories r ON r.id = c.kata_id
	LEFT JOIN users ou ON ou.id = r.owner_id
	LEFT JOIN kata_versions v ON v.id = c.version_id
	LEFT JOIN users rq ON rq.id = c.requested_by
	LEFT JOIN users rl ON rl.id = v.released_by
	LEFT JOIN ai_jobs j ON j.id = c.job_id
	LEFT JOIN LATERAL (SELECT c2.id, c2.outcome, j2.state AS job_state FROM kata_checks c2
		LEFT JOIN ai_jobs j2 ON j2.id = c2.job_id WHERE c2.version_id = c.version_id
		ORDER BY c2.created_at DESC, c2.id DESC LIMIT 1) lc ON c.version_id IS NOT NULL`

func loadChecks(ctx context.Context, db *gorm.DB, where string, args ...any) ([]checkRow, error) {
	var rows []checkRow
	err := db.WithContext(ctx).Raw(selectCheck+" WHERE "+where, append([]any{repos.PlatformOwner}, args...)...).Scan(&rows).Error
	return rows, err
}

const notCharged = "This check was not counted against your quota."

// checkErrorFor is what a reader sees of a failed check (Decision 7).
func checkErrorFor(code string, message *string, dryRun bool) *CheckError {
	var msg string
	switch code {
	case "kata_too_large":
		msg = "The manifest and instructions are too large for this instance's input limit."
		if message != nil && len(*message) > 0 {
			msg = *message
		}
	case "model_refused":
		msg = "The model declined to check this kata."
	case "invalid_output":
		msg = "The checker gave an answer that could not be used."
	case ai.CodeInterrupted:
		msg = "The kata check was interrupted (server restart)."
		if message != nil && len(*message) > 0 {
			msg = *message
		}
	default:
		msg = "The kata check could not run right now."
	}
	if dryRun {
		msg += " " + notCharged
	}
	return &CheckError{Code: code, Message: msg}
}

// versionState is the version part of row, nil for a check of main.
func (row checkRow) versionState(ready bool, reason string) *VersionStateView {
	if row.VState == nil {
		return nil
	}
	vs := &VersionStateView{State: *row.VState, PublishedAt: row.VPublishedAt}
	if row.VUnchecked != nil {
		vs.Unchecked = *row.VUnchecked
	}
	if row.VReleasedAt != nil {
		vs.Released = &VersionRelease{At: *row.VReleasedAt, By: HandleRef{Handle: row.ReleaserHandle}, Note: row.VReleaseNote}
	}
	var latest *checkRow
	if row.LatestExists != nil && *row.LatestExists {
		latest = &checkRow{Outcome: row.LatestOutcome, JobState: row.LatestJobState}
	}
	vs.WaitReason = waitReason(vs.State, latest, ready, reason)
	return vs
}

// view builds the CheckView of row; exhausted says whether the monthly budget is used up, ready and
// reason are CheckReadiness's answer.
func (row checkRow) view(exhausted, ready bool, reason string) CheckView {
	v := CheckView{ID: row.ID, Kata: CheckKata{ID: row.KataID, Owner: row.Owner, Name: row.Name},
		Target: CheckTarget{Type: "main", Commit: row.CommitSHA}, Trigger: row.Trigger, PromptVersion: row.PromptVersion,
		Findings: []katacheck.Finding{}, ReusedFrom: row.ReusedFrom, UsedFor: []CheckRef{}, CreatedAt: row.CreatedAt,
		FinishedAt: row.FinishedAt}
	if row.Major != nil {
		tag := Semver{*row.Major, *row.Minor, *row.Patch}.String()
		v.Target.Type, v.Target.Version = "version", &tag
	}
	v.VersionState = row.versionState(ready, reason)
	if row.Trigger != TriggerPublish && row.Trigger != TriggerDeferred {
		v.RequestedBy = &HandleRef{Handle: row.RequesterHandle}
	}
	switch {
	case row.Outcome != nil:
		v.State = "done"
	case row.JobState == nil:
		v.State = "failed"
		v.Error = checkErrorFor("internal", nil, row.Trigger == TriggerDryRun)
	case *row.JobState == "cancelled" || *row.JobState == "failed":
		v.State = "failed"
		code := "cancelled"
		if *row.JobState == "failed" {
			code = "internal"
			if row.JobErrorCode != nil {
				code = *row.JobErrorCode
			}
		}
		v.Error = checkErrorFor(code, row.JobErrorMessage, row.Trigger == TriggerDryRun)
	case *row.JobState == "done":
		v.State = "running" // done job, row not yet filled: only inside the finishing transaction
	default:
		v.State = *row.JobState
	}
	v.BudgetWait = v.State == "queued" && exhausted
	if v.State == "done" {
		v.Outcome, v.Summary = row.Outcome, row.Summary
		_ = json.Unmarshal([]byte(row.Findings), &v.Findings)
		if v.Findings == nil {
			v.Findings = []katacheck.Finding{}
		}
		v.Counts = katacheck.Count(v.Findings)
		if row.Outcome != nil {
			v.HoldReason = katacheck.HoldReason(*row.Outcome, v.Findings)
		}
		if row.Details != nil {
			var det katacheck.Details
			if json.Unmarshal([]byte(*row.Details), &det) == nil {
				v.Model, v.ModelLabel = &det.Model, &det.ModelLabel
				if det.Confidence != "" {
					v.Confidence = &det.Confidence
				}
				v.Escalation = det.Escalation
				in := CheckInputView{Omitted: det.Input.Omitted, Skipped: det.Input.Skipped}
				if in.Omitted == nil {
					in.Omitted = []string{}
				}
				if in.Skipped == nil {
					in.Skipped = []katacheck.Skipped{}
				}
				v.Input = &in
			}
		}
	}
	return v
}

// checkDisclosure is the one line saying where kata checks send the kata (Decision 7).
func checkDisclosure(set ai.Settings, publicURL string) string {
	model := ""
	if len(set.Models.KataCheck) > 0 {
		model = set.Models.KataCheck[0]
	}
	details := " Details: " + publicURL + "/legal/ai"
	if set.Local() {
		return "Kata checks send this kata's text and files to a language model on this instance's own infrastructure (" + model + ")." + details
	}
	who := model
	if p := set.ProviderDisplayName(); p != "" {
		who += " via " + p
	}
	return "Kata checks send this kata's text and files, private katas included, to an AI provider (" + who + ")." + details
}

// checkSettings returns the dependencies, the effective settings and whether kata checks are on.
func (s *Service) checkSettings(ctx context.Context, db *gorm.DB) (*checkDeps, ai.Settings, bool, error) {
	d := s.checksFor()
	if d == nil {
		return nil, ai.Settings{}, false, nil
	}
	set, err := d.ai.Current(ctx, db)
	if err != nil {
		return nil, ai.Settings{}, false, err
	}
	return d, set, set.KataChecksOn(), nil
}

// checkHeader is what every check answer carries besides the checks.
type checkHeader struct {
	on         bool
	disclosure *string
	exhausted  bool
	ready      bool
	reason     string
	set        ai.Settings
	deps       *checkDeps
}

func (h checkHeader) kataChecks() string {
	if h.on {
		return "on"
	}
	return "off"
}

func (s *Service) header(ctx context.Context, db *gorm.DB) (checkHeader, error) {
	d, set, on, err := s.checkSettings(ctx, db)
	if err != nil {
		return checkHeader{}, err
	}
	h := checkHeader{on: on, set: set, deps: d}
	if on {
		line := checkDisclosure(set, d.publicURL)
		h.disclosure = &line
	}
	if d != nil {
		if h.exhausted, err = d.ai.BudgetExhausted(ctx, db); err != nil {
			return checkHeader{}, err
		}
	}
	h.ready, h.reason = s.readiness(ctx)
	return h, nil
}

// view is row.view with the header's budget and readiness.
func (h checkHeader) view(row checkRow) CheckView {
	return row.view(h.exhausted, h.ready, h.reason)
}

const checkQuotaWindow = 24 * time.Hour

// dryRunQuota counts user's dry runs of the last 24 hours whose job is queued, running or done (failed
// ones are never charged) and the time the oldest counted one leaves the window.
func dryRunQuota(ctx context.Context, db *gorm.DB, user uuid.UUID) (int, time.Time, error) {
	var rows []struct {
		N      int
		Oldest *time.Time
	}
	if err := db.WithContext(ctx).Raw(`SELECT count(*) AS n, min(c.created_at) AS oldest FROM kata_checks c
		JOIN ai_jobs j ON j.id = c.job_id WHERE c.trigger = 'dry_run' AND c.requested_by = ? AND c.created_at >= ?
		AND j.state IN ('queued', 'running', 'done')`, user, time.Now().Add(-checkQuotaWindow)).Scan(&rows).Error; err != nil {
		return 0, time.Time{}, err
	}
	if len(rows) == 0 || rows[0].Oldest == nil {
		return 0, time.Time{}, nil
	}
	return rows[0].N, rows[0].Oldest.Add(checkQuotaWindow), nil
}

// quotaFor is the quota block for u when u may write repo, else nil.
func quotaFor(ctx context.Context, db *gorm.DB, h checkHeader, canWrite bool, user uuid.UUID) (*CheckQuota, error) {
	if !canWrite {
		return nil, nil
	}
	n, _, err := dryRunQuota(ctx, db, user)
	if err != nil {
		return nil, err
	}
	return &CheckQuota{PerDay: h.set.Limits.ChecksPerAuthorPerDay, UsedToday: n}, nil
}

// checked reports the public mark of kata id (Decision 11): the latest version is published, not
// unchecked, and its newest finished check is ok or advice, or it was released while that check was
// flagged.
func (s *Service) checked(ctx context.Context, db *gorm.DB, kataID uuid.UUID) (bool, error) {
	var rows []struct{ OK bool }
	if err := db.WithContext(ctx).Raw(`SELECT (c.outcome IN ('ok', 'advice') OR (c.outcome = 'flagged' AND v.released_at IS NOT NULL)) AS ok
		FROM katas k JOIN kata_versions v ON v.id = k.latest_version_id
		JOIN kata_checks c ON c.version_id = v.id AND c.outcome IS NOT NULL
		WHERE k.id = ? AND v.state = 'published' AND NOT v.unchecked
		ORDER BY c.finished_at DESC, c.created_at DESC LIMIT 1`, kataID).Scan(&rows).Error; err != nil {
		return false, err
	}
	return len(rows) > 0 && rows[0].OK, nil
}
