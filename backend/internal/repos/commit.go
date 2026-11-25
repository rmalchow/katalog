package repos

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// File is one file to write; Mode is "100644" (default when empty) or "100755".
type File struct {
	Path    string
	Content []byte
	Mode    string
}

// CommitResult: Parent is empty for a root commit; Created is false when nothing changed (Commit
// is then the unchanged tip).
type CommitResult struct {
	Commit  string `json:"commit"`
	Parent  string `json:"parent"`
	Created bool   `json:"created"`
}

var ErrRefMoved = errors.New("ref moved during commit")

type commitFile struct {
	Path    string `json:"path"`
	Content []byte `json:"content"`
	Mode    string `json:"mode,omitempty"`
}

type commitRequest struct {
	Ref     string       `json:"ref"`
	Message string       `json:"message"`
	Files   []commitFile `json:"files"`
	Delete  []string     `json:"delete"`
}

// Commit writes files and deletions onto ref as one commit (see the git binary's commits endpoint).
// ErrRefMoved, ErrGitUnavailable; 400/404 from the git binary are plain errors (a bug).
func (s *Service) Commit(ctx context.Context, repoID uuid.UUID, ref, message string, files []File, del []string) (CommitResult, error) {
	if !s.Enabled() {
		return CommitResult{}, ErrGitUnavailable
	}
	req := commitRequest{Ref: ref, Message: message, Files: make([]commitFile, len(files)), Delete: del}
	if req.Delete == nil {
		req.Delete = []string{} // never null
	}
	for i, f := range files {
		req.Files[i] = commitFile{f.Path, f.Content, f.Mode}
	}
	return s.git.commit(ctx, repoID, req)
}
