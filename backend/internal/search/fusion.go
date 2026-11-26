package search

import (
	"bytes"
	"sort"

	"github.com/google/uuid"
)

const rrfK = 60

// ranked is one fused result; a rank of 0 means the list did not contain the kata.
type ranked struct {
	ID                         uuid.UUID
	FulltextRank, SemanticRank int
	Score                      float64
}

// fuse merges two ranked lists by RRF (k = 60), ties by id descending. Ranks are taken as given
// (the full-text list has gaps: its top n plus the semantic candidates' exact ranks); the result is
// the complete order, which callers slice for a page.
// ponytail: fixed k and equal weights; per-list weights are the knob if semantic hits sink too far.
func fuse(fulltext, semantic []hit) []ranked {
	by := map[uuid.UUID]*ranked{}
	add := func(hits []hit, sem bool) {
		for _, h := range hits {
			r := by[h.ID]
			if r == nil {
				r = &ranked{ID: h.ID}
				by[h.ID] = r
			}
			if sem {
				r.SemanticRank = h.Rank
			} else {
				r.FulltextRank = h.Rank
			}
			r.Score += 1 / float64(rrfK+h.Rank)
		}
	}
	add(fulltext, false)
	add(semantic, true)
	out := make([]ranked, 0, len(by))
	for _, r := range by {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return bytes.Compare(out[i].ID[:], out[j].ID[:]) > 0
	})
	return out
}

// positions ranks ids by their order: the first is rank 1.
func positions(ids []uuid.UUID) []hit {
	out := make([]hit, len(ids))
	for i, id := range ids {
		out[i] = hit{id, i + 1}
	}
	return out
}

func (r ranked) matchedBy() string {
	switch {
	case r.FulltextRank > 0 && r.SemanticRank > 0:
		return "both"
	case r.FulltextRank > 0:
		return "fulltext"
	default:
		return "semantic"
	}
}
