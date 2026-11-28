package katas

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas/katacheck"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Checked publishing (kata-checks design.md Decision 11): a version is pending_check, published or
// held; setVersionState is the one transition, the state rule applies a check's outcome, the Failed
// hook applies the unchecked-publish policy, and RunCheckSweep catches up when checks can run again.

// Notification types of checked publishing.
const (
	TypeKataVersionChecked = "kata_version_checked"
	// TypeKataCheckFlagged (declared with the kind) goes to admins who are not writers.
)

// Events of kata_version_checked.
const (
	eventPublished          = "published"
	eventHeld               = "held"
	eventReleased           = "released"
	eventPublishedUnchecked = "published_unchecked"
)

// Wait reasons of a pending version.
const (
	waitChecking            = "checking"
	waitBudgetExhausted     = ai.ReasonBudgetExhausted
	waitProviderUnavailable = ai.ReasonProviderUnavailable
	waitCheckFailed         = "check_failed"
	waitChecksOff           = ai.ReasonChecksOff
)

const (
	sweepInterval   = 2 * time.Minute
	sweepRetryAfter = 15 * time.Minute
	sweepLockKey    = 0x6b617461636b // "katack": one sweeping api process at a time
)

// release is an admin's release of a version.
type release struct {
	by   uuid.UUID
	note *string
}

// stateOpts are the side values of a transition.
type stateOpts struct {
	unchecked bool     // published without a finished check
	release   *release // an admin's release
}

// setVersionState moves version id to state in tx: it locks the katas row, writes the state (and
// published_at, unchecked, release fields), recomputes latest_version_id from published versions,
// flips a private draft to signed_in when its first version is published, and publishes
// kata.version.updated (writers and admins), kata.version.published when it became published, and
// runs the versionsAdded callbacks when the latest version changed. Events are NOTIFYs of tx, so they
// are delivered on commit.
func (s *Service) setVersionState(ctx context.Context, tx *gorm.DB, id uuid.UUID, state string, o stateOpts) error {
	var v KataVersion
	if err := tx.WithContext(ctx).Select("id", "kata_id", "major", "minor", "patch", "state", "published_at").
		Take(&v, "id = ?", id).Error; err != nil {
		return err
	}
	var k Kata
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&k, "id = ?", v.KataID).Error; err != nil {
		return err
	}
	var everPublished int64
	if err := tx.WithContext(ctx).Model(&KataVersion{}).Where("kata_id = ? AND published_at IS NOT NULL", v.KataID).
		Count(&everPublished).Error; err != nil {
		return err
	}
	upd := map[string]any{"state": state}
	if state != v.State { // an acknowledgement holds for one hold only (held-acknowledge Decision 1)
		upd["acknowledged_at"], upd["acknowledged_by"], upd["acknowledge_note"] = nil, nil, nil
	}
	if state == StatePublished {
		upd["unchecked"] = o.unchecked
		if v.PublishedAt == nil {
			upd["published_at"] = time.Now()
		}
	}
	if r := o.release; r != nil {
		upd["released_at"], upd["released_by"], upd["release_note"] = time.Now(), r.by, r.note
	}
	if err := tx.WithContext(ctx).Model(&KataVersion{}).Where("id = ?", id).Updates(upd).Error; err != nil {
		return err
	}
	var after struct{ LatestVersionID *uuid.UUID }
	if err := tx.WithContext(ctx).Raw(`UPDATE katas SET latest_version_id = (SELECT id FROM kata_versions WHERE kata_id = ?
		AND state = 'published' ORDER BY major DESC, minor DESC, patch DESC LIMIT 1), updated_at = now() WHERE id = ?
		RETURNING latest_version_id`, v.KataID, v.KataID).Scan(&after).Error; err != nil {
		return err
	}
	var repo repos.Repository
	if err := tx.WithContext(ctx).Take(&repo, "id = ?", v.KataID).Error; err != nil {
		return err
	}
	becamePublished := state == StatePublished && v.State != StatePublished
	// The first published version makes the draft readable (private → signed_in), once: a kata its
	// owner made private stays private on later versions.
	if becamePublished && everPublished == 0 && repo.Visibility == repos.VisibilityPrivate {
		if err := tx.WithContext(ctx).Model(&repos.Repository{}).Where("id = ?", repo.ID).
			Updates(map[string]any{"visibility": repos.VisibilitySignedIn, "updated_at": time.Now()}).Error; err != nil {
			return err
		}
	}
	ref, err := Ref(ctx, tx, &repo)
	if err != nil {
		return err
	}
	writers, err := Writers(ctx, tx, &repo)
	if err != nil {
		return err
	}
	admins, err := identity.ActiveAdminIDs(ctx, tx)
	if err != nil {
		return err
	}
	tag := v.Semver().String()
	if err := events.Publish(ctx, tx, events.Event{Type: "kata.version.updated", Users: union(writers, admins),
		Data: map[string]any{"kata": ref, "kataId": repo.ID, "version": tag}}); err != nil {
		return err
	}
	if becamePublished {
		if err := events.Publish(ctx, tx, events.Event{Type: "kata.version.published", Users: writers,
			Data: map[string]any{"kata": ref, "version": tag}}); err != nil {
			return err
		}
	}
	if !sameID(k.LatestVersionID, after.LatestVersionID) {
		for _, f := range s.versionsAdded {
			f(ctx, repo.ID) // pokes (search); the indexer reads latest_version_id after commit
		}
	}
	return nil
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func union(lists ...[]uuid.UUID) []uuid.UUID {
	seen, out := map[uuid.UUID]bool{}, []uuid.UUID{}
	for _, l := range lists {
		for _, u := range l {
			if !seen[u] {
				seen[u] = true
				out = append(out, u)
			}
		}
	}
	return out
}

