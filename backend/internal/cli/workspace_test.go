package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wsFixture: bob logged in, his workspace my-go-workspace on the fake api, and a clone dir with
// .katalog/workspace.json and an attempts/x subdirectory to run from.
func wsFixture(t *testing.T, workspace string) (f *fakeAPI, root, sub string) {
	t.Helper()
	f, cfg, _ := setupFixture(t)
	f.addWorkspace("my-go-workspace", "Claude Code")
	storeLoginAs(t, cfg, f.URL, "bob")
	root = t.TempDir()
	sub = filepath.Join(root, "attempts", "x")
	if err := os.MkdirAll(filepath.Join(root, ".katalog"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	wf := `{"formatVersion":1,"instanceUrl":"` + f.URL + `","workspace":"` + workspace + `"}`
	if err := os.WriteFile(filepath.Join(root, ".katalog", "workspace.json"), []byte(wf), 0o644); err != nil {
		t.Fatal(err)
	}
	return f, root, sub
}

func TestWorkspaceStatus(t *testing.T) {
	f, _, sub := wsFixture(t, "bob/my-go-workspace")
	env := Env{Dir: sub, Stdin: noStdin{t}}
	out, errOut, code := run(t, env, "workspace", "status")
	if code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	want := "Workspace bob/my-go-workspace on " + f.URL + "\nObjective:  -\nPersona:    Mentor (katalog/mentor)\nAgent:      Claude Code (katalog/claude-code)\n" +
		"Generated:  2026-12-03 10:14 UTC, commit 0123456\nOutdated:   yes (objective, persona, agent or templates changed since). Run: katalog workspace regenerate\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	out, _, code = run(t, env, "workspace", "status", "--json")
	var v map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || v["outdated"] != true || v["name"] != "my-go-workspace" {
		t.Errorf("--json: exit %d\n%s", code, out)
	}
}

func TestWorkspaceRegenerate(t *testing.T) {
	f, root, sub := wsFixture(t, "bob/my-go-workspace")
	env := Env{Dir: sub, Stdin: noStdin{t}}
	out, errOut, code := run(t, env, "workspace", "regenerate")
	if code != 0 || out != "Regenerated bob/my-go-workspace: new commit 8b2e07d. Run: git pull --ff-only\n" {
		t.Fatalf("changed: exit %d\n%s%s", code, out, errOut)
	}
	if es, _ := os.ReadDir(root); len(es) != 2 { // .katalog, attempts: the clone is untouched
		t.Errorf("clone changed: %v", es)
	}
	out, _, code = run(t, env, "workspace", "regenerate")
	if code != 0 || out != "bob/my-go-workspace is already up to date.\n" {
		t.Errorf("unchanged: exit %d\n%s", code, out)
	}
	out, _, code = run(t, env, "workspace", "regenerate", "--persona", "beginner-coach", "--json")
	var v map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || v["changed"] != false || v["name"] != "my-go-workspace" {
		t.Errorf("--json: exit %d\n%s", code, out)
	}
	f.state(func() {
		if len(f.regens) != 3 || f.regens[0] != "{}" || f.regens[2] != `{"persona":"beginner-coach"}` {
			t.Errorf("bodies: %q", f.regens)
		}
	})
}

func TestWorkspaceFailures(t *testing.T) {
	// Outside a workspace.
	setupFixture(t)
	out, errOut, code := run(t, Env{Dir: t.TempDir(), Stdin: noStdin{t}}, "workspace", "status", "--json")
	if code != 1 || !strings.Contains(out, `"code":"not_in_workspace"`) {
		t.Errorf("outside: exit %d\n%s%s", code, out, errOut)
	}

	// Another account's workspace: no regenerate request.
	f, _, sub := wsFixture(t, "alice/my-go-workspace")
	_, errOut, code = run(t, Env{Dir: sub, Stdin: noStdin{t}}, "workspace", "regenerate")
	if code != 1 {
		t.Errorf("other account: exit %d", code)
	}
	wantAll(t, "stderr", errOut, "alice", "bob", "katalog logout")
	f.state(func() {
		if len(f.regens) != 0 {
			t.Errorf("regenerate requested: %q", f.regens)
		}
	})

	// Unknown workspace name.
	_, _, sub = wsFixture(t, "bob/nope")
	out, _, code = run(t, Env{Dir: sub, Stdin: noStdin{t}}, "workspace", "status", "--json")
	if code != 1 || !strings.Contains(out, `"code":"not_found"`) || !strings.Contains(out, "deleted, or it never existed") {
		t.Errorf("unknown: exit %d\n%s", code, out)
	}

	// Not logged in.
	f, _, sub = wsFixture(t, "bob/my-go-workspace")
	t.Setenv("KATALOG_CONFIG_DIR", t.TempDir())
	_, _, code = run(t, Env{Dir: sub, Stdin: noStdin{t}}, "workspace", "status")
	if code != 3 {
		t.Errorf("not logged in: exit %d", code)
	}
}

// TestWorkspaceEdit: the cli spec's "Edit the objective" (workspace-objective-delete).
func TestWorkspaceEdit(t *testing.T) {
	f, _, sub := wsFixture(t, "bob/my-go-workspace")
	env := Env{Dir: sub, Stdin: noStdin{t}}
	out, errOut, code := run(t, env, "workspace", "edit", "--objective", "I want to learn Python")
	if code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "edit", out, "Objective of bob/my-go-workspace: I want to learn Python", "katalog workspace regenerate")
	out, _, code = run(t, env, "workspace", "status")
	if code != 0 || !strings.Contains(out, "Objective:  I want to learn Python\n") {
		t.Errorf("status after edit: exit %d\n%s", code, out)
	}
	if _, _, code = run(t, env, "workspace", "edit", "--objective", "", "--json"); code != 0 {
		t.Errorf("clear: exit %d", code)
	}
	f.state(func() {
		want := []string{`PATCH 0193d7a2-0000-7000-8000-000000000001 {"objective":"I want to learn Python"}`, `PATCH 0193d7a2-0000-7000-8000-000000000001 {"objective":""}`}
		if strings.Join(f.wsReqs, "|") != strings.Join(want, "|") {
			t.Errorf("requests %q", f.wsReqs)
		}
	})
	if _, errOut, code = run(t, env, "workspace", "edit"); code != 2 || !strings.Contains(errOut, "--objective") {
		t.Errorf("no flag: exit %d %s", code, errOut)
	}
}

// TestWorkspaceCreate: the cli spec's "Workspace create".
func TestWorkspaceCreate(t *testing.T) {
	f, cfg, _ := setupFixture(t)
	storeLoginAs(t, cfg, f.URL, "bob")
	out, errOut, code := run(t, Env{Stdin: noStdin{t}}, "workspace", "create", "py-start", "--persona", "beginner-coach", "--agent", "claude-code", "--objective", "I want to learn Python")
	if code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "create", out, f.URL+"/bob/workspaces/0193d7a2-0000-7000-8000-0000000000c1", "katalog setup bob/py-start")
	f.state(func() {
		if len(f.wsReqs) != 1 || f.wsReqs[0] != `POST {"agent":"claude-code","name":"py-start","objective":"I want to learn Python","persona":"beginner-coach"}` {
			t.Errorf("requests %q", f.wsReqs)
		}
	})
	for _, args := range [][]string{
		{"workspace", "create", "py-two", "--agent", "claude-code"},
		{"workspace", "create", "py-two", "--persona", "beginner-coach"},
		{"workspace", "create", "Bad_Name", "--persona", "beginner-coach", "--agent", "claude-code"},
		{"workspace", "create", "--persona", "beginner-coach", "--agent", "claude-code"},
	} {
		if _, _, code := run(t, Env{Stdin: noStdin{t}}, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
	f.state(func() {
		if len(f.wsReqs) != 1 {
			t.Errorf("usage errors sent requests: %q", f.wsReqs[1:])
		}
	})
}

// TestWorkspaceDelete: the cli spec's "Workspace delete", then status in the deleted clone.
func TestWorkspaceDelete(t *testing.T) {
	f, _, sub := wsFixture(t, "bob/my-go-workspace")
	reqs := func() (r []string) { f.state(func() { r = append(r, f.wsReqs...) }); return r }

	// No terminal, no --yes: usage error naming --yes, no request.
	if _, errOut, code := run(t, Env{Dir: sub}, "workspace", "delete", "my-go-workspace"); code != 2 || !strings.Contains(errOut, "--yes") || len(reqs()) != 0 {
		t.Errorf("no terminal: exit %d %s %q", code, errOut, reqs())
	}
	// Mismatching confirmation: nothing deleted.
	// Codes are printed with --json only (design.md Decision 3).
	out, errOut, code := run(t, Env{Dir: sub, Stdin: ttyReader{strings.NewReader("my-go\n")}}, "workspace", "delete", "my-go-workspace", "--json")
	if code != 1 || !strings.Contains(out, `"code":"not_confirmed"`) || !strings.Contains(errOut, "nothing was deleted") || len(reqs()) != 0 {
		t.Errorf("mismatch: exit %d %s%s %q", code, out, errOut, reqs())
	}
	// Unknown name.
	if out, errOut, code := run(t, Env{Dir: sub}, "workspace", "delete", "nope", "--yes", "--json"); code != 1 || !strings.Contains(out, `"code":"not_found"`) {
		t.Errorf("unknown: exit %d %s%s", code, out, errOut)
	}
	// Confirmed on a terminal.
	out, errOut, code = run(t, Env{Dir: sub, Stdin: ttyReader{strings.NewReader("my-go-workspace\n")}}, "workspace", "delete", "my-go-workspace")
	if code != 0 {
		t.Fatalf("delete: exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "prompt", errOut, "Type my-go-workspace to delete the workspace bob/my-go-workspace")
	wantAll(t, "delete", out, "Deleted the workspace bob/my-go-workspace", "Local clones are untouched")
	if r := reqs(); len(r) != 1 || r[0] != "DELETE 0193d7a2-0000-7000-8000-000000000001" {
		t.Errorf("requests %q", r)
	}
	if _, err := os.Stat(filepath.Join(sub, "..", "..", ".katalog", "workspace.json")); err != nil {
		t.Errorf("local clone touched: %v", err)
	}
	// The clone of the deleted workspace reports it gone.
	out, errOut, code = run(t, Env{Dir: sub, Stdin: noStdin{t}}, "workspace", "status", "--json")
	if code != 1 || !strings.Contains(out, `"code":"not_found"`) || !strings.Contains(errOut, "deleted, or it never existed") {
		t.Errorf("status after delete: exit %d\n%s%s", code, out, errOut)
	}
}
