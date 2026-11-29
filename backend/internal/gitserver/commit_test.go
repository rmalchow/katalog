package gitserver

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// generatedPaths is the shared path table: path -> valid. The same literal is copied into
// backend/internal/manifest/agent_test.go (the packages must not import each other); keep both equal.
var generatedPaths = map[string]bool{
	".agents/skills/katalog-submit/SKILL.md": true,
	".agents/skills/x/SKILL.md":              true,
	".claude/settings.json":                  true,
	".claude/skills":                         true,
	".gitignore":                             true,
	"AGENTS.md":                              true,
	"attempts-notes.md":                      true,
	"attemptsx":                              true,
	"docs/attempts":                          true,
	"notes/attempts":                         true,
	"x.git":                                  true,
	"":                                       false,
	".":                                      false,
	"../x":                                   false,
	"./x":                                    false,
	".GIT/x":                                 false,
	".claude/skills/katalog-submit/.":        false,
	".git":                                   false,
	".git/x":                                 false,
	"/abs":                                   false,
	"a/":                                     false,
	"a/../b":                                 false,
	"a/.Git/config":                          false,
	"a//b":                                   false,
	"attempts":                               false,
	"attempts/x":                             false,
	"x/.Git/y":                               false,
}

func TestValidGeneratedPath(t *testing.T) {
	t.Parallel()
	for p, want := range generatedPaths {
		if err := ValidGeneratedPath(p); (err == nil) != want {
			t.Errorf("%q: got %v, want valid=%v", p, err, want)
		}
	}
}

type cf = map[string]any

func file(path, content string) cf { return cf{"path": path, "content": []byte(content)} }

func countObjects(t *testing.T, repo string) int {
	t.Helper()
	n := 0
	filepath.WalkDir(filepath.Join(repo, "objects"), func(_ string, d fs.DirEntry, _ error) error {
		if d != nil && d.Type().IsRegular() {
			n++
		}
		return nil
	})
	return n
}

