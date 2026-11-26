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
	want := "Workspace bob/my-go-workspace on " + f.URL + "\nPersona:    Mentor (katalog/mentor)\nAgent:      Claude Code (katalog/claude-code)\n" +
		"Generated:  2026-12-03 10:14 UTC, commit 0123456\nOutdated:   yes (persona, agent or templates changed since). Run: katalog workspace regenerate\n"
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
	if code != 1 || !strings.Contains(out, `"code":"not_found"`) {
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
