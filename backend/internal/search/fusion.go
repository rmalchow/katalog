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

// fuse merges two ranked id lists by RRF (k = 60), ties by id descending, at most limit entries.
// ponytail: fixed k and equal weights; per-list weights are the knob if semantic hits sink too far.
func fuse(fulltext, semantic []uuid.UUID, limit int) []ranked {
	by := map[uuid.UUID]*ranked{}
	add := func(ids []uuid.UUID, sem bool) {
		for i, id := range ids {
			r := by[id]
			if r == nil {
				r = &ranked{ID: id}
				by[id] = r
			}
			if sem {
				r.SemanticRank = i + 1
			} else {
				r.FulltextRank = i + 1
			}
			r.Score += 1 / float64(rrfK+i+1)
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
	if limit >= 0 && len(out) > limit {
		out = out[:limit]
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
