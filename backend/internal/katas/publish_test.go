package katas

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const zero = "0000000000000000000000000000000000000000"

func push(r *repos.Repository, u *identity.User, updates ...repos.RefUpdate) repos.Push {
	return repos.Push{Repo: r, User: u, Updates: updates, Quarantine: "tmp_objdir-incoming-test01"}
}

func reasons(rs []repos.Rejection) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Ref+" | "+r.Reason)
	}
	return out
}

func TestPublishRuleAcceptsValidTag(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	u, r := newKata(t, s)
	id := f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if rs := s.publishRule(t.Context(), push(r, u, repos.RefUpdate{Ref: "refs/tags/v1.0.0", Old: zero, New: id})); rs != nil {
		t.Fatalf("rejected: %v", reasons(rs))
	}
	if f.quarantine != "tmp_objdir-incoming-test01" {
		t.Errorf("quarantine = %q", f.quarantine)
	}
}

func TestPublishRuleMalformedTag(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u, r := newKata(t, s)
	rs := s.publishRule(t.Context(), push(r, u, repos.RefUpdate{Ref: "refs/tags/v1.0.0-rc1", Old: zero, New: oid(9)}))
	if len(rs) != 1 || rs[0].Ref != "refs/tags/v1.0.0-rc1" || !strings.HasPrefix(rs[0].Reason, "not a valid version tag: ") {
		t.Fatalf("got %v", reasons(rs))
	}
}

func TestPublishRuleInvalidManifest(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	u, r := newKata(t, s)
	dir := kataDir(t, func(dir string) {
		replaceIn(t, filepath.Join(dir, "katalog.yaml"), "license: MIT", "license: mit")
		if err := os.Remove(filepath.Join(dir, "TEACHER.md")); err != nil {
			t.Fatal(err)
		}
	})
	id := f.tag("refs/tags/v1.0.0", dir)
	rs := s.publishRule(t.Context(), push(r, u, repos.RefUpdate{Ref: "refs/tags/v1.0.0", Old: zero, New: id}))
	if len(rs) != 2 {
		t.Fatalf("want one rejection per error (license, TEACHER.md), got %v", reasons(rs))
	}
	for _, rj := range rs {
		if rj.Ref != "refs/tags/v1.0.0" || !strings.HasPrefix(rj.Reason, "katalog.yaml:") {
			t.Errorf("rejection %v", rj)
		}
	}
	if !slices.ContainsFunc(rs, func(rj repos.Rejection) bool { return strings.Contains(rj.Reason, "license") }) {
		t.Errorf("no license rejection in %v", reasons(rs))
	}
}

func TestPublishRuleReadFailures(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	u, r := newKata(t, s)
	up := repos.RefUpdate{Ref: "refs/tags/v1.0.0", Old: zero, New: oid(99)}
	if rs := s.publishRule(t.Context(), push(r, u, up)); len(rs) != 1 || rs[0].Reason != reasonNotCommit {
		t.Errorf("not a commit: %v", reasons(rs))
	}
	f.treeErr = errors.New("boom")
	if rs := s.publishRule(t.Context(), push(r, u, up)); len(rs) != 1 || rs[0].Reason != reasonReadFailed {
		t.Errorf("read error: %v", reasons(rs))
	}
}

func TestPublishRuleAlreadyPublished(t *testing.T) {
	t.Parallel()
	s, f := newTestService(t)
	u, r := newKata(t, s)
	f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	f.trees[oid(50)] = kataDir(t, nil)
	rs := s.publishRule(t.Context(), push(r, u, repos.RefUpdate{Ref: "refs/tags/v1.0.0", Old: zero, New: oid(50)}))
	if len(rs) != 1 || rs[0].Reason != "version v1.0.0 was already published" {
		t.Fatalf("got %v", reasons(rs))
	}
}

func TestPublishRuleIgnores(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u, r := newKata(t, s)
	bad := oid(77) // unknown to the reader: reading it would be rejected

	other, err := s.Repos.Create(t.Context(), u, "attempt-1", repos.KindAttempt, repos.VisibilityPrivate)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]repos.Push{
		"non-kata repo": push(other, u, repos.RefUpdate{Ref: "refs/tags/v1.0.0", Old: zero, New: bad}),
		"branch":        push(r, u, repos.RefUpdate{Ref: "refs/heads/main", Old: zero, New: bad}),
		"other tag":     push(r, u, repos.RefUpdate{Ref: "refs/tags/draft", Old: zero, New: bad}),
		"move":          push(r, u, repos.RefUpdate{Ref: "refs/tags/v1.0.0", Old: oid(1), New: bad}),
		"delete":        push(r, u, repos.RefUpdate{Ref: "refs/tags/v1.0.0", Old: oid(1), New: zero}),
	}
	for name, p := range cases {
		if rs := s.publishRule(t.Context(), p); rs != nil {
			t.Errorf("%s: %v", name, reasons(rs))
		}
	}
	// The move is still rejected, by protection.
	rs := s.Repos.Policy.Check(t.Context(), cases["move"])
	if len(rs) != 1 || !strings.HasPrefix(rs[0].Reason, "protected ref") {
		t.Errorf("move through policy: %v", reasons(rs))
	}
}
