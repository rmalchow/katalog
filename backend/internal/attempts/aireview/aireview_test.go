package aireview

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// objectives of examples/katas/go-worker-pool.
var poolObjectives = []Objective{
	{ID: "bounded-concurrency", Title: "At most N jobs run at the same time", Checks: []string{
		"Run never executes more than workers jobs at the same time, however many jobs it is given.",
		"The number of goroutines Run starts does not grow with the number of jobs."}},
	{ID: "all-results", Title: "Every job produces exactly one result", Checks: []string{
		"Run returns one result per job, at the same index as the job in the input slice.",
		"No result is lost or duplicated when jobs finish in a different order than they started."}},
	{ID: "clean-cancellation", Title: "Cancellation stops the pool without leaks", Checks: []string{
		"After ctx is cancelled, no new job is started and Run returns ctx.Err() or the first job error.",
		"When Run returns, every goroutine it started has exited.",
		"Shared state is only touched through channels or explicit synchronisation, so the code has no data races."}},
}

// repo is an in-memory pair of trees with their blobs.
type repo struct {
	blobs     map[string][]byte
	ver, sub  []Entry
	blobReads []string
}

func newRepo() *repo { return &repo{blobs: map[string][]byte{}} }

func (r *repo) entry(path, mode string, content []byte) Entry {
	sum := sha1.Sum(append([]byte(path+"\x00"), content...))
	id := hex.EncodeToString(sum[:])
	r.blobs[id] = content
	return Entry{Path: path, Mode: mode, Object: id, Size: int64(len(content))}
}

// both adds the same file to version and submission (unchanged).
func (r *repo) both(path, content string) {
	e := r.entry(path, "100644", []byte(content))
	r.ver = append(r.ver, e)
	r.sub = append(r.sub, e)
}

func (r *repo) version(path, content string) {
	r.ver = append(r.ver, r.entry(path, "100644", []byte(content)))
}
func (r *repo) submit(path, content string) {
	r.sub = append(r.sub, r.entry(path, "100644", []byte(content)))
}

func (r *repo) blob(id string) ([]byte, error) {
	r.blobReads = append(r.blobReads, id)
	b, ok := r.blobs[id]
	if !ok {
		return nil, errors.New("no such blob")
	}
	return b, nil
}

func lines(n int, f string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, f+"\n", i)
	}
	return b.String()
}

// poolRepo: pool.go modified (60 lines), pool_test.go added, go.mod and README unchanged.
func poolRepo() *repo {
	r := newRepo()
	r.both("katalog.yaml", "title: Worker pool with channels\n")
	r.both("README.md", "# Worker pool\n")
	r.both("TEACHER.md", "Spoiler.\n")
	r.both("go.mod", "module example.com/pool\n\ngo 1.24\n")
	r.version("pool.go", "package pool\n\nfunc Run() {}\n")
	r.submit("pool.go", "package pool\n\n"+lines(58, "// line %d"))
	r.submit("pool_test.go", "package pool\n\nimport \"testing\"\n")
	r.version("old.go", "package pool\n")
	return r
}

func poolMaterial(r *repo) Material {
	return Material{Kata: "alice/go-worker-pool", KataTitle: "Worker pool with channels", Version: "v1.2.0",
		AttemptName: "go-worker-pool-1", SubmissionNumber: 2,
		VersionCommit: strings.Repeat("a", 40), SubmissionCommit: strings.Repeat("3", 40),
		Objectives: poolObjectives, LearnerInstructions: "Build a worker pool.", TeacherInstructions: "Use a WaitGroup.",
		LearnerFile: "README.md", TeacherFile: "TEACHER.md",
		SpecialFiles:   []string{"katalog.yaml", "katalog.yml", "katalog.json", "README.md", "TEACHER.md"},
		VersionEntries: r.ver, SubmissionEntries: r.sub, Blob: r.blob, MaxTokens: 60000,
		Previous: &PreviousReview{Number: 1, Kind: "ai", Verdict: "needs_work", UnmetObjectives: []string{"clean-cancellation"},
			Summary: "The pool is bounded but cancellation is not handled yet."}}
}

