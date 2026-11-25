package workspaces

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// defaultsFS holds the shipped personas and agent definitions: defaults/<kind>s/<name>/….
//
//go:embed all:defaults
var defaultsFS embed.FS

const seedRetry = 30 * time.Second

// shippedDefault is one embedded default: its files sorted by path.
type shippedDefault struct {
	kind  repos.Kind
	name  string
	dir   fs.FS
	files []repos.File
}

func shippedDefaults() []shippedDefault {
	var out []shippedDefault
	for _, k := range []repos.Kind{repos.KindAgent, repos.KindPersona} {
		base := "defaults/" + string(k) + "s"
		dirs, err := fs.ReadDir(defaultsFS, base)
		if err != nil {
			panic(err) // embedded at build time
		}
		for _, d := range dirs {
			sub, _ := fs.Sub(defaultsFS, path.Join(base, d.Name()))
			sd := shippedDefault{kind: k, name: d.Name(), dir: sub}
			err := fs.WalkDir(sub, ".", func(p string, e fs.DirEntry, err error) error {
				if err != nil || e.IsDir() {
					return err
				}
				b, err := fs.ReadFile(sub, p)
				sd.files = append(sd.files, repos.File{Path: p, Content: b, Mode: "100644"})
				return err
			})
			if err != nil {
				panic(err)
			}
			out = append(out, sd)
		}
	}
	return out
}

// digest is the SHA-256 (hex) over the sorted (path, content) pairs.
func (d shippedDefault) digest() string {
	h := sha256.New()
	for _, f := range d.files { // WalkDir order: sorted by path
		fmt.Fprintf(h, "%d:%s\n%d:", len(f.Path), f.Path, len(f.Content))
		h.Write(f.Content)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Seed creates, updates and indexes the shipped default repositories: one pass, then another every
// 30 s until a pass succeeds for every default or ctx ends.
func (s *Service) Seed(ctx context.Context) {
	warned := map[string]bool{}
	for {
		err := s.seedPass(ctx, warned)
		if err == nil {
			s.log.InfoContext(ctx, "platform defaults seeded")
			return
		}
		s.log.WarnContext(ctx, "seeding platform defaults failed, retrying", "error", err, "in", seedRetry)
		select {
		case <-ctx.Done():
			return
		case <-time.After(seedRetry):
		}
	}
}

// seedPass seeds every default; it returns the failures joined (nil when all succeeded). warned
// keeps "update not applied" warnings to one per start.
func (s *Service) seedPass(ctx context.Context, warned map[string]bool) error {
	var errs []error
	for _, d := range shippedDefaults() {
		if err := s.seedOne(ctx, d, warned); err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", d.kind, d.name, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) seedOne(ctx context.Context, d shippedDefault, warned map[string]bool) error {
	if _, _, err := loadDefinition(d.kind, d.dir, uuid.Nil, ""); err != nil {
		s.log.ErrorContext(ctx, "shipped default invalid, skipped", "kind", d.kind, "name", d.name, "errors", err.Error())
		return nil
	}
	digest := d.digest()
	repo, err := s.Repos.Create(ctx, nil, d.name, d.kind, repos.VisibilitySignedIn)
	if errors.Is(err, repos.ErrExists) {
		repo, err = s.Repos.Lookup(ctx, repos.PlatformOwner, d.name)
	}
	if err != nil {
		return err
	}
	if repo.Kind != d.kind {
		s.log.WarnContext(ctx, "platform repository has another kind, shipped default skipped",
			"name", d.name, "kind", repo.Kind, "want", d.kind)
		return nil
	}
	tip, err := s.mainTip(ctx, repo.ID)
	if err != nil {
		return err
	}
	gdb := s.DB.WithContext(ctx)
	var seed *PlatformSeed
	var row PlatformSeed
	switch err := gdb.Take(&row, "repository_id = ?", repo.ID).Error; {
	case err == nil:
		seed = &row
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return err
	}

	var message string
	var del []string
	switch {
	case tip == "":
		message = "Seed " + string(d.kind) + " " + d.name + " from Katalog"
	case seed != nil && tip == seed.CommitSHA && digest != seed.Digest:
		message = "Update " + string(d.kind) + " " + d.name + " from Katalog"
		for _, p := range seed.Paths {
			if !slices.ContainsFunc(d.files, func(f repos.File) bool { return f.Path == p }) {
				del = append(del, p)
			}
		}
	default:
		// Unchanged, or an admin pushed since the last seed (or created the repository first).
		if (seed == nil || digest != seed.Digest) && !warned[d.name] {
			warned[d.name] = true
			s.log.WarnContext(ctx, "shipped update for katalog/"+d.name+" not applied: repository changed since the last seed")
		}
		return s.syncIfUnindexed(ctx, repo)
	}

	// ponytail: the decision is not atomic with the commit; an admin push in the same instant is
	// overlaid (a new commit on top, nothing lost). Upgrade path: a parent precondition on Commit.
	res, err := s.git.Commit(ctx, repo.ID, mainRef, message, d.files, del)
	if err != nil {
		return err
	}
	paths := make([]string, len(d.files))
	for i, f := range d.files {
		paths[i] = f.Path
	}
	if err := gdb.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "repository_id"}}, UpdateAll: true}).
		Create(&PlatformSeed{RepositoryID: repo.ID, Digest: digest, CommitSHA: res.Commit, Paths: paths, SeededAt: time.Now()}).Error; err != nil {
		return err
	}
	s.log.InfoContext(ctx, "seeded platform default", "kind", d.kind, "name", d.name, "commit", res.Commit, "created", res.Created)
	return s.Sync(ctx, repo) // server-side commits run no post-receive
}

// syncIfUnindexed heals a crash between a seed commit and its index row.
func (s *Service) syncIfUnindexed(ctx context.Context, repo *repos.Repository) error {
	var n int64
	table := "personas"
	if repo.Kind == repos.KindAgent {
		table = "agents"
	}
	if err := s.DB.WithContext(ctx).Table(table).Where("id = ?", repo.ID).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return s.Sync(ctx, repo)
}
