package workspaces

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// gitOps is the part of *repos.Service that reads and writes repo contents; tests replace it.
type gitOps interface {
	Refs(ctx context.Context, repoID uuid.UUID, prefix string) ([]repos.Ref, error)
	Tree(ctx context.Context, repoID uuid.UUID, rev, quarantine string) (fs.FS, string, error)
	Commit(ctx context.Context, repoID uuid.UUID, ref, message string, files []repos.File, del []string) (repos.CommitResult, error)
}

// Config: PublicURL is the site's base URL; CLIInstall is the install command shown to learners.
type Config struct {
	PublicURL, CLIInstall string
}

type Service struct {
	DB    *gorm.DB
	Repos *repos.Service
	git   gitOps
	cfg   Config
	log   *slog.Logger
}

var (
	ErrNotFound         = errors.New("workspace not found")
	ErrUnknownPersona   = errors.New("unknown persona")
	ErrUnknownAgent     = errors.New("unknown agent")
	ErrInvalidObjective = errors.New("objective must be one line of at most 280 characters")
)

func New(gdb *gorm.DB, reposSvc *repos.Service, cfg Config) *Service {
	return &Service{DB: gdb, Repos: reposSvc, git: reposSvc, cfg: cfg, log: slog.Default()}
}
