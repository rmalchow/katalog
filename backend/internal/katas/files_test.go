package katas

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const wp = "/api/v1/katas/alice/go-worker-pool/"

// pushMain points refs/heads/main at a new object whose tree is fsys; it returns the object id.
func (f *fakeReader) pushMain(fsys fs.FS) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := oid(100 + len(f.fss))
	if f.fss == nil {
		f.fss = map[string]fs.FS{}
	}
	f.fss[id] = fsys
	f.refs = append(f.refs, repos.Ref{Name: "refs/heads/main", Object: id})
	return id
}

// paths lists the entries of a tree response as "path:size:kind".
func paths(m map[string]any) string {
	var out []string
	for _, e := range m["entries"].([]any) {
		e := e.(map[string]any)
		out = append(out, fmt.Sprintf("%s:%.0f:%s", e["path"], e["size"], e["kind"]))
	}
	return strings.Join(out, " ")
}

func errCode(m map[string]any) any {
	if e, ok := m["error"].(map[string]any); ok {
		return e["code"]
	}
	return nil
}

func TestTreeOfVersionAndDefault(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	code, m := e.do(e.bob, "GET", wp+"tree?ref=v1.0.0", "")
	want := "README.md:1580:file TEACHER.md:1931:file go.mod:39:file katalog.yaml:2042:file pool.go:542:file"
	if code != 200 || m["ref"] != "v1.0.0" || m["commit"] != oid(1) || paths(m) != want {
		t.Fatalf("v1.0.0: %d %v\n%s", code, m, paths(m))
	}
	if _, has := m["truncated"]; has {
		t.Fatalf("truncated present: %v", m)
	}
	if code, m := e.do(e.bob, "GET", wp+"tree", ""); code != 200 || m["ref"] != "v1.0.1" || m["commit"] != oid(2) {
		t.Fatalf("default: %d %v", code, m)
	}
}

