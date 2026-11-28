package katas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas/katacheck"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const (
	maxCheckWait         = 110 // seconds; under the common 120 s proxy idle timeouts
	maxCheckWaitsPerUser = 16  // waiting requests per user per api process
)

// checkError is a refusal with its own status and code.
type checkError struct {
	status    int
	code, msg string
}

func (e *checkError) Error() string { return e.code + ": " + e.msg }

func errChecksOff() error {
	return &checkError{http.StatusConflict, "ai_off", "Kata checks are not enabled on this instance."}
}

var errTooManyCheckWaits = &checkError{http.StatusTooManyRequests, "too_many_waits",
	"too many waiting requests; wait for one to finish"}

// failCheck answers err: a checkError with its own code, anything else as fail does.
func failCheck(w http.ResponseWriter, err error) bool {
	var ce *checkError
	if errors.As(err, &ce) {
		httpx.Error(w, ce.status, ce.code, ce.msg)
		return true
	}
	return fail(w, err)
}

func shortSHA(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

// emptyBody accepts no body or {}; false when it has answered 400.
func emptyBody(w http.ResponseWriter, r *http.Request) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body could not be read")
		return false
	}
	if b := strings.TrimSpace(string(body)); b != "" {
		var m map[string]json.RawMessage
		if json.Unmarshal([]byte(b), &m) != nil || len(m) > 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "the request takes no body, or {}")
			return false
		}
	}
	return true
}

// readAccess resolves the kata of a checks read (Decision 10): admins read every kata's checks,
// writers their own; another user who may see the kata gets 403, anyone else 404.
func (h *Handlers) readAccess(w http.ResponseWriter, r *http.Request) (*repos.Repository, string, *identity.User, bool) {
	u, _ := identity.UserFrom(r.Context())
	segment := identity.NormalizeHandle(r.PathValue("owner"))
	repo, err := h.S.Repos.Lookup(r.Context(), segment, r.PathValue("name"))
	if err == nil && repo.Kind != repos.KindKata {
		err = ErrNotFound
	}
	if fail(w, err) {
		return nil, "", nil, false
	}
	switch {
	case u.Role == identity.RoleAdmin, repos.CanWrite(u, repo):
		return repo, segment, u, true
	case visible(u, repo) == nil && repos.CanRead(u, repo):
		httpx.Error(w, http.StatusForbidden, "forbidden", "only the kata's authors and admins can read its checks")
	default:
		httpx.NotFound(w, r)
	}
	return nil, "", nil, false
}

