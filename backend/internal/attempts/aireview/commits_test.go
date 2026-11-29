package aireview

import (
	"strings"
	"testing"
	"time"
)

// zeroRepo is submission/1 of bob's attempt at katalog/go-dejava-zero-values v1.1.0 (the worked
// example of questionnaires-in-git): two answer files added, zero/zero.go modified.
func zeroMaterial() Material {
	r := newRepo()
	r.both("katalog.yaml", "formatVersion: 2\n")
	r.both("quizzes/prediction.yaml", "title: Before you change anything\n")
	r.version("zero/zero.go", "package zero\n\nfunc Count(m map[string]int, k string) { m[k]++ }\n")
	r.submit("zero/zero.go", "package zero\n\nfunc Count(m map[string]int, k string) {\n\tif m == nil {\n\t\treturn\n\t}\n\tm[k]++\n}\n")
	r.submit("answers/prediction.yaml", lines(30, "line %d of the prediction answers"))
	r.submit("answers/reflection.yaml", "quiz: reflection\n")
	at := func(h, m int) time.Time { return time.Date(2026, 11, 29, h, m, 0, 0, time.UTC) }
	return Material{Kata: "katalog/go-dejava-zero-values", KataTitle: "Zero values for Java developers", Version: "v1.1.0",
		AttemptName: "go-dejava-zero-values-1", SubmissionNumber: 1,
		VersionCommit: strings.Repeat("a", 40), SubmissionCommit: strings.Repeat("c", 40),
		Objectives: []Objective{{ID: "predict", Title: "Predict before you fix", Checks: []string{
			"`answers/prediction.yaml` answers every required question and was committed before the first commit that changes `zero/zero.go`."}}},
		SpecialFiles:   []string{"katalog.yaml"},
		VersionEntries: r.ver, SubmissionEntries: r.sub, Blob: r.blob, MaxTokens: 60000,
		Commits: []Commit{
			{Short: "a7d01b3", Time: at(10, 31), Subject: "Add quiz answer files", Paths: []string{"answers/prediction.yaml", "answers/reflection.yaml"}},
			{Short: "3e1f0a2", Time: at(10, 42), Subject: "Answer quiz prediction", Paths: []string{"answers/prediction.yaml"}},
			{Short: "c44e24d", Time: at(10, 55), Subject: "Handle nil maps in Count", Paths: []string{"zero/zero.go"}},
		},
		CommitsTotal: 3}
}

// TestBuildAnswerFileAndCommits: the answer files are changed files sent in full, and the commit
// list follows the diff, oldest first, with times, subjects and paths.
func TestBuildAnswerFileAndCommits(t *testing.T) {
	in := mustBuild(t, zeroMaterial())
	for _, p := range []string{"answers/prediction.yaml", "answers/reflection.yaml", "zero/zero.go"} {
		if in.Full[p] == 0 {
			t.Errorf("%s not sent in full: %v", p, in.Full)
		}
	}
	if !in.Info.Parts.Commits {
		t.Errorf("parts %+v", in.Info.Parts)
	}
	v := in.Volatile
	order := []string{`<untrusted path="diff"`, `<untrusted path="commits"`,
		"a7d01b3 2026-11-29T10:31:00Z Add quiz answer files  [answers/prediction.yaml, answers/reflection.yaml]\n",
		"3e1f0a2 2026-11-29T10:42:00Z Answer quiz prediction  [answers/prediction.yaml]\n",
		"c44e24d 2026-11-29T10:55:00Z Handle nil maps in Count  [zero/zero.go]\n"}
	last := -1
	for _, s := range order {
		i := strings.Index(v, s)
		if i < 0 || i < last {
			t.Fatalf("%q missing or out of order in volatile:\n%s", s, v)
		}
		last = i
	}
	if !strings.Contains(v, "## Commits from v1.1.0 to submission 1 (oldest first; subject lines only; times and subjects are the learner's)") {
		t.Errorf("heading missing:\n%s", v)
	}
	// Evidence in the answer file passes the evidence rule.
	if ok, why := in.evidenceValid(AnswerEvidence{Path: "answers/prediction.yaml", Lines: "14-27"}); !ok {
		t.Errorf("evidence refused: %s", why)
	}
	// More commits than listed: the note names the count.
	m := zeroMaterial()
	m.CommitsTotal = 140
	if v := mustBuild(t, m).Volatile; !strings.Contains(v, "(the newest 3 of 140 commits; 137 older ones are not listed)") {
		t.Errorf("count note missing:\n%s", v)
	}
}
