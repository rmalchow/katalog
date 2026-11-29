package attempts

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func at(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }

func rev(sub uuid.UUID, k ReviewerKind, v Verdict, met, min int) Review {
	return Review{Model: db.Model{ID: uuid.Must(uuid.NewV7()), CreatedAt: at(min)},
		SubmissionID: sub, ReviewerKind: k, Verdict: v, ObjectivesMet: met}
}

func TestDerive(t *testing.T) {
	t.Parallel()
	s1 := Submission{Model: db.Model{ID: uuid.New()}, Number: 1}
	s2 := Submission{Model: db.Model{ID: uuid.New()}, Number: 2}
	both := []Submission{s2, s1} // any order
	idLo := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	idHi := uuid.MustParse("00000000-0000-7000-8000-000000000002")
	tieLo, tieHi := rev(s1.ID, ReviewerAI, VerdictNeedsWork, 1, 5), rev(s1.ID, ReviewerAI, VerdictPassed, 3, 5)
	tieLo.ID, tieHi.ID = idLo, idHi

	aiNW := rev(s1.ID, ReviewerAI, VerdictNeedsWork, 2, 1)
	aiP2 := rev(s2.ID, ReviewerAI, VerdictPassed, 3, 3)
	for _, c := range []struct {
		name    string
		subs    []Submission
		reviews []Review
		status  Status
		met     int
		passed  *time.Time
	}{
		{"none", nil, nil, StatusInProgress, 0, nil},
		{"unreviewed", []Submission{s1}, nil, StatusSubmitted, 0, nil},
		{"ai needs_work", []Submission{s1}, []Review{aiNW}, StatusNeedsCorrections, 2, nil},
		{"second unreviewed", both, []Review{aiNW}, StatusSubmitted, 2, nil},
		{"ai passed", both, []Review{aiNW, aiP2}, StatusPassed, 3, &aiP2.CreatedAt},
		{"human beats ai passed", both, []Review{aiNW, aiP2, rev(s2.ID, ReviewerHuman, VerdictNeedsWork, 1, 4)}, StatusNeedsCorrections, 1, nil},
		{"ai after human", []Submission{s1}, []Review{rev(s1.ID, ReviewerHuman, VerdictNeedsWork, 1, 1), rev(s1.ID, ReviewerAI, VerdictPassed, 3, 2)}, StatusNeedsCorrections, 1, nil},
		{"passed then later needs_work", both, []Review{rev(s1.ID, ReviewerAI, VerdictPassed, 3, 1), rev(s2.ID, ReviewerAI, VerdictNeedsWork, 2, 2)}, StatusPassed, 2, ptr(at(1))},
		{"tie by id", []Submission{s1}, []Review{tieLo, tieHi}, StatusPassed, 3, &tieHi.CreatedAt},
		{"newer wins", []Submission{s1}, []Review{rev(s1.ID, ReviewerAI, VerdictPassed, 3, 1), rev(s1.ID, ReviewerAI, VerdictNeedsWork, 1, 2)}, StatusNeedsCorrections, 1, nil},
	} {
		m := map[uuid.UUID][]Review{}
		for _, r := range c.reviews {
			m[r.SubmissionID] = append(m[r.SubmissionID], r)
		}
		st, met, p, _ := derive(c.subs, m)
		if st != c.status || met != c.met || (p == nil) != (c.passed == nil) || (p != nil && !p.Equal(*c.passed)) {
			t.Errorf("%s: got %s %d %v, want %s %d %v", c.name, st, met, p, c.status, c.met, c.passed)
		}
	}
	if deciding(nil) != nil {
		t.Error("deciding(nil) != nil")
	}
}

func ptr(t time.Time) *time.Time { return &t }

