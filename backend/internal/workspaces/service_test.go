package workspaces

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// newWorkspaceEnv: a service with instance settings, two personas, two agents and user alice.
func newWorkspaceEnv(t *testing.T) (*Service, *fakeGit, *identity.User) {
	t.Helper()
	s, f := newTestService(t)
	if err := instance.EnsureSeeded(t.Context(), s.DB, config.InstanceSeed{Name: "Katalog", PasswordAuth: true, ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	platformPersona(t, s, "socratic-questioner")
	platformPersona(t, s, "beginner-coach")
	platformAgent(t, s, "claude-code")
	platformAgent(t, s, "opencode")
	return s, f, createUser(t, s.DB, "alice", identity.RoleUser)
}

func paths(files []repos.File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out
}

func content(files []repos.File, p string) string {
	for _, f := range files {
		if f.Path == p {
			return string(f.Content)
		}
	}
	return ""
}

func create(t *testing.T, s *Service, u *identity.User, name string) *View {
	t.Helper()
	v, err := s.Create(t.Context(), u, name, "socratic-questioner", "claude-code", "")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestWorkspaceCreate(t *testing.T) {
	t.Parallel()
	s, f, alice := newWorkspaceEnv(t)
	v := create(t, s, alice, "my-go-workspace")

	if v.Owner != "alice" || v.Name != "my-go-workspace" || v.CloneURL != "https://www.katalog.test/git/alice/my-go-workspace.git" ||
		v.Persona != (Ref{"katalog", "socratic-questioner", "Socratic questioner"}) || v.Agent != (Ref{"katalog", "claude-code", "Claude Code"}) ||
		v.GeneratedCommit == nil || v.GeneratedAt == nil || v.Outdated || v.Changed {
		t.Fatalf("view %+v", v)
	}
	if len(f.calls) != 1 {
		t.Fatalf("calls %d", len(f.calls))
	}
	c := f.calls[0]
	if c.Repo != v.ID || c.Ref != "refs/heads/main" || len(c.Delete) != 0 ||
		!strings.HasPrefix(c.Message, "Generate workspace\n\nPersona: katalog/socratic-questioner (") ||
		!strings.Contains(c.Message, "\nAgent: katalog/claude-code (") {
		t.Fatalf("call %+v", c)
	}
	for _, p := range []string{"AGENTS.md", "CLAUDE.md", ".mcp.json", ".claude/settings.json", ".gitignore",
		".katalog/workspace.json", ".claude/skills/katalog-submit/SKILL.md"} {
		if !slices.Contains(paths(c.Files), p) {
			t.Errorf("missing %s in %v", p, paths(c.Files))
		}
	}
	if !strings.Contains(content(c.Files, ".mcp.json"), `"${KATALOG_MCP_URL:-https://www.katalog.test/mcp}"`) ||
		!strings.Contains(content(c.Files, "AGENTS.md"), "## Your persona: Socratic questioner") {
		t.Error("rendered content")
	}
	var ws Workspace
	if err := s.DB.Take(&ws, "id = ?", v.ID).Error; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ws.GeneratedPaths, paths(c.Files)) || *ws.GeneratedCommit != fakeOID(v.ID, 1) {
		t.Fatalf("row %+v", ws)
	}
}

func TestWorkspaceCreateRejects(t *testing.T) {
	t.Parallel()
	s, f, alice := newWorkspaceEnv(t)
	ctx := t.Context()
	for _, tc := range []struct {
		name, persona, agent string
		want                 error
	}{
		{"w1", "drill-sergeant", "claude-code", ErrUnknownPersona},
		{"w2", "alice/socratic-questioner", "claude-code", ErrUnknownPersona},
		{"w3", "socratic-questioner", "cursor", ErrUnknownAgent},
		{"w4", "claude-code", "claude-code", ErrUnknownPersona},
	} {
		if _, err := s.Create(ctx, alice, tc.name, tc.persona, tc.agent, ""); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
		var n int64
		s.DB.Model(&repos.Repository{}).Where("name = ?", tc.name).Count(&n)
		if n != 0 {
			t.Errorf("%s: repository created", tc.name)
		}
	}
	if _, err := s.Repos.Create(ctx, alice, "go-worker-pool-1", repos.KindAttempt, repos.VisibilityPrivate); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, alice, "go-worker-pool-1", "socratic-questioner", "claude-code", ""); !errors.Is(err, repos.ErrExists) {
		t.Errorf("taken name: %v", err)
	}
	var inv *repos.InvalidError
	if _, err := s.Create(ctx, alice, "Bad_Name", "socratic-questioner", "claude-code", ""); !errors.As(err, &inv) {
		t.Errorf("invalid name: %v", err)
	}
	if _, err := s.Create(ctx, alice, "upper", "KATALOG/socratic-questioner", "katalog/claude-code", ""); err != nil {
		t.Errorf("explicit platform owner: %v", err)
	}
	if len(f.calls) != 1 {
		t.Errorf("calls %d", len(f.calls))
	}
}

func TestWorkspaceGenerationFailure(t *testing.T) {
	t.Parallel()
	s, f, alice := newWorkspaceEnv(t)
	f.err = repos.ErrGitUnavailable
	if _, err := s.Create(t.Context(), alice, "ws", "socratic-questioner", "claude-code", ""); !errors.Is(err, repos.ErrGitUnavailable) {
		t.Fatalf("create: %v", err)
	}
	l, err := s.List(t.Context(), alice)
	if err != nil || len(l) != 1 || l[0].GeneratedCommit != nil || !l[0].Outdated {
		t.Fatalf("list %v %+v", err, l)
	}
	f.err = nil
	v, err := s.Regenerate(t.Context(), alice, l[0].ID, "", "")
	if err != nil || v.GeneratedCommit == nil || !v.Changed || v.Outdated {
		t.Fatalf("regenerate %v %+v", err, v)
	}
	if c := f.calls[len(f.calls)-1]; !strings.HasPrefix(c.Message, "Regenerate workspace\n") {
		t.Errorf("message %q", c.Message)
	}

	f.err = repos.ErrRefMoved
	if _, err := s.Regenerate(t.Context(), alice, v.ID, "", ""); !errors.Is(err, repos.ErrGitUnavailable) {
		t.Errorf("ref moved: %v", err)
	}
}

func TestWorkspaceRegenerate(t *testing.T) {
	t.Parallel()
	s, f, alice := newWorkspaceEnv(t)
	ctx := t.Context()
	v := create(t, s, alice, "ws")
	f.files[v.ID]["notes.md"] = "mine"

	// nothing changed
	r, err := s.Regenerate(ctx, alice, v.ID, "", "")
	if err != nil || r.Changed || *r.GeneratedCommit != *v.GeneratedCommit {
		t.Fatalf("no-op %v %+v", err, r)
	}

	// switch persona: only AGENTS.md differs
	r, err = s.Regenerate(ctx, alice, v.ID, "beginner-coach", "")
	if err != nil || !r.Changed || r.Persona.Name != "beginner-coach" || r.Agent.Name != "claude-code" {
		t.Fatalf("persona %v %+v", err, r)
	}
	if !strings.Contains(f.files[v.ID]["AGENTS.md"], "## Your persona: Patient beginner coach") {
		t.Error("persona section")
	}

	// switch agent: claude-code's files are deleted, own files kept
	r, err = s.Regenerate(ctx, alice, v.ID, "", "opencode")
	if err != nil || !r.Changed || r.Agent.Name != "opencode" {
		t.Fatalf("agent %v %+v", err, r)
	}
	c := f.calls[len(f.calls)-1]
	for _, p := range []string{"CLAUDE.md", ".mcp.json", ".claude/settings.json", ".claude/skills/katalog-submit/SKILL.md"} {
		if !slices.Contains(c.Delete, p) {
			t.Errorf("delete lacks %s: %v", p, c.Delete)
		}
	}
	if slices.Contains(c.Delete, "AGENTS.md") || !slices.Contains(paths(c.Files), "opencode.json") ||
		!slices.Contains(paths(c.Files), ".agents/skills/katalog-submit/SKILL.md") {
		t.Errorf("call %v / %v", c.Delete, paths(c.Files))
	}
	if f.files[v.ID]["notes.md"] != "mine" {
		t.Error("notes.md lost")
	}

	if _, err := s.Regenerate(ctx, alice, v.ID, "nope", ""); !errors.Is(err, ErrUnknownPersona) {
		t.Errorf("unknown persona: %v", err)
	}
	if _, err := s.Regenerate(ctx, alice, v.ID, "", "nope"); !errors.Is(err, ErrUnknownAgent) {
		t.Errorf("unknown agent: %v", err)
	}
}

func TestWorkspaceOutdated(t *testing.T) {
	t.Parallel()
	s, _, alice := newWorkspaceEnv(t)
	ctx := t.Context()
	v := create(t, s, alice, "ws")
	outdated := func() *View {
		t.Helper()
		g, err := s.Get(ctx, alice, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	if outdated().Outdated {
		t.Fatal("fresh workspace outdated")
	}
	pr, err := s.Repos.Lookup(ctx, "katalog", "socratic-questioner")
	if err != nil {
		t.Fatal(err)
	}
	s.DB.Model(&Persona{}).Where("id = ?", pr.ID).Update("instructions", "New text.")
	if !outdated().Outdated {
		t.Error("not outdated after persona change")
	}
	if _, err := s.Regenerate(ctx, alice, v.ID, "", ""); err != nil || outdated().Outdated {
		t.Fatalf("regenerate %v", err)
	}
	s.DB.Model(alice).Update("handle", "alicia")
	if g := outdated(); !g.Outdated || g.CloneURL != "https://www.katalog.test/git/alicia/ws.git" {
		t.Errorf("after handle change %+v", g)
	}
}

func TestWorkspaceOutdatedByTemplates(t *testing.T) {
	s, _, alice := newWorkspaceEnv(t)
	ctx := t.Context()
	v := create(t, s, alice, "ws")
	orig := CoreDigest
	t.Cleanup(func() { CoreDigest = orig })
	CoreDigest = func() string { return "another digest" }
	if g, err := s.Get(ctx, alice, v.ID); err != nil || !g.Outdated {
		t.Fatalf("not outdated after template change: %+v, %v", g, err)
	}
	if r, err := s.Regenerate(ctx, alice, v.ID, "", ""); err != nil || r.Changed || r.Outdated { // files identical: no commit, but the digest is refreshed
		t.Errorf("regenerate: %+v, %v", r, err)
	}
}

func TestWorkspaceAccess(t *testing.T) {
	t.Parallel()
	s, f, alice := newWorkspaceEnv(t)
	ctx := t.Context()
	bob := createUser(t, s.DB, "bob", identity.RoleUser)
	admin := createUser(t, s.DB, "root", identity.RoleAdmin)
	first := create(t, s, alice, "first")
	second := create(t, s, alice, "second")

	for _, u := range []*identity.User{bob, admin} {
		if _, err := s.Get(ctx, u, first.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s get: %v", u.Handle, err)
		}
		if _, err := s.Regenerate(ctx, u, first.ID, "", ""); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s regenerate: %v", u.Handle, err)
		}
		if l, err := s.List(ctx, u); err != nil || l == nil || len(l) != 0 {
			t.Errorf("%s list: %v %v", u.Handle, err, l)
		}
	}
	if len(f.calls) != 2 {
		t.Errorf("calls %d", len(f.calls))
	}
	l, err := s.List(ctx, alice)
	if err != nil || len(l) != 2 || l[0].ID != second.ID || l[1].ID != first.ID {
		t.Fatalf("list %v %+v", err, l)
	}
}

// subscribe starts a hub on the test database with a subscription of user and waits until it listens.
// The channel is shared by parallel tests: only user's deliveries are asserted.
func subscribe(t *testing.T, gdb *gorm.DB, user uuid.UUID) *events.Sub {
	t.Helper()
	h := events.NewHub(dbtest.URL(t, gdb), slog.New(slog.DiscardHandler))
	sub := h.Subscribe(user)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { h.Run(ctx); close(stopped) }()
	t.Cleanup(func() { cancel(); <-stopped })
	if d := nextDelivery(t, sub); d.Type != events.Resync {
		t.Fatalf("first delivery %q, want resync", d.Type)
	}
	return sub
}

func nextDelivery(t *testing.T, sub *events.Sub) events.Delivery {
	t.Helper()
	select {
	case d := <-sub.C:
		return d
	case <-time.After(5 * time.Second):
		t.Fatal("no delivery within 5 s")
		return events.Delivery{}
	}
}

func wantUpdated(t *testing.T, sub *events.Sub, id uuid.UUID) {
	t.Helper()
	d := nextDelivery(t, sub)
	var data map[string]string
	_ = json.Unmarshal(d.Data, &data)
	if d.Type != "workspace.updated" || data["workspace"] != id.String() {
		t.Fatalf("delivery %s %s, want workspace.updated %s", d.Type, d.Data, id)
	}
}

func TestWorkspaceEmitters(t *testing.T) {
	t.Parallel()
	s, _, alice := newWorkspaceEnv(t)
	bob := createUser(t, s.DB, "bob", identity.RoleUser)
	asub, bsub := subscribe(t, s.DB, alice.ID), subscribe(t, s.DB, bob.ID)

	v := create(t, s, alice, "ws")
	wantUpdated(t, asub, v.ID)
	if _, err := s.Regenerate(t.Context(), alice, v.ID, "", ""); err != nil { // nothing changes, still published
		t.Fatal(err)
	}
	wantUpdated(t, asub, v.ID)

	// a failed regenerate (unknown persona) rolls back and publishes nothing; the marker arrives first
	if _, err := s.Regenerate(t.Context(), alice, v.ID, "nope", ""); err == nil {
		t.Fatal("want error")
	}
	if err := events.Publish(t.Context(), s.DB, events.Event{Type: "marker", Users: []uuid.UUID{alice.ID, bob.ID}}); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []*events.Sub{asub, bsub} {
		if d := nextDelivery(t, sub); d.Type != "marker" {
			t.Fatalf("unexpected delivery %s", d.Type)
		}
	}
}
