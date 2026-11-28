package katas

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/katas/katacheck"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// blobReader is the part of *repos.Service a kata check reads; tests replace it.
type blobReader interface {
	Entries(ctx context.Context, repoID uuid.UUID, rev string) (string, []repos.Entry, error)
	Blob(ctx context.Context, repoID uuid.UUID, object string) ([]byte, error)
}

// errManifestGone: the checked commit no longer has a valid manifest (it had one when queued).
var errManifestGone = errors.New("katas: manifest at the checked commit is invalid")

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func (s *Service) blobs() blobReader {
	if s.files != nil {
		return s.files
	}
	return s.Repos
}

// loadManifest loads the manifest at commit; manifest errors are returned as manifest.Errors.
func (s *Service) loadManifest(ctx context.Context, repoID uuid.UUID, commit string) (*manifest.Manifest, error) {
	tree, _, err := s.git.Tree(ctx, repoID, commit, "")
	if err != nil {
		return nil, err
	}
	return manifest.Load(tree)
}

// checkInput reads commit of repo through the git server's internal endpoints (nothing is checked
// out or executed) and builds the check's input with the pre-checks.
func (s *Service) checkInput(ctx context.Context, repo *repos.Repository, ref, target, commit string, maxTokens int) (*katacheck.Input, error) {
	m, err := s.loadManifest(ctx, repo.ID, commit)
	if err != nil {
		var me manifest.Errors
		if errors.As(err, &me) {
			return nil, errManifestGone
		}
		return nil, err
	}
	_, es, err := s.blobs().Entries(ctx, repo.ID, commit)
	if err != nil {
		return nil, err
	}
	entries := make([]katacheck.Entry, len(es))
	for i, e := range es {
		entries[i] = katacheck.Entry{Path: e.Path, Mode: e.Mode, Object: e.Object, Size: e.Size}
	}
	if ref == "" {
		if ref, err = Ref(ctx, s.DB, repo); err != nil {
			return nil, err
		}
	}
	return katacheck.Build(katacheck.Material{Kata: ref, Target: target, Commit: commit, Manifest: m, Entries: entries,
		Blob:      func(object string) ([]byte, error) { return s.blobs().Blob(ctx, repo.ID, object) },
		MaxTokens: maxTokens})
}
