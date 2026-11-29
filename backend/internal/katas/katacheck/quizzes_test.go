package katacheck

import (
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

// TestBuildQuizzes: a version with the quiz prediction and a check naming answers/prediction.yaml
// gets the quiz with its moment and answer path, and the note on answer files and commits.
func TestBuildQuizzes(t *testing.T) {
	files := baseFiles()
	files["quizzes/prediction.yaml"] = "title: Before you change anything\nquestions: []\n"
	m := material(files, 60000)
	m.Manifest.Quizzes = []manifest.Quiz{{ID: "prediction", File: "quizzes/prediction.yaml", When: manifest.BeforeWork}}
	m.Manifest.Objectives[0].Checks = append(m.Manifest.Objectives[0].Checks,
		"`answers/prediction.yaml` answers every required question and was committed before the first commit that changes `pool.go`.")
	in, err := Build(m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(in.Stable, "## Quizzes\n") || !strings.Contains(in.Stable, "prediction: asked before_work, quiz file quizzes/prediction.yaml, answers in answers/prediction.yaml\n") ||
		!strings.Contains(in.Stable, QuizzesNote) {
		t.Fatalf("stable:\n%s", in.Stable)
	}
	if _, ok := in.Full["quizzes/prediction.yaml"]; !ok {
		t.Errorf("quiz file not sent: %v", in.Full)
	}
	// Without quizzes, no section.
	if in, _ := Build(material(baseFiles(), 60000)); strings.Contains(in.Stable, "## Quizzes") {
		t.Error("quizzes section without quizzes")
	}
}
