package gitserver

import (
	"errors"
	"net/http"
	"os"
	"os/exec"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

type createResp struct {
	ID      string `json:"id"`
	Created bool   `json:"created"`
}

// createRepo handles PUT /internal/v1/repos/{id}: idempotent creation of an empty bare repo.
func (s *Server) createRepo(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "id must be a UUID")
		return
	}
	final := s.repoPath(id)
	if _, err := os.Stat(final); err == nil {
		httpx.WriteJSON(w, http.StatusOK, createResp{id.String(), false})
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		httpx.Internal(w, err)
		return
	}
	tmp, err := os.MkdirTemp(s.o.RepoRoot, ".tmp-"+id.String()+"-")
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	cmd := exec.CommandContext(r.Context(), s.git, "init", "--bare", "--initial-branch=main", tmp)
	cmd.Env = append(os.Environ(), s.gitConfigEnv()...)
	if out, err := cmd.CombinedOutput(); err != nil {
		os.RemoveAll(tmp)
		httpx.Internal(w, errors.New("git init: "+err.Error()+": "+string(out)))
		return
	}
	if err := os.Rename(tmp, final); err != nil {
		os.RemoveAll(tmp)
		if _, serr := os.Stat(final); serr == nil { // lost a race with a concurrent PUT
			httpx.WriteJSON(w, http.StatusOK, createResp{id.String(), false})
			return
		}
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, createResp{id.String(), true})
}

// removeRepo handles DELETE /internal/v1/repos/{id}: idempotent removal of the bare repo, 204 also
// when there is none.
// ponytail: RemoveAll in place; a failure halfway leaves a broken repo that a repeated DELETE finishes.
func (s *Server) removeRepo(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "id must be a UUID")
		return
	}
	if err := os.RemoveAll(s.repoPath(id)); err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