// TestRanking is the table of platform-reviews design.md Decision 14: human > server_ai > ai.
func TestRanking(t *testing.T) {
	t.Parallel()
	s1 := Submission{Model: db.Model{ID: uuid.New()}, Number: 1}
	for _, c := range []struct {
		name    string
		reviews []Review
		want    ReviewerKind
		status  Status
	}{
		{"ai passed", []Review{rev(s1.ID, ReviewerAI, VerdictPassed, 3, 1)}, ReviewerAI, StatusPassed},
		{"server_ai needs_work then ai passed", []Review{rev(s1.ID, ReviewerServerAI, VerdictNeedsWork, 1, 1),
			rev(s1.ID, ReviewerAI, VerdictPassed, 3, 2)}, ReviewerServerAI, StatusNeedsCorrections},
		{"ai passed then server_ai needs_work", []Review{rev(s1.ID, ReviewerAI, VerdictPassed, 3, 1),
			rev(s1.ID, ReviewerServerAI, VerdictNeedsWork, 1, 2)}, ReviewerServerAI, StatusNeedsCorrections},
		{"server_ai passed then human needs_work", []Review{rev(s1.ID, ReviewerServerAI, VerdictPassed, 3, 1),
			rev(s1.ID, ReviewerHuman, VerdictNeedsWork, 2, 2)}, ReviewerHuman, StatusNeedsCorrections},
		{"platform pass", []Review{rev(s1.ID, ReviewerServerAI, VerdictPassed, 3, 1)}, ReviewerServerAI, StatusPassed},
	} {
		if d := deciding(c.reviews); d == nil || d.ReviewerKind != c.want {
			t.Errorf("%s: deciding %v, want %s", c.name, d, c.want)
		}
		st, _, _, _ := derive([]Submission{s1}, map[uuid.UUID][]Review{s1.ID: c.reviews})
		if st != c.status {
			t.Errorf("%s: status %s, want %s", c.name, st, c.status)
		}
	}
}

// TestPassedTrust: the trust of the highest-ranked passing deciding review; passed_at the earliest.
func TestPassedTrust(t *testing.T) {
	t.Parallel()
	s1 := Submission{Model: db.Model{ID: uuid.New()}, Number: 1}
	s2 := Submission{Model: db.Model{ID: uuid.New()}, Number: 2}
	both := []Submission{s1, s2}
	for _, c := range []struct {
		name    string
		reviews []Review
		trust   *string
		passed  *time.Time
	}{
		{"not passed", []Review{rev(s1.ID, ReviewerAI, VerdictNeedsWork, 1, 1)}, nil, nil},
		{"self-reported", []Review{rev(s1.ID, ReviewerAI, VerdictPassed, 3, 1)}, strp("self_reported"), ptr(at(1))},
		{"platform after self-report", []Review{rev(s1.ID, ReviewerAI, VerdictPassed, 3, 1),
			rev(s2.ID, ReviewerServerAI, VerdictPassed, 3, 2)}, strp("trusted"), ptr(at(1))},
		{"human pass", []Review{rev(s1.ID, ReviewerServerAI, VerdictPassed, 3, 1),
			rev(s2.ID, ReviewerHuman, VerdictPassed, 3, 2)}, strp("reviewer"), ptr(at(1))},
		{"overridden self-report does not count", []Review{rev(s1.ID, ReviewerAI, VerdictPassed, 3, 1),
			rev(s1.ID, ReviewerServerAI, VerdictNeedsWork, 1, 2), rev(s2.ID, ReviewerAI, VerdictPassed, 3, 3)},
			strp("self_reported"), ptr(at(3))},
	} {
		m := map[uuid.UUID][]Review{}
		for _, r := range c.reviews {
			m[r.SubmissionID] = append(m[r.SubmissionID], r)
		}
		_, _, p, trust := derive(both, m)
		if (trust == nil) != (c.trust == nil) || (trust != nil && *trust != *c.trust) {
			t.Errorf("%s: trust %v, want %v", c.name, trust, c.trust)
		}
		if (p == nil) != (c.passed == nil) || (p != nil && !p.Equal(*c.passed)) {
			t.Errorf("%s: passedAt %v, want %v", c.name, p, c.passed)
		}
	}
}

func strp(s string) *string { return &s }
