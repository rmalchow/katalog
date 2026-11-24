package gitserver

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

const fetchTimeout = 60 * time.Second

// repoDir resolves an existing repository id to its directory, else answers 404.
func (s *Server) repoDir(w http.ResponseWriter, r *http.Request, id string) (string, bool) {
	u, err := uuid.Parse(id)
	if err == nil {
		dir := s.repoPath(u)
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir, true
		}
	}
	httpx.NotFound(w, r)
	return "", false
}

// validObject answers 400 unless object is a full lowercase hex object id.
func validObject(w http.ResponseWriter, object string) bool {
	if !hexObject.MatchString(object) {
		httpx.Error(w, http.StatusBadRequest, errBadReq, "object must be a full lowercase hex object id")
		return false
	}
	return true
}

// validRef answers 400 unless ref is under refs/heads/ or refs/tags/ and well formed.
func (s *Server) validRef(ctx context.Context, w http.ResponseWriter, name, ref string) bool {
	ok := (strings.HasPrefix(ref, "refs/heads/") || strings.HasPrefix(ref, "refs/tags/")) && !strings.Contains(ref, "..")
	if ok {
		ok = exec.CommandContext(ctx, s.git, "check-ref-format", ref).Run() == nil
	}
	if !ok {
		httpx.Error(w, http.StatusBadRequest, errBadReq, name+" must be a valid ref under refs/heads/ or refs/tags/")
	}
	return ok
}

// gitIn runs git with GIT_DIR=repo and the hermetic config; the error is an *exec.ExitError for a
// non-zero exit.
func (s *Server) gitIn(ctx context.Context, repo, stdin string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, s.git, args...)
	c.Env = append(append(os.Environ(), s.gitConfigEnv()...), "GIT_DIR="+repo)
	c.Stdin = strings.NewReader(stdin)
	var out bytes.Buffer
	c.Stdout = &out
	err := c.Run()
	return strings.TrimSpace(out.String()), err
}

// isCommit reports whether object is a commit in repo.
func (s *Server) isCommit(ctx context.Context, repo, object string) bool {
	out, err := s.gitIn(ctx, repo, "", "cat-file", "-t", object)
	return err == nil && out == "commit"
}

// createRef creates ref at object (create-only) and answers 201, 200 (already there) or 409.
func (s *Server) createRef(ctx context.Context, w http.ResponseWriter, repo, ref, object string) {
	answer := func(cur string) {
		if cur == object {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{"ref": ref, "object": object, "created": false})
		} else {
			httpx.Error(w, http.StatusConflict, "ref_exists", ref+" points at another object")
		}
	}
	if cur, err := s.gitIn(ctx, repo, "", "rev-parse", "--verify", "--quiet", ref); err == nil {
		answer(cur)
		return
	}
	if _, err := s.gitIn(ctx, repo, "create "+ref+" "+object+"\n", "update-ref", "--stdin"); err != nil {
		// lost a race: the ref exists now, answer from it
		if cur, err2 := s.gitIn(ctx, repo, "", "rev-parse", "--verify", "--quiet", ref); err2 == nil {
			answer(cur)
			return
		}
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"ref": ref, "object": object, "created": true})
}

// createRefHandler handles POST /internal/v1/repos/{id}/refs.
func (s *Server) createRefHandler(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Ref           string `json:"ref"`
		Object        string `json:"object"`
		ReachableFrom string `json:"reachableFrom"`
	}
	if err := httpx.ReadJSON(w, r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, errBadReq, err.Error())
		return
	}
	repo, ok := s.repoDir(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readTimeout)
	defer cancel()
	if !validObject(w, body.Object) || !s.validRef(ctx, w, "ref", body.Ref) ||
		(body.ReachableFrom != "" && !s.validRef(ctx, w, "reachableFrom", body.ReachableFrom)) {
		return
	}
	if !s.isCommit(ctx, repo, body.Object) {
		httpx.Error(w, http.StatusUnprocessableEntity, errNotComm, "object is not a commit in this repository")
		return
	}
	if body.ReachableFrom != "" {
		notReachable := func() {
			httpx.Error(w, http.StatusUnprocessableEntity, "not_reachable", "object is not reachable from "+body.ReachableFrom)
		}
		if _, err := s.gitIn(ctx, repo, "", "rev-parse", "--verify", "--quiet", body.ReachableFrom); err != nil {
			notReachable()
			return
		}
		if _, err := s.gitIn(ctx, repo, "", "merge-base", "--is-ancestor", body.Object, body.ReachableFrom); err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) && ee.ExitCode() == 1 {
				notReachable()
			} else {
				httpx.Internal(w, err)
			}
			return
		}
	}
	s.createRef(ctx, w, repo, body.Ref, body.Object)
}

// fetchHandler handles POST /internal/v1/repos/{id}/fetch: fetch one commit (and its history) from
// another repository of the same root and point ref at it.
func (s *Server) fetchHandler(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source string `json:"source"`
		Object string `json:"object"`
		Ref    string `json:"ref"`
	}
	if err := httpx.ReadJSON(w, r, &body); err != nil {
		httpx.Error(w, http.StatusBadRequest, errBadReq, err.Error())
		return
	}
	repo, ok := s.repoDir(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	src, ok := s.repoDir(w, r, body.Source)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), fetchTimeout)
	defer cancel()
	if !validObject(w, body.Object) || !s.validRef(ctx, w, "ref", body.Ref) {
		return
	}
	if !s.isCommit(ctx, src, body.Object) {
		httpx.Error(w, http.StatusUnprocessableEntity, errNotComm, "object is not a commit in the source repository")
		return
	}
	// ponytail: relies on protocol v2 accepting a want of any reachable commit (git >= 2.26); if a
	// git version refuses, add --upload-pack='git -c uploadpack.allowAnySHA1InWant=true upload-pack'.
	if _, err := s.gitIn(ctx, repo, "", "fetch", "--no-tags", "--no-write-fetch-head", src, body.Object); err != nil {
		httpx.Internal(w, err)
		return
	}
	s.createRef(ctx, w, repo, body.Ref, body.Object)
}
