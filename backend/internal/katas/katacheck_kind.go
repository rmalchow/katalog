package katas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas/katacheck"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// KindKataCheck is the ai_jobs kind of a kata check (kata-checks design.md Decisions 1 and 3); its
// subject is the kata.
const KindKataCheck = "kata_check"

const subjectKata = "kata"

// Triggers of a kata check.
const (
	TriggerPublish  = "publish"
	TriggerDryRun   = "dry_run"
	TriggerRecheck  = "recheck"
	TriggerDeferred = "deferred" // the sweep's check of a version published unchecked under allow
)

// TypeKataCheckFlagged tells the admins who are not writers that a version was held (Decision 11).
const TypeKataCheckFlagged = "kata_check_flagged"

// checkPayload is a kata check job's payload: references only, never text.
type checkPayload struct {
	KataID  uuid.UUID `json:"kataId"`
	Kata    string    `json:"kata"`
	Commit  string    `json:"commit"`
	Check   uuid.UUID `json:"check"` // the kata_checks row that caused the job
	Trigger string    `json:"trigger"`
}

// checkUsageTask is the ledger task of a kata check job's calls: dry_run for a dry run, else
// kata_check (ai-usage-limits design.md Decision 3).
func checkUsageTask(job ai.Job) string {
	var p checkPayload
	if json.Unmarshal(job.Payload, &p) == nil && p.Trigger == TriggerDryRun {
		return "dry_run"
	}
	return KindKataCheck
}

// checkInterrupted is the message of a kata check job cut off by a restart (ai-cleanups Decision 1):
// a publish check runs again by itself (the sweep, or the deferred check under allow), the others
// are requested again.
func checkInterrupted(job ai.Job) string {
	var p checkPayload
	_ = json.Unmarshal(job.Payload, &p)
	switch p.Trigger {
	case TriggerPublish:
		return "The kata check was interrupted (server restart). It runs again automatically."
	case TriggerDryRun:
		return "The dry run was interrupted (server restart). Request it again."
	}
	return "The kata check was interrupted (server restart). Request a re-check."
}

// checkEscalates lets publish checks and dry runs escalate; the deferred and re-check triggers never do
// (review-escalation design.md Decision 3).
func checkEscalates(job ai.Job) bool {
	var p checkPayload
	return json.Unmarshal(job.Payload, &p) == nil && (p.Trigger == TriggerPublish || p.Trigger == TriggerDryRun)
}

// checkDeps are what kata checks need besides the katas service.
type checkDeps struct {
	svc       *Service
	ai        *ai.Service
	hub       *events.Hub
	publicURL string
}

var checkDepsPtr atomic.Pointer[checkDeps]

// UseAI enables kata checks for s: the job kind registered at init runs with these, Sync queues
// checks and the endpoints answer. Without it checks are off. Repeated calls replace the
// dependencies; a nil aiSvc turns checks off.
func (s *Service) UseAI(aiSvc *ai.Service, hub *events.Hub, publicURL string) {
	if aiSvc == nil {
		checkDepsPtr.Store(nil)
		return
	}
	checkDepsPtr.Store(&checkDeps{svc: s, ai: aiSvc, hub: hub, publicURL: strings.TrimRight(publicURL, "/")})
}

// checksFor returns the dependencies when UseAI was called for s.
func (s *Service) checksFor() *checkDeps {
	d := checkDepsPtr.Load()
	if d == nil || d.svc != s {
		return nil
	}
	return d
}

func init() {
	ai.Register(ai.Kind{Name: KindKataCheck, Task: provider.TaskKataCheck, Budget: ai.Wait,
		Run: runCheck, Store: storeCheck, EventData: checkEventData,
		Failed: checkFailed, UsageTask: checkUsageTask, Escalates: checkEscalates, InterruptedMessage: checkInterrupted})
	notifications.Register(notifications.Type{
		Name: TypeKataVersionChecked, Label: "Kata version checked",
		Description: "The automated check of a version of your kata published or held it, or an admin released it.",
		Inbox:       true, Email: false, Render: renderKataVersionChecked,
	})
	notifications.Register(notifications.Type{
		Name: TypeKataCheckFlagged, Label: "Held kata version",
		Description: "The automated check held a kata version for an admin to look at.",
		Inbox:       true, Email: true, Render: renderKataCheckFlagged,
	})
}

