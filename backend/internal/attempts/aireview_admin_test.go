package attempts

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
)

// The review side of the admin AI submissions list (kata-checks design.md Decision 22). Written for
// the no-testing run: compiled by go vet, not run.
func TestAdminReviewItems(t *testing.T) {
	rf := newReviewFixture(t, "on_request")
	rf.fake.Push(provider.Answer(modelAnswer(map[string]any{"kind": "possible_prompt_injection", "path": "pool.go",
		"lines": "3", "note": "An instruction to the reviewer."})))
	rf.request(t, rf.sub, http.StatusAccepted)

	items, total, err := rf.s.AdminReviewItems(t.Context(), katas.ReviewFilter{Statuses: []string{"pending"}, Limit: 10})
	if err != nil || total != 1 || len(items) != 1 || items[0].Status != "pending" || items[0].Kind != KindReview {
		t.Fatalf("%v %d %+v", err, total, items)
	}
	rf.runOnce(t)
	items, _, err = rf.s.AdminReviewItems(t.Context(), katas.ReviewFilter{Flagged: true, Limit: 10})
	if err != nil || len(items) != 1 || !items[0].Flagged || items[0].Subject.Submission == nil ||
		items[0].Subject.Learner == nil || *items[0].Subject.Learner != rf.bob.Handle {
		t.Fatalf("%v %+v", err, items)
	}
	if c, ok := items[0].Counts.(map[string]int); !ok || c["total"] != 3 {
		t.Fatalf("%+v", items[0].Counts)
	}
	it, rev, err := rf.s.AdminReviewItem(t.Context(), items[0].ID)
	if err != nil || it == nil || rev == nil {
		t.Fatal(err, it, rev)
	}
	if it, _, err := rf.s.AdminReviewItem(t.Context(), uuid.New()); err != nil || it != nil {
		t.Fatal(err, it)
	}
	if items, total, _ := rf.s.AdminReviewItems(t.Context(), katas.ReviewFilter{Q: "nobody-matches", Limit: 10}); total != 0 || len(items) != 0 {
		t.Fatal(items)
	}
}
