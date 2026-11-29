package gitserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// gitIn runs git in the bare repo (extra env appended) and returns trimmed stdout.
func gitIn(t *testing.T, repo, stdin string, extra []string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Env = append(os.Environ(), "GIT_DIR="+repo, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	c.Env = append(c.Env, extra...)
	c.Stdin = strings.NewReader(stdin)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

type fixture struct {
	s       *Server
	id      string
	repo    string
	commit  string
	blobs   map[string]string // name -> blob id
	annTag  string
	bigBlob string
}

// newFixture builds a bare repo with plumbing only.
func newFixture(t *testing.T) fixture {
	s := newTestServer(t)
	id := uuid.Must(uuid.NewV7()).String()
	if w := put(s, id, testSecret); w.Code != 201 {
		t.Fatal(w.Code)
	}
	repo := s.repoPath(uuid.MustParse(id))
	blob := func(content string) string { return gitIn(t, repo, content, nil, "hash-object", "-w", "--stdin") }
	f := fixture{s: s, id: id, repo: repo, blobs: map[string]string{}}
	for name, c := range map[string]string{"katalog.yaml": "name: x\n", "notes": "notes\n", "run.sh": "#!/bin/sh\n", "link": "docs/notes.md", "big": strings.Repeat("a", 2<<20)} {
		f.blobs[name] = blob(c)
	}
	docs := gitIn(t, repo, "100644 blob "+f.blobs["notes"]+"\tnotes.md\n", nil, "mktree")
	root := gitIn(t, repo, strings.Join([]string{
		"100644 blob " + f.blobs["katalog.yaml"] + "\tkatalog.yaml",
		"040000 tree " + docs + "\tdocs",
		"100755 blob " + f.blobs["run.sh"] + "\trun.sh",
		"120000 blob " + f.blobs["link"] + "\tlink",
		"100644 blob " + f.blobs["big"] + "\tbig.bin", ""}, "\n"), nil, "mktree")
	f.commit = gitIn(t, repo, "", nil, "commit-tree", "-m", "init", root)
	gitIn(t, repo, "", nil, "update-ref", "refs/heads/main", f.commit)
	gitIn(t, repo, "", nil, "update-ref", "refs/tags/v1.0.0", f.commit)
	f.annTag = gitIn(t, repo, "object "+f.commit+"\ntype commit\ntag v1.1.0\ntagger t <t@t> 1700000000 +0000\n\nrel\n", nil, "mktag")
	gitIn(t, repo, "", nil, "update-ref", "refs/tags/v1.1.0", f.annTag)
	return f
}

func (f fixture) get(path, secret string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/internal/v1/repos/"+path, nil)
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	w := httptest.NewRecorder()
	f.s.Mux().ServeHTTP(w, req)
	return w
}

func (f fixture) ok(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	return f.get(path, testSecret)
}

func TestReadRefs(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	w := f.ok(t, f.id+"/refs?prefix=refs/tags/")
	var r struct {
		Refs []struct{ Ref, Object string }
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || len(r.Refs) != 2 ||
		r.Refs[0].Ref != "refs/tags/v1.0.0" || r.Refs[0].Object != f.commit ||
		r.Refs[1].Ref != "refs/tags/v1.1.0" || r.Refs[1].Object != f.annTag {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := f.ok(t, f.id+"/refs?prefix=refs/nothing/"); w.Code != 200 || !strings.Contains(w.Body.String(), `"refs":[]`) {
		t.Fatalf("empty: %d %s", w.Code, w.Body)
	}
}

func TestReadTree(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	w := f.ok(t, f.id+"/tree?rev="+f.annTag) // annotated tag peels to the commit
	var r struct {
		Commit  string
		Entries []struct {
			Path, Mode, Object string
			Size               int64
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Commit != f.commit {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	modes := map[string]string{}
	sizes := map[string]int64{}
	for _, e := range r.Entries {
		modes[e.Path], sizes[e.Path] = e.Mode, e.Size
	}
	want := map[string]string{"katalog.yaml": "100644", "docs/notes.md": "100644", "run.sh": "100755", "link": "120000", "big.bin": "100644"}
	if len(modes) != len(want) {
		t.Fatalf("entries %v", modes)
	}
	for p, m := range want {
		if modes[p] != m {
			t.Errorf("%s mode %q want %q", p, modes[p], m)
		}
	}
	if sizes["big.bin"] != 2<<20 || sizes["katalog.yaml"] != 8 {
		t.Errorf("sizes %v", sizes)
	}
	if w := f.ok(t, f.id+"/tree?rev="+f.blobs["notes"]); w.Code != 422 || !strings.Contains(w.Body.String(), "not_a_commit") {
		t.Errorf("blob rev: %d %s", w.Code, w.Body)
	}
	if w := f.ok(t, f.id+"/tree?rev="+strings.Repeat("0", 40)); w.Code != 422 {
		t.Errorf("missing rev: %d", w.Code)
	}
}

func TestReadBlob(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if w := f.ok(t, f.id+"/blobs/"+f.blobs["katalog.yaml"]); w.Code != 200 || w.Body.String() != "name: x\n" ||
		w.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("%d %q", w.Code, w.Body)
	}
	if w := f.ok(t, f.id+"/blobs/"+f.blobs["big"]); w.Code != 200 || w.Body.Len() != 1<<20+1 {
		t.Fatalf("big: %d %d", w.Code, w.Body.Len())
	}
	empty := gitIn(t, f.repo, "", nil, "hash-object", "-w", "--stdin")
	if w := f.ok(t, f.id+"/blobs/"+empty); w.Code != 200 || w.Body.Len() != 0 {
		t.Fatalf("empty: %d", w.Code)
	}
	if w := f.ok(t, f.id+"/blobs/"+strings.Repeat("1", 40)); w.Code != 404 {
		t.Fatalf("missing: %d", w.Code)
	}
}

func TestReadBadInput(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	good := strings.Repeat("a", 40)
	for _, p := range []string{
		f.id + "/tree?rev=main", f.id + "/tree", f.id + "/tree?rev=" + strings.ToUpper(good), f.id + "/tree?rev=--output=x",
		f.id + "/blobs/main", f.id + "/blobs/" + good[:39],
		f.id + "/refs?prefix=heads/", f.id + "/refs?prefix=refs/../x",
		f.id + "/tree?rev=" + good + "&quarantine=x", f.id + "/tree?rev=" + good + "&quarantine=tmp_objdir-incoming-..%2f..",
		f.id + "/blobs/" + good + "?quarantine=objects",
	} {
		if w := f.ok(t, p); w.Code != 400 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	for _, p := range []string{"not-a-uuid/refs", uuid.Must(uuid.NewV7()).String() + "/refs"} {
		if w := f.ok(t, p); w.Code != 404 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	if w := f.ok(t, f.id+"/tree?rev="+good+"&quarantine=tmp_objdir-incoming-gone01"); w.Code != 404 {
		t.Errorf("gone quarantine: %d", w.Code)
	}
	for _, p := range []string{"/refs", "/tree?rev=" + good, "/blobs/" + good} {
		if w := f.get(f.id+p, ""); w.Code != 401 {
			t.Errorf("no secret %s: %d", p, w.Code)
		}
	}
}

func TestReadQuarantine(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const q = "tmp_objdir-incoming-test01"
	dir := filepath.Join(f.repo, "objects", q)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	qenv := []string{"GIT_OBJECT_DIRECTORY=" + dir, "GIT_ALTERNATE_OBJECT_DIRECTORIES=" + filepath.Join(f.repo, "objects")}
	b := gitIn(t, f.repo, "quarantined\n", qenv, "hash-object", "-w", "--stdin")
	tr := gitIn(t, f.repo, "100644 blob "+b+"\tq.txt\n", qenv, "mktree")
	c := gitIn(t, f.repo, "", qenv, "commit-tree", "-m", "q", tr)
	if w := f.ok(t, f.id+"/tree?rev="+c+"&quarantine="+q); w.Code != 200 || !strings.Contains(w.Body.String(), "q.txt") {
		t.Fatalf("with: %d %s", w.Code, w.Body)
	}
	if w := f.ok(t, f.id+"/blobs/"+b+"?quarantine="+q); w.Code != 200 || w.Body.String() != "quarantined\n" {
		t.Fatalf("blob with: %d %q", w.Code, w.Body)
	}
	if w := f.ok(t, f.id+"/tree?rev="+c); w.Code != 422 {
		t.Fatalf("without: %d", w.Code)
	}
}
