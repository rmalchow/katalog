package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestEditorOpensWork (editor-opens-work): start, resume and kata create open the remembered editor
// on the folder they cloned or updated. The editors are fakes on setupFixture's PATH that log their
// working directory and arguments; no real editor can start.
func TestEditorOpensWork(t *testing.T) {
	x := newLayoutFixture(t)
	codeLog, vimLog := fakeBin(t, "code"), fakeBin(t, "vim")
	cfg := os.Getenv("KATALOG_CONFIG_DIR")
	remember := func(e string) {
		t.Helper()
		if err := rememberInstance(cfg, x.f.URL, time.Now, func(c *instanceConfig) { c.Editor = e }); err != nil {
			t.Fatal(err)
		}
	}
	opened := func(out string) bool {
		t.Helper()
		var v struct{ EditorOpened *bool }
		if err := json.Unmarshal([]byte(out), &v); err != nil || v.EditorOpened == nil {
			t.Fatalf("no editorOpened in %s", out)
		}
		return *v.EditorOpened
	}
	ws := x.ws("go-practice")
	attempt := func(n string) string { return filepath.Join(x.l.attempts("bob"), "go-worker-pool-"+n) }
	noEditorLines := func(what, out string) {
		t.Helper()
		if strings.Contains(out, "Opening ") || strings.Contains(out, "Open it yourself") {
			t.Errorf("%s names an editor:\n%s", what, out)
		}
	}

	// Nothing remembered (setup ran without a terminal): nothing opens although code is on PATH.
	out, _ := x.k(ws, "start", "katalog/go-worker-pool")
	noEditorLines("start without an editor", out)
	// none.
	remember(editorNone)
	if out, _ = x.k(ws, "resume", "go-worker-pool-1", "--json"); opened(out) {
		t.Error("resume with none: editorOpened")
	}
	// A terminal editor is named, never started.
	remember("vim")
	out, _ = x.k(ws, "resume", "go-worker-pool-1")
	wantAll(t, "terminal editor", out, "Open it yourself with: vim "+attempt("1")+"\n")
	// A GUI editor, but --no-editor, or nothing cloned.
	remember("code")
	if out, _ = x.k(ws, "resume", "go-worker-pool-1", "--no-editor", "--json"); opened(out) {
		t.Error("resume --no-editor: editorOpened")
	}
	if out, _ = x.k(ws, "start", "--no-clone", "--json", "katalog/go-worker-pool"); opened(out) {
		t.Error("start --no-clone: editorOpened")
	}
	repo := t.TempDir()
	x.mustGit(repo, "init", "-q")
	if out, _ = x.k(repo, "kata", "create", "--here", "--json", "here-kata"); opened(out) {
		t.Error("kata create --here: editorOpened")
	}
	// None of these started a process (openEditor returns before starting one).
	if exists(codeLog) || exists(vimLog) {
		t.Fatal("an editor was started")
	}

	// start opens the new clone, in text and with --json; resume opens it again.
	out, _ = x.k(ws, "start", "katalog/go-worker-pool")
	wantAll(t, "start", out, "Opening VS Code (code) on "+attempt("3")+".\n\nNext: cd ")
	waitFile(t, codeLog, attempt("3")+"\n"+attempt("3")+"\n") // working directory and argument
	if out, _ = x.k(ws, "start", "katalog/go-worker-pool", "--json"); !opened(out) {
		t.Error("start --json: editorOpened false")
	}
	waitFile(t, codeLog, attempt("4")+"\n"+attempt("4")+"\n")
	if out, _ = x.k(ws, "resume", "go-worker-pool-3", "--json"); !opened(out) {
		t.Error("resume --json: editorOpened false")
	}
	out, _ = x.k(attempt("3"), "resume", "go-worker-pool-3") // in the clone itself
	wantAll(t, "resume in the clone", out, "Opening VS Code (code) on "+attempt("3")+".\n")

	// kata create opens the new kata, text and JSON.
	kata := filepath.Join(x.l.katas("bob"), "go-channels")
	out, _ = x.k(x.home, "kata", "create", "go-channels")
	wantAll(t, "kata create", out, "Opening VS Code (code) on "+filepath.Join("Katalog", x.l.host, "bob", "katas", "go-channels")+".\n")
	waitFile(t, codeLog, kata+"\n"+kata+"\n")
	if out, _ = x.k(x.home, "kata", "create", "go-select", "--json"); !opened(out) {
		t.Error("kata create --json: editorOpened false")
	}
	waitFile(t, codeLog, filepath.Join(x.l.katas("bob"), "go-select")+"\n")

	// A remembered editor that is gone: a warning, the attempt is cloned, exit 0.
	remember("cursor")
	out, errOut := x.k(ws, "start", "katalog/go-worker-pool", "--json")
	wantAll(t, "missing editor", errOut, "warning: could not open Cursor (cursor)")
	if opened(out) || !exists(filepath.Join(attempt("5"), "README.md")) {
		t.Errorf("missing editor: %s", out)
	}

	// Every start of code is accounted for: start x2, resume x2, kata create x2 (two lines each).
	lines := func() (string, int) {
		b, _ := os.ReadFile(codeLog)
		return string(b), strings.Count(string(b), "\n")
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if _, n := lines(); n >= 12 {
			break
		}
	}
	time.Sleep(200 * time.Millisecond) // room for a seventh, unwanted start to show up
	if b, n := lines(); n != 12 {
		t.Errorf("code started %d times, want 6:\n%s", n/2, b)
	}
	if exists(vimLog) {
		t.Error("vim was started")
	}
}
