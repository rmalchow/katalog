package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ttyReader is stdin that reports itself as a character device, like a terminal.
type ttyReader struct{ io.Reader }

func (ttyReader) Stat() (os.FileInfo, error) { return os.Stat(os.DevNull) }

// TestKataRenameDelete covers the scenarios of the cli spec's "Kata rename" and "Kata deletion"
// against fakeAPI, with a real clone made by kata create.
func TestKataRenameDelete(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	storeLoginAs(t, cfg, f.URL, "smoke")
	g, _ := gitCtx(t)
	k := func(env Env, wantCode int, args ...string) (string, string) {
		t.Helper()
		out, errOut, code := run(t, env, args...)
		if code != wantCode {
			t.Fatalf("katalog %v: exit %d, want %d\n%s%s", args, code, wantCode, out, errOut)
		}
		return out, errOut
	}
	reqs := func() (r []string) { f.state(func() { r = slices.Clone(f.kataReqs) }); return r }
	bare := func(owner, name string) {
		t.Helper()
		if _, err := f.run("", "init", "-q", "--bare", "-b", "main", f.repo(owner, name)); err != nil {
			t.Fatal(err)
		}
	}
	origin := func(dir string) string { return strings.TrimSpace(mustGit(t, g, dir, "remote", "get-url", "origin")) }

	// Rename in the kata folder.
	katas := t.TempDir()
	k(Env{Dir: katas}, 0, "kata", "create", "--owner", "smoke", "cc-first-session")
	clone := filepath.Join(katas, "cc-first-session")
	helperKey := "credential." + f.URL + ".helper"
	helperBefore := mustGit(t, g, clone, "config", "--get-all", helperKey)
	out, _ := k(Env{Dir: clone}, 0, "kata", "rename", "claude-code-first-session")
	if got := reqs(); len(got) != 1 || got[0] != `PATCH smoke/cc-first-session {"name":"claude-code-first-session"}` {
		t.Errorf("requests %q", got)
	}
	if got, want := origin(clone), f.URL+"/git/smoke/claude-code-first-session.git"; got != want {
		t.Errorf("origin %s, want %s", got, want)
	}
	if !exists(clone) {
		t.Error("the folder was renamed")
	}
	if got := mustGit(t, g, clone, "config", "--get-all", helperKey); got != helperBefore {
		t.Errorf("helper config %q, was %q", got, helperBefore)
	}
	mustGit(t, g, clone, "ls-remote", "-q", "origin") // the new URL works with the kept credentials
	wantAll(t, "rename output", out, "Renamed smoke/cc-first-session to smoke/claude-code-first-session.",
		f.URL+"/katas/smoke/claude-code-first-session", f.URL+"/k/k7Qx2m", "The folder cc-first-session/ keeps its name.")

	// Name taken: exit 1, origin unchanged; --json carries the api's code.
	bare("smoke", "taken")
	out, _ = k(Env{Dir: clone}, 1, "kata", "rename", "taken", "--json")
	if !strings.Contains(out, `"code":"repository_exists"`) {
		t.Errorf("name taken --json: %s", out)
	}
	if got := origin(clone); !strings.HasSuffix(got, "/smoke/claude-code-first-session.git") {
		t.Errorf("origin changed to %s", got)
	}

	// Rename by reference, run inside a clone of another kata: its origin stays.
	bare("smoke", "sdd-apply-archive")
	out, _ = k(Env{Dir: clone}, 0, "kata", "rename", "smoke/sdd-apply-archive", "sdd-apply-and-archive", "--json")
	var kata struct{ Owner, Name, ShortURL string }
	if err := json.Unmarshal([]byte(out), &kata); err != nil || kata.Name != "sdd-apply-and-archive" || kata.ShortURL == "" {
		t.Errorf("--json %q: %v", out, err)
	}
	if got := origin(clone); !strings.HasSuffix(got, "/smoke/claude-code-first-session.git") {
		t.Errorf("origin changed to %s", got)
	}
	k(Env{Dir: t.TempDir()}, 0, "kata", "rename", "smoke/sdd-apply-and-archive", "sdd-apply-archive")

	// Outside a kata: no request, not_in_kata, exit 1.
	n := len(reqs())
	_, errOut := k(Env{Dir: t.TempDir()}, 1, "kata", "rename", "new-name")
	if !strings.Contains(errOut, "not_in_kata") || len(reqs()) != n {
		t.Errorf("outside a kata: %s, requests %q", errOut, reqs()[n:])
	}

	// Delete, confirmed on a terminal.
	bare("smoke", "sdd-shaping-to-changes")
	_, errOut = k(Env{Stdin: ttyReader{strings.NewReader("sdd-shaping-to-changes\n")}}, 0, "kata", "delete", "smoke/sdd-shaping-to-changes")
	wantAll(t, "prompt", errOut, "Type sdd-shaping-to-changes to delete the draft smoke/sdd-shaping-to-changes:")
	if got := reqs(); got[len(got)-1] != "DELETE smoke/sdd-shaping-to-changes" || exists(f.repo("smoke", "sdd-shaping-to-changes")) {
		t.Errorf("requests %q", got)
	}

	// A mismatching confirmation deletes nothing.
	bare("smoke", "git-change-branch-flow")
	n = len(reqs())
	k(Env{Stdin: ttyReader{strings.NewReader("git-change\n")}}, 1, "kata", "delete", "smoke/git-change-branch-flow")
	if len(reqs()) != n {
		t.Errorf("mismatch sent %q", reqs()[n:])
	}

	// No terminal, no --yes: usage error naming --yes, no request.
	_, errOut = k(Env{}, 2, "kata", "delete", "smoke/git-change-branch-flow")
	if !strings.Contains(errOut, "--yes") || len(reqs()) != n {
		t.Errorf("no terminal: %s, requests %q", errOut, reqs()[n:])
	}

	// Agent with --yes: no question.
	_, errOut = k(Env{}, 0, "kata", "delete", "smoke/git-change-branch-flow", "--yes")
	if strings.Contains(errOut, "Type ") || exists(f.repo("smoke", "git-change-branch-flow")) {
		t.Errorf("--yes: %s", errOut)
	}

	// Published kata.
	bare("alice", "go-worker-pool")
	f.state(func() { f.published = map[string]bool{"alice/go-worker-pool": true} })
	_, errOut = k(Env{}, 1, "kata", "delete", "alice/go-worker-pool", "--yes")
	wantAll(t, "published", errOut, "alice/go-worker-pool is published and cannot be deleted. Make it private on its kata page: "+f.URL+"/katas/alice/go-worker-pool")

	// Usage texts.
	out, _ = k(Env{}, 0, "kata", "--help")
	wantAll(t, "kata --help", out, "kata rename", "kata delete")
	out, _ = k(Env{}, 0, "kata", "delete", "--help")
	wantAll(t, "kata delete --help", out, "usage: "+progName+" kata delete <owner>/<name> [flags]", "-yes")
}

