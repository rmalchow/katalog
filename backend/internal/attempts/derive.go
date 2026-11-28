package attempts

import (
	"bytes"
	"sort"
	"time"

	"github.com/google/uuid"
)

// deciding picks the review that counts: highest rank, then newest, then greatest id.
func deciding(reviews []Review) *Review {
	var best *Review
	for i := range reviews {
		r := &reviews[i]
		switch {
		case best == nil,
			r.ReviewerKind.rank() > best.ReviewerKind.rank():
		case r.ReviewerKind.rank() < best.ReviewerKind.rank():
			continue
		case r.CreatedAt.After(best.CreatedAt):
		case r.CreatedAt.Before(best.CreatedAt):
			continue
		case bytes.Compare(r.ID[:], best.ID[:]) <= 0:
			continue
		}
		best = r
	}
	return best
}

// derive computes status, objectives met, passed_at and passed_trust of an attempt from its
// submissions and the reviews per submission id. passed_at is the earliest pass; passed_trust the
// trust of the highest-ranked passing deciding review (platform-reviews design.md Decision 14).
func derive(subs []Submission, reviews map[uuid.UUID][]Review) (Status, int, *time.Time, *string) {
	if len(subs) == 0 {
		return StatusInProgress, 0, nil, nil
	}
	subs = append([]Submission(nil), subs...)
	sort.Slice(subs, func(i, j int) bool { return subs[i].Number < subs[j].Number })
	var passedAt *time.Time
	met := 0
	var latest *Review // deciding review of the latest submission
	var bestPass *Review
	for _, s := range subs {
		d := deciding(reviews[s.ID])
		latest = d
		if d == nil {
			continue
		}
		met = d.ObjectivesMet
		if d.Verdict == VerdictPassed && (passedAt == nil || d.CreatedAt.Before(*passedAt)) {
			t := d.CreatedAt
			passedAt = &t
		}
		if d.Verdict == VerdictPassed && (bestPass == nil || d.ReviewerKind.rank() > bestPass.ReviewerKind.rank()) {
			bestPass = d
		}
	}
	// met above is taken from the highest-numbered submission with a deciding review.
	switch {
	case passedAt != nil:
		trust := bestPass.ReviewerKind.Trust()
		return StatusPassed, met, passedAt, &trust
	case latest != nil && latest.Verdict == VerdictNeedsWork:
		return StatusNeedsCorrections, met, nil, nil
	}
	return StatusSubmitted, met, nil, nil
}
