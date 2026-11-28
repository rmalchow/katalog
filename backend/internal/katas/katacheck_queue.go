package katas

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas/katacheck"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// checkRequest describes one kata_checks row to create and its job.
type checkRequest struct {
	repo        *repos.Repository
	ref         string // "alice/go-worker-pool"
	trigger     string
	versionID   *uuid.UUID // nil for a dry run
	commit      string
	requestedBy *uuid.UUID
	jobUser     *uuid.UUID
	dedup       bool // publish and dry run deduplicate by commit; a re-check never does
}

// queued is the result of queueCheck.
type queued struct {
	checkID   uuid.UUID
	job       ai.Job
	duplicate bool // an existing job of the same commit answered (dry runs insert no row then)
	reused    bool // the row was finished at once from a done job's result
	flagged   bool // the reused result is flagged (notify after insert)
}

// queueCheck creates the job and the row of req in tx (Decision 8). On a duplicate digest a dry run
// inserts nothing and returns the existing job; a version check waits on a queued or running job, or
// copies the newest finished row of a done one.
func (s *Service) queueCheck(ctx context.Context, tx *gorm.DB, d *checkDeps, req checkRequest) (queued, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return queued{}, err
	}
	in := ai.EnqueueInput{Kind: KindKataCheck, SubjectType: subjectKata, SubjectID: &req.repo.ID, UserID: req.jobUser,
		Payload: checkPayload{KataID: req.repo.ID, Kata: req.ref, Commit: req.commit, Check: id, Trigger: req.trigger}}
	if req.dedup {
		in.InputDigest = checkDigest(req.repo.ID, req.commit)
	}
	job, err := d.ai.Enqueue(ctx, tx, in)
	dup := errors.Is(err, ai.ErrDuplicate)
	if err != nil && !dup {
		return queued{}, err
	}
	q := queued{checkID: id, job: job, duplicate: dup}
	if dup && req.trigger == TriggerDryRun {
		return q, nil
	}
	row := map[string]any{"id": id, "kata_id": req.repo.ID, "version_id": req.versionID, "commit_sha": req.commit,
		"trigger": req.trigger, "requested_by": req.requestedBy, "job_id": job.ID, "prompt_version": katacheck.PromptVersion,
		"created_at": time.Now()}
	if dup && job.State == "done" {
		var src []struct {
			ID       uuid.UUID
			Outcome  string
			Findings string
			Summary  *string
			Details  *string
		}
		// The job's first finished row is the check whose request made the call (held-acknowledge
		// Decision 4); a copy points at it, never at another copy.
		if err := tx.WithContext(ctx).Raw(`SELECT COALESCE(reused_from, id) AS id, outcome, findings::text AS findings,
			summary, details::text AS details
			FROM kata_checks WHERE job_id = ? AND outcome IS NOT NULL ORDER BY created_at, id LIMIT 1`, job.ID).
			Scan(&src).Error; err != nil {
			return queued{}, err
		}
		if len(src) == 0 {
			// The done job's rows are gone: run again without deduplication.
			in.InputDigest = ""
			if job, err = d.ai.Enqueue(ctx, tx, in); err != nil {
				return queued{}, err
			}
			q.job, q.duplicate, row["job_id"] = job, false, job.ID
		} else {
			if err := tx.WithContext(ctx).Exec(`INSERT INTO kata_checks (id, kata_id, version_id, commit_sha, trigger, requested_by,
					job_id, prompt_version, outcome, findings, summary, details, reused_from, created_at, finished_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?::jsonb, ?, now(), now())`,
				id, req.repo.ID, req.versionID, req.commit, req.trigger, req.requestedBy, job.ID, katacheck.PromptVersion,
				src[0].Outcome, src[0].Findings, src[0].Summary, src[0].Details, src[0].ID).Error; err != nil {
				return queued{}, err
			}
			q.reused, q.flagged = true, src[0].Outcome == katacheck.OutcomeFlagged
			if req.versionID != nil { // the state rule applies at once (Decision 8)
				if err := s.applyCheckResult(ctx, tx, id, *req.versionID, src[0].Outcome, findingsOf(src[0].Findings)); err != nil {
					return queued{}, err
				}
			}
			return q, nil
		}
	} else if dup {
		// A queued or running job: this row waits for its result and makes no call of its own, so it is
		// marked as reusing the job's first row like a copy of a done result (Decision 4).
		var first []uuid.UUID
		if err := tx.WithContext(ctx).Raw(`SELECT COALESCE(reused_from, id) FROM kata_checks WHERE job_id = ?
			ORDER BY created_at, id LIMIT 1`, job.ID).Scan(&first).Error; err != nil {
			return queued{}, err
		}
		if len(first) > 0 {
			row["reused_from"] = first[0]
		}
	}
	if err := tx.WithContext(ctx).Table("kata_checks").Create(row).Error; err != nil {
		return queued{}, err
	}
	return q, nil
}

// queueVersionChecks gives each version Sync indexed (as pending_check) its state (Decision 11),
// each in its own transaction: not configured → published unchecked; configured but no check can run
// → the policy (hold: stays pending for the sweep; allow: published unchecked); otherwise a publish
// check (a single request) is queued, and a shared done result applies at once. Every error is
// logged and swallowed and leaves the version pending_check: a check never breaks indexing or a push.
func (s *Service) queueVersionChecks(ctx context.Context, repo *repos.Repository, versions []uuid.UUID) {
	d := s.checksFor()
	queuedAny := false
	for _, vid := range versions {
		vid := vid
		err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var set ai.Settings
			if d != nil {
				var err error
				if set, err = d.ai.Current(ctx, tx); err != nil {
					return err
				}
			}
			if d == nil || !set.KataChecksOn() {
				return s.setVersionState(ctx, tx, vid, StatePublished, stateOpts{unchecked: true})
			}
			if ok, _ := d.ai.CheckReadiness(ctx); !ok {
				if set.UncheckedPublish != "allow" {
					return nil // hold: pending_check; the sweep queues the check once checks can run
				}
				if err := s.setVersionState(ctx, tx, vid, StatePublished, stateOpts{unchecked: true}); err != nil {
					return err
				}
				return notifyVersion(ctx, tx, vid, eventPublishedUnchecked, 0, 0, "")
			}
			ref, err := Ref(ctx, tx, repo)
			if err != nil {
				return err
			}
			var v KataVersion
			if err := tx.Select("id", "commit_sha").Take(&v, "id = ?", vid).Error; err != nil {
				return err
			}
			// Publish checks are single requests: the author waits for the version (Decision 3).
			q, err := s.queueCheck(ctx, tx, d, checkRequest{repo: repo, ref: ref, trigger: TriggerPublish, versionID: &vid,
				commit: v.CommitSHA, jobUser: repo.OwnerID, dedup: true})
			if err != nil {
				return err
			}
			queuedAny = queuedAny || !q.reused
			return nil
		})
		if err != nil {
			s.log.ErrorContext(ctx, "kata check could not be queued; the version waits for the sweep", "repo", repo.ID,
				"version", vid, "error", err)
		}
	}
	if queuedAny && d != nil {
		d.ai.Poke()
	}
	notifications.Poke()
}