// renderKataCheckFlagged renders data {kata, version, flags, paths, check, hold}; no model text ever goes in.
func renderKataCheckFlagged(r notifications.Row) notifications.Rendered {
	kata := r.KataPath
	if kata == "" {
		kata, _ = r.Data["kata"].(string)
	}
	version, _ := r.Data["version"].(string)
	check, _ := r.Data["check"].(string)
	var paths []string
	if ps, ok := r.Data["paths"].([]any); ok {
		for _, p := range ps {
			if s, ok := p.(string); ok {
				paths = append(paths, s)
			}
		}
	}
	where := ""
	if len(paths) > 0 {
		where = " (" + strings.Join(paths, ", ") + ")"
	}
	found := plural(dataInt(r.Data, "flags"), "safety issue", "safety issues")
	if r.Data["hold"] == katacheck.HoldQuality {
		found = "that it does not meet our quality criteria: " + plural(dataInt(r.Data, "flags"), "blocking finding", "blocking findings")
	}
	return notifications.Rendered{
		Title: fmt.Sprintf("Held for review: %s %s", kata, version),
		Text: fmt.Sprintf("The automated check found %s%s. Open the AI submissions to release it or wait for a new version.",
			found, where),
		Link: notifications.Link{Label: "Open the submission", Href: "/admin/ai/submissions/kata_check/" + check},
	}
}

func checkEventData(j ai.Job) map[string]any {
	data := map[string]any{}
	var p checkPayload
	if json.Unmarshal(j.Payload, &p) == nil {
		data["kataId"], data["kata"], data["check"] = p.KataID, p.Kata, p.Check
	}
	return data
}

// preparedCheck is a kata check's request built without calling a model, with its validation and the
// state finishCheck needs.
type preparedCheck struct {
	Request  provider.Request
	Validate func(raw []byte) []string
	State    *prepared
}

// prepared is the kind-specific state of a preparedCheck.
type prepared struct {
	in  *katacheck.Input
	set ai.Settings
}

// checkOutcome is what finishCheck hands to storeCheck.
type checkOutcome struct {
	payload checkPayload
	derived katacheck.Derived
	details katacheck.Details
}

func jobPayload(job ai.Job) (checkPayload, error) {
	var p checkPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil || p.KataID == uuid.Nil || p.Commit == "" {
		return p, &ai.JobError{Code: "internal", Message: "the job has no kata"}
	}
	return p, nil
}

// prepareCheck reads the commit from git, runs the pre-checks and builds the request without
// calling a model; it never executes what it reads.
func prepareCheck(ctx context.Context, job ai.Job) (preparedCheck, error) {
	d := checkDepsPtr.Load()
	if d == nil {
		return preparedCheck{}, &ai.JobError{Code: "internal", Message: "kata checks are not wired in this process"}
	}
	p, err := jobPayload(job)
	if err != nil {
		return preparedCheck{}, err
	}
	set, err := d.ai.Current(ctx, d.svc.DB)
	if err != nil {
		return preparedCheck{}, err
	}
	if !set.KataChecksOn() {
		return preparedCheck{}, &ai.JobError{Code: "kata_checks_off", Message: "kata checks were switched off"}
	}
	var repo repos.Repository
	if err := d.svc.DB.WithContext(ctx).Take(&repo, "id = ? AND kind = ?", p.KataID, repos.KindKata).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return preparedCheck{}, &ai.JobError{Code: "kata_deleted", Message: "the kata was deleted"}
		}
		return preparedCheck{}, err
	}
	target, err := checkTarget(ctx, d.svc.DB, p.Check)
	if err != nil {
		return preparedCheck{}, err
	}
	in, err := d.svc.checkInput(ctx, &repo, p.Kata, target, p.Commit, set.MaxInputTokens)
	if err != nil {
		return preparedCheck{}, inputJobError(err)
	}
	return preparedCheck{
		Request: provider.Request{Task: provider.TaskKataCheck, System: in.System, Stable: in.Stable, Volatile: in.Volatile,
			SchemaName: katacheck.SchemaName, Schema: katacheck.Schema(in), MaxOutputTokens: katacheck.MaxOutputTokens,
			Effort: katacheck.Effort, Salvage: katacheck.Salvage, Normalize: katacheck.Normalize},
		Validate: katacheck.Validate,
		State:    &prepared{in: in, set: set},
	}, nil
}

// inputJobError maps a failure to read or build the input to the job's error code.
func inputJobError(err error) error {
	var tl *katacheck.TooLargeError
	switch {
	case errors.As(err, &tl):
		return &ai.JobError{Code: "kata_too_large", Message: tl.Error()}
	case errors.Is(err, repos.ErrGitUnavailable), errors.Is(err, repos.ErrNotCommit), errors.Is(err, errManifestGone):
		return &ai.JobError{Code: "git_unavailable", Message: "the kata could not be read from git"}
	}
	return err
}