// checkState is the answer for one check row as u sees it.
func (s *Service) checkState(ctx context.Context, db *gorm.DB, u *identity.User, repo *repos.Repository, id uuid.UUID) (*CheckState, error) {
	h, err := s.header(ctx, db)
	if err != nil {
		return nil, err
	}
	rows, err := loadChecks(ctx, db, "c.id = ? AND c.kata_id = ?", id, repo.ID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	q, err := quotaFor(ctx, db, h, repos.CanWrite(u, repo), u.ID)
	if err != nil {
		return nil, err
	}
	cv := []CheckView{h.view(rows[0])}
	if err := attachReuse(ctx, db, cv); err != nil {
		return nil, err
	}
	return &CheckState{Check: cv[0], KataChecks: h.kataChecks(), Disclosure: h.disclosure, Quota: q}, nil
}

// RequestCheck is a dry run of main by u (Decision 9); created is false when an existing check of
// the same commit answers.
func (s *Service) RequestCheck(ctx context.Context, u *identity.User, repo *repos.Repository, ref string) (*CheckState, bool, error) {
	db := s.DB.WithContext(ctx)
	// 2: writers only (1, readable, was settled by Find)
	if !repos.CanWrite(u, repo) {
		return nil, false, ErrForbidden
	}
	// 3: checks on
	d, set, on, err := s.checkSettings(ctx, db)
	if err != nil {
		return nil, false, err
	}
	if !on {
		return nil, false, errChecksOff()
	}
	// 4: main exists
	refs, err := s.git.Refs(ctx, repo.ID, "refs/heads/main")
	if err != nil {
		return nil, false, err
	}
	commit := ""
	for _, r := range refs {
		if r.Name == "refs/heads/main" {
			commit = r.Object
		}
	}
	if commit == "" {
		return nil, false, &checkError{http.StatusConflict, "empty_repository",
			"Nothing is pushed to main yet. Push it first: git push origin main."}
	}
	// 5: the manifest at that commit loads (Tree resolves the commit id)
	tree, resolved, err := s.git.Tree(ctx, repo.ID, commit, "")
	if err != nil {
		return nil, false, err
	}
	commit = resolved
	if _, err := manifest.Load(tree); err != nil {
		var me manifest.Errors
		if !errors.As(err, &me) {
			return nil, false, err
		}
		parts := make([]string, 0, 5)
		for i, e := range me {
			if i == 5 {
				break
			}
			parts = append(parts, e.Error())
		}
		return nil, false, &checkError{http.StatusUnprocessableEntity, "manifest_invalid",
			fmt.Sprintf("The manifest at main (%s) is invalid: %s. Run katalog kata validate.", shortSHA(commit), strings.Join(parts, "; "))}
	}
	// 6: the required material fits (reads git)
	if _, err := s.checkInput(ctx, repo, ref, "main", commit, set.MaxInputTokens); err != nil {
		var tl *katacheck.TooLargeError
		if errors.As(err, &tl) {
			return nil, false, &checkError{http.StatusUnprocessableEntity, "kata_too_large", tl.Error()}
		}
		if errors.Is(err, repos.ErrGitUnavailable) || errors.Is(err, errManifestGone) {
			return nil, false, repos.ErrGitUnavailable
		}
		return nil, false, err
	}
	// 7–9: under the katas row lock: duplicate, quota, insert
	var checkID uuid.UUID
	created := false
	err = db.Transaction(func(tx *gorm.DB) error {
		var k Kata
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&k, "id = ?", repo.ID).Error; err != nil {
			return err
		}
		// The duplicate test (Enqueue with the digest) comes before the quota: re-asking is free. A
		// refused quota rolls the queued job back with the transaction.
		uid := u.ID
		q, err := s.queueCheck(ctx, tx, d, checkRequest{repo: repo, ref: ref, trigger: TriggerDryRun, commit: commit,
			requestedBy: &uid, jobUser: &uid, dedup: true})
		switch {
		case errors.Is(err, ai.ErrAIOff):
			return errChecksOff()
		case err != nil:
			return err
		}
		if q.duplicate {
			var ids []uuid.UUID
			// The job's first row is the check that made the call; later rows only reuse it (held-acknowledge Decision 4).
			if err := tx.Raw(`SELECT COALESCE(reused_from, id) FROM kata_checks WHERE job_id = ? ORDER BY created_at, id LIMIT 1`, q.job.ID).
				Scan(&ids).Error; err != nil {
				return err
			}
			if len(ids) > 0 {
				checkID = ids[0]
				return nil
			}
			// A job without rows: attach a dry-run row to it, free of charge.
			checkID = q.checkID
			return tx.Exec(`INSERT INTO kata_checks (id, kata_id, commit_sha, trigger, requested_by, job_id, prompt_version, created_at)
				VALUES (?, ?, ?, 'dry_run', ?, ?, ?, now())`, checkID, repo.ID, commit, u.ID, q.job.ID, katacheck.PromptVersion).Error
		}
		used, next, err := dryRunQuota(ctx, tx, u.ID)
		if err != nil {
			return err
		}
		// The row just inserted is counted already.
		if per := set.Limits.ChecksPerAuthorPerDay; used > per {
			msg := fmt.Sprintf("You have used your %d kata checks of the last 24 hours", per)
			if !next.IsZero() && per > 0 {
				msg += "; the next one is possible after " + next.UTC().Format("15:04") + " UTC"
			}
			return &checkError{http.StatusTooManyRequests, "ai_quota_checks", msg + "."}
		}
		checkID, created = q.checkID, true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if created {
		d.ai.Poke()
	}
	st, err := s.checkState(ctx, db, u, repo, checkID)
	return st, created, err
}

// CreateCheck: POST /api/v1/katas/{owner}/{name}/checks, no body or {}; 202 when queued, 200 with an
// existing check of the same commit.
func (h *Handlers) CreateCheck(w http.ResponseWriter, r *http.Request) {
	if !emptyBody(w, r) {
		return
	}
	repo, segment, u, ok := h.find(w, r)
	if !ok {
		return
	}
	st, created, err := h.S.RequestCheck(r.Context(), u, repo, segment+"/"+repo.Name)
	if failCheck(w, err) {
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusAccepted
	}
	httpx.WriteJSON(w, status, st)
}

func pageParams(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	q := r.URL.Query()
	offset, limit := 0, 20
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "offset must be a non-negative integer")
			return 0, 0, false
		}
		offset = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "limit must be an integer from 1 to 100")
			return 0, 0, false
		}
		limit = n
	}
	return offset, limit, true
}

