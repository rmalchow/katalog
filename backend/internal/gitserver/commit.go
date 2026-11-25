package gitserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

const (
	commitTimeout    = 60 * time.Second
	commitMaxBody    = 24 << 20
	commitMaxContent = 16 << 20
	commitMaxFiles   = 1000
	commitMaxMessage = 4096
	commitAttempts   = 3
	zeroObject       = "0000000000000000000000000000000000000000"
)

// ValidGeneratedPath checks a path written by a generated commit (and an agent definition's
// skillsDir / files[].path; manifest mirrors this check, the tests feed both the same table).
func ValidGeneratedPath(p string) error {
	if !fs.ValidPath(p) || p == "." {
		return fmt.Errorf("%q is not a clean relative path", p)
	}
	for _, el := range strings.Split(p, "/") {
		if strings.EqualFold(el, ".git") {
			return fmt.Errorf("%q contains a .git element", p)
		}
	}
	if p == "attempts" || strings.HasPrefix(p, "attempts/") {
		return fmt.Errorf("%q is in attempts/", p)
	}
	return nil
}

type commitFile struct {
	Path    string `json:"path"`
	Content []byte `json:"content"`
	Mode    string `json:"mode"`
}

type commitRequest struct {
	Ref     string       `json:"ref"`
	Message string       `json:"message"`
	Files   []commitFile `json:"files"`
	Delete  []string     `json:"delete"`
}

// validate checks everything but the ref; the error message is safe for the client.
func (b *commitRequest) validate() error {
	if n := len(b.Message); n == 0 || n > commitMaxMessage || !utf8.ValidString(b.Message) || strings.ContainsRune(b.Message, 0) {
		return errors.New("message must be 1-4096 bytes of UTF-8 without NUL")
	}
	if len(b.Files)+len(b.Delete) == 0 {
		return errors.New("files and delete are both empty")
	}
	if len(b.Files) > commitMaxFiles {
		return errors.New("more than 1000 files")
	}
	seen := map[string]bool{}
	files := map[string]bool{}
	total := 0
	for i := range b.Files {
		f := &b.Files[i]
		switch f.Mode {
		case "":
			f.Mode = "100644"
		case "100644", "100755":
		default:
			return fmt.Errorf("%s: mode must be 100644 or 100755", f.Path)
		}
		if total += len(f.Content); total > commitMaxContent {
			return errors.New("total file content exceeds 16 MiB")
		}
		files[f.Path] = true
	}
	paths := append([]string{}, b.Delete...)
	for _, f := range b.Files {
		paths = append(paths, f.Path)
	}
	for _, p := range paths {
		if err := ValidGeneratedPath(p); err != nil {
			return err
		}
		if seen[p] {
			return fmt.Errorf("%s: path given twice", p)
		}
		seen[p] = true
	}
	for p := range files {
		for i := range len(p) {
			if p[i] == '/' && files[p[:i]] {
				return fmt.Errorf("%s: below the file %s", p, p[:i])
			}
		}
	}
	return nil
}

// commit handles POST /internal/v1/repos/{id}/commits: writes files and deletions onto ref as one
// commit on top of whatever its tip is.
func (s *Server) commit(w http.ResponseWriter, r *http.Request) {
	repo, ok := s.repoDir(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	var body commitRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, commitMaxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		var tooBig *http.MaxBytesError
		msg := "request body is not a valid commit request"
		if errors.As(err, &tooBig) {
			msg = "request body too large"
		}
		httpx.Error(w, http.StatusBadRequest, errBadReq, msg)
		return
	}
	if err := body.validate(); err != nil {
		httpx.Error(w, http.StatusBadRequest, errBadReq, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), commitTimeout)
	defer cancel()
	if !strings.HasPrefix(body.Ref, "refs/heads/") {
		httpx.Error(w, http.StatusBadRequest, errBadReq, "ref must be a valid ref under refs/heads/")
		return
	}
	if !s.validRef(ctx, w, "ref", body.Ref) {
		return
	}

	tmp, err := os.MkdirTemp("", "katalog-commit-")
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer os.RemoveAll(tmp)
	env := append(append(os.Environ(), s.gitConfigEnv()...), "GIT_DIR="+repo,
		"GIT_INDEX_FILE="+filepath.Join(tmp, "index"),
		"GIT_AUTHOR_NAME=Katalog", "GIT_AUTHOR_EMAIL=noreply@katalog.invalid",
		"GIT_COMMITTER_NAME=Katalog", "GIT_COMMITTER_EMAIL=noreply@katalog.invalid")
	git := func(stdin string, args ...string) (string, error) {
		c := exec.CommandContext(ctx, s.git, args...)
		c.Env = env
		c.Stdin = strings.NewReader(stdin)
		out, err := c.Output()
		return strings.TrimSpace(string(out)), err
	}
	tip := func() string { // "" when the ref does not exist (yet)
		out, _ := git("", "rev-parse", "--verify", "--quiet", body.Ref+"^{commit}")
		return out
	}

	// Deletes first, then files: --index-info turns on update-index's --replace, so a file replacing a
	// directory of the parent tree, or a path below one of its files, drops the conflicting entries.
	var info strings.Builder
	for _, p := range body.Delete {
		fmt.Fprintf(&info, "0 %s\t%s\n", zeroObject, p)
	}
	for _, f := range body.Files {
		// ponytail: one hash-object per file; a workspace has about a dozen. Upgrade: git fast-import.
		blob, err := git(string(f.Content), "hash-object", "-w", "--stdin")
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		fmt.Fprintf(&info, "%s %s\t%s\n", f.Mode, blob, f.Path)
	}

	for range commitAttempts {
		parent := tip()
		readTree := []string{"read-tree", "--empty"}
		if parent != "" {
			readTree = []string{"read-tree", parent}
		}
		if _, err := git("", readTree...); err != nil {
			httpx.Internal(w, err)
			return
		}
		if _, err := git(info.String(), "update-index", "--index-info"); err != nil {
			httpx.Internal(w, err)
			return
		}
		tree, err := git("", "write-tree")
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if parent != "" {
			if pt, _ := git("", "rev-parse", parent+"^{tree}"); pt == tree {
				var grand any
				if g, err := git("", "rev-parse", "--verify", "--quiet", parent+"^1"); err == nil {
					grand = g
				}
				httpx.WriteJSON(w, http.StatusOK, map[string]any{"ref": body.Ref, "commit": parent, "parent": grand, "created": false})
				return
			}
		}
		args := []string{"commit-tree", tree, "-F", "-"}
		if parent != "" {
			args = append(args, "-p", parent)
		}
		commit, err := git(body.Message, args...)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		update := "create " + body.Ref + " " + commit
		if parent != "" {
			update = "update " + body.Ref + " " + commit + " " + parent
		}
		if s.beforeUpdateRef != nil {
			s.beforeUpdateRef()
		}
		if _, err := git(update+"\n", "update-ref", "--stdin"); err != nil {
			if tip() == parent { // the ref did not move: a real failure, not a race
				httpx.Internal(w, err)
				return
			}
			continue
		}
		var p any
		if parent != "" {
			p = parent
		}
		httpx.WriteJSON(w, http.StatusCreated, map[string]any{"ref": body.Ref, "commit": commit, "parent": p, "created": true})
		return
	}
	httpx.Error(w, http.StatusConflict, "ref_moved", body.Ref+" kept moving during the commit")
}