func mustBuild(t *testing.T, m Material) *Input {
	t.Helper()
	in, err := Build(m)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func fileStatus(in *Input, path string) InputFile {
	for _, f := range in.Info.Files {
		if f.Path == path {
			return f
		}
	}
	return InputFile{}
}

func TestBuildOrderAndFences(t *testing.T) {
	in := mustBuild(t, poolMaterial(poolRepo()))
	if in.Full["pool.go"] != 60 || in.Full["pool_test.go"] != 3 || in.Full["go.mod"] != 3 {
		t.Fatalf("full files: %v", in.Full)
	}
	if _, ok := in.Full["README.md"]; ok {
		t.Error("README.md was sent as a starter file")
	}
	for path, want := range map[string]InputFile{
		"pool.go":      {Path: "pool.go", Status: StatusModified, Sent: SentFull},
		"pool_test.go": {Path: "pool_test.go", Status: StatusAdded, Sent: SentFull},
		"go.mod":       {Path: "go.mod", Status: StatusUnchanged, Sent: SentFull},
		"old.go":       {Path: "old.go", Status: StatusDeleted, Sent: SentListed},
	} {
		if got := fileStatus(in, path); got != want {
			t.Errorf("%s: %+v, want %+v", path, got, want)
		}
	}
	p := in.Info.Parts
	if !p.Diff || !p.LearnerInstructions || !p.TeacherInstructions || !p.PreviousReview || in.Truncated {
		t.Errorf("parts %+v truncated %v", p, in.Truncated)
	}
	v := in.Volatile
	order := []string{`<untrusted path="pool.go"`, `<untrusted path="pool_test.go"`, `<untrusted path="diff"`,
		`<untrusted path="review/submission-1"`, `<untrusted path="go.mod"`}
	last := -1
	for _, s := range order {
		i := strings.Index(v, s)
		if i < 0 || i < last {
			t.Fatalf("%s missing or out of order in volatile:\n%s", s, v)
		}
		last = i
	}
	if !strings.Contains(v, "    3| // line 1\n") || !strings.Contains(v, "--- v1.2.0/pool.go\n+++ submission/2/pool.go\n") {
		t.Errorf("numbering or diff header missing:\n%s", v)
	}
	if !strings.Contains(in.Stable, `<untrusted path="README.md"`) || !strings.Contains(in.Stable, "bounded-concurrency#1: The number") {
		t.Errorf("stable:\n%s", in.Stable)
	}
	if strings.Contains(in.Stable, "# Kata alice/go-worker-pool, version v1.2.0: ") {
		t.Error("the kata title is outside the fence")
	}
	if n := strings.Count(in.Stable+in.Volatile, `nonce="`+in.Nonce+`"`); n < 10 {
		t.Errorf("only %d fences carry the nonce", n)
	}
	if !strings.HasPrefix(in.Info.Digest, "sha256:") {
		t.Errorf("digest %q", in.Info.Digest)
	}
	// Same input, other nonce: same digest.
	if again := mustBuild(t, poolMaterial(poolRepo())); again.Info.Digest != in.Info.Digest || again.Nonce == in.Nonce {
		t.Error("digest depends on the nonce, or the nonce repeated")
	}
}

func TestBuildTooLarge(t *testing.T) {
	m := poolMaterial(poolRepo())
	m.MaxTokens = 500
	_, err := Build(m)
	var tl *TooLargeError
	if !errors.As(err, &tl) || tl.Allowed != 500 || tl.Needed <= 500 {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(tl.Error(), "this instance reviews at most 500") {
		t.Errorf("message %q", tl.Error())
	}
}

// TestBuildOptionalOmitted: optional parts are omitted in order once they do not fit.
func TestBuildOptionalOmitted(t *testing.T) {
	r := poolRepo()
	r.both("big.txt", lines(1000, "starter line %d with some words in it")) // about 40 KiB
	m := poolMaterial(r)
	full := mustBuild(t, func() Material { m := poolMaterial(poolRepo()); return m }())
	m.MaxTokens = full.Info.Tokens + 2000 // room for the base input and its reserve, not for big.txt
	in := mustBuild(t, m)
	if f := fileStatus(in, "big.txt"); f.Sent != SentOmitted {
		t.Fatalf("big.txt: %+v", f)
	}
	if !in.Truncated || !strings.Contains(in.Volatile, "big.txt: omitted (input limit)") {
		t.Errorf("truncated %v, volatile:\n%s", in.Truncated, in.Volatile)
	}
	d := Derive(Answer{Confidence: "high", Summary: "x"}, in)
	if !hasFlag(d.Details.Flags, FlagInputTruncated) {
		t.Errorf("flags %+v", d.Details.Flags)
	}
}

func TestBuildSkipReasons(t *testing.T) {
	r := poolRepo()
	r.submit("testdata/jobs.bin", "\x00\x01\x02")
	r.submit("vendor/x/x.go", "package x\n")
	r.submit("package-lock.json", "{}")
	big := r.entry("huge.go", "100644", nil)
	big.Size = 70 << 10
	r.sub = append(r.sub, big, r.entry("link", modeSymlink, []byte("pool.go")))
	in := mustBuild(t, poolMaterial(r))
	for path, reason := range map[string]string{"testdata/jobs.bin": "binary", "vendor/x/x.go": "vendored",
		"package-lock.json": "generated", "huge.go": "too_large", "link": SkipSymlink} {
		if f := fileStatus(in, path); f.Sent != SentSkipped || f.Reason != reason {
			t.Errorf("%s: %+v, want skipped %s", path, f, reason)
		}
	}
	if !in.Truncated {
		t.Error("a changed file refused as too_large must set input_truncated")
	}
	for _, id := range r.blobReads {
		if id == big.Object {
			t.Error("a too large file was downloaded")
		}
	}
}

func TestBuildInvisible(t *testing.T) {
	r := poolRepo()
	r.submit("note.go", "package pool\n\n// hi\u200b there\n")
	in := mustBuild(t, poolMaterial(r))
	if inv := in.Info.Invisible; len(inv) != 1 || inv[0].Path != "note.go" || inv[0].Rune != "U+200B" || inv[0].Count != 1 ||
		len(inv[0].Lines) != 1 || inv[0].Lines[0] != 3 {
		t.Fatalf("invisible %+v", in.Info.Invisible)
	}
	if strings.Contains(in.Volatile, "\u200b") || !strings.Contains(in.Volatile, "note.go: U+200B ×1 on line 3") {
		t.Errorf("volatile:\n%s", in.Volatile)
	}
	if d := Derive(Answer{Confidence: "high"}, in); !hasFlag(d.Details.Flags, FlagInvisibleRemoved) {
		t.Errorf("flags %+v", d.Details.Flags)
	}
}

func TestChoosePrevious(t *testing.T) {
	c := []PreviousReview{{Number: 1}, {Number: 3}, {Number: 4}}
	if p := ChoosePrevious(4, c); p == nil || p.Number != 3 {
		t.Errorf("got %+v, want 3", p)
	}
	if p := ChoosePrevious(1, c); p != nil {
		t.Errorf("got %+v, want none", p)
	}
}

func TestDiff(t *testing.T) {
	old := lines(20, "line %d")
	new := strings.Replace(old, "line 10\n", "line ten\nline ten and a half\n", 1)
	d := Diff("a.txt", "v1.0.0", "submission/1", old, new, MaxDiffLines)
	want := "--- v1.0.0/a.txt\n+++ submission/1/a.txt\n@@ -7,7 +7,8 @@\n line 7\n line 8\n line 9\n-line 10\n+line ten\n+line ten and a half\n line 11\n line 12\n line 13\n"
	if d.Text != want || d.Added != 2 || d.Removed != 1 {
		t.Fatalf("got +%d -%d:\n%s\nwant:\n%s", d.Added, d.Removed, d.Text, want)
	}
	if e := Diff("a.txt", "v", "s", old, old, MaxDiffLines); e.Text != "" {
		t.Errorf("equal files: %q", e.Text)
	}
	added := Diff("n.txt", "v", "s", "", "a\nb\n", MaxDiffLines)
	if !strings.Contains(added.Text, "@@ -0,0 +1,2 @@\n+a\n+b\n") {
		t.Errorf("new file:\n%s", added.Text)
	}
}

func TestDiffCap(t *testing.T) {
	a := lines(2500, "old %d")
	b := lines(2500, "new %d")
	d := Diff("x", "v", "s", a, b, MaxDiffLines)
	if !d.TooManyChanges || JoinDiffs([]FileDiff{d}) != DiffOmitted {
		t.Fatalf("cap not applied: %+v", d.TooManyChanges)
	}
	small := Diff("y", "v", "s", "a\n", "b\n", MaxDiffLines)
	if JoinDiffs([]FileDiff{small}) != small.Text {
		t.Error("small diff replaced")
	}
}

func TestSchemaEnum(t *testing.T) {
	var s struct {
		Properties struct {
			Objectives struct {
				Items struct {
					Properties struct {
						ID struct {
							Enum []string `json:"enum"`
						} `json:"id"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"objectives"`
		} `json:"properties"`
	}
	raw := Schema(poolObjectives)
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if got := s.Properties.Objectives.Items.Properties.ID.Enum; strings.Join(got, ",") != "bounded-concurrency,all-results,clean-cancellation" {
		t.Errorf("enum %v", got)
	}
	if strings.Contains(string(raw), "maxLength") || strings.Contains(string(raw), "maxItems") {
		t.Error("schema carries length keywords")
	}
}

func hasFlag(fs []Flag, kind string) bool {
	for _, f := range fs {
		if f.Kind == kind {
			return true
		}
	}
	return false
}
