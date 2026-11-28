package ai

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Interrupted jobs (ai-cleanups design.md Decisions 1 to 3). A job whose run is cut off because its
// api process stops, or whose process died, is failed at once with error code interrupted instead
// of staying running until its lease expires.
//
// Every api process running the worker takes a session-level PostgreSQL advisory lock on its own
// worker number (workerLockSpace, n) on a connection it holds for its lifetime, and writes n into
// ai_jobs.worker when it claims a job. The lock goes away with the session, so "running, and the
// worker's lock is not held by anyone" means the process that claimed the job is gone, whatever
// many api processes share the database.

// workerLockSpace is the first key of every worker lock ("KTLG").
const workerLockSpace int32 = 0x4b544c47

// CodeInterrupted is the error code of a job, and of a model call, cut off by a stopping process.
const CodeInterrupted = "interrupted"

// finalWriteTimeout bounds the write that fails an interrupted job after the worker's context ended.
const finalWriteTimeout = 5 * time.Second

// interruptedMessage is the message of an interrupted job of k.
func interruptedMessage(k Kind, ok bool, job Job) string {
	if ok && k.InterruptedMessage != nil {
		return k.InterruptedMessage(job)
	}
	return "The job was interrupted (server restart)."
}

// registerWorker takes this process's worker lock on a connection of its own; it keeps trying
// numbers until one is free. Without it (an error is logged) the process claims jobs without a
// worker number and only lease expiry recovers them.
func (s *Service) registerWorker(ctx context.Context) error {
	sqlDB, err := s.DB.DB()
	if err != nil {
		return err
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return err
	}
	for range 5 {
		n := rand.Int32N(math.MaxInt32-1) + 1
		var got bool
		if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1, $2)`, workerLockSpace, n).Scan(&got); err != nil {
			_ = conn.Close()
			return err
		}
		if got {
			s.wmu.Lock()
			s.workerConn, s.worker = conn, n
			s.wmu.Unlock()
			return nil
		}
	}
	_ = conn.Close()
	return errors.New("ai: no free worker number")
}

// releaseWorker gives the worker lock up and returns its connection to the pool.
func (s *Service) releaseWorker() {
	s.wmu.Lock()
	conn, n := s.workerConn, s.worker
	s.workerConn, s.worker = nil, 0
	s.wmu.Unlock()
	if conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), finalWriteTimeout)
	defer cancel()
	_, _ = conn.ExecContext(ctx, `SELECT pg_advisory_unlock($1, $2)`, workerLockSpace, n)
	_ = conn.Close()
}

// checkWorker re-registers when the worker lock was lost with its connection (a database restart).
// Jobs claimed under the old number are failed by the orphan sweep; their runs end with job_lost.
func (s *Service) checkWorker(ctx context.Context) {
	s.wmu.Lock()
	conn, n := s.workerConn, s.worker
	s.wmu.Unlock()
	if conn == nil {
		return
	}
	var held bool
	err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory'
		AND classid = $1::int8::oid AND objid = $2::int8::oid AND objsubid = 2 AND pid = pg_backend_pid() AND granted)`,
		int64(uint32(workerLockSpace)), int64(n)).Scan(&held)
	if ctx.Err() != nil || (err == nil && held) {
		return
	}
	s.log.Warn("ai worker lock lost; registering again", "err", err)
	s.wmu.Lock()
	if s.workerConn == conn {
		s.workerConn, s.worker = nil, 0
	}
	s.wmu.Unlock()
	if err != nil {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn }) // discard it instead of pooling it
	}
	_ = conn.Close()
	if err := s.registerWorker(ctx); err != nil {
		s.log.Warn("ai worker registration", "err", err)
	}
}

// workerNumber is this process's worker number; nil while unregistered.
func (s *Service) workerNumber() any {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if s.worker == 0 {
		return nil
	}
	return s.worker
}

// orphanedJobs is the condition of running jobs whose worker's lock no session holds.
const orphanedJobs = `state = 'running' AND worker IS NOT NULL AND worker NOT IN (
	SELECT objid::int8 FROM pg_locks WHERE locktype = 'advisory' AND granted AND objsubid = 2
	AND classid = ?::int8::oid AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`

// failOrphans fails every running job whose process is gone (Decision 2): at start and on every
// reaper pass. Their calls without an end are ended as interrupted.
func (s *Service) failOrphans(ctx context.Context) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var ids []uuid.UUID
		if err := tx.Raw(`SELECT id FROM ai_jobs WHERE `+orphanedJobs+` FOR UPDATE SKIP LOCKED`,
			int64(uint32(workerLockSpace))).Scan(&ids).Error; err != nil {
			return err
		}
		for _, id := range ids {
			j, err := getJob(ctx, tx, id)
			if err != nil {
				return err
			}
			if err := failInterrupted(ctx, tx, j); err != nil {
				return err
			}
		}
		return nil
	})
}

// interrupt fails job, whose run this process cut off, as interrupted; it runs after the worker's
// context ended, so it writes with a fresh context of its own (Decision 1).
func (s *Service) interrupt(ctx context.Context, job Job) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalWriteTimeout)
	defer cancel()
	return s.DB.WithContext(wctx).Transaction(func(tx *gorm.DB) error {
		j, err := getJob(wctx, tx, job.ID)
		if err != nil {
			return err
		}
		if j.State != "running" || j.Tries != job.Tries {
			return nil // finished meanwhile, or no longer ours
		}
		return failInterrupted(wctx, tx, j)
	})
}

// failInterrupted ends j's open calls as interrupted and fails the running job j with code
// interrupted, its totals summed from the ledger, running the kind's Failed hook and publishing.
// A failed job is never charged to a learner's quota.
func failInterrupted(ctx context.Context, tx *gorm.DB, j Job) error {
	if err := tx.WithContext(ctx).Exec(`UPDATE ai_calls SET outcome = 'error', error_code = ?,
		error_message = 'the api process making this call stopped', cost_source = 'unknown', ended_at = now()
		WHERE job_id = ? AND outcome IS NULL`, CodeInterrupted, j.ID).Error; err != nil {
		return err
	}
	k, ok := lookupKind(j.Kind)
	if err := tx.WithContext(ctx).Exec(`UPDATE ai_jobs SET state = 'failed', finished_at = now(), lease_until = NULL,
		`+jobTotalsSQL+`, error_code = ?, error_message = ? FROM `+jobTotalsFrom+`
		WHERE ai_jobs.id = ? AND ai_jobs.state = 'running'`,
		CodeInterrupted, interruptedMessage(k, ok, j), j.ID, j.ID).Error; err != nil {
		return err
	}
	j, err := getJob(ctx, tx, j.ID)
	if err != nil {
		return err
	}
	if ok && k.Failed != nil {
		if err := k.Failed(ctx, tx, j, CodeInterrupted); err != nil {
			return err
		}
	}
	return publishJob(ctx, tx, j)
}
