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

// Limits of the log endpoint: commits listed (the newest maxLogCommits by default and at most),
// paths listed per commit.
const (
	maxLogCommits = 100
	maxLogPaths   = 20
)

// logCommit is one commit of the log endpoint.
type logCommit struct {
	Short   string    `json:"short"`
	Time    time.Time `json:"time"` // author time, UTC
	Subject string    `json:"subject"`
	Paths   []string  `json:"paths"` // changed paths, at most maxLogPaths
	More    int       `json:"more"`  // changed paths not listed
}

// log handles GET /internal/v1/repos/{id}/log?from=<object id>&to=<object id>[&max=<n>]: the commits
// reachable from to and not from from, oldest first, the newest max of them (default and limit 100),
// each with short id, author time, subject and changed paths, and the total count. It reads only
// commit metadata (questionnaires-in-git Decision 12).
func (s *Server) log(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if !hexObject.MatchString(from) || !hexObject.MatchString(to) {
		httpx.Error(w, http.StatusBadRequest, errBadReq, "from and to must be full lowercase hex object ids")
		return
	}
	limit := maxLogCommits
	if m := q.Get("max"); m != "" {
		n, err := strconv.Atoi(m)
		if err != nil || n < 1 || n > maxLogCommits {
			httpx.Error(w, http.StatusBadRequest, errBadReq, "max must be from 1 to 100")
			return
		}
		limit = n
	}
	env, ok := s.readRepo(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readTimeout)
	defer cancel()
	for _, rev := range []string{from, to} {
		if err := s.gitCmd(ctx, env, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}").Run(); err != nil {
			httpx.Error(w, http.StatusUnprocessableEntity, errNotComm, "not a commit")
			return
		}
	}
	rng := from + ".." + to
	out, err := s.gitCmd(ctx, env, "rev-list", "--count", rng).Output()
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	total, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	// -n limits before --reverse orders, so this is the newest limit commits, oldest first.
	out, err = s.gitCmd(ctx, env, "-c", "core.quotePath=false", "log", "-n", strconv.Itoa(limit), "--reverse",
		"--no-renames", "--name-only", "--format=%x1e%h%x1f%aI%x1f%s", rng).Output()
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	commits := []logCommit{}
	for _, rec := range strings.Split(string(out), "\x1e") {
		if rec == "" {
			continue
		}
		head, rest, _ := strings.Cut(rec, "\n")
		f := strings.SplitN(head, "\x1f", 3)
		if len(f) != 3 {
			httpx.Internal(w, io.ErrUnexpectedEOF)
			return
		}
		at, _ := time.Parse(time.RFC3339, f[1])
		c := logCommit{Short: f[0], Time: at.UTC(), Subject: f[2], Paths: []string{}}
		for _, p := range strings.Split(rest, "\n") {
			switch {
			case p == "":
			case len(c.Paths) < maxLogPaths:
				c.Paths = append(c.Paths, p)
			default:
				c.More++
			}
		}
		commits = append(commits, c)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"commits": commits, "total": total})
}