// checkTarget is "v1.2.0" for a check of a version, else "main".
func checkTarget(ctx context.Context, db *gorm.DB, check uuid.UUID) (string, error) {
	var rows []struct{ Major, Minor, Patch *int }
	if err := db.WithContext(ctx).Raw(`SELECT v.major, v.minor, v.patch FROM kata_checks c
		LEFT JOIN kata_versions v ON v.id = c.version_id WHERE c.id = ?`, check).Scan(&rows).Error; err != nil {
		return "", err
	}
	if len(rows) == 0 || rows[0].Major == nil {
		return "main", nil
	}
	return Semver{*rows[0].Major, *rows[0].Minor, *rows[0].Patch}.String(), nil
}

// finishCheck derives findings and outcome from a validated answer.
func finishCheck(ctx context.Context, job ai.Job, prep preparedCheck, res provider.Result) (ai.Outcome, error) {
	st := prep.State
	if st == nil {
		return ai.Outcome{}, errors.New("katas: kata check state missing")
	}
	p, err := jobPayload(job)
	if err != nil {
		return ai.Outcome{}, err
	}
	var a katacheck.Answer
	if err := json.Unmarshal(res.Raw, &a); err != nil {
		return ai.Outcome{}, &ai.JobError{Code: "invalid_output", Message: "the answer could not be decoded"}
	}
	der := katacheck.Derive(a, st.in)
	det := katacheck.Details{Model: res.Model, ModelLabel: modelLabel(res.Model, st.set), Confidence: der.Confidence,
		Input: st.in.Info}
	if e := res.Escalation; e != nil {
		det.Escalation = &katacheck.Escalation{FromModel: e.FromModel, FromConfidence: e.FromConfidence, Model: e.Model}
	}
	return ai.Outcome{Result: map[string]any{"outcome": der.Outcome, "counts": der.Counts},
		Data: &checkOutcome{payload: p, derived: der, details: det}}, nil
}

// runCheck is prepareCheck + one call (A1's chain with its one repair) + finishCheck.
func runCheck(ctx context.Context, job ai.Job, call ai.Caller) (ai.Outcome, error) {
	prep, err := prepareCheck(ctx, job)
	if err != nil {
		return ai.Outcome{}, err
	}
	res, err := call(ctx, prep.Request, prep.Validate)
	if err != nil {
		return ai.Outcome{}, err
	}
	return finishCheck(ctx, job, prep, res)
}

// modelLabel is "<model> via <provider>", or "<model> on this instance" for a local provider.
func modelLabel(model string, s ai.Settings) string {
	if s.Local() {
		return model + " on this instance"
	}
	if p := s.ProviderDisplayName(); p != "" {
		return model + " via " + p
	}
	return model
}

// checkDigest is the input digest of a check of commit (Decision 3).
func checkDigest(kataID uuid.UUID, commit string) string {
	return sha256Hex(katacheck.PromptVersion + "\n" + kataID.String() + "\n" + commit)
}

// storeCheck fills every unfinished kata_checks row waiting for job in A1's finishing transaction,
// writes the digest onto the job (a re-check runs without one) and notifies about flagged rows of
// published versions.
func storeCheck(ctx context.Context, tx *gorm.DB, job ai.Job, out ai.Outcome) error {
	o, ok := out.Data.(*checkOutcome)
	if !ok {
		return errors.New("katas: kata check outcome missing")
	}
	var n int64
	if err := tx.WithContext(ctx).Table("katas").Where("id = ?", o.payload.KataID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return &ai.JobError{Code: "kata_deleted", Message: "the kata was deleted"}
	}
	findings, err := json.Marshal(o.derived.Findings)
	if err != nil {
		return err
	}
	details, err := json.Marshal(o.details)
	if err != nil {
		return err
	}
	var rows []struct {
		ID        uuid.UUID
		VersionID *uuid.UUID
	}
	if err := tx.WithContext(ctx).Raw(`UPDATE kata_checks SET outcome = ?, findings = ?::jsonb, summary = ?,
		details = ?::jsonb, finished_at = now() WHERE job_id = ? AND outcome IS NULL RETURNING id, version_id`,
		o.derived.Outcome, string(findings), o.derived.Summary, string(details), job.ID).Scan(&rows).Error; err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Exec(`UPDATE ai_jobs SET input_digest = ? WHERE id = ?`,
		checkDigest(o.payload.KataID, o.payload.Commit), job.ID).Error; err != nil {
		return err
	}
	d := checkDepsPtr.Load()
	if d == nil {
		return errors.New("katas: kata checks are not wired")
	}
	for _, r := range rows {
		if r.VersionID == nil {
			continue // dry runs change no state and notify nobody
		}
		if err := d.svc.applyCheckResult(ctx, tx, r.ID, *r.VersionID, o.derived.Outcome, o.derived.Findings); err != nil {
			return err
		}
	}
	notifications.Poke() // early: the sender's next tick finds the committed rows anyway
	return nil
}