// applyCheckResult is the state rule for a finished check of version vid (Decision 11): ok and
// advice publish a pending or held version (and clear unchecked on a published one), flagged holds
// the version whatever its state. It notifies the writers and, for a hold, the admins who are not
// writers.
func (s *Service) applyCheckResult(ctx context.Context, tx *gorm.DB, checkID, vid uuid.UUID, outcome string, findings []katacheck.Finding) error {
	var v KataVersion
	if err := tx.WithContext(ctx).Select("id", "state").Take(&v, "id = ?", vid).Error; err != nil {
		return err
	}
	recs, flags := 0, 0
	for _, f := range findings {
		if f.Recommendation != nil && f.Severity != katacheck.SeverityInfo {
			recs++
		}
		if f.Severity == katacheck.SeverityFlag {
			flags++
		}
	}
	if outcome == katacheck.OutcomeFlagged {
		if v.State != StateHeld {
			if err := s.setVersionState(ctx, tx, vid, StateHeld, stateOpts{}); err != nil {
				return err
			}
		}
		hold := *katacheck.HoldReason(outcome, findings)
		if err := notifyVersion(ctx, tx, vid, eventHeld, recs, flags, hold); err != nil {
			return err
		}
		return notifyFlaggedAdmins(ctx, tx, checkID, vid, findings, hold)
	}
	switch v.State {
	case StatePublished:
		return tx.WithContext(ctx).Model(&KataVersion{}).Where("id = ?", vid).Update("unchecked", false).Error
	default:
		if err := s.setVersionState(ctx, tx, vid, StatePublished, stateOpts{}); err != nil {
			return err
		}
		return notifyVersion(ctx, tx, vid, eventPublished, recs, flags, "")
	}
}

// checkFailed is the kind's Failed hook: under allow a failed publish check publishes its pending
// version unchecked; under hold it stays pending (reason check_failed). Other triggers: nothing.
func checkFailed(ctx context.Context, tx *gorm.DB, job ai.Job, code string) error {
	d := checkDepsPtr.Load()
	if d == nil {
		return nil
	}
	p, err := jobPayload(job)
	if err != nil || p.Trigger != TriggerPublish {
		return nil
	}
	set, err := d.ai.Current(ctx, tx)
	if err != nil || set.UncheckedPublish != "allow" {
		return err
	}
	var vids []uuid.UUID
	if err := tx.WithContext(ctx).Raw(`SELECT DISTINCT v.id FROM kata_checks c JOIN kata_versions v ON v.id = c.version_id
		WHERE c.job_id = ? AND c.outcome IS NULL AND v.state = 'pending_check'`, job.ID).Scan(&vids).Error; err != nil {
		return err
	}
	for _, vid := range vids {
		if err := d.svc.setVersionState(ctx, tx, vid, StatePublished, stateOpts{unchecked: true}); err != nil {
			return err
		}
		if err := notifyVersion(ctx, tx, vid, eventPublishedUnchecked, 0, 0, ""); err != nil {
			return err
		}
	}
	return nil
}

