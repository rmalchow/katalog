package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// page-breadcrumbs design.md Decision 11: start links the attempt to the workspace it runs in (and
// starts without the link when the api does not know it), resume links an unlinked attempt, and a
// journaled questionnaire is linked to the workspace.
func TestWorkspaceLinks(t *testing.T) {
	e := newQuizEnv(t)
	workspaceOf := func(i int) string {
		var ws string
		e.f.state(func() { ws = e.f.attempts[i].workspace })
		return ws
	}

	e.k(t, e.ws, "start", "katalog/go-worker-pool", "--no-clone", "--no-editor")
	if ws := workspaceOf(0); ws != "bob/go-practice" {
		t.Fatalf("started in the workspace: %q", ws)
	}

	e.f.state(func() { e.f.wsUnknown = true })
	out := e.k(t, e.ws, "start", "katalog/go-worker-pool", "--no-clone", "--no-editor")
	if !strings.Contains(out, "not linked to the workspace bob/go-practice") || workspaceOf(1) != "" {
		t.Fatalf("unknown workspace: %q\n%s", workspaceOf(1), out)
	}

	// Outside a workspace nothing is linked.
	e.f.state(func() { e.f.wsUnknown = false })
	e.k(t, t.TempDir(), "start", "katalog/go-worker-pool", "--no-clone", "--no-editor")
	if ws := workspaceOf(2); ws != "" {
		t.Fatalf("started outside: %q", ws)
	}

	// Resume links the unlinked attempt, and leaves a linked one alone.
	var name1, name0, id1 string
	e.f.state(func() { name0, name1, id1 = e.f.attempts[0].name, e.f.attempts[1].name, e.f.attempts[1].id })
	e.k(t, e.ws, "resume", name1, "--no-editor")
	e.k(t, e.ws, "resume", name0, "--no-editor")
	var reqs []string
	e.f.state(func() { reqs = append(reqs, e.f.wsLinks...) })
	if len(reqs) != 1 || reqs[0] != id1+" bob/go-practice" || workspaceOf(1) != "bob/go-practice" {
		t.Fatalf("resume requests %v", reqs)
	}

	// A journaled questionnaire is linked to the workspace; with --attempt it is not.
	maps := "title: Maps\nquestions:\n  - {id: a, type: text, prompt: \"?\"}\n"
	if err := os.WriteFile(filepath.Join(e.ws, "maps.yaml"), []byte(maps), 0o644); err != nil {
		t.Fatal(err)
	}
	e.k(t, e.ws, "questionnaire", "create", "maps.yaml", "--journal", "--no-open")
	e.k(t, e.ws, "questionnaire", "create", "maps.yaml", "--journal", "--attempt", name0, "--no-open")
	e.k(t, e.ws, "questionnaire", "create", "maps.yaml", "--no-open")
	var posted []map[string]any
	e.f.state(func() { posted = append(posted, e.f.qPosted...) })
	if len(posted) != 3 || posted[0]["workspace"] != "bob/go-practice" || posted[1]["workspace"] != nil || posted[2]["workspace"] != nil {
		t.Errorf("questionnaire bodies %v", posted)
	}
}