// ListChecks: GET /api/v1/katas/{owner}/{name}/checks?version=&offset=&limit=, newest first.
func (h *Handlers) ListChecks(w http.ResponseWriter, r *http.Request) {
	repo, _, u, ok := h.readAccess(w, r)
	if !ok {
		return
	}
	offset, limit, ok := pageParams(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	db := h.S.DB.WithContext(ctx)
	// A check that reuses another's result is no check of its own: its original lists it (held-acknowledge
	// Decision 4), and a version filter finds the original through it.
	where, args := "c.kata_id = ? AND c.reused_from IS NULL", []any{repo.ID}
	switch ver := r.URL.Query().Get("version"); ver {
	case "":
	case "main":
		where += " AND c.version_id IS NULL"
	default:
		sv, err := ParseVersion(ver)
		if err != nil {
			httpx.NotFound(w, r)
			return
		}
		var kv KataVersion
		if err := db.Select("id").Take(&kv, "kata_id = ? AND major = ? AND minor = ? AND patch = ?", repo.ID,
			sv.Major, sv.Minor, sv.Patch).Error; err != nil {
			fail(w, err)
			return
		}
		where += " AND (c.version_id = ? OR EXISTS (SELECT 1 FROM kata_checks u WHERE u.reused_from = c.id AND u.version_id = ?))"
		args = append(args, kv.ID, kv.ID)
	}
	var total int64
	if err := db.Raw(`SELECT count(*) FROM kata_checks c WHERE `+where, args...).Scan(&total).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	rows, err := loadChecks(ctx, db, where+" ORDER BY c.created_at DESC, c.id DESC OFFSET ? LIMIT ?", append(args, offset, limit)...)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	hd, err := h.S.header(ctx, db)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	q, err := quotaFor(ctx, db, hd, repos.CanWrite(u, repo), u.ID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	out := CheckList{Checks: make([]CheckView, 0, len(rows)), Total: total, KataChecks: hd.kataChecks(),
		Disclosure: hd.disclosure, Quota: q}
	for _, row := range rows {
		out.Checks = append(out.Checks, hd.view(row))
	}
	if err := attachReuse(ctx, db, out.Checks); err != nil {
		httpx.Internal(w, err)
		return
	}
	if int64(offset+len(rows)) < total {
		n := offset + len(rows)
		out.NextOffset = &n
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Long-polls of kata checks per user in this api process.
var (
	checkWaitMu sync.Mutex
	checkWaits  = map[uuid.UUID]int{}
)

func (s *Service) acquireCheckWait(user uuid.UUID) bool {
	checkWaitMu.Lock()
	defer checkWaitMu.Unlock()
	if checkWaits[user] >= maxCheckWaitsPerUser {
		return false
	}
	checkWaits[user]++
	return true
}

func (s *Service) releaseCheckWait(user uuid.UUID) {
	checkWaitMu.Lock()
	defer checkWaitMu.Unlock()
	if checkWaits[user]--; checkWaits[user] <= 0 {
		delete(checkWaits, user)
	}
}

// checkRelevant: an ai.job.updated naming check id or kata, or a Resync.
func checkRelevant(d events.Delivery, id, kata uuid.UUID) bool {
	switch d.Type {
	case events.Resync:
		return true
	case "ai.job.updated":
	default:
		return false
	}
	var data struct {
		Check  uuid.UUID `json:"check"`
		KataID uuid.UUID `json:"kataId"`
	}
	return json.Unmarshal(d.Data, &data) == nil && (data.Check == id || data.KataID == kata)
}

func checkFinal(st string) bool { return st != "queued" && st != "running" }

// GetCheck: GET /api/v1/katas/{owner}/{name}/checks/{id}?wait=0..110, long-polling as platform
// reviews do: subscribe to the caller's events, read, then wait for a relevant event, the deadline,
// a hub drain or the client leaving.
func (h *Handlers) GetCheck(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	wait := 0
	if v := r.URL.Query().Get("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > maxCheckWait {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "wait must be 0 to 110 seconds")
			return
		}
		wait = n
	}
	repo, _, u, ok := h.readAccess(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	db := h.S.DB.WithContext(ctx)
	st, err := h.S.checkState(ctx, db, u, repo, id)
	if failCheck(w, err) {
		return
	}
	d := h.S.checksFor()
	if wait == 0 || checkFinal(st.Check.State) || d == nil || d.hub == nil {
		httpx.WriteJSON(w, http.StatusOK, st)
		return
	}
	if !h.S.acquireCheckWait(u.ID) {
		failCheck(w, errTooManyCheckWaits)
		return
	}
	defer h.S.releaseCheckWait(u.ID)
	sub := d.hub.Subscribe(u.ID)
	defer sub.Close()
	reread := func() bool {
		if st, err = h.S.checkState(ctx, db, u, repo, id); err != nil {
			if ctx.Err() == nil {
				failCheck(w, err)
			}
			return false
		}
		return true
	}
	if !reread() {
		return
	}
	deadline := time.NewTimer(time.Duration(wait) * time.Second)
	defer deadline.Stop()
	for !checkFinal(st.Check.State) {
		select {
		case ev := <-sub.C:
			if !checkRelevant(ev, id, repo.ID) {
				continue
			}
		case <-sub.Done:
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
			return
		}
		if !reread() {
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}