// versionInfo loads what notifications name about version vid.
func versionInfo(ctx context.Context, tx *gorm.DB, vid uuid.UUID) (*repos.Repository, string, string, error) {
	var v KataVersion
	if err := tx.WithContext(ctx).Select("id", "kata_id", "major", "minor", "patch").Take(&v, "id = ?", vid).Error; err != nil {
		return nil, "", "", err
	}
	var repo repos.Repository
	if err := tx.WithContext(ctx).Take(&repo, "id = ?", v.KataID).Error; err != nil {
		return nil, "", "", err
	}
	ref, err := Ref(ctx, tx, &repo)
	return &repo, ref, v.Semver().String(), err
}

// notifyVersion sends kata_version_checked to the kata's writers; hold is the hold reason of a held
// version (safety or quality), else "".
func notifyVersion(ctx context.Context, tx *gorm.DB, vid uuid.UUID, event string, recs, flags int, hold string) error {
	repo, ref, tag, err := versionInfo(ctx, tx, vid)
	if err != nil {
		return err
	}
	writers, err := Writers(ctx, tx, repo)
	if err != nil {
		return err
	}
	data := map[string]any{"kata": ref, "version": tag, "event": event, "recommendations": recs, "flags": flags}
	if hold != "" {
		data["hold"] = hold
	}
	return notifications.Notify(ctx, tx, notifications.N{
		Type: TypeKataVersionChecked, Users: writers, Actor: uuid.Nil, KataID: &repo.ID, Data: data,
		Key: fmt.Sprintf("%s:%s:%s", TypeKataVersionChecked, vid, event),
	})
}

