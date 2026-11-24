package search

import (
	"math"
	"testing"

	"github.com/google/uuid"
)

func ids(n int) []uuid.UUID { // ascending ids: higher index = "newer"
	out := make([]uuid.UUID, n)
	for i := range out {
		out[i] = uuid.UUID{15: byte(i + 1)}
	}
	return out
}

func TestFuseWorkedExample(t *testing.T) {
	k := ids(5)
	pyth, gen, pool, rust, asyncio := k[0], k[1], k[2], k[3], k[4]
	ft := []uuid.UUID{pyth, gen, pool, rust}
	sem := []uuid.UUID{asyncio, pyth, pool, rust, gen}
	got := fuse(ft, sem, 50)
	want := []struct {
		id     uuid.UUID
		score  float64
		by     string
		ft, sm int
	}{
		{pyth, 0.032522, "both", 1, 2},
		{pool, 0.031746, "both", 3, 3},
		{gen, 0.031514, "both", 2, 5},
		{rust, 0.031250, "both", 4, 4},
		{asyncio, 0.016393, "semantic", 0, 1},
	}
	if len(got) != len(want) {
		t.Fatalf("len %d", len(got))
	}
	for i, w := range want {
		g := got[i]
		if g.ID != w.id || math.Round(g.Score*1e6)/1e6 != w.score || g.matchedBy() != w.by || g.FulltextRank != w.ft || g.SemanticRank != w.sm {
			t.Errorf("%d: got %+v (%s), want %+v", i, g, g.matchedBy(), w)
		}
	}
}

func TestFuseEdges(t *testing.T) {
	k := ids(3)
	one := fuse(k, nil, 50)
	for i, r := range one {
		if r.ID != k[i] || r.matchedBy() != "fulltext" || r.SemanticRank != 0 {
			t.Errorf("one list %d: %+v", i, r)
		}
	}
	if r := fuse(nil, nil, 5); r == nil || len(r) != 0 {
		t.Errorf("empty: %#v", r)
	}
	// equal scores (rank 1 in one list each): the larger id first
	if r := fuse([]uuid.UUID{k[0]}, []uuid.UUID{k[2]}, 5); r[0].ID != k[2] {
		t.Errorf("tie: %+v", r)
	}
	if r := fuse(k, nil, 2); len(r) != 2 || r[1].ID != k[1] {
		t.Errorf("limit: %+v", r)
	}
}
