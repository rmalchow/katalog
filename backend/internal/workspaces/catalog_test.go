package workspaces

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const zeroOID = "0000000000000000000000000000000000000000"

func mainPush(r *repos.Repository, u *identity.User, up repos.RefUpdate) repos.Push {
	return repos.Push{Repo: r, User: u, Updates: []repos.RefUpdate{up}, Quarantine: "tmp_objdir-incoming-test01"}
}

func toMain(oid string) repos.RefUpdate {
	return repos.RefUpdate{Ref: mainRef, Old: zeroOID, New: oid}
}

func reasonsOf(rs []repos.Rejection) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Ref+" | "+r.Reason)
	}
	return out
}

func platformRepo(t *testing.T, s *Service, name string, kind repos.Kind) *repos.Repository {
	t.Helper()
	r, err := s.Repos.Create(t.Context(), nil, name, kind, repos.VisibilitySignedIn)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCatalogRuleAcceptsValid(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	pr := platformRepo(t, s, "socratic-questioner", repos.KindPersona)
	admin := createUser(t, s.DB, "root", identity.RoleAdmin)
	ar := platformRepo(t, s, "claude-code", repos.KindAgent)
	f.trees["p1"] = os.DirFS("defaults/personas/socratic-questioner")
	f.trees["a1"] = os.DirFS("defaults/agents/claude-code")
	if rs := s.catalogRule(t.Context(), mainPush(pr, admin, toMain("p1"))); rs != nil {
		t.Fatalf("persona rejected: %v", reasonsOf(rs))
	}
	if f.quarantine != "tmp_objdir-incoming-test01" {
		t.Errorf("quarantine = %q", f.quarantine)
	}
	if rs := s.catalogRule(t.Context(), mainPush(ar, admin, toMain("a1"))); rs != nil {
		t.Fatalf("agent rejected: %v", reasonsOf(rs))
	}
}

func TestCatalogRuleOneRejectionPerError(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	pr := platformRepo(t, s, "p", repos.KindPersona)
	admin := createUser(t, s.DB, "root", identity.RoleAdmin)
	ar := platformRepo(t, s, "a", repos.KindAgent)
	f.trees["p1"] = fstest.MapFS{"persona.yaml": {Data: []byte(
		"formatVersion: 1\ntitle: T\nsummary: S\ntone: harsh\ninstructions:\n  file: MISSING.md\n")}}
	f.trees["a1"] = fstest.MapFS{
		"agent.yaml": {Data: []byte("formatVersion: 1\ntitle: T\nsummary: S\nfiles:\n" +
			"  - path: x.json\n    template: x.tmpl\n  - path: y.json\n    template: y.tmpl\n")},
		"x.tmpl": {Data: []byte("{{.McpUrl}}")},
		"y.tmpl": {Data: []byte("{{if}}")},
	}

	rs := s.catalogRule(t.Context(), mainPush(pr, admin, toMain("p1")))
	if len(rs) != 2 {
		t.Fatalf("persona: want 2 rejections (tone, MISSING.md), got %v", reasonsOf(rs))
	}
	for _, r := range rs {
		if r.Ref != mainRef || !strings.HasPrefix(r.Reason, "persona.yaml:") {
			t.Errorf("rejection %v", r)
		}
	}

	rs = s.catalogRule(t.Context(), mainPush(ar, admin, toMain("a1")))
	if len(rs) != 2 || !strings.HasPrefix(rs[0].Reason, "x.tmpl: ") || !strings.Contains(rs[0].Reason, "McpUrl") ||
		!strings.HasPrefix(rs[1].Reason, "y.tmpl: ") {
		t.Fatalf("agent: got %v", reasonsOf(rs))
	}
}

func TestCatalogRuleRefsAndOwners(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	pr := platformRepo(t, s, "p", repos.KindPersona)
	admin := createUser(t, s.DB, "root", identity.RoleAdmin)
	f.trees["bad"] = fstest.MapFS{}

	rs := s.catalogRule(t.Context(), mainPush(pr, admin, repos.RefUpdate{Ref: mainRef, Old: "p1", New: zeroOID}))
	if len(rs) != 1 || rs[0].Reason != reasonMainDeleted {
		t.Errorf("delete main: %v", reasonsOf(rs))
	}
	if rs := s.catalogRule(t.Context(), mainPush(pr, admin, repos.RefUpdate{Ref: "refs/heads/draft", Old: zeroOID, New: "bad"})); rs != nil {
		t.Errorf("draft branch checked: %v", reasonsOf(rs))
	}

	alice := createUser(t, s.DB, "alice", identity.RoleUser)
	ur, err := s.Repos.Create(t.Context(), alice, "mine", repos.KindPersona, repos.VisibilitySignedIn)
	if err != nil {
		t.Fatal(err)
	}
	if rs := s.catalogRule(t.Context(), mainPush(ur, alice, toMain("bad"))); rs != nil {
		t.Errorf("user-owned persona checked: %v", reasonsOf(rs))
	}

	f.err = repos.ErrNotCommit
	if rs := s.catalogRule(t.Context(), mainPush(pr, admin, toMain("bad"))); len(rs) != 1 || rs[0].Reason != reasonNotCommit {
		t.Errorf("not a commit: %v", reasonsOf(rs))
	}
	f.err = repos.ErrGitUnavailable
	if rs := s.catalogRule(t.Context(), mainPush(pr, admin, toMain("bad"))); len(rs) != 1 || rs[0].Reason != reasonReadFailed {
		t.Errorf("read failure: %v", reasonsOf(rs))
	}
}

func personaFiles(title string) []repos.File {
	return []repos.File{
		{Path: "persona.yaml", Content: []byte("formatVersion: 1\ntitle: " + title + "\nsummary: S\ninstructions:\n  text: Be kind.\n")},
	}
}

func TestSyncUpsertsAndKeepsRowOnInvalidTip(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	pr := platformRepo(t, s, "p", repos.KindPersona)
	admin := createUser(t, s.DB, "root", identity.RoleAdmin)
	ctx := t.Context()

	if err := s.Sync(ctx, pr); err != nil { // empty repository: skipped
		t.Fatal(err)
	}
	var n int64
	s.DB.Model(&Persona{}).Count(&n)
	if n != 0 {
		t.Fatalf("empty repo indexed: %d rows", n)
	}

	title := func() Persona {
		t.Helper()
		var p Persona
		if err := s.DB.Take(&p, "id = ?", pr.ID).Error; err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, err := f.Commit(ctx, pr.ID, mainRef, "m", personaFiles("One"), nil); err != nil {
		t.Fatal(err)
	}
	s.onPushed(ctx, mainPush(pr, admin, toMain(f.tip(pr.ID)))) // post-receive path
	if p := title(); p.Title != "One" || p.Instructions != "Be kind." || p.CommitSHA != fakeOID(pr.ID, 1) {
		t.Fatalf("after first sync: %+v", p)
	}

	if _, err := f.Commit(ctx, pr.ID, mainRef, "m", personaFiles("Two"), nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Sync(ctx, pr); err != nil {
		t.Fatal(err)
	}
	if p := title(); p.Title != "Two" || p.CommitSHA != fakeOID(pr.ID, 2) {
		t.Fatalf("after update: %+v", p)
	}

	bad := []repos.File{{Path: "persona.yaml", Content: []byte("formatVersion: 1\ntitle: Three\n")}}
	if _, err := f.Commit(ctx, pr.ID, mainRef, "m", bad, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Sync(ctx, pr); err != nil {
		t.Fatal(err)
	}
	if p := title(); p.Title != "Two" || p.CommitSHA != fakeOID(pr.ID, 2) {
		t.Fatalf("invalid tip changed the row: %+v", p)
	}
}
