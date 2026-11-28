package search

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/listing"
)

// anyWordQuery turns free text into a to_tsquery string matching any of its words: runs of letters
// and digits, at most 32, joined with " | ". Nothing else reaches the parser, so it can neither be
// injected into nor fail. Empty when q has no letters or digits.
func anyWordQuery(q string) string {
	return strings.Join(listing.Words(q), " | ")
}

// fromPublished joins a kata to its latest version and repository; only published katas have one.
const fromPublished = ` FROM katas k
	JOIN kata_versions v ON v.id = k.latest_version_id
	JOIN repositories r ON r.id = k.id`

// filterSQL is the WHERE clause (without the keyword) for f over fromPublished. f.NoMatch is the
// callers' business: they return early.
func filterSQL(f filter) (where string, args []any) {
	conds := []string{"k.latest_version_id IS NOT NULL", "r.visibility = 'signed_in'"}
	add := func(cond string, a any) { conds = append(conds, cond); args = append(args, a) }
	for _, kv := range [][2]string{{"languages", f.Language}, {"tools", f.Tool}, {"topics", f.Topic}} {
		if kv[1] != "" {
			add("v.manifest->'"+kv[0]+"' @> to_jsonb(?::text)", kv[1])
		}
	}
	if f.Difficulty != "" {
		add("v.manifest->>'difficulty' = ?", f.Difficulty)
	}
	if f.MaxMinutes > 0 {
		add("(v.manifest->>'estimatedMinutes')::int <= ?", f.MaxMinutes)
	}
	if f.Platform {
		conds = append(conds, "r.owner_id IS NULL")
	} else if f.OwnerID != nil {
		add("r.owner_id = ?", *f.OwnerID)
	}
	// gorm expands a slice bound to ? into a list, so IN / NOT IN rather than ANY(?); an empty list
	// would render NOT IN (NULL), which matches nothing, hence the length check.
	if len(f.Exclude) > 0 {
		add("k.id NOT IN ?", f.Exclude)
	}
	return strings.Join(conds, " AND "), args
}

// hit is a kata's 1-based position in one candidate list.
type hit struct {
	ID   uuid.UUID
	Rank int
}

// fullText ranks every published kata matching any word of query and f (ts_rank DESC, k.id DESC)
// and returns those ranked 1..n plus every one of also (the semantic candidates) that matches, with
// its exact rank, and the number of matches (design Decision 4). n >= 1, so rank 1 is always in the
// window: no row means no match, and matches is never lost to an empty window.
func fullText(ctx context.Context, gdb *gorm.DB, f filter, query string, n int, also []uuid.UUID) ([]hit, int, error) {
	tsq := anyWordQuery(query)
	hits := []hit{}
	if tsq == "" || f.NoMatch {
		return hits, 0, nil
	}
	where, args := filterSQL(f)
	keep, keepArgs := "rank <= ?", []any{n}
	if len(also) > 0 {
		keep, keepArgs = "rank <= ? OR id IN ?", []any{n, also}
	}
	var rows []struct {
		ID      uuid.UUID
		Rank    int
		Matches int
	}
	err := gdb.WithContext(ctx).Raw(`WITH m AS (
		SELECT k.id, row_number() OVER (ORDER BY ts_rank(v.search_tsv, query) DESC, k.id DESC) AS rank,
			count(*) OVER () AS matches`+fromPublished+`, to_tsquery('english', ?) query
		WHERE v.search_tsv @@ query AND `+where+`)
		SELECT id, rank, matches FROM m WHERE `+keep+` ORDER BY rank`,
		append(append([]any{tsq}, args...), keepArgs...)...).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return hits, 0, err
	}
	for _, r := range rows {
		hits = append(hits, hit{r.ID, r.Rank})
	}
	return hits, rows[0].Matches, nil
}

// recheck reports which of ids are published katas still matching f (absent = no).
func recheck(ctx context.Context, gdb *gorm.DB, f filter, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	ok := map[uuid.UUID]bool{}
	if len(ids) == 0 || f.NoMatch {
		return ok, nil
	}
	where, args := filterSQL(f)
	var found []uuid.UUID
	if err := gdb.WithContext(ctx).Raw(`SELECT k.id`+fromPublished+` WHERE k.id IN ? AND `+where,
		append([]any{ids}, args...)...).Scan(&found).Error; err != nil {
		return nil, err
	}
	for _, id := range found {
		ok[id] = true
	}
	return ok, nil
}

// byFilters returns the published katas matching f in the given sort order, limit of them from
// offset, and how many match in all.
func byFilters(ctx context.Context, gdb *gorm.DB, f filter, sort string, offset, limit int) ([]uuid.UUID, int, error) {
	ids := []uuid.UUID{}
	if f.NoMatch {
		return ids, 0, nil
	}
	where, args := filterSQL(f)
	var total int
	// A separate count: a count(*) OVER () would come back with no row once offset >= total.
	if err := gdb.WithContext(ctx).Raw(`SELECT count(*)`+fromPublished+` WHERE `+where, args...).
		Scan(&total).Error; err != nil {
		return nil, 0, err
	}
	if total <= offset {
		return ids, total, nil
	}
	o, ok := listing.BrowseOrder[sort]
	if !ok {
		o = listing.BrowseOrder["newest"]
	}
	err := gdb.WithContext(ctx).Raw(`SELECT k.id`+fromPublished+o[0]+` WHERE `+where+` ORDER BY `+o[1]+` LIMIT ? OFFSET ?`,
		append(args, limit, offset)...).Scan(&ids).Error
	return ids, total, err
}

// prefixFullText returns up to limit published katas matching any word of q, the last word also as
// the start of a word (`worker | chan:*`), by ts_rank then newest. Same candidates as fullText.
func prefixFullText(ctx context.Context, gdb *gorm.DB, q string, limit int) ([]uuid.UUID, error) {
	ids := []uuid.UUID{}
	tsq := anyWordQuery(q)
	if tsq == "" {
		return ids, nil
	}
	where, args := filterSQL(filter{})
	err := gdb.WithContext(ctx).Raw(`SELECT k.id`+fromPublished+`, to_tsquery('english', ?) query
		WHERE v.search_tsv @@ query AND `+where+`
		ORDER BY ts_rank(v.search_tsv, query) DESC, k.id DESC LIMIT ?`,
		append(append([]any{tsq + ":*"}, args...), limit)...).Scan(&ids).Error
	return ids, err
}
