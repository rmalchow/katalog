// Package listing holds the pieces the kata search, the kata listing and the attempt listing share:
// the word splitter, the word filter, the browse orders and the facet value SQL. It imports nothing
// of this module, so every list package can use it.
package listing

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var wordRun = regexp.MustCompile(`[\p{L}\p{N}]+`)

// Words returns the runs of letters and digits in q, at most 32.
func Words(q string) []string { return wordRun.FindAllString(q, 32) }

// WordFilter turns q into one ` AND (<name> ILIKE ? OR title ILIKE ? OR summary ILIKE ?)` per word,
// title and summary read from v.manifest; empty when q has no word. Words hold only letters and
// digits, so neither % nor _ needs escaping. An error when q is longer than 500 characters.
// ponytail: ILIKE '%word%' scans; fine for per-user lists of tens of rows, a trigram index otherwise.
func WordFilter(q, nameCol string) (string, []any, error) {
	if utf8.RuneCountInString(q) > 500 {
		return "", nil, fmt.Errorf("q must be at most 500 characters")
	}
	var sql strings.Builder
	var args []any
	for _, w := range Words(q) {
		fmt.Fprintf(&sql, " AND (%s ILIKE ? OR v.manifest->>'title' ILIKE ? OR v.manifest->>'summary' ILIKE ?)", nameCol)
		p := "%" + w + "%"
		args = append(args, p, p, p)
	}
	return sql.String(), args, nil
}

// BrowseOrder is the ORDER BY (and any join it needs) of each kata sort over k (katas), v (latest
// version, may be NULL for a draft) and r (repository); every order ends with k.id DESC, newest
// first, so ties are deterministic. A draft (v.id NULL) orders by its name, with no learners and no
// stars (its writers may have starred it).
// ponytail: popular aggregates attempts per request; a stored counter is the upgrade at scale.
var BrowseOrder = map[string][2]string{
	"newest": {"", "k.id DESC"},
	"title":  {"", "lower(coalesce(nullif(v.manifest->>'title', ''), r.name)), k.id DESC"},
	"popular": {` LEFT JOIN (
		SELECT a.kata_id, count(DISTINCT ar.owner_id) AS learners
		FROM attempts a JOIN repositories ar ON ar.id = a.id
		WHERE a.created_at > now() - interval '90 days'
		GROUP BY a.kata_id) p ON p.kata_id = k.id`, "coalesce(p.learners, 0) DESC, k.id DESC"},
	"stars": {"", "(CASE WHEN v.id IS NULL THEN 0 ELSE k.star_count END) DESC, k.id DESC"},
}

// FacetValueSet is the per-field SQL producing the values of one manifest v.manifest; owner values
// read u.handle (NULL for platform katas). The CASE guard keeps a manifest storing `"tools": null`
// (or no manifest at all) from failing jsonb_array_elements_text.
func FacetValueSet(field string) string {
	arr := func(key string) string {
		return fmt.Sprintf(`SELECT jsonb_array_elements_text(CASE jsonb_typeof(v.manifest->'%[1]s') WHEN 'array' THEN v.manifest->'%[1]s' ELSE '[]'::jsonb END)`, key)
	}
	switch field {
	case "language":
		return arr("languages")
	case "tool":
		return arr("tools")
	case "topic":
		return arr("topics")
	case "difficulty":
		return `SELECT v.manifest->>'difficulty'`
	}
	return `SELECT coalesce(u.handle, 'katalog')` // owner
}

// Facet is a validated facet request: which field, the term to match and how many values.
type Facet struct {
	Field, Term string
	Limit       int
}

// ParseFacet reads field (language, tool, topic, difficulty or owner), term (at most 100
// characters, trimmed) and limit (1 to 50, default 10).
func ParseFacet(v url.Values) (Facet, error) {
	f := Facet{Field: v.Get("field"), Term: strings.TrimSpace(v.Get("term")), Limit: 10}
	switch f.Field {
	case "language", "tool", "topic", "difficulty", "owner":
	default:
		return f, fmt.Errorf("field must be language, tool, topic, difficulty or owner")
	}
	if utf8.RuneCountInString(f.Term) > 100 {
		return f, fmt.Errorf("term must be at most 100 characters")
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 50 {
			return f, fmt.Errorf("limit must be an integer from 1 to 50")
		}
		f.Limit = n
	}
	return f, nil
}

// SQL is the facet query over from (FROM … JOINs, binding v and, for owner, u) and where: the values
// of f.Field containing f.Term, those starting with it first, then by count, then alphabetically.
// Its arguments are the where arguments followed by Args().
func (f Facet) SQL(from, where string) string {
	return `SELECT f.value, count(*) AS count ` + from + `
		CROSS JOIN LATERAL (` + FacetValueSet(f.Field) + `) AS f(value)
		WHERE ` + where + ` AND f.value IS NOT NULL AND strpos(lower(f.value), lower(?)) > 0
		GROUP BY f.value
		ORDER BY starts_with(lower(f.value), lower(?)) DESC, count DESC, f.value
		LIMIT ?`
}

// Args are the arguments SQL appends after the where arguments.
func (f Facet) Args() []any { return []any{f.Term, f.Term, f.Limit} }

// Value is one facet suggestion: a value and the number of listed rows that have it.
type Value struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}
