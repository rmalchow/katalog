package gitserver

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// maxBlobRead is how much of a blob the blob endpoint sends: 1 MiB + 1 byte, so a consumer with a
// lower limit can tell that it was exceeded. ponytail: constant; make it a query parameter when a
// consumer needs larger reads.
const maxBlobRead = 1<<20 + 1

const readTimeout = 10 * time.Second

var (
	hexObject  = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	quarantRe  = regexp.MustCompile(`^tmp_objdir-incoming-[A-Za-z0-9]+$`)
	errBadReq  = "bad_request"
	errNotComm = "not_a_commit"
)

// readRepo validates {id} and the optional quarantine parameter and returns the git environment for
// read commands. On failure it has already answered.
func (s *Server) readRepo(w http.ResponseWriter, r *http.Request) (env []string, ok bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return nil, false
	}
	repo := s.repoPath(id)
	if st, err := os.Stat(repo); err != nil || !st.IsDir() {
		httpx.NotFound(w, r)
		return nil, false
	}
	env = append(append(os.Environ(), s.gitConfigEnv()...), "GIT_DIR="+repo)
	if q := r.URL.Query().Get("quarantine"); q != "" {
		if !quarantRe.MatchString(q) {
			httpx.Error(w, http.StatusBadRequest, errBadReq, "malformed quarantine")
			return nil, false
		}
		dir := filepath.Join(repo, "objects", q)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			httpx.Error(w, http.StatusNotFound, "not_found", "quarantine not found")
			return nil, false
		}
		env = append(env, "GIT_OBJECT_DIRECTORY="+dir, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+filepath.Join(repo, "objects"))
	}
	return env, true
}

func (s *Server) gitCmd(ctx context.Context, env []string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, s.git, args...)
	c.Env = env
	return c
}

// refs handles GET /internal/v1/repos/{id}/refs?prefix=refs/tags/.
func (s *Server) refs(w http.ResponseWriter, r *http.Request) {
	prefix := r.URL.Query().Get("prefix")
	if prefix == "" {
		prefix = "refs/"
	}
	if !strings.HasPrefix(prefix, "refs/") || strings.Contains(prefix, "..") {
		httpx.Error(w, http.StatusBadRequest, errBadReq, "prefix must start with refs/ and not contain ..")
		return
	}
	env, ok := s.readRepo(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readTimeout)
	defer cancel()
	out, err := s.gitCmd(ctx, env, "for-each-ref", "--format=%(refname)%00%(objectname)", prefix).Output()
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	type ref struct {
		Ref    string `json:"ref"`
		Object string `json:"object"`
	}
	refs := []ref{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if name, obj, found := strings.Cut(l, "\x00"); found {
			refs = append(refs, ref{name, obj})
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"refs": refs})
}

// tree handles GET /internal/v1/repos/{id}/tree?rev=<object id>[&quarantine=<name>].
func (s *Server) tree(w http.ResponseWriter, r *http.Request) {
	rev := r.URL.Query().Get("rev")
	if !hexObject.MatchString(rev) {
		httpx.Error(w, http.StatusBadRequest, errBadReq, "rev must be a full lowercase hex object id")
		return
	}
	env, ok := s.readRepo(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readTimeout)
	defer cancel()
	out, err := s.gitCmd(ctx, env, "rev-parse", "--verify", "--end-of-options", rev+"^{commit}").Output()
	commit := strings.TrimSpace(string(out))
	if err != nil || !hexObject.MatchString(commit) {
		httpx.Error(w, http.StatusUnprocessableEntity, errNotComm, "not a commit")
		return
	}
	out, err = s.gitCmd(ctx, env, "ls-tree", "-r", "-l", "-z", "--full-tree", commit).Output()
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	type entry struct {
		Path   string `json:"path"`
		Mode   string `json:"mode"`
		Object string `json:"object"`
		Size   int64  `json:"size"`
	}
	entries := []entry{}
	for _, rec := range bytes.Split(out, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		// "<mode> <type> <object> <size>\t<path>", size right-aligned and "-" for submodules
		meta, path, found := strings.Cut(string(rec), "\t")
		f := strings.Fields(meta)
		if !found || len(f) != 4 {
			httpx.Internal(w, io.ErrUnexpectedEOF)
			return
		}
		size, _ := strconv.ParseInt(f[3], 10, 64) // "-" -> 0
		entries = append(entries, entry{path, f[0], f[2], size})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"commit": commit, "entries": entries})
}

// blob handles GET /internal/v1/repos/{id}/blobs/{object}[?quarantine=<name>].
func (s *Server) blob(w http.ResponseWriter, r *http.Request) {
	obj := r.PathValue("object")
	if !hexObject.MatchString(obj) {
		httpx.Error(w, http.StatusBadRequest, errBadReq, "object must be a full lowercase hex object id")
		return
	}
	env, ok := s.readRepo(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readTimeout)
	defer cancel()
	cmd := s.gitCmd(ctx, env, "cat-file", "blob", obj)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err := cmd.Start(); err != nil {
		httpx.Internal(w, err)
		return
	}
	br := bufio.NewReader(pipe)
	_, peekErr := br.Peek(1)
	if peekErr != nil { // no output: empty blob (exit 0) or missing object
		if cmd.Wait() != nil {
			httpx.Error(w, http.StatusNotFound, "not_found", "blob not found")
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	io.Copy(w, io.LimitReader(br, maxBlobRead))
	cancel() // kills git if the blob is larger than the cap
	cmd.Wait()
}
