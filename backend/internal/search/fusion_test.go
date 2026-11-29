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
	t.Parallel()
	k := ids(5)
	pyth, gen, pool, rust, asyncio := k[0], k[1], k[2], k[3], k[4]
	ft := []uuid.UUID{pyth, gen, pool, rust}
	sem := []uuid.UUID{asyncio, pyth, pool, rust, gen}
	got := fuse(positions(ft), positions(sem))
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
	t.Parallel()
	k := ids(3)
	one := fuse(positions(k), nil)
	for i, r := range one {
		if r.ID != k[i] || r.matchedBy() != "fulltext" || r.SemanticRank != 0 {
			t.Errorf("one list %d: %+v", i, r)
		}
	}
	if r := fuse(nil, nil); r == nil || len(r) != 0 {
		t.Errorf("empty: %#v", r)
	}
	// equal scores (rank 1 in one list each): the larger id first
	if r := fuse([]hit{{k[0], 1}}, []hit{{k[2], 1}}); r[0].ID != k[2] {
		t.Errorf("tie: %+v", r)
	}
}

func TestFuseRanksWithGaps(t *testing.T) {
	t.Parallel()
	k := ids(3)
	// Full text: top 1 fetched, plus a semantic candidate's exact rank 40.
	got := fuse([]hit{{k[0], 1}, {k[1], 40}}, []hit{{k[2], 1}, {k[1], 2}})
	want := []struct {
		id     uuid.UUID
		ft, sm int
		score  float64
	}{
		{k[1], 40, 2, 1.0/100 + 1.0/62},
		{k[2], 0, 1, 1.0 / 61},
		{k[0], 1, 0, 1.0 / 61},
	}
	for i, w := range want {
		if g := got[i]; g.ID != w.id || g.FulltextRank != w.ft || g.SemanticRank != w.sm || math.Abs(g.Score-w.score) > 1e-12 {
			t.Errorf("%d: got %+v, want %+v", i, g, w)
		}
	}
}

// Design Decision 4's worked example: full-text top n plus the semantic ids' exact ranks, fused and
// sliced per page, gives the same sequence as one unpaged fusion.
func TestFusePagesAreSlices(t *testing.T) {
	t.Parallel()
	k := ids(5) // insertion order of the worked example: higher = newer
	pyth, pool, gen, rust, asyncio := k[0], k[1], k[2], k[3], k[4]
	ftAll := []hit{{pool, 1}, {asyncio, 2}, {rust, 3}}
	sem := positions([]uuid.UUID{asyncio, pool, rust, pyth, gen})
	whole := fuse(ftAll, sem)
	wantIDs := []uuid.UUID{asyncio, pool, rust, pyth, gen}
	for i, id := range wantIDs {
		if whole[i].ID != id {
			t.Fatalf("unpaged %d: got %v want %v", i, whole[i].ID, id)
		}
	}
	semIDs := map[uuid.UUID]bool{}
	for _, h := range sem {
		semIDs[h.ID] = true
	}
	const limit = 2
	var paged []uuid.UUID
	for offset := 0; offset < 6; offset += limit {
		n := offset + limit
		var window []hit // what the full-text query returns for this page
		for _, h := range ftAll {
			if h.Rank <= n || semIDs[h.ID] {
				window = append(window, h)
			}
		}
		f := fuse(window, sem)
		for _, r := range f[min(offset, len(f)):min(n, len(f))] {
			paged = append(paged, r.ID)
		}
	}
	if len(paged) != len(wantIDs) {
		t.Fatalf("paged %v", paged)
	}
	for i := range paged {
		if paged[i] != wantIDs[i] {
			t.Errorf("page position %d: got %v want %v", i, paged[i], wantIDs[i])
		}
	}
}
