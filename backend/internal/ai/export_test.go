package ai

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

func TestReviewsOn(t *testing.T) {
	t.Parallel()
	on := Settings{Provider: "openai", ReviewMode: "on_request", Models: Models{Review: []string{"qwen3:4b"}}}
	cases := []struct {
		name string
		edit func(*Settings)
		want bool
	}{
		{"configured", func(*Settings) {}, true},
		{"on submit", func(s *Settings) { s.ReviewMode = "on_submit" }, true},
		{"provider off", func(s *Settings) { s.Provider = "off" }, false},
		{"mode off", func(s *Settings) { s.ReviewMode = "off" }, false},
		{"no review model", func(s *Settings) { s.Models.Review = nil }, false},
		{"anthropic", func(s *Settings) { s.Provider = "anthropic" }, true},
	}
	for _, tc := range cases {
		s := on
		s.Models.Review = append([]string(nil), on.Models.Review...)
		tc.edit(&s)
		if got := s.ReviewsOn(); got != tc.want {
			t.Errorf("%s: ReviewsOn = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCurrentAndDisplayName(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, nil)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	cur, err := s.Current(t.Context(), s.DB)
	if err != nil || cur.Provider != "off" || cur.ReviewsOn() {
		t.Fatalf("unconfigured: %+v, %v", cur, err)
	}
	configure(t, s, admin, "")
	cur, err = s.Current(t.Context(), s.DB)
	if err != nil || !cur.ReviewsOn() || !cur.Local() || cur.ProviderDisplayName() != "ollama:11434" {
		t.Fatalf("configured: %+v local=%v name=%q, %v", cur, cur.Local(), cur.ProviderDisplayName(), err)
	}
}

// TestJobCounts: CountUserJobs by state and window, CountSubjectJobs by state, LatestSubjectJob.
func TestJobCounts(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, _ := newSvc(t, config.AIEnv{}, nil)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	bob := createUser(t, s.DB, identity.RoleUser)
	configure(t, s, admin, "")
	subject := uuid.New()
	ctx := t.Context()

	add := func(state string, age time.Duration) Job {
		t.Helper()
		var j Job
		err := s.DB.Transaction(func(tx *gorm.DB) error {
			var err error
			j, err = s.Enqueue(ctx, tx, EnqueueInput{Kind: kindFail, SubjectType: "submission", SubjectID: &subject,
				UserID: &bob.ID})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Exec(`UPDATE ai_jobs SET state = ?, created_at = now() - make_interval(secs => ?) WHERE id = ?`,
			state, age.Seconds(), j.ID).Error; err != nil {
			t.Fatal(err)
		}
		return j
	}
	add("done", 30*time.Hour) // outside the window
	add("done", 2*time.Hour)
	add("failed", time.Hour)
	add("running", 30*time.Minute)
	newest := add("queued", time.Minute)

	since := time.Now().Add(-24 * time.Hour)
	if n, err := CountUserJobs(ctx, s.DB, kindFail, bob.ID, since, "queued", "running", "done"); err != nil || n != 3 {
		t.Errorf("daily count = %d, %v; want 3 (failed and old not counted)", n, err)
	}
	if n, err := CountUserJobs(ctx, s.DB, kindFail, bob.ID, since); err != nil || n != 4 {
		t.Errorf("all states in window = %d, %v; want 4", n, err)
	}
	if n, err := CountUserJobs(ctx, s.DB, kindWait, bob.ID, since); err != nil || n != 0 {
		t.Errorf("other kind = %d, %v", n, err)
	}
	if n, err := CountSubjectJobs(ctx, s.DB, kindFail, "submission", subject, "done"); err != nil || n != 2 {
		t.Errorf("subject done = %d, %v; want 2", n, err)
	}
	oldest, ok, err := OldestUserJob(ctx, s.DB, kindFail, bob.ID, since, "queued", "running", "done")
	if err != nil || !ok || time.Since(oldest) < 110*time.Minute || time.Since(oldest) > 130*time.Minute {
		t.Errorf("oldest counted = %v %v, %v; want about 2 h ago", oldest, ok, err)
	}
	j, ok, err := LatestSubjectJob(ctx, s.DB, kindFail, "submission", subject)
	if err != nil || !ok || j.ID != newest.ID || j.State != "queued" {
		t.Errorf("latest = %+v %v, %v", j, ok, err)
	}
	if _, ok, err := LatestSubjectJob(ctx, s.DB, kindFail, "submission", uuid.New()); err != nil || ok {
		t.Errorf("latest of an unknown subject: %v, %v", ok, err)
	}
}