func TestTreeOfMain(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	main := e.f.pushMain(os.DirFS(kataDir(t, func(d string) {
		if err := os.WriteFile(d+"/worker_test.go", []byte("package pool\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	})))
	code, m := e.do(e.bob, "GET", wp+"tree?ref=main", "")
	if code != 200 || m["ref"] != "main" || m["commit"] != main || !strings.Contains(paths(m), "worker_test.go:13:file") {
		t.Fatalf("main: %d %v", code, m)
	}
	if _, m := e.do(e.bob, "GET", wp+"tree?ref=v1.0.1", ""); strings.Contains(paths(m), "worker_test.go") {
		t.Fatalf("v1.0.1 has worker_test.go: %v", m)
	}
	if code, m := e.do(e.bob, "GET", wp+"files/worker_test.go?ref=main", ""); code != 200 || m["content"] != "package pool\n" {
		t.Fatalf("main file: %d %v", code, m)
	}
	if code, _ := e.do(e.bob, "GET", wp+"files/worker_test.go?ref=v1.0.1", ""); code != 404 {
		t.Fatalf("file missing at v1.0.1: %d", code)
	}
}

func TestDraftFiles(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	d := "/api/v1/katas/alice/draft-kata/"
	// nothing pushed yet
	code, m := e.do(e.alice, "GET", d+"tree", "")
	if code != 200 || m["ref"] != "main" || m["commit"] != nil || len(m["entries"].([]any)) != 0 {
		t.Fatalf("empty draft: %d %v", code, m)
	}
	if c, has := m["commit"]; c != nil || !has {
		t.Fatalf("commit must be null: %v", m)
	}
	if code, _ := e.do(e.alice, "GET", d+"files/README.md", ""); code != 404 {
		t.Fatalf("file of empty draft: %d", code)
	}
	main := e.f.pushMain(os.DirFS(kataDir(t, nil)))
	if code, m := e.do(e.alice, "GET", d+"tree", ""); code != 200 || m["ref"] != "main" || m["commit"] != main || !strings.Contains(paths(m), "pool.go") {
		t.Fatalf("owner draft: %d %v", code, m)
	}
	if code, m := e.do(e.alice, "GET", d+"files/pool.go", ""); code != 200 || m["ref"] != "main" {
		t.Fatalf("owner draft file: %d %v", code, m)
	}
	for _, p := range []string{"tree", "tree?ref=main", "files/pool.go", "files/pool.go?ref=main"} {
		if code, m := e.do(e.bob, "GET", d+p, ""); code != 404 || errCode(m) != "not_found" {
			t.Errorf("bob %s: %d %v", p, code, m)
		}
	}
}

func TestTextFile(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	want, err := os.ReadFile(exampleDir + "/pool.go")
	if err != nil {
		t.Fatal(err)
	}
	code, m := e.do(e.bob, "GET", wp+"files/pool.go?ref=v1.0.0", "")
	if code != 200 || m["path"] != "pool.go" || m["ref"] != "v1.0.0" || m["commit"] != oid(1) ||
		m["size"] != float64(len(want)) || m["kind"] != "file" || m["content"] != string(want) {
		t.Fatalf("pool.go: %d %v", code, m)
	}
	if _, has := m["binary"]; has {
		t.Fatalf("binary present: %v", m)
	}
}

func TestSpecialFiles(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	large := strings.Repeat("word\n", 3<<20/5+1)
	e.f.pushMain(fstest.MapFS{
		"docs/diagram.png":   {Data: []byte("\x89PNG\r\n\x1a\n\x00\x00")},
		"latin1.txt":         {Data: []byte("caf\xe9")},
		"testdata/words.txt": {Data: []byte(large)},
		"internal/queue.go":  {Data: []byte("package internal\n")},
		"empty.txt":          {Data: []byte{}},
		"link":               {Data: []byte("internal/queue.go"), Mode: fs.ModeSymlink},
		"vendor/lib":         {Mode: fs.ModeIrregular},
	})
	_, m := e.do(e.bob, "GET", wp+"tree?ref=main", "")
	want := "docs/diagram.png:10:file empty.txt:0:file internal/queue.go:17:file latin1.txt:4:file link:17:symlink " +
		fmt.Sprintf("testdata/words.txt:%d:file vendor/lib:0:submodule", len(large))
	if paths(m) != want {
		t.Fatalf("tree:\n%s\nwant\n%s", paths(m), want)
	}
	cases := []struct{ path, want string }{
		{"docs/diagram.png", "binary"},
		{"latin1.txt", "binary"},
		{"testdata/words.txt", "tooLarge"},
	}
	for _, c := range cases {
		code, m := e.do(e.bob, "GET", wp+"files/"+c.path+"?ref=main", "")
		if _, has := m["content"]; code != 200 || m[c.want] != true || has || m["size"] == nil {
			t.Errorf("%s: %d %v", c.path, code, m)
		}
	}
	if code, m := e.do(e.bob, "GET", wp+"files/link?ref=main", ""); code != 200 || m["kind"] != "symlink" || m["content"] != "internal/queue.go" {
		t.Errorf("link: %d %v", code, m)
	}
	if code, m := e.do(e.bob, "GET", wp+"files/empty.txt?ref=main", ""); code != 200 || m["content"] != "" {
		t.Errorf("empty: %d %v", code, m)
	}
	for _, p := range []string{"internal", "vendor/lib", "docs/", "nope.txt"} {
		if code, m := e.do(e.bob, "GET", wp+"files/"+p+"?ref=main", ""); code != 404 || errCode(m) != "not_found" {
			t.Errorf("%s: %d %v", p, code, m)
		}
	}
}

// Traversal: the path is compared with tree entries, never resolved, so every form that reaches the
// handler is 404. Literal dot segments and "//" never reach it: ServeMux answers them with a redirect
// to the cleaned URL, as a browser would have cleaned it before sending.
func TestFilePathTraversal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, p := range []string{"%2Fpool.go", "%2F%2Fpool.go", "..%2Fpool.go", "%2E%2E%2Fgo-worker-pool%2Fpool.go",
		".%2Fpool.go", "docs%2F..%2Fpool.go", "%2E%2E", "pool.go/", "pool.go%2F"} {
		if code, m := e.do(e.bob, "GET", wp+"files/"+p+"?ref=v1.0.0", ""); code != 404 || errCode(m) != "not_found" {
			t.Errorf("%s: %d %v", p, code, m)
		}
	}
	for _, p := range []string{"./pool.go", "docs/../pool.go", "../../../etc/passwd", "/pool.go"} {
		if code, _ := e.do(e.bob, "GET", wp+"files/"+p+"?ref=v1.0.0", ""); code != 307 {
			t.Errorf("%s: %d, want ServeMux's redirect", p, code)
		}
	}
}

func TestTreeTruncated(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	big := fstest.MapFS{}
	for i := range maxTreeEntries + 1 {
		big[fmt.Sprintf("f%05d", i)] = &fstest.MapFile{}
	}
	e.f.pushMain(big)
	_, m := e.do(e.bob, "GET", wp+"tree?ref=main", "")
	if m["truncated"] != true || len(m["entries"].([]any)) != maxTreeEntries {
		t.Fatalf("truncated %v, %d entries", m["truncated"], len(m["entries"].([]any)))
	}
}

func TestFilesRefsAndAuth(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.f.pushMain(os.DirFS(kataDir(t, nil)))
	for _, ref := range []string{"feature-x", "v9.9.9", "1.0.0", "refs/heads/main", "HEAD", oid(1), "latest"} {
		for _, p := range []string{"tree", "files/pool.go"} {
			if code, m := e.do(e.bob, "GET", wp+p+"?ref="+ref, ""); code != 404 || errCode(m) != "not_found" {
				t.Errorf("%s %s: %d %v", p, ref, code, m)
			}
		}
	}
	for _, p := range []string{"tree", "files/pool.go"} {
		if code, m := e.do(nil, "GET", wp+p, ""); code != 401 || errCode(m) != "unauthorized" {
			t.Errorf("anonymous %s: %d %v", p, code, m)
		}
	}
	if code, _ := e.do(e.bob, "GET", "/api/v1/katas/alice/missing/tree", ""); code != 404 {
		t.Errorf("unknown kata: %d", code)
	}
}

func TestPushPublishesKataUpdated(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	alice, r := newKata(t, s)
	bob := createUser(t, s.DB, "bob", identity.RoleUser)
	h := events.NewHub(dbtest.URL(t, s.DB), slog.New(slog.DiscardHandler))
	sa, sb := h.Subscribe(alice.ID), h.Subscribe(bob.ID)
	defer sa.Close()
	defer sb.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	next := func(sub *events.Sub) events.Delivery {
		select {
		case d := <-sub.C:
			return d
		case <-time.After(5 * time.Second):
			t.Fatal("no delivery within 5 s")
			return events.Delivery{}
		}
	}
	next(sa)
	next(sb) // resync: the hub listens

	s.onPushed(t.Context(), repos.Push{Repo: r, User: alice,
		Updates: []repos.RefUpdate{{Ref: "refs/heads/main", Old: oid(0), New: oid(7)}}})
	if d := next(sa); d.Type != "kata.updated" || string(d.Data) != `{"kata":"alice/go-worker-pool"}` {
		t.Fatalf("got %s %s", d.Type, d.Data)
	}
	if err := events.Publish(t.Context(), s.DB, events.Event{Type: "marker", Users: []uuid.UUID{alice.ID, bob.ID}}); err != nil {
		t.Fatal(err)
	}
	if d := next(sb); d.Type != "marker" {
		t.Fatalf("bob got %s, want only the marker", d.Type)
	}
}
