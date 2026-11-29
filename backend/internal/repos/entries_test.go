package repos

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestEntriesAndBlob: Entries lists every entry with its blob id without reading a blob; Blob reads
// one by id (platform-reviews design.md Decision 7).
func TestEntriesAndBlob(t *testing.T) {
	t.Parallel()
	git := newKataGit(t, false)
	s := treeService(t, git)
	commit, entries, err := s.Entries(t.Context(), uuid.New(), testCommit)
	if err != nil || commit != testCommit {
		t.Fatalf("Entries: %q, %v", commit, err)
	}
	if len(entries) != len(git.entries) {
		t.Fatalf("got %d entries, want %d", len(entries), len(git.entries))
	}
	byPath := map[string]Entry{}
	for _, e := range entries {
		byPath[e.Path] = e
	}
	link, sub, pool := byPath["docs/LINK.md"], byPath["vendor/lib"], byPath["pool.go"]
	if link.Mode != modeSymlink || sub.Mode != modeSubmodule || pool.Object == "" || pool.Size == 0 {
		t.Fatalf("entries: link %+v, submodule %+v, pool %+v", link, sub, pool)
	}
	for _, seen := range git.Seen() {
		if strings.HasPrefix(seen, "blobs") {
			t.Fatalf("Entries read a blob: %v", git.Seen())
		}
	}
	b, err := s.Blob(t.Context(), uuid.New(), pool.Object)
	if err != nil || string(b) != string(git.blobs[pool.Object]) {
		t.Fatalf("Blob: %v", err)
	}
}

func TestEntriesDisabled(t *testing.T) {
	t.Parallel()
	s := New(nil, Config{PublicURL: testPublicURL})
	if _, _, err := s.Entries(t.Context(), uuid.New(), testCommit); !errors.Is(err, ErrGitUnavailable) {
		t.Fatalf("Entries without git: %v", err)
	}
	if _, err := s.Blob(t.Context(), uuid.New(), "x"); !errors.Is(err, ErrGitUnavailable) {
		t.Fatalf("Blob without git: %v", err)
	}
}