// notifyFlaggedAdmins sends kata_check_flagged for check id to every active admin who is not a
// writer of the kata (for a platform kata nobody: its writers are the admins); hold is the reason.
func notifyFlaggedAdmins(ctx context.Context, tx *gorm.DB, checkID, vid uuid.UUID, findings []katacheck.Finding, hold string) error {
	repo, ref, tag, err := versionInfo(ctx, tx, vid)
	if err != nil {
		return err
	}
	writers, err := Writers(ctx, tx, repo)
	if err != nil {
		return err
	}
	admins, err := identity.ActiveAdminIDs(ctx, tx)
	if err != nil {
		return err
	}
	isWriter := map[uuid.UUID]bool{}
	for _, w := range writers {
		isWriter[w] = true
	}
	var users []uuid.UUID
	for _, a := range admins {
		if !isWriter[a] {
			users = append(users, a)
		}
	}
	if len(users) == 0 {
		return nil
	}
	flags, seen, paths := 0, map[string]bool{}, []string{}
	for _, f := range findings {
		if f.Severity != katacheck.SeverityFlag {
			continue
		}
		flags++
		if f.Path != nil && !seen[*f.Path] {
			seen[*f.Path] = true
			paths = append(paths, *f.Path)
		}
	}
	sort.Strings(paths)
	return notifications.Notify(ctx, tx, notifications.N{
		Type: TypeKataCheckFlagged, Users: users, Actor: uuid.Nil, KataID: &repo.ID,
		Data: map[string]any{"kata": ref, "version": tag, "flags": flags, "paths": paths, "check": checkID.String(), "hold": hold},
		Key:  TypeKataCheckFlagged + ":" + checkID.String(),
	})
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func dataInt(d map[string]any, k string) int {
	f, _ := d[k].(float64)
	return int(f)
}

// renderKataVersionChecked renders data {kata, version, event, recommendations, flags, hold}.
func renderKataVersionChecked(r notifications.Row) notifications.Rendered {
	kata := r.KataPath
	if kata == "" {
		kata, _ = r.Data["kata"].(string)
	}
	version, _ := r.Data["version"].(string)
	recs, flags := dataInt(r.Data, "recommendations"), dataInt(r.Data, "flags")
	link := notifications.Link{Label: "Open the checks", Href: "/katas/" + kata + "/settings"}
	name := kata + " " + version
	switch r.Data["event"] {
	case eventHeld:
		if r.Data["hold"] == katacheck.HoldQuality {
			return notifications.Rendered{Title: name + " held: does not meet our quality criteria",
				Text: "The automated check found that the kata cannot be achieved as written; it is not published. " +
					"Open the checks for the findings and recommendations, and push a fixed version.",
				Link: link}
		}
		return notifications.Rendered{Title: fmt.Sprintf("%s held: %s", name, plural(flags, "safety issue", "safety issues")),
			Text: "The automated check flagged the version; it is not published. Open the checks for the findings and recommendations.",
			Link: link}
	case eventReleased:
		return notifications.Rendered{Title: name + " released by an admin",
			Text: "The version is published; see the checks.", Link: link}
	case eventPublishedUnchecked:
		return notifications.Rendered{Title: name + " published without a check",
			Text: "No kata check could run, and this instance publishes unchecked versions. It is checked later.", Link: link}
	}
	title := name + " published, no recommendations"
	if recs > 0 {
		title = fmt.Sprintf("%s published with %s", name, plural(recs, "recommendation", "recommendations"))
	}
	return notifications.Rendered{Title: title, Text: "The automated check passed the version. Open the checks for details.", Link: link}
}

// waitReason is why pending version vid waits (Decision 11), computed per read; "" unless pending.
// ready and reason are CheckReadiness's answer; latest is the version's newest check row.
func waitReason(state string, latest *checkRow, ready bool, reason string) *string {
	if state != StatePendingCheck {
		return nil
	}
	r := waitChecking
	active := latest != nil && latest.Outcome == nil && latest.JobState != nil &&
		(*latest.JobState == "queued" || *latest.JobState == "running")
	failed := latest != nil && latest.Outcome == nil && !active
	switch {
	case !ready && reason != "":
		r = reason
	case active:
		r = waitChecking
	case failed:
		r = waitCheckFailed
	}
	return &r
}

// readiness is CheckReadiness, or checks_off without UseAI.
func (s *Service) readiness(ctx context.Context) (bool, string) {
	d := s.checksFor()
	if d == nil {
		return false, waitChecksOff
	}
	return d.ai.CheckReadiness(ctx)
}

// RunCheckSweep runs the sweep every 2 minutes until ctx ends; one api process at a time sweeps.
func (s *Service) RunCheckSweep(ctx context.Context) {
	t := time.NewTicker(sweepInterval)
	defer t.Stop()
	for {
		if err := s.sweepChecks(ctx); err != nil && ctx.Err() == nil {
			s.log.WarnContext(ctx, "kata check sweep", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// sweepChecks queues a publish check for every pending version without a queued or running check
// whose newest check did not fail in the last 15 minutes, and under allow a deferred
// check for every version published unchecked and not checked since.
func (s *Service) sweepChecks(ctx context.Context) error {
	d := s.checksFor()
	if d == nil {
		return nil
	}
	if ok, _ := d.ai.CheckReadiness(ctx); !ok {
		return nil
	}
	n := 0
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var got bool
		if err := tx.Raw(`SELECT pg_try_advisory_xact_lock(?)`, sweepLockKey).Scan(&got).Error; err != nil || !got {
			return err
		}
		set, err := d.ai.Current(ctx, tx)
		if err != nil {
			return err
		}
		type cand struct {
			ID, KataID uuid.UUID
			CommitSHA  string
		}
		var pending []cand
		if err := tx.Raw(`SELECT v.id, v.kata_id, v.commit_sha FROM kata_versions v WHERE v.state = 'pending_check'
			AND NOT EXISTS (SELECT 1 FROM kata_checks c JOIN ai_jobs j ON j.id = c.job_id
				WHERE c.version_id = v.id AND c.outcome IS NULL AND j.state IN ('queued', 'running'))
			AND NOT EXISTS (SELECT 1 FROM kata_checks c JOIN ai_jobs j ON j.id = c.job_id
				WHERE c.version_id = v.id AND c.outcome IS NULL AND j.state IN ('failed', 'cancelled')
				AND j.finished_at > now() - make_interval(secs => ?))
			ORDER BY v.created_at LIMIT 100`, sweepRetryAfter.Seconds()).Scan(&pending).Error; err != nil {
			return err
		}
		var deferred []cand
		if set.UncheckedPublish == "allow" {
			if err := tx.Raw(`SELECT v.id, v.kata_id, v.commit_sha FROM kata_versions v WHERE v.state = 'published'
				AND v.unchecked AND NOT EXISTS (SELECT 1 FROM kata_checks c WHERE c.version_id = v.id
				AND c.created_at >= v.published_at) ORDER BY v.created_at LIMIT 100`).Scan(&deferred).Error; err != nil {
				return err
			}
		}
		queue := func(c cand, trigger string) error {
			var repo repos.Repository
			if err := tx.Take(&repo, "id = ?", c.KataID).Error; err != nil {
				return err
			}
			ref, err := Ref(ctx, tx, &repo)
			if err != nil {
				return err
			}
			vid := c.ID
			// A savepoint per version: one failure does not stop the others.
			err = tx.Transaction(func(stx *gorm.DB) error {
				_, err := s.queueCheck(ctx, stx, d, checkRequest{repo: &repo, ref: ref, trigger: trigger, versionID: &vid,
					commit: c.CommitSHA, jobUser: repo.OwnerID, dedup: true})
				return err
			})
			if err != nil {
				s.log.WarnContext(ctx, "kata check sweep: not queued", "version", c.ID, "error", err)
				return nil
			}
			n++
			return nil
		}
		for _, c := range pending {
			if err := queue(c, TriggerPublish); err != nil {
				return err
			}
		}
		for _, c := range deferred {
			if err := queue(c, TriggerDeferred); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && n > 0 {
		d.ai.Poke()
		notifications.Poke()
	}
	return err
}

// findingsOf decodes a findings column.
func findingsOf(raw string) []katacheck.Finding {
	var fs []katacheck.Finding
	_ = json.Unmarshal([]byte(raw), &fs)
	return fs
}

// mayManageVersions: writers and admins see pending and held versions and the checks.
func mayManageVersions(u *identity.User, repo *repos.Repository) bool {
	return u != nil && (repos.CanWrite(u, repo) || (u.Role == identity.RoleAdmin && u.Status == identity.StatusActive))
}

// versionItems builds the list items of vs; staff adds each version's newest check, wait reason and
// release.
func (s *Service) versionItems(ctx context.Context, db *gorm.DB, repo *repos.Repository, vs []KataVersion, staff bool) ([]VersionItem, error) {
	items := make([]VersionItem, 0, len(vs))
	var latest map[uuid.UUID]checkRow
	ready, reason := false, ""
	if staff && len(vs) > 0 {
		ids := make([]uuid.UUID, len(vs))
		for i := range vs {
			ids[i] = vs[i].ID
		}
		var rows []checkRow
		if err := db.WithContext(ctx).Raw(`SELECT DISTINCT ON (c.version_id) c.id, c.version_id, c.outcome,
			c.findings::text AS findings, j.state AS job_state
			FROM kata_checks c LEFT JOIN ai_jobs j ON j.id = c.job_id WHERE c.version_id IN ?
			ORDER BY c.version_id, c.created_at DESC, c.id DESC`, ids).Scan(&rows).Error; err != nil {
			return nil, err
		}
		latest = map[uuid.UUID]checkRow{}
		for _, r := range rows {
			latest[*r.VersionID] = r
		}
		ready, reason = s.readiness(ctx)
		var handles []struct {
			ID     uuid.UUID
			Handle string
		}
		if err := db.WithContext(ctx).Raw(`SELECT v.id, u.handle FROM kata_versions v JOIN users u ON u.id = v.released_by
			WHERE v.id IN ?`, ids).Scan(&handles).Error; err != nil {
			return nil, err
		}
		byID := map[uuid.UUID]string{}
		for _, h := range handles {
			byID[h.ID] = h.Handle
		}
		for i := range vs {
			v := &vs[i]
			it := VersionItem{Version: v.Semver().String(), Commit: v.CommitSHA, PublishedAt: v.PublishedAt,
				Title: v.Manifest.Title, State: v.State, Unchecked: v.Unchecked}
			var lp *checkRow
			if r, ok := latest[v.ID]; ok {
				lp = &r
				vc := &VersionCheck{ID: r.ID, Outcome: r.Outcome, State: checkStateOf(r)}
				if r.Outcome != nil {
					fs := findingsOf(r.Findings)
					vc.Counts = katacheck.Count(fs)
					vc.HoldReason = katacheck.HoldReason(*r.Outcome, fs)
				}
				it.Check = vc
			}
			it.WaitReason = waitReason(v.State, lp, ready, reason)
			if it.Check != nil {
				it.Check.WaitReason = it.WaitReason
			}
			if v.ReleasedAt != nil {
				rel := &VersionRelease{At: *v.ReleasedAt, Note: v.ReleaseNote}
				if h, ok := byID[v.ID]; ok {
					rel.By.Handle = &h
				}
				it.Released = rel
			}
			items = append(items, it)
		}
		return items, nil
	}
	for i := range vs {
		v := &vs[i]
		items = append(items, VersionItem{Version: v.Semver().String(), Commit: v.CommitSHA, PublishedAt: v.PublishedAt,
			Title: v.Manifest.Title, State: v.State, Unchecked: v.Unchecked})
	}
	return items, nil
}

// checkStateOf is a check's state from its outcome and job (Decision 2's view rule).
func checkStateOf(r checkRow) string {
	switch {
	case r.Outcome != nil:
		return "done"
	case r.JobState == nil:
		return "failed"
	case *r.JobState == "failed" || *r.JobState == "cancelled":
		return "failed"
	case *r.JobState == "done":
		return "running"
	}
	return *r.JobState
}
