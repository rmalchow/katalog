package search

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var wordRun = regexp.MustCompile(`[\p{L}\p{N}]+`)

// anyWordQuery turns free text into a to_tsquery string matching any of its words: runs of letters
// and digits, at most 32, joined with " | ". Nothing else reaches the parser, so it can neither be
// injected into nor fail. Empty when q has no letters or digits.
func anyWordQuery(q string) string {
	return strings.Join(wordRun.FindAllString(q, 32), " | ")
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

// fullText returns up to n published katas matching any word of query and f, best ts_rank first.
func fullText(ctx context.Context, gdb *gorm.DB, f filter, query string, n int) ([]uuid.UUID, error) {
	tsq := anyWordQuery(query)
	ids := []uuid.UUID{}
	if tsq == "" || f.NoMatch {
		return ids, nil
	}
	where, args := filterSQL(f)
	err := gdb.WithContext(ctx).Raw(`SELECT k.id`+fromPublished+`, to_tsquery('english', ?) query
		WHERE v.search_tsv @@ query AND `+where+`
		ORDER BY ts_rank(v.search_tsv, query) DESC, k.id DESC LIMIT ?`,
		append(append([]any{tsq}, args...), n)...).Scan(&ids).Error
	return ids, err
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

// byFilters returns up to n published katas matching f, newest kata first (the catalogue's order).
func byFilters(ctx context.Context, gdb *gorm.DB, f filter, n int) ([]uuid.UUID, error) {
	ids := []uuid.UUID{}
	if f.NoMatch {
		return ids, nil
	}
	where, args := filterSQL(f)
	err := gdb.WithContext(ctx).Raw(`SELECT k.id`+fromPublished+` WHERE `+where+` ORDER BY k.id DESC LIMIT ?`,
		append(args, n)...).Scan(&ids).Error
	return ids, err
}