func TestKataStar(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	reqs := func() (r []string) { f.state(func() { r = slices.Clone(f.kataReqs) }); return r }
	k := func(wantCode int, args ...string) (string, string) {
		t.Helper()
		out, errOut, code := run(t, Env{}, args...)
		if code != wantCode {
			t.Fatalf("katalog %v: exit %d, want %d\n%s%s", args, code, wantCode, out, errOut)
		}
		return out, errOut
	}
	k(3, "kata", "star", "alice/go-worker-pool", "--instance", f.URL) // not logged in
	storeLoginAs(t, cfg, f.URL, "bob")
	out, _ := k(0, "kata", "star", "alice/go-worker-pool")
	wantAll(t, "star", out, "alice/go-worker-pool", "13 stars")
	out, _ = k(0, "kata", "unstar", "alice/go-worker-pool", "--json")
	var got struct {
		Stars   int
		Starred bool
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Stars != 12 || got.Starred {
		t.Errorf("unstar --json %q: %v", out, err)
	}
	if want := []string{"PUT star alice/go-worker-pool", "DELETE star alice/go-worker-pool"}; !slices.Equal(reqs(), want) {
		t.Errorf("requests %q, want %q", reqs(), want)
	}
	k(1, "kata", "unstar", "alice/nope")
	n := len(reqs())
	k(2, "kata", "star", "go-worker-pool")
	k(2, "kata", "star", "Alice/x")
	k(2, "kata", "star")
	if len(reqs()) != n {
		t.Errorf("malformed reference sent %q", reqs()[n:])
	}
	out, _ = k(0, "kata", "--help")
	wantAll(t, "kata --help", out, "kata star", "kata unstar")
}