func TestCommitEndpoint(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	id := uuid.NewString()
	if w := put(s, id, testSecret); w.Code != 201 {
		t.Fatal(w.Code)
	}
	repo := s.repoPath(uuid.MustParse(id))
	const main = "refs/heads/main"
	commit := func(files []cf, del []string) (int, map[string]any) {
		return post(s, id+"/commits", testSecret, cf{"ref": main, "message": "Generate workspace\n", "files": files, "delete": del})
	}
	ls := func() string { return gitIn(t, repo, "", nil, "ls-tree", "-r", "--format=%(objectmode) %(path)", main) }

	// initial commit on an empty repository
	code, out := commit([]cf{file("a.txt", "hello"), file("dir/x", "x")}, nil)
	if code != 201 || out["created"] != true || out["parent"] != nil || out["ref"] != main {
		t.Fatal(code, out)
	}
	c1 := out["commit"].(string)
	if got := gitIn(t, repo, "", nil, "log", "-1", "--format=%an <%ae>|%cn|%P|%B", main); got != "Katalog <noreply@katalog.invalid>|Katalog||Generate workspace" {
		t.Fatalf("%q", got)
	}
	if got := gitIn(t, repo, "", nil, "cat-file", "blob", main+":a.txt"); got != "hello" {
		t.Fatal(got)
	}

	// a later commit keeps the unrelated file and has the parent
	code, out = commit([]cf{file("b.txt", "b")}, nil)
	if code != 201 || out["parent"] != c1 {
		t.Fatal(code, out)
	}
	c2 := out["commit"].(string)
	if got := ls(); got != "100644 a.txt\n100644 b.txt\n100644 dir/x" {
		t.Fatal(got)
	}

	// no-op: 200, tip unchanged, parent is the tip's parent
	code, out = commit([]cf{file("b.txt", "b")}, []string{"missing"})
	if code != 200 || out["created"] != false || out["commit"] != c2 || out["parent"] != c1 {
		t.Fatal(code, out)
	}
	if gitIn(t, repo, "", nil, "rev-parse", main) != c2 {
		t.Fatal("tip moved")
	}

	// delete, mode 100755, a file replacing a directory and a file below a parent file
	code, out = commit([]cf{{"path": "run.sh", "content": []byte("#!/bin/sh\n"), "mode": "100755"},
		file("dir", "now a file"), file("b.txt/y", "y")}, []string{"a.txt"})
	if code != 201 || out["parent"] != c2 {
		t.Fatal(code, out)
	}
	if got := ls(); got != "100644 b.txt/y\n100644 dir\n100755 run.sh" {
		t.Fatal(got)
	}
	gitIn(t, repo, "", nil, "fsck", "--strict")

	// invalid requests: 400 and no new objects
	before := countObjects(t, repo)
	bad := [][]cf{{file("a", "1"), file("a/b", "2")}}
	for p, valid := range generatedPaths {
		if !valid {
			bad = append(bad, []cf{file(p, "z")})
		}
	}
	for _, files := range bad {
		if code, out := commit(files, nil); code != 400 || errCode(out) != "bad_request" {
			t.Errorf("%v: %d %v", files[len(files)-1]["path"], code, out)
		}
	}
	for name, b := range map[string]cf{
		"duplicate across lists": {"ref": main, "message": "m", "files": []cf{file("q", "q")}, "delete": []string{"q"}},
		"bad mode":               {"ref": main, "message": "m", "files": []cf{{"path": "q", "content": []byte("q"), "mode": "120000"}}},
		"empty":                  {"ref": main, "message": "m"},
		"no message":             {"ref": main, "files": []cf{file("q", "q")}},
		"NUL in message":         {"ref": main, "message": "a\x00b", "files": []cf{file("q", "q")}},
		"branch name only":       {"ref": "main", "message": "m", "files": []cf{file("q", "q")}},
		"tag":                    {"ref": "refs/tags/x", "message": "m", "files": []cf{file("q", "q")}},
		"bad ref":                {"ref": "refs/heads/a..b", "message": "m", "files": []cf{file("q", "q")}},
		"unknown field":          {"ref": main, "message": "m", "files": []cf{file("q", "q")}, "parent": c1},
	} {
		if code, out := post(s, id+"/commits", testSecret, b); code != 400 {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if after := countObjects(t, repo); after != before {
		t.Fatalf("objects %d -> %d", before, after)
	}

	ok := cf{"ref": main, "message": "m", "files": []cf{file("q", "q")}}
	if code, _ := post(s, uuid.NewString()+"/commits", testSecret, ok); code != 404 {
		t.Fatal(code)
	}
	if code, _ := post(s, id+"/commits", "", ok); code != 401 {
		t.Fatal(code)
	}
}

// TestCommitRace: a push lands between rev-parse and update-ref; the generated commit is laid over it.
func TestCommitRace(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	id := uuid.NewString()
	put(s, id, testSecret)
	repo := s.repoPath(uuid.MustParse(id))
	const main = "refs/heads/main"
	req := func(f cf) (int, map[string]any) {
		return post(s, id+"/commits", testSecret, cf{"ref": main, "message": "gen", "files": []cf{f}})
	}
	if code, out := req(file("a", "1")); code != 201 {
		t.Fatal(code, out)
	}
	var moved string
	s.beforeUpdateRef = func() {
		if moved != "" {
			return
		}
		tip := gitIn(t, repo, "", nil, "rev-parse", main)
		blob := gitIn(t, repo, "pushed", nil, "hash-object", "-w", "--stdin")
		tree := gitIn(t, repo, gitIn(t, repo, "", nil, "ls-tree", tip)+"\n100644 blob "+blob+"\tpushed.txt\n", nil, "mktree")
		moved = gitIn(t, repo, "", nil, "commit-tree", tree, "-p", tip, "-m", "learner push")
		gitIn(t, repo, "", nil, "update-ref", main, moved)
	}
	code, out := req(file("b", "2"))
	if code != 201 || out["parent"] != moved {
		t.Fatal(code, out, moved)
	}
	got := gitIn(t, repo, "", nil, "ls-tree", "--name-only", main)
	if strings.Join(strings.Fields(got), " ") != "a b pushed.txt" {
		t.Fatal(got)
	}
}
