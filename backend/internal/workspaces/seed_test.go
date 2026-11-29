package workspaces

import (
	"errors"
	"slices"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// TestShippedDefaultsValid: a broken default fails CI, not only a log line at runtime.
func TestShippedDefaultsValid(t *testing.T) {
	t.Parallel()
	ds := shippedDefaults()
	if len(ds) != 6 {
		t.Fatalf("want 3 agents + 3 personas, got %d", len(ds))
	}
	for _, d := range ds {
		var err error
		if d.kind == repos.KindPersona {
			_, err = manifest.LoadPersona(d.dir)
		} else {
			var a *manifest.Agent
			if a, err = manifest.LoadAgent(d.dir); err == nil {
				err = CheckAgent(a)
			}
		}
		if err != nil {
			t.Errorf("%s %s: %v", d.kind, d.name, err)
		}
	}
}

func TestSeed(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	ctx := t.Context()

	// A git failure fails the pass; a later pass succeeds.
	f.err = repos.ErrGitUnavailable
	if err := s.seedPass(ctx, map[string]bool{}); !errors.Is(err, repos.ErrGitUnavailable) {
		t.Fatalf("pass with git down: %v", err)
	}
	f.err = nil
	f.calls = nil

	if err := s.seedPass(ctx, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 6 {
		t.Fatalf("first pass: %d commits, want 6", len(f.calls))
	}
	for _, c := range f.calls {
		if c.Ref != mainRef || len(c.Delete) != 0 || len(c.Files) == 0 {
			t.Errorf("commit %+v", c)
		}
	}
	var personas, agents, seeds int64
	s.DB.Model(&Persona{}).Count(&personas)
	s.DB.Model(&Agent{}).Count(&agents)
	s.DB.Model(&PlatformSeed{}).Count(&seeds)
	if personas != 3 || agents != 3 || seeds != 6 {
		t.Fatalf("indexed %d personas, %d agents, %d seeds", personas, agents, seeds)
	}
	r, err := s.Repos.Lookup(ctx, repos.PlatformOwner, "claude-code")
	if err != nil || r.Kind != repos.KindAgent || r.Visibility != repos.VisibilitySignedIn {
		t.Fatalf("claude-code repo %+v %v", r, err)
	}
	if f.calls[0].Message != "Seed agent claude-code from Katalog" {
		t.Errorf("message %q", f.calls[0].Message)
	}

	// Second pass: nothing to do.
	f.calls = nil
	if err := s.seedPass(ctx, map[string]bool{}); err != nil || len(f.calls) != 0 {
		t.Fatalf("second pass: %v, %d commits", err, len(f.calls))
	}

	// A new release (different digest) with an untouched tip commits once, deleting a dropped file.
	f.files[r.ID]["templates/old.tmpl"] = "old"
	if err := s.DB.Model(&PlatformSeed{}).Where("repository_id = ?", r.ID).
		Updates(map[string]any{"digest": "old", "paths": `["agent.yaml","templates/old.tmpl"]`}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.seedPass(ctx, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || f.calls[0].Repo != r.ID || !slices.Equal(f.calls[0].Delete, []string{"templates/old.tmpl"}) ||
		f.calls[0].Message != "Update agent claude-code from Katalog" {
		t.Fatalf("update: %+v", f.calls)
	}
	var seed PlatformSeed
	s.DB.Take(&seed, "repository_id = ?", r.ID)
	if seed.Digest == "old" || seed.CommitSHA != f.tip(r.ID) || slices.Contains(seed.Paths, "templates/old.tmpl") {
		t.Fatalf("seed row %+v", seed)
	}

	// An admin moved the tip since: a new release is not applied.
	f.calls = nil
	f.tips[r.ID]++
	s.DB.Model(&PlatformSeed{}).Where("repository_id = ?", r.ID).Update("digest", "old")
	if err := s.seedPass(ctx, map[string]bool{}); err != nil || len(f.calls) != 0 {
		t.Fatalf("moved tip: %v, %+v", err, f.calls)
	}

	// A missing index row is healed without a commit.
	s.DB.Exec("DELETE FROM agents WHERE id = ?", r.ID)
	if err := s.seedPass(ctx, map[string]bool{}); err != nil || len(f.calls) != 0 {
		t.Fatalf("heal: %v, %+v", err, f.calls)
	}
	if err := s.DB.Take(&Agent{}, "id = ?", r.ID).Error; err != nil {
		t.Fatalf("index row not healed: %v", err)
	}
}
